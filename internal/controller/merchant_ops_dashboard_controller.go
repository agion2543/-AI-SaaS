package controller

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/service"
	"go-web-gin-health/internal/utils"
)

// P3 商家 AI 经营看板（仅 /api/v1 商家受保护路由）：每日总结、商品体检、
// 沉睡顾客、内容脚本、建议生成、商家自助生成活动复盘。merchant_id 一律
// 取自登录上下文，绝不信任客户端传入的商家 ID；数字口径与证据来源由
// service 层保证，本层只做参数校验与归属校验。

// OpsDailySummary returns one merchant's daily ops summary (Beijing date,
// default today). Trades are attributed by paid_at under the frozen trade
// definition; Douyin redemptions are merchant-entered and reported apart.
func (ctl *MerchantController) OpsDailySummary(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	summary, err := ctl.merchant.OpsDailySummary(merchantID, c.Query("date"), uint(atoi(c.Query("store_id"))))
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, summary)
}

// OpsPeriodComparisons returns today / 7-day / 30-day operating metrics
// against the immediately preceding equal-length periods.
func (ctl *MerchantController) OpsPeriodComparisons(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	comparisons, err := ctl.merchant.OpsPeriodComparisons(merchantID, c.Query("date"), uint(atoi(c.Query("store_id"))))
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, comparisons)
}

// OpsProductHealth returns the product health check for a window (default
// 30 days, max 90) computed from order_items detail rows.
func (ctl *MerchantController) OpsProductHealth(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	health, err := ctl.merchant.OpsProductHealth(merchantID, atoi(c.Query("days")), uint(atoi(c.Query("store_id"))))
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, health)
}

// OpsDormantCustomers returns dormant customers grouped in three tiers by
// days since their last valid trade. Phones are masked samples only.
func (ctl *MerchantController) OpsDormantCustomers(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	dormant, err := ctl.merchant.OpsDormantCustomers(merchantID)
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "沉睡顾客暂不可用")
		return
	}
	utils.Success(c, dormant)
}

// OpsContentScripts returns one content script for a scenario. When no
// model is wired the service returns the template with fallback=true;
// the page must show the “模板兜底” label in that case.
func (ctl *MerchantController) OpsContentScripts(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	script, err := ctl.merchant.OpsContentScripts(c.Request.Context(), merchantID, c.Query("scenario"))
	if err != nil {
		writeAIError(c, err)
		return
	}
	utils.Success(c, script)
}

// CustomerOpsLoop returns the connected customer-operations summary:
// segments, wake-up handling records, coupon effect, latest campaign
// target/postmortem and suggestion execution results.
func (ctl *MerchantController) CustomerOpsLoop(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	loop, err := ctl.merchant.CustomerOpsLoop(merchantID)
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "顾客经营闭环暂不可用")
		return
	}
	utils.Success(c, loop)
}

// RecordCustomerWakeConfirmation records the merchant's handling of a
// template wake-up draft. It does not send SMS or WeChat messages.
func (ctl *MerchantController) RecordCustomerWakeConfirmation(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	var req dto.RecordCustomerWakeConfirmationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	row, err := ctl.merchant.RecordCustomerWakeConfirmation(merchantID, req, service.AuditActorFromContext(c))
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, row)
}

// OpsAnomalyReview returns rule-based anomaly analysis (payment-confirming
// backlog, refunds, slow products, dormant growth) plus executed-suggestion
// effect reviews. explain=1 additionally attempts one gated model
// explanation; without a model the response carries a labelled template
// fallback. Growth-plan only (middleware + service gate).
func (ctl *MerchantController) OpsAnomalyReview(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	explainRaw := c.Query("explain")
	if explainRaw != "" && explainRaw != "0" && explainRaw != "1" && explainRaw != "true" && explainRaw != "false" {
		c.JSON(http.StatusBadRequest, dto.APIResponse{Code: http.StatusBadRequest, Message: "AI 请求参数无效，请检查后重试", Data: gin.H{"error_code": "invalid_request"}})
		return
	}
	explain := explainRaw == "1" || explainRaw == "true"
	review, err := ctl.merchant.OpsAnomalyReview(c.Request.Context(), merchantID, explain)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, review)
}

