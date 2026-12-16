package service

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
)

// seedFullRefundForClose records a consistent full refund so a paid order
// may be closed under the money gate.
func seedFullRefundForClose(t *testing.T, db *gorm.DB, merchantID uint, order model.Order) {
	t.Helper()
	rec := model.RefundRecord{
		OrderID: order.ID, MerchantID: &merchantID, StoreID: order.StoreID,
		RefundNo: fmt.Sprintf("RF-CLOSE-%d", order.ID), Amount: order.TotalAmount,
		Reason: "test full refund", Status: "success",
	}
	if err := db.Create(&rec).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("UPDATE orders SET refunded_amount = ?, refund_status = 'full' WHERE id = ?", order.TotalAmount, order.ID).Error; err != nil {
		t.Fatal(err)
	}
}

func closeGateOrder(t *testing.T, db *gorm.DB, no, status string, amount int64, paid bool) (model.Merchant, model.Order) {
	t.Helper()
	var paidAt *time.Time
	if paid {
		now := time.Now()
		paidAt = &now
	}
	merchant, _, _, order := createSyntheticStoreOrder(t, db, no, status, amount, paidAt)
	return merchant, order
}

func orderStatus(t *testing.T, db *gorm.DB, id uint) model.Order {
	t.Helper()
	var o model.Order
	if err := db.First(&o, id).Error; err != nil {
		t.Fatal(err)
	}
	return o
}

