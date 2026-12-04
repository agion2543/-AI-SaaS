package controller

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/service"
	"go-web-gin-health/internal/utils"
)

func merchantStaffAudit(c *gin.Context) service.AuditEvent {
	return service.AuditEvent{Actor: service.AuditActorFromContext(c)}
}

func (ctl *MerchantController) ListMerchantStaff(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	staff, err := ctl.merchant.ListMerchantStaff(merchantID)
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "店员列表暂时无法读取")
		return
	}
	utils.Success(c, gin.H{"staff": staff})
}

func (ctl *MerchantController) CreateMerchantStaff(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	var req dto.CreateMerchantStaffRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "请完整填写店员姓名、11位手机号和至少6位密码")
		return
	}
	staff, err := ctl.merchant.CreateMerchantStaff(merchantID, req, merchantStaffAudit(c))
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"staff": staff})
}

func (ctl *MerchantController) UpdateMerchantStaffStatus(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	staffID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || staffID == 0 {
		utils.Error(c, http.StatusBadRequest, "店员不存在")
		return
	}
	var req dto.UpdateMerchantStaffStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "状态无效")
		return
	}
	staff, err := ctl.merchant.UpdateMerchantStaffStatus(merchantID, uint(staffID), req.Status, merchantStaffAudit(c))
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"staff": staff})
}

func (ctl *MerchantController) ResetMerchantStaffPassword(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	staffID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || staffID == 0 {
		utils.Error(c, http.StatusBadRequest, "店员不存在")
		return
	}
	var req dto.ResetMerchantStaffPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "密码至少6位")
		return
	}
	if err := ctl.merchant.ResetMerchantStaffPassword(merchantID, uint(staffID), req.Password, merchantStaffAudit(c)); err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.Success(c, gin.H{"reset": true})
}
