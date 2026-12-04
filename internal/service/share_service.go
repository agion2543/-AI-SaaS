package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"go-web-gin-health/internal/model"
)

type ShareService struct {
	db *gorm.DB
}

type ShareStats struct {
	TotalCampaigns     int64 `json:"total_campaigns"`
	ScanCount          int64 `json:"scan_count"`
	LeadCount          int64 `json:"lead_count"`
	ConversionCount    int64 `json:"conversion_count"`
	ConversionAmount   int64 `json:"conversion_amount"`
	RewardCouponCount  int64 `json:"reward_coupon_count"`
	UnusedCouponCount  int64 `json:"unused_coupon_count"`
	UsedCouponCount    int64 `json:"used_coupon_count"`
	ExpiredCouponCount int64 `json:"expired_coupon_count"`
	VoidedCouponCount  int64 `json:"voided_coupon_count"`
}

type ShareStatsParams struct {
	StartAt *time.Time
	EndAt   *time.Time
}

type CouponListParams struct {
	Phone    string
	Status   string
	StoreID  uint
	Keyword  string
	Page     int
	PageSize int
}

type CouponSourceOrder struct {
	ID            uint       `json:"id"`
	OrderNo       string     `json:"order_no"`
	CustomerPhone string     `json:"customer_phone"`
	Amount        int64      `json:"amount"`
	TotalAmount   int64      `json:"total_amount"`
	Status        string     `json:"status"`
	CreatedAt     time.Time  `json:"created_at"`
	PaidAt        *time.Time `json:"paid_at"`
}

type CouponListItem struct {
	model.ReferralCoupon
	SourceOrder *CouponSourceOrder `json:"source_order,omitempty"`
}

type CouponManageStats struct {
	Total   int64 `json:"total"`
	Unused  int64 `json:"unused"`
	Used    int64 `json:"used"`
	Expired int64 `json:"expired"`
	Voided  int64 `json:"voided"`
}

type ShareActivityConfigRequest struct {
	Enabled                 bool   `json:"enabled"`
	PosterTitle             string `json:"poster_title"`
	PosterCopy              string `json:"poster_copy"`
	FriendCouponAmount      int64  `json:"friend_coupon_amount"`
	FriendCouponThreshold   int64  `json:"friend_coupon_threshold"`
	ReferrerCouponAmount    int64  `json:"referrer_coupon_amount"`
	ReferrerCouponThreshold int64  `json:"referrer_coupon_threshold"`
	ValidDays               int    `json:"valid_days"`
}

func NewShareService(db *gorm.DB) *ShareService {
	return &ShareService{db: db}
}

