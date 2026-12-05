package service

import (
	"strings"
	"time"

	"go-web-gin-health/internal/model"
)

// Repurchase loop summary (growth plan): segment -> targeted coupons ->
// redemption -> repeat orders, chained from existing records only.
// Every number is system-recorded; a repeat customer is a phone with a
// paid coupon order that also had an earlier valid paid order. No effect
// is estimated and no phone leaves this service.

type RepurchaseSegmentFunnel struct {
	Segment          string   `json:"segment"`
	SegmentName      string   `json:"segment_name"`
	CurrentCustomers int64    `json:"current_customers"`
	IssuedCount      int64    `json:"issued_count"`
	RedeemedCount    int64    `json:"redeemed_count"`
	RedemptionRate   *float64 `json:"redemption_rate"`
	RepeatCustomers  int64    `json:"repeat_customers"`
	OrderCount       int64    `json:"order_count"`
	OrderAmountCents int64    `json:"order_amount_cents"`
	DiscountCents    int64    `json:"discount_cents"`
	Source           string   `json:"source"`
}

type RepurchaseConclusionCard struct {
	Title   string   `json:"title"`
	Summary string   `json:"summary"`
	Actions []string `json:"actions"`
	Source  string   `json:"source"`
}

type RepurchaseLoop struct {
	MerchantID       uint                      `json:"merchant_id"`
	AsOfDate         string                    `json:"as_of_date"`
	Segments         []RepurchaseSegmentFunnel `json:"segments"`
	Channels         []CouponChannelStats      `json:"channels"`
	LatestPostmortem *model.CampaignPostmortem `json:"latest_postmortem"`
	ConclusionCard   RepurchaseConclusionCard  `json:"conclusion_card"`
	Definitions      map[string]string         `json:"definitions"`
	Source           string                    `json:"source"`
	Note             string                    `json:"note"`
}

func (s *MerchantService) RepurchaseLoop(merchantID uint) (*RepurchaseLoop, error) {
	if err := requireNotBasicFreeMerchant(s.db, merchantID); err != nil {
		return nil, err
	}
	overview, err := s.CustomerSegmentCouponOverview(merchantID)
	if err != nil {
		return nil, err
	}
	batches, err := s.customerSegmentCouponBatches(merchantID, 0)
	if err != nil {
		return nil, err
	}
	// Coupon -> segment and paid coupon orders, for repeat detection.
	var coupons []model.ReferralCoupon
	if err := s.db.Where("merchant_id = ? AND remark LIKE ?", merchantID, segmentCouponRemarkPrefix+"%").Find(&coupons).Error; err != nil {
		return nil, err
	}
	couponSegment := map[uint]string{}
	for _, coupon := range coupons {
		parts := strings.Split(strings.TrimPrefix(coupon.Remark, segmentCouponRemarkPrefix), ";segment:")
		if len(parts) == 2 {
			couponSegment[coupon.ID] = parts[1]
		}
	}
	repeatBySegment := map[string]map[string]bool{}
	if len(couponSegment) > 0 {
		ids := make([]uint, 0, len(couponSegment))
		for id := range couponSegment {
			ids = append(ids, id)
		}
		var orders []model.Order
		if err := s.db.Where("merchant_id = ? AND referral_coupon_id IN ? AND paid_at IS NOT NULL AND total_amount > 0 AND customer_phone <> ''", merchantID, ids).Find(&orders).Error; err != nil {
			return nil, err
		}
		for _, order := range orders {
			if order.CouponID == nil || order.PaidAt == nil {
				continue
			}
			var prior int64
			if err := s.db.Model(&model.Order{}).
				Where("merchant_id = ? AND customer_phone = ? AND paid_at IS NOT NULL AND total_amount > 0 AND paid_at < ?", merchantID, order.CustomerPhone, *order.PaidAt).
				Count(&prior).Error; err != nil {
				return nil, err
			}
			if prior == 0 {
				continue
			}
			segment := couponSegment[*order.CouponID]
			if repeatBySegment[segment] == nil {
				repeatBySegment[segment] = map[string]bool{}
			}
			repeatBySegment[segment][normalizePhone(order.CustomerPhone)] = true
		}
	}
	funnels := make([]RepurchaseSegmentFunnel, 0, len(customerSegmentDefinitions))
	var totalIssued, totalRedeemed, totalRepeat int64
	for _, def := range customerSegmentDefinitions {
		funnel := RepurchaseSegmentFunnel{Segment: def.key, SegmentName: def.name, Source: EvidenceSystemRecorded}
		for _, segment := range overview.Segments {
			if segment.Key == def.key {
				funnel.CurrentCustomers = segment.Count
			}
		}
		for _, batch := range batches {
			if batch.Segment != def.key {
				continue
			}
			funnel.IssuedCount += batch.IssuedCount
			funnel.RedeemedCount += batch.RedeemedCount
			funnel.OrderCount += batch.OrderCount
			funnel.OrderAmountCents += batch.OrderAmountCents
			funnel.DiscountCents += batch.DiscountCents
		}
		funnel.RepeatCustomers = int64(len(repeatBySegment[def.key]))
		if funnel.IssuedCount > 0 {
			rate := float64(funnel.RedeemedCount) / float64(funnel.IssuedCount)
			funnel.RedemptionRate = &rate
		}
		totalIssued += funnel.IssuedCount
		totalRedeemed += funnel.RedeemedCount
		totalRepeat += funnel.RepeatCustomers
		funnels = append(funnels, funnel)
	}
	channels, err := NewShareService(s.db).couponChannelStats(merchantID, nil, nil)
	if err != nil {
		return nil, err
	}
	var postmortem model.CampaignPostmortem
	var latest *model.CampaignPostmortem
	if err := s.db.Where("merchant_id = ?", merchantID).Order("generated_at DESC, id DESC").First(&postmortem).Error; err == nil {
		latest = &postmortem
	}
	card := RepurchaseConclusionCard{Title: "复购闭环", Source: EvidenceSystemRecorded,
		Actions: []string{"先看沉睡分层人数，再决定是否发定向券", "发券后看核销与复购订单，不看估算效果", "活动结束补一条复盘记录"}}
	if totalIssued == 0 {
		card.Summary = "尚未发过定向券，先从有人数的分层生成草稿。"
	} else {
		card.Summary = "定向券已发，核销与复购订单见分层漏斗；数字为系统记录，不代表活动带来的增量。"
	}
	_ = totalRedeemed
	_ = totalRepeat
	return &RepurchaseLoop{
		MerchantID: merchantID, AsOfDate: time.Now().In(beijingTimeZone).Format("2006-01-02"),
		Segments: funnels, Channels: channels, LatestPostmortem: latest, ConclusionCard: card,
		Definitions: map[string]string{
			"current_customers": "当前分层人数（沉睡优先于新客/常客）",
			"redemption_rate":   "已核销定向券/已发定向券；未发券时为空，不估算",
			"repeat_customers":  "用定向券下已付订单且此前已有有效已付订单的顾客数（按手机号去重）",
			"order_amount":      "用定向券的已付订单实收合计，平台内交易不等于门店全部营收",
		},
		Source: EvidenceSystemRecorded,
		Note:   "分层、发券、核销、复购与渠道数字均为系统记录；不自动发消息，不导出顾客数据，不承诺回店或收入。",
	}, nil
}
