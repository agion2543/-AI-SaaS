package service

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"go-web-gin-health/internal/model"
)

// Customer segment coupons (growth plan): one-click draft per segment,
// merchant confirms before any coupon is issued. No messages are sent and
// no customer data is exported; phones only ever leave this service masked.
// Review numbers are system-recorded facts (issued / redeemed coupons and
// paid orders that spent them), never estimated effects.

const segmentCouponRemarkPrefix = "segment_coupon_batch:"

type CustomerSegmentCouponSegment struct {
	Key          string   `json:"key"`
	Name         string   `json:"name"`
	Definition   string   `json:"definition"`
	Count        int64    `json:"count"`
	SamplePhones []string `json:"sample_phones"`
}

type CustomerSegmentCouponBatchReview struct {
	BatchKey          string    `json:"batch_key"`
	Segment           string    `json:"segment"`
	SegmentName       string    `json:"segment_name"`
	Title             string    `json:"title"`
	IssuedCount       int64     `json:"issued_count"`
	UnusedCount       int64     `json:"unused_count"`
	LockedCount       int64     `json:"locked_count"`
	ChannelSource     string    `json:"channel_source"`
	RedeemedCount     int64     `json:"redeemed_count"`
	ExpiredCount      int64     `json:"expired_count"`
	VoidedCount       int64     `json:"voided_count"`
	OrderCount        int64     `json:"order_count"`
	OrderAmountCents  int64     `json:"order_amount_cents"`
	DiscountCents     int64     `json:"discount_cents"`
	ThresholdCents    int64     `json:"threshold_cents"`
	CouponAmountCents int64     `json:"coupon_amount_cents"`
	CreatedAt         time.Time `json:"created_at"`
	Source            string    `json:"source"`
}

type CustomerSegmentCouponOverview struct {
	MerchantID uint                               `json:"merchant_id"`
	AsOfDate   string                             `json:"as_of_date"`
	Segments   []CustomerSegmentCouponSegment     `json:"segments"`
	Batches    []CustomerSegmentCouponBatchReview `json:"batches"`
	Source     string                             `json:"source"`
	Note       string                             `json:"note"`
}

type CustomerSegmentCouponDraftRequest struct {
	Segment string `json:"segment"`
	StoreID uint   `json:"store_id"`
}

type CustomerSegmentCouponDraft struct {
	DraftID        string   `json:"draft_id"`
	Segment        string   `json:"segment"`
	SegmentName    string   `json:"segment_name"`
	Definition     string   `json:"definition"`
	RecipientCount int64    `json:"recipient_count"`
	SamplePhones   []string `json:"sample_phones"`
	StoreID        uint     `json:"store_id"`
	Title          string   `json:"title"`
	ThresholdCents int64    `json:"threshold_cents"`
	DiscountCents  int64    `json:"discount_cents"`
	ValidDays      int      `json:"valid_days"`
	Conclusion     string   `json:"conclusion"`
	Actions        []string `json:"actions"`
	Source         string   `json:"source"`
	Note           string   `json:"note"`
}

type CustomerSegmentCouponConfirmRequest struct {
	DraftID        string `json:"draft_id"`
	Segment        string `json:"segment"`
	StoreID        uint   `json:"store_id"`
	Title          string `json:"title"`
	ThresholdCents int64  `json:"threshold_cents"`
	DiscountCents  int64  `json:"discount_cents"`
	ValidDays      int    `json:"valid_days"`
}

type CustomerSegmentCouponConfirmResult struct {
	BatchKey      string                           `json:"batch_key"`
	Segment       string                           `json:"segment"`
	SegmentName   string                           `json:"segment_name"`
	IssuedCount   int64                            `json:"issued_count"`
	AlreadyIssued bool                             `json:"already_issued"`
	Review        CustomerSegmentCouponBatchReview `json:"review"`
	Source        string                           `json:"source"`
	Note          string                           `json:"note"`
}

var customerSegmentDefinitions = []struct {
	key, name, definition, title string
	threshold, discount          int64
	validDays                    int
}{
	{"new", "新客", "非沉睡且累计1单", "新客复购券", 3000, 500, 14},
	{"regular", "常客", "非沉睡且累计2单及以上", "常客回馈券", 5000, 800, 21},
	{"light", "轻度沉睡", "31–60天未到店", "老顾客回店券", 3000, 500, 14},
	{"medium", "中度沉睡", "61–90天未到店", "老顾客回店券", 3000, 800, 14},
	{"deep", "深度沉睡", "91天以上未到店", "老顾客回店券", 2000, 800, 21},
}

