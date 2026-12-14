package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go-web-gin-health/internal/model"
)

// AI 运营活动方案（增长版）：商家自助运营的轻量闭环。
//
// 口径红线：
// - 事实只来自本店系统记录聚合（近30天有效订单、复购/沉睡人数、
//   滞销商品、已有优惠券与活动），不含顾客手机号，不编造同城案例、
//   曝光、热度或同商圈均值；
// - 打法库是方法模板，非真实商家案例，不写虚构结果数字；
// - 结构化方案由规则模板生成；模型只在商家点击生成时尝试补充解释，
//   走既有门禁与用量记录，无模型时模板兜底并明确标注；
// - 只生成草稿：不自动发券、不自动发消息、不自动改价、不承诺获客，
//   商家确认后才填入活动表单创建。

const EvidenceMethodTemplate = "方法模板，非真实商家案例"

type OpsCampaignPlaybook struct {
	Key      string   `json:"key"`
	Title    string   `json:"title"`
	Suitable string   `json:"suitable"`
	Method   []string `json:"method"`
	Source   string   `json:"source"`
}

type OpsCampaignFacts struct {
	WindowDays        int      `json:"window_days"`
	OrderCount        int64    `json:"order_count"`
	TradeAmountCents  int64    `json:"trade_amount_cents"`
	AverageOrderCents int64    `json:"average_order_cents"`
	RepeatCustomers   int64    `json:"repeat_customers"`
	DormantCustomers  int64    `json:"dormant_customers"`
	SlowProductCount  int64    `json:"slow_product_count"`
	SlowProductNames  []string `json:"slow_product_names"`
	UnusedCoupons     int64    `json:"unused_coupons"`
	UsedCoupons       int64    `json:"used_coupons"`
	ActivePromotions  int64    `json:"active_promotions"`
	Source            string   `json:"source"`
}

type OpsCampaignCouponSuggestion struct {
	Title          string `json:"title"`
	ThresholdCents int64  `json:"threshold_cents"`
	DiscountCents  int64  `json:"discount_cents"`
	ValidDays      int    `json:"valid_days"`
	Note           string `json:"note"`
}

type OpsCampaignPosterCopy struct {
	Headline    string `json:"headline"`
	Subheadline string `json:"subheadline"`
	CTA         string `json:"cta"`
}

type OpsCampaignPlan struct {
	MerchantID       uint                        `json:"merchant_id"`
	AsOfDate         string                      `json:"as_of_date"`
	Facts            OpsCampaignFacts            `json:"facts"`
	Playbooks        []OpsCampaignPlaybook       `json:"playbooks"`
	SelectedPlaybook OpsCampaignPlaybook         `json:"selected_playbook"`
	Goal             string                      `json:"goal"`
	Mechanic         string                      `json:"mechanic"`
	CouponSuggestion OpsCampaignCouponSuggestion `json:"coupon_suggestion"`
	PosterCopy       OpsCampaignPosterCopy       `json:"poster_copy"`
	Checklist        []string                    `json:"checklist"`
	ReviewMetrics    []string                    `json:"review_metrics"`
	Explanation      OpsAnomalyExplanation       `json:"explanation"`
	Source           string                      `json:"source"`
	AnalysisSource   string                      `json:"analysis_source"`
	Note             string                      `json:"note"`
}

func opsCampaignPlaybooks() []OpsCampaignPlaybook {
	return []OpsCampaignPlaybook{
		{Key: "opening", Title: "开业/上新尝鲜", Suitable: "新店、新品或菜单刚调整，想让到店顾客先试一次", Method: []string{"选1件招牌或新品做主推，不堆满整张海报", "给低门槛尝鲜权益，规则写清适用门店与期限", "桌码和海报放同一入口，活动后看用券订单与复购"}, Source: EvidenceMethodTemplate},
		{Key: "off_peak", Title: "淡时引流", Suitable: "午后、晚市前等订单较少的时段", Method: []string{"只在淡时时段给权益，避免高峰期无谓让利", "用套餐或加菜组合承接，不单拼低价", "按时段对比活动前后订单，不把同期变化说成因果"}, Source: EvidenceMethodTemplate},
		{Key: "dormant_wake", Title: "沉睡顾客唤醒", Suitable: "已有31天以上未到店的老顾客积累", Method: []string{"先联系轻度沉睡顾客，文案由商家自行发送", "权益低门槛、期限明确，不绑评价、不承诺效果", "记录已联系与回店订单，下一轮再调整权益"}, Source: EvidenceMethodTemplate},
		{Key: "add_on_combo", Title: "加菜组合", Suitable: "有滞销商品或客单有提升空间", Method: []string{"把滞销商品与热销商品组成可选加菜，不强制搭售", "满额权益引导加一件，价格由商家确认", "看组合商品销量与客单变化，仍无起色再下架"}, Source: EvidenceMethodTemplate},
	}
}

func roundUpTo(value, step int64) int64 {
	if value <= 0 {
		return step
	}
	return ((value + step - 1) / step) * step
}

