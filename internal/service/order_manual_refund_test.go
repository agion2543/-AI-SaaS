package service

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
)

func TestRecordManualRefundBelowThresholdDirectSuccess(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	if err := db.AutoMigrate(&model.AuditLog{}, &model.AdminUser{}, &model.SystemConfig{}); err != nil {
		t.Fatalf("migrate audit tables: %v", err)
	}
	actor := createAuditTestActor(t, db)
	paidAt := time.Now().UTC()
	merchant, _, _, order := createSyntheticStoreOrder(t, db, "SYNTHETIC-MANUAL-001", "accepted", 1200, &paidAt)
	order.PaymentChannel = "merchant_qr"
	order.TransactionNo = fmt.Sprintf("manual-%s-%d", order.OrderNo, paidAt.Unix())
	if err := db.Save(&order).Error; err != nil {
		t.Fatal(err)
	}
	// No gateway at all: a nil AlipayService must be enough for the whole
	// manual-record path.
	orderService := NewOrderService(db)
	event := newAuditTestEvent(actor, "merchant_order_refund_manual_record", map[string]interface{}{"reason": "顾客多付退回"})

	returned, record, pendingReview, err := orderService.RecordManualRefundMerchantOrder(merchant.ID, order.ID, dto.RefundOrderRequest{Amount: 300, Reason: "顾客多付退回"}, 42, "merchant", event)
	if err != nil || pendingReview {
		t.Fatalf("below-threshold manual record: pending=%v err=%v", pendingReview, err)
	}
	if record == nil || record.Status != "success" || record.Amount != 300 || record.OperatorID != 42 || record.OperatorRole != "merchant" {
		t.Fatalf("manual record mismatch: %+v", record)
	}
	if !refundRecordIsManualRecord(record.RawPayload) {
		t.Fatalf("manual record RawPayload must carry mode manual_record, got %q", record.RawPayload)
	}
	if returned.RefundedAmount != 300 || returned.RefundStatus != "partial" {
		t.Fatalf("manual record order state mismatch: %+v", returned)
	}
	var logs []OrderOperationLog
	if err := json.Unmarshal([]byte(returned.OperationLogs), &logs); err != nil {
		t.Fatalf("decode order log: %v", err)
	}
	if len(logs) != 1 || logs[0].Action != "refund_manual_record" || !strings.Contains(logs[0].Text, "线下退款已登记") || strings.Contains(logs[0].Text, "退款成功") {
		t.Fatalf("order log must say 线下退款已登记 (never 渠道退款成功): %+v", logs)
	}
	if countAuditLogs(t, db) != 1 {
		t.Fatalf("manual record must write exactly one audit row, got %d", countAuditLogs(t, db))
	}
	// A second record for the rest completes the order.
	returned, record, pendingReview, err = orderService.RecordManualRefundMerchantOrder(merchant.ID, order.ID, dto.RefundOrderRequest{Full: true, Reason: "剩余全退"}, 42, "merchant", event)
	if err != nil || pendingReview {
		t.Fatalf("completing manual record: pending=%v err=%v", pendingReview, err)
	}
	if record.Status != "success" || record.Amount != 900 {
		t.Fatalf("completing manual record mismatch: %+v", record)
	}
	if returned.RefundedAmount != 1200 || returned.RefundStatus != "full" {
		t.Fatalf("full manual refund state mismatch: %+v", returned)
	}
	var count int64
	if err := db.Model(&model.RefundRecord{}).Where("order_id = ?", order.ID).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("refund record count=%d, want 2", count)
	}
}

