package service

import (
	"strings"
	"testing"

	"gorm.io/gorm"

	"go-web-gin-health/internal/config"
	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/utils"
)

func countAuditAction(t *testing.T, db *gorm.DB, action string) int64 {
	t.Helper()
	var count int64
	if err := db.Model(&model.AuditLog{}).Where("action = ?", action).Count(&count).Error; err != nil {
		t.Fatalf("count audit action %s: %v", action, err)
	}
	return count
}

func countOperationLogAction(raw, action string) int {
	return strings.Count(raw, `"action":"`+action+`"`)
}

// TestAdminLoginSuccessWritesAuditWithoutPassword: a successful admin
// login leaves exactly one audit row with IP/UA attribution and no
// password or token material; a failed login leaves none.
func TestAdminLoginSuccessWritesAuditWithoutPassword(t *testing.T) {
	db := newLoginLockTestDB(t)
	hash, err := utils.HashPassword("admin-correct-password")
	if err != nil {
		t.Fatal(err)
	}
	role := &model.AdminRole{Name: "Super Admin", Code: "super_admin", Permissions: "system_admin"}
	if err := db.Create(role).Error; err != nil {
		t.Fatal(err)
	}
	admin := &model.AdminUser{Username: "audit-login-admin", PasswordHash: hash, DisplayName: "合成超管", Status: "active", RoleID: role.ID}
	if err := db.Create(admin).Error; err != nil {
		t.Fatal(err)
	}
	service := NewAuthService(&config.Config{JWTSecret: strings.Repeat("k", 32)}, db)
	actor := AuditActor{IP: "192.0.2.55", UserAgent: "synthetic-login-agent"}

	if _, _, err := service.AdminLogin(dto.AdminLoginRequest{Username: admin.Username, Password: "wrong-password"}, actor); err == nil {
		t.Fatal("wrong admin password unexpectedly succeeded")
	}
	if count := countAuditAction(t, db, "admin_login_success"); count != 0 {
		t.Fatalf("failed login wrote %d success audit rows, want 0", count)
	}

	_, token, err := service.AdminLogin(dto.AdminLoginRequest{Username: admin.Username, Password: "admin-correct-password"}, actor)
	if err != nil || token == "" {
		t.Fatalf("admin login failed: %v", err)
	}
	var logs []model.AuditLog
	if err := db.Where("action = ?", "admin_login_success").Find(&logs).Error; err != nil {
		t.Fatal(err)
	}
	if len(logs) != 1 {
		t.Fatalf("successful login wrote %d audit rows, want 1", len(logs))
	}
	log := logs[0]
	if log.ActorID != admin.ID || log.ActorType != "super_admin" || log.TargetType != "admin_user" || log.TargetID != admin.ID || log.IP != actor.IP || log.UserAgent != actor.UserAgent {
		t.Fatalf("login audit attribution mismatch: %+v", log)
	}
	if strings.Contains(log.Detail, "admin-correct-password") || strings.Contains(log.Detail, token) || !strings.Contains(log.Detail, "管理员登录成功") {
		t.Fatalf("login audit detail must carry only the purpose/summary: %s", log.Detail)
	}
}