func TestCloseMerchantOrderMoneyGate(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	if err := db.AutoMigrate(&model.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	svc := NewOrderService(db)
	audit := AuditEvent{Actor: AuditActor{ID: 9, Type: "merchant_admin"}, Input: AuditRecordInput{Action: "merchant_order_close", TargetType: "order"}}

	// Unpaid closes; reject reason lands in operation log + audit result.
	m1, unpaid := closeGateOrder(t, db, "GATE-UNPAID", "submitted", 1000, false)
	if err := svc.CloseMerchantOrder(m1.ID, unpaid.ID, dto.CloseMerchantOrderRequest{Action: "reject", Reason: "今日已打烊"}, audit); err != nil {
		t.Fatalf("unpaid reject: %v", err)
	}
	got := orderStatus(t, db, unpaid.ID)
	if got.Status != "closed" || !strings.Contains(got.OperationLogs, "商家已拒单，原因：今日已打烊") {
		t.Fatalf("reject log missing: %+v", got)
	}
	var log model.AuditLog
	if err := db.Where("action = ? AND target_id = ?", "merchant_order_close", unpaid.ID).First(&log).Error; err != nil {
		t.Fatal(err)
	}
	if log.ActorID != 9 || log.MerchantID == nil || *log.MerchantID != m1.ID || !strings.Contains(log.Detail, `"result":"rejected"`) {
		t.Fatalf("reject audit mismatch: %+v", log)
	}
	// Duplicate close fails, no second audit.
	if err := svc.CloseMerchantOrder(m1.ID, unpaid.ID, dto.CloseMerchantOrderRequest{}, audit); err == nil {
		t.Fatal("duplicate close must fail")
	}
	var audits int64
	db.Model(&model.AuditLog{}).Where("target_id = ?", unpaid.ID).Count(&audits)
	if audits != 1 {
		t.Fatalf("audit rows=%d want 1", audits)
	}

	cases := []struct {
		name   string
		status string
		paid   bool
		seed   func(m model.Merchant, o model.Order)
	}{
		{"paid-no-refund", "received", true, nil},
		{"paid-accepted", "accepted", true, nil},
		{"payment-confirming", "payment_confirming", false, nil},
		{"partial-refund", "received", true, func(m model.Merchant, o model.Order) {
			db.Create(&model.RefundRecord{OrderID: o.ID, MerchantID: &m.ID, RefundNo: "RF-PART", Amount: 400, Status: "success"})
			db.Exec("UPDATE orders SET refunded_amount=400, refund_status='partial' WHERE id=?", o.ID)
		}},
		{"refund-processing", "received", true, func(m model.Merchant, o model.Order) {
			db.Create(&model.RefundRecord{OrderID: o.ID, MerchantID: &m.ID, RefundNo: "RF-PROC", Amount: 1000, Status: "processing"})
			db.Exec("UPDATE orders SET refund_status='processing' WHERE id=?", o.ID)
		}},
		{"refund-unknown", "received", true, func(m model.Merchant, o model.Order) {
			db.Create(&model.RefundRecord{OrderID: o.ID, MerchantID: &m.ID, RefundNo: "RF-UNK", Amount: 1000, Status: "unknown"})
		}},
		{"refund-pending-review", "received", true, func(m model.Merchant, o model.Order) {
			db.Create(&model.RefundRecord{OrderID: o.ID, MerchantID: &m.ID, RefundNo: "RF-REV", Amount: 1000, Status: "pending_review"})
		}},
		{"inconsistent-refunded-amount", "received", true, func(m model.Merchant, o model.Order) {
			db.Exec("UPDATE orders SET refunded_amount=1000, refund_status='full' WHERE id=?", o.ID)
		}},
		{"unpaid-with-refund-facts", "submitted", false, func(m model.Merchant, o model.Order) {
			db.Exec("UPDATE orders SET refunded_amount=100, refund_status='partial' WHERE id=?", o.ID)
		}},
		{"success-sum-over-total", "received", true, func(m model.Merchant, o model.Order) {
			db.Create(&model.RefundRecord{OrderID: o.ID, MerchantID: &m.ID, RefundNo: "RF-OVER1", Amount: 700, Status: "success"})
			db.Create(&model.RefundRecord{OrderID: o.ID, MerchantID: &m.ID, RefundNo: "RF-OVER2", Amount: 400, Status: "success"})
			db.Exec("UPDATE orders SET refunded_amount=1000, refund_status='full' WHERE id=?", o.ID)
		}},
		{"refunded-amount-over-total", "received", true, func(m model.Merchant, o model.Order) {
			db.Create(&model.RefundRecord{OrderID: o.ID, MerchantID: &m.ID, RefundNo: "RF-OVER3", Amount: 1000, Status: "success"})
			db.Exec("UPDATE orders SET refunded_amount=1100, refund_status='full' WHERE id=?", o.ID)
		}},
		{"both-over-total-and-equal", "received", true, func(m model.Merchant, o model.Order) {
			db.Create(&model.RefundRecord{OrderID: o.ID, MerchantID: &m.ID, RefundNo: "RF-OVER4", Amount: 1100, Status: "success"})
			db.Exec("UPDATE orders SET refunded_amount=1100, refund_status='full' WHERE id=?", o.ID)
		}},
		{"status-none-with-success-record", "received", true, func(m model.Merchant, o model.Order) {
			db.Create(&model.RefundRecord{OrderID: o.ID, MerchantID: &m.ID, RefundNo: "RF-NONE", Amount: 1000, Status: "success"})
			db.Exec("UPDATE orders SET refunded_amount=1000, refund_status='none' WHERE id=?", o.ID)
		}},
		{"status-full-but-insufficient", "received", true, func(m model.Merchant, o model.Order) {
			db.Create(&model.RefundRecord{OrderID: o.ID, MerchantID: &m.ID, RefundNo: "RF-SHORT", Amount: 400, Status: "success"})
			db.Exec("UPDATE orders SET refunded_amount=400, refund_status='full' WHERE id=?", o.ID)
		}},
		{"status-partial-but-full-amount", "received", true, func(m model.Merchant, o model.Order) {
			db.Create(&model.RefundRecord{OrderID: o.ID, MerchantID: &m.ID, RefundNo: "RF-PFULL", Amount: 1000, Status: "success"})
			db.Exec("UPDATE orders SET refunded_amount=1000, refund_status='partial' WHERE id=?", o.ID)
		}},
		{"sum-vs-refunded-mismatch", "received", true, func(m model.Merchant, o model.Order) {
			db.Create(&model.RefundRecord{OrderID: o.ID, MerchantID: &m.ID, RefundNo: "RF-MISM", Amount: 600, Status: "success"})
			db.Exec("UPDATE orders SET refunded_amount=400, refund_status='partial' WHERE id=?", o.ID)
		}},
		{"unknown-order-refund-status", "received", true, func(m model.Merchant, o model.Order) {
			db.Create(&model.RefundRecord{OrderID: o.ID, MerchantID: &m.ID, RefundNo: "RF-UST", Amount: 1000, Status: "success"})
			db.Exec("UPDATE orders SET refunded_amount=1000, refund_status='mystery' WHERE id=?", o.ID)
		}},
		{"processing-status-without-reserved-record", "received", true, func(m model.Merchant, o model.Order) {
			db.Exec("UPDATE orders SET refund_status='processing' WHERE id=?", o.ID)
		}},
		{"negative-refunded-amount", "received", true, func(m model.Merchant, o model.Order) {
			db.Exec("UPDATE orders SET refunded_amount=-1 WHERE id=?", o.ID)
		}},
		{"negative-success-record", "received", true, func(m model.Merchant, o model.Order) {
			db.Create(&model.RefundRecord{OrderID: o.ID, MerchantID: &m.ID, RefundNo: "RF-NEG", Amount: -100, Status: "success"})
		}},
		{"huge-success-record-overflow", "received", true, func(m model.Merchant, o model.Order) {
			db.Create(&model.RefundRecord{OrderID: o.ID, MerchantID: &m.ID, RefundNo: "RF-HUGE", Amount: 9223372036854775807, Status: "success"})
			db.Create(&model.RefundRecord{OrderID: o.ID, MerchantID: &m.ID, RefundNo: "RF-HUGE2", Amount: 9223372036854775807, Status: "success"})
		}},
	}
	for i, tc := range cases {
		m, o := closeGateOrder(t, db, fmt.Sprintf("GATE-%d", i), tc.status, 1000, tc.paid)
		if tc.seed != nil {
			tc.seed(m, o)
		}
		if err := svc.CloseMerchantOrder(m.ID, o.ID, dto.CloseMerchantOrderRequest{}, audit); err == nil {
			t.Fatalf("%s: close must be refused", tc.name)
		}
		if s := orderStatus(t, db, o.ID).Status; s != tc.status {
			t.Fatalf("%s: status changed to %s", tc.name, s)
		}
		var n int64
		db.Model(&model.AuditLog{}).Where("target_id = ?", o.ID).Count(&n)
		if n != 0 {
			t.Fatalf("%s: failed close wrote %d success audits", tc.name, n)
		}
	}

	// Paid + fully refunded (two partial records summing to total) closes,
	// history preserved.
	m2, full := closeGateOrder(t, db, "GATE-FULL", "received", 1000, true)
	db.Create(&model.RefundRecord{OrderID: full.ID, MerchantID: &m2.ID, RefundNo: "RF-F1", Amount: 600, Status: "success"})
	db.Create(&model.RefundRecord{OrderID: full.ID, MerchantID: &m2.ID, RefundNo: "RF-F2", Amount: 400, Status: "success"})
	db.Exec("UPDATE orders SET refunded_amount=1000, refund_status='full' WHERE id=?", full.ID)
	if err := svc.CloseMerchantOrder(m2.ID, full.ID, dto.CloseMerchantOrderRequest{}, audit); err != nil {
		t.Fatalf("full-refund close: %v", err)
	}
	got = orderStatus(t, db, full.ID)
	if got.Status != "closed" || got.PaidAt == nil || got.RefundedAmount != 1000 {
		t.Fatalf("history rewritten: %+v", got)
	}

	// Cross-merchant refused; reject without reason refused; bad action refused.
	m3, other := closeGateOrder(t, db, "GATE-X", "submitted", 1000, false)
	if err := svc.CloseMerchantOrder(m3.ID+9999, other.ID, dto.CloseMerchantOrderRequest{}); err == nil {
		t.Fatal("cross-merchant close must fail")
	}
	if err := svc.CloseMerchantOrder(m3.ID, other.ID, dto.CloseMerchantOrderRequest{Action: "reject"}); err == nil {
		t.Fatal("reject without reason must fail")
	}
	if err := svc.CloseMerchantOrder(m3.ID, other.ID, dto.CloseMerchantOrderRequest{Action: "reject_refund", Reason: "x"}); err == nil {
		t.Fatal("reject_refund action must not exist on close path")
	}
	if s := orderStatus(t, db, other.ID).Status; s != "submitted" {
		t.Fatalf("status changed: %s", s)
	}

	// Concurrent duplicate close: exactly one success.
	m4, conc := closeGateOrder(t, db, "GATE-CONC", "submitted", 1000, false)
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = closeWithLockRetry(svc, m4.ID, conc.ID)
		}(i)
	}
	wg.Wait()
	ok := 0
	for _, e := range errs {
		if e == nil {
			ok++
		}
	}
	if ok != 1 {
		t.Fatalf("concurrent close successes=%d want 1 (%v)", ok, errs)
	}

	// Concurrent close of a paid, fully refunded order: gate holds under
	// the row lock, exactly one success.
	m5, concFull := closeGateOrder(t, db, "GATE-CONC-FULL", "received", 1000, true)
	seedFullRefundForClose(t, db, m5.ID, concFull)
	errs = make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = closeWithLockRetry(svc, m5.ID, concFull.ID)
		}(i)
	}
	wg.Wait()
	ok = 0
	for _, e := range errs {
		if e == nil {
			ok++
		}
	}
	if ok != 1 {
		t.Fatalf("concurrent full-refund close successes=%d want 1 (%v)", ok, errs)
	}
}