func TestRecordManualRefundAboveThresholdPendingReview(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	if err := db.AutoMigrate(&model.AuditLog{}, &model.AdminUser{}, &model.SystemConfig{}); err != nil {
		t.Fatalf("migrate audit tables: %v", err)
	}
	actor := createAuditTestActor(t, db)
	paidAt := time.Now().UTC()
	merchant, _, _, order := createSyntheticStoreOrder(t, db, "SYNTHETIC-MANUAL-002", "accepted", 200000, &paidAt)
	order.PaymentChannel = "merchant_qr"
	order.TransactionNo = fmt.Sprintf("manual-%s-%d", order.OrderNo, paidAt.Unix())
	if err := db.Save(&order).Error; err != nil {
		t.Fatal(err)
	}
	providerCalls := 0
	orderService := NewOrderService(db, newLocalAlipayRefundService(t, &providerCalls))
	event := newAuditTestEvent(actor, "merchant_order_refund_manual_record", map[string]interface{}{"reason": "大额线下退款"})

	returned, record, pendingReview, err := orderService.RecordManualRefundMerchantOrder(merchant.ID, order.ID, dto.RefundOrderRequest{Full: true, Reason: "大额线下退款"}, 42, "merchant", event)
	if err != nil || !pendingReview {
		t.Fatalf("above-threshold manual record: pending=%v err=%v", pendingReview, err)
	}
	if record.Status != "pending_review" || record.Amount != 200000 || !refundRecordIsManualRecord(record.RawPayload) {
		t.Fatalf("pending manual record mismatch: %+v", record)
	}
	if returned.RefundedAmount != 0 || returned.RefundStatus != "processing" {
		t.Fatalf("pending manual record must not move money yet: %+v", returned)
	}
	if providerCalls != 0 {
		t.Fatalf("manual record must never call the provider, calls=%d", providerCalls)
	}
	pending, err := orderService.PendingReviewRefunds()
	if err != nil {
		t.Fatalf("list pending review: %v", err)
	}
	if len(pending) != 1 || pending[0].ID != record.ID {
		t.Fatalf("pending list=%d, want the one manual record", len(pending))
	}
	if countAuditLogs(t, db) != 1 {
		t.Fatalf("manual record apply must write exactly one audit row, got %d", countAuditLogs(t, db))
	}
}

func TestRecordManualRefundReviewApproveWithoutAlipay(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	if err := db.AutoMigrate(&model.AuditLog{}, &model.AdminUser{}, &model.SystemConfig{}); err != nil {
		t.Fatalf("migrate audit tables: %v", err)
	}
	actor := createAuditTestActor(t, db)
	paidAt := time.Now().UTC()
	merchant, _, _, order := createSyntheticStoreOrder(t, db, "SYNTHETIC-MANUAL-003", "accepted", 200000, &paidAt)
	order.PaymentChannel = "merchant_qr"
	order.TransactionNo = fmt.Sprintf("manual-%s-%d", order.OrderNo, paidAt.Unix())
	if err := db.Save(&order).Error; err != nil {
		t.Fatal(err)
	}
	// Deliberately no gateway: approving a manual record must succeed
	// with a nil AlipayService (a dispatch attempt would panic).
	orderService := NewOrderService(db)
	applyEvent := newAuditTestEvent(actor, "merchant_order_refund_manual_record", map[string]interface{}{"reason": "大额线下退款"})
	if _, _, pending, err := orderService.RecordManualRefundMerchantOrder(merchant.ID, order.ID, dto.RefundOrderRequest{Full: true, Reason: "大额线下退款"}, 42, "merchant", applyEvent); err != nil || !pending {
		t.Fatalf("apply above-threshold manual record: pending=%v err=%v", pending, err)
	}
	var record model.RefundRecord
	if err := db.Where("order_id = ?", order.ID).First(&record).Error; err != nil {
		t.Fatal(err)
	}

	reviewEvent := newAuditTestEvent(actor, "admin_order_refund_review", map[string]interface{}{"approve": true})
	approved, err := orderService.ReviewRefund(record.ID, true, "", 8, "super_admin", reviewEvent)
	if err != nil {
		t.Fatalf("approve manual record without Alipay: %v", err)
	}
	if approved.RefundedAmount != 200000 || approved.RefundStatus != "full" {
		t.Fatalf("approved manual record state mismatch: %+v", approved)
	}
	if err := db.First(&record, record.ID).Error; err != nil {
		t.Fatal(err)
	}
	if record.Status != "success" || record.ReviewerID != 8 || record.ReviewerRole != "super_admin" || record.ReviewedAt == nil {
		t.Fatalf("approved manual record mismatch: %+v", record)
	}
	if !refundRecordIsManualRecord(record.RawPayload) {
		t.Fatalf("approved manual record must keep RawPayload mode manual_record, got %q", record.RawPayload)
	}
	var logs []OrderOperationLog
	if err := json.Unmarshal([]byte(approved.OperationLogs), &logs); err != nil {
		t.Fatalf("decode order log: %v", err)
	}
	if len(logs) != 2 || logs[1].Action != "refund_review_approved" || !strings.Contains(logs[1].Text, "线下退款已确认登记") || strings.Contains(logs[1].Text, "支付渠道") {
		t.Fatalf("approval log must confirm the offline record, never a channel dispatch: %+v", logs)
	}
	if countAuditLogs(t, db) != 2 {
		t.Fatalf("apply + review must write two audit rows, got %d", countAuditLogs(t, db))
	}
	pending, err := orderService.PendingReviewRefunds()
	if err != nil {
		t.Fatalf("list pending review: %v", err)
	}
	if len(pending) != 0 {
		t.Fatalf("no refunds should be pending after approval, got %d", len(pending))
	}
}