// TestCouponRedeemAndVoidAreAuditedAndRejectRepeats: merchant redeem/void
// each write one audit row (actor IP/UA, status summary, no remark text),
// and repeating either transition fails with a human-readable error and
// no duplicate audit row.
func TestCouponRedeemAndVoidAreAuditedAndRejectRepeats(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	if err := db.AutoMigrate(&model.ShareCampaign{}, &model.ReferralCoupon{}, &model.AuditLog{}); err != nil {
		t.Fatalf("migrate coupon audit schema: %v", err)
	}
	merchant := model.Merchant{Name: "合成券审计商家", Status: "active", SubscriptionStatus: "active"}
	if err := db.Create(&merchant).Error; err != nil {
		t.Fatal(err)
	}
	store := model.Store{MerchantID: merchant.ID, Name: "合成券审计门店", Status: "active", IsOpen: true}
	if err := db.Create(&store).Error; err != nil {
		t.Fatal(err)
	}
	coupons := []model.ReferralCoupon{
		{MerchantID: merchant.ID, StoreID: store.ID, CouponNo: "SYNTHETIC-AUDIT-REDEEM", OwnerPhone: "13800000301", Amount: 500, Status: "unused"},
		{MerchantID: merchant.ID, StoreID: store.ID, CouponNo: "SYNTHETIC-AUDIT-VOID", OwnerPhone: "13800000302", Amount: 800, Status: "unused"},
	}
	if err := db.Create(&coupons).Error; err != nil {
		t.Fatal(err)
	}
	shares := NewShareService(db)
	audit := AuditEvent{Actor: AuditActor{ID: 7, Type: "merchant_admin", IP: "192.0.2.60", UserAgent: "synthetic-coupon-agent"}}

	redeemed, err := shares.RedeemMerchantCoupon(merchant.ID, coupons[0].ID, "顾客到店核销 13800000301", audit)
	if err != nil || redeemed.Status != "used" || redeemed.UsedAt == nil {
		t.Fatalf("redeem coupon: %+v err=%v", redeemed, err)
	}
	if _, err := shares.RedeemMerchantCoupon(merchant.ID, coupons[0].ID, "重复核销", audit); err == nil || !strings.Contains(err.Error(), "已核销") {
		t.Fatalf("duplicate redeem err=%v, want human already-redeemed error", err)
	}
	if _, err := shares.VoidMerchantCoupon(merchant.ID, coupons[0].ID, "核销后作废", audit); err == nil || !strings.Contains(err.Error(), "已核销") {
		t.Fatalf("void after redeem err=%v, want human already-redeemed error", err)
	}
	if count := countAuditAction(t, db, "merchant_coupon_redeem"); count != 1 {
		t.Fatalf("redeem audit rows=%d, want exactly 1", count)
	}
	if count := countAuditAction(t, db, "merchant_coupon_void"); count != 0 {
		t.Fatalf("rejected void wrote %d audit rows, want 0", count)
	}
	var redeemAudit model.AuditLog
	if err := db.Where("action = ?", "merchant_coupon_redeem").First(&redeemAudit).Error; err != nil {
		t.Fatal(err)
	}
	if redeemAudit.ActorID != 7 || redeemAudit.IP != "192.0.2.60" || redeemAudit.UserAgent != "synthetic-coupon-agent" || redeemAudit.TargetID != coupons[0].ID || redeemAudit.MerchantID == nil || *redeemAudit.MerchantID != merchant.ID {
		t.Fatalf("redeem audit attribution mismatch: %+v", redeemAudit)
	}
	if strings.Contains(redeemAudit.Detail, "13800000301") || strings.Contains(redeemAudit.Detail, "顾客到店核销") || !strings.Contains(redeemAudit.Detail, `"amount_cents":500`) || !strings.Contains(redeemAudit.Detail, `"status_after":"used"`) {
		t.Fatalf("redeem audit detail must be the whitelisted summary only: %s", redeemAudit.Detail)
	}

	voided, err := shares.VoidMerchantCoupon(merchant.ID, coupons[1].ID, "商家作废", audit)
	if err != nil || voided.Status != "voided" {
		t.Fatalf("void coupon: %+v err=%v", voided, err)
	}
	if _, err := shares.VoidMerchantCoupon(merchant.ID, coupons[1].ID, "重复作废", audit); err == nil || !strings.Contains(err.Error(), "已作废") {
		t.Fatalf("duplicate void err=%v, want human already-voided error", err)
	}
	if _, err := shares.RedeemMerchantCoupon(merchant.ID, coupons[1].ID, "作废后核销", audit); err == nil || !strings.Contains(err.Error(), "已作废") {
		t.Fatalf("redeem after void err=%v, want human already-voided error", err)
	}
	if count := countAuditAction(t, db, "merchant_coupon_void"); count != 1 {
		t.Fatalf("void audit rows=%d, want exactly 1", count)
	}
}

