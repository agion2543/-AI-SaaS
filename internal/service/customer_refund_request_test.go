package service

import (
	"strings"
	"testing"
	"time"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
)

func TestCustomerRefundRequestBoundariesAndReject(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	merchant, _, _, order := createSyntheticStoreOrder(t, db, "SYNTHETIC-REFUND-REQ-001", "completed", 5000, nil)
	token, hash, err := newCustomerOrderAccessToken()
	if err != nil {
		t.Fatal(err)
	}
	paidAt := time.Now()
	if err := db.Model(&order).Updates(map[string]interface{}{"customer_access_token_hash": hash, "paid_at": paidAt, "refund_status": "none"}).Error; err != nil {
		t.Fatal(err)
	}
	svc := NewOrderService(db)
	if _, _, err := svc.RequestCustomerRefund(order.OrderNo, "wrong", dto.CustomerRefundRequest{Reason: "菜品问题"}); err == nil {
		t.Fatal("wrong token succeeded")
	}
	if _, _, err := svc.RequestCustomerRefund(order.OrderNo, token, dto.CustomerRefundRequest{AmountCents: 6000, Reason: "菜品问题"}); err == nil || !strings.Contains(err.Error(), "剩余可退") {
		t.Fatalf("over amount err=%v", err)
	}
	updated, state, err := svc.RequestCustomerRefund(order.OrderNo, token, dto.CustomerRefundRequest{Reason: "菜品问题"})
	if err != nil || state.Status != "pending" || state.AmountCents != 5000 || state.CanRequest {
		t.Fatalf("state=%+v err=%v", state, err)
	}
	if updated.Status != "completed" || updated.RefundedAmount != 0 || updated.RefundStatus != "none" {
		t.Fatalf("request changed money/order facts: %+v", updated)
	}
	// Idempotent while pending: no second log.
	if _, state, err = svc.RequestCustomerRefund(order.OrderNo, token, dto.CustomerRefundRequest{Reason: "重复提交"}); err != nil || state.Reason != "菜品问题" {
		t.Fatalf("repeat state=%+v err=%v", state, err)
	}
	var saved model.Order
	if err := db.First(&saved, order.ID).Error; err != nil {
		t.Fatal(err)
	}
	if n := countOperationLogAction(saved.OperationLogs, "customer_refund_requested"); n != 1 {
		t.Fatalf("request logs=%d", n)
	}
	if _, _, err := svc.RejectCustomerRefundRequest(merchant.ID+999, order.ID, "已出餐"); err == nil {
		t.Fatal("cross-merchant reject succeeded")
	}
	updated, state, err = svc.RejectCustomerRefundRequest(merchant.ID, order.ID, "已出餐并食用")
	if err != nil || state.Status != "rejected" || !state.CanRequest {
		t.Fatalf("reject state=%+v err=%v", state, err)
	}
	if updated.Status != "completed" || updated.RefundedAmount != 0 || updated.PaidAt == nil {
		t.Fatalf("reject changed order/payment facts: %+v", updated)
	}
}

func TestCustomerRefundRequestRequiresConfirmedPayment(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	_, _, _, order := createSyntheticStoreOrder(t, db, "SYNTHETIC-REFUND-REQ-002", "payment_confirming", 3000, nil)
	token, hash, _ := newCustomerOrderAccessToken()
	db.Model(&order).Update("customer_access_token_hash", hash)
	svc := NewOrderService(db)
	if _, _, err := svc.RequestCustomerRefund(order.OrderNo, token, dto.CustomerRefundRequest{Reason: "不想吃了"}); err == nil || !strings.Contains(err.Error(), "尚未确认收款") {
		t.Fatalf("unpaid err=%v", err)
	}
}
