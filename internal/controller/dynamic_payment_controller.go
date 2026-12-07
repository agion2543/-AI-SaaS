package controller

import (
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/service"
	"go-web-gin-health/internal/utils"
)

type DynamicPaymentController struct {
	service *service.DynamicPaymentService
}

func NewDynamicPaymentController(svc *service.DynamicPaymentService) *DynamicPaymentController {
	return &DynamicPaymentController{service: svc}
}

func dynamicPaymentError(c *gin.Context, err error) {
	if errors.Is(err, service.ErrDynamicPaymentDisabled) {
		utils.Error(c, http.StatusServiceUnavailable, err.Error())
		return
	}
	utils.Error(c, http.StatusBadRequest, err.Error())
}

func (ctl *DynamicPaymentController) MerchantChannel(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	view, err := ctl.service.GetChannel(model.PaymentOwnerMerchant, &merchantID, c.Param("channel"))
	if err != nil {
		dynamicPaymentError(c, err)
		return
	}
	utils.Success(c, gin.H{"channel_config": view})
}

func (ctl *DynamicPaymentController) SaveMerchantChannel(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	var input service.PaymentChannelInput
	if err := c.ShouldBindJSON(&input); err != nil {
		utils.Error(c, http.StatusBadRequest, "渠道配置格式无效")
		return
	}
	view, err := ctl.service.SaveChannel(model.PaymentOwnerMerchant, &merchantID, c.Param("channel"), input)
	if err != nil {
		dynamicPaymentError(c, err)
		return
	}
	utils.Success(c, gin.H{"channel_config": view})
}

func (ctl *DynamicPaymentController) PlatformChannel(c *gin.Context) {
	view, err := ctl.service.GetChannel(model.PaymentOwnerPlatform, nil, c.Param("channel"))
	if err != nil {
		dynamicPaymentError(c, err)
		return
	}
	utils.Success(c, gin.H{"channel_config": view})
}

func (ctl *DynamicPaymentController) SavePlatformChannel(c *gin.Context) {
	var input service.PaymentChannelInput
	if err := c.ShouldBindJSON(&input); err != nil {
		utils.Error(c, http.StatusBadRequest, "渠道配置格式无效")
		return
	}
	view, err := ctl.service.SaveChannel(model.PaymentOwnerPlatform, nil, c.Param("channel"), input)
	if err != nil {
		dynamicPaymentError(c, err)
		return
	}
	utils.Success(c, gin.H{"channel_config": view})
}

type createPaymentIntentRequest struct {
	OrderNo        string `json:"order_no"`
	Channel        string `json:"channel"`
	IdempotencyKey string `json:"idempotency_key"`
}

func (ctl *DynamicPaymentController) CreateIntent(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	var req createPaymentIntentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "支付请求格式无效")
		return
	}
	intent, err := ctl.service.CreateIntent(merchantID, req.OrderNo, req.Channel, req.IdempotencyKey)
	if err != nil {
		dynamicPaymentError(c, err)
		return
	}
	utils.Success(c, gin.H{"payment_intent": intent})
}

func (ctl *DynamicPaymentController) QueryIntent(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	intent, err := ctl.service.QueryIntent(merchantID, c.Param("paymentNo"))
	if err != nil {
		dynamicPaymentError(c, err)
		return
	}
	utils.Success(c, gin.H{"payment_intent": intent})
}

type refundPaymentIntentRequest struct {
	AmountCents int64 `json:"amount_cents"`
}

func (ctl *DynamicPaymentController) RefundIntent(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	var req refundPaymentIntentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "退款请求格式无效")
		return
	}
	if err := ctl.service.RefundIntent(merchantID, c.Param("paymentNo"), req.AmountCents); err != nil {
		dynamicPaymentError(c, err)
		return
	}
	utils.Success(c, gin.H{"ok": true})
}

func (ctl *DynamicPaymentController) MerchantReconciliation(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	summary, err := ctl.service.ReconciliationSummary(model.PaymentOwnerMerchant, &merchantID, c.Param("channel"))
	if err != nil {
		dynamicPaymentError(c, err)
		return
	}
	utils.Success(c, gin.H{"reconciliation": summary})
}

func (ctl *DynamicPaymentController) PlatformReconciliation(c *gin.Context) {
	summary, err := ctl.service.ReconciliationSummary(model.PaymentOwnerPlatform, nil, c.Param("channel"))
	if err != nil {
		dynamicPaymentError(c, err)
		return
	}
	utils.Success(c, gin.H{"reconciliation": summary})
}

// Callback is the dynamic-channel callback entry. It always rejects while no
// verified channel adapter exists, so it can never mark an order paid.
func (ctl *DynamicPaymentController) Callback(c *gin.Context) {
	body, _ := io.ReadAll(io.LimitReader(c.Request.Body, 1<<20))
	if err := ctl.service.HandleCallback(c.Param("channel"), body); err != nil {
		dynamicPaymentError(c, err)
		return
	}
	utils.Success(c, gin.H{"ok": true})
}
