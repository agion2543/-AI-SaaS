package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"go-web-gin-health/internal/model"
)

func TestOpsAnomalyReviewRuleStatsAndTemplateFallback(t *testing.T) {
	s, db := newOpsDashboardTestService(t)
	seedOpsDashboardOrders(t, db)
	now := time.Now().In(beijingTimeZone)
	// Two payment-confirming backlog orders, oldest 30h.
	for i, hours := range []int{30, 2} {
		created := now.Add(-time.Duration(hours) * time.Hour)
		order := model.Order{
			OrderNo: "ANOMALY-BACKLOG-" + string(rune('A'+i)), OrderType: "store_order",
			MerchantID: ptrUint(1), CustomerPhone: "13800000099", Channel: "store_qr",
			TotalAmount: 2500, Status: "payment_confirming",
			BaseModel: model.BaseModel{CreatedAt: created, UpdatedAt: created},
		}
		if err := db.Create(&order).Error; err != nil {
			t.Fatalf("seed backlog order: %v", err)
		}
	}
	// Executed suggestion 10 days ago: before/after windows both have data.
	executedAt := opsBeijingDay(t, 10)
	if err := db.Create(&model.AISuggestionExecution{
		MerchantID: 1, Source: model.SuggestionGeneratedBySystem,
		Title: "处理滞销商品：沙拉", ContentSnapshot: "seeded",
		Status: model.SuggestionExecutionExecuted, ExecutedAt: &executedAt,
		EffectNote: "已调整菜单位置",
	}).Error; err != nil {
		t.Fatalf("seed executed suggestion: %v", err)
	}

	review, err := s.OpsAnomalyReview(context.Background(), 1, true)
	if err != nil {
		t.Fatalf("anomaly review: %v", err)
	}
	if len(review.Anomalies) != 4 {
		t.Fatalf("anomalies=%d, want 4", len(review.Anomalies))
	}
	byKey := map[string]OpsAnomalyItem{}
	for _, item := range review.Anomalies {
		byKey[item.Key] = item
		if item.Source != EvidenceSystemRecorded || item.AnalysisSource != EvidenceRuleStats {
			t.Fatalf("anomaly %s labels source=%q analysis=%q, want 系统记录/规则统计", item.Key, item.Source, item.AnalysisSource)
		}
		if strings.Contains(item.Evidence, "13800000099") {
			t.Fatalf("anomaly %s leaked a full phone number", item.Key)
		}
	}
	backlog := byKey["payment_confirming_backlog"]
	if backlog.Current != 2 || backlog.Severity != "high" {
		t.Fatalf("backlog=%+v, want current=2 severity=high (oldest >=24h)", backlog)
	}
	if byKey["dormant_growth"].Current != 3 {
		t.Fatalf("dormant current=%d, want 3 seeded dormant customers", byKey["dormant_growth"].Current)
	}
	if byKey["slow_products"].Current == 0 {
		t.Fatalf("slow products current=0, want seeded slow/unsold counted: %+v", byKey["slow_products"])
	}
	// No model wired: explanation must be labelled template fallback and
	// must not record AI usage.
	if review.Explanation.GeneratedBy != "template" || !review.Explanation.Fallback || review.Explanation.Source != EvidenceTemplate {
		t.Fatalf("explanation=%+v, want template fallback labelled 模板生成", review.Explanation)
	}
	var usage int64
	if err := db.Model(&model.MerchantAIUsageLog{}).Count(&usage).Error; err != nil {
		t.Fatalf("count usage: %v", err)
	}
	if usage != 0 {
		t.Fatalf("usage rows=%d, want 0 when no model is wired", usage)
	}
	if len(review.SuggestionReviews) != 1 {
		t.Fatalf("suggestion reviews=%d, want 1", len(review.SuggestionReviews))
	}
	sr := review.SuggestionReviews[0]
	if sr.ObservationDays != 7 || sr.EffectNoteSource != EvidenceMerchantInput || sr.MetricsSource != EvidenceSystemRecorded {
		t.Fatalf("suggestion review=%+v, want 7 observation days and split sources", sr)
	}
	if sr.Verdict == "observing" {
		t.Fatalf("suggestion executed 10 days ago must not still be observing: %+v", sr)
	}
}

func TestOpsAnomalyReviewBasicFreeBlocked(t *testing.T) {
	s, db := newOpsDashboardTestService(t)
	merchant := model.Merchant{Name: "基础免费异常商家", Status: "active", SubscriptionStatus: model.MerchantSubscriptionStatusFree, SubscriptionPlan: model.MerchantBasicFreePlanName}
	if err := db.Create(&merchant).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.OpsAnomalyReview(context.Background(), merchant.ID, false); !errors.Is(err, errMerchantGrowthPlanRequired) {
		t.Fatalf("basic-free anomaly review err=%v, want growth-plan error", err)
	}
}
