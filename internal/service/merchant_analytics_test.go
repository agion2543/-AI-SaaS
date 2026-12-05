package service

import (
	"testing"

	"go-web-gin-health/internal/model"
)

func TestHookAnalyticsDedupeAndSourceFunnel(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	if err := db.AutoMigrate(&model.AuditLog{}, &model.MerchantAnalyticsDedupe{}); err != nil {
		t.Fatal(err)
	}
	merchant := model.Merchant{Name: "钩子漏斗商家", Status: "active", SubscriptionStatus: model.MerchantSubscriptionStatusFree}
	if err := db.Create(&merchant).Error; err != nil {
		t.Fatal(err)
	}
	service := NewMerchantService(nil, db)
	for i := 0; i < 3; i++ {
		if err := service.RecordMerchantAnalyticsEvent(merchant.ID, "hook_impression", "dormant_customers"); err != nil {
			t.Fatal(err)
		}
		if err := service.RecordMerchantAnalyticsEvent(merchant.ID, "subscription_page_view", "dormant_customers"); err != nil {
			t.Fatal(err)
		}
	}
	for _, event := range []string{"hook_click", "hook_dismiss", "subscription_order_created"} {
		if err := service.RecordMerchantAnalyticsEvent(merchant.ID, event, "dormant_customers"); err != nil {
			t.Fatal(err)
		}
	}
	if err := service.RecordMerchantAnalyticsEvent(merchant.ID, "hook_impression", "bad source!"); err == nil {
		t.Fatal("invalid source accepted")
	}
	funnel, err := service.AdminConversionFunnel()
	if err != nil {
		t.Fatal(err)
	}
	sources, ok := funnel["hook_sources"].([]map[string]interface{})
	if !ok || len(sources) == 0 {
		t.Fatalf("hook_sources=%#v", funnel["hook_sources"])
	}
	var dormant, secondStore map[string]interface{}
	for _, row := range sources {
		if row["source"] == "dormant_customers" {
			dormant = row
		}
		if row["source"] == "second_store" {
			secondStore = row
		}
	}
	if dormant == nil || dormant["impressions"] != int64(1) || dormant["clicks"] != int64(1) || dormant["dismissals"] != int64(1) || dormant["subscription_views"] != int64(1) || dormant["subscription_orders"] != int64(1) {
		t.Fatalf("dormant=%#v", dormant)
	}
	if dormant["click_rate"] != float64(100) || dormant["view_to_order_rate"] != float64(100) {
		t.Fatalf("rates=%#v", dormant)
	}
	// Empty sources are reported as explicit zeros, never omitted or estimated.
	if secondStore == nil || secondStore["impressions"] != int64(0) || secondStore["click_rate"] != float64(0) {
		t.Fatalf("second_store=%#v", secondStore)
	}
}

// Concurrent duplicate exposure events must collapse to exactly one audit
// row via the dedupe primary key, not a check-then-write race.
func TestHookAnalyticsConcurrentExposureDedupe(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	if err := db.AutoMigrate(&model.AuditLog{}, &model.MerchantAnalyticsDedupe{}); err != nil {
		t.Fatal(err)
	}
	merchant := model.Merchant{Name: "并发去重商家", Status: "active", SubscriptionStatus: model.MerchantSubscriptionStatusFree}
	if err := db.Create(&merchant).Error; err != nil {
		t.Fatal(err)
	}
	// SQLite serializes writers; one connection avoids table-locked noise.
	// Production atomicity comes from the dedupe primary key on MySQL.
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	service := NewMerchantService(nil, db)
	const workers = 16
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		go func() {
			errs <- service.RecordMerchantAnalyticsEvent(merchant.ID, "hook_impression", "recent_orders")
		}()
	}
	for i := 0; i < workers; i++ {
		if err := <-errs; err != nil {
			t.Fatalf("concurrent record: %v", err)
		}
	}
	var audits, dedupes int64
	if err := db.Model(&model.AuditLog{}).Where("action = ?", "analytics_hook_impression").Count(&audits).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.MerchantAnalyticsDedupe{}).Count(&dedupes).Error; err != nil {
		t.Fatal(err)
	}
	if audits != 1 || dedupes != 1 {
		t.Fatalf("audits=%d dedupes=%d, want exactly 1 each", audits, dedupes)
	}
}
