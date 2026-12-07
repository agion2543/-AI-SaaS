package service

import (
	"testing"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
)

func TestDataExitExecutionAndAuthorizationRevoke(t *testing.T) {
	db := newSupportTicketTestDB(t)
	if err := db.AutoMigrate(&model.User{}, &model.Store{}, &model.CustomerProfile{}, &model.ReferralCoupon{}, &model.Order{}, &model.MerchantGroupBuyLink{}); err != nil {
		t.Fatal(err)
	}
	merchant := createSupportTicketTestMerchant(t, db, "待注销商家")
	merchant.ContactPhone = "13900000002"
	db.Save(merchant)
	store := model.Store{MerchantID: merchant.ID, Name: "门店", Address: "某路1号", ContactPhone: "13900000002", Status: "active", IsOpen: true}
	db.Create(&store)
	user := model.User{UUID: "u-1", Email: "a@example.invalid", Phone: "13900000002", MerchantID: &merchant.ID, Role: "merchant_admin", PasswordHash: "hash", Status: "active"}
	db.Create(&user)
	db.Create(&model.CustomerProfile{MerchantID: merchant.ID, CustomerPhone: "13800000001"})
	db.Create(&model.ReferralCoupon{MerchantID: merchant.ID, StoreID: store.ID, CouponNo: "C1", OwnerPhone: "13800000001", Status: "unused"})
	db.Create(&model.Order{OrderNo: "O1", MerchantID: &merchant.ID, StoreID: &store.ID, CustomerPhone: "13800000001", CustomerNote: "少辣", TotalAmount: 1000, Status: "completed"})
	link := model.MerchantGroupBuyLink{MerchantID: merchant.ID, StoreID: store.ID, Channel: GroupBuyChannelDouyin, DestinationURL: "https://life.douyin.com/deal/x", Code: "GB1", Enabled: true, ReviewStatus: "approved"}
	db.Create(&link)

	svc := NewMerchantService(nil, db)
	actor := AuditEvent{Actor: AuditActor{ID: 7, Type: "merchant_admin", IP: "127.0.0.1"}}
	admin := AuditEvent{Actor: AuditActor{ID: 1, Type: "super_admin", IP: "127.0.0.1"}}

	// Authorization revoke stops the link and is recorded; channel was
	// never data-connected.
	rows, err := svc.ListAuthorizations(merchant.ID)
	if err != nil || len(rows) != 3 || rows[0].Connected || rows[0].SyncStatus != "link_enabled" {
		t.Fatalf("authorizations: %+v %v", rows, err)
	}
	if _, err := svc.RevokeAuthorization(merchant.ID, "douyin_group_buy", "撤销", actor); err == nil {
		t.Fatal("revoke without exact confirm text must fail")
	}
	row, err := svc.RevokeAuthorization(merchant.ID, "douyin_group_buy", AuthorizationRevokeConfirmText, actor)
	if err != nil || row.SyncStatus != "stopped" || row.RevokedAt == nil || row.EnabledLinks != 0 {
		t.Fatalf("revoke: %+v %v", row, err)
	}
	var after model.MerchantGroupBuyLink
	db.First(&after, link.ID)
	if after.Enabled {
		t.Fatal("revoke must disable group-buy link")
	}
	if _, err := svc.RevokeAuthorization(merchant.ID, "marketing_messages", AuthorizationRevokeConfirmText, actor); err != nil {
		t.Fatal(err)
	}

	ticket, err := svc.CreateDataExitRequest(merchant.ID, dto.MerchantDataExitRequest{RequestType: "account_cancellation", ConfirmText: "申请注销"}, actor)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := svc.PreviewDataExitExecution(ticket.ID)
	if err != nil || plan.Stores != 1 || plan.Users != 1 || plan.CustomerProfiles != 1 || plan.OrdersPII != 1 {
		t.Fatalf("preview: %+v %v", plan, err)
	}
	// Preview deletes nothing.
	var profiles int64
	db.Model(&model.CustomerProfile{}).Count(&profiles)
	if profiles != 1 {
		t.Fatal("preview must not delete")
	}
	if _, err := svc.ExecuteDataExit(ticket.ID, "执行", plan, admin); err == nil {
		t.Fatal("execute without confirm text must fail")
	}
	stale := plan
	stale.Users = 99
	if _, err := svc.ExecuteDataExit(ticket.ID, DataExitExecutionConfirmText, stale, admin); err == nil {
		t.Fatal("execute with stale counts must fail")
	}
	if _, err := svc.ExecuteDataExit(ticket.ID, DataExitExecutionConfirmText, plan, admin); err != nil {
		t.Fatal(err)
	}
	var m model.Merchant
	db.First(&m, merchant.ID)
	if m.Status != "cancelled" || m.ContactPhone != "" {
		t.Fatalf("merchant not anonymized: %+v", m)
	}
	var u model.User
	db.First(&u, user.ID)
	if u.Status != "disabled" || u.Phone == "13900000002" || u.PasswordHash != "" {
		t.Fatalf("user not disabled/anonymized: %+v", u)
	}
	db.Model(&model.CustomerProfile{}).Count(&profiles)
	if profiles != 0 {
		t.Fatal("profiles must be deleted")
	}
	var order model.Order
	db.Where("order_no = ?", "O1").First(&order)
	if order.CustomerPhone != "" || order.TotalAmount != 1000 {
		t.Fatalf("order PII must clear, financial fields retained: %+v", order)
	}
	var done model.SupportTicket
	db.First(&done, ticket.ID)
	if done.Status != "resolved" || done.Reply == "" {
		t.Fatalf("ticket must resolve with summary: %+v", done)
	}
	if _, err := svc.ExecuteDataExit(ticket.ID, DataExitExecutionConfirmText, plan, admin); err == nil {
		t.Fatal("repeat execution must fail")
	}
	var auditCount int64
	db.Model(&model.AuditLog{}).Where("action IN ?", []string{"merchant_authorization_revoked", "merchant_data_exit_executed"}).Count(&auditCount)
	if auditCount != 3 {
		t.Fatalf("expected 3 audit rows, got %d", auditCount)
	}
}
