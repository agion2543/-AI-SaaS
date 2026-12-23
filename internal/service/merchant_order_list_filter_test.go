package service

import (
	"fmt"
	"testing"

	"go-web-gin-health/internal/model"
)

// H5-2B2-B: server-side statuses/refunded filtering for the merchant order
// list. Real GORM query logic against the isolated SQLite test database
// (same harness as order_boundary_test.go); MySQL CI covers the dialect
// used in production through the existing validation workflows.

func seedListFilterOrders(t *testing.T) (*OrderService, model.Merchant, model.Store, model.Store, model.Merchant) {
	t.Helper()
	db := newOrderBoundaryTestDB(t)
	merchant := model.Merchant{Name: "筛选商户", Status: "active", SubscriptionStatus: "active"}
	other := model.Merchant{Name: "其他商户", Status: "active", SubscriptionStatus: "active"}
	if err := db.Create(&merchant).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	storeA := model.Store{MerchantID: merchant.ID, Name: "A店", Status: "active", IsOpen: true}
	storeB := model.Store{MerchantID: merchant.ID, Name: "B店", Status: "active", IsOpen: true}
	if err := db.Create(&storeA).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&storeB).Error; err != nil {
		t.Fatal(err)
	}
	seed := func(no string, merchantID, storeID uint, status string, refunded int64) {
		order := model.Order{
			OrderNo: no, OrderType: "store_order", MerchantID: &merchantID, StoreID: &storeID,
			Status: status, Amount: 1000, TotalAmount: 1000, RefundedAmount: refunded, Items: "[]",
		}
		if err := db.Create(&order).Error; err != nil {
			t.Fatalf("seed %s: %v", no, err)
		}
	}
	// Oldest first: one early submitted buried under 30 newer completed,
	// mirroring the home/tab omission scenario.
	seed("F-OLD-SUBMITTED", merchant.ID, storeA.ID, "submitted", 0)
	for i := 0; i < 30; i++ {
		seed(fmt.Sprintf("F-COMPLETED-%02d", i), merchant.ID, storeA.ID, "completed", 0)
	}
	seed("F-PENDING", merchant.ID, storeA.ID, "pending", 0)
	seed("F-FAILED", merchant.ID, storeA.ID, "failed", 0)
	seed("F-CONFIRMING", merchant.ID, storeB.ID, "payment_confirming", 0)
	seed("F-RECEIVED", merchant.ID, storeB.ID, "received", 0)
	seed("F-ACCEPTED", merchant.ID, storeA.ID, "accepted", 0)
	seed("F-PREPARING", merchant.ID, storeA.ID, "preparing", 0)
	seed("F-CLOSED", merchant.ID, storeA.ID, "closed", 0)
	seed("F-REFUNDED-COMPLETED", merchant.ID, storeA.ID, "completed", 500)
	seed("F-REFUNDED-CLOSED", merchant.ID, storeB.ID, "closed", 300)
	seed("F-OTHER-SUBMITTED", other.ID, storeA.ID, "submitted", 900)
	return NewOrderService(db), merchant, storeA, storeB, other
}

func orderNos(orders []model.Order) map[string]bool {
	out := map[string]bool{}
	for _, o := range orders {
		out[o.OrderNo] = true
	}
	return out
}

func TestParseMerchantOrderStatuses(t *testing.T) {
	got, err := ParseMerchantOrderStatuses(" submitted, received ,submitted ")
	if err != nil || len(got) != 2 || got[0] != "submitted" || got[1] != "received" {
		t.Fatalf("trim+dedupe: got=%v err=%v", got, err)
	}
	for _, raw := range []string{"", " ", "submitted,,received", "submitted,", ",submitted", "paid", "bogus", "submitted;DROP"} {
		if _, err := ParseMerchantOrderStatuses(raw); err == nil {
			t.Fatalf("raw %q must be rejected", raw)
		}
	}
}

