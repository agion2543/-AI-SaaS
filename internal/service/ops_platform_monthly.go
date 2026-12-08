package service

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"gorm.io/gorm"

	"go-web-gin-health/internal/model"
)

// Platform-side store operations overview + merchant monthly review.
// Direction (2026-12-08): operations analysis lives mainly on the platform
// (super-admin) side so every store's state is visible for paid analysis /
// direction-adjustment services and future agency-operations groundwork;
// the monthly report is also exposed to the merchant. All numbers come
// from the platform's own records under the frozen trade definition
// (paid_at set, total_amount > 0, store_order). No cross-merchant customer
// personal information is returned: customer figures are counts only.

type OpsAction struct {
	Priority string `json:"priority"`
	Title    string `json:"title"`
	Action   string `json:"action"`
	Evidence string `json:"evidence"`
}

type StoreOpsRow struct {
	MerchantID           uint        `json:"merchant_id"`
	MerchantName         string      `json:"merchant_name"`
	SubscriptionPlan     string      `json:"subscription_plan"`
	SubscriptionStatus   string      `json:"subscription_status"`
	StoreID              uint        `json:"store_id"`
	StoreName            string      `json:"store_name"`
	StoreStatus          string      `json:"store_status"`
	IsOpen               bool        `json:"is_open"`
	HealthScore          int         `json:"health_score"`
	HealthLabel          string      `json:"health_label"`
	MonthTradeCents      int64       `json:"month_trade_cents"`
	MonthOrders          int64       `json:"month_orders"`
	PrevMonthTradeCents  int64       `json:"prev_month_trade_cents"`
	TradeChangePercent   *float64    `json:"trade_change_percent"`
	Customers            int64       `json:"customers"`
	DormantCustomers     int64       `json:"dormant_customers"`
	ActivePromotions     int64       `json:"active_promotions"`
	PendingConfirmOrders int64       `json:"pending_confirm_orders"`
	AICallsMonth         int64       `json:"ai_calls_month"`
	AITokensMonth        int64       `json:"ai_tokens_month"`
	AICostCentsMonth     int64       `json:"ai_estimated_cost_cents_month"`
	Actions              []OpsAction `json:"actions"`
}

type PlatformStoreOpsOverview struct {
	Month      string        `json:"month"`
	Source     string        `json:"source"`
	HealthNote string        `json:"health_note"`
	Stores     []StoreOpsRow `json:"stores"`
}

func monthRange(month string) (time.Time, time.Time, error) {
	now := time.Now().In(beijingTimeZone)
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, beijingTimeZone)
	if month != "" {
		parsed, err := time.ParseInLocation("2006-01", month, beijingTimeZone)
		if err != nil {
			return time.Time{}, time.Time{}, errors.New("month 格式应为 YYYY-MM")
		}
		start = parsed
	}
	return start, start.AddDate(0, 1, 0), nil
}

func tradeAgg(db *gorm.DB, merchantID, storeID uint, start, end time.Time) (int64, int64, error) {
	q := db.Model(&model.Order{}).
		Where("order_type = ? AND "+ValidTradeAmountCondition, "store_order").
		Where("paid_at >= ? AND paid_at < ?", start, end)
	if merchantID != 0 {
		q = q.Where("merchant_id = ?", merchantID)
	}
	if storeID != 0 {
		q = q.Where("store_id = ?", storeID)
	}
	var row struct {
		Orders int64 `gorm:"column:orders"`
		Amount int64 `gorm:"column:amount"`
	}
	err := q.Select("COUNT(*) AS orders, COALESCE(SUM(total_amount),0) AS amount").Scan(&row).Error
	return row.Orders, row.Amount, err
}

// healthScore is a transparent rule score against the store's own history
// only (no invented peer averages): base 60, trade trend ±20, dormant
// share -15 max, pending-confirm backlog -10 max, no active promotion -5,
// closed store -20. Clamped 0..100.
func healthScore(trade, prevTrade, customers, dormant, pending, promotions int64, isOpen bool) (int, string) {
	score := 60
	if prevTrade > 0 {
		change := float64(trade-prevTrade) / float64(prevTrade)
		switch {
		case change >= 0.1:
			score += 20
		case change >= 0:
			score += 10
		case change <= -0.3:
			score -= 20
		case change < 0:
			score -= 10
		}
	} else if trade > 0 {
		score += 10
	}
	if customers > 0 {
		score -= int(float64(dormant) / float64(customers) * 15)
	}
	if pending > 0 {
		deduct := int(pending) * 2
		if deduct > 10 {
			deduct = 10
		}
		score -= deduct
	}
	if promotions == 0 {
		score -= 5
	}
	if !isOpen {
		score -= 20
	}
	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}
	label := "需关注"
	if score >= 80 {
		label = "健康"
	} else if score >= 60 {
		label = "平稳"
	}
	return score, label
}

