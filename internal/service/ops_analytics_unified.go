package service

import (
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"go-web-gin-health/internal/model"
)

// P1-B unified merchant analytics: one period/store filter drives overview,
// trade, refund, product and daily detail under the P0 evidence grading
// (docs/metrics-dictionary.md): L1=L2+L3+L0, R1=R1-M+R2+R1-U, system-recorded
// net = L1-R1 not floored. Channel-verified L3/R2 are not connected, so they
// are returned as null (never 0). Orders, refunds and order_items are
// aggregated in separate queries (no multi-table JOIN then SUM) so an order
// with several payment/refund rows can never double-count.

type OpsAnalyticsFilter struct {
	Period    string // today | week | month | custom
	StartDate string // custom only, YYYY-MM-DD inclusive
	EndDate   string // custom only, YYYY-MM-DD inclusive
	StoreID   uint   // 0 = all stores of the merchant
}

type OpsAnalyticsDay struct {
	Date         string `json:"date"`
	TradeCents   int64  `json:"trade_cents"` // L1 that day
	OrderCount   int64  `json:"order_count"`
	RefundCents  int64  `json:"refund_cents"` // R1 that day (refund created_at)
	NetCents     int64  `json:"net_cents"`
	AvgOrderCent int64  `json:"avg_order_cents"`
}

type OpsAnalyticsProduct struct {
	Name        string `json:"name"`
	Quantity    int64  `json:"quantity"`
	AmountCents int64  `json:"amount_cents"`
	OrderCount  int64  `json:"order_count"`
}

type OpsAnalytics struct {
	MerchantID uint   `json:"merchant_id"`
	StoreID    uint   `json:"store_id"` // 0 = all stores
	Period     string `json:"period"`
	StartDate  string `json:"start_date"`
	EndDate    string `json:"end_date"` // inclusive
	// Trade evidence grading (cents). L3 nil = channel verification not connected.
	TradeCents             int64  `json:"trade_cents"`              // L1
	MerchantConfirmedCents int64  `json:"merchant_confirmed_cents"` // L2
	ChannelVerifiedCents   *int64 `json:"channel_verified_cents"`   // L3, null when not connected
	UnverifiedCents        int64  `json:"unverified_cents"`         // L0
	OrderCount             int64  `json:"order_count"`
	AvgOrderCents          int64  `json:"avg_order_cents"`
	NewCustomers           int64  `json:"new_customers"`
	// Refund evidence grading (cents). R2 nil = channel refund not connected.
	RefundCents           int64                 `json:"refund_cents"` // R1
	RefundCount           int64                 `json:"refund_count"`
	ManualRefundCents     int64                 `json:"manual_refund_cents"`     // R1-M
	ChannelRefundCents    *int64                `json:"channel_refund_cents"`    // R2, null when not connected
	UnverifiedRefundCents int64                 `json:"unverified_refund_cents"` // R1-U
	NetCents              int64                 `json:"net_cents"`               // L1-R1, may be negative
	Daily                 []OpsAnalyticsDay     `json:"daily"`
	Products              []OpsAnalyticsProduct `json:"products"`
	Source                string                `json:"source"`
	Definitions           map[string]string     `json:"definitions"`
}

func (s *MerchantService) validateOpsStore(merchantID, storeID uint) error {
	if storeID == 0 {
		return nil
	}
	var n int64
	if err := s.db.Model(&model.Store{}).Where("id = ? AND merchant_id = ?", storeID, merchantID).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return ErrStoreNotOwned
	}
	return nil
}

func opsAnalyticsRange(f OpsAnalyticsFilter, now time.Time) (time.Time, time.Time, string, error) {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, beijingTimeZone)
	switch strings.TrimSpace(f.Period) {
	case "", "today":
		return today, today.AddDate(0, 0, 1), "today", nil
	case "yesterday":
		return today.AddDate(0, 0, -1), today, "yesterday", nil
	case "week": // natural week Monday..today
		offset := (int(today.Weekday()) + 6) % 7
		return today.AddDate(0, 0, -offset), today.AddDate(0, 0, 1), "week", nil
	case "month":
		return time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, beijingTimeZone), today.AddDate(0, 0, 1), "month", nil
	case "custom":
		start, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(f.StartDate), beijingTimeZone)
		if err != nil {
			return time.Time{}, time.Time{}, "", errors.New("invalid start_date")
		}
		endDay, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(f.EndDate), beijingTimeZone)
		if err != nil {
			return time.Time{}, time.Time{}, "", errors.New("invalid end_date")
		}
		end := endDay.AddDate(0, 0, 1)
		if !start.Before(end) {
			return time.Time{}, time.Time{}, "", errors.New("start_date must not be after end_date")
		}
		if end.Sub(start) > 366*24*time.Hour {
			return time.Time{}, time.Time{}, "", errors.New("custom range must not exceed 366 days")
		}
		return start, end, "custom", nil
	default:
		return time.Time{}, time.Time{}, "", errors.New("invalid period")
	}
}

