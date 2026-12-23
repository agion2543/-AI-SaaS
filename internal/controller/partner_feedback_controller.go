package controller

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"go-web-gin-health/internal/service"
	"go-web-gin-health/internal/utils"
)

type PartnerFeedbackController struct {
	service *service.PartnerFeedbackService
}

func NewPartnerFeedbackController(svc *service.PartnerFeedbackService) *PartnerFeedbackController {
	return &PartnerFeedbackController{service: svc}
}

// IssueTicket: customer mints a one-time ticket with the order access
// token header before jumping to the partner H5.
func (ctl *PartnerFeedbackController) IssueTicket(c *gin.Context) {
	issue, err := ctl.service.IssueTicket(c.Param("orderNo"), c.GetHeader("X-Order-Access-Token"))
	if err != nil {
		utils.Error(c, http.StatusNotFound, "order not found")
		return
	}
	utils.Success(c, gin.H{"ticket": issue.Ticket, "expires_at": issue.ExpiresAt, "scope": issue.Scope})
}

// RedeemOrder: partner server exchanges API key + ticket for the
// whitelist order/dish view. No order/merchant parameters are accepted.
func (ctl *PartnerFeedbackController) RedeemOrder(c *gin.Context) {
	var req struct {
		Ticket string `json:"ticket"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Ticket) == "" {
		utils.Error(c, http.StatusBadRequest, "ticket required")
		return
	}
	order, err := ctl.service.RedeemTicket(c.GetHeader("X-Partner-Api-Key"), req.Ticket)
	if errors.Is(err, service.ErrPartnerFeedbackDisabled) {
		utils.Error(c, http.StatusServiceUnavailable, "partner feedback disabled")
		return
	}
	if err != nil {
		utils.Error(c, http.StatusUnauthorized, "invalid ticket")
		return
	}
	utils.Success(c, order)
}
