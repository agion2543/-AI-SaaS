package service

import (
	"strings"
	"testing"
	"time"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
)

func TestCustomerOpsLoopConnectsExistingRecords(t *testing.T) {
	s, db := newOpsDashboardTestService(t)
	seedOpsDashboardOrders(t, db)

	var paidOrder model.Order
	if err := db.Where("merchant_id = ? AND paid_at IS NOT NULL AND total_amount > 0", 1).Order("id ASC").First(&paidOrder).Error; err != nil {
		t.Fatalf("read paid order: %v", err)
	}
	// The coupon's OrderID is the issuing (source) order, a different paid
	// order with a different amount; the order that actually spent the
	// coupon is paidOrder, linked via orders.referral_coupon_id. The loop
	// must report the spending order's amount, not the issuing order's.
	var issuingOrder model.Order
	if err := db.Where("merchant_id = ? AND customer_phone = ? AND paid_at IS NOT NULL", 1, "13800000003").First(&issuingOrder).Error; err != nil {
		t.Fatalf("read issuing order: %v", err)
	}
	if issuingOrder.TotalAmount == paidOrder.TotalAmount {
		t.Fatalf("fixture amounts must differ to prove attribution: both %d", paidOrder.TotalAmount)
	}
	usedAt := time.Now()
	coupons := []model.ReferralCoupon{
		{MerchantID: 1, StoreID: 1, CouponNo: "LOOP-USED", OwnerPhone: "13800000001", Amount: 500, Status: "used", OrderID: &issuingOrder.ID, UsedAt: &usedAt},
		{MerchantID: 1, StoreID: 1, CouponNo: "LOOP-UNUSED", OwnerPhone: "13800000002", Amount: 500, Status: "unused"},
		{MerchantID: 2, StoreID: 1, CouponNo: "LOOP-OTHER", OwnerPhone: "13800000003", Amount: 900, Status: "used"},
		// Used but no order spent it (manual redemption): counts as used,
		// contributes no discount/order amount.
		{MerchantID: 1, StoreID: 1, CouponNo: "LOOP-USED-NO-ORDER", OwnerPhone: "13800000002", Amount: 700, Status: "used", OrderID: &issuingOrder.ID, UsedAt: &usedAt},
	}
	for i := range coupons {
		if err := db.Create(&coupons[i]).Error; err != nil {
			t.Fatalf("seed coupon %d: %v", i, err)
		}
	}
	if err := db.Model(&model.Order{}).Where("id = ?", paidOrder.ID).
		Update("referral_coupon_id", coupons[0].ID).Error; err != nil {
		t.Fatalf("link spending order to coupon: %v", err)
	}
	if err := db.Create(&model.CampaignTarget{
		MerchantID: 1, CampaignType: "share_campaign", CampaignID: 9,
		TargetOrders: 12, TargetAmountCents: 30000, TargetNewCustomers: 4,
		PeriodStart: model.PlatformExpenseDate("2026-12-01"), PeriodEnd: model.PlatformExpenseDate("2026-12-07"), CreatedBy: 1,
	}).Error; err != nil {
		t.Fatalf("seed campaign target: %v", err)
	}
	executedAt := time.Now()
	if err := db.Create(&model.AISuggestionExecution{
		MerchantID: 1, Source: model.SuggestionGeneratedBySystem, Title: "处理滞销商品：老汤面",
		Status: model.SuggestionExecutionExecuted, ExecutedAt: &executedAt, EffectNote: "已调整菜单位置",
	}).Error; err != nil {
		t.Fatalf("seed suggestion: %v", err)
	}

	row, err := s.RecordCustomerWakeConfirmation(1, dto.RecordCustomerWakeConfirmationRequest{
		Tier: "light", Action: "executed", Note: "商家已自行联系", RelatedCouponID: &coupons[0].ID,
	}, AuditActor{ID: 7})
	if err != nil {
		t.Fatalf("record wake confirmation: %v", err)
	}
	if row.Status != model.SuggestionExecutionExecuted || row.ExecutedAt == nil || row.Source != "customer_wake_light" {
		t.Fatalf("wake row=%+v", row)
	}
	if !strings.Contains(row.ContentSnapshot, "模板草稿") || !strings.Contains(row.ContentSnapshot, "系统未自动发送") {
		t.Fatalf("wake snapshot must label template/no-auto-send: %q", row.ContentSnapshot)
	}
	if strings.Contains(row.ContentSnapshot, "13800000004") {
		t.Fatalf("wake snapshot leaked a full phone: %q", row.ContentSnapshot)
	}
	if _, err := s.RecordCustomerWakeConfirmation(1, dto.RecordCustomerWakeConfirmationRequest{
		Tier: "medium", Action: "confirmed", RelatedCouponID: &coupons[2].ID,
	}, AuditActor{ID: 7}); err == nil {
		t.Fatal("cross-merchant related coupon must be rejected")
	}

	loop, err := s.CustomerOpsLoop(1)
	if err != nil {
		t.Fatalf("customer ops loop: %v", err)
	}
	if loop.Segments.Total != 7 || loop.Segments.Light != 1 || loop.Segments.Medium != 1 || loop.Segments.Deep != 1 {
		t.Fatalf("segments=%+v, want total 7 and one per dormant tier", loop.Segments)
	}
	if loop.Wake.Confirmed != 1 || loop.Wake.Executed != 1 || len(loop.Wake.Records) != 1 {
		t.Fatalf("wake=%+v", loop.Wake)
	}
	if loop.Coupons.Issued != 3 || loop.Coupons.Used != 2 || loop.Coupons.Unused != 1 ||
		loop.Coupons.RedemptionRate == nil || *loop.Coupons.RedemptionRate != float64(2)*100/3 ||
		loop.Coupons.DiscountAmountCents != 500 || loop.Coupons.UsedOrderAmountCents != paidOrder.TotalAmount {
		t.Fatalf("coupons=%+v paid order amount=%d issuing order amount=%d", loop.Coupons, paidOrder.TotalAmount, issuingOrder.TotalAmount)
	}
	if loop.Campaign.LatestTarget == nil || loop.Campaign.LatestTarget.TargetOrders != 12 ||
		loop.Campaign.LatestPostmortem == nil || loop.Campaign.LatestPostmortem.ActualOrders != 5 {
		t.Fatalf("campaign=%+v", loop.Campaign)
	}
	if loop.Suggestions.Executed != 2 || len(loop.Suggestions.Results) != 2 {
		t.Fatalf("suggestions=%+v", loop.Suggestions)
	}

	other, err := s.CustomerOpsLoop(2)
	if err != nil {
		t.Fatalf("other merchant loop: %v", err)
	}
	if other.Segments.Total != 0 || other.Coupons.Issued != 1 || other.Wake.Executed != 0 {
		t.Fatalf("tenant isolation failed: %+v", other)
	}
}