func TestRecordManualRefundReviewRejectReleasesAndRetryWithNewKey(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	if err := db.AutoMigrate(&model.AuditLog{}, &model.AdminUser{}, &model.SystemConfig{}); err != nil {
		t.Fatalf("migrate audit tables: %v", err)
	}
	actor := createAuditTestActor(t, db)
	paidAt := time.Now().UTC()
	merchant, _, _, order := createSyntheticStoreOrder(t, db, "SYNTHETIC-MANUAL-004", "accepted", 200000, &paidAt)
	order.PaymentChannel = "merchant_qr"
	order.TransactionNo = fmt.Sprintf("manual-%s-%d", order.OrderNo, paidAt.Unix())
	if err := db.Save(&order).Error; err != nil {
		t.Fatal(err)
	}
	orderService := NewOrderService(db)
	applyEvent := newAuditTestEvent(actor, "merchant_order_refund_manual_record", map[string]interface{}{"reason": "大额线下退款"})
	if _, _, pending, err := orderService.RecordManualRefundMerchantOrder(merchant.ID, order.ID, dto.RefundOrderRequest{Full: true, Reason: "大额线下退款", IdempotencyKey: "synthetic-manual-reject-001"}, 42, "merchant", applyEvent); err != nil || !pending {
		t.Fatalf("apply above-threshold manual record: pending=%v err=%v", pending, err)
	}
	var record model.RefundRecord
	if err := db.Where("order_id = ?", order.ID).First(&record).Error; err != nil {
		t.Fatal(err)
	}

	reviewEvent := newAuditTestEvent(actor, "admin_order_refund_review", map[string]interface{}{"approve": false})
	rejected, err := orderService.ReviewRefund(record.ID, false, "线下退款凭证不足", 1, "super_admin", reviewEvent)
	if err != nil {
		t.Fatalf("reject manual record: %v", err)
	}
	if rejected.RefundStatus != "none" || rejected.RefundedAmount != 0 {
		t.Fatalf("rejected manual record must release the reservation: %+v", rejected)
	}
	if err := db.First(&record, record.ID).Error; err != nil {
		t.Fatal(err)
	}
	if record.Status != "review_rejected" || record.ReviewerID != 1 || record.ReviewReason != "线下退款凭证不足" || record.ReviewedAt == nil {
		t.Fatalf("rejected manual record mismatch: %+v", record)
	}
	// Same key replays the rejection instead of re-recording.
	if _, _, _, err := orderService.RecordManualRefundMerchantOrder(merchant.ID, order.ID, dto.RefundOrderRequest{Full: true, Reason: "大额线下退款", IdempotencyKey: "synthetic-manual-reject-001"}, 42, "merchant"); err == nil || !strings.Contains(err.Error(), "was rejected during review") {
		t.Fatalf("replaying the rejected manual record must fail, got %v", err)
	}
	// A new key records a small refund directly.
	returned, record2, pending, err := orderService.RecordManualRefundMerchantOrder(merchant.ID, order.ID, dto.RefundOrderRequest{Amount: 300, Reason: "小额线下退款", IdempotencyKey: "synthetic-manual-retry-001"}, 42, "merchant")
	if err != nil || pending {
		t.Fatalf("small manual record after rejection: pending=%v err=%v", pending, err)
	}
	if record2.Status != "success" || returned.RefundedAmount != 300 || returned.RefundStatus != "partial" {
		t.Fatalf("retry manual record mismatch: order=%+v record=%+v", returned, record2)
	}
}

