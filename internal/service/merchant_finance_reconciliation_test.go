package service

import (
	"strings"
	"testing"
	"time"

	"go-web-gin-health/internal/model"
)

func TestMerchantFinanceReconciliationWeekMonthCustomAndDemoExclusion(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	if err := db.AutoMigrate(&model.ReferralCoupon{}); err != nil {
		t.Fatal(err)
	}
	merchant, store, _, baseOrder := createSyntheticStoreOrder(t, db, "RECON-BASE", "completed", 1000, nil)
	otherMerchant, otherStore, _, _ := createSyntheticStoreOrder(t, db, "RECON-OTHER-BASE", "completed", 1000, nil)
	// Keep the base fixtures out of every window below.
	for _, id := range []uint{baseOrder.ID} {
		if err := db.Model(&model.Order{}).Where("id = ?", id).Updates(map[string]interface{}{
			"created_at": time.Date(2026, time.November, 1, 12, 0, 0, 0, beijingTimeZone),
			"updated_at": time.Date(2026, time.November, 1, 12, 0, 0, 0, beijingTimeZone),
		}).Error; err != nil {
			t.Fatal(err)
		}
	}

	// Anchor week: Mon 2026-11-30 .. Sun 2026-12-06 (Beijing).
	monday := time.Date(2026, time.November, 30, 10, 0, 0, 0, beijingTimeZone)
	wednesday := time.Date(2026, time.December, 2, 12, 0, 0, 0, beijingTimeZone)
	create := func(orderNo string, merchantID, storeID uint, total, discount int64, paidAt *time.Time) model.Order {
		t.Helper()
		order := model.Order{
			OrderNo: orderNo, OrderType: "store_order", MerchantID: &merchantID, StoreID: &storeID,
			Amount: total + discount, TotalAmount: total, DiscountAmount: discount,
			Items: "[]", Status: "completed", PaymentChannel: "merchant_qr", PaidAt: paidAt,
			CustomerPhone: "13800138000",
		}
		if paidAt == nil {
			order.Status = "pending"
		}
		if err := db.Create(&order).Error; err != nil {
			t.Fatal(err)
		}
		return order
	}
	// Paid 100.00 with 10.00 discount of which 4.00 is a reward coupon:
	// discount reports 6.00, coupon reports 4.00, never double-counted.
	paidOrder := create("SORD-RECON-1", merchant.ID, store.ID, 10000, 1000, &wednesday)
	coupon := model.ReferralCoupon{
		MerchantID: merchant.ID, StoreID: store.ID, CouponNo: "RECON-COUPON",
		OwnerPhone: "13800138000", Amount: 400, Status: "used",
	}
	if err := db.Create(&coupon).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.Order{}).Where("id = ?", paidOrder.ID).Update("referral_coupon_id", coupon.ID).Error; err != nil {
		t.Fatal(err)
	}
	create("SORD-RECON-2", merchant.ID, store.ID, 5000, 0, &monday)
	create("SORD-RECON-UNPAID", merchant.ID, store.ID, 7000, 0, nil)
	// Demo order inside the window: excluded, only counted as excluded.
	create("DEMO-SF-001", merchant.ID, store.ID, 99000, 0, &wednesday)
	// Other tenant must never leak in.
	create("SORD-RECON-OTHER", otherMerchant.ID, otherStore.ID, 88000, 0, &wednesday)
	// Paid the following Monday: outside the anchor week, inside December.
	nextMonday := time.Date(2026, time.December, 7, 9, 0, 0, 0, beijingTimeZone)
	create("SORD-RECON-NEXT-WEEK", merchant.ID, store.ID, 3000, 0, &nextMonday)

	createRefund := func(refundNo string, orderID uint, amount int64, status string, createdAt time.Time) {
		t.Helper()
		refund := model.RefundRecord{
			OrderID: orderID, MerchantID: &merchant.ID, StoreID: &store.ID,
			RefundNo: refundNo, Amount: amount, Status: status,
		}
		if err := db.Create(&refund).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Model(&model.RefundRecord{}).Where("id = ?", refund.ID).Updates(map[string]interface{}{
			"created_at": createdAt, "updated_at": createdAt,
		}).Error; err != nil {
			t.Fatal(err)
		}
	}
	createRefund("RECON-REFUND-OK", paidOrder.ID, 2000, "success", wednesday)
	createRefund("RECON-REFUND-REVIEW", paidOrder.ID, 1500, "pending_review", wednesday)
	createRefund("DEMO-REFUND-001", paidOrder.ID, 9900, "success", wednesday)

	service := NewOrderService(db)
	week, err := service.MerchantFinanceReconciliation(merchant.ID, MerchantFinanceReconciliationRequest{
		Period: "week", AnchorDate: "2026-12-02", StoreID: &store.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if week.StartDate != "2026-11-30" || week.EndDate != "2026-12-06" || len(week.Daily) != 7 {
		t.Fatalf("week window = %s..%s daily=%d", week.StartDate, week.EndDate, len(week.Daily))
	}
	if week.OrderCount != 2 || week.PaidAmount != 15000 || week.DiscountAmount != 600 || week.CouponAmount != 400 ||
		week.RefundCount != 1 || week.RefundAmount != 2000 || week.NetAmount != 13000 ||
		week.ExcludedDemoOrderCount != 1 || week.ExcludedDemoRefundCount != 1 {
		t.Fatalf("unexpected week reconciliation: %+v", week)
	}
	if week.Disclaimer != MerchantFinanceReconciliationDisclaimer ||
		!strings.Contains(week.Disclaimer, "非计税凭证") || !strings.Contains(week.Disclaimer, "不等于门店全部营收") {
		t.Fatalf("disclaimer missing: %q", week.Disclaimer)
	}
	// Daily buckets: Monday paid 50.00, Wednesday paid 100.00 - refund 20.00.
	if week.Daily[0].Date != "2026-11-30" || week.Daily[0].PaidAmount != 5000 || week.Daily[0].NetAmount != 5000 {
		t.Fatalf("monday bucket: %+v", week.Daily[0])
	}
	if week.Daily[2].Date != "2026-12-02" || week.Daily[2].PaidAmount != 10000 || week.Daily[2].DiscountAmount != 600 ||
		week.Daily[2].CouponAmount != 400 || week.Daily[2].RefundAmount != 2000 || week.Daily[2].NetAmount != 8000 {
		t.Fatalf("wednesday bucket: %+v", week.Daily[2])
	}

	month, err := service.MerchantFinanceReconciliation(merchant.ID, MerchantFinanceReconciliationRequest{
		Period: "month", AnchorDate: "2026-12-15",
	})
	if err != nil {
		t.Fatal(err)
	}
	// December: Wed order + next-Monday order (Monday 11-30 is November).
	if month.StartDate != "2026-12-01" || month.EndDate != "2026-12-31" || len(month.Daily) != 31 ||
		month.OrderCount != 2 || month.PaidAmount != 13000 || month.NetAmount != 11000 {
		t.Fatalf("unexpected month reconciliation: %+v", month)
	}

	custom, err := service.MerchantFinanceReconciliation(merchant.ID, MerchantFinanceReconciliationRequest{
		StartDate: "2026-12-02", EndDate: "2026-12-02",
	})
	if err != nil {
		t.Fatal(err)
	}
	if custom.Period != "custom" || custom.OrderCount != 1 || custom.PaidAmount != 10000 || custom.NetAmount != 8000 {
		t.Fatalf("unexpected custom reconciliation: %+v", custom)
	}

	for _, bad := range []MerchantFinanceReconciliationRequest{
		{Period: "year"},
		{Period: "week", AnchorDate: "2026/12/02"},
		{Period: "custom", StartDate: "2026-12-03", EndDate: "2026-12-02"},
		{Period: "custom", StartDate: "2025-01-01", EndDate: "2026-12-31"},
		{},
	} {
		if _, err := service.MerchantFinanceReconciliation(merchant.ID, bad); err == nil {
			t.Fatalf("request %+v unexpectedly accepted", bad)
		}
	}
	if _, err := service.MerchantFinanceReconciliation(0, MerchantFinanceReconciliationRequest{Period: "week"}); err == nil {
		t.Fatal("merchant id 0 unexpectedly accepted")
	}
}

// A refund bucketed into a period with no paid orders makes the net
// negative; daily nets must add up to the period net (no 0-flooring).
func TestMerchantFinanceReconciliationNegativeNetDailySum(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	if err := db.AutoMigrate(&model.ReferralCoupon{}); err != nil {
		t.Fatal(err)
	}
	merchant, store, _, baseOrder := createSyntheticStoreOrder(t, db, "RECON-NEG-BASE", "completed", 1000, nil)
	_ = store
	refundDay := time.Date(2026, time.December, 10, 12, 0, 0, 0, beijingTimeZone)
	refund := model.RefundRecord{
		OrderID: baseOrder.ID, MerchantID: &merchant.ID, RefundNo: "RECON-NEG-REFUND",
		Amount: 3000, Status: "success",
	}
	if err := db.Create(&refund).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.RefundRecord{}).Where("id = ?", refund.ID).
		Updates(map[string]interface{}{"created_at": refundDay, "updated_at": refundDay}).Error; err != nil {
		t.Fatal(err)
	}
	// Non-success refunds must not reduce the net.
	pending := model.RefundRecord{
		OrderID: baseOrder.ID, MerchantID: &merchant.ID, RefundNo: "RECON-NEG-PENDING",
		Amount: 9999, Status: "pending_review",
	}
	if err := db.Create(&pending).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.RefundRecord{}).Where("id = ?", pending.ID).
		Updates(map[string]interface{}{"created_at": refundDay, "updated_at": refundDay}).Error; err != nil {
		t.Fatal(err)
	}
	service := NewOrderService(db)
	out, err := service.MerchantFinanceReconciliation(merchant.ID, MerchantFinanceReconciliationRequest{
		StartDate: "2026-12-09", EndDate: "2026-12-11",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.PaidAmount != 0 || out.RefundAmount != 3000 || out.NetAmount != -3000 {
		t.Fatalf("negative net mismatch: %+v", out)
	}
	var dailySum int64
	for _, day := range out.Daily {
		dailySum += day.NetAmount
	}
	if dailySum != out.NetAmount {
		t.Fatalf("daily net sum %d != period net %d", dailySum, out.NetAmount)
	}
}