func (s *ShareService) GetActivityConfig(merchantID uint) (*model.ShareActivityConfig, error) {
	if err := requireNotBasicFreeMerchant(s.db, merchantID); err != nil {
		return nil, err
	}
	var config model.ShareActivityConfig
	if err := s.db.Where("merchant_id = ?", merchantID).First(&config).Error; err == nil {
		return &config, nil
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	config = model.ShareActivityConfig{
		MerchantID:              merchantID,
		Enabled:                 false,
		PosterTitle:             "好友扫码领券",
		PosterCopy:              "分享给好友，好友扫码领券下单，你也可获得复购奖励。",
		FriendCouponAmount:      500,
		FriendCouponThreshold:   3000,
		ReferrerCouponAmount:    500,
		ReferrerCouponThreshold: 3000,
		ValidDays:               30,
		Status:                  "active",
	}
	if err := s.createActivityConfig(&config); err != nil {
		return nil, err
	}
	return &config, nil
}

// createActivityConfig inserts a default config. If a concurrent first-open
// already inserted the row for this merchant, the INSERT hits the unique key
// on merchant_id (MySQL 1062); the winner's row is re-read and returned
// instead of surfacing the duplicate-key error.
func (s *ShareService) createActivityConfig(config *model.ShareActivityConfig) error {
	if err := s.db.Create(config).Error; err != nil {
		if !isUniqueConstraintError(err) {
			return err
		}
		var existing model.ShareActivityConfig
		if err := s.db.Where("merchant_id = ?", config.MerchantID).First(&existing).Error; err != nil {
			return err
		}
		*config = existing
		return nil
	}
	return nil
}

func (s *ShareService) UpdateActivityConfig(merchantID uint, req ShareActivityConfigRequest) (*model.ShareActivityConfig, error) {
	if err := requireNotBasicFreeMerchant(s.db, merchantID); err != nil {
		return nil, err
	}
	config, err := s.GetActivityConfig(merchantID)
	if err != nil {
		return nil, err
	}
	if req.ValidDays <= 0 || req.ValidDays > 365 {
		return nil, errors.New("valid days must be between 1 and 365")
	}
	if req.FriendCouponAmount < 0 || req.ReferrerCouponAmount < 0 || req.FriendCouponThreshold < 0 || req.ReferrerCouponThreshold < 0 {
		return nil, errors.New("coupon amount and threshold cannot be negative")
	}
	updates := map[string]interface{}{
		"enabled":                   req.Enabled,
		"poster_title":              strings.TrimSpace(req.PosterTitle),
		"poster_copy":               strings.TrimSpace(req.PosterCopy),
		"friend_coupon_amount":      req.FriendCouponAmount,
		"friend_coupon_threshold":   req.FriendCouponThreshold,
		"referrer_coupon_amount":    req.ReferrerCouponAmount,
		"referrer_coupon_threshold": req.ReferrerCouponThreshold,
		"valid_days":                req.ValidDays,
		"status":                    "active",
	}
	if err := s.db.Model(config).Updates(updates).Error; err != nil {
		return nil, err
	}
	return s.GetActivityConfig(merchantID)
}

func (s *ShareService) AmplifyActivityOffer(merchantID uint) (*model.ShareActivityConfig, error) {
	if err := requireNotBasicFreeMerchant(s.db, merchantID); err != nil {
		return nil, err
	}
	config, err := s.GetActivityConfig(merchantID)
	if err != nil {
		return nil, err
	}
	nextFriend := increaseByPercent(config.FriendCouponAmount, 20)
	nextReferrer := increaseByPercent(config.ReferrerCouponAmount, 20)
	if nextFriend == config.FriendCouponAmount {
		nextFriend += 100
	}
	if nextReferrer == config.ReferrerCouponAmount {
		nextReferrer += 100
	}
	req := ShareActivityConfigRequest{
		Enabled:                 true,
		PosterTitle:             config.PosterTitle,
		PosterCopy:              config.PosterCopy,
		FriendCouponAmount:      minInt64(nextFriend, 5000),
		FriendCouponThreshold:   config.FriendCouponThreshold,
		ReferrerCouponAmount:    minInt64(nextReferrer, 5000),
		ReferrerCouponThreshold: config.ReferrerCouponThreshold,
		ValidDays:               config.ValidDays,
	}
	return s.UpdateActivityConfig(merchantID, req)
}

func (s *ShareService) OptimizeActivityPoster(merchantID uint) (*model.ShareActivityConfig, error) {
	if err := requireNotBasicFreeMerchant(s.db, merchantID); err != nil {
		return nil, err
	}
	config, err := s.GetActivityConfig(merchantID)
	if err != nil {
		return nil, err
	}
	title := strings.TrimSpace(config.PosterTitle)
	if title == "" {
		title = "好友扫码领券，分享人得复购奖励"
	}
	copy := fmt.Sprintf("把本店分享给好友，好友扫码可领 %s 优惠券，满 %s 可用；好友完成下单后，分享人也可获得 %s 复购奖励。适合发朋友圈、社群和店内桌贴，记得观察扫码、领券和核销数据。",
		formatShareFen(config.FriendCouponAmount),
		formatShareFen(config.FriendCouponThreshold),
		formatShareFen(config.ReferrerCouponAmount),
	)
	req := ShareActivityConfigRequest{
		Enabled:                 true,
		PosterTitle:             title,
		PosterCopy:              copy,
		FriendCouponAmount:      config.FriendCouponAmount,
		FriendCouponThreshold:   config.FriendCouponThreshold,
		ReferrerCouponAmount:    config.ReferrerCouponAmount,
		ReferrerCouponThreshold: config.ReferrerCouponThreshold,
		ValidDays:               config.ValidDays,
	}
	return s.UpdateActivityConfig(merchantID, req)
}

func (s *ShareService) DisableLowPerformanceCampaign(merchantID uint) (*model.ShareCampaign, error) {
	if err := requireNotBasicFreeMerchant(s.db, merchantID); err != nil {
		return nil, err
	}
	var campaign model.ShareCampaign
	err := s.db.Where("merchant_id = ? AND status = ? AND scan_count > 0 AND conversion_count = 0", merchantID, "active").
		Order("scan_count DESC, id DESC").
		First(&campaign).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("暂无需要停用的低效海报")
		}
		return nil, err
	}
	if err := s.db.Model(&campaign).Update("status", "inactive").Error; err != nil {
		return nil, err
	}
	campaign.Status = "inactive"
	return &campaign, nil
}