func (s *MerchantService) OpsAnalytics(merchantID uint, f OpsAnalyticsFilter) (*OpsAnalytics, error) {
	if err := requireNotBasicFreeMerchant(s.db, merchantID); err != nil {
		return nil, err
	}
	return s.opsAnalytics(merchantID, f)
}

// opsAnalytics is the shared P0-graded core. Merchant overview reuses it
// without the growth-plan gate (overview is basic functionality); the
// analytics page keeps its own gate in OpsAnalytics above.
func (s *MerchantService) opsAnalytics(merchantID uint, f OpsAnalyticsFilter) (*OpsAnalytics, error) {
	if s == nil || s.db == nil || merchantID == 0 {
		return nil, errors.New("经营数据暂不可用")
	}
	if err := s.validateOpsStore(merchantID, f.StoreID); err != nil {
		return nil, err
	}
	start, end, period, err := opsAnalyticsRange(f, time.Now().In(beijingTimeZone))
	if err != nil {
		return nil, err
	}
	tradeQuery := func() *gorm.DB {
		q := s.db.Model(&model.Order{}).
			Where("merchant_id = ? AND order_type = ? AND "+ValidTradeAmountCondition, merchantID, "store_order").
			Where("paid_at >= ? AND paid_at < ?", start, end)
		if f.StoreID != 0 {
			q = q.Where("store_id = ?", f.StoreID)
		}
		return q
	}
	var trade struct {
		Orders    int64 `gorm:"column:orders"`
		Amount    int64 `gorm:"column:amount"`
		Confirmed int64 `gorm:"column:confirmed"`
		Unverif   int64 `gorm:"column:unverif"`
	}
	if err := tradeQuery().Select(`COUNT(*) AS orders,
		COALESCE(SUM(total_amount),0) AS amount,
		COALESCE(SUM(CASE WHEN payment_channel='merchant_qr' THEN total_amount ELSE 0 END),0) AS confirmed,
		COALESCE(SUM(CASE WHEN COALESCE(payment_channel,'')<>'merchant_qr' THEN total_amount ELSE 0 END),0) AS unverif`).Scan(&trade).Error; err != nil {
		return nil, err
	}
	// Refunds aggregated separately; store filter without JOIN (refund store,
	// falling back to the order's store via subquery) to avoid row fan-out.
	refundQuery := func() *gorm.DB {
		q := s.db.Model(&model.RefundRecord{}).
			Where("merchant_id = ? AND status = ? AND created_at >= ? AND created_at < ?", merchantID, "success", start, end)
		if f.StoreID != 0 {
			q = q.Where("(store_id = ? OR (store_id IS NULL AND order_id IN (?)))", f.StoreID,
				s.db.Model(&model.Order{}).Select("id").Where("merchant_id = ? AND store_id = ?", merchantID, f.StoreID))
		}
		return q
	}
	var refund struct {
		Count  int64 `gorm:"column:count"`
		Amount int64 `gorm:"column:amount"`
		Manual int64 `gorm:"column:manual"`
		Unver  int64 `gorm:"column:unver"`
	}
	if err := refundQuery().Select(`COUNT(*) AS count,
		COALESCE(SUM(amount),0) AS amount,
		COALESCE(SUM(CASE WHEN raw_payload LIKE '%"manual_record"%' THEN amount ELSE 0 END),0) AS manual,
		COALESCE(SUM(CASE WHEN COALESCE(raw_payload,'') NOT LIKE '%"manual_record"%' THEN amount ELSE 0 END),0) AS unver`).Scan(&refund).Error; err != nil {
		return nil, err
	}
	// Daily detail: orders and refunds fetched separately, bucketed in Go so
	// daily sums reconcile exactly with the summary above.
	days := int(end.Sub(start).Hours() / 24)
	daily := make([]OpsAnalyticsDay, 0, days)
	byDate := map[string]*OpsAnalyticsDay{}
	for d := start; d.Before(end); d = d.AddDate(0, 0, 1) {
		daily = append(daily, OpsAnalyticsDay{Date: d.Format("2006-01-02")})
		byDate[daily[len(daily)-1].Date] = &daily[len(daily)-1]
	}
	var orderRows []struct {
		PaidAt      time.Time `gorm:"column:paid_at"`
		TotalAmount int64     `gorm:"column:total_amount"`
	}
	if err := tradeQuery().Select("paid_at, total_amount").Scan(&orderRows).Error; err != nil {
		return nil, err
	}
	for _, r := range orderRows {
		if p := byDate[r.PaidAt.In(beijingTimeZone).Format("2006-01-02")]; p != nil {
			p.TradeCents += r.TotalAmount
			p.OrderCount++
		}
	}
	var refundRows []struct {
		CreatedAt time.Time `gorm:"column:created_at"`
		Amount    int64     `gorm:"column:amount"`
	}
	if err := refundQuery().Select("created_at, amount").Scan(&refundRows).Error; err != nil {
		return nil, err
	}
	for _, r := range refundRows {
		if p := byDate[r.CreatedAt.In(beijingTimeZone).Format("2006-01-02")]; p != nil {
			p.RefundCents += r.Amount
		}
	}
	for i := range daily {
		daily[i].NetCents = daily[i].TradeCents - daily[i].RefundCents
		if daily[i].OrderCount > 0 {
			daily[i].AvgOrderCent = daily[i].TradeCents / daily[i].OrderCount
		}
	}
	// Product ranking from order_items of valid trades in the same window/store.
	products := []OpsAnalyticsProduct{}
	pq := s.db.Table("order_items").
		Select("order_items.product_name_snapshot AS name, SUM(order_items.quantity) AS quantity, SUM(order_items.amount) AS amount_cents, COUNT(DISTINCT order_items.order_id) AS order_count").
		Joins("JOIN orders ON orders.id = order_items.order_id").
		Where("orders.merchant_id = ? AND orders.order_type = ? AND "+ValidTradeAmountConditionFor("orders"), merchantID, "store_order").
		Where("orders.paid_at >= ? AND orders.paid_at < ?", start, end)
	if f.StoreID != 0 {
		pq = pq.Where("orders.store_id = ?", f.StoreID)
	}
	if err := pq.Group("order_items.product_name_snapshot").Order("amount_cents DESC").Limit(20).Scan(&products).Error; err != nil {
		return nil, err
	}
	// New customers: first valid trade (any store of the merchant) in window.
	var newCustomers int64
	nc := s.db.Model(&model.Order{}).Select("COUNT(DISTINCT customer_phone)").
		Where("merchant_id = ? AND order_type = ? AND "+ValidTradeAmountCondition, merchantID, "store_order").
		Where("paid_at >= ? AND paid_at < ? AND customer_phone <> ''", start, end).
		Where("customer_phone NOT IN (?)", s.db.Model(&model.Order{}).Select("DISTINCT customer_phone").
			Where("merchant_id = ? AND order_type = ? AND "+ValidTradeAmountCondition, merchantID, "store_order").
			Where("paid_at < ? AND customer_phone <> ''", start))
	if f.StoreID != 0 {
		nc = nc.Where("store_id = ?", f.StoreID)
	}
	if err := nc.Scan(&newCustomers).Error; err != nil {
		return nil, err
	}
	out := &OpsAnalytics{
		MerchantID: merchantID, StoreID: f.StoreID, Period: period,
		StartDate: start.Format("2006-01-02"), EndDate: end.AddDate(0, 0, -1).Format("2006-01-02"),
		TradeCents: trade.Amount, MerchantConfirmedCents: trade.Confirmed, UnverifiedCents: trade.Unverif,
		OrderCount: trade.Orders, NewCustomers: newCustomers,
		RefundCents: refund.Amount, RefundCount: refund.Count,
		ManualRefundCents: refund.Manual, UnverifiedRefundCents: refund.Unver,
		NetCents: trade.Amount - refund.Amount,
		Daily:    daily, Products: products, Source: EvidenceSystemRecorded,
		Definitions: map[string]string{
			"trade_cents":            "系统确认交易金额 L1=商家确认 L2+渠道验证 L3+来源未核实 L0，按 paid_at 归集，不等于渠道到账/营业额",
			"channel_verified_cents": "渠道验证到账 L3 未接入，返回 null 不显示 0",
			"refund_cents":           "系统记录退款 R1=商家登记 R1-M+渠道确认 R2+来源未核实 R1-U，按退款创建时间归集",
			"channel_refund_cents":   "渠道确认退款 R2 未接入，返回 null 不显示 0",
			"net_cents":              "系统记录净额=L1-R1，不截断可为负，非完整经营净收入、非计税凭证",
			"avg_order_cents":        "系统确认客单价=L1/有效订单数，分母为 0 时为 0 且页面显示暂无",
			"products":               "有效交易 order_items 明细聚合，退款不回冲商品销量/金额",
		},
	}
	if out.OrderCount > 0 {
		out.AvgOrderCents = out.TradeCents / out.OrderCount
	}
	return out, nil
}
