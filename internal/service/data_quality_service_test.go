package service

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"go-web-gin-health/internal/model"
)

func newDataQualityTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Order{}, &model.OrderItem{}, &model.PaymentRecord{}, &model.RefundRecord{}, &model.ReferralCoupon{}, &model.CustomerProfile{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func dqCheck(t *testing.T, report *DataQualityReport, key string) DataQualityCheck {
	t.Helper()
	for _, check := range report.Checks {
		if check.Key == key {
			return check
		}
	}
	t.Fatalf("check %s missing", key)
	return DataQualityCheck{}
}

func TestDataQualityCleanDataReportsNoAnomalies(t *testing.T) {
	db := newDataQualityTestDB(t)
	merchantID := uint(1)
	now := time.Now()
	order := model.Order{OrderNo: "DQ-CLEAN", OrderType: "store_order", MerchantID: &merchantID, CustomerPhone: "13800000001", Amount: 5000, TotalAmount: 4500, DiscountAmount: 500, Channel: "store_qr", Status: "completed", PaidAt: &now}
	if err := db.Create(&order).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.OrderItem{OrderID: order.ID, ProductID: 1, Quantity: 1, UnitPrice: 5000, Amount: 5000}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.PaymentRecord{OrderID: order.ID, TransactionNo: "DQ-PAY-1", Amount: 4500, Status: "success"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.CustomerProfile{MerchantID: 1, CustomerPhone: "13800000001", OrderCount: 1, TotalAmountCents: 4500}).Error; err != nil {
		t.Fatal(err)
	}
	report, err := RunDataQualityChecks(db)
	if err != nil {
		t.Fatal(err)
	}
	if report.TotalAnomalies != 0 || report.ChecksWithAnomalies != 0 || !report.ReadOnly {
		t.Fatalf("clean report = %+v", report)
	}
	if report.TotalChecks != len(dataQualityCheckDefs()) {
		t.Fatalf("total checks = %d", report.TotalChecks)
	}
}

func TestDataQualityDetectsAnomaliesWithoutPhones(t *testing.T) {
	db := newDataQualityTestDB(t)
	merchantID := uint(1)
	now := time.Now()
	// Amount/payable/items mismatch, invalid channel, paid without payment.
	bad := model.Order{OrderNo: "DQ-BAD", OrderType: "store_order", MerchantID: &merchantID, CustomerPhone: "13800000002", Amount: 5000, TotalAmount: 4000, DiscountAmount: 500, Channel: "douyin", Status: "completed", PaidAt: &now, RefundedAmount: 999}
	if err := db.Create(&bad).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.OrderItem{OrderID: bad.ID, ProductID: 1, Quantity: 2, UnitPrice: 2000, Amount: 3000}).Error; err != nil {
		t.Fatal(err)
	}
	// Orphan refund + refund exceeding via second order.
	if err := db.Create(&model.RefundRecord{OrderID: 99999, MerchantID: &merchantID, RefundNo: "DQ-R-ORPHAN", Amount: 100, Status: "success"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.RefundRecord{OrderID: bad.ID, MerchantID: &merchantID, RefundNo: "DQ-R-EXCEED", Amount: 99999, Status: "success"}).Error; err != nil {
		t.Fatal(err)
	}
	// Used coupon without order, locked coupon without lock, invalid channel.
	for _, coupon := range []model.ReferralCoupon{
		{MerchantID: 1, StoreID: 1, CouponNo: "DQ-C-USED", OwnerPhone: "13800000002", Status: "used", ChannelSource: "manual"},
		{MerchantID: 1, StoreID: 1, CouponNo: "DQ-C-LOCKED", OwnerPhone: "13800000002", Status: "locked", ChannelSource: "manual"},
		{MerchantID: 1, StoreID: 1, CouponNo: "DQ-C-CHANNEL", OwnerPhone: "13800000002", Status: "unused", ChannelSource: "douyin"},
	} {
		c := coupon
		if err := db.Create(&c).Error; err != nil {
			t.Fatal(err)
		}
	}
	// Profile aggregate mismatch + invalid phone.
	if err := db.Create(&model.CustomerProfile{MerchantID: 1, CustomerPhone: "123", OrderCount: 5, TotalAmountCents: 12345}).Error; err != nil {
		t.Fatal(err)
	}

	report, err := RunDataQualityChecks(db)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{
		"order_items_total_mismatch", "order_item_line_mismatch", "order_payable_mismatch",
		"refund_orphan_order", "refund_exceeds_order", "refunded_amount_mismatch",
		"paid_order_without_payment", "coupon_used_without_order", "coupon_locked_link_mismatch",
		"coupon_channel_invalid", "customer_profile_aggregate_mismatch",
		"customer_profile_invalid_phone", "order_channel_invalid",
	} {
		if check := dqCheck(t, report, key); check.Count == 0 || len(check.SampleIDs) == 0 {
			t.Fatalf("check %s = %+v, want anomaly with sample", key, check)
		}
	}
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "13800000002") {
		t.Fatal("report leaks customer phone")
	}
	// Read-only: row counts unchanged after a second run.
	var orders int64
	db.Model(&model.Order{}).Count(&orders)
	if _, err := RunDataQualityChecks(db); err != nil {
		t.Fatal(err)
	}
	var ordersAfter int64
	db.Model(&model.Order{}).Count(&ordersAfter)
	if orders != ordersAfter {
		t.Fatal("data quality check mutated data")
	}
}

// AI conclusion-card field consistency: the three card-shaped payloads
// keep title/summary-or-evidence/actions-or-next-step/source labelling,
// so the frontend card contract cannot silently drift.
func TestAIConclusionCardFieldConsistency(t *testing.T) {
	card := RepurchaseConclusionCard{Title: "t", Summary: "s", Actions: []string{"a"}, Source: EvidenceSystemRecorded}
	raw, _ := json.Marshal(card)
	for _, key := range []string{`"title"`, `"summary"`, `"actions"`, `"source"`} {
		if !strings.Contains(string(raw), key) {
			t.Fatalf("repurchase card missing %s: %s", key, raw)
		}
	}
	if len(card.Actions) > 3 {
		t.Fatal("conclusion card actions must stay <= 3")
	}
	item := OpsAnomalyItem{Title: "t", Evidence: "e", NextAction: "n", Source: EvidenceSystemRecorded, AnalysisSource: EvidenceRuleStats}
	raw, _ = json.Marshal(item)
	for _, key := range []string{`"title"`, `"evidence"`, `"next_action"`, `"source"`, `"analysis_source"`} {
		if !strings.Contains(string(raw), key) {
			t.Fatalf("anomaly item missing %s: %s", key, raw)
		}
	}
	plan := OpsCampaignPlan{Goal: "g", Checklist: []string{"c"}, Source: EvidenceSystemRecorded, AnalysisSource: EvidenceRuleStats}
	raw, _ = json.Marshal(plan)
	for _, key := range []string{`"goal"`, `"checklist"`, `"source"`, `"analysis_source"`, `"explanation"`} {
		if !strings.Contains(string(raw), key) {
			t.Fatalf("campaign plan missing %s: %s", key, raw)
		}
	}
	if EvidenceSystemRecorded == "" || EvidenceRuleStats == "" || EvidenceMethodTemplate == "" {
		t.Fatal("evidence labels must not be empty")
	}
}
