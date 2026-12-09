package service

import (
	"sort"
	"time"

	"go-web-gin-health/internal/model"
)

// Monthly detail breakdown (2026-12-09): daily calendar, time slots,
// product sales and promotion/group-buy matching for the merchant monthly
// review, plus a daily calendar for the platform report. Own records only:
// weekend labels come from the calendar weekday; no statutory-holiday
// calendar source is connected, so holidays are never claimed. Group-buy
// figures are manual entries, not platform-verified redemption.

type OpsDailyPoint struct {
	Date             string   `json:"date"`
	Day              int      `json:"day"`
	Weekday          string   `json:"weekday"`
	IsWeekend        bool     `json:"is_weekend"`
	TradeCents       int64    `json:"trade_cents"`
	OrderCount       int64    `json:"order_count"`
	AvgOrderCents    int64    `json:"avg_order_cents"`
	Promotions       []string `json:"promotions"`
	GroupBuyManual   int64    `json:"group_buy_manual_count"`
	GroupBuyCents    int64    `json:"group_buy_manual_cents"`
	NewMerchants     int64    `json:"new_merchants,omitempty"`
	SubscriptionPaid int64    `json:"subscription_paid_cents,omitempty"`
	AICostCents      int64    `json:"ai_estimated_cost_cents,omitempty"`
}

type OpsTimeSlot struct {
	Label      string `json:"label"`
	TradeCents int64  `json:"trade_cents"`
	OrderCount int64  `json:"order_count"`
}

type OpsProductSales struct {
	Name        string `json:"name"`
	Quantity    int64  `json:"quantity"`
	AmountCents int64  `json:"amount_cents"`
}

type OpsPromotionMatch struct {
	Title         string `json:"title"`
	Status        string `json:"status"`
	ValidFrom     string `json:"valid_from"`
	ValidTo       string `json:"valid_to"`
	OrderCount    int64  `json:"order_count"`
	TradeCents    int64  `json:"trade_cents"`
	DiscountCents int64  `json:"discount_cents"`
}

var weekdayNames = []string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}

func dailySkeleton(start, end time.Time) []OpsDailyPoint {
	days := int(end.Sub(start).Hours() / 24)
	out := make([]OpsDailyPoint, 0, days)
	for d := start; d.Before(end); d = d.AddDate(0, 0, 1) {
		wd := d.Weekday()
		out = append(out, OpsDailyPoint{
			Date: d.Format("2006-01-02"), Day: d.Day(), Weekday: weekdayNames[wd],
			IsWeekend: wd == time.Saturday || wd == time.Sunday, Promotions: []string{},
		})
	}
	return out
}