func TestMerchantOrdersStatusesFilter(t *testing.T) {
	svc, merchant, storeA, storeB, _ := seedListFilterOrders(t)

	// Home five-state query: early submitted survives 30 newer completed,
	// pending/failed excluded, total is the filtered total.
	statuses, _ := ParseMerchantOrderStatuses("payment_confirming,submitted,received,accepted,preparing")
	list, total, err := svc.MerchantOrdersFiltered(merchant.ID, MerchantOrderListQuery{Statuses: statuses}, nil, "", 1, 3, true)
	if err != nil {
		t.Fatal(err)
	}
	if total != 5 || len(list) != 3 {
		t.Fatalf("home query total=%d len=%d, want 5/3", total, len(list))
	}
	// Full page reaches the buried submitted order; id desc ordering kept.
	list, total, err = svc.MerchantOrdersFiltered(merchant.ID, MerchantOrderListQuery{Statuses: statuses}, nil, "", 1, 10, true)
	if err != nil || total != 5 {
		t.Fatalf("full home query total=%d err=%v", total, err)
	}
	nos := orderNos(list)
	for _, want := range []string{"F-OLD-SUBMITTED", "F-CONFIRMING", "F-RECEIVED", "F-ACCEPTED", "F-PREPARING"} {
		if !nos[want] {
			t.Fatalf("missing %s in %v", want, nos)
		}
	}
	if nos["F-PENDING"] || nos["F-FAILED"] || nos["F-OTHER-SUBMITTED"] {
		t.Fatalf("excluded/foreign order leaked: %v", nos)
	}
	for i := 1; i < len(list); i++ {
		if list[i-1].ID <= list[i].ID {
			t.Fatalf("ordering not id desc at %d", i)
		}
	}

	// Tab mappings.
	cases := []struct {
		statuses string
		total    int64
	}{
		{"pending,failed", 2},
		{"payment_confirming,submitted,received", 3},
		{"accepted,preparing", 2},
		{"completed,closed", 33},
	}
	for _, tc := range cases {
		st, _ := ParseMerchantOrderStatuses(tc.statuses)
		_, total, err := svc.MerchantOrdersFiltered(merchant.ID, MerchantOrderListQuery{Statuses: st}, nil, "", 1, 10, true)
		if err != nil || total != tc.total {
			t.Fatalf("tab %s total=%d want %d err=%v", tc.statuses, total, tc.total, err)
		}
	}

	// store_id combination.
	_, total, err = svc.MerchantOrdersFiltered(merchant.ID, MerchantOrderListQuery{Statuses: statuses}, &storeB.ID, "", 1, 10, true)
	if err != nil || total != 2 {
		t.Fatalf("storeB total=%d want 2 err=%v", total, err)
	}
	_ = storeA

	// Legacy single status and unfiltered behaviour unchanged.
	list, total, err = svc.MerchantOrders(merchant.ID, "submitted", nil, "", 1, 10, true)
	if err != nil || total != 1 || len(list) != 1 || list[0].OrderNo != "F-OLD-SUBMITTED" {
		t.Fatalf("legacy status total=%d list=%v err=%v", total, orderNos(list), err)
	}
	_, total, err = svc.MerchantOrders(merchant.ID, "", nil, "", 1, 10, true)
	if err != nil || total != 40 {
		t.Fatalf("unfiltered total=%d want 40 err=%v", total, err)
	}
}

func TestMerchantOrdersRefundedFilter(t *testing.T) {
	svc, merchant, _, storeB, _ := seedListFilterOrders(t)

	list, total, err := svc.MerchantOrdersFiltered(merchant.ID, MerchantOrderListQuery{RefundedOnly: true}, nil, "", 1, 10, true)
	if err != nil || total != 2 {
		t.Fatalf("refunded total=%d want 2 err=%v", total, err)
	}
	nos := orderNos(list)
	if !nos["F-REFUNDED-COMPLETED"] || !nos["F-REFUNDED-CLOSED"] || nos["F-OTHER-SUBMITTED"] {
		t.Fatalf("refunded set wrong: %v", nos)
	}

	// Combined with statuses and store_id.
	st, _ := ParseMerchantOrderStatuses("completed,closed")
	_, total, err = svc.MerchantOrdersFiltered(merchant.ID, MerchantOrderListQuery{Statuses: st, RefundedOnly: true}, nil, "", 1, 10, true)
	if err != nil || total != 2 {
		t.Fatalf("refunded+statuses total=%d want 2 err=%v", total, err)
	}
	st, _ = ParseMerchantOrderStatuses("submitted")
	_, total, err = svc.MerchantOrdersFiltered(merchant.ID, MerchantOrderListQuery{Statuses: st, RefundedOnly: true}, nil, "", 1, 10, true)
	if err != nil || total != 0 {
		t.Fatalf("refunded+submitted total=%d want 0 err=%v", total, err)
	}
	_, total, err = svc.MerchantOrdersFiltered(merchant.ID, MerchantOrderListQuery{RefundedOnly: true}, &storeB.ID, "", 1, 10, true)
	if err != nil || total != 1 {
		t.Fatalf("refunded+storeB total=%d want 1 err=%v", total, err)
	}

	// Pagination total stays the filtered total across pages.
	_, total, err = svc.MerchantOrdersFiltered(merchant.ID, MerchantOrderListQuery{RefundedOnly: true}, nil, "", 2, 1, true)
	if err != nil || total != 2 {
		t.Fatalf("refunded page2 total=%d want 2 err=%v", total, err)
	}
}