// OpsCampaignPlan builds one self-service campaign draft from the
// merchant's own aggregates plus a method playbook. It never writes a
// promotion or coupon; the merchant confirms in the promotion form.
func (s *MerchantService) OpsCampaignPlan(ctx context.Context, merchantID uint, playbookKey string) (*OpsCampaignPlan, error) {
	if key := strings.TrimSpace(playbookKey); key != "" {
		valid := false
		for _, item := range opsCampaignPlaybooks() {
			if item.Key == key {
				valid = true
			}
		}
		if !valid {
			return nil, invalidAIRequest("invalid playbook_key")
		}
	}
	if err := requireNotBasicFreeMerchant(s.db, merchantID); err != nil {
		return nil, err
	}
	if s == nil || s.db == nil {
		return nil, errors.New("经营数据暂不可用")
	}
	if merchantID == 0 {
		return nil, errors.New("merchant id is required")
	}
	now := time.Now().In(beijingTimeZone)
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, beijingTimeZone)
	windowStart := todayStart.AddDate(0, 0, -29)
	windowEnd := todayStart.AddDate(0, 0, 1)

	facts := OpsCampaignFacts{WindowDays: 30, SlowProductNames: []string{}, Source: EvidenceSystemRecorded}
	orderBase := func() (int64, int64, error) {
		var count, amount int64
		base := s.db.Model(&model.Order{}).
			Where("merchant_id = ? AND order_type = ? AND "+ValidTradeAmountCondition, merchantID, "store_order").
			Where("paid_at >= ? AND paid_at < ?", windowStart, windowEnd)
		if err := base.Count(&count).Error; err != nil {
			return 0, 0, err
		}
		if err := base.Select("COALESCE(SUM(total_amount),0)").Scan(&amount).Error; err != nil {
			return 0, 0, err
		}
		return count, amount, nil
	}
	var err error
	facts.OrderCount, facts.TradeAmountCents, err = orderBase()
	if err != nil {
		return nil, err
	}
	if facts.OrderCount > 0 {
		facts.AverageOrderCents = facts.TradeAmountCents / facts.OrderCount
	}
	if err := s.db.Model(&model.CustomerProfile{}).
		Where("merchant_id = ? AND order_count >= 2 AND last_paid_at >= ? AND last_paid_at < ?", merchantID, windowStart, windowEnd).
		Count(&facts.RepeatCustomers).Error; err != nil {
		return nil, err
	}
	dormant, err := s.OpsDormantCustomers(merchantID)
	if err != nil {
		return nil, err
	}
	for _, tier := range dormant.Tiers {
		facts.DormantCustomers += tier.Count
	}
	health, err := s.OpsProductHealth(merchantID, 30)
	if err != nil {
		return nil, err
	}
	for _, row := range health.Rows {
		if row.Status == "slow" || row.Status == "unsold" {
			facts.SlowProductCount++
			if len(facts.SlowProductNames) < 3 {
				facts.SlowProductNames = append(facts.SlowProductNames, row.ProductName)
			}
		}
	}
	for _, status := range []string{"unused", "used"} {
		var count int64
		if err := s.db.Model(&model.ReferralCoupon{}).
			Where("merchant_id = ? AND status = ?", merchantID, status).Count(&count).Error; err != nil {
			return nil, err
		}
		if status == "unused" {
			facts.UnusedCoupons = count
		} else {
			facts.UsedCoupons = count
		}
	}
	if err := s.db.Model(&model.Promotion{}).
		Where("merchant_id = ? AND status = ?", merchantID, "published").
		Count(&facts.ActivePromotions).Error; err != nil {
		return nil, err
	}

	playbooks := opsCampaignPlaybooks()
	selected := playbooks[0]
	switch {
	case facts.DormantCustomers > 0:
		selected = playbooks[2]
	case facts.SlowProductCount > 0:
		selected = playbooks[3]
	case facts.OrderCount >= 30:
		selected = playbooks[1]
	}
	if key := strings.TrimSpace(playbookKey); key != "" {
		found := false
		for _, item := range playbooks {
			if item.Key == key {
				selected, found = item, true
			}
		}
		if !found {
			return nil, errors.New("运营打法不存在")
		}
	}

	threshold := roundUpTo(facts.AverageOrderCents*12/10, 500)
	if threshold < 3000 {
		threshold = 3000
	}
	if threshold > 20000 {
		threshold = 20000
	}
	discount := roundUpTo(threshold*15/100, 100)
	if discount < 500 {
		discount = 500
	}
	if discount > 3000 {
		discount = 3000
	}
	if selected.Key == "dormant_wake" && threshold > 5000 {
		threshold = 5000
	}

	goalByKey := map[string]string{
		"opening":      "让到店顾客完成一次尝鲜下单，并留下可复购的顾客记录",
		"off_peak":     "把淡时订单做起来，同时控制高峰期让利",
		"dormant_wake": "联系轻度沉睡顾客，争取一次回店下单",
		"add_on_combo": "用加菜组合带动滞销商品，并观察客单变化",
	}
	mechanicByKey := map[string]string{
		"opening":      "主推1件商品，满额可用尝鲜权益；海报、桌码、优惠券入口保持一致",
		"off_peak":     "淡时时段满额权益，搭配套餐或加菜；活动规则写明适用时段",
		"dormant_wake": "商家自行联系老顾客并告知低门槛权益；不自动发消息，不绑评价",
		"add_on_combo": "热销商品可选加一件滞销商品，满额权益引导加菜；不强制搭售",
	}
	headlineByKey := map[string]string{
		"opening": "新品尝鲜，扫码下单更方便", "off_peak": "淡时小聚，满额有优惠",
		"dormant_wake": "老朋友，好久不见", "add_on_combo": "加一道，凑一桌",
	}
	plan := &OpsCampaignPlan{
		MerchantID: merchantID, AsOfDate: todayStart.Format("2006-01-02"),
		Facts: facts, Playbooks: playbooks, SelectedPlaybook: selected,
		Goal: goalByKey[selected.Key], Mechanic: mechanicByKey[selected.Key],
		CouponSuggestion: OpsCampaignCouponSuggestion{
			Title: selected.Title + "权益", ThresholdCents: threshold, DiscountCents: discount, ValidDays: 14,
			Note: "按本店近30天客单推算的建议值，商家确认门槛、优惠和期限后再创建；系统不会自动发券。",
		},
		PosterCopy: OpsCampaignPosterCopy{
			Headline:    headlineByKey[selected.Key],
			Subheadline: fmt.Sprintf("满%s减%s，活动规则以门店公示为准", formatCentsCNY(threshold), formatCentsCNY(discount)),
			CTA:         "扫码查看菜单",
		},
		Checklist: []string{
			"确认主推商品、适用门店、活动时段和库存",
			"确认优惠门槛与金额后，在活动表单保存并发布",
			"把海报文案放到店内或自己的账号，规则与系统一致",
			"活动期间每天看待核对订单、用券订单和退款",
			"活动结束做一次复盘，再决定是否续做",
		},
		ReviewMetrics: []string{"活动订单数", "用券订单数", "优惠金额", "活动实收", "复购顾客人数", "退款笔数"},
		Source:        EvidenceSystemRecorded, AnalysisSource: EvidenceTemplate,
		Note: "事实来自本店系统记录；打法为方法模板，非真实商家案例。方案只是草稿，不承诺流量、获客或收入，商家确认后才创建活动。",
	}
	plan.Explanation = OpsAnomalyExplanation{
		Text:        fmt.Sprintf("近30天本店有效订单 %d 单，复购顾客 %d 人，沉睡顾客 %d 人，滞销/未动销商品 %d 件。建议先用「%s」打法做一轮小活动，活动后按复盘指标看真实结果。", facts.OrderCount, facts.RepeatCustomers, facts.DormantCustomers, facts.SlowProductCount, selected.Title),
		GeneratedBy: "template", Fallback: true, Source: EvidenceTemplate,
	}
	if explanation, generated := s.generateOpsCampaignExplanation(ctx, merchantID, facts, selected); generated {
		plan.Explanation = explanation
	}
	return plan, nil
}

