package service

import (
	"strings"
	"testing"
	"time"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
)

func TestRetentionCleanupExecuteRequiresConfirmAndMatchingCounts(t *testing.T) {
	db := newSupportTicketTestDB(t)
	if err := db.AutoMigrate(&model.VerificationCode{}, &model.EmailVerificationCode{}); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, time.December, 7, 12, 0, 0, 0, time.UTC)
	rows := []interface{}{
		&model.VerificationCode{Phone: "15500000001", Scene: "login", ExpiresAt: now.Add(-25 * time.Hour)},
		&model.VerificationCode{Phone: "15500000002", Scene: "login", ExpiresAt: now.Add(-time.Hour)},
		&model.EmailVerificationCode{Email: "old@example.invalid", Scene: "bind", ExpiresAt: now.Add(-25 * time.Hour)},
		&model.AuditLog{BaseModel: model.BaseModel{CreatedAt: now.AddDate(-3, 0, -1)}, Action: "merchant_order_detail_view"},
		&model.AuditLog{BaseModel: model.BaseModel{CreatedAt: now.AddDate(-2, 0, -1)}, Action: "merchant_status_update"},
		&model.AuditLog{BaseModel: model.BaseModel{CreatedAt: now.AddDate(-5, 0, 0)}, Action: "merchant_terms_agreed"},
	}
	for _, row := range rows {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	svc := NewPrivacyRetentionService(db)
	plan, err := svc.DryRun(now)
	if err != nil {
		t.Fatal(err)
	}
	if plan.SMSOTPWouldExpire != 1 || plan.EmailOTPWouldExpire != 1 || plan.SensitiveAuditsWouldExpire != 1 || plan.GeneralAuditsWouldExpire != 1 {
		t.Fatalf("unexpected plan %+v (consent evidence must be exempt)", plan)
	}
	actor := AuditEvent{Actor: AuditActor{ID: 1, Type: "super_admin"}}
	if _, err := svc.Execute(now, "删除", plan, actor); err == nil {
		t.Fatal("execute without explicit confirm text must fail")
	}
	stale := plan
	stale.SMSOTPWouldExpire = 99
	if _, err := svc.Execute(now, RetentionCleanupConfirmText, stale, actor); err == nil {
		t.Fatal("execute with stale counts must fail")
	}
	var codes int64
	db.Model(&model.VerificationCode{}).Count(&codes)
	if codes != 2 {
		t.Fatalf("failed executes must delete nothing, codes=%d", codes)
	}
	result, err := svc.Execute(now, RetentionCleanupConfirmText, plan, actor)
	if err != nil {
		t.Fatal(err)
	}
	if result.SMSOTPDeleted != 1 || result.EmailOTPDeleted != 1 || result.SensitiveAuditsDeleted != 1 || result.GeneralAuditsDeleted != 1 {
		t.Fatalf("unexpected result %+v", result)
	}
	var audits []model.AuditLog
	db.Order("id asc").Find(&audits)
	if len(audits) != 2 || audits[0].Action != "merchant_terms_agreed" || audits[1].Action != "data_retention_cleanup_executed" {
		t.Fatalf("consent evidence + cleanup audit must remain, got %+v", audits)
	}
	if !strings.Contains(audits[1].Detail, "sms_otp_deleted") {
		t.Fatalf("cleanup audit detail missing counts: %s", audits[1].Detail)
	}
}

func TestLegalReconsentAndDataExitRequestFlow(t *testing.T) {
	db := newSupportTicketTestDB(t)
	merchant := createSupportTicketTestMerchant(t, db, "合规商家")
	svc := NewMerchantService(nil, db)
	actor := AuditEvent{Actor: AuditActor{ID: 7, Type: "merchant_admin", IP: "127.0.0.1", UserAgent: "test"}}

	status, err := svc.LegalConsentStatus(merchant.ID)
	if err != nil || !status.NeedsReconsent {
		t.Fatalf("missing consent must need reconsent: %+v %v", status, err)
	}
	if _, err := svc.ReagreeLegalTerms(merchant.ID, dto.MerchantLegalReconsentRequest{AgreedTerms: false, AgreementVersion: LegalDocsVersion}, actor); err == nil {
		t.Fatal("unchecked reconsent must fail")
	}
	status, err = svc.ReagreeLegalTerms(merchant.ID, dto.MerchantLegalReconsentRequest{AgreedTerms: true, AgreementVersion: LegalDocsVersion}, actor)
	if err != nil || status.NeedsReconsent || status.AgreedVersion != LegalDocsVersion {
		t.Fatalf("reconsent failed: %+v %v", status, err)
	}
	status, err = svc.ReagreeLegalTerms(merchant.ID, dto.MerchantLegalReconsentRequest{AgreedTerms: true, AgreementVersion: LegalDocsVersion}, actor)
	if err != nil || !status.AlreadyAgreed {
		t.Fatalf("reconsent must be idempotent: %+v %v", status, err)
	}

	if _, err := svc.CreateDataExitRequest(merchant.ID, dto.MerchantDataExitRequest{RequestType: "account_cancellation", ConfirmText: "注销"}, actor); err == nil {
		t.Fatal("data exit without exact confirm text must fail")
	}
	ticket, err := svc.CreateDataExitRequest(merchant.ID, dto.MerchantDataExitRequest{RequestType: "account_cancellation", ConfirmText: "申请注销", Reason: "停止经营"}, actor)
	if err != nil || ticket.Status != "open" {
		t.Fatalf("data exit request failed: %+v %v", ticket, err)
	}
	if _, err := svc.CreateDataExitRequest(merchant.ID, dto.MerchantDataExitRequest{RequestType: "account_cancellation", ConfirmText: "申请注销"}, actor); err == nil {
		t.Fatal("duplicate open data exit request must fail")
	}
	rows, err := svc.ListDataExitRequests(merchant.ID)
	if err != nil || len(rows) != 1 {
		t.Fatalf("list data exit requests: %d %v", len(rows), err)
	}
	var auditCount int64
	db.Model(&model.AuditLog{}).Where("action IN ?", []string{"merchant_terms_reagreed", "merchant_data_exit_requested"}).Count(&auditCount)
	if auditCount != 2 {
		t.Fatalf("expected 2 compliance audit rows, got %d", auditCount)
	}
}