func (s *ShareService) EnsureCampaignForOrder(orderNo, accessToken string) (*model.ShareCampaign, error) {
	var order model.Order
	if err := s.db.Preload("Store").Preload("Merchant").Where("order_no = ? AND order_type = ?", orderNo, "store_order").First(&order).Error; err != nil {
		return nil, errors.New("订单不存在")
	}
	if !customerOrderAccessTokenMatches(&order, accessToken) {
		return nil, errors.New("订单不存在")
	}
	if order.MerchantID == nil || order.StoreID == nil {
		return nil, errors.New("订单缺少商家或门店信息")
	}
	if err := requireNotBasicFreeMerchant(s.db, *order.MerchantID); err != nil {
		return nil, err
	}

	config, err := s.GetActivityConfig(*order.MerchantID)
	if err != nil {
		return nil, err
	}
	if !config.Enabled || config.Status != "active" {
		return nil, errors.New("share activity is not enabled")
	}

	var campaign model.ShareCampaign
	if err := s.db.Where("order_id = ?", order.ID).First(&campaign).Error; err == nil {
		return &campaign, nil
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	storeName := "本地好店"
	if order.Store != nil && order.Store.Name != "" {
		storeName = order.Store.Name
	}
	campaign = model.ShareCampaign{
		MerchantID:    *order.MerchantID,
		StoreID:       *order.StoreID,
		OrderID:       &order.ID,
		ShareCode:     newShareCode(),
		CustomerPhone: order.CustomerPhone,
		PosterTitle:   fmt.Sprintf("%s 好友领券", storeName),
		PosterCopy:    fmt.Sprintf("我刚在 %s 下单，体验不错。扫码领取好友专属优惠，下次一起试试。", storeName),
		Status:        "active",
	}
	if title := strings.TrimSpace(config.PosterTitle); title != "" {
		campaign.PosterTitle = title
	}
	if copy := strings.TrimSpace(config.PosterCopy); copy != "" {
		campaign.PosterCopy = copy
	}
	if err := s.db.Create(&campaign).Error; err != nil {
		return nil, err
	}
	return &campaign, nil
}

func (s *ShareService) TrackScan(code string) (*model.ShareCampaign, error) {
	campaign, err := s.FindByCode(code)
	if err != nil {
		return nil, err
	}
	if err := requireNotBasicFreeMerchant(s.db, campaign.MerchantID); err != nil {
		return nil, err
	}
	now := time.Now()
	if err := s.db.Model(campaign).Updates(map[string]interface{}{
		"scan_count":      gorm.Expr("scan_count + ?", 1),
		"last_scanned_at": &now,
	}).Error; err != nil {
		return nil, err
	}
	campaign.ScanCount++
	campaign.LastScannedAt = &now
	return campaign, nil
}

func (s *ShareService) RecordConversion(code string, order *model.Order) {
	code = strings.TrimSpace(code)
	if code == "" || order == nil || order.ID == 0 {
		return
	}
	var campaign model.ShareCampaign
	if err := s.db.Where("share_code = ? AND status = ?", code, "active").First(&campaign).Error; err != nil {
		return
	}
	if order.MerchantID == nil || order.StoreID == nil || campaign.MerchantID != *order.MerchantID {
		return
	}
	if err := requireNotBasicFreeMerchant(s.db, campaign.MerchantID); err != nil {
		return
	}
	amount := order.TotalAmount
	if amount <= 0 {
		amount = order.Amount
	}
	_ = s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&campaign).Updates(map[string]interface{}{
			"conversion_count":  gorm.Expr("conversion_count + ?", 1),
			"conversion_amount": gorm.Expr("conversion_amount + ?", amount),
		}).Error; err != nil {
			return err
		}
		return NewShareService(tx).issueRewardCoupons(&campaign, order)
	})
}

