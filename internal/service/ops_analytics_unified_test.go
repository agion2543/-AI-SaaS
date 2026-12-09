package service

import (
	"errors"
	"testing"
	"time"

	"go-web-gin-health/internal/model"
)

// P1-B: unified analytics must reconcile (daily sums = summary, L1=L2+L0
// with L3 null, R1=R1-M+R1-U with R2 null), respect store filter, and reject
// a store owned by another merchant.
func TestOpsAnalyticsReconcilesAndStoreScope(t *testing.T) {
	s, db := newOpsDashboardTestService(t)
	seedOpsDashboardOrders(t, db)
	var store model.Store
	if err := db.Where("merchant_id = ?", 1).First(&store).Error; err != nil {
		t.Fatalf("store: %v", err)
	}
	other := model.Store{MerchantID: 2, Name: "他人店"}
	if err := db.Create(&other).Error; err != nil {
		t.Fatalf("other store: %v", err)
	}
	// Tag today's orders: one merchant_qr (L2), rest unverified (L0), all in store.
	today := opsBeijingDay(t, 0)
	dayStart := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, beijingTimeZone)
	var orders []model.Order
	if err := db.Where("merchant_id = ? AND paid_at >= ?", 1, dayStart).Find(&orders).Error; err != nil {
		t.Fatalf("orders: %v", err)
	}
	for i := range orders {
		orders[i].StoreID = &store.ID
		if i == 0 {
			orders[i].PaymentChannel = "merchant_qr"
		}
		if err := db.Save(&orders[i]).Error; err != nil {
			t.Fatalf("tag order: %v", err)
		}
	}
	// Manual refund today (R1-M) on top of the seeded unverified refund (R1-U).
	if err := db.Create(&model.RefundRecord{
		BaseModel: model.BaseModel{CreatedAt: today}, OrderID: orders[0].ID,
		MerchantID: ptrUint(1), StoreID: &store.ID, RefundNo: "OPS-R2",
		Amount: 500, Status: "success", RawPayload: `{"source":"manual_record"}`,
	}).Error; err != nil {
		t.Fatalf("manual refund: %v", err)
	}

	res, err := s.OpsAnalytics(1, OpsAnalyticsFilter{Period: "today", StoreID: store.ID})
	if err != nil {
		t.Fatalf("analytics: %v", err)
	}
	if res.TradeCents != 18000 || res.OrderCount != 3 {
		t.Fatalf("L1=%d orders=%d, want 18000/3", res.TradeCents, res.OrderCount)
	}
	if res.MerchantConfirmedCents+res.UnverifiedCents != res.TradeCents {
		t.Fatalf("L2+L0=%d != L1=%d", res.MerchantConfirmedCents+res.UnverifiedCents, res.TradeCents)
	}
	if res.ChannelVerifiedCents != nil || res.ChannelRefundCents != nil {
		t.Fatalf("L3/R2 must be null when channel not connected")
	}
	if res.RefundCents != 2500 || res.ManualRefundCents != 500 || res.UnverifiedRefundCents != 2000 {
		t.Fatalf("R1=%d R1-M=%d R1-U=%d, want 2500/500/2000", res.RefundCents, res.ManualRefundCents, res.UnverifiedRefundCents)
	}
	if res.NetCents != res.TradeCents-res.RefundCents {
		t.Fatalf("net=%d", res.NetCents)
	}
	var dailyTrade, dailyRefund, dailyOrders int64
	for _, d := range res.Daily {
		dailyTrade += d.TradeCents
		dailyRefund += d.RefundCents
		dailyOrders += d.OrderCount
	}
	if dailyTrade != res.TradeCents || dailyRefund != res.RefundCents || dailyOrders != res.OrderCount {
		t.Fatalf("daily sums %d/%d/%d != summary %d/%d/%d", dailyTrade, dailyRefund, dailyOrders, res.TradeCents, res.RefundCents, res.OrderCount)
	}
	if len(res.Products) == 0 {
		t.Fatalf("products empty, want ranking from order_items")
	}
	// Cross-merchant store must be rejected on every analytics entry.
	if _, err := s.OpsAnalytics(1, OpsAnalyticsFilter{Period: "today", StoreID: other.ID}); !errors.Is(err, ErrStoreNotOwned) {
		t.Fatalf("analytics other store err=%v, want ErrStoreNotOwned", err)
	}
	todayStr := time.Now().In(beijingTimeZone).Format("2006-01-02")
	if _, err := s.OpsDailySummary(1, todayStr, other.ID); !errors.Is(err, ErrStoreNotOwned) {
		t.Fatalf("daily other store err=%v", err)
	}
	if _, err := s.OpsPeriodComparisons(1, todayStr, other.ID); !errors.Is(err, ErrStoreNotOwned) {
		t.Fatalf("period other store err=%v", err)
	}
	if _, err := s.OpsProductHealth(1, 30, other.ID); !errors.Is(err, ErrStoreNotOwned) {
		t.Fatalf("product other store err=%v", err)
	}
	if _, err := s.MonthlyReview(1, todayStr[:7], other.ID); !errors.Is(err, ErrStoreNotOwned) {
		t.Fatalf("monthly other store err=%v", err)
	}
	// Store-scoped daily matches unified today.
	daily, err := s.OpsDailySummary(1, todayStr, store.ID)
	if err != nil {
		t.Fatalf("daily store: %v", err)
	}
	if daily.TradeAmount != res.TradeCents || daily.RefundAmount != res.RefundCents {
		t.Fatalf("daily %d/%d != analytics %d/%d", daily.TradeAmount, daily.RefundAmount, res.TradeCents, res.RefundCents)
	}
	// Custom range validation.
	if _, err := s.OpsAnalytics(1, OpsAnalyticsFilter{Period: "custom", StartDate: "2026-12-09", EndDate: "2026-12-01"}); err == nil {
		t.Fatalf("custom reversed range must error")
	}
}