// closeWithLockRetry retries transient SQLite table-lock errors in the
// concurrency sections; a genuinely refused close keeps failing.
func closeWithLockRetry(svc *OrderService, merchantID, orderID uint) error {
	var err error
	for attempt := 0; attempt < 30; attempt++ {
		err = svc.CloseMerchantOrder(merchantID, orderID, dto.CloseMerchantOrderRequest{})
		if err == nil || !strings.Contains(err.Error(), "locked") {
			return err
		}
		time.Sleep(10 * time.Millisecond)
	}
	return err
}

func TestCloseMerchantOrderRefundQueryFailureFailsClosed(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	svc := NewOrderService(db)
	m, o := closeGateOrder(t, db, "GATE-QFAIL", "submitted", 1000, false)
	if err := db.Migrator().DropTable(&model.RefundRecord{}); err != nil {
		t.Fatal(err)
	}
	if err := svc.CloseMerchantOrder(m.ID, o.ID, dto.CloseMerchantOrderRequest{}); err == nil {
		t.Fatal("close must fail closed when refund records cannot be queried")
	}
	if s := orderStatus(t, db, o.ID).Status; s != "submitted" {
		t.Fatalf("status changed: %s", s)
	}
}

// PATCH-2: payment_confirming has no automatic expiry, so the refusal
// message must not suggest waiting for a timeout; it must state the
// customer marked paid, arrival is unconfirmed, close is not allowed,
// and actual arrival must be verified first.
func TestClosePaymentConfirmingMessageAccuracy(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	svc := NewOrderService(db)
	m, o := closeGateOrder(t, db, "GATE-PCMSG", "payment_confirming", 1000, false)
	err := svc.CloseMerchantOrder(m.ID, o.ID, dto.CloseMerchantOrderRequest{})
	if err == nil {
		t.Fatal("payment_confirming close must be refused")
	}
	msg := err.Error()
	for _, want := range []string{"顾客已标记付款", "商家尚未确认到账", "不能直接关闭订单", "核实实际到账"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("message %q missing %q", msg, want)
		}
	}
	for _, banned := range []string{"超时", "自动"} {
		if strings.Contains(msg, banned) {
			t.Fatalf("message %q must not imply automatic expiry (%q)", msg, banned)
		}
	}
	if s := orderStatus(t, db, o.ID).Status; s != "payment_confirming" {
		t.Fatalf("status changed: %s", s)
	}
}
