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
}
