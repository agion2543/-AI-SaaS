package service

import (
	"fmt"
	"testing"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
)

// Illegal order transitions must be rejected by the backend and leave the
// order status untouched, for every merchant-side action.
func TestIllegalOrderTransitionMatrixRejected(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	if err := db.AutoMigrate(&model.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	merchant := model.Merchant{Name: "状态机商家", Status: "active", SubscriptionStatus: "active"}
	if err := db.Create(&merchant).Error; err != nil {
		t.Fatal(err)
	}
	service := NewOrderService(db)
	cases := []struct {
		status string
		action string
		run    func(orderID uint) error
	}{
		{"pending", "accept", func(id uint) error { return service.AcceptMerchantOrder(merchant.ID, id) }},
		{"accepted", "accept-again", func(id uint) error { return service.AcceptMerchantOrder(merchant.ID, id) }},
		{"completed", "accept", func(id uint) error { return service.AcceptMerchantOrder(merchant.ID, id) }},
		{"closed", "accept", func(id uint) error { return service.AcceptMerchantOrder(merchant.ID, id) }},
		{"pending", "complete", func(id uint) error { return service.CompleteMerchantOrder(merchant.ID, id) }},
		{"submitted", "complete-before-accept", func(id uint) error { return service.CompleteMerchantOrder(merchant.ID, id) }},
		{"completed", "complete-again", func(id uint) error { return service.CompleteMerchantOrder(merchant.ID, id) }},
		{"closed", "complete", func(id uint) error { return service.CompleteMerchantOrder(merchant.ID, id) }},
		{"completed", "close", func(id uint) error { return service.CloseMerchantOrder(merchant.ID, id, dto.CloseMerchantOrderRequest{}) }},
		{"closed", "close-again", func(id uint) error { return service.CloseMerchantOrder(merchant.ID, id, dto.CloseMerchantOrderRequest{}) }},
		{"pending", "confirm-payment", func(id uint) error { _, err := service.ConfirmMerchantOrderPayment(merchant.ID, id); return err }},
		{"completed", "confirm-payment", func(id uint) error { _, err := service.ConfirmMerchantOrderPayment(merchant.ID, id); return err }},
		{"closed", "confirm-payment", func(id uint) error { _, err := service.ConfirmMerchantOrderPayment(merchant.ID, id); return err }},
	}
	for i, tc := range cases {
		order := model.Order{
			OrderNo: fmt.Sprintf("SYNTHETIC-SM-%02d", i), OrderType: "store_order",
			MerchantID: &merchant.ID, TotalAmount: 1200, Amount: 1200, Status: tc.status, Items: "[]",
		}
		if err := db.Create(&order).Error; err != nil {
			t.Fatal(err)
		}
		if err := tc.run(order.ID); err == nil {
			t.Fatalf("%s on %s order: expected rejection, got success", tc.action, tc.status)
		}
		var saved model.Order
		if err := db.First(&saved, order.ID).Error; err != nil {
			t.Fatal(err)
		}
		if saved.Status != tc.status {
			t.Fatalf("%s on %s order mutated status to %q", tc.action, tc.status, saved.Status)
		}
		if saved.PaidAt != nil {
			t.Fatalf("%s on %s order set PaidAt", tc.action, tc.status)
		}
	}
	// Cross-tenant: another merchant cannot act on this merchant's order.
	other := model.Merchant{Name: "其他商家", Status: "active", SubscriptionStatus: "active"}
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	order := model.Order{OrderNo: "SYNTHETIC-SM-XTENANT", OrderType: "store_order", MerchantID: &merchant.ID, TotalAmount: 1200, Status: "submitted", Items: "[]"}
	if err := db.Create(&order).Error; err != nil {
		t.Fatal(err)
	}
	for name, run := range map[string]func() error{
		"accept":   func() error { return service.AcceptMerchantOrder(other.ID, order.ID) },
		"complete": func() error { return service.CompleteMerchantOrder(other.ID, order.ID) },
		"close":    func() error { return service.CloseMerchantOrder(other.ID, order.ID, dto.CloseMerchantOrderRequest{}) },
		"confirm":  func() error { _, err := service.ConfirmMerchantOrderPayment(other.ID, order.ID); return err },
	} {
		if err := run(); err == nil {
			t.Fatalf("cross-tenant %s succeeded", name)
		}
	}
	var saved model.Order
	if err := db.First(&saved, order.ID).Error; err != nil {
		t.Fatal(err)
	}
	if saved.Status != "submitted" || saved.PaidAt != nil {
		t.Fatalf("cross-tenant actions mutated order: status=%q paidAt=%v", saved.Status, saved.PaidAt)
	}
}
