package service

import (
	"testing"
	"time"

	"gorm.io/gorm"

	"go-web-gin-health/internal/model"
)

// Merchant-side customer list tests (lightweight member/customer list batch).
// Fixtures are the shared SQLite in-memory order fixture
// (newOrderBoundaryTestDB); profiles are rebuilt from seeded paid orders,
// exactly like the admin list / dormant-tier tests in
// customer_profile_test.go. Nothing here touches MySQL.

func seedMerchantCustomerOrder(t *testing.T, db *gorm.DB, merchantID, storeID uint, phone, orderNo string, amount int64, paidAt time.Time) {
	t.Helper()
	order := model.Order{
		OrderNo: orderNo, OrderType: "store_order",
		MerchantID: &merchantID, StoreID: &storeID, CustomerPhone: phone,
		TotalAmount: amount, Status: "received", PaidAt: &paidAt,
	}
	order.CreatedAt = paidAt
	if err := db.Create(&order).Error; err != nil {
		t.Fatalf("seed customer order %s: %v", orderNo, err)
	}
}

func newMerchantCustomerListFixture(t *testing.T) (*MerchantService, *gorm.DB, model.Merchant, model.Store, model.Store, model.Merchant, model.Store) {
	t.Helper()
	_, _, merchantSvc, db := newCustomerProfileServices(t)
	merchantA, storeA1, _, _ := createSyntheticStoreOrder(t, db, "MC-LIST-SEED-A", "pending", 100, nil)
	storeA2 := model.Store{MerchantID: merchantA.ID, Name: "第二门店", Status: "active", IsOpen: true}
	if err := db.Create(&storeA2).Error; err != nil {
		t.Fatalf("create second store: %v", err)
	}
	merchantB, storeB, _, _ := createSyntheticStoreOrder(t, db, "MC-LIST-SEED-B", "pending", 100, nil)
	return merchantSvc, db, merchantA, storeA1, storeA2, merchantB, storeB
}

func listMerchantCustomersOrFail(t *testing.T, svc *MerchantService, merchantID uint, page, pageSize int, filter MerchantCustomerProfileFilter) ([]CustomerProfileRow, int64) {
	t.Helper()
	rows, total, err := svc.ListMerchantCustomers(merchantID, page, pageSize, filter)
	if err != nil {
		t.Fatalf("list merchant customers merchant=%d filter=%+v: %v", merchantID, filter, err)
	}
	return rows, total
}

