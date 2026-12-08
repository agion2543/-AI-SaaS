package service

import (
	"strings"
	"testing"
	"time"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
)

func TestAIUsageLogRetentionCleanupPreviewConfirm(t *testing.T) {
	db := newSupportTicketTestDB(t)
	if err := db.AutoMigrate(&model.VerificationCode{}, &model.EmailVerificationCode{}, &model.MerchantAIUsageLog{}); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, time.December, 8, 12, 0, 0, 0, time.UTC)
	logs := []model.MerchantAIUsageLog{
		{MerchantID: 1, Scenario: "old", UsedAt: now.AddDate(-2, 0, -1)},
		{MerchantID: 1, Scenario: "recent", UsedAt: now.AddDate(0, -1, 0)},
	}
	for i := range logs {
		if err := db.Create(&logs[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	svc := NewPrivacyRetentionService(db)
	plan, err := svc.DryRun(now)
	if err != nil {
		t.Fatal(err)
	}
	if plan.AIUsageLogsWouldDelete != 1 {
		t.Fatalf("unexpected AI usage plan %+v", plan)
	}
	var count int64
	db.Model(&model.MerchantAIUsageLog{}).Count(&count)
	if count != 2 {
		t.Fatal("dry-run must be read-only")
	}
	actor := AuditEvent{Actor: AuditActor{ID: 1, Type: "super_admin"}}
	stale := plan
	stale.AIUsageLogsWouldDelete = 9
	if _, err := svc.Execute(now, RetentionCleanupConfirmText, stale, actor); err == nil {
		t.Fatal("execute with stale AI usage counts must fail")
	}
	result, err := svc.Execute(now, RetentionCleanupConfirmText, plan, actor)
	if err != nil {
		t.Fatal(err)
	}
	if result.AIUsageLogsDeleted != 1 {
		t.Fatalf("unexpected result %+v", result)
	}
	db.Model(&model.MerchantAIUsageLog{}).Count(&count)
	if count != 1 {
		t.Fatalf("remaining AI usage logs=%d want 1", count)
	}
}

func TestInfringementComplaintFlow(t *testing.T) {
	db := newSupportTicketTestDB(t)
	if err := db.AutoMigrate(&model.Store{}); err != nil {
		t.Fatal(err)
	}
	merchant := createSupportTicketTestMerchant(t, db, "侵权投诉商家")
	store := model.Store{MerchantID: merchant.ID, Name: "测试门店", Status: "active"}
	if err := db.Create(&store).Error; err != nil {
		t.Fatal(err)
	}
	svc := NewMerchantService(nil, db)
	actor := AuditEvent{Actor: AuditActor{Type: "customer", IP: "127.0.0.1"}}
	if _, err := svc.CreateInfringementComplaint(dto.InfringementComplaintRequest{StoreID: store.ID, RightType: "bogus", Contact: "13800000009", Target: "招牌图"}, actor); err == nil {
		t.Fatal("invalid right type must fail")
	}
	if _, err := svc.CreateInfringementComplaint(dto.InfringementComplaintRequest{StoreID: store.ID, RightType: "copyright", Contact: "not-contact", Target: "招牌图"}, actor); err == nil {
		t.Fatal("invalid contact must fail")
	}
	result, err := svc.CreateInfringementComplaint(dto.InfringementComplaintRequest{StoreID: store.ID, RightType: "copyright", Contact: "13800000009", Target: "招牌图", Description: "图片为本人拍摄"}, actor)
	if err != nil || result.Status != "open" || !strings.Contains(result.Note, "不自动下架") {
		t.Fatalf("complaint failed: %+v %v", result, err)
	}
	if _, err := svc.CreateInfringementComplaint(dto.InfringementComplaintRequest{StoreID: store.ID, RightType: "copyright", Contact: "13800000009", Target: "另一张图"}, actor); err == nil {
		t.Fatal("duplicate open complaint must fail")
	}
	var ticket model.SupportTicket
	if err := db.First(&ticket, result.TicketID).Error; err != nil {
		t.Fatal(err)
	}
	if ticket.Category != "infringement" || !strings.Contains(ticket.Content, "处置结果在本工单回复") {
		t.Fatalf("unexpected ticket %+v", ticket)
	}
	var audit model.AuditLog
	if err := db.Where("action = ?", "infringement_complaint_filed").First(&audit).Error; err != nil {
		t.Fatal(err)
	}
	if strings.Contains(audit.Detail, "13800000009") {
		t.Fatalf("audit must not contain contact: %s", audit.Detail)
	}
}
