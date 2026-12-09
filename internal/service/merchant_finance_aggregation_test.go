package service

import (
	"testing"
	"time"

	"go-web-gin-health/internal/model"
)

func TestMerchantFinanceAggregationMatchesPageDefinitionsAndTenantIsolation(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	if err := db.AutoMigrate(&model.ReferralCoupon{}); err != nil {
		t.Fatal(err)
	}
	merchant, store, _, baseOrder := createSyntheticStoreOrder(t, db, "FIN-AGG-BASE", "completed", 1000, nil)
	otherMerchant, otherStore, _, _ := createSyntheticStoreOrder(t, db, "FIN-AGG-OTHER-BASE", "completed", 1000, nil)
	promotion := model.Promotion{MerchantID: merchant.ID, StoreID: &store.ID, Title: "合成活动", Status: "published"}
	if err := db.Create(&promotion).Error; err != nil {
		t.Fatal(err)
	}
	draft := model.Promotion{MerchantID: merchant.ID, Title: "合成草稿", Status: "draft"}
	if err := db.Create(&draft).Error; err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, time.December, 3, 12, 0, 0, 0, time.Local)
	paidAt := day.Add(time.Hour)
	create := func(orderNo, status, channel string, amount, discount, refunded int64, paid *time.Time, promotionID *uint) model.Order {
		t.Helper()
		order := model.Order{
			OrderNo: orderNo, OrderType: "store_order", MerchantID: &merchant.ID, StoreID: &store.ID,
			Amount: amount, TotalAmount: amount, DiscountAmount: discount, RefundedAmount: refunded,
			Items: "[]", Status: status, PaymentChannel: channel, PaidAt: paid, PromotionID: promotionID,
		}
		if refunded > 0 {
			order.RefundStatus = "partial"
		}
		if err := db.Create(&order).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Model(&model.Order{}).Where("id = ?", order.ID).Updates(map[string]interface{}{
			"created_at": day, "updated_at": day,
		}).Error; err != nil {
			t.Fatal(err)
		}
		return order
	}
	// Base fixture is outside the filtered day after moving its timestamps.
	if err := db.Model(&model.Order{}).Where("id = ?", baseOrder.ID).Updates(map[string]interface{}{
		"created_at": day.AddDate(0, 0, -2), "updated_at": day.AddDate(0, 0, -2),
	}).Error; err != nil {
		t.Fatal(err)
	}
	paidOrder := create("FIN-AGG-PAID", "completed", "merchant_qr", 10000, 1000, 2000, &paidAt, &promotion.ID)
	create("FIN-AGG-PENDING", "pending", "alipay", 3000, 0, 0, nil, nil)
	create("FIN-AGG-CONFIRMING", "payment_confirming", "merchant_qr", 4000, 500, 0, nil, &promotion.ID)
	create("FIN-AGG-RECEIVED-UNPAID", "received", "mock_wechat", 5000, 0, 0, nil, nil)
	other := model.Order{
		OrderNo: "FIN-AGG-OTHER-TENANT", OrderType: "store_order", MerchantID: &otherMerchant.ID, StoreID: &otherStore.ID,
		Amount: 99000, TotalAmount: 99000, Items: "[]", Status: "completed", PaymentChannel: "merchant_qr", PaidAt: &paidAt,
	}
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	refund := model.RefundRecord{
		OrderID: paidOrder.ID, MerchantID: &merchant.ID, StoreID: &store.ID,
		RefundNo: "FIN-AGG-REFUND", Amount: 2000, Status: "success",
	}
	if err := db.Create(&refund).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.RefundRecord{}).Where("id = ?", refund.ID).Updates(map[string]interface{}{
		"created_at": day, "updated_at": day,
	}).Error; err != nil {
		t.Fatal(err)
	}
	// Non-success refunds in range are not money returned yet: the summary
	// must ignore them (detail list below still shows them for reconcile).
	for _, pending := range []model.RefundRecord{
		{OrderID: paidOrder.ID, MerchantID: &merchant.ID, StoreID: &store.ID, RefundNo: "FIN-AGG-REFUND-REVIEW", Amount: 3000, Status: "pending_review"},
		{OrderID: paidOrder.ID, MerchantID: &merchant.ID, StoreID: &store.ID, RefundNo: "FIN-AGG-REFUND-PROCESSING", Amount: 1000, Status: "processing"},
	} {
		if err := db.Create(&pending).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Model(&model.RefundRecord{}).Where("id = ?", pending.ID).Updates(map[string]interface{}{
			"created_at": day, "updated_at": day,
		}).Error; err != nil {
			t.Fatal(err)
		}
	}
	// The paid promotion order also spent a 400 reward coupon, already
	// included in its 1000 discount_amount: promotion effect discount is
	// 600, the coupon part must not be counted again here.
	coupon := model.ReferralCoupon{
		MerchantID: merchant.ID, StoreID: store.ID, CouponNo: "FIN-AGG-COUPON",
		OwnerPhone: "13800000001", Amount: 400, Status: "used",
	}
	if err := db.Create(&coupon).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.Order{}).Where("id = ?", paidOrder.ID).
		Update("referral_coupon_id", coupon.ID).Error; err != nil {
		t.Fatal(err)
	}
	settlement := model.MerchantSettlement{MerchantID: merchant.ID, Status: "paid", NetAmountCents: 8000}
	if err := db.Create(&settlement).Error; err != nil {
		t.Fatal(err)
	}

	service := NewOrderService(db)
	filter := MerchantFinanceFilter{StartDate: "2026-12-03", EndDate: "2026-12-03", StoreID: &store.ID}
	summary, err := service.MerchantFinanceSummary(merchant.ID, filter)
	if err != nil {
		t.Fatal(err)
	}
	if summary.OrderCount != 4 || summary.ReceivableAmount != 22000 || summary.PendingCustomerCount != 1 || summary.PendingCustomerAmount != 3000 ||
		summary.UnconfirmedCount != 1 || summary.UnconfirmedAmount != 4000 || summary.PaidCount != 1 || summary.PaidAmount != 10000 ||
		summary.RefundCount != 1 || summary.RefundAmount != 2000 || summary.NetAmount != 8000 || summary.RefundRatePercent != 20 ||
		summary.ExceptionCount != 4 || summary.PendingSettlementCount != 1 {
		t.Fatalf("unexpected finance summary: %+v", summary)
	}
	income, total, err := service.MerchantFinanceOrders(merchant.ID, filter, "income", 1, 1)
	if err != nil || total != 1 || len(income) != 1 || income[0].ID != paidOrder.ID {
		t.Fatalf("income page total=%d rows=%+v err=%v", total, income, err)
	}
	exceptions, total, err := service.MerchantFinanceOrders(merchant.ID, filter, "exception", 2, 2)
	if err != nil || total != 4 || len(exceptions) != 2 {
		t.Fatalf("exception page total=%d rows=%d err=%v", total, len(exceptions), err)
	}
	refunds, total, err := service.MerchantRefundsPage(merchant.ID, filter, 1, 10)
	if err != nil || total != 3 || len(refunds) != 3 {
		t.Fatalf("refund detail page keeps every status for reconcile: total=%d rows=%d err=%v", total, len(refunds), err)
	}
	settlementSummary, settlements, total, err := service.MerchantSettlementsPage(merchant.ID, 1, 10)
	if err != nil || total != 1 || len(settlements) != 1 || settlementSummary.PendingOrderCount != 1 ||
		settlementSummary.PendingNetAmount != 8000 || settlementSummary.PaidSettlementAmount != 8000 {
		t.Fatalf("settlement page summary=%+v total=%d rows=%d err=%v", settlementSummary, total, len(settlements), err)
	}
	monthly, err := service.MerchantFinanceMonthly(merchant.ID, "2026-12")
	if err != nil {
		t.Fatal(err)
	}
	if monthly.MonthOrders != 5 || monthly.PaidCount != 1 || monthly.PaidAmount != 10000 || monthly.RefundAmount != 2000 ||
		monthly.CompletedCount != 2 || monthly.RefundedOrderCount != 1 || len(monthly.Daily) != 14 {
		t.Fatalf("unexpected monthly summary: %+v", monthly)
	}
	// P1-C: evidence grading matches OpsAnalytics; channel L3/R2 stay null.
	if monthly.MerchantConfirmedAmount != 10000 || monthly.UnverifiedAmount != 0 ||
		monthly.ChannelVerifiedAmount != nil || monthly.ChannelRefundAmount != nil ||
		monthly.ManualRefundAmount != 0 || monthly.UnverifiedRefundAmount != 2000 || monthly.NetAmount != 8000 {
		t.Fatalf("monthly evidence grading mismatch: %+v", monthly)
	}
	effects, err := service.MerchantPromotionEffects(merchant.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Only the paid promotion order counts (the payment_confirming one is
	// excluded entirely), and its discount excludes the 400 reward coupon.
	if effects.Summary.OrderCount != 1 || effects.Summary.PaidCount != 1 || effects.Summary.DiscountAmount != 600 ||
		effects.Summary.RevenueAmount != 10000 || effects.PromotionCounts["published"] != 1 || effects.PromotionCounts["draft"] != 1 {
		t.Fatalf("unexpected promotion effects: %+v", effects)
	}
}

func TestMerchantFinanceUsesShanghaiTimezone(t *testing.T) {
	// Server-local zone must not matter: run with Local=UTC and check an
	// order paid at 00:30 Beijing on Dec 3 (Dec 2 16:30 UTC) lands on
	// Dec 3 / in December, not on the UTC date.
	originalLocal := time.Local
	time.Local = time.UTC
	defer func() { time.Local = originalLocal }()

	db := newOrderBoundaryTestDB(t)
	paidAt := time.Date(2026, time.December, 3, 0, 30, 0, 0, beijingTimeZone)
	merchant, store, _, order := createSyntheticStoreOrder(t, db, "FIN-TZ-1", "completed", 10000, &paidAt)
	if err := db.Model(&model.Order{}).Where("id = ?", order.ID).Updates(map[string]interface{}{
		"created_at": paidAt, "updated_at": paidAt,
	}).Error; err != nil {
		t.Fatal(err)
	}
	service := NewOrderService(db)
	summary, err := service.MerchantFinanceSummary(merchant.ID, MerchantFinanceFilter{
		StartDate: "2026-12-03", EndDate: "2026-12-03", StoreID: &store.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if summary.PaidCount != 1 || summary.PaidAmount != 10000 {
		t.Fatalf("Dec 3 Beijing summary paid=%d/%d, want 1/10000", summary.PaidCount, summary.PaidAmount)
	}
	previous, err := service.MerchantFinanceSummary(merchant.ID, MerchantFinanceFilter{
		StartDate: "2026-12-02", EndDate: "2026-12-02", StoreID: &store.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if previous.PaidCount != 0 {
		t.Fatalf("Dec 2 Beijing summary paid=%d, want 0", previous.PaidCount)
	}
	monthly, err := service.MerchantFinanceMonthly(merchant.ID, "2026-12")
	if err != nil {
		t.Fatal(err)
	}
	if monthly.PaidCount != 1 || monthly.PaidAmount != 10000 || monthly.MonthOrders != 1 {
		t.Fatalf("December Beijing monthly=%+v, want paid 1/10000 orders 1", monthly)
	}
	november, err := service.MerchantFinanceMonthly(merchant.ID, "2026-11")
	if err != nil {
		t.Fatal(err)
	}
	if november.PaidCount != 0 || november.MonthOrders != 0 {
		t.Fatalf("November Beijing monthly=%+v, want zero", november)
	}
}
