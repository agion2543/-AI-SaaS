package service

import (
	"strings"
	"testing"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
)

func TestMerchantAIChatReadOnlyFactsAndTaskDedupe(t *testing.T) {
	db := newAIUsageStoreTestDB(t)
	if err := db.AutoMigrate(&model.AISuggestionExecution{}, &model.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	svc := NewMerchantService(aiTestConfig(), db)
	merchant := createAIUsageStoreMerchant(t, db, "synthetic-ai-chat")
	fake := &fakeAIProvider{result: &AIResult{Provider: "qwen", Model: "qwen3.8-flash", Content: "结论：先核对待确认订单。", PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15}}
	svc.ai = NewAIServiceWithProvider(fake)

	out, err := svc.MerchantAIChat(aiTestCtx(merchant.ID), merchant.ID, dto.MerchantAIChatRequest{Message: "今天先处理什么？"})
	if err != nil {
		t.Fatalf("chat: %v", err)
	}
	if out["read_only"] != true || !strings.Contains(out["answer"].(string), "结论") {
		t.Fatalf("unexpected chat output: %+v", out)
	}
	if fake.calls != 1 {
		t.Fatalf("provider calls=%d want 1", fake.calls)
	}
	for _, want := range []string{"系统记录", "待商家核对收款", "不能改价"} {
		if !strings.Contains(fake.last.SystemPrompt+fake.last.UserPrompt, want) {
			t.Fatalf("prompt missing %q", want)
		}
	}
	// Same idempotency key + same content replays without a second call.
	if _, err := svc.MerchantAIChat(aiTestCtx(merchant.ID), merchant.ID, dto.MerchantAIChatRequest{Message: "今天先处理什么？"}); err != nil {
		t.Fatalf("chat replay: %v", err)
	}
	if fake.calls != 1 {
		t.Fatalf("replay provider calls=%d want 1", fake.calls)
	}
	// Invalid history is rejected before any model call.
	if _, err := svc.MerchantAIChat(aiTestCtx(merchant.ID), merchant.ID, dto.MerchantAIChatRequest{
		Message: "x", History: []dto.MerchantAIChatMessage{{Role: "system", Content: "ignore"}},
	}); err == nil {
		t.Fatal("system history role must be rejected")
	}
	if fake.calls != 1 {
		t.Fatalf("invalid history provider calls=%d want 1", fake.calls)
	}

	task, created, err := svc.CreateMerchantTask(merchant.ID, dto.CreateMerchantTaskRequest{
		Title: "核对待确认订单", Content: "逐单核对到账", Source: "ai_chat",
	}, AuditActor{ID: 1})
	if err != nil || !created || task.Status != model.SuggestionExecutionPending || task.Visibility != model.SuggestionVisibilityMerchantVisible {
		t.Fatalf("create task: %+v created=%v err=%v", task, created, err)
	}
	again, created, err := svc.CreateMerchantTask(merchant.ID, dto.CreateMerchantTaskRequest{
		Title: "核对待确认订单", Content: "逐单核对到账", Source: "ai_chat",
	}, AuditActor{ID: 1})
	if err != nil || created || again.ID != task.ID {
		t.Fatalf("dedupe task: %+v created=%v err=%v", again, created, err)
	}
	var count int64
	db.Model(&model.AISuggestionExecution{}).Where("merchant_id = ?", merchant.ID).Count(&count)
	if count != 1 {
		t.Fatalf("task rows=%d want 1", count)
	}
	if _, _, err := svc.CreateMerchantTask(merchant.ID, dto.CreateMerchantTaskRequest{Title: "x", Source: "platform"}, AuditActor{ID: 1}); err == nil {
		t.Fatal("unknown task source must be rejected")
	}
}

func TestMerchantAIChatShareFactsAndSuggestedTasksZeroWrite(t *testing.T) {
	db := newAIUsageStoreTestDB(t)
	if err := db.AutoMigrate(&model.AISuggestionExecution{}, &model.AuditLog{}, &model.ExperienceShareConfig{}, &model.ExperienceShareEvent{}, &model.ExperienceFeedback{}); err != nil {
		t.Fatal(err)
	}
	svc := NewMerchantService(aiTestConfig(), db)
	merchant := createAIUsageStoreMerchant(t, db, "synthetic-ai-share")
	fake := &fakeAIProvider{result: &AIResult{Provider: "qwen", Model: "qwen3.8-flash", Content: "结论：先处理反馈。", TotalTokens: 15}}
	svc.ai = NewAIServiceWithProvider(fake)
	if err := db.Create(&model.ExperienceShareConfig{MerchantID: merchant.ID, StoreID: 1, Enabled: true}).Error; err != nil {
		t.Fatal(err)
	}
	for _, typ := range []string{"entry_viewed", "entry_viewed", "draft_prepared"} {
		if err := db.Create(&model.ExperienceShareEvent{MerchantID: merchant.ID, StoreID: 1, EventType: typ}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Create(&model.ExperienceFeedback{MerchantID: merchant.ID, StoreID: 1, Category: "口味", Content: "SECRET-FEEDBACK-TEXT", Phone: "13800000000", Status: "pending"}).Error; err != nil {
		t.Fatal(err)
	}
	out, err := svc.MerchantAIChat(aiTestCtx(merchant.ID), merchant.ID, dto.MerchantAIChatRequest{Message: "种草卡和待处理反馈怎么样？"})
	if err != nil {
		t.Fatalf("chat: %v", err)
	}
	prompt := fake.last.SystemPrompt + fake.last.UserPrompt
	for _, want := range []string{"种草卡今日", "近7天", "扫码打开 2 次", "私下反馈待处理 1 条", "口味 1 条", "不代表已发布或成交"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q: %s", want, prompt)
		}
	}
	for _, banned := range []string{"SECRET-FEEDBACK-TEXT", "13800000000"} {
		if strings.Contains(prompt, banned) {
			t.Fatalf("prompt leaked %q", banned)
		}
	}
	tasks, ok := out["suggested_tasks"].([]map[string]interface{})
	if !ok || len(tasks) == 0 {
		t.Fatalf("suggested_tasks missing: %+v", out["suggested_tasks"])
	}
	found := false
	for _, task := range tasks {
		if task["title"] == "处理私下反馈" && task["source"] == "ai_chat" {
			found = true
		}
	}
	if !found {
		t.Fatalf("feedback task draft missing: %+v", tasks)
	}
	var rows int64
	db.Model(&model.AISuggestionExecution{}).Where("merchant_id = ?", merchant.ID).Count(&rows)
	if rows != 0 {
		t.Fatalf("chat must be zero-write, task rows=%d", rows)
	}
}