// TestCouponIssueAndConsumeWriteAuditAndRejectDoubleSpend: automatic
// reward-coupon issuance and order-payment consumption each leave audit
// rows without phone numbers, re-issuing for the same order is a no-op,
// and consuming an already-used coupon fails instead of double-spending.
func TestCouponIssueAndConsumeWriteAuditAndRejectDoubleSpend(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	if err := db.AutoMigrate(&model.ShareActivityConfig{}, &model.ShareCampaign{}, &model.ReferralCoupon{}, &model.AuditLog{}); err != nil {
		t.Fatalf("migrate coupon issue schema: %v", err)
	}
	merchant := model.Merchant{Name: "合成发券商家", Status: "active", SubscriptionStatus: "active"}
	if err := db.Create(&merchant).Error; err != nil {
		t.Fatal(err)
	}
	store := model.Store{MerchantID: merchant.ID, Name: "合成发券门店", Status: "active", IsOpen: true}
	if err := db.Create(&store).Error; err != nil {
		t.Fatal(err)
	}
	config := model.ShareActivityConfig{
		MerchantID: merchant.ID, Enabled: true, Status: "active",
		FriendCouponAmount: 500, FriendCouponThreshold: 3000,
		ReferrerCouponAmount: 600, ReferrerCouponThreshold: 3000, ValidDays: 30,
	}
	if err := db.Create(&config).Error; err != nil {
		t.Fatal(err)
	}
	campaign := model.ShareCampaign{
		MerchantID: merchant.ID, StoreID: store.ID, ShareCode: "SYNTHETIC-ISSUE-AUDIT",
		CustomerPhone: "13800000401", Status: "active",
	}
	if err := db.Create(&campaign).Error; err != nil {
		t.Fatal(err)
	}
	order := model.Order{
		OrderNo: "SYNTHETIC-ISSUE-ORDER", OrderType: "store_order",
		MerchantID: &merchant.ID, StoreID: &store.ID,
		CustomerPhone: "13800000402", TotalAmount: 4000, Status: "received",
	}
	if err := db.Create(&order).Error; err != nil {
		t.Fatal(err)
	}
	shares := NewShareService(db)
	if err := shares.issueRewardCoupons(&campaign, &order); err != nil {
		t.Fatalf("issue reward coupons: %v", err)
	}
	if err := shares.issueRewardCoupons(&campaign, &order); err != nil {
		t.Fatalf("re-issue reward coupons must be a no-op: %v", err)
	}
	var couponCount int64
	if err := db.Model(&model.ReferralCoupon{}).Count(&couponCount).Error; err != nil {
		t.Fatal(err)
	}
	if couponCount != 2 {
		t.Fatalf("issued coupons=%d, want 2 (friend + referrer, no duplicates)", couponCount)
	}
	if count := countAuditAction(t, db, "merchant_coupon_issue"); count != 2 {
		t.Fatalf("issue audit rows=%d, want 2", count)
	}
	var issueAudits []model.AuditLog
	if err := db.Where("action = ?", "merchant_coupon_issue").Find(&issueAudits).Error; err != nil {
		t.Fatal(err)
	}
	for _, audit := range issueAudits {
		if strings.Contains(audit.Detail, "13800000401") || strings.Contains(audit.Detail, "13800000402") || audit.MerchantID == nil || *audit.MerchantID != merchant.ID {
			t.Fatalf("issue audit must not carry phone numbers: %+v", audit)
		}
	}

	var coupon model.ReferralCoupon
	if err := db.Where("owner_type = ?", "new_customer").First(&coupon).Error; err != nil {
		t.Fatal(err)
	}
	consumeOrder := order
	consumeOrder.CouponID = &coupon.ID
	if err := shares.ConsumeCouponForOrder(&consumeOrder); err != nil {
		t.Fatalf("consume coupon for order: %v", err)
	}
	if err := shares.ConsumeCouponForOrder(&consumeOrder); err == nil || !strings.Contains(err.Error(), "已被核销") {
		t.Fatalf("duplicate consume err=%v, want human already-redeemed error", err)
	}
	if count := countAuditAction(t, db, "merchant_coupon_consume"); count != 1 {
		t.Fatalf("consume audit rows=%d, want exactly 1", count)
	}
	var saved model.ReferralCoupon
	if err := db.First(&saved, coupon.ID).Error; err != nil {
		t.Fatal(err)
	}
	if saved.Status != "used" || saved.UsedAt == nil {
		t.Fatalf("consumed coupon state mismatch: %+v", saved)
	}
}