func (s *ShareService) FindByCode(code string) (*model.ShareCampaign, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, errors.New("分享码不能为空")
	}
	var campaign model.ShareCampaign
	if err := s.db.Preload("Store").Preload("Merchant").Where("share_code = ? AND status = ?", code, "active").First(&campaign).Error; err != nil {
		return nil, errors.New("分享活动不存在或已失效")
	}
	return &campaign, nil
}

func (s *ShareService) StatsByMerchant(merchantID uint, params ShareStatsParams) (*ShareStats, []model.ShareCampaign, []model.ReferralCoupon, error) {
	if err := requireNotBasicFreeMerchant(s.db, merchantID); err != nil {
		return nil, nil, nil, err
	}
	var stats ShareStats
	var campaigns []model.ShareCampaign
	var coupons []model.ReferralCoupon
	query := s.db.Model(&model.ShareCampaign{}).Where("merchant_id = ?", merchantID)
	if params.StartAt != nil {
		query = query.Where("created_at >= ?", *params.StartAt)
	}
	if params.EndAt != nil {
		query = query.Where("created_at <= ?", *params.EndAt)
	}
	query.Count(&stats.TotalCampaigns)
	query.Select("COALESCE(SUM(scan_count),0)").Scan(&stats.ScanCount)
	query.Select("COALESCE(SUM(lead_count),0)").Scan(&stats.LeadCount)
	query.Select("COALESCE(SUM(conversion_count),0)").Scan(&stats.ConversionCount)
	query.Select("COALESCE(SUM(conversion_amount),0)").Scan(&stats.ConversionAmount)

	couponQuery := s.db.Model(&model.ReferralCoupon{}).Where("merchant_id = ?", merchantID)
	if params.StartAt != nil {
		couponQuery = couponQuery.Where("created_at >= ?", *params.StartAt)
	}
	if params.EndAt != nil {
		couponQuery = couponQuery.Where("created_at <= ?", *params.EndAt)
	}
	couponQuery.Count(&stats.RewardCouponCount)
	couponStatusQuery := func(status string) *gorm.DB {
		q := s.db.Model(&model.ReferralCoupon{}).Where("merchant_id = ? AND status = ?", merchantID, status)
		if params.StartAt != nil {
			q = q.Where("created_at >= ?", *params.StartAt)
		}
		if params.EndAt != nil {
			q = q.Where("created_at <= ?", *params.EndAt)
		}
		return q
	}
	couponStatusQuery("unused").Count(&stats.UnusedCouponCount)
	couponStatusQuery("used").Count(&stats.UsedCouponCount)
	couponStatusQuery("expired").Count(&stats.ExpiredCouponCount)
	couponStatusQuery("voided").Count(&stats.VoidedCouponCount)

	campaignQuery := s.db.Preload("Store").Where("merchant_id = ?", merchantID)
	if params.StartAt != nil {
		campaignQuery = campaignQuery.Where("created_at >= ?", *params.StartAt)
	}
	if params.EndAt != nil {
		campaignQuery = campaignQuery.Where("created_at <= ?", *params.EndAt)
	}
	if err := campaignQuery.Order("conversion_count desc, scan_count desc, id desc").Limit(50).Find(&campaigns).Error; err != nil {
		return nil, nil, nil, err
	}
	recentCouponQuery := s.db.Preload("Store").Where("merchant_id = ?", merchantID)
	if params.StartAt != nil {
		recentCouponQuery = recentCouponQuery.Where("created_at >= ?", *params.StartAt)
	}
	if params.EndAt != nil {
		recentCouponQuery = recentCouponQuery.Where("created_at <= ?", *params.EndAt)
	}
	if err := recentCouponQuery.Order("id desc").Limit(50).Find(&coupons).Error; err != nil {
		return nil, nil, nil, err
	}
	return &stats, campaigns, coupons, nil
}

