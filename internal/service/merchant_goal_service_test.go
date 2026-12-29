package service

import (
	"strings"
	"testing"
	"time"

	"go-web-gin-health/internal/model"
)

func TestMerchantMonthlyGoalLifecycleAndIsolation(t *testing.T) {
	db := newAIUsageStoreTestDB(t)
	if err := db.AutoMigrate(&model.MerchantMonthlyGoal{}, &model.OrderItem{}); err != nil {
		t.Fatal(err)
	}
	svc := NewMerchantService(aiTestConfig(), db)
	merchant := createAIUsageStoreMerchant(t, db, "synthetic-goal")
	other := createAIUsageStoreMerchant(t, db, "synthetic-goal-other")
	now := time.Now().In(beijingTimeZone)
	paidAt := now.Add(-time.Hour)
	if err := db.Create(&model.Order{
		MerchantID: &merchant.ID, OrderNo: "GOAL-1", OrderType: "store_order",
		Status: "completed", TotalAmount: 250000, PaidAt: &paidAt,
	}).Error; err != nil {
		t.Fatal(err)
	}

	// No goal: no fabricated percent.
	view, err := svc.GetMonthlyGoal(merchant.ID)
	if err != nil || view.HasGoal || view.ProgressPercent != nil || view.TargetAmountCents != nil {
		t.Fatalf("no-goal view=%+v err=%v", view, err)
	}
	if view.MonthNetCents != 250000 || view.MonthOrderCount != 1 {
		t.Fatalf("month net=%d orders=%d", view.MonthNetCents, view.MonthOrderCount)
	}
	if line := svc.monthlyGoalFactLine(merchant.ID, now); !strings.Contains(line, "尚未设置") || !strings.Contains(line, "不得编造") {
		t.Fatalf("no-goal fact line: %s", line)
	}

	// Set, then modify (upsert same month, one row).
	view, err = svc.SetMonthlyGoal(merchant.ID, 500000, AuditActor{ID: 7})
	if err != nil || !view.HasGoal || *view.ProgressPercent != 50.0 || *view.RemainingCents != 250000 {
		t.Fatalf("set view=%+v err=%v", view, err)
	}
	view, err = svc.SetMonthlyGoal(merchant.ID, 1000000, AuditActor{ID: 7})
	if err != nil || *view.ProgressPercent != 25.0 || *view.RemainingCents != 750000 {
		t.Fatalf("modify view=%+v err=%v", view, err)
	}
	var rows int64
	db.Model(&model.MerchantMonthlyGoal{}).Where("merchant_id = ?", merchant.ID).Count(&rows)
	if rows != 1 {
		t.Fatalf("goal rows=%d want 1", rows)
	}
	if line := svc.monthlyGoalFactLine(merchant.ID, now); !strings.Contains(line, "完成进度 25.0%") || !strings.Contains(line, "不代表渠道实际到账") {
		t.Fatalf("goal fact line: %s", line)
	}

	// Cross-merchant isolation: other merchant has no goal and no net.
	otherView, err := svc.GetMonthlyGoal(other.ID)
	if err != nil || otherView.HasGoal || otherView.MonthNetCents != 0 {
		t.Fatalf("other view=%+v err=%v", otherView, err)
	}

	// Invalid amounts rejected; clear removes the goal.
	if _, err := svc.SetMonthlyGoal(merchant.ID, 0, AuditActor{ID: 7}); err == nil {
		t.Fatal("zero target must be rejected")
	}
	view, err = svc.ClearMonthlyGoal(merchant.ID)
	if err != nil || view.HasGoal || view.ProgressPercent != nil {
		t.Fatalf("clear view=%+v err=%v", view, err)
	}
}
