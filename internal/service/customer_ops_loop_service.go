package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
)

// CustomerOpsLoop connects the existing customer, wake-up, coupon,
// campaign and suggestion records into one merchant-readable summary. It is
// deliberately an aggregation over existing tables: no customer export, no
// automatic message sending, and no new customer-level tracking table.
type CustomerOpsLoop struct {
	MerchantID  uint                    `json:"merchant_id"`
	AsOfDate    string                  `json:"as_of_date"`
	Segments    CustomerOpsSegments     `json:"segments"`
	Wake        CustomerOpsWakeSummary  `json:"wake"`
	Coupons     CustomerOpsCouponEffect `json:"coupons"`
	Campaign    CustomerOpsCampaign     `json:"campaign"`
	Suggestions CustomerOpsSuggestions  `json:"suggestions"`
	Source      string                  `json:"source"`
	Note        string                  `json:"note"`
}

type CustomerOpsSegments struct {
	Total   int64 `json:"total"`
	New     int64 `json:"new"`
	Regular int64 `json:"regular"`
	Light   int64 `json:"light"`
	Medium  int64 `json:"medium"`
	Deep    int64 `json:"deep"`
}

type CustomerOpsWakeRecord struct {
	ID              uint       `json:"id"`
	Tier            string     `json:"tier"`
	Title           string     `json:"title"`
	Status          string     `json:"status"`
	ContentSnapshot string     `json:"content_snapshot"`
	EffectNote      string     `json:"effect_note"`
	RelatedCouponID *uint      `json:"related_coupon_id"`
	ExecutedAt      *time.Time `json:"executed_at"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

type CustomerOpsWakeSummary struct {
	Pending   int64                   `json:"pending"`
	Confirmed int64                   `json:"confirmed"`
	Executed  int64                   `json:"executed"`
	Ignored   int64                   `json:"ignored"`
	Records   []CustomerOpsWakeRecord `json:"records"`
}

type CustomerOpsCouponEffect struct {
	Issued               int64    `json:"issued"`
	Unused               int64    `json:"unused"`
	Locked               int64    `json:"locked"`
	Used                 int64    `json:"used"`
	Expired              int64    `json:"expired"`
	Voided               int64    `json:"voided"`
	RedemptionRate       *float64 `json:"redemption_rate"`
	DiscountAmountCents  int64    `json:"discount_amount_cents"`
	UsedOrderAmountCents int64    `json:"used_order_amount_cents"`
}

type CustomerOpsCampaign struct {
	LatestTarget     *model.CampaignTarget     `json:"latest_target"`
	LatestPostmortem *model.CampaignPostmortem `json:"latest_postmortem"`
}

type CustomerOpsSuggestionResult struct {
	ID         uint       `json:"id"`
	Title      string     `json:"title"`
	Source     string     `json:"source"`
	Status     string     `json:"status"`
	EffectNote string     `json:"effect_note"`
	ExecutedAt *time.Time `json:"executed_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

type CustomerOpsSuggestions struct {
	Pending  int64                         `json:"pending"`
	Adopted  int64                         `json:"adopted"`
	Ignored  int64                         `json:"ignored"`
	Executed int64                         `json:"executed"`
	Results  []CustomerOpsSuggestionResult `json:"results"`
}

func wakeTierFromRecord(row model.AISuggestionExecution) string {
	for _, tier := range []string{"light", "medium", "deep"} {
		if row.Source == "customer_wake_"+tier {
			return tier
		}
	}
	switch {
	case strings.Contains(row.Title, "轻度沉睡"):
		return "light"
	case strings.Contains(row.Title, "中度沉睡"):
		return "medium"
	case strings.Contains(row.Title, "深度沉睡"):
		return "deep"
	default:
		return ""
	}
}

func isWakeRecord(row model.AISuggestionExecution) bool {
	if row.Source == model.SuggestionSourceAIChatTask || row.Source == model.SuggestionSourceManualTask {
		return false
	}
	return strings.HasPrefix(row.Source, "customer_wake_") || strings.HasPrefix(strings.TrimSpace(row.Title), "唤醒")
}

func (s *MerchantService) CustomerOpsLoop(merchantID uint) (*CustomerOpsLoop, error) {
	if err := requireNotBasicFreeMerchant(s.db, merchantID); err != nil {
		return nil, err
	}
	if s == nil || s.db == nil {
		return nil, errors.New("经营数据暂不可用")
	}
	if merchantID == 0 {
		return nil, errors.New("merchant id is required")
	}
	now := time.Now()
	result := &CustomerOpsLoop{
		MerchantID: merchantID,
		AsOfDate:   now.In(beijingTimeZone).Format("2006-01-02"),
		Source:     EvidenceSystemRecorded,
		Note:       "顾客分层、优惠券和活动实际值来自系统记录；唤醒草稿为模板生成，商家确认只记录处理结果，系统不会自动发送短信或微信。优惠券核销率=已使用/已发放，未发放时不计算。用券优惠金额与用券订单金额按实际用券订单统计（orders.referral_coupon_id 关联已使用券且订单已支付），不是发券来源订单。",
	}
	result.Wake.Records = []CustomerOpsWakeRecord{}
	result.Suggestions.Results = []CustomerOpsSuggestionResult{}

	var profiles []model.CustomerProfile
	if err := s.db.Where("merchant_id = ?", merchantID).Find(&profiles).Error; err != nil {
		return nil, err
	}
	for _, profile := range profiles {
		result.Segments.Total++
		switch dormantTierForPaidAt(profile.LastPaidAt, now) {
		case "light":
			result.Segments.Light++
		case "medium":
			result.Segments.Medium++
		case "deep":
			result.Segments.Deep++
		default:
			if profile.OrderCount >= 2 {
				result.Segments.Regular++
			} else {
				result.Segments.New++
			}
		}
	}

	var executions []model.AISuggestionExecution
	// Task-centre rows (ai_chat/task_manual) are merchant todos, not old
	// suggestion executions: exclude them from suggestion/wake statistics.
	if err := s.db.Where("merchant_id = ? AND source NOT IN ? AND (visibility = ? OR visibility = '' OR visibility IS NULL)", merchantID, []string{model.SuggestionSourceAIChatTask, model.SuggestionSourceManualTask}, model.SuggestionVisibilityMerchantVisible).Order("updated_at DESC, id DESC").Find(&executions).Error; err != nil {
		return nil, err
	}
	for _, row := range executions {
		switch row.Status {
		case model.SuggestionExecutionPending:
			result.Suggestions.Pending++
		case model.SuggestionExecutionAdopted:
			result.Suggestions.Adopted++
		case model.SuggestionExecutionIgnored, model.SuggestionExecutionRejected:
			result.Suggestions.Ignored++
		case model.SuggestionExecutionInProgress:
			result.Suggestions.Adopted++
		case model.SuggestionExecutionExecuted, model.SuggestionExecutionCompleted:
			result.Suggestions.Executed++
			if len(result.Suggestions.Results) < 5 {
				result.Suggestions.Results = append(result.Suggestions.Results, CustomerOpsSuggestionResult{
					ID: row.ID, Title: row.Title, Source: row.Source, Status: row.Status,
					EffectNote: row.EffectNote, ExecutedAt: row.ExecutedAt, UpdatedAt: row.UpdatedAt,
				})
			}
		}
		if !isWakeRecord(row) {
			continue
		}
		switch row.Status {
		case model.SuggestionExecutionPending:
			result.Wake.Pending++
		case model.SuggestionExecutionAdopted:
			result.Wake.Confirmed++
		case model.SuggestionExecutionExecuted:
			result.Wake.Confirmed++
			result.Wake.Executed++
		case model.SuggestionExecutionIgnored:
			result.Wake.Ignored++
		}
		if len(result.Wake.Records) < 10 {
			result.Wake.Records = append(result.Wake.Records, CustomerOpsWakeRecord{
				ID: row.ID, Tier: wakeTierFromRecord(row), Title: row.Title, Status: row.Status,
				ContentSnapshot: row.ContentSnapshot, EffectNote: row.EffectNote,
				RelatedCouponID: row.RelatedCouponID, ExecutedAt: row.ExecutedAt,
				CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
			})
		}
	}

	couponQuery := func() *gorm.DB {
		return s.db.Model(&model.ReferralCoupon{}).Where("merchant_id = ?", merchantID)
	}
	if err := couponQuery().Count(&result.Coupons.Issued).Error; err != nil {
		return nil, err
	}
	for status, target := range map[string]*int64{
		"unused": &result.Coupons.Unused, "locked": &result.Coupons.Locked, "used": &result.Coupons.Used,
		"expired": &result.Coupons.Expired, "voided": &result.Coupons.Voided,
	} {
		if err := couponQuery().Where("status = ?", status).Count(target).Error; err != nil {
			return nil, err
		}
	}
	if result.Coupons.Issued > 0 {
		rate := float64(result.Coupons.Used) * 100 / float64(result.Coupons.Issued)
		result.Coupons.RedemptionRate = &rate
	}
	// 用券金额按实际用券订单归因：orders.referral_coupon_id 指向被使用的
	// 券。referral_coupons.order_id 是发券来源订单（分享人原单），不是
	// 用券订单，不能拿它算用券订单金额。只统计已支付订单（有效交易
	// 口径）；手工核销、无订单关联的已用券不计入金额（仍计入已用张数）。
	var couponAmounts struct {
		DiscountAmountCents  int64 `gorm:"column:discount_amount_cents"`
		UsedOrderAmountCents int64 `gorm:"column:used_order_amount_cents"`
	}
	if err := s.db.Table("referral_coupons").
		Joins("JOIN orders ON orders.referral_coupon_id = referral_coupons.id").
		Where("referral_coupons.merchant_id = ? AND referral_coupons.status = ?", merchantID, "used").
		Where("orders.merchant_id = ? AND orders.order_type = ? AND "+ValidTradeAmountConditionFor("orders"), merchantID, "store_order").
		Select("COALESCE(SUM(referral_coupons.amount),0) AS discount_amount_cents, COALESCE(SUM(orders.total_amount),0) AS used_order_amount_cents").
		Scan(&couponAmounts).Error; err != nil {
		return nil, err
	}
	result.Coupons.DiscountAmountCents = couponAmounts.DiscountAmountCents
	result.Coupons.UsedOrderAmountCents = couponAmounts.UsedOrderAmountCents

	var target model.CampaignTarget
	if err := s.db.Where("merchant_id = ?", merchantID).Order("period_start DESC, id DESC").First(&target).Error; err == nil {
		result.Campaign.LatestTarget = &target
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	var postmortem model.CampaignPostmortem
	if err := s.db.Where("merchant_id = ?", merchantID).Order("period_start DESC, id DESC").First(&postmortem).Error; err == nil {
		result.Campaign.LatestPostmortem = &postmortem
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	return result, nil
}

// RecordCustomerWakeConfirmation records only the merchant's handling of a
// template wake-up draft. It never sends a message and never stores a
// customer phone number; the existing suggestion-execution table is reused.
func (s *MerchantService) RecordCustomerWakeConfirmation(merchantID uint, req dto.RecordCustomerWakeConfirmationRequest, actor AuditActor) (*model.AISuggestionExecution, error) {
	if err := requireNotBasicFreeMerchant(s.db, merchantID); err != nil {
		return nil, err
	}
	if s == nil || s.db == nil {
		return nil, errors.New("经营数据暂不可用")
	}
	if merchantID == 0 {
		return nil, errors.New("merchant id is required")
	}
	tierKey := strings.TrimSpace(req.Tier)
	action := strings.TrimSpace(req.Action)
	status := ""
	switch action {
	case "confirmed":
		status = model.SuggestionExecutionAdopted
	case "executed":
		status = model.SuggestionExecutionExecuted
	case "ignored":
		status = model.SuggestionExecutionIgnored
	default:
		return nil, errors.New("唤醒处理动作无效")
	}
	dormant, err := s.OpsDormantCustomers(merchantID)
	if err != nil {
		return nil, err
	}
	var tier *OpsDormantTier
	for i := range dormant.Tiers {
		if dormant.Tiers[i].Tier == tierKey {
			tier = &dormant.Tiers[i]
			break
		}
	}
	if tier == nil {
		return nil, errors.New("沉睡分层无效")
	}
	if tier.Count <= 0 {
		return nil, errors.New("该分层暂无沉睡顾客，无需记录唤醒")
	}
	if req.RelatedCouponID != nil {
		var coupon model.ReferralCoupon
		if err := s.db.Where("id = ? AND merchant_id = ?", *req.RelatedCouponID, merchantID).First(&coupon).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, errors.New("关联优惠券不存在或不属于本商家")
			}
			return nil, err
		}
	}
	now := time.Now()
	row := model.AISuggestionExecution{
		MerchantID: merchantID,
		Source:     "customer_wake_" + tierKey,
		Title:      fmt.Sprintf("唤醒%s顾客（%d 人）", tier.TierName, tier.Count),
		ContentSnapshot: fmt.Sprintf("%s，共 %d 人。模板草稿：%s（商家自行确认和发送，系统未自动发送短信或微信；权益由商家填写）",
			tier.TierName, tier.Count, tier.Draft),
		Status:          status,
		RelatedCouponID: req.RelatedCouponID,
		EffectNote:      strings.TrimSpace(req.Note),
		UpdatedBy:       actor.ID,
	}
	if status == model.SuggestionExecutionExecuted {
		row.ExecutedAt = &now
	}
	if err := s.db.Create(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}