func (s *ShareService) ListMerchantCoupons(merchantID uint, params CouponListParams) (*CouponManageStats, []CouponListItem, int64, error) {
	if err := requireNotBasicFreeMerchant(s.db, merchantID); err != nil {
		return nil, nil, 0, err
	}
	// Expire only this merchant's coupons: listing one merchant's coupons
	// must never write rows across the whole platform.
	if err := s.expireMerchantCoupons(merchantID, time.Now()); err != nil {
		return nil, nil, 0, err
	}

	stats := &CouponManageStats{}
	s.db.Model(&model.ReferralCoupon{}).Where("merchant_id = ?", merchantID).Count(&stats.Total)
	s.db.Model(&model.ReferralCoupon{}).Where("merchant_id = ? AND status = ?", merchantID, "unused").Count(&stats.Unused)
	s.db.Model(&model.ReferralCoupon{}).Where("merchant_id = ? AND status = ?", merchantID, "used").Count(&stats.Used)
	s.db.Model(&model.ReferralCoupon{}).Where("merchant_id = ? AND status = ?", merchantID, "expired").Count(&stats.Expired)
	s.db.Model(&model.ReferralCoupon{}).Where("merchant_id = ? AND status = ?", merchantID, "voided").Count(&stats.Voided)

	query := s.db.Preload("Store").Preload("ShareCampaign").
		Where("merchant_id = ?", merchantID).
		Model(&model.ReferralCoupon{})
	if phone := normalizePhone(params.Phone); phone != "" {
		query = query.Where("owner_phone LIKE ?", "%"+phone+"%")
	}
	if params.Status != "" {
		query = query.Where("status = ?", params.Status)
	}
	if params.StoreID > 0 {
		query = query.Where("store_id = ?", params.StoreID)
	}
	if keyword := strings.TrimSpace(params.Keyword); keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("coupon_no LIKE ? OR title LIKE ? OR remark LIKE ?", like, like, like)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, nil, 0, err
	}
	page := params.Page
	if page < 1 {
		page = 1
	}
	pageSize := params.PageSize
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	var coupons []model.ReferralCoupon
	if err := query.Order("id desc").Limit(pageSize).Offset((page - 1) * pageSize).Find(&coupons).Error; err != nil {
		return nil, nil, 0, err
	}

	orderIDs := make([]uint, 0, len(coupons))
	for _, coupon := range coupons {
		if coupon.OrderID != nil && *coupon.OrderID > 0 {
			orderIDs = append(orderIDs, *coupon.OrderID)
		}
	}
	orderMap := map[uint]CouponSourceOrder{}
	if len(orderIDs) > 0 {
		var orders []model.Order
		if err := s.db.Where("merchant_id = ? AND id IN ?", merchantID, orderIDs).Find(&orders).Error; err != nil {
			return nil, nil, 0, err
		}
		for _, order := range orders {
			orderMap[order.ID] = CouponSourceOrder{
				ID:            order.ID,
				OrderNo:       order.OrderNo,
				CustomerPhone: order.CustomerPhone,
				Amount:        order.Amount,
				TotalAmount:   order.TotalAmount,
				Status:        order.Status,
				CreatedAt:     order.CreatedAt,
				PaidAt:        order.PaidAt,
			}
		}
	}

	items := make([]CouponListItem, 0, len(coupons))
	for _, coupon := range coupons {
		item := CouponListItem{ReferralCoupon: coupon}
		if coupon.OrderID != nil {
			if order, ok := orderMap[*coupon.OrderID]; ok {
				item.SourceOrder = &order
			}
		}
		items = append(items, item)
	}
	return stats, items, total, nil
}

func (s *ShareService) RedeemMerchantCoupon(merchantID, couponID uint, remark string, audit ...AuditEvent) (*model.ReferralCoupon, error) {
	return s.updateCouponStatus(merchantID, couponID, "used", strings.TrimSpace(remark), audit...)
}

func (s *ShareService) VoidMerchantCoupon(merchantID, couponID uint, remark string, audit ...AuditEvent) (*model.ReferralCoupon, error) {
	return s.updateCouponStatus(merchantID, couponID, "voided", strings.TrimSpace(remark), audit...)
}

