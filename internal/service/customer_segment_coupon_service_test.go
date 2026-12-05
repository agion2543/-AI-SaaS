package service

import (
	"errors"
	"strings"
	"testing"
	"time"

	"go-web-gin-health/internal/model"
)

func TestCustomerSegmentCouponDraftConfirmReviewAndIdempotency(t *testing.T) {
	s, db := newOpsDashboardTestService(t)
	if err := db.AutoMigrate(&model.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	seedOpsDashboardOrders(t, db)

	overview, err := s.CustomerSegmentCouponOverview(1)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int64{}
	for _, segment := range overview.Segments {
		counts[segment.Key] = segment.Count
		for _, phone := range segment.SamplePhones {
			if !strings.Contains(phone, "****") {
				t.Fatalf("sample phone not masked: %q", phone)
			}
		}
	}
	// Seeded profiles: A regular, B/C/old-order new, D/E/F dormant tiers.
	if counts["regular"] != 1 || counts["new"] != 3 || counts["light"] != 1 || counts["medium"] != 1 || counts["deep"] != 1 {
		t.Fatalf("segment counts=%v", counts)
	}
	if overview.Source != EvidenceSystemRecorded || len(overview.Batches) != 0 {
		t.Fatalf("overview=%+v", overview)
	}

	draft, err := s.CustomerSegmentCouponDraft(1, CustomerSegmentCouponDraftRequest{Segment: "light"})
	if err != nil {
		t.Fatal(err)
	}
	if draft.RecipientCount != 1 || draft.DraftID == "" || len(draft.Actions) != 4 {
		t.Fatalf("draft=%+v", draft)
	}
	var coupons int64
	db.Model(&model.ReferralCoupon{}).Count(&coupons)
	if coupons != 0 {
		t.Fatalf("draft issued %d coupons, want 0", coupons)
	}

	req := CustomerSegmentCouponConfirmRequest{
		DraftID: draft.DraftID, Segment: "light", Title: draft.Title,
		ThresholdCents: draft.ThresholdCents, DiscountCents: draft.DiscountCents, ValidDays: draft.ValidDays,
	}
	result, err := s.ConfirmCustomerSegmentCoupon(1, req, AuditActor{Type: "merchant_admin"})
	if err != nil {
		t.Fatal(err)
	}
	if result.IssuedCount != 1 || result.AlreadyIssued || result.Review.IssuedCount != 1 || result.Review.UnusedCount != 1 {
		t.Fatalf("confirm=%+v", result)
	}
	again, err := s.ConfirmCustomerSegmentCoupon(1, req, AuditActor{Type: "merchant_admin"})
	if err != nil {
		t.Fatal(err)
	}
	if !again.AlreadyIssued || again.IssuedCount != 1 {
		t.Fatalf("re-confirm=%+v, want idempotent", again)
	}
	db.Model(&model.ReferralCoupon{}).Count(&coupons)
	if coupons != 1 {
		t.Fatalf("coupons=%d, want 1 after duplicate confirm", coupons)
	}
	var coupon model.ReferralCoupon
	if err := db.First(&coupon).Error; err != nil {
		t.Fatal(err)
	}
	if coupon.OwnerType != "segment_light" || coupon.OwnerPhone != "13800000004" {
		t.Fatalf("coupon=%+v", coupon)
	}
	var audits int64
	db.Model(&model.AuditLog{}).Where("action = ?", "merchant_coupon_issue").Count(&audits)
	if audits != 1 {
		t.Fatalf("issue audits=%d, want 1", audits)
	}

	// Simulate redemption through a paid order spending the coupon.
	now := time.Now()
	if err := db.Model(&coupon).Updates(map[string]interface{}{"status": "used", "used_at": &now}).Error; err != nil {
		t.Fatal(err)
	}
	order := model.Order{
		OrderNo: "SEG-REVIEW-1", OrderType: "store_order", MerchantID: ptrUint(1),
		StoreID: &coupon.StoreID, CustomerPhone: coupon.OwnerPhone, TotalAmount: 4500,
		DiscountAmount: 500, CouponID: &coupon.ID, PaidAt: &now, Status: "completed",
	}
	if err := db.Create(&order).Error; err != nil {
		t.Fatal(err)
	}
	overview, err = s.CustomerSegmentCouponOverview(1)
	if err != nil {
		t.Fatal(err)
	}
	if len(overview.Batches) != 1 {
		t.Fatalf("batches=%+v", overview.Batches)
	}
	batch := overview.Batches[0]
	if batch.IssuedCount != 1 || batch.RedeemedCount != 1 || batch.OrderCount != 1 || batch.OrderAmountCents != 4500 || batch.DiscountCents != 500 {
		t.Fatalf("review=%+v", batch)
	}
	if batch.Source != EvidenceSystemRecorded {
		t.Fatalf("review source=%q", batch.Source)
	}
}

func TestCustomerSegmentCouponBasicFreeBlockedAndValidation(t *testing.T) {
	s, db := newOpsDashboardTestService(t)
	merchant := model.Merchant{Name: "基础免费分层券商家", Status: "active", SubscriptionStatus: model.MerchantSubscriptionStatusFree, SubscriptionPlan: model.MerchantBasicFreePlanName}
	if err := db.Create(&merchant).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.CustomerSegmentCouponOverview(merchant.ID); !errors.Is(err, errMerchantGrowthPlanRequired) {
		t.Fatalf("overview err=%v", err)
	}
	if _, err := s.CustomerSegmentCouponDraft(merchant.ID, CustomerSegmentCouponDraftRequest{Segment: "new"}); !errors.Is(err, errMerchantGrowthPlanRequired) {
		t.Fatalf("draft err=%v", err)
	}
	if _, err := s.ConfirmCustomerSegmentCoupon(merchant.ID, CustomerSegmentCouponConfirmRequest{DraftID: "x", Segment: "new", DiscountCents: 500, ValidDays: 14}, AuditActor{}); !errors.Is(err, errMerchantGrowthPlanRequired) {
		t.Fatalf("confirm err=%v", err)
	}
	if _, err := s.CustomerSegmentCouponDraft(1, CustomerSegmentCouponDraftRequest{Segment: "bogus"}); err == nil {
		t.Fatal("bogus segment must error")
	}
	if _, err := s.ConfirmCustomerSegmentCoupon(1, CustomerSegmentCouponConfirmRequest{DraftID: "x", Segment: "new", DiscountCents: 0, ValidDays: 14}, AuditActor{}); err == nil {
		t.Fatal("zero discount must error")
	}
}
