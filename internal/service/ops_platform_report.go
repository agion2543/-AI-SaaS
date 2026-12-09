package service

import (
	"errors"
	"time"

	"gorm.io/gorm"

	"go-web-gin-health/internal/model"
)

// Platform operations daily/monthly report (2026-12-09): the platform's own
// operating picture — registrations, subscriptions, active merchants, hook
// conversion, AI cost, anomalies, store-health distribution. This is
// distinct from the merchant monthly review (a merchant's own store
// operations) and from the store-ops overview (per-store state). All
// figures are system-recorded; AI cost is an estimate, subscription
// "paid" follows the frozen definition (paid_at set, amount > 0) and may
// include manually confirmed payments, not channel-verified arrival.

type PlatformReportTrendPoint struct {
	Label                 string `json:"label"`
	NewMerchants          int64  `json:"new_merchants"`
	SubscriptionPaidCents int64  `json:"subscription_paid_cents"`
	SubscriptionPaidCount int64  `json:"subscription_paid_count"`
	AICostCents           int64  `json:"ai_estimated_cost_cents"`
	StoreTradeCents       int64  `json:"store_trade_cents"`
	StoreOrders           int64  `json:"store_orders"`
}

// PlatformPlanSale is paid subscription orders grouped by plan tier
// (name + price snapshot) in the period: platform's own sales, never
// mixed with merchant store trade.
type PlatformPlanSale struct {
	PlanName   string `json:"plan_name"`
	PriceCents int64  `json:"price_cents"`
	PaidCount  int64  `json:"paid_count"`
	PaidCents  int64  `json:"paid_cents"`
}

type PlatformOpsReport struct {
	Period string `json:"period"` // day | month
	Label  string `json:"label"`
	Source string `json:"source"`
	Note   string `json:"note"`
	// Registration & subscription
	NewMerchants          int64 `json:"new_merchants"`
	TotalMerchants        int64 `json:"total_merchants"`
	FreeMerchants         int64 `json:"free_merchants"`
	ActiveSubscriptions   int64 `json:"active_subscriptions"`
	ExpiringIn14Days      int64 `json:"expiring_in_14_days"`
	SubscriptionOrders    int64 `json:"subscription_orders_created"`
	SubscriptionPaidCount int64 `json:"subscription_paid_count"`
	SubscriptionPaidCents int64 `json:"subscription_paid_cents"`
	// Activity
	ActiveMerchants int64 `json:"active_merchants"`
	StoreOrders     int64 `json:"store_orders"`
	StoreTradeCents int64 `json:"store_trade_cents"`
	// Hook conversion (distinct merchants in period)
	HookImpressionMerchants int64   `json:"hook_impression_merchants"`
	HookClickMerchants      int64   `json:"hook_click_merchants"`
	HookDismissMerchants    int64   `json:"hook_dismiss_merchants"`
	HookClickRate           float64 `json:"hook_click_rate"`
	// AI cost (estimate)
	AICalls       int64 `json:"ai_calls"`
	AIFailedCalls int64 `json:"ai_failed_calls"`
	AITokens      int64 `json:"ai_tokens"`
	AICostCents   int64 `json:"ai_estimated_cost_cents"`
	// Anomalies / attention
	PendingConfirmOrders int64 `json:"pending_confirm_orders"`
	OpenSupportTickets   int64 `json:"open_support_tickets"`
	ExpiredSubscriptions int64 `json:"expired_subscriptions"`
	// Store health distribution (current month rule score)
	HealthHealthy int64                      `json:"health_healthy"`
	HealthStable  int64                      `json:"health_stable"`
	HealthWatch   int64                      `json:"health_watch"`
	PlanSales     []PlatformPlanSale         `json:"plan_sales"`
	Trend         []PlatformReportTrendPoint `json:"trend"`
	Daily         []OpsDailyPoint            `json:"daily"`
}

func reportRange(period, date string) (time.Time, time.Time, string, error) {
	now := time.Now().In(beijingTimeZone)
	switch period {
	case "", "day":
		start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, beijingTimeZone)
		if date != "" {
			parsed, err := time.ParseInLocation("2006-01-02", date, beijingTimeZone)
			if err != nil {
				return start, start, "", errors.New("date 格式应为 YYYY-MM-DD")
			}
			start = parsed
		}
		return start, start.AddDate(0, 0, 1), start.Format("2006-01-02"), nil
	case "month":
		start, end, err := monthRange(date)
		return start, end, start.Format("2006-01"), err
	default:
		return now, now, "", errors.New("period 应为 day 或 month")
	}
}

