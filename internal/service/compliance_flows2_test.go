package service

import (
	"strings"
	"testing"
	"time"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
)

func TestOrderPIIAnonymizationRetentionCleanup(t *testing.T) {
	db := newSupportTicketTestDB(t)
	if err := db.AutoMigrate(&model.VerificationCode{}, &model.EmailVerificationCode{}, &model.Order{}, &model.CustomerProfile{}); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, time.December, 7, 12, 0, 0, 0, time.UTC)
	oldPaid := now.AddDate(-3, 0, -1)
	recentPaid := now.AddDate(-1, 0, 0)
	merchantID := uint(1)
	orders := []model.Order{
		{OrderNo: "OLD-STORE", OrderType: "store_order", MerchantID: &merchantID, CustomerPhone: "13800000001", CustomerNote: "少辣", CustomerReview: "不错", ShareCode: "SC1", CustomerAccessTokenHash: "hash", TotalAmount: 5000, TransactionNo: "TXN-KEEP", Status: "completed", PaidAt: &oldPaid},
		{OrderNo: "RECENT-STORE", OrderType: "store_order", MerchantID: &merchantID, CustomerPhone: "13800000002", TotalAmount: 6000, Status: "completed", PaidAt: &recentPaid},
		{OrderNo: "OLD-SUB", OrderType: "merchant_subscription", MerchantID: &merchantID, CustomerPhone: "13800000003", TotalAmount: 19900, Status: "paid", PaidAt: &oldPaid},
		{OrderNo: "OLD-OPEN", OrderType: "store_order", MerchantID: &merchantID, CustomerPhone: "13800000004", TotalAmount: 1000, Status: "pending", PaidAt: &oldPaid},
	}
	for i := range orders {
		if err := db.Create(&orders[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	oldOrderAt := now.AddDate(-3, 0, -1)
	profiles := []model.CustomerProfile{
		{MerchantID: 1, CustomerPhone: "13800000001", LastOrderAt: &oldOrderAt},
		{MerchantID: 1, CustomerPhone: "13800000002", LastOrderAt: &recentPaid},
	}
	for i := range profiles {
		if err := db.Create(&profiles[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	svc := NewPrivacyRetentionService(db)
	plan, err := svc.DryRun(now)
	if err != nil {
		t.Fatal(err)
	}
	if plan.OrdersPIIWouldAnonymize != 1 || plan.ProfilesWouldDelete != 1 {
		t.Fatalf("unexpected order PII plan %+v", plan)
	}
	// Dry-run must not modify anything.
	var check model.Order
	db.Where("order_no = ?", "OLD-STORE").First(&check)
	if check.CustomerPhone == "" {
		t.Fatal("dry-run must be read-only")
	}
	stale := plan
	stale.OrdersPIIWouldAnonymize = 9
	actor := AuditEvent{Actor: AuditActor{ID: 1, Type: "super_admin"}}
	if _, err := svc.Execute(now, RetentionCleanupConfirmText, stale, actor); err == nil {
		t.Fatal("execute with stale order PII counts must fail")
	}
	result, err := svc.Execute(now, RetentionCleanupConfirmText, plan, actor)
	if err != nil {
		t.Fatal(err)
	}
	if result.OrdersPIIAnonymized != 1 || result.ProfilesDeleted != 1 {
		t.Fatalf("unexpected result %+v", result)
	}
	db.Where("order_no = ?", "OLD-STORE").First(&check)
	if check.CustomerPhone != "" || check.CustomerNote != "" || check.CustomerReview != "" || check.ShareCode != "" || check.CustomerAccessTokenHash != "" {
		t.Fatalf("order PII not anonymized: %+v", check)
	}
	if check.TotalAmount != 5000 || check.TransactionNo != "TXN-KEEP" {
		t.Fatalf("financial fields must be retained: %+v", check)
	}
	check = model.Order{}
	db.Where("order_no = ?", "RECENT-STORE").First(&check)
	if check.CustomerPhone == "" {
		t.Fatal("recent order must be untouched")
	}
	check = model.Order{}
	db.Where("order_no = ?", "OLD-SUB").First(&check)
	if check.CustomerPhone == "" {
		t.Fatal("subscription order must be untouched")
	}
	var profileCount int64
	db.Model(&model.CustomerProfile{}).Count(&profileCount)
	if profileCount != 1 {
		t.Fatalf("stale profile must be deleted, recent kept; count=%d", profileCount)
	}
	var audit model.AuditLog
	if err := db.Where("action = ?", "data_retention_cleanup_executed").First(&audit).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(audit.Detail, "orders_pii_anonymized") {
		t.Fatalf("cleanup audit missing order PII count: %s", audit.Detail)
	}
}

func TestCustomerPrivacyContractInvoiceFlows(t *testing.T) {
	db := newSupportTicketTestDB(t)
	if err := db.AutoMigrate(&model.Store{}, &model.Order{}); err != nil {
		t.Fatal(err)
	}
	merchant := createSupportTicketTestMerchant(t, db, "合规二期商家")
	store := model.Store{MerchantID: merchant.ID, Name: "测试门店", Status: "active"}
	if err := db.Create(&store).Error; err != nil {
		t.Fatal(err)
	}
	svc := NewMerchantService(nil, db)
	customerActor := AuditEvent{Actor: AuditActor{Type: "customer", IP: "127.0.0.1"}}
	merchantActor := AuditEvent{Actor: AuditActor{ID: 7, Type: "merchant_admin", IP: "127.0.0.1"}}

	if _, err := svc.CreateCustomerPrivacyRequest(dto.CustomerPrivacyRequest{StoreID: store.ID, RequestType: "deletion", Phone: "123"}, customerActor); err == nil {
		t.Fatal("invalid phone must fail")
	}
	result, err := svc.CreateCustomerPrivacyRequest(dto.CustomerPrivacyRequest{StoreID: store.ID, RequestType: "deletion", Phone: "13800000009", Description: "请删除我的手机号"}, customerActor)
	if err != nil || result.Status != "open" || !strings.Contains(result.Note, "不自动删除") {
		t.Fatalf("privacy request failed: %+v %v", result, err)
	}
	if _, err := svc.CreateCustomerPrivacyRequest(dto.CustomerPrivacyRequest{StoreID: store.ID, RequestType: "deletion", Phone: "13800000009"}, customerActor); err == nil {
		t.Fatal("duplicate open privacy request must fail")
	}
	var audit model.AuditLog
	if err := db.Where("action = ?", "customer_privacy_requested").First(&audit).Error; err != nil {
		t.Fatal(err)
	}
	if strings.Contains(audit.Detail, "13800000009") {
		t.Fatalf("audit must not contain phone: %s", audit.Detail)
	}

	paidAt := time.Now()
	sub := model.Order{OrderNo: "SUB-CONTRACT-1", OrderType: "merchant_subscription", MerchantID: &merchant.ID, TotalAmount: 19900, Status: "paid", PaidAt: &paidAt}
	if err := db.Create(&sub).Error; err != nil {
		t.Fatal(err)
	}
	unpaid := model.Order{OrderNo: "SUB-UNPAID-1", OrderType: "merchant_subscription", MerchantID: &merchant.ID, TotalAmount: 19900, Status: "pending"}
	if err := db.Create(&unpaid).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ConfirmSubscriptionContract(merchant.ID, dto.MerchantContractConfirmRequest{OrderNo: sub.OrderNo, AgreedTerms: false, AgreementVersion: LegalDocsVersion}, merchantActor); err == nil {
		t.Fatal("unchecked contract confirmation must fail")
	}
	if _, err := svc.ConfirmSubscriptionContract(merchant.ID, dto.MerchantContractConfirmRequest{OrderNo: unpaid.OrderNo, AgreedTerms: true, AgreementVersion: LegalDocsVersion}, merchantActor); err == nil {
		t.Fatal("unpaid subscription contract confirmation must fail")
	}
	record, err := svc.ConfirmSubscriptionContract(merchant.ID, dto.MerchantContractConfirmRequest{OrderNo: sub.OrderNo, AgreedTerms: true, AgreementVersion: LegalDocsVersion}, merchantActor)
	if err != nil || record.AmountCents != 19900 || record.AgreementVersion != LegalDocsVersion {
		t.Fatalf("contract confirm failed: %+v %v", record, err)
	}
	record, err = svc.ConfirmSubscriptionContract(merchant.ID, dto.MerchantContractConfirmRequest{OrderNo: sub.OrderNo, AgreedTerms: true, AgreementVersion: LegalDocsVersion}, merchantActor)
	if err != nil || !record.AlreadyConfirmed {
		t.Fatalf("contract confirm must be idempotent: %+v %v", record, err)
	}
	records, err := svc.ListSubscriptionContractRecords(merchant.ID)
	if err != nil || len(records) != 1 || records[0].OrderNo != sub.OrderNo {
		t.Fatalf("contract records: %+v %v", records, err)
	}
	otherRecords, err := svc.ListSubscriptionContractRecords(merchant.ID + 99)
	if err != nil || len(otherRecords) != 0 {
		t.Fatalf("contract records must be tenant isolated: %+v %v", otherRecords, err)
	}

	if _, err := svc.CreateInvoiceRequest(merchant.ID, dto.MerchantInvoiceRequest{OrderNo: unpaid.OrderNo, InvoiceTitle: "测试抬头"}, merchantActor); err == nil {
		t.Fatal("invoice for unpaid order must fail")
	}
	ticket, err := svc.CreateInvoiceRequest(merchant.ID, dto.MerchantInvoiceRequest{OrderNo: sub.OrderNo, InvoiceTitle: "测试抬头", TaxNo: "91370000TEST", Email: "a@example.invalid"}, merchantActor)
	if err != nil || ticket.Status != "open" || !strings.Contains(ticket.Content, "开票主体待") {
		t.Fatalf("invoice request failed: %+v %v", ticket, err)
	}
	if _, err := svc.CreateInvoiceRequest(merchant.ID, dto.MerchantInvoiceRequest{OrderNo: sub.OrderNo, InvoiceTitle: "测试抬头"}, merchantActor); err == nil {
		t.Fatal("duplicate invoice request must fail")
	}
	invoices, err := svc.ListInvoiceRequests(merchant.ID)
	if err != nil || len(invoices) != 1 {
		t.Fatalf("invoice list: %d %v", len(invoices), err)
	}
}

func TestSubscriptionRefundRequestFlow(t *testing.T) {
	db := newSupportTicketTestDB(t)
	if err := db.AutoMigrate(&model.Order{}); err != nil {
		t.Fatal(err)
	}
	merchant := createSupportTicketTestMerchant(t, db, "退款申请商家")
	other := createSupportTicketTestMerchant(t, db, "退款申请其他商家")
	svc := NewMerchantService(nil, db)
	actor := AuditEvent{Actor: AuditActor{ID: 7, Type: "merchant_admin", IP: "127.0.0.1"}}

	paidAt := time.Now()
	paid := model.Order{OrderNo: "SUB-REFUND-1", OrderType: "merchant_subscription", MerchantID: &merchant.ID, TotalAmount: 19900, Status: "paid", PaidAt: &paidAt}
	unpaid := model.Order{OrderNo: "SUB-REFUND-UNPAID", OrderType: "merchant_subscription", MerchantID: &merchant.ID, TotalAmount: 19900, Status: "pending"}
	otherPaid := model.Order{OrderNo: "SUB-REFUND-OTHER", OrderType: "merchant_subscription", MerchantID: &other.ID, TotalAmount: 19900, Status: "paid", PaidAt: &paidAt}
	for _, order := range []*model.Order{&paid, &unpaid, &otherPaid} {
		if err := db.Create(order).Error; err != nil {
			t.Fatal(err)
		}
	}

	if _, err := svc.CreateSubscriptionRefundRequest(merchant.ID, dto.MerchantSubscriptionRefundRequest{OrderNo: unpaid.OrderNo, Scenario: "voluntary_stop", Reason: "不再使用"}, actor); err == nil {
		t.Fatal("refund for unpaid order must fail")
	}
	if _, err := svc.CreateSubscriptionRefundRequest(merchant.ID, dto.MerchantSubscriptionRefundRequest{OrderNo: otherPaid.OrderNo, Scenario: "voluntary_stop", Reason: "不再使用"}, actor); err == nil {
		t.Fatal("refund for another merchant's order must fail")
	}
	if _, err := svc.CreateSubscriptionRefundRequest(merchant.ID, dto.MerchantSubscriptionRefundRequest{OrderNo: paid.OrderNo, Scenario: "bogus", Reason: "不再使用"}, actor); err == nil {
		t.Fatal("refund with invalid scenario must fail")
	}
	if _, err := svc.CreateSubscriptionRefundRequest(merchant.ID, dto.MerchantSubscriptionRefundRequest{OrderNo: paid.OrderNo, Scenario: "voluntary_stop", Reason: "  "}, actor); err == nil {
		t.Fatal("refund without reason must fail")
	}
	if _, err := svc.CreateSubscriptionRefundRequest(merchant.ID, dto.MerchantSubscriptionRefundRequest{OrderNo: paid.OrderNo, Scenario: "other", Reason: strings.Repeat("长", 501)}, actor); err == nil {
		t.Fatal("refund with overlong reason must fail")
	}

	ticket, err := svc.CreateSubscriptionRefundRequest(merchant.ID, dto.MerchantSubscriptionRefundRequest{OrderNo: paid.OrderNo, Scenario: "system_failure", Reason: "系统持续故障无法使用"}, actor)
	if err != nil || ticket.Status != "open" || !strings.Contains(ticket.Content, "提交申请不自动退款") || !strings.Contains(ticket.Content, "原支付路径或双方确认的方式退还") {
		t.Fatalf("refund request failed: %+v %v", ticket, err)
	}
	if _, err := svc.CreateSubscriptionRefundRequest(merchant.ID, dto.MerchantSubscriptionRefundRequest{OrderNo: paid.OrderNo, Scenario: "other", Reason: "重复申请"}, actor); err == nil {
		t.Fatal("duplicate open refund request must fail")
	}
	// In-progress also blocks; resolved allows a fresh application.
	if err := db.Model(&model.SupportTicket{}).Where("id = ?", ticket.ID).Update("status", "in_progress").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateSubscriptionRefundRequest(merchant.ID, dto.MerchantSubscriptionRefundRequest{OrderNo: paid.OrderNo, Scenario: "other", Reason: "重复申请"}, actor); err == nil {
		t.Fatal("duplicate in-progress refund request must fail")
	}
	if err := db.Model(&model.SupportTicket{}).Where("id = ?", ticket.ID).Update("status", "resolved").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateSubscriptionRefundRequest(merchant.ID, dto.MerchantSubscriptionRefundRequest{OrderNo: paid.OrderNo, Scenario: "other", Reason: "处理后再次申请"}, actor); err != nil {
		t.Fatalf("refund after resolved must be allowed: %v", err)
	}

	rows, err := svc.ListSubscriptionRefundRequests(merchant.ID)
	if err != nil || len(rows) != 2 {
		t.Fatalf("refund list: %d %v", len(rows), err)
	}
	otherRows, err := svc.ListSubscriptionRefundRequests(other.ID)
	if err != nil || len(otherRows) != 0 {
		t.Fatalf("refund list must be tenant isolated: %d %v", len(otherRows), err)
	}
	var audit model.AuditLog
	if err := db.Where("action = ?", "merchant_subscription_refund_requested").Order("id asc").First(&audit).Error; err != nil {
		t.Fatal(err)
	}
	if strings.Contains(audit.Detail, "系统持续故障无法使用") || !strings.Contains(audit.Detail, "system_failure") {
		t.Fatalf("audit must carry scenario but no free-text reason: %s", audit.Detail)
	}
}