func storeActions(row StoreOpsRow) []OpsAction {
	actions := []OpsAction{}
	if row.PendingConfirmOrders > 0 {
		actions = append(actions, OpsAction{"P0", "清理待确认付款", "提醒商家核对收款并确认或取消积压订单", fmt.Sprintf("待确认 %d 单", row.PendingConfirmOrders)})
	}
	if row.DormantCustomers > 0 {
		actions = append(actions, OpsAction{"P0", "召回沉睡顾客", "用定向优惠券或活动草稿召回，商家确认后发布", fmt.Sprintf("沉睡顾客 %d 人（计数）", row.DormantCustomers)})
	}
	if row.MonthOrders == 0 {
		actions = append(actions, OpsAction{"P0", "本月暂无有效订单", "检查门店营业状态、商品与收款码配置，先恢复下单链路", "本月有效订单 0 单"})
	} else if row.TradeChangePercent != nil && *row.TradeChangePercent < 0 {
		actions = append(actions, OpsAction{"P1", "流水环比下滑", "复盘商品动销与活动，调整主推品与优惠", fmt.Sprintf("环比 %.1f%%", *row.TradeChangePercent)})
	}
	if row.ActivePromotions == 0 {
		actions = append(actions, OpsAction{"P1", "暂无进行中活动", "生成活动草稿待商家确认发布", "进行中活动 0 个"})
	}
	if row.AICallsMonth == 0 && row.SubscriptionStatus == "active" {
		actions = append(actions, OpsAction{"P2", "AI 经营工具未使用", "引导商家生成一次经营建议或活动方案", "本月 AI 调用 0 次"})
	}
	if len(actions) > 3 {
		actions = actions[:3]
	}
	return actions
}