func TestMerchantCustomerListDormantTierBoundaries(t *testing.T) {
	svc, db, merchantA, storeA1, _, _, _ := newMerchantCustomerListFixture(t)
	seed := func(phone string, daysAgo int) {
		t.Helper()
		seedMerchantCustomerOrder(t, db, merchantA.ID, storeA1.ID, phone, "MC-TIER-"+phone, 1000, opsBeijingDay(t, daysAgo))
	}
	seed("13800001000", 0)   // not dormant
	seed("13800001030", 30)  // not dormant yet (30-day seam)
	seed("13800001031", 31)  // light lower bound
	seed("13800001060", 60)  // light upper bound
	seed("13800001061", 61)  // medium lower bound
	seed("13800001090", 90)  // medium upper bound
	seed("13800001091", 91)  // deep lower bound
	seed("13800001120", 120) // deep
	// Repeat customer (order_count 2, recent): not dormant, 常客 by §d.
	seedMerchantCustomerOrder(t, db, merchantA.ID, storeA1.ID, "13800001101", "MC-TIER-REP-1", 1000, opsBeijingDay(t, 5))
	seedMerchantCustomerOrder(t, db, merchantA.ID, storeA1.ID, "13800001101", "MC-TIER-REP-2", 2000, opsBeijingDay(t, 4))
	// Deep customer with two orders: dormant beats 常客.
	seedMerchantCustomerOrder(t, db, merchantA.ID, storeA1.ID, "13800001121", "MC-TIER-DEEP-1", 3000, opsBeijingDay(t, 120))
	seedMerchantCustomerOrder(t, db, merchantA.ID, storeA1.ID, "13800001121", "MC-TIER-DEEP-2", 2000, opsBeijingDay(t, 119))

	if _, err := rebuildCustomerProfiles(db, 0); err != nil {
		t.Fatalf("rebuild for tier boundaries: %v", err)
	}
	rows, total := listMerchantCustomersOrFail(t, svc, merchantA.ID, 1, 100, MerchantCustomerProfileFilter{})
	if total != 10 || len(rows) != 10 {
		t.Fatalf("total=%d rows=%d, want 10", total, len(rows))
	}
	byPhone := map[string]CustomerProfileRow{}
	for _, row := range rows {
		byPhone[row.CustomerPhone] = row
	}
	wantTier := map[string]string{
		"138****1000": "",
		"138****1030": "",
		"138****1031": "light",
		"138****1060": "light",
		"138****1061": "medium",
		"138****1090": "medium",
		"138****1091": "deep",
		"138****1120": "deep",
		"138****1101": "",
		"138****1121": "deep",
	}
	for phone, tier := range wantTier {
		row, ok := byPhone[phone]
		if !ok {
			t.Fatalf("missing masked row for %s (got phones: %v)", phone, byPhone)
		}
		if row.DormantTier != tier {
			t.Fatalf("phone %s dormant_tier=%q, want %q", phone, row.DormantTier, tier)
		}
		if row.LastPaidAt == nil {
			t.Fatalf("phone %s must carry last_paid_at", phone)
		}
		if row.MerchantID != merchantA.ID {
			t.Fatalf("phone %s merchant_id=%d, want %d", phone, row.MerchantID, merchantA.ID)
		}
	}
	// Repeat customer accumulates; deep repeat customer keeps both orders.
	if got := byPhone["138****1101"]; got.OrderCount != 2 || got.TotalAmount != 3000 {
		t.Fatalf("repeat customer count=%d total=%d, want 2/3000", got.OrderCount, got.TotalAmount)
	}
	if got := byPhone["138****1121"]; got.OrderCount != 2 || got.TotalAmount != 5000 {
		t.Fatalf("deep repeat customer count=%d total=%d, want 2/5000", got.OrderCount, got.TotalAmount)
	}
	// No full phone number may leak through the list.
	for _, row := range rows {
		if len(row.CustomerPhone) != len("138****1000") || row.CustomerPhone[3:7] != "****" {
			t.Fatalf("phone %q must be masked as 138****1000 style", row.CustomerPhone)
		}
	}
	// The dormant filter sees exactly the tier rows, per tier; "active"
	// is the non-dormant complement (last paid within 30 days).
	for _, tc := range []struct {
		tier string
		want int64
	}{
		{"light", 2}, {"medium", 2}, {"deep", 3}, {"active", 3},
	} {
		_, total := listMerchantCustomersOrFail(t, svc, merchantA.ID, 1, 100, MerchantCustomerProfileFilter{DormantTier: tc.tier})
		if total != tc.want {
			t.Fatalf("dormant_tier=%s total=%d, want %d", tc.tier, total, tc.want)
		}
	}
	// An invalid tier value means "no filter", not an error or empty list.
	if _, total := listMerchantCustomersOrFail(t, svc, merchantA.ID, 1, 100, MerchantCustomerProfileFilter{DormantTier: "bogus"}); total != 10 {
		t.Fatalf("invalid dormant_tier total=%d, want 10 (unfiltered)", total)
	}
}

