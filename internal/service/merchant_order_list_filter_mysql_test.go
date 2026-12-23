package service

// H5-2B2-B MySQL evidence: real Go service/repository order-list filtering
// (statuses IN, refunded_amount > 0, combinations, tenant/store isolation,
// pagination total, legacy compatibility) against real MySQL 8.
//
// Reuses the B-1 isolated-MySQL harness (openAIIdempotencyMySQLIT +
// createAIIdempotencyITDatabase): gated by AI_IDEMPOTENCY_MYSQL_IT_DSN,
// host-whitelisted, randomly named database with the real migration chain,
// dropped on cleanup. When the env var is unset the test Skips, so Offline
// regression is unaffected. Wired into the existing AI idempotency MySQL
// validation workflow, which provides the MySQL 8 service.

import (
	"fmt"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"go-web-gin-health/internal/model"
)

func TestMySQLMerchantOrderListFilter(t *testing.T) {
	control, baseConfig := openAIIdempotencyMySQLIT(t)
	rawDB, _ := createAIIdempotencyITDatabase(t, control, baseConfig)

	var version string
	if err := rawDB.QueryRow(`SELECT VERSION()`).Scan(&version); err != nil {
		t.Fatalf("read MySQL version: %v", err)
	}
	t.Logf("MySQL version=%s", version)

	cfg := baseConfig.Clone()
	if err := rawDB.QueryRow(`SELECT DATABASE()`).Scan(&cfg.DBName); err != nil {
		t.Fatalf("read isolated database name: %v", err)
	}
	gdb, err := gorm.Open(mysql.Open(cfg.FormatDSN()), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatalf("open GORM on isolated database: %v", err)
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		t.Fatalf("GORM sql.DB: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	// Fictional seed data in the isolated database only (dropped afterwards).
	merchant := model.Merchant{Name: "mysql筛选商户", Status: "active", SubscriptionStatus: "active"}
	other := model.Merchant{Name: "mysql其他商户", Status: "active", SubscriptionStatus: "active"}
	if err := gdb.Create(&merchant).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	storeA := model.Store{MerchantID: merchant.ID, Name: "A店", Status: "active", IsOpen: true}
	storeB := model.Store{MerchantID: merchant.ID, Name: "B店", Status: "active", IsOpen: true}
	if err := gdb.Create(&storeA).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Create(&storeB).Error; err != nil {
		t.Fatal(err)
	}
	seed := func(no string, merchantID, storeID uint, status string, refunded int64) {
		order := model.Order{
			OrderNo: no, OrderType: "store_order", MerchantID: &merchantID, StoreID: &storeID,
			Status: status, Amount: 1000, TotalAmount: 1000, RefundedAmount: refunded, Items: "[]",
		}
		if err := gdb.Create(&order).Error; err != nil {
			t.Fatalf("seed %s: %v", no, err)
		}
	}
	seed("M-OLD-SUBMITTED", merchant.ID, storeA.ID, "submitted", 0)
	for i := 0; i < 30; i++ {
		seed(fmt.Sprintf("M-COMPLETED-%02d", i), merchant.ID, storeA.ID, "completed", 0)
	}
	seed("M-PENDING", merchant.ID, storeA.ID, "pending", 0)
	seed("M-FAILED", merchant.ID, storeA.ID, "failed", 0)
	seed("M-CONFIRMING", merchant.ID, storeB.ID, "payment_confirming", 0)
	seed("M-RECEIVED", merchant.ID, storeB.ID, "received", 0)
	seed("M-ACCEPTED", merchant.ID, storeA.ID, "accepted", 0)
	seed("M-PREPARING", merchant.ID, storeA.ID, "preparing", 0)
	seed("M-CLOSED", merchant.ID, storeA.ID, "closed", 0)
	seed("M-REFUNDED-COMPLETED", merchant.ID, storeA.ID, "completed", 500)
	seed("M-REFUNDED-CLOSED", merchant.ID, storeB.ID, "closed", 300)
	seed("M-OTHER-SUBMITTED", other.ID, storeA.ID, "submitted", 900)

	svc := NewOrderService(gdb)

	// statuses IN: home five-state query reaches the buried submitted order,
	// excludes pending/failed and the other merchant, total is filtered.
	statuses, err := ParseMerchantOrderStatuses("payment_confirming,submitted,received,accepted,preparing")
	if err != nil {
		t.Fatal(err)
	}
	list, total, err := svc.MerchantOrdersFiltered(merchant.ID, MerchantOrderListQuery{Statuses: statuses}, nil, "", 1, 3, true)
	if err != nil || total != 5 || len(list) != 3 {
		t.Fatalf("home query total=%d len=%d err=%v, want 5/3", total, len(list), err)
	}
	list, total, err = svc.MerchantOrdersFiltered(merchant.ID, MerchantOrderListQuery{Statuses: statuses}, nil, "", 1, 10, true)
	if err != nil || total != 5 {
		t.Fatalf("full home query total=%d err=%v", total, err)
	}
	nos := orderNos(list)
	for _, want := range []string{"M-OLD-SUBMITTED", "M-CONFIRMING", "M-RECEIVED", "M-ACCEPTED", "M-PREPARING"} {
		if !nos[want] {
			t.Fatalf("missing %s in %v", want, nos)
		}
	}
	if nos["M-PENDING"] || nos["M-FAILED"] || nos["M-OTHER-SUBMITTED"] {
		t.Fatalf("excluded/foreign order leaked: %v", nos)
	}

	// store_id combination with statuses.
	if _, total, err = svc.MerchantOrdersFiltered(merchant.ID, MerchantOrderListQuery{Statuses: statuses}, &storeB.ID, "", 1, 10, true); err != nil || total != 2 {
		t.Fatalf("storeB+statuses total=%d want 2 err=%v", total, err)
	}

	// refunded_amount > 0, alone and combined with statuses/store.
	list, total, err = svc.MerchantOrdersFiltered(merchant.ID, MerchantOrderListQuery{RefundedOnly: true}, nil, "", 1, 10, true)
	if err != nil || total != 2 {
		t.Fatalf("refunded total=%d want 2 err=%v", total, err)
	}
	nos = orderNos(list)
	if !nos["M-REFUNDED-COMPLETED"] || !nos["M-REFUNDED-CLOSED"] || nos["M-OTHER-SUBMITTED"] {
		t.Fatalf("refunded set wrong: %v", nos)
	}
	done, _ := ParseMerchantOrderStatuses("completed,closed")
	if _, total, err = svc.MerchantOrdersFiltered(merchant.ID, MerchantOrderListQuery{Statuses: done, RefundedOnly: true}, nil, "", 1, 10, true); err != nil || total != 2 {
		t.Fatalf("refunded+statuses total=%d want 2 err=%v", total, err)
	}
	submitted, _ := ParseMerchantOrderStatuses("submitted")
	if _, total, err = svc.MerchantOrdersFiltered(merchant.ID, MerchantOrderListQuery{Statuses: submitted, RefundedOnly: true}, nil, "", 1, 10, true); err != nil || total != 0 {
		t.Fatalf("refunded+submitted total=%d want 0 err=%v", total, err)
	}
	if _, total, err = svc.MerchantOrdersFiltered(merchant.ID, MerchantOrderListQuery{RefundedOnly: true}, &storeB.ID, "", 1, 10, true); err != nil || total != 1 {
		t.Fatalf("refunded+storeB total=%d want 1 err=%v", total, err)
	}

	// Pagination: total stays the filtered total, pages partition the set.
	page1, total, err := svc.MerchantOrdersFiltered(merchant.ID, MerchantOrderListQuery{RefundedOnly: true}, nil, "", 1, 1, true)
	if err != nil || total != 2 || len(page1) != 1 {
		t.Fatalf("refunded page1 total=%d len=%d err=%v", total, len(page1), err)
	}
	page2, total, err := svc.MerchantOrdersFiltered(merchant.ID, MerchantOrderListQuery{RefundedOnly: true}, nil, "", 2, 1, true)
	if err != nil || total != 2 || len(page2) != 1 || page2[0].OrderNo == page1[0].OrderNo {
		t.Fatalf("refunded page2 total=%d list=%v err=%v", total, orderNos(page2), err)
	}

	// Tenant isolation: the other merchant sees only its own order.
	if _, total, err = svc.MerchantOrdersFiltered(other.ID, MerchantOrderListQuery{Statuses: submitted, RefundedOnly: true}, nil, "", 1, 10, true); err != nil || total != 1 {
		t.Fatalf("other merchant total=%d want 1 err=%v", total, err)
	}

	// Legacy compatibility: single status and no-parameter queries unchanged.
	list, total, err = svc.MerchantOrders(merchant.ID, "submitted", nil, "", 1, 10, true)
	if err != nil || total != 1 || len(list) != 1 || list[0].OrderNo != "M-OLD-SUBMITTED" {
		t.Fatalf("legacy status total=%d list=%v err=%v", total, orderNos(list), err)
	}
	if _, total, err = svc.MerchantOrders(merchant.ID, "", nil, "", 1, 10, true); err != nil || total != 40 {
		t.Fatalf("unfiltered total=%d want 40 err=%v", total, err)
	}
}
