package service

import (
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
)

func paymentMarkAudit() AuditEvent {
	return AuditEvent{
		Actor: AuditActor{ID: 7, Type: "merchant_staff", IP: "192.0.2.71"},
		Input: AuditRecordInput{Action: "merchant_order_payment_mark_reject", TargetType: "order"},
	}
}

func setupPaymentMarkOrder(t *testing.T, orderNo, status string) (*gorm.DB, model.Merchant, model.Order, string) {
	t.Helper()
	db := newOrderBoundaryTestDB(t)
	if err := db.AutoMigrate(&model.AuditLog{}, &model.ReferralCoupon{}, &model.TableSession{}, &model.TableCartItem{}, &model.TableOrderDetail{}, &model.OrderPaymentMarkEvent{}, &model.MerchantPaymentConfig{}); err != nil {
		t.Fatalf("migrate payment mark test schema: %v", err)
	}
	merchant, _, _, order := createSyntheticStoreOrder(t, db, orderNo, status, 1200, nil)
	token := "synthetic-payment-mark-token-" + orderNo
	updates := map[string]interface{}{"customer_access_token_hash": hashCustomerOrderAccessToken(token)}
	if status == "pending" {
		updates["payment_channel"] = "merchant_qr"
		if err := db.Create(&model.MerchantPaymentConfig{
			MerchantID: merchant.ID, Mode: "direct", Status: "enabled", AuditStatus: "approved",
			WechatQRCode: "synthetic-qr",
		}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Model(&model.Order{}).Where("id = ?", order.ID).Updates(updates).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.First(&order, order.ID).Error; err != nil {
		t.Fatal(err)
	}
	return db, merchant, order, token
}

func paymentMarkEvents(t *testing.T, db *gorm.DB, orderID uint) []model.OrderPaymentMarkEvent {
	t.Helper()
	var events []model.OrderPaymentMarkEvent
	if err := db.Where("order_id = ?", orderID).Order("id ASC").Find(&events).Error; err != nil {
		t.Fatal(err)
	}
	return events
}

func reloadOrder(t *testing.T, db *gorm.DB, id uint) model.Order {
	t.Helper()
	var order model.Order
	if err := db.First(&order, id).Error; err != nil {
		t.Fatal(err)
	}
	return order
}

func TestPaymentMarkPendingRejectRemarkAndRestrictedConfirm(t *testing.T) {
	db, merchant, order, token := setupPaymentMarkOrder(t, "SYNTHETIC-PM-PENDING", "pending")
	service := NewOrderService(db)

	marked, err := service.MarkCustomerStoreOrderPaid(order.OrderNo, token)
	if err != nil || marked.Status != "payment_confirming" || marked.PaymentMarkCycle != 1 || marked.PaymentMarkPreviousStatus != "pending" {
		t.Fatalf("mark: %+v err=%v", marked, err)
	}
	// Repeat mark is idempotent: no second event.
	if _, err := service.MarkCustomerStoreOrderPaid(order.OrderNo, token); err != nil {
		t.Fatal(err)
	}
	if events := paymentMarkEvents(t, db, order.ID); len(events) != 1 || events[0].EventType != "marked" {
		t.Fatalf("events after repeat mark: %+v", events)
	}

	rejected, err := service.RejectMerchantOrderPaymentMark(merchant.ID, order.ID,
		dto.RejectPaymentMarkRequest{ReasonCode: "not_received", ReasonNote: "synthetic note"}, paymentMarkAudit())
	if err != nil || rejected.Status != "pending" || rejected.PaidAt != nil || rejected.PaymentMarkDeadlineAt == nil {
		t.Fatalf("reject: %+v err=%v", rejected, err)
	}
	// Repeat reject is idempotent even with a different reason.
	if _, err := service.RejectMerchantOrderPaymentMark(merchant.ID, order.ID,
		dto.RejectPaymentMarkRequest{ReasonCode: "other"}, paymentMarkAudit()); err != nil {
		t.Fatal(err)
	}
	events := paymentMarkEvents(t, db, order.ID)
	if len(events) != 2 || events[1].ReasonCode != "not_received" {
		t.Fatalf("events after repeat reject: %+v", events)
	}
	var audits int64
	db.Model(&model.AuditLog{}).Where("action = ?", "merchant_order_payment_mark_reject").Count(&audits)
	if audits != 1 {
		t.Fatalf("reject audits=%d want 1", audits)
	}
	// Current-cycle derivation returns the rejection.
	current, err := service.CurrentPaymentMarkRejection(rejected)
	if err != nil || current == nil || current.ReasonCode != "not_received" {
		t.Fatalf("current rejection: %+v err=%v", current, err)
	}

	// Merchant finds the money: restricted confirm on pending succeeds.
	confirmed, err := service.ConfirmMerchantOrderPayment(merchant.ID, order.ID, AuditEvent{
		Actor: AuditActor{ID: 7, Type: "merchant_staff"},
		Input: AuditRecordInput{Action: "merchant_order_payment_confirm", TargetType: "order"},
	})
	if err != nil || confirmed.PaidAt == nil || confirmed.Status != "received" ||
		confirmed.PaymentMarkPreviousStatus != "" || confirmed.PaymentMarkDeadlineAt != nil || confirmed.PaymentMarkCycle != 1 {
		t.Fatalf("restricted confirm: %+v err=%v", confirmed, err)
	}
	events = paymentMarkEvents(t, db, order.ID)
	if len(events) != 3 || events[2].EventType != "confirmed" || events[2].StatusBefore != "pending" {
		t.Fatalf("events after restricted confirm: %+v", events)
	}
	// Repeat confirm idempotent, no second confirmed event/payment.
	if _, err := service.ConfirmMerchantOrderPayment(merchant.ID, order.ID); err != nil {
		t.Fatal(err)
	}
	if events := paymentMarkEvents(t, db, order.ID); len(events) != 3 {
		t.Fatalf("events after repeat confirm: %+v", events)
	}
}

func TestPaymentMarkSecondCycleOldRejectionDoesNotAuthorise(t *testing.T) {
	db, merchant, order, token := setupPaymentMarkOrder(t, "SYNTHETIC-PM-CYCLE2", "pending")
	service := NewOrderService(db)
	if _, err := service.MarkCustomerStoreOrderPaid(order.OrderNo, token); err != nil {
		t.Fatal(err)
	}
	if _, err := service.RejectMerchantOrderPaymentMark(merchant.ID, order.ID,
		dto.RejectPaymentMarkRequest{ReasonCode: "not_received"}, paymentMarkAudit()); err != nil {
		t.Fatal(err)
	}
	remarked, err := service.MarkCustomerStoreOrderPaid(order.OrderNo, token)
	if err != nil || remarked.PaymentMarkCycle != 2 || remarked.PaymentMarkDeadlineAt != nil {
		t.Fatalf("remark: %+v err=%v", remarked, err)
	}
	// Old cycle rejection no longer shows as current.
	if current, err := service.CurrentPaymentMarkRejection(remarked); err != nil || current != nil {
		t.Fatalf("stale rejection shown: %+v err=%v", current, err)
	}
	if _, err := service.RejectMerchantOrderPaymentMark(merchant.ID, order.ID,
		dto.RejectPaymentMarkRequest{ReasonCode: "amount_mismatch"}, paymentMarkAudit()); err != nil {
		t.Fatal(err)
	}
	currentOrder := reloadOrder(t, db, order.ID)
	current, err := service.CurrentPaymentMarkRejection(&currentOrder)
	if err != nil || current == nil || current.Cycle != 2 || current.ReasonCode != "amount_mismatch" {
		t.Fatalf("cycle2 rejection: %+v err=%v", current, err)
	}
	confirmed, err := service.ConfirmMerchantOrderPayment(merchant.ID, order.ID)
	if err != nil || confirmed.PaidAt == nil || confirmed.PaymentMarkCycle != 2 {
		t.Fatalf("cycle2 restricted confirm: %+v err=%v", confirmed, err)
	}
	events := paymentMarkEvents(t, db, order.ID)
	if len(events) != 5 {
		t.Fatalf("events=%d want 5: %+v", len(events), events)
	}
}

func TestPaymentMarkSubmittedAndPreparingRejectRestore(t *testing.T) {
	for _, status := range []string{"submitted", "preparing"} {
		db, merchant, order, token := setupPaymentMarkOrder(t, "SYNTHETIC-PM-"+strings.ToUpper(status), status)
		service := NewOrderService(db)
		if _, err := service.MarkCustomerStoreOrderPaid(order.OrderNo, token); err != nil {
			t.Fatalf("%s mark: %v", status, err)
		}
		rejected, err := service.RejectMerchantOrderPaymentMark(merchant.ID, order.ID,
			dto.RejectPaymentMarkRequest{ReasonCode: "wrong_account"}, paymentMarkAudit())
		if err != nil || rejected.Status != status || rejected.PaymentMarkDeadlineAt != nil {
			t.Fatalf("%s reject: %+v err=%v", status, rejected, err)
		}
		// Merchant then verifies arrival and confirms from the restored
		// status (existing whitelist), writing a confirmed event.
		confirmed, err := service.ConfirmMerchantOrderPayment(merchant.ID, order.ID)
		if err != nil || confirmed.PaidAt == nil {
			t.Fatalf("%s confirm after reject: %+v err=%v", status, confirmed, err)
		}
		events := paymentMarkEvents(t, db, order.ID)
		if len(events) != 3 || events[2].EventType != "confirmed" || events[2].StatusBefore != status {
			t.Fatalf("%s events: %+v", status, events)
		}
	}
}

func TestPaymentMarkNormalConfirmAndLegacyAndPlainPending(t *testing.T) {
	// Normal payment_confirming confirm writes confirmed.
	db, merchant, order, token := setupPaymentMarkOrder(t, "SYNTHETIC-PM-NORMAL", "submitted")
	service := NewOrderService(db)
	if _, err := service.MarkCustomerStoreOrderPaid(order.OrderNo, token); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ConfirmMerchantOrderPayment(merchant.ID, order.ID); err != nil {
		t.Fatal(err)
	}
	if events := paymentMarkEvents(t, db, order.ID); len(events) != 2 || events[1].EventType != "confirmed" {
		t.Fatalf("normal confirm events: %+v", events)
	}

	// Legacy payment_confirming (cycle 0): confirm works, no event;
	// reject is safely refused.
	db2, merchant2, legacy, _ := setupPaymentMarkOrder(t, "SYNTHETIC-PM-LEGACY", "payment_confirming")
	service2 := NewOrderService(db2)
	if _, err := service2.RejectMerchantOrderPaymentMark(merchant2.ID, legacy.ID,
		dto.RejectPaymentMarkRequest{ReasonCode: "not_received"}, paymentMarkAudit()); err == nil {
		t.Fatal("legacy reject must be refused")
	}
	if _, err := service2.ConfirmMerchantOrderPayment(merchant2.ID, legacy.ID); err != nil {
		t.Fatalf("legacy confirm: %v", err)
	}
	if events := paymentMarkEvents(t, db2, legacy.ID); len(events) != 0 {
		t.Fatalf("legacy events fabricated: %+v", events)
	}

	// Plain pending without a mark cycle cannot confirm.
	db3, merchant3, plain, _ := setupPaymentMarkOrder(t, "SYNTHETIC-PM-PLAIN", "pending")
	if _, err := NewOrderService(db3).ConfirmMerchantOrderPayment(merchant3.ID, plain.ID); err == nil ||
		!strings.Contains(err.Error(), "尚未标记付款") {
		t.Fatalf("plain pending confirm err=%v", err)
	}
	// Projection alone (no events) must not authorise either.
	if err := db3.Model(&model.Order{}).Where("id = ?", plain.ID).Updates(map[string]interface{}{
		"payment_mark_previous_status": "pending", "payment_mark_cycle": 1,
		"payment_mark_deadline_at": time.Now().Add(time.Minute),
	}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := NewOrderService(db3).ConfirmMerchantOrderPayment(merchant3.ID, plain.ID); err == nil {
		t.Fatal("projection-only restricted confirm must be refused")
	}
}

func TestPaymentMarkRejectGuards(t *testing.T) {
	db, merchant, order, token := setupPaymentMarkOrder(t, "SYNTHETIC-PM-GUARD", "submitted")
	service := NewOrderService(db)
	if _, err := service.MarkCustomerStoreOrderPaid(order.OrderNo, token); err != nil {
		t.Fatal(err)
	}
	// Cross-merchant reject refused.
	if _, err := service.RejectMerchantOrderPaymentMark(merchant.ID+999, order.ID,
		dto.RejectPaymentMarkRequest{ReasonCode: "not_received"}, paymentMarkAudit()); err == nil {
		t.Fatal("cross-merchant reject must fail")
	}
	// Invalid reason refused.
	if _, err := service.RejectMerchantOrderPaymentMark(merchant.ID, order.ID,
		dto.RejectPaymentMarkRequest{ReasonCode: "bogus"}, paymentMarkAudit()); err == nil {
		t.Fatal("invalid reason must fail")
	}
	// Existing success payment record blocks reject.
	if err := db.Create(&model.PaymentRecord{OrderID: order.ID, PaymentChannel: "alipay",
		TransactionNo: "SYNTHETIC-PM-TXN-1", Amount: 1200, Status: "success"}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := service.RejectMerchantOrderPaymentMark(merchant.ID, order.ID,
		dto.RejectPaymentMarkRequest{ReasonCode: "not_received"}, paymentMarkAudit()); err == nil {
		t.Fatal("reject with success payment record must fail")
	}
	if got := reloadOrder(t, db, order.ID); got.Status != "payment_confirming" {
		t.Fatalf("blocked reject mutated order: %q", got.Status)
	}
}

func TestPaymentMarkCancelGuards(t *testing.T) {
	// Customer cancel blocked by unclear payment record; normal cancel ok.
	db, _, order, token := setupPaymentMarkOrder(t, "SYNTHETIC-PM-CANCEL", "pending")
	service := NewOrderService(db)
	if err := db.Create(&model.PaymentRecord{OrderID: order.ID, PaymentChannel: "alipay",
		TransactionNo: "SYNTHETIC-PM-TXN-2", Amount: 1200, Status: "processing"}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := service.CancelCustomerStoreOrder(order.OrderNo, token); err == nil {
		t.Fatal("customer cancel with processing payment must fail")
	}
	if got := reloadOrder(t, db, order.ID); got.Status != "pending" {
		t.Fatalf("blocked cancel mutated order: %q", got.Status)
	}
	if err := db.Model(&model.PaymentRecord{}).Where("order_id = ?", order.ID).
		Update("status", "failed").Error; err != nil {
		t.Fatal(err)
	}
	cancelled, err := service.CancelCustomerStoreOrder(order.OrderNo, token)
	if err != nil || cancelled.Status != "closed" {
		t.Fatalf("normal cancel after failed payment: %+v err=%v", cancelled, err)
	}

	// Generic cancel: PaidAt-set pending anomaly and refund facts block.
	db2 := newOrderBoundaryTestDB(t)
	if err := db2.AutoMigrate(&model.ReferralCoupon{}); err != nil {
		t.Fatal(err)
	}
	user := model.User{Email: "pm-cancel@example.invalid", Role: "user", Status: "active"}
	if err := db2.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	paidAt := time.Now()
	anomaly := model.Order{OrderNo: "SYNTHETIC-PM-CANCEL-PAID", OrderType: "user_membership",
		UserID: &user.ID, TotalAmount: 1000, Amount: 1000, Status: "pending", PaidAt: &paidAt}
	if err := db2.Create(&anomaly).Error; err != nil {
		t.Fatal(err)
	}
	if err := NewOrderService(db2).CancelOrder(user.ID, anomaly.OrderNo); err == nil {
		t.Fatal("generic cancel of PaidAt-set pending order must fail")
	}
	normal := model.Order{OrderNo: "SYNTHETIC-PM-CANCEL-OK", OrderType: "user_membership",
		UserID: &user.ID, TotalAmount: 1000, Amount: 1000, Status: "pending"}
	if err := db2.Create(&normal).Error; err != nil {
		t.Fatal(err)
	}
	if err := NewOrderService(db2).CancelOrder(user.ID, normal.OrderNo); err != nil {
		t.Fatalf("normal generic cancel: %v", err)
	}
}

func TestPaymentMarkRejectedPendingExpiryWindow(t *testing.T) {
	db, merchant, order, token := setupPaymentMarkOrder(t, "SYNTHETIC-PM-EXPIRY", "pending")
	service := NewOrderService(db)
	// Age the order beyond the creation window, then mark+reject: the
	// fresh deadline, not CreatedAt, governs expiry.
	if err := db.Model(&model.Order{}).Where("id = ?", order.ID).
		Update("created_at", time.Now().Add(-time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	// PublicOrderDetail would expire it before marking; simulate the
	// mark having happened inside the original window by marking via
	// a fresh created_at, then ageing again after rejection.
	if err := db.Model(&model.Order{}).Where("id = ?", order.ID).
		Update("created_at", time.Now()).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := service.MarkCustomerStoreOrderPaid(order.OrderNo, token); err != nil {
		t.Fatal(err)
	}
	rejected, err := service.RejectMerchantOrderPaymentMark(merchant.ID, order.ID,
		dto.RejectPaymentMarkRequest{ReasonCode: "not_received"}, paymentMarkAudit())
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.Order{}).Where("id = ?", order.ID).
		Update("created_at", time.Now().Add(-time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	// Inside the re-payment window: sweep must not close it.
	if count, err := service.ExpireUnpaidCheckoutOrders(time.Now()); err != nil || count != 0 {
		t.Fatalf("expiry inside window count=%d err=%v", count, err)
	}
	if got := reloadOrder(t, db, order.ID); got.Status != "pending" {
		t.Fatalf("order closed inside re-payment window: %q", got.Status)
	}
	// Past the deadline with clear money state: sweep closes it and
	// clears the projection, keeping the cycle watermark.
	if count, err := service.ExpireUnpaidCheckoutOrders(rejected.PaymentMarkDeadlineAt.Add(time.Second)); err != nil || count != 1 {
		t.Fatalf("expiry past deadline count=%d err=%v", count, err)
	}
	got := reloadOrder(t, db, order.ID)
	if got.Status != "closed" || got.PaymentMarkPreviousStatus != "" || got.PaymentMarkDeadlineAt != nil || got.PaymentMarkCycle != 1 {
		t.Fatalf("expired rejected order: %+v", got)
	}
	if events := paymentMarkEvents(t, db, order.ID); len(events) != 2 {
		t.Fatalf("history lost after expiry: %+v", events)
	}
}

func TestPaymentMarkExpiryBlockedByUnclearMoney(t *testing.T) {
	db, merchant, order, token := setupPaymentMarkOrder(t, "SYNTHETIC-PM-EXPIRY-BLOCK", "pending")
	service := NewOrderService(db)
	if _, err := service.MarkCustomerStoreOrderPaid(order.OrderNo, token); err != nil {
		t.Fatal(err)
	}
	rejected, err := service.RejectMerchantOrderPaymentMark(merchant.ID, order.ID,
		dto.RejectPaymentMarkRequest{ReasonCode: "not_received"}, paymentMarkAudit())
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.PaymentRecord{OrderID: order.ID, PaymentChannel: "alipay",
		TransactionNo: "SYNTHETIC-PM-TXN-3", Amount: 1200, Status: "success"}).Error; err != nil {
		t.Fatal(err)
	}
	if count, err := service.ExpireUnpaidCheckoutOrders(rejected.PaymentMarkDeadlineAt.Add(time.Hour)); err != nil || count != 0 {
		t.Fatalf("blocked expiry count=%d err=%v", count, err)
	}
	if got := reloadOrder(t, db, order.ID); got.Status != "pending" {
		t.Fatalf("unclear-money order closed by expiry: %q", got.Status)
	}
	// Restricted confirm also refuses while the unclear record exists.
	if _, err := service.ConfirmMerchantOrderPayment(merchant.ID, order.ID); err == nil {
		t.Fatal("restricted confirm with success payment record must fail")
	}
}

func TestPaymentMarkConcurrentRejectAndConfirmStayConsistent(t *testing.T) {
	db, merchant, order, token := setupPaymentMarkOrder(t, "SYNTHETIC-PM-CONCURRENT", "pending")
	service := NewOrderService(db)
	if _, err := service.MarkCustomerStoreOrderPaid(order.OrderNo, token); err != nil {
		t.Fatal(err)
	}
	// SQLite has no row locks; a single connection serialises the two
	// transactions the way InnoDB row locks would. Real MySQL
	// concurrency remains a pre-deployment verification item.
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	done := make(chan error, 2)
	go func() {
		_, err := service.RejectMerchantOrderPaymentMark(merchant.ID, order.ID,
			dto.RejectPaymentMarkRequest{ReasonCode: "not_received"}, paymentMarkAudit())
		done <- err
	}()
	go func() {
		_, err := service.ConfirmMerchantOrderPayment(merchant.ID, order.ID)
		done <- err
	}()
	<-done
	<-done
	got := reloadOrder(t, db, order.ID)
	events := paymentMarkEvents(t, db, order.ID)
	// Either confirm won outright ([marked,confirmed]) or reject won
	// first and the restricted confirm followed
	// ([marked,rejected,confirmed]). Never a duplicate or torn chain.
	sequence := paymentMarkChainTypes(events)
	if got.PaidAt == nil || (sequence != "marked,confirmed" && sequence != "marked,rejected,confirmed") {
		t.Fatalf("concurrent outcome inconsistent: status=%q paidAt=%v events=%s", got.Status, got.PaidAt, sequence)
	}
	var payments int64
	db.Model(&model.PaymentRecord{}).Where("order_id = ? AND status = ?", order.ID, "success").Count(&payments)
	if payments != 1 {
		t.Fatalf("success payment records=%d want 1", payments)
	}
}

func TestPaymentMarkSubmittedRejectAcceptThenConfirm(t *testing.T) {
	db, merchant, order, token := setupPaymentMarkOrder(t, "SYNTHETIC-PM-ACCEPTED", "submitted")
	service := NewOrderService(db)
	// Deferred-settlement orders carry the submitted operation log;
	// that is what legally lets the merchant accept before payment.
	if err := db.Model(&model.Order{}).Where("id = ?", order.ID).
		Update("operation_logs", service.appendOrderLog("", "submitted", "顾客已提交订单，稍后结算")).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := service.MarkCustomerStoreOrderPaid(order.OrderNo, token); err != nil {
		t.Fatal(err)
	}
	rejected, err := service.RejectMerchantOrderPaymentMark(merchant.ID, order.ID,
		dto.RejectPaymentMarkRequest{ReasonCode: "not_received"}, paymentMarkAudit())
	if err != nil || rejected.Status != "submitted" {
		t.Fatalf("reject: %+v err=%v", rejected, err)
	}
	if err := service.AcceptMerchantOrder(merchant.ID, order.ID); err != nil {
		t.Fatalf("accept after reject: %v", err)
	}
	if got := reloadOrder(t, db, order.ID); got.Status != "accepted" || got.PaidAt != nil {
		t.Fatalf("accepted unpaid order: %+v", got)
	}
	confirmAudit := AuditEvent{
		Actor: AuditActor{ID: 7, Type: "merchant_staff"},
		Input: AuditRecordInput{Action: "merchant_order_payment_confirm", TargetType: "order"},
	}
	confirmed, err := service.ConfirmMerchantOrderPayment(merchant.ID, order.ID, confirmAudit)
	if err != nil || confirmed.PaidAt == nil || confirmed.Status != "accepted" ||
		confirmed.PaymentMarkPreviousStatus != "" || confirmed.PaymentMarkDeadlineAt != nil ||
		confirmed.PaymentMarkCycle != 1 {
		t.Fatalf("confirm from accepted: %+v err=%v", confirmed, err)
	}
	events := paymentMarkEvents(t, db, order.ID)
	if len(events) != 3 || events[2].EventType != "confirmed" ||
		events[2].PreviousStatus != "submitted" ||
		events[2].StatusBefore != "accepted" || events[2].StatusAfter != "accepted" ||
		events[2].AmountCents != order.TotalAmount || events[2].Cycle != 1 {
		t.Fatalf("confirmed event from accepted: %+v", events)
	}
	// The recorded chain must itself validate as a legal history.
	if err := validatePaymentMarkChain(confirmed, events); err != nil {
		t.Fatalf("accepted confirmed chain must validate: %v", err)
	}
	var payments, audits int64
	db.Model(&model.PaymentRecord{}).Where("order_id = ? AND status = ?", order.ID, "success").Count(&payments)
	db.Model(&model.AuditLog{}).Where("action = ?", "merchant_order_payment_confirm").Count(&audits)
	if payments != 1 || audits != 1 {
		t.Fatalf("payments=%d audits=%d want 1/1", payments, audits)
	}
	// Repeat confirm stays idempotent: no second event/payment/audit.
	if _, err := service.ConfirmMerchantOrderPayment(merchant.ID, order.ID, confirmAudit); err != nil {
		t.Fatal(err)
	}
	db.Model(&model.PaymentRecord{}).Where("order_id = ? AND status = ?", order.ID, "success").Count(&payments)
	db.Model(&model.AuditLog{}).Where("action = ?", "merchant_order_payment_confirm").Count(&audits)
	if events := paymentMarkEvents(t, db, order.ID); len(events) != 3 || payments != 1 || audits != 1 {
		t.Fatalf("repeat confirm duplicated records: events=%d payments=%d audits=%d", len(events), payments, audits)
	}
}

func TestPaymentMarkAcceptedConfirmRejectsOtherSources(t *testing.T) {
	// preparing/pending sources can never legally reach accepted with
	// an unclosed cycle; a tampered status must fail closed.
	for _, status := range []string{"preparing", "pending"} {
		db, merchant, order, token := setupPaymentMarkOrder(t, "SYNTHETIC-PM-ACCEPTED-"+strings.ToUpper(status), status)
		service := NewOrderService(db)
		if _, err := service.MarkCustomerStoreOrderPaid(order.OrderNo, token); err != nil {
			t.Fatalf("%s mark: %v", status, err)
		}
		if _, err := service.RejectMerchantOrderPaymentMark(merchant.ID, order.ID,
			dto.RejectPaymentMarkRequest{ReasonCode: "not_received"}, paymentMarkAudit()); err != nil {
			t.Fatalf("%s reject: %v", status, err)
		}
		if err := db.Model(&model.Order{}).Where("id = ?", order.ID).
			Update("status", "accepted").Error; err != nil {
			t.Fatal(err)
		}
		if _, err := service.ConfirmMerchantOrderPayment(merchant.ID, order.ID); err == nil {
			t.Fatalf("%s-source accepted confirm must be refused", status)
		}
		if got := reloadOrder(t, db, order.ID); got.PaidAt != nil {
			t.Fatalf("%s-source refused confirm mutated order: %+v", status, got)
		}
		if events := paymentMarkEvents(t, db, order.ID); len(events) != 2 {
			t.Fatalf("%s-source refused confirm wrote events: %+v", status, events)
		}
		var payments int64
		db.Model(&model.PaymentRecord{}).Where("order_id = ?", order.ID).Count(&payments)
		if payments != 0 {
			t.Fatalf("%s-source refused confirm wrote payment records: %d", status, payments)
		}
	}
}

func TestPaymentMarkDeadlineProjectionConsistency(t *testing.T) {
	// Pending source: missing projection deadline refuses derivation
	// and repeat-reject replay.
	db, merchant, order, token := setupPaymentMarkOrder(t, "SYNTHETIC-PM-DEADLINE-MISSING", "pending")
	service := NewOrderService(db)
	if _, err := service.MarkCustomerStoreOrderPaid(order.OrderNo, token); err != nil {
		t.Fatal(err)
	}
	rejected, err := service.RejectMerchantOrderPaymentMark(merchant.ID, order.ID,
		dto.RejectPaymentMarkRequest{ReasonCode: "not_received"}, paymentMarkAudit())
	if err != nil || rejected.PaymentMarkDeadlineAt == nil {
		t.Fatalf("reject: %+v err=%v", rejected, err)
	}
	if err := db.Model(&model.Order{}).Where("id = ?", order.ID).
		Update("payment_mark_deadline_at", nil).Error; err != nil {
		t.Fatal(err)
	}
	tampered := reloadOrder(t, db, order.ID)
	if current, err := service.CurrentPaymentMarkRejection(&tampered); err == nil || current != nil {
		t.Fatalf("missing deadline projection must refuse derivation: %+v err=%v", current, err)
	}
	if _, err := service.RejectMerchantOrderPaymentMark(merchant.ID, order.ID,
		dto.RejectPaymentMarkRequest{ReasonCode: "not_received"}, paymentMarkAudit()); err == nil {
		t.Fatal("repeat reject with missing deadline projection must fail closed")
	}
	if events := paymentMarkEvents(t, db, order.ID); len(events) != 2 {
		t.Fatalf("refused repeat reject wrote events: %+v", events)
	}

	// Pending source: wrong projection deadline also refuses both.
	wrong := rejected.PaymentMarkDeadlineAt.Add(time.Hour)
	if err := db.Model(&model.Order{}).Where("id = ?", order.ID).
		Update("payment_mark_deadline_at", wrong).Error; err != nil {
		t.Fatal(err)
	}
	tampered = reloadOrder(t, db, order.ID)
	if current, err := service.CurrentPaymentMarkRejection(&tampered); err == nil || current != nil {
		t.Fatalf("wrong deadline projection must refuse derivation: %+v err=%v", current, err)
	}
	if _, err := service.RejectMerchantOrderPaymentMark(merchant.ID, order.ID,
		dto.RejectPaymentMarkRequest{ReasonCode: "other"}, paymentMarkAudit()); err == nil {
		t.Fatal("repeat reject with wrong deadline projection must fail closed")
	}

	// Submitted source: both deadlines must stay nil; a stray
	// projection deadline refuses derivation and repeat reject,
	// while the consistent state derives normally.
	db2, merchant2, order2, token2 := setupPaymentMarkOrder(t, "SYNTHETIC-PM-DEADLINE-SUBMITTED", "submitted")
	service2 := NewOrderService(db2)
	if _, err := service2.MarkCustomerStoreOrderPaid(order2.OrderNo, token2); err != nil {
		t.Fatal(err)
	}
	rejected2, err := service2.RejectMerchantOrderPaymentMark(merchant2.ID, order2.ID,
		dto.RejectPaymentMarkRequest{ReasonCode: "amount_mismatch"}, paymentMarkAudit())
	if err != nil {
		t.Fatal(err)
	}
	if current, err := service2.CurrentPaymentMarkRejection(rejected2); err != nil || current == nil ||
		current.ReasonCode != "amount_mismatch" {
		t.Fatalf("consistent submitted rejection must derive: %+v err=%v", current, err)
	}
	if err := db2.Model(&model.Order{}).Where("id = ?", order2.ID).
		Update("payment_mark_deadline_at", time.Now().Add(time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	tampered2 := reloadOrder(t, db2, order2.ID)
	if current, err := service2.CurrentPaymentMarkRejection(&tampered2); err == nil || current != nil {
		t.Fatalf("stray deadline projection must refuse derivation: %+v err=%v", current, err)
	}
	if _, err := service2.RejectMerchantOrderPaymentMark(merchant2.ID, order2.ID,
		dto.RejectPaymentMarkRequest{ReasonCode: "amount_mismatch"}, paymentMarkAudit()); err == nil {
		t.Fatal("repeat reject with stray deadline projection must fail closed")
	}
	if events := paymentMarkEvents(t, db2, order2.ID); len(events) != 2 {
		t.Fatalf("refused repeat reject wrote events: %+v", events)
	}
}