func (s *MerchantService) monthlyDetail(merchantID uint, start, end time.Time, storeID uint) ([]OpsDailyPoint, []OpsTimeSlot, []OpsProductSales, []OpsProductSales, []OpsPromotionMatch) {
	daily := dailySkeleton(start, end)
	byDate := map[string]*OpsDailyPoint{}
	for i := range daily {
		byDate[daily[i].Date] = &daily[i]
	}
	slots := []OpsTimeSlot{{Label: "午市 10–14时"}, {Label: "下午 14–17时"}, {Label: "晚市 17–21时"}, {Label: "其他时段"}}
	var orders []model.Order
	oq := s.db.Where("merchant_id = ? AND order_type = ? AND "+ValidTradeAmountCondition+" AND paid_at >= ? AND paid_at < ?",
		merchantID, "store_order", start, end)
	if storeID != 0 {
		oq = oq.Where("store_id = ?", storeID)
	}
	oq.Find(&orders)
	for _, o := range orders {
		if o.PaidAt == nil {
			continue
		}
		at := o.PaidAt.In(beijingTimeZone)
		if p := byDate[at.Format("2006-01-02")]; p != nil {
			p.TradeCents += o.TotalAmount
			p.OrderCount++
		}
		idx := 3
		switch h := at.Hour(); {
		case h >= 10 && h < 14:
			idx = 0
		case h >= 14 && h < 17:
			idx = 1
		case h >= 17 && h < 21:
			idx = 2
		}
		slots[idx].TradeCents += o.TotalAmount
		slots[idx].OrderCount++
	}
	for i := range daily {
		if daily[i].OrderCount > 0 {
			daily[i].AvgOrderCents = daily[i].TradeCents / daily[i].OrderCount
		}
	}
	// Promotions overlapping the month + orders attributed via promotion_id.
	var promos []model.Promotion
	s.db.Where("merchant_id = ? AND (valid_from IS NULL OR valid_from < ?) AND (valid_to IS NULL OR valid_to >= ?)",
		merchantID, end, start).Order("id ASC").Find(&promos)
	matches := make([]OpsPromotionMatch, 0, len(promos))
	for _, pr := range promos {
		m := OpsPromotionMatch{Title: pr.Title, Status: pr.Status}
		if pr.ValidFrom != nil {
			m.ValidFrom = pr.ValidFrom.In(beijingTimeZone).Format("2006-01-02")
		}
		if pr.ValidTo != nil {
			m.ValidTo = pr.ValidTo.In(beijingTimeZone).Format("2006-01-02")
		}
		for _, o := range orders {
			if o.PromotionID != nil && *o.PromotionID == pr.ID {
				m.OrderCount++
				m.TradeCents += o.TotalAmount
				m.DiscountCents += o.DiscountAmount
			}
		}
		for i := range daily {
			d := daily[i].Date
			if (m.ValidFrom == "" || d >= m.ValidFrom) && (m.ValidTo == "" || d <= m.ValidTo) && pr.Status == "active" {
				daily[i].Promotions = append(daily[i].Promotions, pr.Title)
			}
		}
		matches = append(matches, m)
	}
	// Manual group-buy redemption entries by date (manual facts only).
	var gbs []model.GroupBuyManualRedemption
	s.db.Where("merchant_id = ? AND redemption_date >= ? AND redemption_date < ?", merchantID,
		start.Format("2006-01-02"), end.Format("2006-01-02")).Find(&gbs)
	for _, g := range gbs {
		key := string(g.RedemptionDate)
		if len(key) > 10 {
			key = key[:10]
		}
		if p := byDate[key]; p != nil {
			p.GroupBuyManual += g.RedemptionCount
			p.GroupBuyCents += g.RedemptionAmountCents
		}
	}
	// Product sales from order_items joined to valid trades.
	var prodRows []OpsProductSales
	pq := s.db.Table("order_items").
		Select("order_items.product_name_snapshot AS name, SUM(order_items.quantity) AS quantity, SUM(order_items.amount) AS amount_cents").
		Joins("JOIN orders ON orders.id = order_items.order_id").
		Where("orders.merchant_id = ? AND orders.order_type = ? AND "+ValidTradeAmountConditionFor("orders")+" AND orders.paid_at >= ? AND orders.paid_at < ?",
			merchantID, "store_order", start, end)
	if storeID != 0 {
		pq = pq.Where("orders.store_id = ?", storeID)
	}
	pq.Group("order_items.product_name_snapshot").Scan(&prodRows)
	sort.Slice(prodRows, func(i, j int) bool { return prodRows[i].Quantity > prodRows[j].Quantity })
	top := prodRows
	if len(top) > 5 {
		top = top[:5]
	}
	// Slow movers: active products with zero recorded sales this month.
	sold := map[string]bool{}
	for _, p := range prodRows {
		sold[p.Name] = true
	}
	var storeIDs []uint
	sq := s.db.Model(&model.Store{}).Where("merchant_id = ?", merchantID)
	if storeID != 0 {
		sq = sq.Where("id = ?", storeID)
	}
	sq.Pluck("id", &storeIDs)
	slow := []OpsProductSales{}
	if len(storeIDs) > 0 {
		var products []model.StoreProduct
		s.db.Where("store_id IN ? AND status = ?", storeIDs, "active").Order("sort ASC, id ASC").Find(&products)
		for _, p := range products {
			if !sold[p.Name] && len(slow) < 5 {
				slow = append(slow, OpsProductSales{Name: p.Name})
			}
		}
	}
	if top == nil {
		top = []OpsProductSales{}
	}
	return daily, slots, top, slow, matches
}

func (s *AdminService) platformDailyCalendar(start, end time.Time) []OpsDailyPoint {
	daily := dailySkeleton(start, end)
	for i := range daily {
		ds := start.AddDate(0, 0, i)
		de := ds.AddDate(0, 0, 1)
		daily[i].OrderCount, daily[i].TradeCents, _ = tradeAgg(s.db, 0, 0, ds, de)
		if daily[i].OrderCount > 0 {
			daily[i].AvgOrderCents = daily[i].TradeCents / daily[i].OrderCount
		}
		s.db.Model(&model.Merchant{}).Where("created_at >= ? AND created_at < ?", ds, de).Count(&daily[i].NewMerchants)
		var p struct {
			Amount int64 `gorm:"column:amount"`
		}
		s.db.Model(&model.Order{}).Select("COALESCE(SUM(total_amount),0) AS amount").
			Where("order_type = ? AND paid_at >= ? AND paid_at < ? AND total_amount > 0", "merchant_subscription", ds, de).Scan(&p)
		daily[i].SubscriptionPaid = p.Amount
		var c struct {
			Cost int64 `gorm:"column:cost"`
		}
		s.db.Model(&model.MerchantAIUsageLog{}).Select("COALESCE(SUM(estimated_cost_cents),0) AS cost").
			Where("used_at >= ? AND used_at < ?", ds, de).Scan(&c)
		daily[i].AICostCents = c.Cost
	}
	return daily
}
