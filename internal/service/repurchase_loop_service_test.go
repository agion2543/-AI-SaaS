package service

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"go-web-gin-health/internal/model"
)

func TestRepurchaseLoopFunnelAndRepeatCustomer(t *testing.T) {
	s, db := newOpsDashboardTestService(t)
	if err := db.AutoMigrate(&model.AuditLog{}, &model.CampaignPostmortem{}); err != nil {
		t.Fatal(err)
	}
	seedOpsDashboardOrders(t, db)

	loop, err := s.RepurchaseLoop(1)
	if err != nil {
		t.Fatal(err)
	}
	for _, funnel := range loop.Segments {
		if funnel.IssuedCount != 0 || funnel.RedemptionRate != nil {
			t.Fatalf("empty funnel = %+v", funnel)
		}
	}
	if len(loop.Channels) != 4 || len(loop.ConclusionCard.Actions) > 3 {
		t.Fatalf("channels/card = %d/%+v", len(loop.Channels), loop.ConclusionCard)
	}

	draft, err := s.CustomerSegmentCouponDraft(1, CustomerSegmentCouponDraftRequest{Segment: "light"})
	if err != nil {
		t.Fatal(err)
	}
	result, err := s.ConfirmCustomerSegmentCoupon(1, CustomerSegmentCouponConfirmRequest{
		DraftID: draft.DraftID, Segment: "light", Title: draft.Title,
		ThresholdCents: draft.ThresholdCents, DiscountCents: draft.DiscountCents, ValidDays: draft.ValidDays,
	}, AuditActor{Type: "merchant"})
	if err != nil {
		t.Fatal(err)
	}
	if result.IssuedCount != 1 {
		t.Fatalf("issued = %d", result.IssuedCount)
	}
	var coupon model.ReferralCoupon
	if err := db.Where("merchant_id = ? AND owner_phone = ?", 1, "13800000004").First(&coupon).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&coupon).Update("status", "used").Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	merchantID := uint(1)
	order := model.Order{
		OrderNo: "RP-" + uuid.NewString()[:8], OrderType: "store_order", MerchantID: &merchantID,
		CustomerPhone: "13800000004", TotalAmount: 4500, DiscountAmount: 500, PaidAt: &now, CouponID: &coupon.ID,
	}
	if err := db.Create(&order).Error; err != nil {
		t.Fatal(err)
	}

	loop, err = s.RepurchaseLoop(1)
	if err != nil {
		t.Fatal(err)
	}
	for _, funnel := range loop.Segments {
		if funnel.Segment != "light" {
			continue
		}
		if funnel.IssuedCount != 1 || funnel.RedeemedCount != 1 || funnel.RepeatCustomers != 1 ||
			funnel.OrderCount != 1 || funnel.OrderAmountCents != 4500 || funnel.RedemptionRate == nil || *funnel.RedemptionRate != 1 {
			t.Fatalf("light funnel = %+v", funnel)
		}
	}
	for _, channel := range loop.Channels {
		if channel.Channel == CouponChannelTargeted && (channel.IssuedCount != 1 || channel.RedeemedCount != 1) {
			t.Fatalf("targeted channel = %+v", channel)
		}
	}
	if loop.Source != EvidenceSystemRecorded || loop.Definitions["repeat_customers"] == "" {
		t.Fatalf("source/definitions = %q %+v", loop.Source, loop.Definitions)
	}
}