func customerSegmentDefinition(key string) (struct {
	key, name, definition, title string
	threshold, discount          int64
	validDays                    int
}, bool) {
	for _, item := range customerSegmentDefinitions {
		if item.key == key {
			return item, true
		}
	}
	return customerSegmentDefinitions[0], false
}

func customerSegmentKey(profile model.CustomerProfile, now time.Time) string {
	if tier := dormantTierForPaidAt(profile.LastPaidAt, now); tier != "" {
		return tier
	}
	if profile.OrderCount >= 2 {
		return "regular"
	}
	return "new"
}

func (s *MerchantService) segmentCouponProfiles(merchantID uint, segment string, storeID uint) ([]model.CustomerProfile, error) {
	if _, ok := customerSegmentDefinition(segment); segment != "" && !ok {
		return nil, errors.New("顾客分层不存在")
	}
	query := s.db.Where("merchant_id = ? AND customer_phone <> '' AND last_paid_at IS NOT NULL", merchantID)
	if storeID > 0 {
		var store model.Store
		if err := s.db.Where("id = ? AND merchant_id = ?", storeID, merchantID).First(&store).Error; err != nil {
			return nil, errors.New("门店不存在或不属于当前商家")
		}
		query = query.Where("last_store_id = ?", storeID)
	}
	var profiles []model.CustomerProfile
	if err := query.Order("last_paid_at DESC, id DESC").Find(&profiles).Error; err != nil {
		return nil, err
	}
	if segment == "" {
		return profiles, nil
	}
	now := time.Now()
	filtered := profiles[:0]
	for _, profile := range profiles {
		if customerSegmentKey(profile, now) == segment {
			filtered = append(filtered, profile)
		}
	}
	return filtered, nil
}

func (s *MerchantService) CustomerSegmentCouponOverview(merchantID uint) (*CustomerSegmentCouponOverview, error) {
	if err := requireNotBasicFreeMerchant(s.db, merchantID); err != nil {
		return nil, err
	}
	profiles, err := s.segmentCouponProfiles(merchantID, "", 0)
	if err != nil {
		return nil, err
	}
	now := time.Now().In(beijingTimeZone)
	segments := make([]CustomerSegmentCouponSegment, 0, len(customerSegmentDefinitions))
	for _, def := range customerSegmentDefinitions {
		segment := CustomerSegmentCouponSegment{Key: def.key, Name: def.name, Definition: def.definition, SamplePhones: []string{}}
		for _, profile := range profiles {
			if customerSegmentKey(profile, now) != def.key {
				continue
			}
			segment.Count++
			if len(segment.SamplePhones) < 5 {
				segment.SamplePhones = append(segment.SamplePhones, maskPhone(profile.CustomerPhone))
			}
		}
		segments = append(segments, segment)
	}
	batches, err := s.customerSegmentCouponBatches(merchantID, 10)
	if err != nil {
		return nil, err
	}
	return &CustomerSegmentCouponOverview{
		MerchantID: merchantID, AsOfDate: now.Format("2006-01-02"), Segments: segments, Batches: batches,
		Source: EvidenceSystemRecorded,
		Note:   "分层与复盘数字均为系统记录；手机号仅脱敏抽样，不导出顾客数据。发券不会自动发消息，顾客下单填手机号查券后可用。",
	}, nil
}

func (s *MerchantService) CustomerSegmentCouponDraft(merchantID uint, req CustomerSegmentCouponDraftRequest) (*CustomerSegmentCouponDraft, error) {
	if err := requireNotBasicFreeMerchant(s.db, merchantID); err != nil {
		return nil, err
	}
	segment := strings.TrimSpace(req.Segment)
	def, ok := customerSegmentDefinition(segment)
	if !ok {
		return nil, errors.New("请选择顾客分层")
	}
	profiles, err := s.segmentCouponProfiles(merchantID, segment, req.StoreID)
	if err != nil {
		return nil, err
	}
	samples := []string{}
	for _, profile := range profiles {
		if len(samples) >= 5 {
			break
		}
		samples = append(samples, maskPhone(profile.CustomerPhone))
	}
	conclusion := fmt.Sprintf("%s当前%d人，可先生成一轮定向券草稿，确认后再发券。", def.name, len(profiles))
	if len(profiles) == 0 {
		conclusion = fmt.Sprintf("%s当前0人，暂不建议发券；等该分层有人后再生成草稿。", def.name)
	}
	return &CustomerSegmentCouponDraft{
		DraftID: uuid.NewString(), Segment: segment, SegmentName: def.name, Definition: def.definition,
		RecipientCount: int64(len(profiles)), SamplePhones: samples, StoreID: req.StoreID,
		Title: def.title, ThresholdCents: def.threshold, DiscountCents: def.discount, ValidDays: def.validDays,
		Conclusion: conclusion,
		Actions:    []string{"核对分层人数与优惠门槛", "确认后发券（不自动发消息）", "在店内或自己的账号告知顾客查券", "到期前看核销与用券订单复盘"},
		Source:     EvidenceSystemRecorded,
		Note:       "草稿尚未发券；确认时按当时分层重新计算收券人。数字为系统记录，不承诺回店或收入。",
	}, nil
}