// TestMarkPaidAndConfirmPaymentAreIdempotent: repeating the customer
// payment report and the merchant confirmation produces no duplicate
// operation-log, payment or audit records, including after completion.
func TestMarkPaidAndConfirmPaymentAreIdempotent(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	if err := db.AutoMigrate(&model.AuditLog{}); err != nil {
		t.Fatalf("migrate audit schema: %v", err)
	}
	merchant, store, product, _ := createSyntheticStoreOrder(t, db, "SYNTHETIC-IDEMPOTENT-PAY-001", "submitted", 1200, nil)
	store.OrderMode = "submit_later"
	if err := db.Save(&store).Error; err != nil {
		t.Fatal(err)
	}
	service := NewOrderService(db)
	order, err := service.CreateCustomerStoreOrder(dto.CreateCustomerOrderRequest{
		StoreID: store.ID,
		Items:   []dto.CustomerOrderItemRequest{{ProductID: product.ID, Quantity: 1}},
	})
	if err != nil {
		t.Fatalf("create synthetic order: %v", err)
	}
	for i := 0; i < 2; i++ {
		marked, err := service.MarkCustomerStoreOrderPaid(order.OrderNo, order.CustomerAccessToken)
		if err != nil || marked.Status != "payment_confirming" || marked.PaidAt != nil {
			t.Fatalf("mark paid attempt %d: %+v err=%v", i+1, marked, err)
		}
	}
	var afterMark model.Order
	if err := db.First(&afterMark, order.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got := countOperationLogAction(afterMark.OperationLogs, "customer_paid"); got != 1 {
		t.Fatalf("customer_paid log entries=%d, want exactly 1: %s", got, afterMark.OperationLogs)
	}

	audit := AuditEvent{
		Actor: AuditActor{ID: 7, Type: "merchant_admin", IP: "192.0.2.70", UserAgent: "synthetic-confirm-agent"},
		Input: AuditRecordInput{Action: "merchant_order_payment_confirm", TargetType: "order"},
	}
	for i := 0; i < 2; i++ {
		confirmed, err := service.ConfirmMerchantOrderPayment(merchant.ID, order.ID, audit)
		if err != nil || confirmed.PaidAt == nil {
			t.Fatalf("confirm payment attempt %d: %+v err=%v", i+1, confirmed, err)
		}
	}
	var payments int64
	if err := db.Model(&model.PaymentRecord{}).Where("order_id = ?", order.ID).Count(&payments).Error; err != nil {
		t.Fatal(err)
	}
	if payments != 1 {
		t.Fatalf("payment records=%d, want exactly 1", payments)
	}
	if count := countAuditAction(t, db, "merchant_order_payment_confirm"); count != 1 {
		t.Fatalf("payment-confirm audit rows=%d, want exactly 1", count)
	}
	var confirmAudit model.AuditLog
	if err := db.Where("action = ?", "merchant_order_payment_confirm").First(&confirmAudit).Error; err != nil {
		t.Fatal(err)
	}
	if confirmAudit.IP != "192.0.2.70" || !strings.Contains(confirmAudit.Detail, `"amount_cents":1200`) || !strings.Contains(confirmAudit.Detail, `"status_before":"payment_confirming"`) {
		t.Fatalf("confirm audit must carry IP and amount/status summary: %+v", confirmAudit)
	}

	// Complete the order, then confirm/mark again: still no new records.
	if err := service.AcceptMerchantOrder(merchant.ID, order.ID); err != nil {
		t.Fatalf("accept order: %v", err)
	}
	if err := service.CompleteMerchantOrder(merchant.ID, order.ID); err != nil {
		t.Fatalf("complete order: %v", err)
	}
	if err := service.CompleteMerchantOrder(merchant.ID, order.ID); err == nil || !strings.Contains(err.Error(), "已完成") {
		t.Fatalf("duplicate complete err=%v, want human already-completed error", err)
	}
	if _, err := service.ConfirmMerchantOrderPayment(merchant.ID, order.ID, audit); err != nil {
		t.Fatalf("confirm after completion must stay idempotent: %v", err)
	}
	if _, err := service.MarkCustomerStoreOrderPaid(order.OrderNo, order.CustomerAccessToken); err != nil {
		t.Fatalf("mark paid after completion must stay idempotent: %v", err)
	}
	if err := db.Model(&model.PaymentRecord{}).Where("order_id = ?", order.ID).Count(&payments).Error; err != nil {
		t.Fatal(err)
	}
	if payments != 1 || countAuditAction(t, db, "merchant_order_payment_confirm") != 1 {
		t.Fatalf("post-completion repeats duplicated records: payments=%d audits=%d", payments, countAuditAction(t, db, "merchant_order_payment_confirm"))
	}
}

// TestIllegalOrderTransitionsFailWithHumanErrors: cancelled/completed
// orders reject further payment and cancellation transitions with
// human-readable errors and leave no extra records; the merchant close
// itself is audited exactly once.
func TestIllegalOrderTransitionsFailWithHumanErrors(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	if err := db.AutoMigrate(&model.AuditLog{}); err != nil {
		t.Fatalf("migrate audit schema: %v", err)
	}
	merchant, store, product, _ := createSyntheticStoreOrder(t, db, "SYNTHETIC-ILLEGAL-TRANSITION-001", "submitted", 1200, nil)
	store.OrderMode = "submit_later"
	if err := db.Save(&store).Error; err != nil {
		t.Fatal(err)
	}
	service := NewOrderService(db)
	order, err := service.CreateCustomerStoreOrder(dto.CreateCustomerOrderRequest{
		StoreID: store.ID,
		Items:   []dto.CustomerOrderItemRequest{{ProductID: product.ID, Quantity: 1}},
	})
	if err != nil {
		t.Fatalf("create synthetic order: %v", err)
	}
	audit := AuditEvent{
		Actor: AuditActor{ID: 7, Type: "merchant_admin", IP: "192.0.2.80", UserAgent: "synthetic-close-agent"},
		Input: AuditRecordInput{Action: "merchant_order_close", TargetType: "order"},
	}
	if err := service.CloseMerchantOrder(merchant.ID, order.ID, dto.CloseMerchantOrderRequest{}, audit); err != nil {
		t.Fatalf("close order: %v", err)
	}
	if count := countAuditAction(t, db, "merchant_order_close"); count != 1 {
		t.Fatalf("close audit rows=%d, want exactly 1", count)
	}
	var closeAudit model.AuditLog
	if err := db.Where("action = ?", "merchant_order_close").First(&closeAudit).Error; err != nil {
		t.Fatal(err)
	}
	if closeAudit.ActorID != 7 || closeAudit.IP != "192.0.2.80" || closeAudit.TargetID != order.ID || !strings.Contains(closeAudit.Detail, `"status_after":"closed"`) || !strings.Contains(closeAudit.Detail, `"amount_cents":1200`) {
		t.Fatalf("close audit attribution/summary mismatch: %+v", closeAudit)
	}

	if err := service.CloseMerchantOrder(merchant.ID, order.ID, dto.CloseMerchantOrderRequest{}, audit); err == nil || !strings.Contains(err.Error(), "已取消") {
		t.Fatalf("duplicate close err=%v, want human already-cancelled error", err)
	}
	if _, err := service.MarkCustomerStoreOrderPaid(order.OrderNo, order.CustomerAccessToken); err == nil || !strings.Contains(err.Error(), "已取消") {
		t.Fatalf("mark paid on cancelled order err=%v, want human cancelled error", err)
	}
	if _, err := service.ConfirmMerchantOrderPayment(merchant.ID, order.ID, audit); err == nil || !strings.Contains(err.Error(), "已取消") {
		t.Fatalf("confirm on cancelled order err=%v, want human cancelled error", err)
	}
	if count := countAuditAction(t, db, "merchant_order_close"); count != 1 {
		t.Fatalf("rejected repeats duplicated close audit rows: %d", count)
	}
	var payments int64
	if err := db.Model(&model.PaymentRecord{}).Where("order_id = ?", order.ID).Count(&payments).Error; err != nil {
		t.Fatal(err)
	}
	if payments != 0 {
		t.Fatalf("cancelled order gained %d payment records, want 0", payments)
	}
	var saved model.Order
	if err := db.First(&saved, order.ID).Error; err != nil {
		t.Fatal(err)
	}
	if saved.Status != "closed" || countOperationLogAction(saved.OperationLogs, "closed") != 1 {
		t.Fatalf("cancelled order state/log mismatch: status=%q logs=%s", saved.Status, saved.OperationLogs)
	}
}

// TestUserCancelOrderLogsAndRejectsRepeat: the user-side cancellation
// leaves an operation-log entry and a repeat cancel fails humanly.
func TestUserCancelOrderLogsAndRejectsRepeat(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	user := model.User{UUID: "synthetic-cancel-user", Email: "cancel@pending.local", Phone: "13800000501", Role: "customer", Status: "active"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	order := model.Order{
		OrderNo: "SYNTHETIC-USER-CANCEL-001", OrderType: "membership",
		UserID: &user.ID, TotalAmount: 1000, Status: "pending",
	}
	if err := db.Create(&order).Error; err != nil {
		t.Fatal(err)
	}
	service := NewOrderService(db)
	if err := service.CancelOrder(user.ID, order.OrderNo); err != nil {
		t.Fatalf("cancel order: %v", err)
	}
	if err := service.CancelOrder(user.ID, order.OrderNo); err == nil || !strings.Contains(err.Error(), "已取消") {
		t.Fatalf("duplicate cancel err=%v, want human already-cancelled error", err)
	}
	var saved model.Order
	if err := db.First(&saved, order.ID).Error; err != nil {
		t.Fatal(err)
	}
	if saved.Status != "closed" || countOperationLogAction(saved.OperationLogs, "closed") != 1 {
		t.Fatalf("cancelled order state/log mismatch: status=%q logs=%s", saved.Status, saved.OperationLogs)
	}
}

func TestCancelCustomerStoreOrderReleasesCouponAndTable(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	if err := db.AutoMigrate(&model.ReferralCoupon{}, &model.TableSession{}, &model.TableCartItem{}, &model.TableOrderDetail{}); err != nil {
		t.Fatal(err)
	}
	merchant, store, _, order := createSyntheticStoreOrder(t, db, "SYNTHETIC-CUSTOMER-CANCEL-001", "pending", 6200, nil)
	token, hash, err := newCustomerOrderAccessToken()
	if err != nil {
		t.Fatal(err)
	}
	coupon := model.ReferralCoupon{MerchantID: merchant.ID, StoreID: store.ID, CouponNo: "SYNTHETIC-CANCEL-COUPON", OwnerPhone: "13800000601", Amount: 300, Status: "locked", LockedOrderID: &order.ID}
	if err := db.Create(&coupon).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&order).Updates(map[string]interface{}{"customer_access_token_hash": hash, "referral_coupon_id": coupon.ID}).Error; err != nil {
		t.Fatal(err)
	}
	session := model.TableSession{StoreID: store.ID, TableNo: 1, Status: tableSessionLocked, CheckoutOrderID: &order.ID, CycleNo: 1}
	if err := db.Create(&session).Error; err != nil {
		t.Fatal(err)
	}
	svc := NewOrderService(db)
	if _, err := svc.CancelCustomerStoreOrder(order.OrderNo, "wrong"); err == nil {
		t.Fatal("wrong token cancel succeeded")
	}
	cancelled, err := svc.CancelCustomerStoreOrder(order.OrderNo, token)
	if err != nil || cancelled.Status != "closed" {
		t.Fatalf("cancel=%+v err=%v", cancelled, err)
	}
	var gotCoupon model.ReferralCoupon
	if err := db.First(&gotCoupon, coupon.ID).Error; err != nil {
		t.Fatal(err)
	}
	var gotSession model.TableSession
	if err := db.First(&gotSession, session.ID).Error; err != nil {
		t.Fatal(err)
	}
	if gotCoupon.Status != "unused" || gotCoupon.LockedOrderID != nil || gotSession.Status != tableSessionOpen || gotSession.CheckoutOrderID != nil {
		t.Fatalf("coupon=%+v session=%+v", gotCoupon, gotSession)
	}
	if _, err := svc.CancelCustomerStoreOrder(order.OrderNo, token); err == nil || !strings.Contains(err.Error(), "已取消") {
		t.Fatalf("repeat err=%v", err)
	}
	// Marked-paid orders must contact merchant.
	_, _, _, confirming := createSyntheticStoreOrder(t, db, "SYNTHETIC-CUSTOMER-CANCEL-002", "payment_confirming", 1000, nil)
	token2, hash2, _ := newCustomerOrderAccessToken()
	db.Model(&confirming).Update("customer_access_token_hash", hash2)
	if _, err := svc.CancelCustomerStoreOrder(confirming.OrderNo, token2); err == nil || !strings.Contains(err.Error(), "联系商家") {
		t.Fatalf("confirming err=%v", err)
	}
}
