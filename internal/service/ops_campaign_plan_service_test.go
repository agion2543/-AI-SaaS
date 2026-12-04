package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"go-web-gin-health/internal/model"
)

func TestOpsCampaignPlanTemplateFallbackAndNoWrites(t *testing.T) {
	s, db := newOpsDashboardTestService(t)
	seedOpsDashboardOrders(t, db)
	var promotionsBefore, couponsBefore int64
	db.Model(&model.Promotion{}).Count(&promotionsBefore)
	db.Model(&model.ReferralCoupon{}).Count(&couponsBefore)

	plan, err := s.OpsCampaignPlan(context.Background(), 1, "dormant_wake")
	if err != nil {
		t.Fatalf("campaign plan: %v", err)
	}
	if plan.SelectedPlaybook.Key != "dormant_wake" || plan.SelectedPlaybook.Source != EvidenceMethodTemplate {
		t.Fatalf("playbook=%+v, want dormant_wake method template", plan.SelectedPlaybook)
	}
	if len(plan.Playbooks) != 4 {
		t.Fatalf("playbooks=%d, want 4", len(plan.Playbooks))
	}
	for _, item := range plan.Playbooks {
		if item.Source != EvidenceMethodTemplate {
			t.Fatalf("playbook %s source=%q, want method-template label", item.Key, item.Source)
		}
	}
	if plan.Facts.Source != EvidenceSystemRecorded || plan.Facts.OrderCount == 0 || plan.Facts.DormantCustomers != 3 {
		t.Fatalf("facts=%+v, want seeded system aggregates", plan.Facts)
	}
	if plan.Explanation.GeneratedBy != "template" || !plan.Explanation.Fallback || plan.Explanation.Source != EvidenceTemplate {
		t.Fatalf("explanation=%+v, want labelled template fallback", plan.Explanation)
	}
	joined := plan.Goal + plan.Mechanic + plan.PosterCopy.Headline + plan.Note + plan.Explanation.Text
	for _, forbidden := range []string{"同商圈均值", "热度", "曝光", "保证获客", "13800000099"} {
		if strings.Contains(joined, forbidden) {
			t.Fatalf("plan leaked forbidden claim/data %q: %s", forbidden, joined)
		}
	}
	var promotionsAfter, couponsAfter, usage int64
	db.Model(&model.Promotion{}).Count(&promotionsAfter)
	db.Model(&model.ReferralCoupon{}).Count(&couponsAfter)
	db.Model(&model.MerchantAIUsageLog{}).Count(&usage)
	if promotionsAfter != promotionsBefore || couponsAfter != couponsBefore {
		t.Fatalf("plan wrote promotions/coupons: %d->%d, %d->%d", promotionsBefore, promotionsAfter, couponsBefore, couponsAfter)
	}
	if usage != 0 {
		t.Fatalf("usage rows=%d, want 0 without model", usage)
	}
}

func TestOpsCampaignPlanBasicFreeBlockedAndBadPlaybook(t *testing.T) {
	s, db := newOpsDashboardTestService(t)
	merchant := model.Merchant{Name: "基础免费活动方案商家", Status: "active", SubscriptionStatus: model.MerchantSubscriptionStatusFree, SubscriptionPlan: model.MerchantBasicFreePlanName}
	if err := db.Create(&merchant).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.OpsCampaignPlan(context.Background(), merchant.ID, ""); !errors.Is(err, errMerchantGrowthPlanRequired) {
		t.Fatalf("basic-free campaign plan err=%v, want growth-plan error", err)
	}
	if _, err := s.OpsCampaignPlan(context.Background(), 1, "fake_case"); err == nil {
		t.Fatal("unknown playbook must error")
	}
}
