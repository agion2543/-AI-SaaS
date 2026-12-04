package controller

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"go-web-gin-health/internal/service"
	"go-web-gin-health/internal/utils"
)

// MerchantFinanceReconciliation returns the weekly/monthly reconciliation
// summary for the PC finance export pack. It sits behind the same
// merchant subscription middleware as the other finance routes: basic-free
// merchants are denied (deep finance is a growth feature) and expired
// merchants keep read-only access. The payload is aggregate-only and
// carries no customer identifier.
func (ctl *OrderController) MerchantFinanceReconciliation(c *gin.Context) {
	merchantID, ok := currentMerchantOrderMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	req := service.MerchantFinanceReconciliationRequest{
		Period:     strings.TrimSpace(c.Query("period")),
		AnchorDate: strings.TrimSpace(c.Query("anchor_date")),
		StartDate:  strings.TrimSpace(c.Query("start_date")),
		EndDate:    strings.TrimSpace(c.Query("end_date")),
	}
	if raw := atoi(c.Query("store_id")); raw > 0 {
		value := uint(raw)
		req.StoreID = &value
	}
	summary, err := ctl.service.MerchantFinanceReconciliation(merchantID, req)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"summary": summary})
}