func TestRecordManualRefundIdempotencyReplayAndFingerprintMismatch(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	paidAt := time.Now().UTC()
	merchant, _, _, order := createSyntheticStoreOrder(t, db, "SYNTHETIC-MANUAL-005", "accepted", 1200, &paidAt)
	order.PaymentChannel = "merchant_qr"
	order.TransactionNo = fmt.Sprintf("manual-%s-%d", order.OrderNo, paidAt.Unix())
	if err := db.Save(&order).Error; err != nil {
		t.Fatal(err)
	}
	orderService := NewOrderService(db)
	req := dto.RefundOrderRequest{Amount: 300, Reason: "线下退款", IdempotencyKey: "synthetic-manual-idem-001"}

	firstOrder, first, pending, err := orderService.RecordManualRefundMerchantOrder(merchant.ID, order.ID, req, 42, "merchant")
	if err != nil || pending {
		t.Fatalf("first manual record: pending=%v err=%v", pending, err)
	}
	if first.Status != "success" || firstOrder.RefundedAmount != 300 {
		t.Fatalf("first manual record mismatch: %+v %+v", firstOrder, first)
	}
	// Exact replay returns the same record without moving money again.
	secondOrder, second, pending, err := orderService.RecordManualRefundMerchantOrder(merchant.ID, order.ID, req, 42, "merchant")
	if err != nil || pending {
		t.Fatalf("replay manual record: pending=%v err=%v", pending, err)
	}
	if second.ID != first.ID || second.RefundNo != first.RefundNo || secondOrder.RefundedAmount != 300 {
		t.Fatalf("replay must return the same record: first=%+v second=%+v", first, second)
	}
	var count int64
	if err := db.Model(&model.RefundRecord{}).Where("order_id = ?", order.ID).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("replay must not create a second record, count=%d", count)
	}
	// Same key, different amount: fingerprint mismatch.
	changed := dto.RefundOrderRequest{Amount: 400, Reason: "线下退款", IdempotencyKey: "synthetic-manual-idem-001"}
	if _, _, _, err := orderService.RecordManualRefundMerchantOrder(merchant.ID, order.ID, changed, 42, "merchant"); err == nil || !strings.Contains(err.Error(), "different request") {
		t.Fatalf("same key with a different request must fail, got %v", err)
	}
}

func TestRecordManualRefundRejectsAlipayChannelAndOtherMerchant(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	paidAt := time.Now().UTC()
	merchant, _, _, order := createSyntheticStoreOrder(t, db, "SYNTHETIC-MANUAL-006", "accepted", 1200, &paidAt)
	order.TransactionNo = "synthetic-paid-transaction"
	if err := db.Save(&order).Error; err != nil {
		t.Fatal(err)
	}
	orderService := NewOrderService(db)
	if _, _, _, err := orderService.RecordManualRefundMerchantOrder(merchant.ID, order.ID, dto.RefundOrderRequest{Amount: 300, Reason: "线下退款"}, 42, "merchant"); err == nil || !strings.Contains(err.Error(), "网关退款入口") {
		t.Fatalf("alipay order must be refused with a gateway-entry error, got %v", err)
	}
	var count int64
	if err := db.Model(&model.RefundRecord{}).Where("order_id = ?", order.ID).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("refused alipay manual record must not create a record, count=%d", count)
	}
	// Another merchant cannot record a refund for this order.
	otherMerchantID := merchant.ID + 1000
	if _, _, _, err := orderService.RecordManualRefundMerchantOrder(otherMerchantID, order.ID, dto.RefundOrderRequest{Amount: 300, Reason: "线下退款"}, 42, "merchant"); err == nil || !strings.Contains(err.Error(), "order not found") {
		t.Fatalf("other merchant must not find the order, got %v", err)
	}
}

