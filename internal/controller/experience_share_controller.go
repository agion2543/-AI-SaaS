package controller

import (
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/utils"
)

type ExperienceShareController struct{ db *gorm.DB }

func NewExperienceShareController(db *gorm.DB) *ExperienceShareController {
	return &ExperienceShareController{db: db}
}

// requireExperienceOwner keeps share configuration, statistics and
// external-order import owner-only: staff accounts never change
// acquisition configuration or import order data.
func requireExperienceOwner(c *gin.Context) bool {
	if c.GetString("role") != "merchant_admin" {
		utils.Error(c, http.StatusForbidden, "仅商家管理员可操作")
		return false
	}
	return true
}

func (ctl *ExperienceShareController) storeOwned(merchantID, storeID uint) (bool, error) {
	var count int64
	err := ctl.db.Model(&model.Store{}).Where("id = ? AND merchant_id = ?", storeID, merchantID).Count(&count).Error
	return count > 0, err
}

func (ctl *ExperienceShareController) Config(c *gin.Context) {
	if !requireExperienceOwner(c) {
		return
	}
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	var stores []struct {
		ID   uint   `json:"id"`
		Name string `json:"name"`
	}
	if err := ctl.db.Model(&model.Store{}).Select("id", "name").Where("merchant_id = ?", merchantID).Order("id").Find(&stores).Error; err != nil {
		utils.Error(c, http.StatusInternalServerError, "门店读取失败")
		return
	}
	storeID := uint(0)
	if len(stores) > 0 {
		storeID = stores[0].ID
	}
	if raw := c.Query("store_id"); raw != "" {
		id, err := strconv.ParseUint(raw, 10, 32)
		if err != nil || id == 0 {
			utils.Error(c, http.StatusBadRequest, "门店编号无效")
			return
		}
		storeID = uint(id)
	}
	config := model.ExperienceShareConfig{StoreID: storeID, MerchantID: merchantID, Platforms: []model.ExperiencePlatform{}}
	if storeID != 0 {
		owned, err := ctl.storeOwned(merchantID, storeID)
		if err != nil || !owned {
			utils.Error(c, http.StatusBadRequest, "门店不可用")
			return
		}
		err = ctl.db.Where("store_id = ? AND merchant_id = ?", storeID, merchantID).First(&config).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			utils.Error(c, http.StatusInternalServerError, "配置读取失败")
			return
		}
	}
	utils.Success(c, gin.H{"stores": stores, "config": config})
}