func TestMerchantCustomerListFiltersSortPagination(t *testing.T) {
	svc, db, merchantA, storeA1, storeA2, _, _ := newMerchantCustomerListFixture(t)
	// Customer whose latest order is in store A1, older order in store A2:
	// store filter must match only the latest store.
	seedMerchantCustomerOrder(t, db, merchantA.ID, storeA2.ID, "13800001200", "MC-STORE-OLD", 1000, opsBeijingDay(t, 10))
	seedMerchantCustomerOrder(t, db, merchantA.ID, storeA1.ID, "13800001200", "MC-STORE-NEW", 2000, opsBeijingDay(t, 5))
	// Customer only in store A2.
	seedMerchantCustomerOrder(t, db, merchantA.ID, storeA2.ID, "13800001201", "MC-STORE-A2", 4000, opsBeijingDay(t, 3))
	// Light-dormant customer in store A1, for combined filters.
	seedMerchantCustomerOrder(t, db, merchantA.ID, storeA1.ID, "13800001231", "MC-STORE-LIGHT", 500, opsBeijingDay(t, 45))
	// Recent customer in store A1.
	seedMerchantCustomerOrder(t, db, merchantA.ID, storeA1.ID, "13800001202", "MC-STORE-A1", 700, opsBeijingDay(t, 1))

	if _, err := rebuildCustomerProfiles(db, 0); err != nil {
		t.Fatalf("rebuild for filters: %v", err)
	}
	phones := func(rows []CustomerProfileRow) []string {
		out := make([]string, 0, len(rows))
		for _, row := range rows {
			out = append(out, row.CustomerPhone)
		}
		return out
	}
	contains := func(rows []CustomerProfileRow, phone string) bool {
		for _, row := range rows {
			if row.CustomerPhone == phone {
				return true
			}
		}
		return false
	}

	// store_id: latest-store semantics.
	rows, total := listMerchantCustomersOrFail(t, svc, merchantA.ID, 1, 100, MerchantCustomerProfileFilter{StoreID: storeA1.ID})
	if total != 3 || !contains(rows, "138****1200") || !contains(rows, "138****1231") || !contains(rows, "138****1202") {
		t.Fatalf("store A1 total=%d phones=%v, want 3 (1200/1231/1202)", total, phones(rows))
	}
	rows, total = listMerchantCustomersOrFail(t, svc, merchantA.ID, 1, 100, MerchantCustomerProfileFilter{StoreID: storeA2.ID})
	if total != 1 || !contains(rows, "138****1201") {
		t.Fatalf("store A2 total=%d phones=%v, want 1 (1201 only — 1200's latest order is in A1)", total, phones(rows))
	}
	// A store id that belongs to nobody matches nothing, not an error.
	if _, total := listMerchantCustomersOrFail(t, svc, merchantA.ID, 1, 100, MerchantCustomerProfileFilter{StoreID: 999999}); total != 0 {
		t.Fatalf("unknown store total=%d, want 0", total)
	}

	// keyword: phone fragment and latest-store name fragment.
	rows, total = listMerchantCustomersOrFail(t, svc, merchantA.ID, 1, 100, MerchantCustomerProfileFilter{Keyword: "1200"})
	if total != 1 || !contains(rows, "138****1200") {
		t.Fatalf("keyword phone total=%d phones=%v, want 1 (1200)", total, phones(rows))
	}
	rows, total = listMerchantCustomersOrFail(t, svc, merchantA.ID, 1, 100, MerchantCustomerProfileFilter{Keyword: "第二门店"})
	if total != 1 || !contains(rows, "138****1201") {
		t.Fatalf("keyword store name total=%d phones=%v, want 1 (1201)", total, phones(rows))
	}

	// dormant filter combined with store filter (Go-side filter after SQL
	// store filter): light + store A1 is only 1231.
	rows, total = listMerchantCustomersOrFail(t, svc, merchantA.ID, 1, 100, MerchantCustomerProfileFilter{DormantTier: "light", StoreID: storeA1.ID})
	if total != 1 || !contains(rows, "138****1231") {
		t.Fatalf("light + store A1 total=%d phones=%v, want 1 (1231)", total, phones(rows))
	}
	rows, total = listMerchantCustomersOrFail(t, svc, merchantA.ID, 1, 100, MerchantCustomerProfileFilter{DormantTier: "light", StoreID: storeA2.ID})
	if total != 0 {
		t.Fatalf("light + store A2 total=%d, want 0", total)
	}
	// "active" (non-dormant) on its own and combined with a store filter.
	rows, total = listMerchantCustomersOrFail(t, svc, merchantA.ID, 1, 100, MerchantCustomerProfileFilter{DormantTier: "active"})
	if total != 3 || !contains(rows, "138****1200") || !contains(rows, "138****1201") || !contains(rows, "138****1202") {
		t.Fatalf("active total=%d phones=%v, want 3 (1200/1201/1202)", total, phones(rows))
	}
	rows, total = listMerchantCustomersOrFail(t, svc, merchantA.ID, 1, 100, MerchantCustomerProfileFilter{DormantTier: "active", StoreID: storeA1.ID})
	if total != 2 || !contains(rows, "138****1200") || !contains(rows, "138****1202") {
		t.Fatalf("active + store A1 total=%d phones=%v, want 2 (1200/1202)", total, phones(rows))
	}

	// Sorting: total_amount desc puts 1201 (4000) first, 1231 (500) last;
	// asc reverses that; order_count desc puts the 2-order 1200 first.
	rows, _ = listMerchantCustomersOrFail(t, svc, merchantA.ID, 1, 100, MerchantCustomerProfileFilter{SortBy: "total_amount", SortOrder: "desc"})
	if rows[0].CustomerPhone != "138****1201" || rows[0].TotalAmount != 4000 || rows[len(rows)-1].CustomerPhone != "138****1231" {
		t.Fatalf("total desc first=%v last=%v, want 1201/4000 first, 1231 last", rows[0], rows[len(rows)-1])
	}
	rows, _ = listMerchantCustomersOrFail(t, svc, merchantA.ID, 1, 100, MerchantCustomerProfileFilter{SortBy: "total_amount", SortOrder: "asc"})
	if rows[0].CustomerPhone != "138****1231" || rows[len(rows)-1].CustomerPhone != "138****1201" {
		t.Fatalf("total asc first=%v last=%v, want 1231 first, 1201 last", rows[0], rows[len(rows)-1])
	}
	rows, _ = listMerchantCustomersOrFail(t, svc, merchantA.ID, 1, 100, MerchantCustomerProfileFilter{SortBy: "order_count", SortOrder: "desc"})
	if rows[0].CustomerPhone != "138****1200" || rows[0].OrderCount != 2 {
		t.Fatalf("order_count desc first=%v, want 1200 count 2", rows[0])
	}
	// Unknown sort key falls back to last_order_at desc: most recent first.
	rows, _ = listMerchantCustomersOrFail(t, svc, merchantA.ID, 1, 100, MerchantCustomerProfileFilter{SortBy: "bogus"})
	if rows[0].CustomerPhone != "138****1202" {
		t.Fatalf("default sort first=%v, want 1202 (most recent last_order_at)", rows[0])
	}

	// Pagination: 4 rows total, pages of 2 are disjoint, page beyond end
	// is empty but keeps the total.
	_, total = listMerchantCustomersOrFail(t, svc, merchantA.ID, 1, 100, MerchantCustomerProfileFilter{})
	if total != 4 {
		t.Fatalf("total=%d, want 4", total)
	}
	page1, _ := listMerchantCustomersOrFail(t, svc, merchantA.ID, 1, 2, MerchantCustomerProfileFilter{})
	page2, _ := listMerchantCustomersOrFail(t, svc, merchantA.ID, 2, 2, MerchantCustomerProfileFilter{})
	if len(page1) != 2 || len(page2) != 2 {
		t.Fatalf("pages sizes=%d/%d, want 2/2", len(page1), len(page2))
	}
	for _, p1 := range page1 {
		for _, p2 := range page2 {
			if p1.CustomerPhone == p2.CustomerPhone {
				t.Fatalf("phone %s appears on both pages", p1.CustomerPhone)
			}
		}
	}
	page3, total := listMerchantCustomersOrFail(t, svc, merchantA.ID, 3, 2, MerchantCustomerProfileFilter{})
	if len(page3) != 0 || total != 4 {
		t.Fatalf("page beyond end rows=%d total=%d, want 0/4", len(page3), total)
	}
	// Pagination also applies after the Go-side dormant filter.
	lightPage2, total := listMerchantCustomersOrFail(t, svc, merchantA.ID, 2, 1, MerchantCustomerProfileFilter{DormantTier: "light"})
	if len(lightPage2) != 0 || total != 1 {
		t.Fatalf("light page 2 rows=%d total=%d, want 0/1", len(lightPage2), total)
	}
}

