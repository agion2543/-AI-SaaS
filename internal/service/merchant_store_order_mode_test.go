package service

import (
	"testing"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
)

func TestCreateStoreDefaultsToSubmitLaterAndUpdatePreservesOrderMode(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	merchant := model.Merchant{Name: "结算方式回归商家", Status: "active", SubscriptionStatus: "active"}
	if err := db.Create(&merchant).Error; err != nil {
		t.Fatal(err)
	}
	service := NewMerchantService(nil, db)

	store, err := service.CreateStore(merchant.ID, dto.CreateStoreRequest{Name: "默认结算门店", ContactPhone: "13800000001"})
	if err != nil {
		t.Fatalf("create store with omitted order_mode: %v", err)
	}
	if store.OrderMode != "submit_later" {
		t.Fatalf("created order_mode=%q, want submit_later", store.OrderMode)
	}

	updated, err := service.UpdateStore(merchant.ID, store.ID, dto.UpdateStoreRequest{Name: store.Name, ContactPhone: "13800000001", Status: "active"})
	if err != nil {
		t.Fatalf("update store with omitted order_mode: %v", err)
	}
	if updated.OrderMode != "submit_later" {
		t.Fatalf("updated order_mode=%q, want preserved submit_later", updated.OrderMode)
	}

	payFirst, err := service.CreateStore(merchant.ID, dto.CreateStoreRequest{Name: "先付款门店", ContactPhone: "13800000001", OrderMode: "pay_first"})
	if err != nil {
		t.Fatalf("create explicit pay_first store: %v", err)
	}
	updatedPayFirst, err := service.UpdateStore(merchant.ID, payFirst.ID, dto.UpdateStoreRequest{Name: payFirst.Name, ContactPhone: "13800000001", Status: "active"})
	if err != nil {
		t.Fatalf("update pay_first store with omitted order_mode: %v", err)
	}
	if updatedPayFirst.OrderMode != "pay_first" {
		t.Fatalf("updated pay_first order_mode=%q, want preserved pay_first", updatedPayFirst.OrderMode)
	}
}
