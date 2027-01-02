package service

import (
	"errors"
	"testing"

	"go-web-gin-health/internal/model"
)

func TestMerchantOverviewSummaryTrendAndScope(t *testing.T) {
	s, db := newOpsDashboardTestService(t)
	if err := db.AutoMigrate(&model.MerchantPaymentConfig{}, &model.StoreTableConfig{}, &model.StoreTable{}, &model.TableSession{}, &model.TableCartItem{}, &model.TableOrderDetail{}); err != nil { t.Fatal(err) }
	seedOpsDashboardOrders(t, db)
	var store model.Store
	if err := db.Where("merchant_id = ?", 1).First(&store).Error; err != nil { t.Fatal(err) }
	other := model.Store{MerchantID: 2, Name: "他人店"}
	if err := db.Create(&other).Error; err != nil { t.Fatal(err) }
	if err := db.Model(&model.Order{}).Where("merchant_id = ?", 1).Update("store_id", store.ID).Error; err != nil { t.Fatal(err) }
	if err := db.Create(&model.Order{MerchantID: ptrUint(1), StoreID: &store.ID, OrderNo: "OV-PENDING", OrderType: "store_order", Status: "payment_confirming", TotalAmount: 5000}).Error; err != nil { t.Fatal(err) }

	res, err := s.MerchantOverview(1, OpsAnalyticsFilter{Period: "today", StoreID: store.ID})
	if err != nil { t.Fatal(err) }
	if res.Summary.TradeCents != 18000 || res.Summary.OrderCount != 3 || len(res.Trend) != 7 { t.Fatalf("summary=%+v trend=%d", res.Summary, len(res.Trend)) }
	if res.Operations.PaymentConfirming != 1 || res.Operations.PendingOrders != 1 { t.Fatalf("ops=%+v", res.Operations) }
	found := false
	for _, r := range res.Reminders { if r.Key == "payment_confirming" { found = true } }
	if !found { t.Fatalf("reminders=%+v", res.Reminders) }
	if _, err := s.MerchantOverview(1, OpsAnalyticsFilter{Period: "today", StoreID: other.ID}); !errors.Is(err, ErrStoreNotOwned) { t.Fatalf("cross-store err=%v", err) }
	y, err := s.MerchantOverview(1, OpsAnalyticsFilter{Period: "yesterday", StoreID: store.ID})
	if err != nil || y.Summary.Period != "yesterday" || y.Summary.TradeCents != 14000 { t.Fatalf("yesterday=%+v err=%v", y.Summary, err) }
	// 经营数据页近30天走 custom：trend 须为所选范围逐日且与汇总对账。
	today := opsBeijingDay(t, 0)
	c, err := s.MerchantOverview(1, OpsAnalyticsFilter{Period: "custom", StoreID: store.ID,
		StartDate: today.AddDate(0, 0, -29).Format("2006-01-02"), EndDate: today.Format("2006-01-02")})
	if err != nil { t.Fatal(err) }
	if len(c.Trend) != 30 { t.Fatalf("custom trend days=%d", len(c.Trend)) }
	var trendTrade, trendOrders int64
	for _, d := range c.Trend { trendTrade += d.TradeCents; trendOrders += d.OrderCount }
	if trendTrade != c.Summary.TradeCents || trendOrders != c.Summary.OrderCount {
		t.Fatalf("trend trade/orders %d/%d != summary %d/%d", trendTrade, trendOrders, c.Summary.TradeCents, c.Summary.OrderCount)
	}
	last := c.Trend[len(c.Trend)-1]
	if last.Date != today.Format("2006-01-02") || last.TradeCents != 18000 || last.OrderCount != 3 || last.AvgOrderCent != 6000 {
		t.Fatalf("last day=%+v", last)
	}
}