func TestMerchantCustomerListIsolation(t *testing.T) {
	svc, db, merchantA, storeA1, _, merchantB, storeB := newMerchantCustomerListFixture(t)
	// Same phone in both merchants: two separate profiles.
	seedMerchantCustomerOrder(t, db, merchantA.ID, storeA1.ID, "13800001031", "MC-ISO-A", 1000, opsBeijingDay(t, 31))
	seedMerchantCustomerOrder(t, db, merchantB.ID, storeB.ID, "13800001031", "MC-ISO-B", 2000, opsBeijingDay(t, 10))
	seedMerchantCustomerOrder(t, db, merchantB.ID, storeB.ID, "13800001999", "MC-ISO-B2", 3000, opsBeijingDay(t, 45))
	seedMerchantCustomerOrder(t, db, merchantA.ID, storeA1.ID, "13800001000", "MC-ISO-A2", 1000, opsBeijingDay(t, 1))

	if _, err := rebuildCustomerProfiles(db, 0); err != nil {
		t.Fatalf("rebuild for isolation: %v", err)
	}
	rowsA, totalA := listMerchantCustomersOrFail(t, svc, merchantA.ID, 1, 100, MerchantCustomerProfileFilter{})
	if totalA != 2 {
		t.Fatalf("merchant A total=%d, want 2", totalA)
	}
	for _, row := range rowsA {
		if row.CustomerPhone == "138****1999" {
			t.Fatalf("merchant A list leaks merchant B phone %s", row.CustomerPhone)
		}
	}
	rowsB, totalB := listMerchantCustomersOrFail(t, svc, merchantB.ID, 1, 100, MerchantCustomerProfileFilter{})
	if totalB != 2 {
		t.Fatalf("merchant B total=%d, want 2", totalB)
	}
	byPhoneB := map[string]CustomerProfileRow{}
	for _, row := range rowsB {
		byPhoneB[row.CustomerPhone] = row
	}
	// Same phone, different merchant: B's row is its own (recent, not
	// dormant) with its own total; A's light-dormant row does not leak in.
	if got := byPhoneB["138****1031"]; got.TotalAmount != 2000 || got.DormantTier != "" {
		t.Fatalf("merchant B shared phone row=%+v, want total 2000 tier empty", got)
	}
	if got := byPhoneB["138****1999"]; got.DormantTier != "light" || got.TotalAmount != 3000 {
		t.Fatalf("merchant B 1999 row=%+v, want light/3000", got)
	}
	if _, ok := byPhoneB["138****1000"]; ok {
		t.Fatal("merchant B list leaks merchant A-only phone 138****1000")
	}
	// Merchant id 0 is rejected, never an unscoped list.
	if _, _, err := svc.ListMerchantCustomers(0, 1, 10, MerchantCustomerProfileFilter{}); err == nil {
		t.Fatal("merchant id 0 must be rejected")
	}
}