func (s *MerchantService) generateOpsCampaignExplanation(ctx context.Context, merchantID uint, facts OpsCampaignFacts, playbook OpsCampaignPlaybook) (OpsAnomalyExplanation, bool) {
	if s.ai == nil {
		return OpsAnomalyExplanation{}, false
	}
	decision, err := s.checkAIAccess(merchantID, "ops_campaign_plan")
	if err != nil || !decision.Allowed {
		return OpsAnomalyExplanation{}, false
	}
	if _, err := s.ensureAIQuota(merchantID); err != nil {
		return OpsAnomalyExplanation{}, false
	}
	ctx, cancel := s.aiCallContextFrom(ctx)
	defer cancel()
	result, err := s.callAIAndRecord(ctx, merchantID, "ops_campaign_plan", AIRequest{
		Model:        decision.DowngradeModel,
		SystemPrompt: "你是本地生活商家自助运营助手。只能基于本店聚合数字解释活动方案。绝不编造同城案例、曝光、热度或同商圈均值，绝不承诺流量、获客、好评或收入，绝不建议自动发券、自动发消息、自动改价或生成顾客评价；礼品不得与评价绑定。",
		UserPrompt: fmt.Sprintf("本店近30天：有效订单%d单，交易额%s，复购顾客%d人，沉睡顾客%d人，滞销/未动销商品%d件，未用优惠券%d张，已用优惠券%d张。所选打法：%s（方法模板，非真实商家案例）。请用简洁中文说明为什么先做这一轮、商家要确认什么、活动后看哪些指标。",
			facts.OrderCount, formatCentsCNY(facts.TradeAmountCents), facts.RepeatCustomers, facts.DormantCustomers, facts.SlowProductCount, facts.UnusedCoupons, facts.UsedCoupons, playbook.Title),
	})
	if err != nil || result == nil || strings.TrimSpace(result.Content) == "" {
		return OpsAnomalyExplanation{}, false
	}
	return OpsAnomalyExplanation{Text: strings.TrimSpace(result.Content), GeneratedBy: "ai", Fallback: result.Fallback, Source: EvidenceModelExplanation}, true
}