func (s *ShareService) ListUsableCoupons(storeID uint, phone string) ([]model.ReferralCoupon, error) {
	var store model.Store
	if err := s.db.Preload("Merchant").First(&store, storeID).Error; err == nil && store.Merchant.IsBasicFree() {
		return []model.ReferralCoupon{}, nil
	}
	phone = normalizePhone(phone)
	if phone == "" {
		return []model.ReferralCoupon{}, nil
	}
	now := time.Now()
	if err := s.expireStoreCoupons(storeID, now); err != nil {
		return nil, err
	}
	// Lookup explains usable and unusable coupons for the
	// phone the customer entered, but never creates a customer record.
	var coupons []model.ReferralCoupon
	err := s.db.Where("store_id = ? AND owner_phone = ?", storeID, phone).
		Order("CASE WHEN status = 'unused' THEN 0 ELSE 1 END, amount desc, id desc").
		Limit(50).
		Find(&coupons).Error
	return coupons, err
}

func (s *ShareService) ValidateCouponForOrder(storeID uint, phone, couponNo string, amount int64) (*model.ReferralCoupon, int64, error) {
	couponNo = strings.TrimSpace(couponNo)
	phone = normalizePhone(phone)
	if couponNo == "" {
		return nil, 0, nil
	}
	if phone == "" {
		return nil, 0, errors.New("使用奖励券需要填写手机号")
	}
	var store model.Store
	if err := s.db.Preload("Merchant").First(&store, storeID).Error; err == nil && store.Merchant.IsBasicFree() {
		return nil, 0, errors.New("该门店当前不支持奖励券")
	}
	now := time.Now()
	var coupon model.ReferralCoupon
	if err := s.db.Where("coupon_no = ? AND store_id = ? AND owner_phone = ?", couponNo, storeID, phone).First(&coupon).Error; err != nil {
		return nil, 0, errors.New("奖励券不存在或不属于当前手机号")
	}
	if coupon.Status != "unused" {
		return nil, 0, errors.New("奖励券已使用或已失效")
	}
	if coupon.ValidFrom != nil && coupon.ValidFrom.After(now) {
		return nil, 0, errors.New("奖励券尚未生效")
	}
	if coupon.ValidTo != nil && coupon.ValidTo.Before(now) {
		_ = s.db.Model(&model.ReferralCoupon{}).
			Where("id = ? AND merchant_id = ? AND status = ?", coupon.ID, coupon.MerchantID, "unused").
			Update("status", "expired").Error
		return nil, 0, errors.New("奖励券已过期")
	}
	if amount < coupon.Threshold {
		return nil, 0, fmt.Errorf("订单满 %s 元才可使用该券", formatFen(coupon.Threshold))
	}
	discount := coupon.Amount
	if discount > amount {
		discount = amount
	}
	return &coupon, discount, nil
}

