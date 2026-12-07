package controller

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/service"
	"go-web-gin-health/internal/utils"
)

// ComplianceController serves merchant legal re-consent, merchant
// cancellation/data-exit applications, and the super-admin data
// retention cleanup preview/execution endpoints.
type ComplianceController struct {
	merchant  *service.MerchantService
	retention *service.PrivacyRetentionService
}

func NewComplianceController(db *gorm.DB, merchant *service.MerchantService) *ComplianceController {
	return &ComplianceController{merchant: merchant, retention: service.NewPrivacyRetentionService(db)}
}

func (ctl *ComplianceController) LegalConsentStatus(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	status, err := ctl.merchant.LegalConsentStatus(merchantID)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"consent": status})
}

func (ctl *ComplianceController) ReagreeLegalTerms(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	var req dto.MerchantLegalReconsentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "请完整确认同意最新版协议")
		return
	}
	status, err := ctl.merchant.ReagreeLegalTerms(merchantID, req, service.AuditEvent{Actor: service.AuditActorFromContext(c)})
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"consent": status})
}

func (ctl *ComplianceController) CreateDataExitRequest(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	var req dto.MerchantDataExitRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "请完整填写申请类型与确认文字")
		return
	}
	ticket, err := ctl.merchant.CreateDataExitRequest(merchantID, req, service.AuditEvent{Actor: service.AuditActorFromContext(c)})
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"request": ticket})
}

func (ctl *ComplianceController) ListDataExitRequests(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	rows, err := ctl.merchant.ListDataExitRequests(merchantID)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"list": rows, "total": len(rows)})
}

// RetentionCleanupPreview is a read-only dry-run (default): it reports
// candidate counts and cutoffs and deletes nothing.
func (ctl *ComplianceController) RetentionCleanupPreview(c *gin.Context) {
	plan, err := ctl.retention.DryRun(time.Now())
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "数据清理预览暂不可用")
		return
	}
	utils.Success(c, gin.H{"plan": plan, "dry_run": true, "confirm_text": service.RetentionCleanupConfirmText})
}

type retentionCleanupExecuteRequest struct {
	ConfirmText                string `json:"confirm_text"`
	SMSOTPWouldExpire          int64  `json:"sms_otp_would_expire"`
	EmailOTPWouldExpire        int64  `json:"email_otp_would_expire"`
	SensitiveAuditsWouldExpire int64  `json:"sensitive_audits_would_expire"`
	GeneralAuditsWouldExpire   int64  `json:"general_audits_would_expire"`
}

// RetentionCleanupExecute deletes only after explicit confirmation with
// counts matching a fresh preview; super-admin only via route mapping.
func (ctl *ComplianceController) RetentionCleanupExecute(c *gin.Context) {
	var req retentionCleanupExecuteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "请完整填写确认文字与预览数量")
		return
	}
	expected := service.PrivacyRetentionPlan{
		SMSOTPWouldExpire:          req.SMSOTPWouldExpire,
		EmailOTPWouldExpire:        req.EmailOTPWouldExpire,
		SensitiveAuditsWouldExpire: req.SensitiveAuditsWouldExpire,
		GeneralAuditsWouldExpire:   req.GeneralAuditsWouldExpire,
	}
	result, err := ctl.retention.Execute(time.Now(), req.ConfirmText, expected, service.AuditEvent{Actor: service.AuditActorFromContext(c)})
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"result": result})
}
