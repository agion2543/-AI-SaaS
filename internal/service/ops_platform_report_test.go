package service

import (
	"testing"
	"time"

	"go-web-gin-health/internal/model"
)

func TestPlatformPlanSalesGroupsByTier(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	day := time.Date(2026, 12, 9, 12, 0, 0, 0, beijingTimeZone)
	mk := func(no, plan string, price, amount int64, paid *time.Time) {
		o := model.Order{OrderNo: no, OrderType: "merchant_subscription", Amount: amount, TotalAmount: amount, Items: "[]", Status: "completed", PaidAt: paid}
		if plan != "" {
			o.PlanNameSnapshot = &plan
			o.PlanPriceCentsSnapshot = &price
		}
		if err := db.Create(&o).Error; err != nil {
			t.Fatal(err)
		}
	}
	mk("SUB-1", "增长版月付", 19900, 19900, &day)
	mk("SUB-2", "增长版月付", 19900, 19900, &day)
	mk("SUB-3", "增长版年付", 199900, 199900, &day)
	mk("SUB-4", "", 0, 9900, &day)
	mk("SUB-5", "增长版月付", 19900, 19900, nil) // unpaid excluded
	rows := platformPlanSales(db, day.AddDate(0, 0, -1), day.AddDate(0, 0, 1))
	if len(rows) != 3 || rows[0].PlanName != "增长版年付" || rows[1].PaidCount != 2 || rows[1].PaidCents != 39800 || rows[2].PlanName != "未标注套餐" {
		t.Fatalf("unexpected plan sales: %+v", rows)
	}
}