// ConsumeCouponForOrder atomically flips the order's coupon to used and
// writes a merchant_coupon_consume audit row in the caller's transaction.
// A coupon already used or voided (for example the same coupon carried by
// two unpaid orders, or voided after ordering) is a hard error so the
// payment confirmation rolls back instead of silently double-spending the
// discount. A coupon that merely expired after the order locked it is
// still consumed: it was valid when the order was placed.
func (s *ShareService) ConsumeCouponForOrder(order *model.Order) error {
	if order == nil || order.CouponID == nil {
		return nil
	}
	now := time.Now()
	result := s.db.Model(&model.ReferralCoupon{}).
		Where("id = ? AND status IN ?", *order.CouponID, []string{"unused", "expired"}).
		Updates(map[string]interface{}{
			"status":  "used",
			"used_at": &now,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		var coupon model.ReferralCoupon
		if err := s.db.First(&coupon, *order.CouponID).Error; err != nil {
			return errors.New("订单使用的奖励券不存在，无法确认收款，请联系顾客核对")
		}
		switch coupon.Status {
		case "used":
			return errors.New("该奖励券已被核销，不能重复使用，无法确认收款，请联系顾客核对")
		case "voided":
			return errors.New("该奖励券已被作废，无法确认收款，请联系顾客核对")
		default:
			return errors.New("该奖励券当前不可用，无法确认收款，请联系顾客核对")
		}
	}
	var coupon model.ReferralCoupon
	if err := s.db.First(&coupon, *order.CouponID).Error; err != nil {
		return err
	}
	merchantID := coupon.MerchantID
	return AppendAuditTx(s.db, AuditEvent{
		Actor: AuditActor{Type: "system"},
		Input: AuditRecordInput{
			Action:     "merchant_coupon_consume",
			TargetType: "referral_coupon",
			TargetID:   coupon.ID,
			MerchantID: &merchantID,
			Detail: map[string]interface{}{
				"status_after": "used",
				"amount_cents": coupon.Amount,
				"order_id":     order.ID,
			},
		},
	})
}

// couponStatusHumanError explains, in merchant-facing words, why a coupon
// in its current status cannot be redeemed or voided again.
func couponStatusHumanError(status string) error {
	switch status {
	case "used":
		return errors.New("该奖励券已核销，不能重复操作")
	case "voided":
		return errors.New("该奖励券已作废，不能再操作")
	case "expired":
		return errors.New("该奖励券已过期，不能再操作")
	default:
		return errors.New("只有未使用且未过期的奖励券可以操作")
	}
}

func (s *ShareService) updateCouponStatus(merchantID, couponID uint, targetStatus, remark string, audit ...AuditEvent) (*model.ReferralCoupon, error) {
	if err := requireNotBasicFreeMerchant(s.db, merchantID); err != nil {
		return nil, err
	}
	if err := s.expireMerchantCoupons(merchantID, time.Now()); err != nil {
		return nil, err
	}
	var coupon model.ReferralCoupon
	// The status flip is a conditional update inside one transaction with
	// its audit row: a concurrent redeem/void can win only once, and the
	// loser gets a human-readable error instead of a duplicate record.
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("id = ? AND merchant_id = ?", couponID, merchantID).First(&coupon).Error; err != nil {
			return errors.New("奖励券不存在或不属于当前商家")
		}
		if coupon.Status != "unused" {
			return couponStatusHumanError(coupon.Status)
		}
		now := time.Now()
		updates := map[string]interface{}{
			"status": targetStatus,
		}
		if targetStatus == "used" {
			updates["used_at"] = &now
		}
		if remark != "" {
			merged := remark
			if coupon.Remark != "" {
				merged = coupon.Remark + "；" + remark
			}
			updates["remark"] = merged
		}
		result := tx.Model(&model.ReferralCoupon{}).
			Where("id = ? AND merchant_id = ? AND status = ?", couponID, merchantID, "unused").
			Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			var current model.ReferralCoupon
			if err := tx.Where("id = ? AND merchant_id = ?", couponID, merchantID).First(&current).Error; err != nil {
				return errors.New("奖励券不存在或不属于当前商家")
			}
			return couponStatusHumanError(current.Status)
		}
		action := "merchant_coupon_redeem"
		if targetStatus == "voided" {
			action = "merchant_coupon_void"
		}
		event := AuditEvent{Actor: AuditActor{Type: "merchant_admin"}}
		if len(audit) > 0 {
			event = audit[0]
		}
		event.Input.Action = action
		event.Input.TargetType = "referral_coupon"
		event.Input.TargetID = coupon.ID
		event.Input.MerchantID = &merchantID
		event.Input.Detail = map[string]interface{}{
			"status_before": "unused",
			"status_after":  targetStatus,
			"amount_cents":  coupon.Amount,
		}
		return AppendAuditTx(tx, event)
	})
	if err != nil {
		return nil, err
	}
	if err := s.db.Preload("Store").Preload("ShareCampaign").First(&coupon, coupon.ID).Error; err != nil {
		return nil, err
	}
	return &coupon, nil
}

// expireMerchantCoupons flips one merchant's past-validity unused coupons
// to expired. Expiry writes are always scoped to the merchant (or store)
// being served; there is deliberately no platform-wide variant, so one
// merchant's list view cannot write every other merchant's rows.
func (s *ShareService) expireMerchantCoupons(merchantID uint, now time.Time) error {
	return s.db.Model(&model.ReferralCoupon{}).
		Where("merchant_id = ? AND status = ? AND valid_to IS NOT NULL AND valid_to < ?", merchantID, "unused", now).
		Update("status", "expired").Error
}

