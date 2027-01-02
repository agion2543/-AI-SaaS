package controller

import (
	"crypto/rand"
	"encoding/hex"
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

func (ctl *ExperienceShareController) isZhongcaokaMerchant(merchantID uint) bool {
	var merchant model.Merchant
	if err := ctl.db.First(&merchant, merchantID).Error; err != nil {
		return false
	}
	return merchant.IsZhongcaokaOnly()
}

// zhongcaokaAccess loads the merchant and reports independent-line
// trial/subscription access. Expired means the customer share page is
// paused (thanks page) and merchant configuration is retained but
// cannot be changed until renewal.
func (ctl *ExperienceShareController) zhongcaokaAccess(merchantID uint) (model.Merchant, string) {
	var merchant model.Merchant
	if err := ctl.db.First(&merchant, merchantID).Error; err != nil {
		return merchant, "not_applicable"
	}
	return merchant, merchant.ZhongcaokaAccessAt(time.Now())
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
	merchant, access := ctl.zhongcaokaAccess(merchantID)
	expireAt := merchant.SubscriptionExpireAt
	if expireAt == nil {
		expireAt = merchant.SubscriptionExpiredAt
	}
	utils.Success(c, gin.H{"stores": stores, "config": config, "access": access, "paused": access == "expired", "expire_at": expireAt})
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
		StoreID         uint                       `json:"store_id"`
		Enabled         bool                       `json:"enabled"`
		Platforms       []model.ExperiencePlatform `json:"platforms"`
		LogoURL         string                     `json:"logo_url"`
		Intro           string                     `json:"intro"`
		BrandColor      string                     `json:"brand_color"`
		OrderEntryURL   string                     `json:"order_entry_url"`
		Entries         []model.ExperienceEntry    `json:"entries"`
		CouponEnabled   bool                       `json:"coupon_enabled"`
		CouponTitle     string                     `json:"coupon_title"`
		CouponAmount    int64                      `json:"coupon_amount"`
		CouponThreshold int64                      `json:"coupon_threshold"`
		CouponValidDays int                        `json:"coupon_valid_days"`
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
	if _, access := ctl.zhongcaokaAccess(merchantID); access == "expired" {
		utils.Error(c, http.StatusForbidden, "种草卡试用或订阅已到期，配置已保留但暂停生效，续费后恢复")
		return
	}
	if req.CouponEnabled && ctl.isZhongcaokaMerchant(merchantID) {
		utils.Error(c, http.StatusForbidden, "种草卡独立版不含商擎优惠券抵扣与核销，奖励活动请商家线下自行说明")
		return
	}
	allowed := map[string]bool{"douyin": true, "meituan": true, "dianping": true, "red": true, "kuaishou": true, "gaode": true}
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
	entries, entryErr := validateExperienceEntries(req.Entries)
	if entryErr != "" {
		utils.Error(c, http.StatusBadRequest, entryErr)
		return
	}
	couponTitle, couponAmount, couponThreshold, couponValidDays, couponErr := validateExperienceCouponOffer(req.CouponEnabled, req.CouponTitle, req.CouponAmount, req.CouponThreshold, req.CouponValidDays)
	if couponErr != "" {
		utils.Error(c, http.StatusBadRequest, couponErr)
		return
	}
	if req.Enabled && len(req.Platforms) == 0 && len(entries) == 0 && !req.CouponEnabled {
		utils.Error(c, http.StatusBadRequest, "开启前请配置至少一个平台入口、多入口或领券")
		return
	}
	config := model.ExperienceShareConfig{StoreID: req.StoreID, MerchantID: merchantID, Enabled: req.Enabled, Platforms: req.Platforms, LogoURL: logoURL, Intro: intro, BrandColor: brandColor, OrderEntryURL: orderEntryURL, Entries: entries, CouponEnabled: req.CouponEnabled, CouponTitle: couponTitle, CouponAmount: couponAmount, CouponThreshold: couponThreshold, CouponValidDays: couponValidDays, UpdatedAt: time.Now()}
	err = ctl.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "store_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"merchant_id", "enabled", "platforms", "logo_url", "intro", "brand_color", "order_entry_url", "entries", "coupon_enabled", "coupon_title", "coupon_amount", "coupon_threshold", "coupon_valid_days", "updated_at"}),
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
	utils.Success(c, gin.H{"rows": rows, "daily": daily, "funnel": experienceFunnel(rows), "funnel_by_source": experienceFunnelBySource(rows), "start_date": start.Format("2006-01-02"), "end_date": end.Format("2006-01-02")})
}

// Summary is the merchant-side closed-loop digest: yesterday/today
// funnel counts plus pending feedback and unredeemed claimed coupons.
// Owner and staff may read it (staff read feedback / redeem coupons);
// configuration and full statistics stay owner-only. Counts are
// recorded actions only: platform_clicked is a jump, never publication
// or a sale.
func (ctl *ExperienceShareController) Summary(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = time.Local
	}
	now := time.Now().In(loc)
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	yesterdayStart := todayStart.AddDate(0, 0, -1)
	counts := func(start, end time.Time) (map[string]int64, error) {
		var rows []struct {
			EventType string
			Count     int64
		}
		err := ctl.db.Model(&model.ExperienceShareEvent{}).
			Select("event_type, COUNT(*) AS count").
			Where("merchant_id = ? AND created_at >= ? AND created_at < ?", merchantID, start, end).
			Group("event_type").Scan(&rows).Error
		out := map[string]int64{}
		for _, r := range rows {
			_, typ := splitExperienceEventType(r.EventType)
			out[typ] += r.Count
		}
		return out, err
	}
	yesterday, err := counts(yesterdayStart, todayStart)
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "种草卡汇总读取失败")
		return
	}
	today, err := counts(todayStart, now.Add(time.Second))
	if err != nil {
		utils.Error(c, http.StatusInternalServerError, "种草卡汇总读取失败")
		return
	}
	var pendingFeedback, pendingCoupons, enabledStores int64
	_ = ctl.db.Model(&model.ExperienceFeedback{}).Where("merchant_id = ? AND status IN ?", merchantID, []string{"pending", "processing"}).Count(&pendingFeedback).Error
	_ = ctl.db.Model(&model.ReferralCoupon{}).Where("merchant_id = ? AND channel_source = ? AND status = ? AND (valid_to IS NULL OR valid_to >= ?)", merchantID, "experience_share", "unused", now).Count(&pendingCoupons).Error
	_ = ctl.db.Model(&model.ExperienceShareConfig{}).Where("merchant_id = ? AND enabled = ?", merchantID, true).Count(&enabledStores).Error
	utils.Success(c, gin.H{
		"enabled": enabledStores > 0, "yesterday": yesterday, "today": today,
		"pending_feedback": pendingFeedback, "pending_coupons": pendingCoupons,
		"caliber": "系统记录的扫码、整理、跳转、领券与核销次数；平台跳转只是点击记录，不代表已发布或成交。",
	})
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
	if _, access := ctl.zhongcaokaAccess(config.MerchantID); access == "expired" {
		utils.Success(c, gin.H{"paused": true, "store_id": store.ID, "store_name": store.Name, "thanks_title": "谢谢惠顾", "thanks_message": "感谢您的光临，祝您用餐愉快。"})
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
	entries := config.Entries
	if entries == nil {
		entries = []model.ExperienceEntry{}
	}
	var couponOffer interface{}
	if config.CouponEnabled && config.CouponAmount != nil && !ctl.isZhongcaokaMerchant(config.MerchantID) {
		couponOffer = gin.H{"title": stringOrEmpty(config.CouponTitle), "amount": *config.CouponAmount, "threshold": int64OrZero(config.CouponThreshold), "valid_days": intOrZero(config.CouponValidDays)}
	}
	utils.Success(c, gin.H{"store_id": store.ID, "store_name": store.Name, "store_address": store.Address, "business_hours": store.BusinessHours, "platforms": config.Platforms, "items": items, "logo_url": stringOrEmpty(config.LogoURL), "intro": stringOrEmpty(config.Intro), "brand_color": stringOrEmpty(config.BrandColor), "order_entry_url": stringOrEmpty(config.OrderEntryURL), "entries": entries, "coupon_offer": couponOffer})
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
	if req.Type != "entry_viewed" && req.Type != "draft_prepared" && req.Type != "platform_clicked" && req.Type != "flow_finished" && req.Type != "entry_clicked" {
		utils.Error(c, http.StatusBadRequest, "事件类型无效")
		return
	}
	var config model.ExperienceShareConfig
	if err := ctl.db.Where("store_id = ? AND enabled = ?", storeID, true).First(&config).Error; err != nil {
		utils.Error(c, http.StatusNotFound, "分享入口暂不可用")
		return
	}
	if _, access := ctl.zhongcaokaAccess(config.MerchantID); access == "expired" {
		utils.Error(c, http.StatusForbidden, "谢谢惠顾，祝您用餐愉快")
		return
	}
	if req.Type == "platform_clicked" || req.Type == "entry_clicked" {
		found := false
		if req.Type == "platform_clicked" {
			for _, p := range config.Platforms {
				if p.Key == req.Platform {
					found = true
					break
				}
			}
		} else {
			for _, e := range config.Entries {
				if e.Key == req.Platform {
					found = true
					break
				}
			}
		}
		if !found {
			utils.Error(c, http.StatusBadRequest, "入口未配置")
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

func int64OrZero(v *int64) int64 {
	if v == nil {
		return 0
	}
	return *v
}

func intOrZero(v *int) int {
	if v == nil {
		return 0
	}
	return *v
}

var experienceEntryKeys = map[string]bool{
	"group_buy": true, "wechat": true, "member": true, "wifi": true, "order": true,
}

// validateExperienceEntries checks merchant-filled hub entries. Link
// entries must contain a pure http/https URL; WeChat may be a QR image;
// WiFi is display text only. Empty entries are dropped.
func validateExperienceEntries(raw []model.ExperienceEntry) ([]model.ExperienceEntry, string) {
	entries := []model.ExperienceEntry{}
	seen := map[string]bool{}
	for _, e := range raw {
		e.Key = strings.TrimSpace(e.Key)
		e.URL = strings.TrimSpace(e.URL)
		e.ImageURL = strings.TrimSpace(e.ImageURL)
		e.Text = strings.TrimSpace(e.Text)
		if e.URL == "" && e.ImageURL == "" && e.Text == "" {
			continue
		}
		if !experienceEntryKeys[e.Key] || seen[e.Key] {
			return nil, "多入口类型无效或重复"
		}
		seen[e.Key] = true
		switch e.Key {
		case "wifi":
			if len([]rune(e.Text)) > 100 {
				return nil, "WiFi 信息不能超过 100 字"
			}
			e.URL, e.ImageURL = "", ""
		case "wechat":
			if e.URL != "" {
				e.URL = extractPlatformURL(e.URL)
				if e.URL == "" || len(e.URL) > 1000 {
					return nil, "加微信链接里没找到网址，请粘贴完整链接后重试"
				}
			}
			if e.ImageURL != "" {
				u, err := url.Parse(e.ImageURL)
				if err != nil || len(e.ImageURL) > 1000 || u.User != nil || !((u.Scheme == "http" || u.Scheme == "https") && u.Host != "" || strings.HasPrefix(e.ImageURL, "/uploads/")) {
					return nil, "微信二维码图片地址无效"
				}
			}
			if len([]rune(e.Text)) > 40 {
				return nil, "微信号不能超过 40 字"
			}
			if e.URL == "" && e.ImageURL == "" && e.Text == "" {
				return nil, "加微信入口请填写链接、上传二维码或填写微信号"
			}
		default:
			e.URL = extractPlatformURL(e.URL)
			if e.URL == "" || len(e.URL) > 1000 {
				return nil, "入口链接里没找到网址，请粘贴完整链接后重试"
			}
			e.ImageURL, e.Text = "", ""
		}
		entries = append(entries, e)
	}
	return entries, ""
}

// validateExperienceCouponOffer checks the claimable coupon offer. The
// coupon is a visit benefit only; it is never tied to reviews.
func validateExperienceCouponOffer(enabled bool, title string, amount, threshold int64, validDays int) (*string, *int64, *int64, *int, string) {
	if !enabled {
		return nil, nil, nil, nil, ""
	}
	title = strings.TrimSpace(title)
	if title == "" {
		title = "门店优惠券"
	}
	if len([]rune(title)) > 60 {
		return nil, nil, nil, nil, "券名称不能超过 60 个字"
	}
	if amount <= 0 || amount > 100000 || threshold < 0 || threshold > 1000000 {
		return nil, nil, nil, nil, "优惠金额或使用门槛不合理"
	}
	if validDays < 1 || validDays > 365 {
		return nil, nil, nil, nil, "有效天数需在 1–365 天之间"
	}
	return &title, &amount, &threshold, &validDays, ""
}

var mainlandPhonePattern = regexp.MustCompile(`^1[3-9][0-9]{9}$`)

// ClaimCoupon issues the storefront coupon to a phone number. Lookup by
// phone never creates a customer record; claiming stores the phone on
// the coupon only. Re-claiming while an unused coupon exists returns it.
func (ctl *ExperienceShareController) ClaimCoupon(c *gin.Context) {
	storeID, err := strconv.ParseUint(c.Param("storeId"), 10, 32)
	if err != nil || storeID == 0 {
		utils.Error(c, http.StatusBadRequest, "门店编号无效")
		return
	}
	var req struct {
		Phone string `json:"phone"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "请填写手机号")
		return
	}
	phone := strings.TrimSpace(req.Phone)
	if !mainlandPhonePattern.MatchString(phone) {
		utils.Error(c, http.StatusBadRequest, "手机号需要是 11 位数字")
		return
	}
	var config model.ExperienceShareConfig
	if err := ctl.db.Where("store_id = ? AND enabled = ? AND coupon_enabled = ?", storeID, true, true).First(&config).Error; err != nil || config.CouponAmount == nil {
		utils.Error(c, http.StatusNotFound, "该门店暂未开放领券")
		return
	}
	if ctl.isZhongcaokaMerchant(config.MerchantID) {
		utils.Error(c, http.StatusForbidden, "种草卡独立版不含商擎优惠券抵扣与核销")
		return
	}
	now := time.Now()
	var existing model.ReferralCoupon
	err = ctl.db.Where("store_id = ? AND owner_phone = ? AND channel_source = ? AND status = ?", storeID, phone, "experience_share", "unused").
		Where("valid_to IS NULL OR valid_to >= ?", now).Order("id desc").First(&existing).Error
	if err == nil {
		utils.Success(c, gin.H{"coupon": claimCouponView(existing), "already_claimed": true})
		return
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		utils.Error(c, http.StatusInternalServerError, "领券失败，请稍后重试")
		return
	}
	validDays := intOrZero(config.CouponValidDays)
	if validDays < 1 {
		validDays = 30
	}
	validTo := now.AddDate(0, 0, validDays)
	coupon := model.ReferralCoupon{
		MerchantID: config.MerchantID, StoreID: uint(storeID), CouponNo: newExperienceCouponNo(),
		OwnerPhone: phone, OwnerType: "experience_share", Title: stringOrEmpty(config.CouponTitle),
		Amount: *config.CouponAmount, Threshold: int64OrZero(config.CouponThreshold), Status: "unused",
		ChannelSource: "experience_share", ValidFrom: &now, ValidTo: &validTo, Remark: "种草卡领券",
	}
	if coupon.Title == "" {
		coupon.Title = "门店优惠券"
	}
	if err := ctl.db.Create(&coupon).Error; err != nil {
		utils.Error(c, http.StatusInternalServerError, "领券失败，请稍后重试")
		return
	}
	_ = ctl.db.Create(&model.ExperienceShareEvent{MerchantID: config.MerchantID, StoreID: uint(storeID), EventType: "coupon_claimed"}).Error
	utils.Success(c, gin.H{"coupon": claimCouponView(coupon), "already_claimed": false})
}

func claimCouponView(coupon model.ReferralCoupon) gin.H {
	return gin.H{"coupon_no": coupon.CouponNo, "title": coupon.Title, "amount": coupon.Amount, "threshold": coupon.Threshold, "status": coupon.Status, "valid_to": coupon.ValidTo}
}

func newExperienceCouponNo() string {
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		return "ZC" + strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return "ZC" + strings.ToUpper(hex.EncodeToString(buf))
}

// RedeemCoupon lets owner or staff redeem a claimed coupon by number.
// Configuration stays owner-only; redemption is daily store work.
func (ctl *ExperienceShareController) RedeemCoupon(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	if ctl.isZhongcaokaMerchant(merchantID) {
		utils.Error(c, http.StatusForbidden, "种草卡独立版不含商擎优惠券抵扣与核销")
		return
	}
	var req struct {
		CouponNo string `json:"coupon_no"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.CouponNo) == "" {
		utils.Error(c, http.StatusBadRequest, "请填写券码")
		return
	}
	now := time.Now()
	var coupon model.ReferralCoupon
	if err := ctl.db.Where("merchant_id = ? AND coupon_no = ? AND channel_source = ?", merchantID, strings.TrimSpace(req.CouponNo), "experience_share").First(&coupon).Error; err != nil {
		utils.Error(c, http.StatusNotFound, "券码不存在或不属于本店种草卡")
		return
	}
	if coupon.Status != "unused" {
		utils.Error(c, http.StatusBadRequest, "该券已核销、作废或失效，不能重复核销")
		return
	}
	if coupon.ValidTo != nil && coupon.ValidTo.Before(now) {
		utils.Error(c, http.StatusBadRequest, "该券已过期")
		return
	}
	result := ctl.db.Model(&model.ReferralCoupon{}).
		Where("id = ? AND merchant_id = ? AND status = ?", coupon.ID, merchantID, "unused").
		Updates(map[string]interface{}{"status": "used", "used_at": now})
	if result.Error != nil || result.RowsAffected != 1 {
		utils.Error(c, http.StatusBadRequest, "核销失败，请刷新后重试")
		return
	}
	_ = ctl.db.Create(&model.ExperienceShareEvent{MerchantID: merchantID, StoreID: coupon.StoreID, EventType: "coupon_redeemed"}).Error
	coupon.Status = "used"
	coupon.UsedAt = &now
	utils.Success(c, gin.H{"coupon": claimCouponView(coupon)})
}

// --- Private feedback channel + funnel (P0 batch 2) ---

var experienceFeedbackCategories = map[string]bool{
	"taste": true, "service": true, "hygiene": true, "wait": true, "price": true, "other": true,
}

// SubmitFeedback stores a private customer message for the store. It is
// only a communication channel: it does not intercept, replace or
// discourage public reviews, and no reward is tied to it.
func (ctl *ExperienceShareController) SubmitFeedback(c *gin.Context) {
	storeID, err := strconv.ParseUint(c.Param("storeId"), 10, 32)
	if err != nil || storeID == 0 {
		utils.Error(c, http.StatusBadRequest, "门店编号无效")
		return
	}
	var req struct {
		Category string `json:"category"`
		Content  string `json:"content"`
		Phone    string `json:"phone"`
		Source   string `json:"source"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, "反馈格式无效")
		return
	}
	req.Category = strings.TrimSpace(req.Category)
	req.Content = strings.TrimSpace(req.Content)
	req.Phone = strings.TrimSpace(req.Phone)
	if !experienceFeedbackCategories[req.Category] {
		utils.Error(c, http.StatusBadRequest, "请选择问题类型")
		return
	}
	if req.Content == "" || len([]rune(req.Content)) > 1000 {
		utils.Error(c, http.StatusBadRequest, "请填写反馈内容（1000 字内）")
		return
	}
	if req.Phone != "" && !mainlandPhonePattern.MatchString(req.Phone) {
		utils.Error(c, http.StatusBadRequest, "手机号需要是 11 位数字")
		return
	}
	source := req.Source
	switch source {
	case "", "table":
		source = "table"
	case "order", "external":
	default:
		utils.Error(c, http.StatusBadRequest, "反馈来源无效")
		return
	}
	var config model.ExperienceShareConfig
	if err := ctl.db.Where("store_id = ? AND enabled = ?", storeID, true).First(&config).Error; err != nil {
		utils.Error(c, http.StatusNotFound, "分享入口暂不可用")
		return
	}
	if _, access := ctl.zhongcaokaAccess(config.MerchantID); access == "expired" {
		utils.Error(c, http.StatusForbidden, "谢谢惠顾，祝您用餐愉快")
		return
	}
	feedback := model.ExperienceFeedback{
		MerchantID: config.MerchantID, StoreID: uint(storeID), Category: req.Category,
		Content: req.Content, Phone: req.Phone, Source: source, Status: "pending",
	}
	if err := ctl.db.Create(&feedback).Error; err != nil {
		utils.Error(c, http.StatusInternalServerError, "反馈提交失败，请稍后重试")
		return
	}
	eventType := "feedback_submitted"
	if source != "table" {
		eventType = source + "_" + eventType
	}
	_ = ctl.db.Create(&model.ExperienceShareEvent{MerchantID: config.MerchantID, StoreID: uint(storeID), EventType: eventType}).Error
	utils.Success(c, gin.H{"submitted": true, "id": feedback.ID})
}

// Feedbacks lists private feedback. Owner and staff may read (staff
// route is whitelisted read-only); only the owner updates status.
func (ctl *ExperienceShareController) Feedbacks(c *gin.Context) {
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	query := ctl.db.Model(&model.ExperienceFeedback{}).Where("merchant_id = ?", merchantID)
	if raw := c.Query("store_id"); raw != "" {
		id, err := strconv.ParseUint(raw, 10, 32)
		if err != nil || id == 0 {
			utils.Error(c, http.StatusBadRequest, "门店编号无效")
			return
		}
		query = query.Where("store_id = ?", uint(id))
	}
	if status := c.Query("status"); status != "" {
		if status != "pending" && status != "processing" && status != "resolved" {
			utils.Error(c, http.StatusBadRequest, "状态无效")
			return
		}
		query = query.Where("status = ?", status)
	}
	var pending int64
	_ = ctl.db.Model(&model.ExperienceFeedback{}).Where("merchant_id = ? AND status = ?", merchantID, "pending").Count(&pending).Error
	var items []model.ExperienceFeedback
	if err := query.Order("created_at desc, id desc").Limit(100).Find(&items).Error; err != nil {
		utils.Error(c, http.StatusInternalServerError, "反馈读取失败")
		return
	}
	if items == nil {
		items = []model.ExperienceFeedback{}
	}
	utils.Success(c, gin.H{"items": items, "pending_count": pending})
}

func (ctl *ExperienceShareController) UpdateFeedbackStatus(c *gin.Context) {
	if !requireExperienceOwner(c) {
		return
	}
	merchantID, ok := currentMerchantID(c)
	if !ok {
		utils.Error(c, http.StatusForbidden, "merchant context missing")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || id == 0 {
		utils.Error(c, http.StatusBadRequest, "反馈编号无效")
		return
	}
	var req struct {
		Status string `json:"status"`
		Note   string `json:"note"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || (req.Status != "pending" && req.Status != "processing" && req.Status != "resolved") {
		utils.Error(c, http.StatusBadRequest, "状态无效")
		return
	}
	if len([]rune(strings.TrimSpace(req.Note))) > 500 {
		utils.Error(c, http.StatusBadRequest, "处理备注不能超过 500 字")
		return
	}
	updates := map[string]interface{}{"status": req.Status}
	if note := strings.TrimSpace(req.Note); note != "" {
		updates["handler_note"] = note
	}
	if req.Status == "resolved" {
		now := time.Now()
		updates["handled_at"] = now
	} else {
		updates["handled_at"] = nil
	}
	result := ctl.db.Model(&model.ExperienceFeedback{}).
		Where("id = ? AND merchant_id = ?", uint(id), merchantID).Updates(updates)
	if result.Error != nil || result.RowsAffected != 1 {
		utils.Error(c, http.StatusNotFound, "反馈不存在")
		return
	}
	utils.Success(c, gin.H{"updated": true})
}

// Funnel stages in customer-journey order. Counts are recorded actions
// only; platform_clicked is a jump, never publication or a sale.
var experienceFunnelStages = []struct{ Key, Label string }{
	{"entry_viewed", "扫码打开"}, {"entry_clicked", "入口点击"},
	{"draft_prepared", "分享整理"}, {"platform_clicked", "平台跳转"},
	{"coupon_claimed", "领券登记"}, {"coupon_redeemed", "核销确认"},
	{"feedback_submitted", "私下反馈"},
}

func splitExperienceEventType(eventType string) (string, string) {
	if strings.HasPrefix(eventType, "order_") {
		return "order", strings.TrimPrefix(eventType, "order_")
	}
	if strings.HasPrefix(eventType, "external_") {
		return "external", strings.TrimPrefix(eventType, "external_")
	}
	return "table", eventType
}

func experienceFunnel(rows []struct {
	EventType string `json:"event_type"`
	Platform  string `json:"platform"`
	Count     int64  `json:"count"`
}) []gin.H {
	return experienceFunnelFor(rows, "")
}

func experienceFunnelBySource(rows []struct {
	EventType string `json:"event_type"`
	Platform  string `json:"platform"`
	Count     int64  `json:"count"`
}) gin.H {
	return gin.H{
		"table":    experienceFunnelFor(rows, "table"),
		"order":    experienceFunnelFor(rows, "order"),
		"external": experienceFunnelFor(rows, "external"),
	}
}

func experienceFunnelFor(rows []struct {
	EventType string `json:"event_type"`
	Platform  string `json:"platform"`
	Count     int64  `json:"count"`
}, source string) []gin.H {
	counts := map[string]int64{}
	for _, r := range rows {
		src, typ := splitExperienceEventType(r.EventType)
		if source != "" && src != source {
			continue
		}
		counts[typ] += r.Count
	}
	out := make([]gin.H, 0, len(experienceFunnelStages))
	var first, prev int64
	for i, stage := range experienceFunnelStages {
		count := counts[stage.Key]
		if i == 0 {
			first = count
		}
		ratePrev, rateFirst := 0.0, 0.0
		if prev > 0 {
			ratePrev = float64(count) / float64(prev) * 100
		}
		if first > 0 {
			rateFirst = float64(count) / float64(first) * 100
		}
		out = append(out, gin.H{"key": stage.Key, "label": stage.Label, "count": count,
			"rate_from_previous": ratePrev, "rate_from_entry": rateFirst})
		prev = count
	}
	return out
}
