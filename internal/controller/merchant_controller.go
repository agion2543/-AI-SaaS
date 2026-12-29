package controller

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/service"
	"go-web-gin-health/internal/utils"
)

type MerchantController struct {
	merchant  *service.MerchantService
	admin     *service.AdminService
	alipay    *service.AlipayService
	audit     *service.AuditService
	paymentQR *merchantPaymentQRStore
	appURL    string
}

func NewMerchantController(merchant *service.MerchantService, admin *service.AdminService, alipay *service.AlipayService, audit *service.AuditService, appURLs ...string) *MerchantController {
	appURL := ""
	if len(appURLs) > 0 {
		appURL = appURLs[0]
	}
	return &MerchantController{merchant: merchant, admin: admin, alipay: alipay, audit: audit, paymentQR: newDefaultMerchantPaymentQRStore(), appURL: appURL}
}

func (ctl *MerchantController) Register(c *gin.Context) {
	var req dto.MerchantRegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "\u8bf7\u5b8c\u6574\u586b\u5199\u5546\u5bb6\u6ce8\u518c\u4fe1\u606f")
		return
	}

	merchant, user, token, err := ctl.merchant.Register(req, service.AuditEvent{Actor: service.AuditActorFromContext(c)})
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	utils.Success(c, gin.H{
		"merchant": merchant,
		"user":     sanitizeAuthUser(user),
		"token":    token,
	})
}

func (ctl *MerchantController) SendRegisterCode(c *gin.Context) {
	var req dto.SendSMSCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "\u8bf7\u8f93\u5165 11 \u4f4d\u624b\u673a\u53f7")
		return
	}

	if err := ctl.merchant.SendRegisterCode(req); err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	utils.Success(c, gin.H{"sent": true, "retry_after_seconds": 60, "scene": "merchant_register", "delivery": ctl.merchant.SMSDeliveryMode()})
}

func (ctl *MerchantController) Login(c *gin.Context) {
	var req dto.MerchantLoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "\u8bf7\u8f93\u5165\u624b\u673a\u53f7\u548c\u5bc6\u7801")
		return
	}

	merchant, user, token, err := ctl.merchant.Login(req)
	if err != nil {
		writeLoginError(c, err)
		return
	}

	utils.Success(c, gin.H{
		"merchant": merchantForAuthUser(merchant, user),
		"user":     sanitizeAuthUser(user),
		"token":    token,
	})
}

// merchantForAuthUser gives staff a read-only subscription summary so they can
// help the owner operate, without exposing prices, payment details, contact
// information, notes, or any subscription write capability.
func merchantForAuthUser(merchant *model.Merchant, user *model.User) interface{} {
	if user != nil && user.Role == "merchant_staff" {
		expireAt := merchant.SubscriptionExpireAt
		if expireAt == nil {
			expireAt = merchant.SubscriptionExpiredAt
		}
		return gin.H{
			"id":                     merchant.ID,
			"name":                   merchant.Name,
			"status":                 merchant.Status,
			"subscription_status":    merchant.SubscriptionStatus,
			"subscription_plan":      merchant.SubscriptionPlan,
			"subscription_expire_at": expireAt,
		}
	}
	return merchant
}

func (ctl *MerchantController) SendLoginCode(c *gin.Context) {
	var req dto.MerchantSendLoginCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "请输入 11 位手机号")
		return
	}
	if err := ctl.merchant.SendLoginCode(req); err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"sent": true, "retry_after_seconds": 60, "scene": "merchant_login", "delivery": ctl.merchant.SMSDeliveryMode()})
}

func (ctl *MerchantController) SendPasswordResetCode(c *gin.Context) {
	var req dto.MerchantSendPasswordResetCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "璇疯緭鍏?11 浣嶆墜鏈哄彿")
		return
	}
	if err := ctl.merchant.SendPasswordResetCode(req); err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"sent": true, "retry_after_seconds": 60, "scene": "merchant_reset_password", "delivery": ctl.merchant.SMSDeliveryMode()})
}

func (ctl *MerchantController) ResetPassword(c *gin.Context) {
	var req dto.MerchantResetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "璇峰畬鏁村～鍐欐墜鏈哄彿銆侀獙璇佺爜鍜屾柊瀵嗙爜")
		return
	}
	if err := ctl.merchant.ResetPassword(req); err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"reset": true})
}

