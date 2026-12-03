package bootstrap

import (
	"testing"
	"time"

	"go-web-gin-health/internal/model"
)

func TestReanchorDemoMerchantDatasetMovesOldSeedToDemoDay(t *testing.T) {
	db := openDemoDatasetTestDB(t)
	if err := seedDemoMerchantDataset(db); err != nil {
		t.Fatalf("seed demo dataset: %v", err)
	}
	anchor := time.Date(2026, 12, 3, 18, 0, 0, 0, demoBeijingLocation)
	oldAnchor := anchor.AddDate(0, 0, -90)
	if _, err := reanchorDemoMerchantDatasetAt(db, oldAnchor); err != nil {
		t.Fatalf("reanchor demo dataset to old demo day: %v", err)
	}

	var merchant model.Merchant
	if err := db.Where("name = ?", demoCafeMerchantName).First(&merchant).Error; err != nil {
		t.Fatalf("load demo merchant: %v", err)
	}
	dayStart := time.Date(anchor.Year(), anchor.Month(), anchor.Day(), 0, 0, 0, 0, demoBeijingLocation)
	dayEnd := dayStart.AddDate(0, 0, 1)
	var paidTodayBefore int64
	if err := db.Model(&model.Order{}).
		Where("merchant_id = ? AND paid_at >= ? AND paid_at < ?", merchant.ID, dayStart, dayEnd).
		Count(&paidTodayBefore).Error; err != nil {
		t.Fatalf("count paid demo orders before reanchor: %v", err)
	}
	if paidTodayBefore != 0 {
		t.Fatalf("old demo seed has %d paid orders on the new demo day, want 0", paidTodayBefore)
	}

	// A non-demo sentinel sharing the database must never move.
	sentinelMerchant := model.Merchant{Name: "非演示商家", Status: "active", ContactPhone: "00000000000"}
	if err := db.Create(&sentinelMerchant).Error; err != nil {
		t.Fatalf("create sentinel merchant: %v", err)
	}
	sentinelStore := model.Store{MerchantID: sentinelMerchant.ID, Name: "非演示门店", Status: "active", IsOpen: true}
	if err := db.Create(&sentinelStore).Error; err != nil {
		t.Fatalf("create sentinel store: %v", err)
	}
	sentinelAt := oldAnchor.AddDate(0, 0, -1)
	sentinelPaidAt := sentinelAt.Add(time.Minute)
	sentinelOrder := model.Order{
		OrderNo: "NON-DEMO-SENTINEL", OrderType: "store_order",
		MerchantID: &sentinelMerchant.ID, StoreID: &sentinelStore.ID,
		CustomerPhone: "13800000999", Amount: 1234, TotalAmount: 1234,
		Items: "[]", Status: "completed", Channel: model.OrderChannelStoreQR,
		PaidAt:    &sentinelPaidAt,
		BaseModel: model.BaseModel{CreatedAt: sentinelAt, UpdatedAt: sentinelAt},
	}
	if err := db.Create(&sentinelOrder).Error; err != nil {
		t.Fatalf("create sentinel order: %v", err)
	}

	before := demoDatasetCounts(t, db)
	result, err := reanchorDemoMerchantDatasetAt(db, anchor)
	if err != nil {
		t.Fatalf("reanchor old demo dataset: %v", err)
	}
	if result.Orders != 19 || result.OrderItems != 32 || result.Coupons != 4 || result.Leads != 6 || result.Suggestions != 2 {
		t.Fatalf("reanchor result=%+v, want 19 orders/32 items/4 coupons/6 leads/2 suggestions", result)
	}
	after := demoDatasetCounts(t, db)
	for key, want := range before {
		if after[key] != want {
			t.Errorf("reanchor changed %s count: before=%d after=%d", key, want, after[key])
		}
	}

	var paidToday int64
	var tradeToday int64
	if err := db.Model(&model.Order{}).
		Where("merchant_id = ? AND order_type = ? AND paid_at IS NOT NULL AND total_amount > 0", merchant.ID, "store_order").
		Where("paid_at >= ? AND paid_at < ?", dayStart, dayEnd).
		Count(&paidToday).Error; err != nil {
		t.Fatalf("count paid demo orders today: %v", err)
	}
	if err := db.Model(&model.Order{}).
		Where("merchant_id = ? AND order_type = ? AND paid_at IS NOT NULL AND total_amount > 0", merchant.ID, "store_order").
		Where("paid_at >= ? AND paid_at < ?", dayStart, dayEnd).
		Select("COALESCE(SUM(total_amount),0)").Scan(&tradeToday).Error; err != nil {
		t.Fatalf("sum demo trade today: %v", err)
	}
	if paidToday != 3 || tradeToday != 13600 {
		t.Errorf("today paid=%d trade=%d, want 3/13600", paidToday, tradeToday)
	}

	weekStart := dayStart.AddDate(0, 0, -6)
	var paidWeek int64
	if err := db.Model(&model.Order{}).
		Where("merchant_id = ? AND order_type = ? AND paid_at IS NOT NULL AND total_amount > 0", merchant.ID, "store_order").
		Where("paid_at >= ? AND paid_at < ?", weekStart, dayEnd).
		Count(&paidWeek).Error; err != nil {
		t.Fatalf("count paid demo orders in last 7 days: %v", err)
	}
	if paidWeek != 12 {
		t.Errorf("paid demo orders in last 7 days=%d, want 12", paidWeek)
	}

	var profiles []model.CustomerProfile
	if err := db.Where("merchant_id = ?", merchant.ID).Find(&profiles).Error; err != nil {
		t.Fatalf("load reanchored profiles: %v", err)
	}
	tiers := map[string]int{"light": 0, "medium": 0, "deep": 0}
	for _, profile := range profiles {
		if profile.LastPaidAt == nil {
			continue
		}
		last := profile.LastPaidAt.In(demoBeijingLocation)
		lastDate := time.Date(last.Year(), last.Month(), last.Day(), 0, 0, 0, 0, demoBeijingLocation)
		days := int(dayStart.Sub(lastDate).Hours() / 24)
		switch {
		case days >= 31 && days <= 60:
			tiers["light"]++
		case days >= 61 && days <= 90:
			tiers["medium"]++
		case days >= 91:
			tiers["deep"]++
		}
	}
	for tier, want := range map[string]int{"light": 1, "medium": 1, "deep": 1} {
		if tiers[tier] != want {
			t.Errorf("dormant tier %s=%d, want %d", tier, tiers[tier], want)
		}
	}

	var target model.CampaignTarget
	if err := db.Where("merchant_id = ?", merchant.ID).First(&target).Error; err != nil {
		t.Fatalf("load reanchored campaign target: %v", err)
	}
	if string(target.PeriodStart) != weekStart.Format("2006-01-02") || string(target.PeriodEnd) != dayStart.Format("2006-01-02") {
		t.Errorf("target period=%s..%s, want %s..%s", target.PeriodStart, target.PeriodEnd,
			weekStart.Format("2006-01-02"), dayStart.Format("2006-01-02"))
	}
	var postmortem model.CampaignPostmortem
	if err := db.Where("merchant_id = ?", merchant.ID).First(&postmortem).Error; err != nil {
		t.Fatalf("load reanchored postmortem: %v", err)
	}
	if postmortem.ActualOrders != 12 || postmortem.ActualAmountCents != 58500 || postmortem.ActualNewCustomers != 12 {
		t.Errorf("postmortem actuals=%d/%d/%d, want 12/58500/12",
			postmortem.ActualOrders, postmortem.ActualAmountCents, postmortem.ActualNewCustomers)
	}
	var redemption model.GroupBuyManualRedemption
	if err := db.Where("merchant_id = ?", merchant.ID).First(&redemption).Error; err != nil {
		t.Fatalf("load reanchored manual redemption: %v", err)
	}
	if string(redemption.RedemptionDate) != dayStart.Format("2006-01-02") {
		t.Errorf("redemption date=%s, want %s", redemption.RedemptionDate, dayStart.Format("2006-01-02"))
	}

	var sentinelAfter model.Order
	if err := db.Where("order_no = ?", sentinelOrder.OrderNo).First(&sentinelAfter).Error; err != nil {
		t.Fatalf("load sentinel order after reanchor: %v", err)
	}
	if !sentinelAfter.CreatedAt.Equal(sentinelAt) || sentinelAfter.PaidAt == nil || !sentinelAfter.PaidAt.Equal(sentinelPaidAt) {
		t.Errorf("non-demo sentinel moved: created=%v paid=%v, want %v/%v",
			sentinelAfter.CreatedAt, sentinelAfter.PaidAt, sentinelAt, sentinelPaidAt)
	}

	// Same-anchor rerun is idempotent in both counts and representative times.
	var orderBefore model.Order
	if err := db.Where("order_no = ?", "DEMO-SF-013").First(&orderBefore).Error; err != nil {
		t.Fatalf("load demo order before idempotent rerun: %v", err)
	}
	if _, err := reanchorDemoMerchantDatasetAt(db, anchor); err != nil {
		t.Fatalf("idempotent reanchor rerun: %v", err)
	}
	afterRerun := demoDatasetCounts(t, db)
	for key, want := range after {
		if afterRerun[key] != want {
			t.Errorf("idempotent rerun changed %s count: before=%d after=%d", key, want, afterRerun[key])
		}
	}
	var orderAfter model.Order
	if err := db.Where("order_no = ?", "DEMO-SF-013").First(&orderAfter).Error; err != nil {
		t.Fatalf("load demo order after idempotent rerun: %v", err)
	}
	if !orderAfter.CreatedAt.Equal(orderBefore.CreatedAt) || orderAfter.PaidAt == nil || orderBefore.PaidAt == nil ||
		!orderAfter.PaidAt.Equal(*orderBefore.PaidAt) {
		t.Errorf("idempotent rerun moved demo order: before created=%v paid=%v after created=%v paid=%v",
			orderBefore.CreatedAt, orderBefore.PaidAt, orderAfter.CreatedAt, orderAfter.PaidAt)
	}
}