func (s *MerchantService) ConfirmCustomerSegmentCoupon(merchantID uint, req CustomerSegmentCouponConfirmRequest, actor AuditActor) (*CustomerSegmentCouponConfirmResult, error) {
	if err := requireNotBasicFreeMerchant(s.db, merchantID); err != nil {
		return nil, err
	}
	segment := strings.TrimSpace(req.Segment)
	def, ok := customerSegmentDefinition(segment)
	if !ok {
		return nil, errors.New("请选择顾客分层")
	}
	batchKey := strings.TrimSpace(req.DraftID)
	if batchKey == "" || len(batchKey) > 64 {
		return nil, errors.New("草稿已失效，请重新生成")
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = def.title
	}
	if len([]rune(title)) > 60 {
		return nil, errors.New("券名称不能超过60个字")
	}
	if req.DiscountCents <= 0 || req.DiscountCents > 100000 {
		return nil, errors.New("优惠金额需在0.01–1000元之间")
	}
	if req.ThresholdCents < 0 || req.ThresholdCents > 1000000 {
		return nil, errors.New("使用门槛需在0–10000元之间")
	}
	if req.ValidDays < 1 || req.ValidDays > 365 {
		return nil, errors.New("有效天数需在1–365天之间")
	}
	remark := segmentCouponRemarkPrefix + batchKey + ";segment:" + segment
	alreadyIssued := false
	var issued int64
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := requireNotBasicFreeMerchant(tx, merchantID); err != nil {
			return err
		}
		var existing int64
		if err := tx.Model(&model.ReferralCoupon{}).Where("merchant_id = ? AND remark = ?", merchantID, remark).Count(&existing).Error; err != nil {
			return err
		}
		if existing > 0 {
			alreadyIssued = true
			issued = existing
			return nil
		}
		svc := &MerchantService{db: tx}
		profiles, err := svc.segmentCouponProfiles(merchantID, segment, req.StoreID)
		if err != nil {
			return err
		}
		if len(profiles) == 0 {
			return errors.New("该分层当前没有可发券顾客")
		}
		var fallbackStore model.Store
		if err := tx.Where("merchant_id = ?", merchantID).Order("id ASC").First(&fallbackStore).Error; err != nil {
			return errors.New("请先创建门店再发券")
		}
		now := time.Now()
		validTo := now.AddDate(0, 0, req.ValidDays)
		coupons := make([]model.ReferralCoupon, 0, len(profiles))
		seen := map[string]bool{}
		for _, profile := range profiles {
			phone := normalizePhone(profile.CustomerPhone)
			if phone == "" || seen[phone] {
				continue
			}
			seen[phone] = true
			storeID := fallbackStore.ID
			if req.StoreID > 0 {
				storeID = req.StoreID
			} else if profile.LastStoreID != nil && *profile.LastStoreID > 0 {
				var store model.Store
				if err := tx.Where("id = ? AND merchant_id = ?", *profile.LastStoreID, merchantID).First(&store).Error; err == nil {
					storeID = store.ID
				}
			}
			coupons = append(coupons, model.ReferralCoupon{
				MerchantID: merchantID, StoreID: storeID, CouponNo: newCouponNo("SC"),
				OwnerPhone: phone, OwnerType: "segment_" + segment, Title: title,
				Amount: req.DiscountCents, Threshold: req.ThresholdCents, Status: "unused", ChannelSource: CouponChannelTargeted,
				ValidFrom: &now, ValidTo: &validTo, Remark: remark,
			})
		}
		if len(coupons) == 0 {
			return errors.New("该分层当前没有可发券顾客")
		}
		if err := tx.CreateInBatches(&coupons, 200).Error; err != nil {
			return err
		}
		issued = int64(len(coupons))
		return AppendAuditTx(tx, AuditEvent{
			Actor: actor,
			Input: AuditRecordInput{
				Action: "merchant_coupon_issue", TargetType: "referral_coupon", MerchantID: &merchantID,
				Detail: map[string]interface{}{
					"status_after": "unused", "amount_cents": req.DiscountCents,
					"threshold_cents": req.ThresholdCents, "count": issued, "owner_type": "segment_" + segment, "channel": CouponChannelTargeted,
				},
			},
		})
	})
	if err != nil {
		return nil, err
	}
	batches, err := s.customerSegmentCouponBatches(merchantID, 50)
	if err != nil {
		return nil, err
	}
	var review CustomerSegmentCouponBatchReview
	for _, batch := range batches {
		if batch.BatchKey == batchKey {
			review = batch
			break
		}
	}
	return &CustomerSegmentCouponConfirmResult{
		BatchKey: batchKey, Segment: segment, SegmentName: def.name, IssuedCount: issued,
		AlreadyIssued: alreadyIssued, Review: review, Source: EvidenceSystemRecorded,
		Note: "已发券到顾客手机号账户；系统不会自动发消息，顾客下单填手机号查券后可用。复盘数字为系统记录。",
	}, nil
}