func (s *AdminService) PlatformStoreOpsOverview(month string) (*PlatformStoreOpsOverview, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("经营数据暂不可用")
	}
	start, end, err := monthRange(month)
	if err != nil {
		return nil, err
	}
	prevStart := start.AddDate(0, -1, 0)
	var stores []model.Store
	if err := s.db.Order("merchant_id ASC, id ASC").Find(&stores).Error; err != nil {
		return nil, err
	}
	merchantNames := map[uint]model.Merchant{}
	var merchants []model.Merchant
	if err := s.db.Find(&merchants).Error; err != nil {
		return nil, err
	}
	for _, m := range merchants {
		merchantNames[m.ID] = m
	}
	dormantBefore := time.Now().In(beijingTimeZone).AddDate(0, 0, -30)
	rows := make([]StoreOpsRow, 0, len(stores))
	for _, store := range stores {
		m := merchantNames[store.MerchantID]
		orders, trade, err := tradeAgg(s.db, store.MerchantID, store.ID, start, end)
		if err != nil {
			return nil, err
		}
		_, prevTrade, err := tradeAgg(s.db, store.MerchantID, store.ID, prevStart, start)
		if err != nil {
			return nil, err
		}
		var customers, dormant, promotions, pending int64
		s.db.Model(&model.CustomerProfile{}).Where("merchant_id = ? AND last_store_id = ?", store.MerchantID, store.ID).Count(&customers)
		s.db.Model(&model.CustomerProfile{}).Where("merchant_id = ? AND last_store_id = ? AND last_paid_at IS NOT NULL AND last_paid_at < ?", store.MerchantID, store.ID, dormantBefore).Count(&dormant)
		s.db.Model(&model.Promotion{}).Where("merchant_id = ? AND (store_id = ? OR store_id IS NULL) AND status = ?", store.MerchantID, store.ID, "active").Count(&promotions)
		s.db.Model(&model.Order{}).Where("merchant_id = ? AND store_id = ? AND order_type = ? AND status = ?", store.MerchantID, store.ID, "store_order", "payment_confirming").Count(&pending)
		var ai struct {
			Calls  int64 `gorm:"column:calls"`
			Tokens int64 `gorm:"column:tokens"`
			Cost   int64 `gorm:"column:cost"`
		}
		s.db.Model(&model.MerchantAIUsageLog{}).
			Select("COUNT(*) AS calls, COALESCE(SUM(total_tokens),0) AS tokens, COALESCE(SUM(estimated_cost_cents),0) AS cost").
			Where("merchant_id = ? AND store_id = ? AND used_at >= ? AND used_at < ?", store.MerchantID, store.ID, start, end).
			Scan(&ai)
		row := StoreOpsRow{
			MerchantID: store.MerchantID, MerchantName: m.Name,
			SubscriptionPlan: m.SubscriptionPlan, SubscriptionStatus: m.SubscriptionStatus,
			StoreID: store.ID, StoreName: store.Name, StoreStatus: store.Status, IsOpen: store.IsOpen,
			MonthTradeCents: trade, MonthOrders: orders, PrevMonthTradeCents: prevTrade,
			Customers: customers, DormantCustomers: dormant, ActivePromotions: promotions,
			PendingConfirmOrders: pending, AICallsMonth: ai.Calls, AITokensMonth: ai.Tokens, AICostCentsMonth: ai.Cost,
		}
		if prevTrade > 0 {
			pct := float64(trade-prevTrade) / float64(prevTrade) * 100
			row.TradeChangePercent = &pct
		}
		row.HealthScore, row.HealthLabel = healthScore(trade, prevTrade, customers, dormant, pending, promotions, store.IsOpen)
		row.Actions = storeActions(row)
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].HealthScore < rows[j].HealthScore })
	return &PlatformStoreOpsOverview{
		Month: start.Format("2006-01"), Source: EvidenceSystemRecorded,
		HealthNote: "健康分为规则口径，只与本店上月历史对比（流水趋势、沉睡占比、待确认积压、活动、营业状态），不含同行/商圈数据；顾客仅计数，不展示个人信息。AI 成本为估算，非供应商账单。",
		Stores:     rows,
	}, nil
}

type MonthlyTrendPoint struct {
	Month         string `json:"month"`
	TradeCents    int64  `json:"trade_cents"`
	OrderCount    int64  `json:"order_count"`
	AvgOrderCents int64  `json:"avg_order_cents"`
}

type MerchantMonthlyReview struct {
	Month              string              `json:"month"`
	Conclusion         string              `json:"conclusion"`
	HealthScore        int                 `json:"health_score"`
	HealthLabel        string              `json:"health_label"`
	TradeCents         int64               `json:"trade_cents"`
	PrevTradeCents     int64               `json:"prev_trade_cents"`
	TradeChangePercent *float64            `json:"trade_change_percent"`
	OrderCount         int64               `json:"order_count"`
	AvgOrderCents      int64               `json:"avg_order_cents"`
	NewCustomers       int64               `json:"new_customers"`
	Customers          int64               `json:"customers"`
	DormantCustomers   int64               `json:"dormant_customers"`
	ActivePromotions   int64               `json:"active_promotions"`
	RecoverableCents   int64               `json:"recoverable_estimated_cents"`
	RecoverableNote    string              `json:"recoverable_note"`
	Trend              []MonthlyTrendPoint `json:"trend"`
	Daily              []OpsDailyPoint     `json:"daily"`
	TimeSlots          []OpsTimeSlot       `json:"time_slots"`
	TopProducts        []OpsProductSales   `json:"top_products"`
	SlowProducts       []OpsProductSales   `json:"slow_products"`
	PromotionMatches   []OpsPromotionMatch `json:"promotion_matches"`
	DetailNote         string              `json:"detail_note"`
	Actions            []OpsAction         `json:"actions"`
	Source             string              `json:"source"`
}

