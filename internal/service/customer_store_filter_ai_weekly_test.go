package service

import (
	"testing"
	"time"

	"go-web-gin-health/internal/config"
	"go-web-gin-health/internal/model"
)

func TestListCustomerProfilesStoreFilterAndOptions(t *testing.T) {
	_, adminSvc, _, db := newCustomerProfileServices(t)
	merchant := model.Merchant{Name: "synthetic-merchant", Status: "active"}
	if err := db.Create(&merchant).Error; err != nil {
		t.Fatalf("create merchant: %v", err)
	}
	storeA := model.Store{MerchantID: merchant.ID, Name: "synthetic-store-a", Status: "active", IsOpen: true}
	storeB := model.Store{MerchantID: merchant.ID, Name: "synthetic-store-b", Status: "active", IsOpen: true}
	if err := db.Create(&storeA).Error; err != nil {
		t.Fatalf("create store A: %v", err)
	}
	if err := db.Create(&storeB).Error; err != nil {
		t.Fatalf("create store B: %v", err)
	}
	now := time.Now()
	for _, profile := range []model.CustomerProfile{
		{MerchantID: merchant.ID, CustomerPhone: "13800000011", LastStoreID: &storeA.ID, LastStoreName: storeA.Name, OrderCount: 1, LastOrderAt: &now, LastStatus: "completed"},
		{MerchantID: merchant.ID, CustomerPhone: "13800000012", LastStoreID: &storeB.ID, LastStoreName: storeB.Name, OrderCount: 1, LastOrderAt: &now, LastStatus: "completed"},
	} {
		if err := db.Create(&profile).Error; err != nil {
			t.Fatalf("create profile: %v", err)
		}
	}

	rows, total, err := adminSvc.ListCustomerProfiles(1, 10, CustomerProfileFilter{StoreID: storeA.ID})
	if err != nil {
		t.Fatalf("list by store: %v", err)
	}
	if total != 1 || len(rows) != 1 || rows[0].StoreID != storeA.ID || rows[0].StoreName != storeA.Name {
		t.Fatalf("store filter total=%d rows=%+v, want only store A", total, rows)
	}
	options, err := adminSvc.ListCustomerProfileStores()
	if err != nil {
		t.Fatalf("list store options: %v", err)
	}
	if len(options) != 2 {
		t.Fatalf("store options=%+v, want 2", options)
	}
}

func TestAIQuotaWeeklyPercent(t *testing.T) {
	db := newAIUsageStoreTestDB(t)
	svc := NewMerchantService(&config.Config{}, db)
	merchant := createAIUsageStoreMerchant(t, db, "synthetic-weekly-quota-merchant")
	// No active subscription: daily limit 5 -> weekly budget
	// 5*7*4000 = 140000 estimated tokens. One 14000-token log = 10%.
	// Seed in Beijing time to match aiWeekWindow; a UTC host writing
	// local time breaks SQLite string comparison on Beijing Monday
	// 00:00-08:00 (UTC Sunday evening).
	now := time.Now().In(beijingTimeZone)
	if err := db.Create(&model.MerchantAIUsageLog{
		MerchantID: merchant.ID, Scenario: "synthetic", Success: true,
		TotalTokens: 14000, UsedAt: now,
	}).Error; err != nil {
		t.Fatalf("insert usage: %v", err)
	}
	// Last week's usage must not count after weekly refresh.
	weekStart, _ := aiWeekWindow(now)
	if err := db.Create(&model.MerchantAIUsageLog{
		MerchantID: merchant.ID, Scenario: "synthetic-old", Success: true,
		TotalTokens: 140000, UsedAt: weekStart.Add(-time.Hour),
	}).Error; err != nil {
		t.Fatalf("insert old usage: %v", err)
	}
	quota, err := svc.AIQuota(merchant.ID)
	if err != nil {
		t.Fatalf("quota: %v", err)
	}
	if quota["period"] != "week" || quota["used_percent"] != 10 || quota["remaining_percent"] != 90 {
		t.Fatalf("weekly quota=%v, want period=week used=10 remaining=90", quota)
	}
	if _, ok := quota["limit"]; ok {
		t.Fatalf("quota must not expose count limit: %v", quota)
	}
}

func TestAIWeekWindowMonday(t *testing.T) {
	// 2026-12-08 is a Tuesday; week starts Monday 2026-12-07 Beijing.
	now := time.Date(2026, 12, 8, 13, 0, 0, 0, beijingTimeZone)
	start, end := aiWeekWindow(now)
	if start.Day() != 7 || start.Weekday() != time.Monday || end.Day() != 14 {
		t.Fatalf("week window %v..%v, want Mon 7 .. Mon 14", start, end)
	}
}