// expireStoreCoupons is the store-scoped twin for customer-facing coupon
// lookups, which know the store but not a merchant session.
func (s *ShareService) expireStoreCoupons(storeID uint, now time.Time) error {
	return s.db.Model(&model.ReferralCoupon{}).
		Where("store_id = ? AND status = ? AND valid_to IS NOT NULL AND valid_to < ?", storeID, "unused", now).
		Update("status", "expired").Error
}

func (s *ShareService) issueRewardCoupons(campaign *model.ShareCampaign, order *model.Order) error {
	if campaign == nil || order == nil || order.MerchantID == nil || order.StoreID == nil {
		return nil
	}
	var existing int64
	if err := s.db.Model(&model.ReferralCoupon{}).
		Where("order_id = ? AND share_campaign_id = ?", order.ID, campaign.ID).
		Count(&existing).Error; err != nil {
		return err
	}
	if existing > 0 {
		return nil
	}

	config, err := s.GetActivityConfig(campaign.MerchantID)
	if err != nil {
		return err
	}
	if !config.Enabled || config.Status != "active" {
		return nil
	}
	validDays := config.ValidDays
	if validDays <= 0 {
		validDays = 30
	}

	now := time.Now()
	validTo := now.AddDate(0, 0, validDays)
	coupons := make([]model.ReferralCoupon, 0, 2)
	if order.CustomerPhone != "" {
		coupons = append(coupons, model.ReferralCoupon{
			MerchantID:      *order.MerchantID,
			StoreID:         *order.StoreID,
			ShareCampaignID: &campaign.ID,
			OrderID:         &order.ID,
			CouponNo:        newCouponNo("NC"),
			OwnerPhone:      order.CustomerPhone,
			OwnerType:       "new_customer",
			Title:           "好友新客下次到店券",
			Amount:          config.FriendCouponAmount,
			Threshold:       config.FriendCouponThreshold,
			Status:          "unused",
			ValidFrom:       &now,
			ValidTo:         &validTo,
			Remark:          "好友扫码下单后自动发放",
		})
	}
	if campaign.CustomerPhone != "" {
		coupons = append(coupons, model.ReferralCoupon{
			MerchantID:      *order.MerchantID,
			StoreID:         *order.StoreID,
			ShareCampaignID: &campaign.ID,
			OrderID:         &order.ID,
			CouponNo:        newCouponNo("RF"),
			OwnerPhone:      campaign.CustomerPhone,
			OwnerType:       "referrer",
			Title:           "分享奖励复购券",
			Amount:          config.ReferrerCouponAmount,
			Threshold:       config.ReferrerCouponThreshold,
			Status:          "unused",
			ValidFrom:       &now,
			ValidTo:         &validTo,
			Remark:          "好友完成支付后奖励给分享人",
		})
	}
	if len(coupons) == 0 {
		return nil
	}
	if err := s.db.Create(&coupons).Error; err != nil {
		return err
	}
	for _, coupon := range coupons {
		merchantID := coupon.MerchantID
		if err := AppendAuditTx(s.db, AuditEvent{
			Actor: AuditActor{Type: "system"},
			Input: AuditRecordInput{
				Action:     "merchant_coupon_issue",
				TargetType: "referral_coupon",
				TargetID:   coupon.ID,
				MerchantID: &merchantID,
				Detail: map[string]interface{}{
					"status_after": "unused",
					"amount_cents": coupon.Amount,
					"count":        1,
					"owner_type":   coupon.OwnerType,
					"order_id":     order.ID,
				},
			},
		}); err != nil {
			return err
		}
	}
	return s.db.Model(campaign).Update("lead_count", gorm.Expr("lead_count + ?", len(coupons))).Error
}

func newShareCode() string {
	raw := strings.ReplaceAll(uuid.NewString(), "-", "")
	if len(raw) > 12 {
		return raw[:12]
	}
	return raw
}

func newCouponNo(prefix string) string {
	raw := strings.ReplaceAll(uuid.NewString(), "-", "")
	if len(raw) > 16 {
		raw = raw[:16]
	}
	return fmt.Sprintf("%s%s", prefix, strings.ToUpper(raw))
}

func increaseByPercent(value int64, percent int64) int64 {
	if value <= 0 {
		return 100
	}
	return value + value*percent/100
}

func minInt64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

func formatShareFen(value int64) string {
	return fmt.Sprintf("%.2f 元", float64(value)/100)
}