func (ctl *MerchantController) ChangePassword(c *gin.Context) {
	var req dto.MerchantChangePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "璇峰畬鏁村～鍐欏師瀵嗙爜鍜屾柊瀵嗙爜")
		return
	}
	if err := ctl.merchant.ChangePassword(c.GetUint("user_id"), req); err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"changed": true})
}

func (ctl *MerchantController) Info(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}

	merchant, err := ctl.merchant.GetInfo(merchantID)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	if c.GetString("role") == "merchant_staff" {
		utils.Success(c, gin.H{"merchant": merchantForAuthUser(merchant, &model.User{Role: "merchant_staff"})})
		return
	}
	utils.Success(c, gin.H{"merchant": merchant})
}

func (ctl *MerchantController) QuickOnboarding(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	summary, err := ctl.merchant.MerchantQuickOnboarding(merchantID)
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "开通清单暂时无法读取")
		return
	}
	utils.Success(c, gin.H{"summary": summary})
}

func (ctl *MerchantController) BasicDiagnostics(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	data, err := ctl.merchant.MerchantBasicDiagnostics(merchantID)
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "基础诊断暂时无法读取")
		return
	}
	utils.Success(c, data)
}

func (ctl *MerchantController) RecordAnalyticsEvent(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	var req struct {
		Event  string `json:"event"`
		Source string `json:"source"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "事件参数无效")
		return
	}
	if err := ctl.merchant.RecordMerchantAnalyticsEvent(merchantID, req.Event, req.Source); err != nil {
		utils.Error(c, http.StatusBadRequest, "事件参数无效")
		return
	}
	utils.Success(c, gin.H{"recorded": true})
}

func (ctl *MerchantController) AdminConversionFunnel(c *gin.Context) {
	data, err := ctl.merchant.AdminConversionFunnel()
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "转化漏斗暂时无法读取")
		return
	}
	utils.Success(c, data)
}

func (ctl *MerchantController) MaintenanceNotice(c *gin.Context) {
	notice, err := ctl.admin.ActiveMaintenanceNotice()
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "维护公告暂时无法读取")
		return
	}
	utils.Success(c, gin.H{"notice": notice})
}

func (ctl *MerchantController) Turnover(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	var storeID uint
	if raw := strings.TrimSpace(c.Query("store_id")); raw != "" {
		parsed, err := strconv.ParseUint(raw, 10, 32)
		if err != nil {
			utils.Error(c, http.StatusBadRequest, "store_id 无效")
			return
		}
		storeID = uint(parsed)
	}
	data, err := ctl.merchant.MerchantTurnover(merchantID, c.Query("start_date"), c.Query("end_date"), storeID)
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "营业额暂时无法读取")
		return
	}
	utils.Success(c, data)
}

func (ctl *MerchantController) Subscription(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	data, err := ctl.merchant.SubscriptionInfo(merchantID)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, data)
}

func (ctl *MerchantController) CheckSubscription(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	valid, err := ctl.merchant.CheckSubscription(merchantID)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"valid": valid})
}

func (ctl *MerchantController) CreateSubscriptionOrder(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	var req dto.CreateMerchantSubscriptionOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	order, err := ctl.merchant.CreateSubscriptionOrder(c.GetUint("user_id"), merchantID, req)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	if req.PaymentChannel != "" && req.PaymentChannel != "alipay" {
		utils.Success(c, gin.H{"order": order})
		return
	}
	payment, err := ctl.alipay.BuildCheckoutPayload(order, req.PayMode)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"order": order, "payment": payment})
}

func (ctl *MerchantController) SubscriptionOrderStatus(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	data, err := ctl.merchant.SubscriptionOrderStatus(merchantID, c.Param("orderNo"))
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, data)
}

func (ctl *MerchantController) SubscriptionOrderHistory(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	list, err := ctl.merchant.SubscriptionOrderHistory(merchantID)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"list": list})
}

func (ctl *MerchantController) MarkSubscriptionOrderPaid(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	order, err := ctl.merchant.MarkSubscriptionOrderPaid(merchantID, c.Param("orderNo"))
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"order": order, "marked": true})
}

func (ctl *MerchantController) RedeemSubscriptionCard(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	var req dto.MerchantRedeemCardRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "invalid card code")
		return
	}
	merchant, card, err := ctl.merchant.RedeemSubscriptionCard(c.GetUint("user_id"), merchantID, req)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"merchant": merchant, "card": card, "redeemed": true})
}

func (ctl *MerchantController) AIInsights(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}

	data, err := ctl.admin.GenerateMerchantInsights(merchantID)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, data)
}

func (ctl *MerchantController) Leads(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}

	page, pageSize := utils.NormalizePage(atoi(c.Query("page")), atoi(c.Query("page_size")))
	leads, total, err := ctl.admin.ListMerchantLeads(merchantID, page, pageSize)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := ctl.audit.RecordSensitiveRead(c, "merchant_customer_lead_list_view", "customer_lead_collection", merchantID, merchantID, "客户跟进"); err != nil {
		utils.Error(c, http.StatusInternalServerError, "failed to record sensitive access audit")
		return
	}
	utils.Success(c, gin.H{"list": serializeMerchantLeadSummaries(leads), "total": total})
}

// Customers returns the merchant-side customer list: masked phones only,
// no export, no full-number branch. merchant_id comes from the login
// context only — there is no merchant_id query parameter. store_id matches
// only the customer's latest order store (last_store_id); a store that
// does not belong to this merchant simply matches nothing. dormant_tier
// accepts light/medium/deep/active (active = not dormant, last paid within
// 30 days); empty or any other value means no dormant filter.
func (ctl *MerchantController) Customers(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}

	page, pageSize := utils.NormalizePage(atoi(c.Query("page")), atoi(c.Query("page_size")))
	var storeID uint
	if v := atoi(c.Query("store_id")); v > 0 {
		storeID = uint(v)
	}
	rows, total, err := ctl.merchant.ListMerchantCustomers(merchantID, page, pageSize, service.MerchantCustomerProfileFilter{
		Keyword:     c.Query("keyword"),
		DormantTier: c.Query("dormant_tier"),
		StoreID:     storeID,
		SortBy:      c.Query("sort_by"),
		SortOrder:   c.Query("sort_order"),
	})
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"list": rows, "total": total})
}

type merchantLeadSummary struct {
	CustomerName  string `json:"customer_name"`
	CustomerPhone string `json:"customer_phone"`
	Status        string `json:"status"`
}

func serializeMerchantLeadSummaries(leads []model.CustomerLead) []merchantLeadSummary {
	rows := make([]merchantLeadSummary, 0, len(leads))
	for _, lead := range leads {
		rows = append(rows, merchantLeadSummary{
			CustomerName:  lead.CustomerName,
			CustomerPhone: lead.CustomerPhone,
			Status:        lead.Status,
		})
	}
	return rows
}

func (ctl *MerchantController) LeadStats(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}

	stats, err := ctl.admin.MerchantLeadStats(merchantID)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, stats)
}

func (ctl *MerchantController) UpdateInfo(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}

	var req dto.UpdateMerchantInfoRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	merchant, err := ctl.merchant.UpdateInfo(merchantID, req)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	utils.Success(c, gin.H{"merchant": merchant, "updated": true})
}

// ResubmitOnboarding clears a rejection back to a clean pending state
// (P3-1). Only a pending merchant with a rejection record can resubmit.
func (ctl *MerchantController) ResubmitOnboarding(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	merchant, err := ctl.merchant.ResubmitOnboarding(merchantID, service.AuditEvent{
		Actor: service.AuditActorFromContext(c),
		Input: service.AuditRecordInput{Action: "merchant_onboarding_resubmitted", TargetType: "merchant", MerchantID: &merchantID, Detail: gin.H{
			"status": "pending",
		}},
	})
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"merchant": merchant, "resubmitted": true})
}

// CreateSupportTicket files a merchant service request (P3-2, v18). The
// merchant identity comes from the token only; the route sits outside the
// subscription-protected group so an expired merchant can still reach
// support when it needs help most.
func (ctl *MerchantController) CreateSupportTicket(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	var req dto.CreateSupportTicketRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	ticket, err := ctl.merchant.CreateSupportTicket(merchantID, req, service.AuditEvent{
		Actor: service.AuditActorFromContext(c),
		Input: service.AuditRecordInput{Action: "support_ticket_create", TargetType: "support_ticket", MerchantID: &merchantID},
	})
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"ticket": ticket})
}

// ListSupportTickets returns the merchant's own tickets, newest first
// (P3-2, v18). The scope is forced in the service layer.
func (ctl *MerchantController) ListSupportTickets(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	page, pageSize := utils.NormalizePage(atoi(c.Query("page")), atoi(c.Query("page_size")))
	rows, total, err := ctl.merchant.ListSupportTickets(merchantID, page, pageSize)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"list": rows, "total": total})
}

// GetSupportTicket returns one of the merchant's own tickets (P3-2,
// v18). A ticket of another merchant reads as "工单不存在".
func (ctl *MerchantController) GetSupportTicket(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	ticket, err := ctl.merchant.GetSupportTicket(merchantID, uint(atoi(c.Param("id"))))
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"ticket": ticket})
}

func (ctl *MerchantController) PaymentConfig(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	config, err := ctl.merchant.PaymentConfig(merchantID)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"config": config})
}

type saveMerchantPaymentConfigWithQRUploads struct {
	dto.SaveMerchantPaymentConfigRequest
	AlipayQRUploadID string `json:"alipay_qr_upload_id"`
	WechatQRUploadID string `json:"wechat_qr_upload_id"`
}

func (ctl *MerchantController) SavePaymentConfig(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	var req saveMerchantPaymentConfigWithQRUploads
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "payment account info is required")
		return
	}
	refs, err := ctl.paymentQR.ReserveUploads(merchantID, map[string]string{
		"alipay": req.AlipayQRUploadID,
		"wechat": req.WechatQRUploadID,
	})
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	finalized := make([]finalizedMerchantQRCode, 0, len(refs))
	for _, ref := range refs {
		file, finalizeErr := ctl.paymentQR.Finalize(ref)
		if finalizeErr != nil {
			ctl.paymentQR.Abort(refs, finalized)
			utils.Error(c, http.StatusInternalServerError, "收款码定稿失败，配置未保存")
			return
		}
		finalized = append(finalized, file)
		qrURL := merchantQRCodeURL(ctl.appURL, file.URLPath)
		switch ref.Channel {
		case "alipay":
			req.AlipayQRCode = qrURL
		case "wechat":
			req.WechatQRCode = qrURL
		}
	}
	merchantRef := merchantID
	config, err := ctl.merchant.SavePaymentConfig(merchantID, req.SaveMerchantPaymentConfigRequest, service.AuditEvent{
		Actor: service.AuditActorFromContext(c),
		Input: service.AuditRecordInput{
			Action:     "merchant_payment_config_save",
			TargetType: "merchant_payment_config",
			MerchantID: &merchantRef,
		},
	})
	if err != nil {
		ctl.paymentQR.Abort(refs, finalized)
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	ctl.paymentQR.Commit(refs)
	utils.Success(c, gin.H{"config": config, "updated": true})
}

func (ctl *MerchantController) UploadPaymentQRCode(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	file, err := c.FormFile("file")
	if err != nil {
		utils.Error(c, http.StatusBadRequest, "请选择要上传的收款码图片")
		return
	}
	if file.Size > merchantQRCodeMaxSize {
		utils.Error(c, http.StatusBadRequest, "收款码图片不能超过 3MB")
		return
	}
	channel := strings.TrimSpace(c.PostForm("channel"))
	if channel != "alipay" && channel != "wechat" {
		utils.Error(c, http.StatusBadRequest, "请指定支付宝或微信收款渠道")
		return
	}
	extension := strings.ToLower(filepath.Ext(file.Filename))
	if !validMerchantQRCodeExtensions[extension] {
		utils.Error(c, http.StatusBadRequest, "仅支持 jpg、png、webp 图片")
		return
	}
	source, err := file.Open()
	if err != nil {
		utils.Error(c, http.StatusBadRequest, "读取收款码图片失败")
		return
	}
	defer source.Close()
	id, err := ctl.paymentQR.Stage(merchantID, channel, extension, source)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{
		"upload_id":          id,
		"channel":            channel,
		"expires_in_seconds": int64(ctl.paymentQR.ttl.Seconds()),
	})
}

func (ctl *MerchantController) AdminPaymentConfig(c *gin.Context) {
	merchantID := uint(atoi(c.Param("id")))
	config, err := ctl.merchant.PaymentConfig(merchantID)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	// Sensitive read: audit (fail closed) even though the DTO masks
	// account/contact, because QR/account-name review data is exposed.
	if ctl.audit == nil || ctl.audit.RecordSensitiveRead(c, "admin_merchant_payment_config_view", "merchant_payment_config", config.ID, merchantID, "平台查看商家收款配置（账号与联系方式已脱敏）") != nil {
		utils.Error(c, http.StatusInternalServerError, "failed to record sensitive access audit")
		return
	}
	utils.Success(c, gin.H{"config": serializeAdminMerchantPaymentConfig(config)})
}

func (ctl *MerchantController) ReviewPaymentConfig(c *gin.Context) {
	merchantID := uint(atoi(c.Param("id")))
	var req dto.ReviewMerchantPaymentConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "audit status is required")
		return
	}
	config, err := ctl.merchant.ReviewPaymentConfig(merchantID, req, service.AuditEvent{
		Actor: service.AuditActorFromContext(c),
		Input: service.AuditRecordInput{Action: "merchant_payment_config_review", TargetType: "merchant_payment_config", MerchantID: &merchantID, Detail: gin.H{
			"audit_status": req.AuditStatus, "status": req.Status, "audit_remark": req.AuditRemark,
		}},
	})
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"config": serializeAdminMerchantPaymentConfig(config), "reviewed": true})
}

func (ctl *MerchantController) Stores(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}

	page, pageSize := utils.NormalizePage(atoi(c.Query("page")), atoi(c.Query("page_size")))
	list, total, err := ctl.merchant.ListStores(merchantID, page, pageSize)
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, err.Error())
		return
	}

	rows := make([]gin.H, 0, len(list))
	for _, item := range list {
		rows = append(rows, gin.H{
			"id":             item.ID,
			"merchant_id":    item.MerchantID,
			"name":           item.Name,
			"address":        item.Address,
			"contact_phone":  item.ContactPhone,
			"status":         item.Status,
			"is_open":        item.IsOpen,
			"business_hours": item.BusinessHours,
			"pause_reason":   item.PauseReason,
			"order_mode":     item.OrderMode,
			"auto_accept":    item.AutoAccept,
			"qr_url":         ctl.merchant.CustomerStoreURL(item.ID),
			"created_at":     item.CreatedAt,
			"updated_at":     item.UpdatedAt,
		})
	}

	utils.Success(c, gin.H{"list": rows, "total": total})
}

func (ctl *MerchantController) CreateStore(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}

	var req dto.CreateStoreRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	store, err := ctl.merchant.CreateStore(merchantID, req)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	utils.Success(c, gin.H{
		"store": gin.H{
			"id":             store.ID,
			"merchant_id":    store.MerchantID,
			"name":           store.Name,
			"address":        store.Address,
			"contact_phone":  store.ContactPhone,
			"status":         store.Status,
			"is_open":        store.IsOpen,
			"business_hours": store.BusinessHours,
			"pause_reason":   store.PauseReason,
			"order_mode":     store.OrderMode,
			"coupon_enabled": !store.Merchant.IsBasicFree(),
			"auto_accept":    store.AutoAccept,
			"qr_url":         ctl.merchant.CustomerStoreURL(store.ID),
			"created_at":     store.CreatedAt,
			"updated_at":     store.UpdatedAt,
		},
		"created": true,
	})
}

func (ctl *MerchantController) UpdateStore(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}

	var req dto.UpdateStoreRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	storeID := uint(atoi(c.Param("id")))
	store, err := ctl.merchant.UpdateStore(merchantID, storeID, req)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	utils.Success(c, gin.H{
		"store": gin.H{
			"id":             store.ID,
			"merchant_id":    store.MerchantID,
			"name":           store.Name,
			"address":        store.Address,
			"contact_phone":  store.ContactPhone,
			"status":         store.Status,
			"is_open":        store.IsOpen,
			"business_hours": store.BusinessHours,
			"pause_reason":   store.PauseReason,
			"order_mode":     store.OrderMode,
			"coupon_enabled": !store.Merchant.IsBasicFree(),
			"auto_accept":    store.AutoAccept,
			"qr_url":         ctl.merchant.CustomerStoreURL(store.ID),
			"created_at":     store.CreatedAt,
			"updated_at":     store.UpdatedAt,
		},
		"updated": true,
	})
}

func (ctl *MerchantController) DeleteStore(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}

	storeID := uint(atoi(c.Param("id")))
	if err := ctl.merchant.DisableStore(merchantID, storeID, service.AuditEvent{
		Actor: service.AuditActorFromContext(c),
		Input: service.AuditRecordInput{Action: "merchant_store_disable", TargetType: "store"},
	}); err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	utils.Success(c, gin.H{"deleted": true})
}

func (ctl *MerchantController) StoreProducts(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}

	storeID := uint(atoi(c.Param("storeId")))
	page, pageSize := utils.NormalizePage(atoi(c.Query("page")), atoi(c.Query("page_size")))
	list, total, err := ctl.merchant.ListStoreProductsFiltered(merchantID, storeID, page, pageSize, c.Query("keyword"), c.Query("category"), c.Query("status"))
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	categories, _ := ctl.merchant.ListStoreProductCategories(merchantID, storeID)
	utils.Success(c, gin.H{"list": list, "total": total, "categories": categories})
}

func (ctl *MerchantController) ImportStoreProducts(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	storeID := uint(atoi(c.Param("storeId")))
	file, err := c.FormFile("file")
	if err != nil {
		utils.Error(c, http.StatusBadRequest, "请选择要导入的 Excel 或 CSV 文件")
		return
	}
	if file.Size <= 0 || file.Size > 2*1024*1024 {
		utils.Error(c, http.StatusBadRequest, "导入文件不能为空且不能超过 2MB")
		return
	}
	uploaded, err := file.Open()
	if err != nil {
		utils.Error(c, http.StatusBadRequest, "导入文件读取失败")
		return
	}
	defer uploaded.Close()
	content, err := io.ReadAll(io.LimitReader(uploaded, 2*1024*1024+1))
	if err != nil || len(content) > 2*1024*1024 {
		utils.Error(c, http.StatusBadRequest, "导入文件读取失败或超过 2MB")
		return
	}
	dryRun := c.PostForm("dry_run") == "1" || strings.EqualFold(c.PostForm("dry_run"), "true")
	result, err := ctl.merchant.ImportStoreProducts(merchantID, storeID, file.Filename, content, dryRun, service.AuditEvent{
		Actor: service.AuditActorFromContext(c),
		Input: service.AuditRecordInput{Action: "merchant_product_import"},
	})
	if errors.Is(err, service.ErrProductImportInvalid) {
		c.JSON(http.StatusUnprocessableEntity, dto.APIResponse{Code: http.StatusUnprocessableEntity, Message: err.Error(), Data: result})
		return
	}
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, result)
}

func (ctl *MerchantController) CreateStoreProduct(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}

	var req dto.SaveStoreProductRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	product, err := ctl.merchant.SaveStoreProduct(merchantID, 0, req)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"product": product, "created": true})
}

func (ctl *MerchantController) UploadProductImage(c *gin.Context) {
	if _, ok := currentMerchantID(c); !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	file, err := c.FormFile("file")
	if err != nil {
		utils.Error(c, http.StatusBadRequest, "请选择要上传的商品图片")
		return
	}
	if file.Size <= 0 || file.Size > 3*1024*1024 {
		utils.Error(c, http.StatusBadRequest, "图片不能为空且不能超过 3MB")
		return
	}
	ext := strings.ToLower(filepath.Ext(file.Filename))
	allowed := map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true}
	if !allowed[ext] {
		utils.Error(c, http.StatusBadRequest, "仅支持 jpg、png、webp 图片")
		return
	}
	if err := validateProductImageUpload(file, ext); err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	dir := filepath.Join("uploads", "products")
	if err := os.MkdirAll(dir, 0755); err != nil {
		utils.Error(c, http.StatusInternalServerError, "创建上传目录失败")
		return
	}
	filename, err := randomProductImageFilename(ext)
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "图片保存失败")
		return
	}
	dst := filepath.Join(dir, filename)
	if err := c.SaveUploadedFile(file, dst); err != nil {
		utils.Error(c, http.StatusInternalServerError, "图片保存失败")
		return
	}
	utils.Success(c, gin.H{"url": merchantQRCodeURL(ctl.appURL, "uploads/products/"+filename)})
}

func (ctl *MerchantController) UpdateStoreProduct(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}

	var req dto.SaveStoreProductRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	productID := uint(atoi(c.Param("id")))
	product, err := ctl.merchant.SaveStoreProduct(merchantID, productID, req)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"product": product, "updated": true})
}

func (ctl *MerchantController) DeleteStoreProduct(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}

	productID := uint(atoi(c.Param("id")))
	if err := ctl.merchant.DisableStoreProduct(merchantID, productID, service.AuditEvent{
		Actor: service.AuditActorFromContext(c),
		Input: service.AuditRecordInput{Action: "merchant_product_disable", TargetType: "store_product"},
	}); err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"deleted": true})
}

func (ctl *MerchantController) Promotions(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}

	page, pageSize := utils.NormalizePage(atoi(c.Query("page")), atoi(c.Query("page_size")))
	list, total, err := ctl.merchant.ListPromotions(merchantID, page, pageSize)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"list": list, "total": total})
}

func (ctl *MerchantController) CreatePromotion(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}

	var req dto.SavePromotionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	promotion, err := ctl.merchant.SavePromotion(merchantID, 0, req)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"promotion": promotion, "created": true})
}

func bindAIJSON(c *gin.Context, req interface{}) bool {
	if err := c.ShouldBindJSON(req); err != nil && !errors.Is(err, io.EOF) {
		c.JSON(http.StatusBadRequest, dto.APIResponse{Code: http.StatusBadRequest, Message: "AI 请求参数无效，请检查后重试", Data: gin.H{"error_code": "invalid_request"}})
		return false
	}
	return true
}
func writeAIError(c *gin.Context, err error) {
	var callErr *service.AICallError
	if errors.As(err, &callErr) {
		status := callErr.Status
		if status == 0 {
			status = http.StatusBadGateway
		}
		c.JSON(status, dto.APIResponse{Code: status, Message: callErr.Error(), Data: gin.H{"error_code": callErr.Code}})
		return
	}
	utils.Error(c, aiUnavailableHTTPStatus(err), err.Error())
}

func (ctl *MerchantController) GeneratePromotionDraft(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}

	var req dto.GeneratePromotionDraftRequest
	if !bindAIJSON(c, &req) {
		return
	}
	promotion, err := ctl.merchant.GeneratePromotionDraft(merchantID, req)
	if err != nil {
		utils.Error(c, aiUnavailableHTTPStatus(err), err.Error())
		return
	}
	utils.Success(c, gin.H{"promotion": promotion, "created": true})
}

func (ctl *MerchantController) GenerateAIMarketingCopy(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	var req dto.GenerateAIMarketingCopyRequest
	if !bindAIJSON(c, &req) {
		return
	}
	result, err := ctl.merchant.GenerateAIMarketingCopy(c.Request.Context(), merchantID, req)
	if err != nil {
		writeAIError(c, err)
		return
	}
	quota, _ := ctl.merchant.AIQuota(merchantID)
	utils.Success(c, gin.H{"result": result, "quota": quota})
}

func (ctl *MerchantController) MerchantAIChat(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	var req dto.MerchantAIChatRequest
	if !bindAIJSON(c, &req) {
		return
	}
	result, err := ctl.merchant.MerchantAIChat(c.Request.Context(), merchantID, req)
	if err != nil {
		writeAIError(c, err)
		return
	}
	utils.Success(c, result)
}

// monthlyGoalOwner enforces owner-only goal access on the backend:
// staff are rejected here as well as by the staff route whitelist, and
// merchant_id only ever comes from the login context.
func monthlyGoalOwner(c *gin.Context) (uint, bool) {
	if c.GetString("role") != "merchant_admin" {
		utils.Error(c, http.StatusForbidden, "店员账号无权设置经营目标")
		return 0, false
	}
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return 0, false
	}
	return merchantID, true
}

func (ctl *MerchantController) GetMonthlyGoal(c *gin.Context) {
	merchantID, ok := monthlyGoalOwner(c)
	if !ok {
		return
	}
	view, err := ctl.merchant.GetMonthlyGoal(merchantID)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"goal": view})
}

func (ctl *MerchantController) SetMonthlyGoal(c *gin.Context) {
	merchantID, ok := monthlyGoalOwner(c)
	if !ok {
		return
	}
	var req dto.SetMonthlyGoalRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "目标金额无效，请检查后重试")
		return
	}
	view, err := ctl.merchant.SetMonthlyGoal(merchantID, req.TargetAmountCents, service.AuditActorFromContext(c))
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"goal": view})
}

func (ctl *MerchantController) ClearMonthlyGoal(c *gin.Context) {
	merchantID, ok := monthlyGoalOwner(c)
	if !ok {
		return
	}
	view, err := ctl.merchant.ClearMonthlyGoal(merchantID)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"goal": view})
}

func (ctl *MerchantController) CreateMerchantTask(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	var req dto.CreateMerchantTaskRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "任务参数无效，请检查后重试")
		return
	}
	row, created, err := ctl.merchant.CreateMerchantTask(merchantID, req, service.AuditActorFromContext(c))
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"task": row, "created": created})
}

func (ctl *MerchantController) GenerateAIReferralCopy(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	var req dto.GenerateAIReferralCopyRequest
	if !bindAIJSON(c, &req) {
		return
	}
	result, err := ctl.merchant.GenerateAIReferralCopies(c.Request.Context(), merchantID, req)
	if err != nil {
		writeAIError(c, err)
		return
	}
	utils.Success(c, result)
}

func (ctl *MerchantController) GenerateAIShareReview(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	var req dto.GenerateAIShareReviewRequest
	if !bindAIJSON(c, &req) {
		return
	}
	result, err := ctl.merchant.GenerateAIShareReview(c.Request.Context(), merchantID, req)
	if err != nil {
		writeAIError(c, err)
		return
	}
	utils.Success(c, result)
}

func aiUnavailableHTTPStatus(err error) int {
	if errors.Is(err, service.ErrAIUnavailable) {
		return http.StatusServiceUnavailable
	}
	return http.StatusBadRequest
}

func (ctl *MerchantController) AIQuota(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	quota, err := ctl.merchant.AIQuota(merchantID)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, quota)
}

func (ctl *MerchantController) UpdatePromotion(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}

	var req dto.SavePromotionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	promotionID := uint(atoi(c.Param("id")))
	promotion, err := ctl.merchant.SavePromotion(merchantID, promotionID, req)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"promotion": promotion, "updated": true})
}

func (ctl *MerchantController) DeletePromotion(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	promotionID := uint(atoi(c.Param("id")))
	if err := ctl.merchant.DeletePromotion(merchantID, promotionID, service.AuditEvent{
		Actor: service.AuditActorFromContext(c),
		Input: service.AuditRecordInput{Action: "merchant_promotion_delete", TargetType: "promotion"},
	}); err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"deleted": true})
}

func (ctl *MerchantController) PublicStore(c *gin.Context) {
	storeID := uint(atoi(c.Param("id")))
	store, err := ctl.merchant.GetPublicStore(storeID)
	if err != nil {
		utils.Error(c, http.StatusNotFound, err.Error())
		return
	}
	promotions, err := ctl.merchant.ListPublicPromotions(storeID)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	groupBuyLinks, err := ctl.merchant.ListPublicGroupBuyLinks(storeID)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	utils.Success(c, gin.H{
		"store": gin.H{
			"id":             store.ID,
			"merchant_id":    store.MerchantID,
			"name":           store.Name,
			"address":        store.Address,
			"contact_phone":  store.ContactPhone,
			"status":         store.Status,
			"is_open":        store.IsOpen,
			"business_hours": store.BusinessHours,
			"pause_reason":   store.PauseReason,
			"order_mode":     store.OrderMode,
			"coupon_enabled": !store.Merchant.IsBasicFree(),
			"auto_accept":    store.AutoAccept,
			"created_at":     store.CreatedAt,
			"updated_at":     store.UpdatedAt,
		},
		"merchant": gin.H{
			"id":            store.Merchant.ID,
			"name":          store.Merchant.Name,
			"contact_phone": store.Merchant.ContactPhone,
			"status":        store.Merchant.Status,
		},
		"promotions":      promotions,
		"group_buy_links": groupBuyLinks,
	})
}

func (ctl *MerchantController) CreateCustomerLead(c *gin.Context) {
	storeID := uint(atoi(c.Param("id")))
	var req dto.CreateCustomerLeadRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "\u8bf7\u8f93\u5165 11 \u4f4d\u624b\u673a\u53f7")
		return
	}

	_, err := ctl.merchant.CreateCustomerLead(storeID, req)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	utils.Success(c, gin.H{"submitted": true})
}

func currentMerchantID(c *gin.Context) (uint, bool) {
	value, exists := c.Get("merchant_id")
	if !exists || value == nil {
		return 0, false
	}

	switch v := value.(type) {
	case *uint:
		if v == nil {
			return 0, false
		}
		return *v, true
	case uint:
		return v, true
	default:
		return 0, false
	}
}