func (ctl *ExperienceShareController) SaveConfig(c *gin.Context) {
	if !requireExperienceOwner(c) {
		return
	}
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	var req struct {
		StoreID       uint                       `json:"store_id"`
		Enabled       bool                       `json:"enabled"`
		Platforms     []model.ExperiencePlatform `json:"platforms"`
		LogoURL       string                     `json:"logo_url"`
		Intro         string                     `json:"intro"`
		BrandColor    string                     `json:"brand_color"`
		OrderEntryURL string                     `json:"order_entry_url"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.StoreID == 0 {
		utils.Error(c, http.StatusBadRequest, "请填写门店配置")
		return
	}
	owned, err := ctl.storeOwned(merchantID, req.StoreID)
	if err != nil || !owned {
		utils.Error(c, http.StatusBadRequest, "门店不可用")
		return
	}
	allowed := map[string]bool{"douyin": true, "meituan": true, "dianping": true, "red": true}
	linkTypes := map[string]bool{"profile": true, "store": true, "group_buy": true}
	seen := map[string]bool{}
	for i := range req.Platforms {
		p := &req.Platforms[i]
		p.URL = extractPlatformURL(p.URL)
		if p.LinkType == "" {
			p.LinkType = "store"
		}
		if !linkTypes[p.LinkType] {
			utils.Error(c, http.StatusBadRequest, "入口类型无效")
			return
		}
		u, err := url.Parse(p.URL)
		if !allowed[p.Key] || seen[p.Key] || err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || len(p.URL) > 1000 {
			utils.Error(c, http.StatusBadRequest, "平台链接里没找到网址，请粘贴平台分享的链接后重试")
			return
		}
		seen[p.Key] = true
	}
	logoURL, intro, brandColor, orderEntryURL, fieldErr := validateExperienceStorefrontFields(req.LogoURL, req.Intro, req.BrandColor, req.OrderEntryURL)
	if fieldErr != "" {
		utils.Error(c, http.StatusBadRequest, fieldErr)
		return
	}
	if req.Enabled && len(req.Platforms) == 0 {
		utils.Error(c, http.StatusBadRequest, "开启前请配置至少一个平台入口")
		return
	}
	config := model.ExperienceShareConfig{StoreID: req.StoreID, MerchantID: merchantID, Enabled: req.Enabled, Platforms: req.Platforms, LogoURL: logoURL, Intro: intro, BrandColor: brandColor, OrderEntryURL: orderEntryURL, UpdatedAt: time.Now()}
	err = ctl.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "store_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"merchant_id", "enabled", "platforms", "logo_url", "intro", "brand_color", "order_entry_url", "updated_at"}),
	}).Create(&config).Error
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "配置保存失败")
		return
	}
	utils.Success(c, gin.H{"config": config})
}

func (ctl *ExperienceShareController) Stats(c *gin.Context) {
	if !requireExperienceOwner(c) {
		return
	}
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	params, err := parseShareStatsParams(c.Query("start_date"), c.Query("end_date"))
	if err != nil {
		utils.Error(c, http.StatusBadRequest, "日期格式无效")
		return
	}
	now := time.Now()
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, -29)
	end := now
	if params.StartAt != nil {
		start = *params.StartAt
	}
	if params.EndAt != nil {
		end = *params.EndAt
	}
	if end.Before(start) || end.Sub(start) > 366*24*time.Hour {
		utils.Error(c, http.StatusBadRequest, "请选择有效的统计时间范围")
		return
	}
	query := ctl.db.Model(&model.ExperienceShareEvent{}).Where("merchant_id = ? AND created_at >= ? AND created_at <= ?", merchantID, start, end)
	if raw := c.Query("store_id"); raw != "" {
		id, err := strconv.ParseUint(raw, 10, 32)
		if err != nil || id == 0 {
			utils.Error(c, http.StatusBadRequest, "门店编号无效")
			return
		}
		query = query.Where("store_id = ?", uint(id))
	}
	var rows []struct {
		EventType string `json:"event_type"`
		Platform  string `json:"platform"`
		Count     int64  `json:"count"`
	}
	err = query.Select("event_type, platform, COUNT(*) AS count").Group("event_type, platform").Scan(&rows).Error
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "统计读取失败")
		return
	}
	var daily []struct {
		Day       string `json:"day"`
		EventType string `json:"event_type"`
		Count     int64  `json:"count"`
	}
	if err = query.Select("DATE(created_at) AS day, event_type, COUNT(*) AS count").Group("DATE(created_at), event_type").Order("day").Scan(&daily).Error; err != nil {
		utils.Error(c, http.StatusInternalServerError, "统计读取失败")
		return
	}
	utils.Success(c, gin.H{"rows": rows, "daily": daily, "start_date": start.Format("2006-01-02"), "end_date": end.Format("2006-01-02")})
}

// PublicConfig returns only the storefront information used by the share page.
func (ctl *ExperienceShareController) PublicConfig(c *gin.Context) {
	storeID, err := strconv.ParseUint(c.Param("storeId"), 10, 32)
	if err != nil || storeID == 0 {
		utils.Error(c, http.StatusBadRequest, "门店编号无效")
		return
	}
	var config model.ExperienceShareConfig
	if err := ctl.db.Where("store_id = ? AND enabled = ?", storeID, true).First(&config).Error; err != nil {
		utils.Error(c, http.StatusNotFound, "分享入口暂不可用")
		return
	}
	var store struct {
		ID            uint
		Name          string
		Address       string
		BusinessHours string
	}
	if err := ctl.db.Model(&model.Store{}).Select("id", "name", "address", "business_hours").
		Where("id = ? AND merchant_id = ?", storeID, config.MerchantID).First(&store).Error; err != nil {
		utils.Error(c, http.StatusNotFound, "门店不可用")
		return
	}
	items := []struct {
		ID       uint   `json:"id"`
		Name     string `json:"name"`
		Price    int64  `json:"price"`
		ImageURL string `json:"image_url"`
		Category string `json:"category"`
	}{}
	if c.Query("items") == "1" {
		if err := ctl.db.Model(&model.StoreProduct{}).Select("id", "name", "price", "image_url", "category").
			Where("store_id = ? AND status = ?", storeID, "active").Order("sort, id").Limit(200).Scan(&items).Error; err != nil {
			utils.Error(c, http.StatusInternalServerError, "菜品读取失败")
			return
		}
	}
	utils.Success(c, gin.H{"store_id": store.ID, "store_name": store.Name, "store_address": store.Address, "business_hours": store.BusinessHours, "platforms": config.Platforms, "items": items, "logo_url": stringOrEmpty(config.LogoURL), "intro": stringOrEmpty(config.Intro), "brand_color": stringOrEmpty(config.BrandColor), "order_entry_url": stringOrEmpty(config.OrderEntryURL)})
}

// PublicEvent records anonymous interaction counts. These are client-reported
// actions and do not establish publication, payment or a verified order.
func (ctl *ExperienceShareController) PublicEvent(c *gin.Context) {
	storeID, err := strconv.ParseUint(c.Param("storeId"), 10, 32)
	if err != nil || storeID == 0 {
		utils.Error(c, http.StatusBadRequest, "门店编号无效")
		return
	}
	var req struct {
		Type     string `json:"type"`
		Platform string `json:"platform"`
		Source   string `json:"source"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "事件格式无效")
		return
	}
	if req.Type != "entry_viewed" && req.Type != "draft_prepared" && req.Type != "platform_clicked" && req.Type != "flow_finished" {
		utils.Error(c, http.StatusBadRequest, "事件类型无效")
		return
	}
	var config model.ExperienceShareConfig
	if err := ctl.db.Where("store_id = ? AND enabled = ?", storeID, true).First(&config).Error; err != nil {
		utils.Error(c, http.StatusNotFound, "分享入口暂不可用")
		return
	}
	if req.Type == "platform_clicked" {
		found := false
		for _, p := range config.Platforms {
			if p.Key == req.Platform {
				found = true
				break
			}
		}
		if !found {
			utils.Error(c, http.StatusBadRequest, "平台入口未配置")
			return
		}
	} else {
		req.Platform = ""
	}
	// Source is encoded as an event_type prefix so statistics can split
	// shangqing-order / external-order / table-manual entries without a
	// schema migration. Table (manual) keeps the plain type for history.
	eventType := req.Type
	switch req.Source {
	case "", "table":
	case "order", "external":
		eventType = req.Source + "_" + req.Type
	default:
		utils.Error(c, http.StatusBadRequest, "事件来源无效")
		return
	}
	event := model.ExperienceShareEvent{MerchantID: config.MerchantID, StoreID: uint(storeID), EventType: eventType, Platform: req.Platform}
	if err := ctl.db.Create(&event).Error; err != nil {
		utils.Error(c, http.StatusInternalServerError, "事件记录失败")
		return
	}
	utils.Success(c, gin.H{"recorded": true})
}