func (s *MerchantService) customerSegmentCouponBatches(merchantID uint, limit int) ([]CustomerSegmentCouponBatchReview, error) {
	if err := NewShareService(s.db).expireMerchantCoupons(merchantID, time.Now()); err != nil {
		return nil, err
	}
	var coupons []model.ReferralCoupon
	if err := s.db.Where("merchant_id = ? AND remark LIKE ?", merchantID, segmentCouponRemarkPrefix+"%").
		Order("id DESC").Find(&coupons).Error; err != nil {
		return nil, err
	}
	byBatch := map[string]*CustomerSegmentCouponBatchReview{}
	order := []string{}
	couponBatch := map[uint]string{}
	for _, coupon := range coupons {
		rest := strings.TrimPrefix(coupon.Remark, segmentCouponRemarkPrefix)
		parts := strings.Split(rest, ";segment:")
		if len(parts) != 2 || parts[0] == "" {
			continue
		}
		batchKey, segment := parts[0], parts[1]
		couponBatch[coupon.ID] = batchKey
		batch, ok := byBatch[batchKey]
		if !ok {
			def, _ := customerSegmentDefinition(segment)
			batch = &CustomerSegmentCouponBatchReview{
				BatchKey: batchKey, Segment: segment, SegmentName: def.name, Title: coupon.Title,
				ThresholdCents: coupon.Threshold, CouponAmountCents: coupon.Amount,
				CreatedAt: coupon.CreatedAt, Source: EvidenceSystemRecorded, ChannelSource: CouponChannelTargeted,
			}
			byBatch[batchKey] = batch
			order = append(order, batchKey)
		}
		batch.IssuedCount++
		switch coupon.Status {
		case "unused":
			batch.UnusedCount++
		case "locked":
			batch.LockedCount++
		case "used":
			batch.RedeemedCount++
		case "expired":
			batch.ExpiredCount++
		case "voided":
			batch.VoidedCount++
		}
		if coupon.CreatedAt.Before(batch.CreatedAt) {
			batch.CreatedAt = coupon.CreatedAt
		}
	}
	if len(couponBatch) > 0 {
		ids := make([]uint, 0, len(couponBatch))
		for id := range couponBatch {
			ids = append(ids, id)
		}
		var orders []model.Order
		if err := s.db.Where("merchant_id = ? AND referral_coupon_id IN ? AND paid_at IS NOT NULL AND total_amount > 0", merchantID, ids).
			Find(&orders).Error; err != nil {
			return nil, err
		}
		for _, order := range orders {
			if order.CouponID == nil {
				continue
			}
			batch := byBatch[couponBatch[*order.CouponID]]
			if batch == nil {
				continue
			}
			batch.OrderCount++
			batch.OrderAmountCents += order.TotalAmount
			batch.DiscountCents += order.DiscountAmount
		}
	}
	batches := make([]CustomerSegmentCouponBatchReview, 0, len(order))
	for _, key := range order {
		batches = append(batches, *byBatch[key])
	}
	sort.SliceStable(batches, func(i, j int) bool { return batches[i].CreatedAt.After(batches[j].CreatedAt) })
	if limit > 0 && len(batches) > limit {
		batches = batches[:limit]
	}
	if batches == nil {
		batches = []CustomerSegmentCouponBatchReview{}
	}
	return batches, nil
}
