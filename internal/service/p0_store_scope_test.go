package service

import (
	"errors"
	"testing"
)

func TestP0FinanceStoreOwnership(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	merchant, store, _, _ := createSyntheticStoreOrder(t, db, "P0-OWN", "completed", 1000, nil)
	_, otherStore, _, _ := createSyntheticStoreOrder(t, db, "P0-OTHER", "completed", 1000, nil)
	svc := NewOrderService(db)
	if _, err := svc.MerchantFinanceSummary(merchant.ID, MerchantFinanceFilter{StoreID: &otherStore.ID}); !errors.Is(err, ErrStoreNotOwned) {
		t.Fatalf("cross tenant err=%v", err)
	}
	missing := uint(999999)
	if _, _, err := svc.MerchantFinanceOrders(merchant.ID, MerchantFinanceFilter{StoreID: &missing}, "income", 1, 10); !errors.Is(err, ErrStoreNotOwned) {
		t.Fatalf("missing err=%v", err)
	}
	if _, err := svc.MerchantFinanceReconciliation(merchant.ID, MerchantFinanceReconciliationRequest{Period: "month", StoreID: &otherStore.ID}); !errors.Is(err, ErrStoreNotOwned) {
		t.Fatalf("recon err=%v", err)
	}
	if _, err := svc.MerchantFinanceSummary(merchant.ID, MerchantFinanceFilter{StoreID: &store.ID}); err != nil {
		t.Fatal(err)
	}
}