var platformURLPattern = regexp.MustCompile(`(?i)https?://[^\s<>"'，。；、）】」』]+`)
var platformShareTail = regexp.MustCompile(`\d+@[:：].*$`)

// extractPlatformURL pulls the first pure http/https URL out of pasted
// share text (e.g. Douyin share copy with a "0@:" tail). Returns "" when
// no usable URL is present so dirty data is never saved.
func extractPlatformURL(text string) string {
	match := platformURLPattern.FindString(text)
	if match == "" {
		return ""
	}
	candidate := platformShareTail.ReplaceAllString(match, "")
	candidate = strings.TrimRight(candidate, `)].,;:!?，。；：！？、"'」』】`)
	u, err := url.Parse(candidate)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || !strings.Contains(u.Hostname(), ".") || u.User != nil {
		return ""
	}
	return u.String()
}

var brandColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func stringOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func optionalString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

// validateExperienceStorefrontFields checks the optional v35 storefront
// fields. Empty values stay NULL so existing configs keep fallbacks.
func validateExperienceStorefrontFields(logo, intro, brandColor, orderEntry string) (*string, *string, *string, *string, string) {
	logo = strings.TrimSpace(logo)
	intro = strings.TrimSpace(intro)
	brandColor = strings.TrimSpace(brandColor)
	orderEntry = strings.TrimSpace(orderEntry)
	if logo != "" {
		u, err := url.Parse(logo)
		if err != nil || len(logo) > 1000 || u.User != nil || !((u.Scheme == "http" || u.Scheme == "https") && u.Host != "" || strings.HasPrefix(logo, "/uploads/")) {
			return nil, nil, nil, nil, "门店 Logo 地址无效"
		}
	}
	if len([]rune(intro)) > 200 {
		return nil, nil, nil, nil, "门店介绍不能超过 200 字"
	}
	if brandColor != "" && !brandColorPattern.MatchString(brandColor) {
		return nil, nil, nil, nil, "品牌色格式无效"
	}
	if orderEntry != "" {
		orderEntry = extractPlatformURL(orderEntry)
		if orderEntry == "" || len(orderEntry) > 1000 {
			return nil, nil, nil, nil, "原有点单入口链接里没找到网址，请粘贴完整链接后重试"
		}
	}
	return optionalString(logo), optionalString(intro), optionalString(strings.ToLower(brandColor)), optionalString(orderEntry), ""
}
