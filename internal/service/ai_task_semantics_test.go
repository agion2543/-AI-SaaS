package service

import (
	"context"
	"testing"
	"time"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
)

// Task rows share ai_suggestion_executions but must not pollute old
// suggestion statistics, wake records, or effect review; old rows keep
// working through the original state machine.
func TestMerchantTaskSourcesDedupeAndOldSuggestionIsolation(t *testing.T) {
	s, db := newOpsDashboardTestService(t)
	if err := db.AutoMigrate(&model.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	seedOpsDashboardOrders(t, db)
	actor := AuditActor{ID: 1}
	manual, created, err := s.CreateMerchantTask(1, dto.CreateMerchantTaskRequest{Title: "唤醒老顾客", Content: "手动说明", Source: model.SuggestionSourceManualTask}, actor)
	if err != nil || !created || manual.Source != "task_manual" {
		t.Fatalf("manual=%+v created=%v err=%v", manual, created, err)
	}
	// Identical pending task dedupes; same title different content is a
	// separate intentional task; different source/merchant do not merge.
	again, created, err := s.CreateMerchantTask(1, dto.CreateMerchantTaskRequest{Title: "唤醒老顾客", Content: "手动说明", Source: model.SuggestionSourceManualTask}, actor)
	if err != nil || created || again.ID != manual.ID {
		t.Fatalf("dedupe again=%+v created=%v err=%v", again, created, err)
	}
	if _, created, err = s.CreateMerchantTask(1, dto.CreateMerchantTaskRequest{Title: "唤醒老顾客", Content: "另一件独立事项", Source: model.SuggestionSourceManualTask}, actor); err != nil || !created {
		t.Fatalf("same title different content created=%v err=%v", created, err)
	}
	chat, created, err := s.CreateMerchantTask(1, dto.CreateMerchantTaskRequest{Title: "唤醒老顾客", Content: "手动说明", Source: model.SuggestionSourceAIChatTask}, actor)
	if err != nil || !created || chat.Source != "ai_chat" {
		t.Fatalf("chat=%+v created=%v err=%v", chat, created, err)
	}
	if _, created, err = s.CreateMerchantTask(2, dto.CreateMerchantTaskRequest{Title: "唤醒老顾客", Content: "手动说明", Source: model.SuggestionSourceManualTask}, actor); err != nil || !created {
		t.Fatalf("other merchant created=%v err=%v", created, err)
	}
	// Old "manual" source is not accepted for new tasks (reserved for
	// platform-entered legacy suggestions).
	if _, _, err = s.CreateMerchantTask(1, dto.CreateMerchantTaskRequest{Title: "x", Source: "manual"}, actor); err == nil {
		t.Fatal("legacy manual source must be rejected for task centre")
	}
	admin := NewAdminService(nil, db)
	// Complete the manual task through the shared state machine.
	for _, st := range []string{model.SuggestionExecutionAdopted, model.SuggestionExecutionInProgress, model.SuggestionExecutionCompleted} {
		if _, err = admin.UpdateAISuggestionExecution(manual.ID, dto.UpdateAISuggestionExecutionRequest{Status: st}, actor); err != nil {
			t.Fatalf("task transition %s: %v", st, err)
		}
	}
	// Completed task can be created again as a new pending task.
	if _, created, err = s.CreateMerchantTask(1, dto.CreateMerchantTaskRequest{Title: "唤醒老顾客", Content: "手动说明", Source: model.SuggestionSourceManualTask}, actor); err != nil || !created {
		t.Fatalf("recreate after completed created=%v err=%v", created, err)
	}
	// Old suggestion flow still works and is the only row counted below.
	old, err := admin.RecordAISuggestionExecution(1, dto.RecordAISuggestionExecutionRequest{
		Source: model.SuggestionGeneratedBySystem, Title: "处理滞销商品", Visibility: model.SuggestionVisibilityMerchantVisible,
	}, actor)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = admin.UpdateAISuggestionExecution(old.ID, dto.UpdateAISuggestionExecutionRequest{Status: model.SuggestionExecutionExecuted}, actor); err == nil {
		t.Fatal("pending->executed illegal transition must be rejected")
	}
	for _, st := range []string{model.SuggestionExecutionAdopted, model.SuggestionExecutionExecuted} {
		if _, err = admin.UpdateAISuggestionExecution(old.ID, dto.UpdateAISuggestionExecutionRequest{Status: st}, actor); err != nil {
			t.Fatalf("old suggestion transition %s: %v", st, err)
		}
	}
	loop, err := s.CustomerOpsLoop(1)
	if err != nil {
		t.Fatal(err)
	}
	if loop.Suggestions.Executed != 1 || loop.Suggestions.Pending != 0 || loop.Wake.Pending != 0 || len(loop.Wake.Records) != 0 {
		t.Fatalf("task rows polluted old stats: suggestions=%+v wake=%+v", loop.Suggestions, loop.Wake)
	}
	// Backdate executed_at so effect review would include rows if not excluded.
	past := time.Now().AddDate(0, 0, -10)
	db.Model(&model.AISuggestionExecution{}).Where("merchant_id = ?", 1).Update("executed_at", past)
	review, err := s.OpsAnomalyReview(context.Background(), 1, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(review.SuggestionReviews) != 1 || review.SuggestionReviews[0].Title != "处理滞销商品" {
		t.Fatalf("effect review polluted: %+v", review.SuggestionReviews)
	}
}

// Batch D: deadline set/modify/clear, completion note, unfinished count.
func TestMerchantTaskDueCompletionAndUnfinishedCount(t *testing.T) {
	s, db := newOpsDashboardTestService(t)
	if err := db.AutoMigrate(&model.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	seedOpsDashboardOrders(t, db)
	actor := AuditActor{ID: 1}
	due := time.Now().Add(24 * time.Hour).Truncate(time.Second)
	task, created, err := s.CreateMerchantTask(1, dto.CreateMerchantTaskRequest{Title: "补货核对", Content: "核对库存", Source: model.SuggestionSourceManualTask, DueAt: &due}, actor)
	if err != nil || !created || task.DueAt == nil || !task.DueAt.Equal(due) {
		t.Fatalf("create with due: %+v created=%v err=%v", task, created, err)
	}
	admin := NewAdminService(nil, db)
	// Same-status update modifies deadline without moving the state machine.
	newDue := due.Add(48 * time.Hour)
	updated, err := admin.UpdateAISuggestionExecution(task.ID, dto.UpdateAISuggestionExecutionRequest{Status: model.SuggestionExecutionPending, DueAt: &newDue}, actor)
	if err != nil || updated.DueAt == nil || !updated.DueAt.Equal(newDue) || updated.Status != model.SuggestionExecutionPending {
		t.Fatalf("modify due: %+v err=%v", updated, err)
	}
	// Clear deadline.
	updated, err = admin.UpdateAISuggestionExecution(task.ID, dto.UpdateAISuggestionExecutionRequest{Status: model.SuggestionExecutionPending, ClearDueAt: true}, actor)
	if err != nil || updated.DueAt != nil {
		t.Fatalf("clear due: %+v err=%v", updated, err)
	}
	// Overdue deadline is a display fact: status stays pending.
	past := time.Now().Add(-time.Hour)
	if _, err = admin.UpdateAISuggestionExecution(task.ID, dto.UpdateAISuggestionExecutionRequest{Status: model.SuggestionExecutionPending, DueAt: &past}, actor); err != nil {
		t.Fatal(err)
	}
	var stored model.AISuggestionExecution
	if err := db.First(&stored, task.ID).Error; err != nil || stored.Status != model.SuggestionExecutionPending {
		t.Fatalf("overdue must not auto-change status: %+v err=%v", stored, err)
	}
	// Unfinished count: this pending task counts; other merchant separate.
	if n, err := admin.CountMerchantUnfinishedTasks(1); err != nil || n != 1 {
		t.Fatalf("unfinished merchant1=%d err=%v", n, err)
	}
	if n, err := admin.CountMerchantUnfinishedTasks(2); err != nil || n != 0 {
		t.Fatalf("unfinished merchant2=%d err=%v", n, err)
	}
	// Complete with a result note.
	for _, st := range []string{model.SuggestionExecutionAdopted, model.SuggestionExecutionInProgress} {
		if _, err = admin.UpdateAISuggestionExecution(task.ID, dto.UpdateAISuggestionExecutionRequest{Status: st}, actor); err != nil {
			t.Fatal(err)
		}
	}
	done, err := admin.UpdateAISuggestionExecution(task.ID, dto.UpdateAISuggestionExecutionRequest{Status: model.SuggestionExecutionCompleted, CompletionNote: "已补齐，晚高峰未缺货"}, actor)
	if err != nil || done.CompletionNote != "已补齐，晚高峰未缺货" || done.CompletedAt == nil {
		t.Fatalf("complete with note: %+v err=%v", done, err)
	}
	if n, err := admin.CountMerchantUnfinishedTasks(1); err != nil || n != 0 {
		t.Fatalf("unfinished after complete=%d err=%v", n, err)
	}
	// Note editable after completion via same-status update.
	done, err = admin.UpdateAISuggestionExecution(task.ID, dto.UpdateAISuggestionExecutionRequest{Status: model.SuggestionExecutionCompleted, CompletionNote: "已补齐并复盘"}, actor)
	if err != nil || done.CompletionNote != "已补齐并复盘" {
		t.Fatalf("edit note after complete: %+v err=%v", done, err)
	}
}