func (s *AdminService) PlatformOpsReport(period, date string) (*PlatformOpsReport, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("经营数据暂不可用")
	}
	if period == "" {
		period = "day"
	}
	start, end, label, err := reportRange(period, date)
	if err != nil {
		return nil, err
	}
	r := &PlatformOpsReport{Period: period, Label: label, Source: EvidenceSystemRecorded,
		Note: "平台自身经营口径，与商家经营月报、门店运营总览区分：订阅已付按 paid_at 非空且金额大于 0 计（含人工确认，不等于渠道验收到账）；AI 成本为估算非供应商账单；活跃商家=期内有门店订单或 AI 调用的去重商家；钩子为期内去重商家，点击不等于成交；门店状态按当月订单、待确认与活动等系统记录划分。"}
	count := func(modelValue interface{}, where string, args ...interface{}) int64 {
		var n int64
		q := s.db.Model(modelValue)
		if where != "" {
			q = q.Where(where, args...)
		}
		q.Count(&n)
		return n
	}
	r.NewMerchants = count(&model.Merchant{}, "created_at >= ? AND created_at < ?", start, end)
	r.TotalMerchants = count(&model.Merchant{}, "")
	r.FreeMerchants = count(&model.Merchant{}, "status = ? AND subscription_status = ?", "active", model.MerchantSubscriptionStatusFree)
	r.ActiveSubscriptions = count(&model.Merchant{}, "subscription_status = ?", "active")
	now := time.Now().In(beijingTimeZone)
	r.ExpiringIn14Days = count(&model.Merchant{}, "subscription_status = ? AND subscription_expire_at >= ? AND subscription_expire_at < ?", "active", now, now.AddDate(0, 0, 14))
	r.ExpiredSubscriptions = count(&model.Merchant{}, "subscription_status = ?", "expired")
	r.SubscriptionOrders = count(&model.Order{}, "order_type = ? AND created_at >= ? AND created_at < ?", "merchant_subscription", start, end)
	var paid struct {
		Count  int64 `gorm:"column:cnt"`
		Amount int64 `gorm:"column:amount"`
	}
	s.db.Model(&model.Order{}).Select("COUNT(*) AS cnt, COALESCE(SUM(total_amount),0) AS amount").
		Where("order_type = ? AND paid_at >= ? AND paid_at < ? AND total_amount > 0", "merchant_subscription", start, end).Scan(&paid)
	r.SubscriptionPaidCount, r.SubscriptionPaidCents = paid.Count, paid.Amount
	r.PlanSales = platformPlanSales(s.db, start, end)

	r.StoreOrders, r.StoreTradeCents, _ = tradeAgg(s.db, 0, 0, start, end)
	var active struct {
		N int64 `gorm:"column:n"`
	}
	s.db.Raw(`SELECT COUNT(*) AS n FROM (
		SELECT merchant_id FROM orders WHERE order_type='store_order' AND merchant_id IS NOT NULL AND created_at >= ? AND created_at < ?
		UNION SELECT merchant_id FROM merchant_ai_usage_logs WHERE used_at >= ? AND used_at < ?) t`, start, end, start, end).Scan(&active)
	r.ActiveMerchants = active.N

	hookMerchants := func(action string) int64 {
		var n int64
		s.db.Table("audit_logs").Where("action = ? AND merchant_id IS NOT NULL AND merchant_id > 0 AND created_at >= ? AND created_at < ?", action, start, end).
			Distinct("merchant_id").Count(&n)
		return n
	}
	r.HookImpressionMerchants = hookMerchants("analytics_hook_impression")
	r.HookClickMerchants = hookMerchants("analytics_hook_click")
	r.HookDismissMerchants = hookMerchants("analytics_hook_dismiss")
	if r.HookImpressionMerchants > 0 {
		r.HookClickRate = float64(r.HookClickMerchants) * 100 / float64(r.HookImpressionMerchants)
	}

	var ai struct {
		Calls  int64 `gorm:"column:calls"`
		Failed int64 `gorm:"column:failed"`
		Tokens int64 `gorm:"column:tokens"`
		Cost   int64 `gorm:"column:cost"`
	}
	s.db.Model(&model.MerchantAIUsageLog{}).
		Select("COUNT(*) AS calls, COALESCE(SUM(CASE WHEN success=0 THEN 1 ELSE 0 END),0) AS failed, COALESCE(SUM(total_tokens),0) AS tokens, COALESCE(SUM(estimated_cost_cents),0) AS cost").
		Where("used_at >= ? AND used_at < ?", start, end).Scan(&ai)
	r.AICalls, r.AIFailedCalls, r.AITokens, r.AICostCents = ai.Calls, ai.Failed, ai.Tokens, ai.Cost

	r.PendingConfirmOrders = count(&model.Order{}, "order_type = ? AND status = ?", "store_order", "payment_confirming")
	r.OpenSupportTickets = count(&model.SupportTicket{}, "status IN ?", []string{"open", "in_progress"})

	if overview, err := s.PlatformStoreOpsOverview(start.Format("2006-01")); err == nil {
		for _, store := range overview.Stores {
			switch {
			case store.HealthScore >= 80:
				r.HealthHealthy++
			case store.HealthScore >= 60:
				r.HealthStable++
			default:
				r.HealthWatch++
			}
		}
	}

	// Trend: 14 days for daily, 6 months for monthly, ending at period start.
	steps, stepDays := 14, true
	if period == "month" {
		steps, stepDays = 6, false
	}
	r.Trend = make([]PlatformReportTrendPoint, 0, steps)
	for i := steps - 1; i >= 0; i-- {
		var ps, pe time.Time
		var plabel string
		if stepDays {
			ps = start.AddDate(0, 0, -i)
			pe = ps.AddDate(0, 0, 1)
			plabel = ps.Format("01-02")
		} else {
			ps = start.AddDate(0, -i, 0)
			pe = ps.AddDate(0, 1, 0)
			plabel = ps.Format("2006-01")
		}
		point := PlatformReportTrendPoint{Label: plabel}
		point.NewMerchants = count(&model.Merchant{}, "created_at >= ? AND created_at < ?", ps, pe)
		var p struct {
			Count  int64 `gorm:"column:cnt"`
			Amount int64 `gorm:"column:amount"`
		}
		s.db.Model(&model.Order{}).Select("COUNT(*) AS cnt, COALESCE(SUM(total_amount),0) AS amount").
			Where("order_type = ? AND paid_at >= ? AND paid_at < ? AND total_amount > 0", "merchant_subscription", ps, pe).Scan(&p)
		point.SubscriptionPaidCents = p.Amount
		point.SubscriptionPaidCount = p.Count
		var c struct {
			Cost int64 `gorm:"column:cost"`
		}
		s.db.Model(&model.MerchantAIUsageLog{}).Select("COALESCE(SUM(estimated_cost_cents),0) AS cost").
			Where("used_at >= ? AND used_at < ?", ps, pe).Scan(&c)
		point.AICostCents = c.Cost
		point.StoreOrders, point.StoreTradeCents, _ = tradeAgg(s.db, 0, 0, ps, pe)
		r.Trend = append(r.Trend, point)
	}
	if period == "month" {
		r.Daily = s.platformDailyCalendar(start, end)
	} else {
		r.Daily = []OpsDailyPoint{}
	}
	return r, nil
}

// platformPlanSales aggregates paid subscription orders by plan tier in a
// single-table query (no JOIN, so no row fan-out double-count). Orders
// without a plan snapshot group under 未标注套餐 instead of disappearing.
func platformPlanSales(db *gorm.DB, start, end time.Time) []PlatformPlanSale {
	rows := []PlatformPlanSale{}
	db.Model(&model.Order{}).
		Select(`COALESCE(NULLIF(merchant_plan_name_snapshot,''),'未标注套餐') AS plan_name,
			COALESCE(merchant_plan_price_cents_snapshot,0) AS price_cents,
			COUNT(*) AS paid_count, COALESCE(SUM(total_amount),0) AS paid_cents`).
		Where("order_type = ? AND paid_at >= ? AND paid_at < ? AND total_amount > 0", "merchant_subscription", start, end).
		Group("plan_name, price_cents").Order("paid_cents DESC").Scan(&rows)
	return rows
}