// OpsCampaignPlan returns one self-service campaign draft from the
// merchant's own aggregates and a method playbook. It writes nothing;
// the merchant confirms in the promotion form before anything is created.
func (ctl *MerchantController) OpsCampaignPlan(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	var req dto.OpsCampaignPlanRequest
	if !bindAIJSON(c, &req) {
		return
	}
	plan, err := ctl.merchant.OpsCampaignPlan(c.Request.Context(), merchantID, req.PlaybookKey)
	if err != nil {
		writeAIError(c, err)
		return
	}
	utils.Success(c, plan)
}

// GenerateOpsSuggestions derives suggestions from the merchant's own data
// (slow/unsold products, dormant tiers, missed campaign targets) and opens
// the execution loop for each. Identical pending suggestions are skipped.
func (ctl *MerchantController) GenerateOpsSuggestions(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	result, err := ctl.merchant.GenerateOpsSuggestions(merchantID)
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "生成建议暂不可用")
		return
	}
	utils.Success(c, result)
}

// CreateCampaignPostmortem lets a merchant generate a postmortem snapshot
// for their own campaign. Actuals are computed once from orders under the
// frozen trade definition and stored; generated_by is forced to manual
// (a merchant-triggered snapshot, not a system run).
func (ctl *MerchantController) CreateCampaignPostmortem(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	var req dto.CreateCampaignPostmortemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	req.GeneratedBy = model.SuggestionGeneratedByManual
	row, err := ctl.admin.CreateCampaignPostmortem(merchantID, req, service.AuditActorFromContext(c))
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, row)
}

// CustomerSegmentCouponOverview returns segment counts (masked samples) and
// recent targeted-coupon batch reviews. Growth-plan only.
func (ctl *MerchantController) CustomerSegmentCouponOverview(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	overview, err := ctl.merchant.CustomerSegmentCouponOverview(merchantID)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, overview)
}

// CustomerSegmentCouponDraft builds a targeted-coupon draft. It writes
// nothing; coupons are issued only after merchant confirmation.
func (ctl *MerchantController) CustomerSegmentCouponDraft(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	var req service.CustomerSegmentCouponDraftRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	draft, err := ctl.merchant.CustomerSegmentCouponDraft(merchantID, req)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, draft)
}

// ConfirmCustomerSegmentCoupon issues coupons for a confirmed draft.
// Re-confirming the same draft is idempotent and issues nothing twice.
func (ctl *MerchantController) ConfirmCustomerSegmentCoupon(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	var req service.CustomerSegmentCouponConfirmRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	result, err := ctl.merchant.ConfirmCustomerSegmentCoupon(merchantID, req, service.AuditActorFromContext(c))
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, result)
}

// RepurchaseLoop returns the segment -> coupon -> redemption -> repeat
// order funnel with channel attribution. Growth-plan only.
func (ctl *MerchantController) RepurchaseLoop(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	loop, err := ctl.merchant.RepurchaseLoop(merchantID)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, loop)
}

// MonthlyReview returns the merchant monthly review report.
func (ctl *MerchantController) MonthlyReview(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	review, err := ctl.merchant.MonthlyReview(merchantID, c.Query("month"), uint(atoi(c.Query("store_id"))))
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, review)
}

// OpsAnalytics returns the P1-B unified analytics (overview/trade/refund/
// product/daily) for one period+store filter under P0 evidence grading.
func (ctl *MerchantController) OpsAnalytics(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	result, err := ctl.merchant.OpsAnalytics(merchantID, service.OpsAnalyticsFilter{
		Period: c.Query("period"), StartDate: c.Query("start_date"), EndDate: c.Query("end_date"),
		StoreID: uint(atoi(c.Query("store_id"))),
	})
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, result)
}

// MerchantOverview returns the daily cockpit summary (basic functionality,
// P0 grading via the shared analytics core).
func (ctl *MerchantController) MerchantOverview(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	result, err := ctl.merchant.MerchantOverview(merchantID, service.OpsAnalyticsFilter{
		Period: c.Query("period"), StartDate: c.Query("start_date"), EndDate: c.Query("end_date"),
		StoreID: uint(atoi(c.Query("store_id"))),
	})
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, result)
}
