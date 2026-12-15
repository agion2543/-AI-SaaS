package controller

import (
	"errors"
	"net/http"
	"strconv"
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
	OrdersPIIWouldAnonymize    int64  `json:"orders_pii_would_anonymize"`
	ProfilesWouldDelete        int64  `json:"customer_profiles_would_delete"`
	AIUsageLogsWouldDelete     int64  `json:"ai_usage_logs_would_delete"`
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
		OrdersPIIWouldAnonymize:    req.OrdersPIIWouldAnonymize,
		ProfilesWouldDelete:        req.ProfilesWouldDelete,
		AIUsageLogsWouldDelete:     req.AIUsageLogsWouldDelete,
	}
	result, err := ctl.retention.Execute(time.Now(), req.ConfirmText, expected, service.AuditEvent{Actor: service.AuditActorFromContext(c)})
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"result": result})
}

// CreateCustomerPrivacyRequest files a customer privacy-rights request
// for customer-service handling with identity verification. It is not
// self-service deletion and changes no data by itself.
func (ctl *ComplianceController) CreateCustomerPrivacyRequest(c *gin.Context) {
	var req dto.CustomerPrivacyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "请完整填写门店、申请类型与手机号")
		return
	}
	result, err := ctl.merchant.CreateCustomerPrivacyRequest(req, service.AuditEvent{Actor: service.AuditActorFromContext(c)})
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"request": result})
}

func (ctl *ComplianceController) ConfirmSubscriptionContract(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	var req dto.MerchantContractConfirmRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "请完整填写订阅订单号并确认协议")
		return
	}
	record, err := ctl.merchant.ConfirmSubscriptionContract(merchantID, req, service.AuditEvent{Actor: service.AuditActorFromContext(c)})
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"record": record})
}

func (ctl *ComplianceController) ListSubscriptionContractRecords(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	rows, err := ctl.merchant.ListSubscriptionContractRecords(merchantID)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"list": rows, "total": len(rows)})
}

func (ctl *ComplianceController) CreateInvoiceRequest(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	var req dto.MerchantInvoiceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "请完整填写订阅订单号与发票抬头")
		return
	}
	ticket, err := ctl.merchant.CreateInvoiceRequest(merchantID, req, service.AuditEvent{Actor: service.AuditActorFromContext(c)})
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"request": ticket})
}

func (ctl *ComplianceController) ListInvoiceRequests(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	rows, err := ctl.merchant.ListInvoiceRequests(merchantID)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"list": rows, "total": len(rows)})
}

// DataExitExecutionPreview is read-only; execution requires super-admin
// review, explicit confirm text and matching preview counts.
func (ctl *ComplianceController) DataExitExecutionPreview(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, "申请工单不存在")
		return
	}
	plan, err := ctl.merchant.PreviewDataExitExecution(uint(id))
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"plan": plan, "dry_run": true})
}

type dataExitExecuteRequest struct {
	ConfirmText      string `json:"confirm_text"`
	Stores           int64  `json:"stores"`
	Users            int64  `json:"users"`
	CustomerProfiles int64  `json:"customer_profiles"`
	CouponsPII       int64  `json:"coupons_pii"`
	OrdersPII        int64  `json:"orders_pii"`
	GroupBuyLinks    int64  `json:"group_buy_links"`
}

func (ctl *ComplianceController) DataExitExecutionExecute(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, "申请工单不存在")
		return
	}
	var req dataExitExecuteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "请完整填写确认文字与预览数量")
		return
	}
	expected := service.DataExitExecutionPlan{
		Stores: req.Stores, Users: req.Users, CustomerProfiles: req.CustomerProfiles,
		CouponsPII: req.CouponsPII, OrdersPII: req.OrdersPII, GroupBuyLinks: req.GroupBuyLinks,
	}
	plan, err := ctl.merchant.ExecuteDataExit(uint(id), req.ConfirmText, expected, service.AuditEvent{Actor: service.AuditActorFromContext(c)})
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"plan": plan, "executed": true})
}

// merchantAdminContext is the explicit backend gate for authorization
// list/revoke: only the merchant admin of the merchant in the trusted auth
// context. Staff are rejected here even if middleware changes; subscription
// state is deliberately not checked (account data-control right).
func merchantAdminContext(c *gin.Context) (uint, bool) {
	merchantID, ok := currentMerchantID(c)
	if !ok || merchantID == 0 || c.GetString("role") != "merchant_admin" || c.GetUint("user_id") == 0 {
		return 0, false
	}
	return merchantID, true
}

func authorizationError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrAuthorizationForbidden):
		utils.Error(c, http.StatusForbidden, "无权操作该商家的授权")
	case errors.Is(err, service.ErrAuthorizationInvalid):
		utils.Error(c, http.StatusBadRequest, err.Error())
	default:
		utils.Error(c, http.StatusInternalServerError, "授权操作失败，请稍后重试")
	}
}

func (ctl *ComplianceController) ListAuthorizations(c *gin.Context) {
	merchantID, ok := merchantAdminContext(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "无权操作该商家的授权")
		return
	}
	rows, err := ctl.merchant.ListAuthorizations(merchantID)
	if err != nil {
		authorizationError(c, err)
		return
	}
	utils.Success(c, gin.H{"list": rows, "total": len(rows)})
}

func (ctl *ComplianceController) RevokeAuthorization(c *gin.Context) {
	merchantID, ok := merchantAdminContext(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "无权操作该商家的授权")
		return
	}
	var req dto.MerchantAuthorizationRevokeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "请完整填写授权渠道与确认文字")
		return
	}
	row, err := ctl.merchant.RevokeAuthorization(merchantID, req.Channel, req.ConfirmText, service.AuditEvent{Actor: service.AuditActorFromContext(c)})
	if err != nil {
		authorizationError(c, err)
		return
	}
	utils.Success(c, gin.H{"authorization": row})
}

// CreateSubscriptionRefundRequest files a merchant refund application
// for its own paid subscription order. It does not refund automatically;
// platform review and the outcome reply happen on the ticket.
func (ctl *ComplianceController) CreateSubscriptionRefundRequest(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	var req dto.MerchantSubscriptionRefundRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "请完整填写订阅订单号、退款场景与原因")
		return
	}
	ticket, err := ctl.merchant.CreateSubscriptionRefundRequest(merchantID, req, service.AuditEvent{Actor: service.AuditActorFromContext(c)})
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"request": ticket})
}

func (ctl *ComplianceController) ListSubscriptionRefundRequests(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	rows, err := ctl.merchant.ListSubscriptionRefundRequests(merchantID)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"list": rows, "total": len(rows)})
}

// CreateInfringementComplaint files an infringement complaint for manual
// review. Submitting does not automatically take content down.
func (ctl *ComplianceController) CreateInfringementComplaint(c *gin.Context) {
	var req dto.InfringementComplaintRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "请完整填写门店、权利类型、联系方式与被投诉内容")
		return
	}
	result, err := ctl.merchant.CreateInfringementComplaint(req, service.AuditEvent{Actor: service.AuditActorFromContext(c)})
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"complaint": result})
}
