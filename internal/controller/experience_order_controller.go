package controller

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/service"
	"go-web-gin-health/internal/utils"
)

func (ctl *ExperienceShareController) OrderMapping(c *gin.Context) {
	if !requireExperienceOwner(c) {
		return
	}
	merchantID, ok := currentMerchantID(c)
	storeID, err := strconv.ParseUint(c.Query("store_id"), 10, 32)
	if !ok || err != nil || storeID == 0 {
		utils.Error(c, http.StatusBadRequest, "请指定门店")
		return
	}
	owned, err := ctl.storeOwned(merchantID, uint(storeID))
	if err != nil || !owned {
		utils.Error(c, http.StatusBadRequest, "门店不可用")
		return
	}
	var connection model.ExperienceOrderConnection
	err = ctl.db.Where("store_id = ? AND merchant_id = ?", storeID, merchantID).First(&connection).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		utils.Error(c, http.StatusInternalServerError, "接入配置读取失败")
		return
	}
	utils.Success(c, gin.H{"connection": connection, "configured": err == nil})
}

func (ctl *ExperienceShareController) SaveOrderMapping(c *gin.Context) {
	if !requireExperienceOwner(c) {
		return
	}
	merchantID, ok := currentMerchantID(c)
	var req struct {
		StoreID uint                         `json:"store_id"`
		Mapping model.ExperienceOrderMapping `json:"mapping"`
	}
	if !ok || c.ShouldBindJSON(&req) != nil || req.StoreID == 0 {
		utils.Error(c, http.StatusBadRequest, "接入配置无效")
		return
	}
	owned, err := ctl.storeOwned(merchantID, req.StoreID)
	if err != nil || !owned {
		utils.Error(c, http.StatusBadRequest, "门店不可用")
		return
	}
	if err := service.ValidateExperienceMapping(req.Mapping); err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	connection := model.ExperienceOrderConnection{StoreID: req.StoreID, MerchantID: merchantID, Mapping: req.Mapping, UpdatedAt: time.Now()}
	err = ctl.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "store_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"merchant_id", "mapping", "updated_at"}),
	}).Create(&connection).Error
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "接入配置保存失败")
		return
	}
	utils.Success(c, gin.H{"connection": connection})
}

// ImportOrder accepts a provider payload using the store's saved mapping.
// Repeated provider references return the original snapshot.
func (ctl *ExperienceShareController) ImportOrder(c *gin.Context) {
	if !requireExperienceOwner(c) {
		return
	}
	merchantID, ok := currentMerchantID(c)
	var req struct {
		StoreID uint                   `json:"store_id"`
		Order   map[string]interface{} `json:"order"`
	}
	if !ok || c.ShouldBindJSON(&req) != nil || req.StoreID == 0 || req.Order == nil {
		utils.Error(c, http.StatusBadRequest, "订单数据无效")
		return
	}
	owned, err := ctl.storeOwned(merchantID, req.StoreID)
	if err != nil || !owned {
		utils.Error(c, http.StatusBadRequest, "门店不可用")
		return
	}
	var connection model.ExperienceOrderConnection
	if err := ctl.db.Where("store_id = ? AND merchant_id = ?", req.StoreID, merchantID).First(&connection).Error; err != nil {
		utils.Error(c, http.StatusBadRequest, "请先保存门店订单映射")
		return
	}
	order, err := service.MapExperienceOrder(connection.Mapping, req.Order)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	order.MerchantID, order.StoreID = merchantID, req.StoreID
	find := func() (model.ExperienceExternalOrder, error) {
		var existing model.ExperienceExternalOrder
		err := ctl.db.Where("merchant_id = ? AND store_id = ? AND provider = ? AND external_ref = ?",
			merchantID, req.StoreID, order.Provider, order.ExternalRef).First(&existing).Error
		return existing, err
	}
	if existing, err := find(); err == nil {
		utils.Success(c, gin.H{"order": existing, "created": false})
		return
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		utils.Error(c, http.StatusInternalServerError, "订单读取失败")
		return
	}
	code := make([]byte, 16)
	if _, err := rand.Read(code); err != nil {
		utils.Error(c, http.StatusInternalServerError, "分享编号生成失败")
		return
	}
	order.ShareCode = hex.EncodeToString(code)
	if err := ctl.db.Create(&order).Error; err != nil {
		if existing, findErr := find(); findErr == nil {
			utils.Success(c, gin.H{"order": existing, "created": false})
			return
		}
		utils.Error(c, http.StatusInternalServerError, "订单导入失败")
		return
	}
	utils.Success(c, gin.H{"order": order, "created": true})
}

func (ctl *ExperienceShareController) PublicOrder(c *gin.Context) {
	var order model.ExperienceExternalOrder
	if err := ctl.db.Where("share_code = ?", c.Param("code")).First(&order).Error; err != nil {
		utils.Error(c, http.StatusNotFound, "分享订单不可用")
		return
	}
	var config model.ExperienceShareConfig
	if err := ctl.db.Where("store_id = ? AND merchant_id = ? AND enabled = ?", order.StoreID, order.MerchantID, true).First(&config).Error; err != nil {
		utils.Error(c, http.StatusNotFound, "分享入口暂不可用")
		return
	}
	var store struct{ Name string }
	if err := ctl.db.Model(&model.Store{}).Select("name").Where("id = ? AND merchant_id = ?", order.StoreID, order.MerchantID).First(&store).Error; err != nil {
		utils.Error(c, http.StatusNotFound, "门店不可用")
		return
	}
	utils.Success(c, gin.H{"store_id": order.StoreID, "store_name": store.Name, "platforms": config.Platforms,
		"items": order.Items, "total_cents": order.TotalCents, "ordered_at": order.OrderedAt,
		"logo_url": stringOrEmpty(config.LogoURL), "intro": stringOrEmpty(config.Intro),
		"brand_color": stringOrEmpty(config.BrandColor), "order_entry_url": stringOrEmpty(config.OrderEntryURL)})
}
