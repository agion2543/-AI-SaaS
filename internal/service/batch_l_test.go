package service

import (
	"testing"
	"time"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
)

// Batch L item 1: repeat subscription order creation reuses the
// unexpired pending order instead of minting a second payable one.
func TestBatchLSubscriptionOrderCreateIsIdempotent(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	merchant, plan, first := createMerchantSubscriptionTestFixture(t, db)
	second, err := NewMerchantService(nil, db).CreateSubscriptionOrder(0, merchant.ID,
		dto.CreateMerchantSubscriptionOrderRequest{PlanID: plan.ID, PaymentChannel: "platform_qr"})
	if err != nil {
		t.Fatalf("repeat create: %v", err)
	}
	if second.ID != first.ID || second.OrderNo != first.OrderNo {
		t.Fatalf("repeat create minted a new order: first=%d second=%d", first.ID, second.ID)
	}
	var count int64
	if err := db.Model(&model.Order{}).Where("merchant_id = ? AND order_type = ?", merchant.ID, "merchant_subscription").Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("subscription orders = %d, want 1", count)
	}
}

// Batch L item 1: once marked paid, the 10-minute expiry sweep must
// not close the subscription order awaiting platform confirmation.
func TestBatchLMarkedSubscriptionOrderDoesNotExpire(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	merchant, _, order := createMerchantSubscriptionTestFixture(t, db)
	if _, err := NewMerchantService(nil, db).MarkSubscriptionOrderPaid(merchant.ID, order.OrderNo); err != nil {
		t.Fatalf("mark paid: %v", err)
	}
	old := time.Now().Add(-time.Hour)
	if err := db.Model(&model.Order{}).Where("id = ?", order.ID).Update("created_at", old).Error; err != nil {
		t.Fatal(err)
	}
	closed, err := NewOrderService(db).ExpireUnpaidCheckoutOrders(time.Now())
	if err != nil {
		t.Fatalf("expiry sweep: %v", err)
	}
	if closed != 0 {
		t.Fatalf("sweep closed %d marked subscription orders, want 0", closed)
	}
	var stored model.Order
	if err := db.First(&stored, order.ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.Status != "pending" {
		t.Fatalf("marked order status = %q, want pending awaiting confirmation", stored.Status)
	}
	if CheckoutOrderExpireTime(&stored) != nil {
		t.Fatal("marked subscription order must have no checkout deadline")
	}
}

// Batch L item 4: confirmation requires the full evidence chain and
// an actual amount equal to the plan price; the operator is recorded.
func TestBatchLSubscriptionConfirmRequiresEvidence(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	if err := db.AutoMigrate(&model.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	_, _, order := createMerchantSubscriptionTestFixture(t, db)
	service := NewOrderService(db)
	if _, err := service.ConfirmMerchantSubscriptionPayment(order.ID, SubscriptionPaymentEvidence{}); err == nil {
		t.Fatal("confirmation without evidence succeeded")
	}
	mismatch := validSubscriptionEvidence(order)
	mismatch.ActualAmountCents = order.TotalAmount - 100
	if _, err := service.ConfirmMerchantSubscriptionPayment(order.ID, mismatch); err == nil {
		t.Fatal("confirmation with mismatched actual amount succeeded")
	}
	var payments int64
	if err := db.Model(&model.PaymentRecord{}).Where("order_id = ?", order.ID).Count(&payments).Error; err != nil {
		t.Fatal(err)
	}
	if payments != 0 {
		t.Fatalf("rejected confirmations wrote %d payment records", payments)
	}
	actor := AuditEvent{Actor: AuditActor{ID: 7, Type: "super_admin"}, Input: AuditRecordInput{Action: "merchant_subscription_payment_confirm"}}
	if _, err := service.ConfirmMerchantSubscriptionPayment(order.ID, validSubscriptionEvidence(order), actor); err != nil {
		t.Fatalf("confirm with evidence: %v", err)
	}
	var payment model.PaymentRecord
	if err := db.Where("order_id = ?", order.ID).First(&payment).Error; err != nil {
		t.Fatal(err)
	}
	if payment.EvidenceNote == "" || payment.ActualAmountCents != order.TotalAmount ||
		payment.PaymentChannel != "alipay" || payment.EvidencePaidAt == nil ||
		payment.OperatorID != 7 || payment.OperatorRole != "super_admin" {
		t.Fatalf("evidence not recorded on payment: %+v", payment)
	}
}

// Batch L item 4: merchant history exposes orders with confirmation
// evidence, scoped to the merchant.
func TestBatchLSubscriptionOrderHistory(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	merchant, _, order := createMerchantSubscriptionTestFixture(t, db)
	if _, err := NewOrderService(db).ConfirmMerchantSubscriptionPayment(order.ID, validSubscriptionEvidence(order)); err != nil {
		t.Fatal(err)
	}
	history, err := NewMerchantService(nil, db).SubscriptionOrderHistory(merchant.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 || history[0]["order_no"] != order.OrderNo || history[0]["status"] != "paid" {
		t.Fatalf("history = %+v", history)
	}
	confirmation, ok := history[0]["confirmation"].(map[string]interface{})
	if !ok || confirmation["actual_amount_cents"] != order.TotalAmount || confirmation["channel"] != "alipay" {
		t.Fatalf("confirmation evidence missing: %+v", history[0]["confirmation"])
	}
	other, err := NewMerchantService(nil, db).SubscriptionOrderHistory(merchant.ID + 999)
	if err != nil || len(other) != 0 {
		t.Fatalf("other merchant history = %+v err=%v", other, err)
	}
}

// Batch L item 3: account_type is required on save and persisted.
func TestBatchLPaymentConfigRequiresAccountType(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	if err := db.AutoMigrate(&model.MerchantPaymentConfig{}, &model.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	merchant := &model.Merchant{Name: "收款类型测试商家", Status: "active", SubscriptionStatus: "free"}
	if err := db.Create(merchant).Error; err != nil {
		t.Fatal(err)
	}
	svc := NewMerchantService(nil, db)
	audit := AuditEvent{Actor: AuditActor{ID: merchant.ID, Type: "merchant_admin"}, Input: AuditRecordInput{Action: "merchant_payment_config_save"}}
	base := dto.SaveMerchantPaymentConfigRequest{
		Channel: "alipay", AccountName: "合成门店", AccountNo: "synthetic",
		AlipayQRCode: "https://example.invalid/qr", ContactPhone: "13800000002",
	}
	if _, err := svc.SavePaymentConfig(merchant.ID, base, audit); err == nil {
		t.Fatal("save without account_type succeeded")
	}
	base.AccountType = "personal"
	saved, err := svc.SavePaymentConfig(merchant.ID, base, audit)
	if err != nil {
		t.Fatalf("save with account_type: %v", err)
	}
	if saved.AccountType != "personal" {
		t.Fatalf("account_type = %q", saved.AccountType)
	}
}