func TestRecordManualRefundRejectsExcessAmount(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	paidAt := time.Now().UTC()
	merchant, _, _, order := createSyntheticStoreOrder(t, db, "SYNTHETIC-MANUAL-007", "accepted", 1200, &paidAt)
	order.PaymentChannel = "merchant_qr"
	order.TransactionNo = fmt.Sprintf("manual-%s-%d", order.OrderNo, paidAt.Unix())
	if err := db.Save(&order).Error; err != nil {
		t.Fatal(err)
	}
	orderService := NewOrderService(db)
	if _, _, _, err := orderService.RecordManualRefundMerchantOrder(merchant.ID, order.ID, dto.RefundOrderRequest{Amount: 1201, Reason: "超额线下退款"}, 42, "merchant"); err == nil || !strings.Contains(err.Error(), "exceeds remaining") {
		t.Fatalf("over-remaining manual record must fail, got %v", err)
	}
	if _, _, _, err := orderService.RecordManualRefundMerchantOrder(merchant.ID, order.ID, dto.RefundOrderRequest{Full: true, Reason: "全额线下退款"}, 42, "merchant"); err != nil {
		t.Fatalf("full manual record within remaining must succeed: %v", err)
	}
}

func TestRecordManualRefundUnknownReservationBlocks(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	paidAt := time.Now().UTC()
	merchant, _, _, order := createSyntheticStoreOrder(t, db, "SYNTHETIC-MANUAL-008", "accepted", 1200, &paidAt)
	order.PaymentChannel = "merchant_qr"
	order.TransactionNo = fmt.Sprintf("manual-%s-%d", order.OrderNo, paidAt.Unix())
	if err := db.Save(&order).Error; err != nil {
		t.Fatal(err)
	}
	unknown := model.RefundRecord{
		OrderID: order.ID, MerchantID: &merchant.ID, RefundNo: "SYNTHETIC-UNKNOWN-001",
		TransactionNo: order.TransactionNo, Amount: 100, Reason: "结果未知",
		OperatorRole: "merchant", OperatorID: 42, Status: "unknown",
	}
	if err := db.Create(&unknown).Error; err != nil {
		t.Fatal(err)
	}
	orderService := NewOrderService(db)
	if _, _, _, err := orderService.RecordManualRefundMerchantOrder(merchant.ID, order.ID, dto.RefundOrderRequest{Amount: 100, Reason: "线下退款", IdempotencyKey: "synthetic-manual-after-unknown"}, 42, "merchant"); err == nil || !strings.Contains(err.Error(), "must be reconciled") {
		t.Fatalf("unknown reservation must block manual records, got %v", err)
	}
}

func TestRecordManualRefundPendingReviewReplayBlocked(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	paidAt := time.Now().UTC()
	merchant, _, _, order := createSyntheticStoreOrder(t, db, "SYNTHETIC-MANUAL-009", "accepted", 200000, &paidAt)
	order.PaymentChannel = "merchant_qr"
	order.TransactionNo = fmt.Sprintf("manual-%s-%d", order.OrderNo, paidAt.Unix())
	if err := db.Save(&order).Error; err != nil {
		t.Fatal(err)
	}
	orderService := NewOrderService(db)
	req := dto.RefundOrderRequest{Full: true, Reason: "大额线下退款", IdempotencyKey: "synthetic-manual-pending-001"}
	if _, _, pending, err := orderService.RecordManualRefundMerchantOrder(merchant.ID, order.ID, req, 42, "merchant"); err != nil || !pending {
		t.Fatalf("apply above-threshold manual record: pending=%v err=%v", pending, err)
	}
	if _, _, _, err := orderService.RecordManualRefundMerchantOrder(merchant.ID, order.ID, req, 42, "merchant"); err == nil || !strings.Contains(err.Error(), "pending super-admin review") {
		t.Fatalf("replaying a pending-review manual record must fail, got %v", err)
	}
}