func TestMerchantCustomerListNilLastPaidAtIsNotDormant(t *testing.T) {
	svc, db, merchantA, storeA1, _, _, _ := newMerchantCustomerListFixture(t)
	seedMerchantCustomerOrder(t, db, merchantA.ID, storeA1.ID, "13800001000", "MC-NILPAID-1", 1000, opsBeijingDay(t, 1))
	if _, err := rebuildCustomerProfiles(db, 0); err != nil {
		t.Fatalf("rebuild: %v", err)
	}
	// A profile row with a NULL last_paid_at must not be filed under any
	// dormant tier (it cannot occur via the normal upsert, which only
	// creates rows from paid trades).
	lastOrder := opsBeijingDay(t, 200)
	profile := model.CustomerProfile{
		MerchantID: merchantA.ID, CustomerPhone: "13800001300",
		OrderCount: 1, TotalAmountCents: 500,
		LastOrderAt: &lastOrder, LastStatus: "received",
		LastStoreID: &storeA1.ID, LastStoreName: storeA1.Name,
	}
	if err := db.Create(&profile).Error; err != nil {
		t.Fatalf("insert nil-last-paid profile: %v", err)
	}
	rows, total := listMerchantCustomersOrFail(t, svc, merchantA.ID, 1, 100, MerchantCustomerProfileFilter{})
	if total != 2 {
		t.Fatalf("total=%d, want 2", total)
	}
	for _, row := range rows {
		if row.CustomerPhone == "138****1300" && row.DormantTier != "" {
			t.Fatalf("nil last_paid_at row tier=%q, want empty", row.DormantTier)
		}
	}
	// And it must not appear under any dormant filter.
	for _, tier := range []string{"light", "medium", "deep"} {
		_, total := listMerchantCustomersOrFail(t, svc, merchantA.ID, 1, 100, MerchantCustomerProfileFilter{DormantTier: tier})
		if total != 0 {
			t.Fatalf("dormant_tier=%s total=%d, want 0 (nil-last-paid row is not dormant)", tier, total)
		}
	}
	// But it does count as "active" (non-dormant), like any other row with
	// a derived tier of "".
	if _, total := listMerchantCustomersOrFail(t, svc, merchantA.ID, 1, 100, MerchantCustomerProfileFilter{DormantTier: "active"}); total != 2 {
		t.Fatalf("dormant_tier=active total=%d, want 2 (recent row + nil-last-paid row)", total)
	}
}
