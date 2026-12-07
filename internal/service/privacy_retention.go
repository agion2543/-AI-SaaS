package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"go-web-gin-health/internal/model"
)

const retentionDryRunOTPWindow = 24 * time.Hour

var sensitiveAccessAuditActions = []string{
	"merchant_order_detail_view",
	"merchant_customer_lead_list_view",
}

// Consent and cleanup evidence is retained beyond the general audit
// window so re-consent and deletion execution remain provable.
var retentionExemptAuditActions = []string{
	"merchant_terms_agreed",
	"merchant_terms_reagreed",
	"merchant_data_exit_requested",
	"data_retention_cleanup_executed",
}

const RetentionCleanupConfirmText = "确认删除过期数据"

type PrivacyRetentionPlan struct {
	AsOf                       time.Time `json:"as_of"`
	SMSOTPExpiryCutoff         time.Time `json:"sms_otp_expiry_cutoff"`
	EmailOTPExpiryCutoff       time.Time `json:"email_otp_expiry_cutoff"`
	SensitiveAuditCutoff       time.Time `json:"sensitive_audit_cutoff"`
	GeneralAuditCutoff         time.Time `json:"general_audit_cutoff"`
	SMSOTPWouldExpire          int64     `json:"sms_otp_would_expire"`
	EmailOTPWouldExpire        int64     `json:"email_otp_would_expire"`
	SensitiveAuditsWouldExpire int64     `json:"sensitive_audits_would_expire"`
	GeneralAuditsWouldExpire   int64     `json:"general_audits_would_expire"`
}

type PrivacyRetentionCleanupResult struct {
	Plan                   PrivacyRetentionPlan `json:"plan"`
	SMSOTPDeleted          int64                `json:"sms_otp_deleted"`
	EmailOTPDeleted        int64                `json:"email_otp_deleted"`
	SensitiveAuditsDeleted int64                `json:"sensitive_audits_deleted"`
	GeneralAuditsDeleted   int64                `json:"general_audits_deleted"`
}

type PrivacyRetentionService struct {
	db *gorm.DB
}

func NewPrivacyRetentionService(db *gorm.DB) *PrivacyRetentionService {
	return &PrivacyRetentionService{db: db}
}

// DryRun is read-only. It reports counts and cutoffs for a proposed retention
// policy; it never deletes, updates, or anonymizes records.
func (s *PrivacyRetentionService) DryRun(now time.Time) (PrivacyRetentionPlan, error) {
	if s == nil || s.db == nil {
		return PrivacyRetentionPlan{}, errors.New("retention database is unavailable")
	}
	plan := PrivacyRetentionPlan{
		AsOf:                 now,
		SMSOTPExpiryCutoff:   now.Add(-retentionDryRunOTPWindow),
		EmailOTPExpiryCutoff: now.Add(-retentionDryRunOTPWindow),
		SensitiveAuditCutoff: now.AddDate(-3, 0, 0),
		GeneralAuditCutoff:   now.AddDate(-2, 0, 0),
	}
	return retentionPlanWithDB(s.db, plan)
}

type retentionCandidate struct {
	model interface{}
	where string
	args  []interface{}
	count *int64
}

func retentionCandidates(plan *PrivacyRetentionPlan) []retentionCandidate {
	excluded := append(append([]string{}, sensitiveAccessAuditActions...), retentionExemptAuditActions...)
	return []retentionCandidate{
		{&model.VerificationCode{}, "expires_at <= ?", []interface{}{plan.SMSOTPExpiryCutoff}, &plan.SMSOTPWouldExpire},
		{&model.EmailVerificationCode{}, "expires_at <= ?", []interface{}{plan.EmailOTPExpiryCutoff}, &plan.EmailOTPWouldExpire},
		{&model.AuditLog{}, "action IN ? AND created_at < ?", []interface{}{sensitiveAccessAuditActions, plan.SensitiveAuditCutoff}, &plan.SensitiveAuditsWouldExpire},
		{&model.AuditLog{}, "(action IS NULL OR action NOT IN ?) AND created_at < ?", []interface{}{excluded, plan.GeneralAuditCutoff}, &plan.GeneralAuditsWouldExpire},
	}
}

func retentionPlanWithDB(db *gorm.DB, plan PrivacyRetentionPlan) (PrivacyRetentionPlan, error) {
	for _, query := range retentionCandidates(&plan) {
		if err := db.Model(query.model).Where(query.where, query.args...).Count(query.count).Error; err != nil {
			return PrivacyRetentionPlan{}, err
		}
	}
	return plan, nil
}

// Execute deletes exactly the dry-run candidate set. It requires the
// explicit confirmation text and the counts from a fresh dry-run; if
// candidates changed since the preview it refuses and deletes nothing.
// The deletion and its audit record commit in one transaction. There is
// no scheduler: execution only happens through this explicit call.
func (s *PrivacyRetentionService) Execute(now time.Time, confirmText string, expected PrivacyRetentionPlan, audit AuditEvent) (PrivacyRetentionCleanupResult, error) {
	if s == nil || s.db == nil {
		return PrivacyRetentionCleanupResult{}, errors.New("retention database is unavailable")
	}
	if strings.TrimSpace(confirmText) != RetentionCleanupConfirmText {
		return PrivacyRetentionCleanupResult{}, fmt.Errorf("请完整输入“%s”确认执行删除", RetentionCleanupConfirmText)
	}
	var result PrivacyRetentionCleanupResult
	err := s.db.Transaction(func(tx *gorm.DB) error {
		plan, err := NewPrivacyRetentionService(tx).DryRun(now)
		if err != nil {
			return err
		}
		if plan.SMSOTPWouldExpire != expected.SMSOTPWouldExpire ||
			plan.EmailOTPWouldExpire != expected.EmailOTPWouldExpire ||
			plan.SensitiveAuditsWouldExpire != expected.SensitiveAuditsWouldExpire ||
			plan.GeneralAuditsWouldExpire != expected.GeneralAuditsWouldExpire {
			return errors.New("待清理数量已变化，请重新预览后再确认删除")
		}
		result.Plan = plan
		deleted := []*int64{&result.SMSOTPDeleted, &result.EmailOTPDeleted, &result.SensitiveAuditsDeleted, &result.GeneralAuditsDeleted}
		for i, query := range retentionCandidates(&plan) {
			n, err := deleteRetentionCandidates(tx, query)
			if err != nil {
				return err
			}
			*deleted[i] = n
		}
		event := audit
		event.Input.Action = "data_retention_cleanup_executed"
		event.Input.TargetType = "privacy_retention"
		event.Input.Detail = map[string]interface{}{
			"sms_otp_deleted":          result.SMSOTPDeleted,
			"email_otp_deleted":        result.EmailOTPDeleted,
			"sensitive_audits_deleted": result.SensitiveAuditsDeleted,
			"general_audits_deleted":   result.GeneralAuditsDeleted,
			"status":                   "completed",
		}
		return AppendAuditTx(tx, event)
	})
	return result, err
}

func deleteRetentionCandidates(tx *gorm.DB, query retentionCandidate) (int64, error) {
	var total int64
	for {
		var ids []uint
		if err := tx.Model(query.model).Where(query.where, query.args...).
			Order("id asc").Limit(1000).Pluck("id", &ids).Error; err != nil {
			return total, err
		}
		if len(ids) == 0 {
			return total, nil
		}
		res := tx.Where("id IN ?", ids).Delete(query.model)
		if res.Error != nil {
			return total, res.Error
		}
		total += res.RowsAffected
		if len(ids) < 1000 {
			return total, nil
		}
	}
}