func (s *MerchantService) MonthlyReview(merchantID uint, month string) (*MerchantMonthlyReview, error) {
	if err := requireNotBasicFreeMerchant(s.db, merchantID); err != nil {
		return nil, err
	}
	if s == nil || s.db == nil || merchantID == 0 {
		return nil, errors.New("经营数据暂不可用")
	}
	start, end, err := monthRange(month)
	if err != nil {
		return nil, err
	}
	orders, trade, err := tradeAgg(s.db, merchantID, 0, start, end)
	if err != nil {
		return nil, err
	}
	_, prevTrade, err := tradeAgg(s.db, merchantID, 0, start.AddDate(0, -1, 0), start)
	if err != nil {
		return nil, err
	}
	var customers, dormant, promotions, pending, newCustomers int64
	dormantBefore := time.Now().In(beijingTimeZone).AddDate(0, 0, -30)
	s.db.Model(&model.CustomerProfile{}).Where("merchant_id = ?", merchantID).Count(&customers)
	s.db.Model(&model.CustomerProfile{}).Where("merchant_id = ? AND last_paid_at IS NOT NULL AND last_paid_at < ?", merchantID, dormantBefore).Count(&dormant)
	s.db.Model(&model.CustomerProfile{}).Where("merchant_id = ? AND first_paid_at >= ? AND first_paid_at < ?", merchantID, start, end).Count(&newCustomers)
	s.db.Model(&model.Promotion{}).Where("merchant_id = ? AND status = ?", merchantID, "active").Count(&promotions)
	s.db.Model(&model.Order{}).Where("merchant_id = ? AND order_type = ? AND status = ?", merchantID, "store_order", "payment_confirming").Count(&pending)

	trend := make([]MonthlyTrendPoint, 0, 6)
	for i := 5; i >= 0; i-- {
		ms := start.AddDate(0, -i, 0)
		o, t, err := tradeAgg(s.db, merchantID, 0, ms, ms.AddDate(0, 1, 0))
		if err != nil {
			return nil, err
		}
		var mAvg int64
		if o > 0 {
			mAvg = t / o
		}
		trend = append(trend, MonthlyTrendPoint{Month: ms.Format("2006-01"), TradeCents: t, OrderCount: o, AvgOrderCents: mAvg})
	}
	var avg int64
	if orders > 0 {
		avg = trade / orders
	}
	// Recoverable estimate: dormant customers x avg order x 10% conservative
	// return rate. Labelled estimate, never a promise.
	recoverable := dormant * avg / 10
	score, label := healthScore(trade, prevTrade, customers, dormant, pending, promotions, true)
	row := StoreOpsRow{MonthOrders: orders, MonthTradeCents: trade, DormantCustomers: dormant, ActivePromotions: promotions, PendingConfirmOrders: pending}
	var pct *float64
	if prevTrade > 0 {
		v := float64(trade-prevTrade) / float64(prevTrade) * 100
		pct = &v
		row.TradeChangePercent = pct
	}
	actions := storeActions(row)
	conclusion := fmt.Sprintf("本月有效流水 ¥%.2f、%d 单", float64(trade)/100, orders)
	if pct != nil {
		conclusion += fmt.Sprintf("，环比 %+.1f%%", *pct)
	}
	if len(actions) > 0 {
		conclusion += "；先补这一块：" + actions[0].Title + "。"
	} else {
		conclusion += "；暂无优先动作，保持当前节奏。"
	}
	daily, slots, topProducts, slowProducts, promotionMatches := s.monthlyDetail(merchantID, start, end)
	return &MerchantMonthlyReview{
		Month: start.Format("2006-01"), Conclusion: conclusion,
		HealthScore: score, HealthLabel: label,
		TradeCents: trade, PrevTradeCents: prevTrade, TradeChangePercent: pct,
		OrderCount: orders, AvgOrderCents: avg, NewCustomers: newCustomers,
		Customers: customers, DormantCustomers: dormant, ActivePromotions: promotions,
		RecoverableCents: recoverable,
		RecoverableNote:  "估算：沉睡顾客人数 × 本月客单 × 10% 保守回流率，非承诺收益，回看以实际领券/下单/核销为准。",
		Trend:            trend, Actions: actions, Source: EvidenceSystemRecorded,
		Daily: daily, TimeSlots: slots, TopProducts: topProducts, SlowProducts: slowProducts,
		PromotionMatches: promotionMatches,
		DetailNote:       "日历仅标注周末，未接入法定节假日日历源，不宣称节假日影响；活动匹配按订单 promotion_id 归因，团购为手工录入数（非平台验证核销），与流水对照参考。",
	}, nil
}
