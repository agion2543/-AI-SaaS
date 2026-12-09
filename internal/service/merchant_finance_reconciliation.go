package service

import (
	"errors"
	"strings"
	"time"

	"go-web-gin-health/internal/model"
)

// MerchantFinanceReconciliationDisclaimer labels every reconciliation
// export. The figures are this platform's own business flow only; they are
// not a tax document and say nothing about the store's total revenue
// (cash, other platforms and offline sales never reach this system).
const MerchantFinanceReconciliationDisclaimer = "业务流水，非计税凭证；仅本平台交易，不等于门店全部营收"

// demoOrderNoPrefix marks seeded demonstration rows (bootstrap demo
// dataset: DEMO-SF-*, DEMO-HA-* orders, DEMO-REFUND-* refunds). Real
// customer orders are SORD<timestamp> and never carry this prefix, so
// reconciliation excludes demo rows outright and reports how many were
// excluded instead of silently mixing them into merchant figures.
const demoOrderNoPrefix = "DEMO-"

// MerchantFinanceReconciliationRequest selects the reconciliation window.
// Period is "week" (Monday-Sunday containing AnchorDate), "month"
// (calendar month containing AnchorDate) or "custom"/"" (explicit
// StartDate-EndDate). All dates are Asia/Shanghai calendar dates.
type MerchantFinanceReconciliationRequest struct {
	Period     string
	AnchorDate string
	StartDate  string
	EndDate    string
	StoreID    *uint
}

type MerchantFinanceReconciliationDay struct {
	Date           string `json:"date"`
	OrderCount     int64  `json:"order_count"`
	PaidAmount     int64  `json:"paid_amount"`
	DiscountAmount int64  `json:"discount_amount"`
	CouponAmount   int64  `json:"coupon_amount"`
	RefundCount    int64  `json:"refund_count"`
	RefundAmount   int64  `json:"refund_amount"`
	NetAmount      int64  `json:"net_amount"`
}

// MerchantFinanceReconciliation is the weekly/monthly reconciliation
// summary behind the PC finance export pack. Definitions:
//   - paid_amount （实收）: store orders with paid_at inside the window and
//     total_amount > 0 (the frozen valid-trade definition), summed by
//     total_amount. Unlike the finance page summary there is no
//     COALESCE(paid_at, updated_at, created_at) fallback: reconciliation
//     anchors on the payment date only.
//   - discount_amount （折扣） + coupon_amount （赠券）: orders.discount_amount
//     already mixes the promotion discount with any reward-coupon amount
//     spent on the same order (see MerchantPromotionEffects). The coupon
//     face amount (referral_coupons.amount via referral_coupon_id, capped
//     at the order's discount_amount) is reported as coupon_amount and
//     subtracted from discount_amount, so the two never double-count and
//     discount_amount + coupon_amount = SUM(discount_amount).
//   - refund_amount: successful refunds only (status = 'success')
//     created inside the window; processing/pending_review/failed rows
//     are not money returned yet.
//   - net_amount: paid_amount - refund_amount, not floored. Refunds are
//     bucketed by refund date, so a refund for an earlier period's order
//     still reduces this period's net and can make it negative; flooring
//     at 0 (per day or per period) would break daily-to-total addition.
//   - demo rows (order_no / refund_no with the DEMO- prefix) are excluded
//     from every figure and counted in excluded_demo_*.
//
// Amounts are cents, matching the rest of the finance API. No customer
// identifier (phone/name/IDs) is selected or returned.
type MerchantFinanceReconciliation struct {
	Period                  string                             `json:"period"`
	StartDate               string                             `json:"start_date"`
	EndDate                 string                             `json:"end_date"`
	OrderCount              int64                              `json:"order_count"`
	PaidAmount              int64                              `json:"paid_amount"`
	DiscountAmount          int64                              `json:"discount_amount"`
	CouponAmount            int64                              `json:"coupon_amount"`
	RefundCount             int64                              `json:"refund_count"`
	RefundAmount            int64                              `json:"refund_amount"`
	NetAmount               int64                              `json:"net_amount"`
	ExcludedDemoOrderCount  int64                              `json:"excluded_demo_order_count"`
	ExcludedDemoRefundCount int64                              `json:"excluded_demo_refund_count"`
	Daily                   []MerchantFinanceReconciliationDay `json:"daily"`
	Disclaimer              string                             `json:"disclaimer"`
	Definitions             map[string]string                  `json:"definitions"`
}

const merchantFinanceReconciliationMaxDays = 366

func resolveMerchantFinanceReconciliationRange(req MerchantFinanceReconciliationRequest, now time.Time) (period string, start, endExclusive time.Time, err error) {
	period = strings.TrimSpace(req.Period)
	parseDay := func(raw string) (time.Time, error) {
		return time.ParseInLocation("2006-01-02", strings.TrimSpace(raw), beijingTimeZone)
	}
	switch period {
	case "week", "month":
		anchor := now.In(beijingTimeZone)
		if strings.TrimSpace(req.AnchorDate) != "" {
			anchor, err = parseDay(req.AnchorDate)
			if err != nil {
				return "", start, endExclusive, errors.New("invalid anchor_date")
			}
		}
		anchorDay := time.Date(anchor.Year(), anchor.Month(), anchor.Day(), 0, 0, 0, 0, beijingTimeZone)
		if period == "week" {
			// Monday-start week, matching the PC finance page.
			offset := (int(anchorDay.Weekday()) + 6) % 7
			start = anchorDay.AddDate(0, 0, -offset)
			endExclusive = start.AddDate(0, 0, 7)
		} else {
			start = time.Date(anchorDay.Year(), anchorDay.Month(), 1, 0, 0, 0, 0, beijingTimeZone)
			endExclusive = start.AddDate(0, 1, 0)
		}
	case "", "custom":
		period = "custom"
		if strings.TrimSpace(req.StartDate) == "" || strings.TrimSpace(req.EndDate) == "" {
			return "", start, endExclusive, errors.New("start_date and end_date are required for custom period")
		}
		start, err = parseDay(req.StartDate)
		if err != nil {
			return "", start, endExclusive, errors.New("invalid start_date")
		}
		endDay, parseErr := parseDay(req.EndDate)
		if parseErr != nil {
			return "", start, endExclusive, errors.New("invalid end_date")
		}
		endExclusive = endDay.AddDate(0, 0, 1)
		if !start.Before(endExclusive) {
			return "", start, endExclusive, errors.New("start_date must not be after end_date")
		}
	default:
		return "", start, endExclusive, errors.New("invalid period")
	}
	if days := int(endExclusive.Sub(start).Hours() / 24); days > merchantFinanceReconciliationMaxDays {
		return "", start, endExclusive, errors.New("reconciliation range must not exceed 366 days")
	}
	return period, start, endExclusive, nil
}

func (s *OrderService) MerchantFinanceReconciliation(merchantID uint, req MerchantFinanceReconciliationRequest) (*MerchantFinanceReconciliation, error) {
	if merchantID == 0 {
		return nil, errors.New("merchant id is required")
	}
	if err := s.validateMerchantStore(merchantID, req.StoreID); err != nil {
		return nil, err
	}
	period, start, endExclusive, err := resolveMerchantFinanceReconciliationRange(req, time.Now())
	if err != nil {
		return nil, err
	}

	// Minimal columns only — never customer phone/name. Rows are bucketed
	// by Asia/Shanghai calendar day in Go so the result does not depend on
	// the database session timezone (DATE(paid_at) would).
	type orderRow struct {
		OrderNo        string
		PaidAt         *time.Time
		TotalAmount    int64
		DiscountAmount int64
		CouponAmount   int64
	}
	orderQuery := s.db.Model(&model.Order{}).
		Joins("LEFT JOIN referral_coupons ON referral_coupons.id = orders.referral_coupon_id AND referral_coupons.merchant_id = orders.merchant_id").
		Where("orders.merchant_id = ? AND orders.order_type = ?", merchantID, "store_order").
		Where("orders.paid_at >= ? AND orders.paid_at < ? AND orders.total_amount > 0", start, endExclusive)
	if req.StoreID != nil {
		orderQuery = orderQuery.Where("orders.store_id = ?", *req.StoreID)
	}
	var orderRows []orderRow
	if err := orderQuery.Select("orders.order_no AS order_no, orders.paid_at AS paid_at, orders.total_amount AS total_amount, orders.discount_amount AS discount_amount, COALESCE(referral_coupons.amount, 0) AS coupon_amount").
		Scan(&orderRows).Error; err != nil {
		return nil, err
	}

	type refundRow struct {
		RefundNo  string
		OrderNo   string
		CreatedAt time.Time
		Amount    int64
	}
	refundQuery := s.db.Model(&model.RefundRecord{}).
		Joins("LEFT JOIN orders ON orders.id = refund_records.order_id").
		Where("refund_records.merchant_id = ? AND refund_records.status = ?", merchantID, "success").
		Where("refund_records.created_at >= ? AND refund_records.created_at < ?", start, endExclusive)
	if req.StoreID != nil {
		refundQuery = refundQuery.Where("COALESCE(refund_records.store_id, orders.store_id) = ?", *req.StoreID)
	}
	var refundRows []refundRow
	if err := refundQuery.Select("refund_records.refund_no AS refund_no, COALESCE(orders.order_no, '') AS order_no, refund_records.created_at AS created_at, refund_records.amount AS amount").
		Scan(&refundRows).Error; err != nil {
		return nil, err
	}

	out := &MerchantFinanceReconciliation{
		Period:     period,
		StartDate:  start.Format("2006-01-02"),
		EndDate:    endExclusive.AddDate(0, 0, -1).Format("2006-01-02"),
		Daily:      []MerchantFinanceReconciliationDay{},
		Disclaimer: MerchantFinanceReconciliationDisclaimer,
		Definitions: map[string]string{
			"paid_amount":     "周期内 paid_at 非空且 total_amount 大于 0 的门店订单 total_amount 合计（按支付日期归集）",
			"discount_amount": "已支付订单 discount_amount 合计扣除同单奖励券面额后的活动等折扣，赠券不在折扣里重复计",
			"coupon_amount":   "已支付订单使用的奖励券面额合计（以同单 discount_amount 为上限），与折扣合计等于 discount_amount 总额",
			"refund_amount":   "周期内创建的成功退款（status=success）amount 合计（按退款日期归集），处理中/待复核/失败退款不计",
			"net_amount":      "paid_amount - refund_amount（不取0下限，退款按退款日期归集时可为负，日净额合计等于周期净额）",
			"excluded_demo":   "order_no/refund_no 以 DEMO- 开头的演示数据不计入任何金额，仅统计排除笔数",
			"disclaimer":      MerchantFinanceReconciliationDisclaimer,
		},
	}
	days := int(endExclusive.Sub(start).Hours() / 24)
	dayIndex := make(map[string]int, days)
	for i := 0; i < days; i++ {
		date := start.AddDate(0, 0, i).Format("2006-01-02")
		dayIndex[date] = len(out.Daily)
		out.Daily = append(out.Daily, MerchantFinanceReconciliationDay{Date: date})
	}
	for _, row := range orderRows {
		if strings.HasPrefix(row.OrderNo, demoOrderNoPrefix) {
			out.ExcludedDemoOrderCount++
			continue
		}
		coupon := row.CouponAmount
		if coupon > row.DiscountAmount {
			coupon = row.DiscountAmount
		}
		if coupon < 0 {
			coupon = 0
		}
		discount := row.DiscountAmount - coupon
		if discount < 0 {
			discount = 0
		}
		out.OrderCount++
		out.PaidAmount += row.TotalAmount
		out.DiscountAmount += discount
		out.CouponAmount += coupon
		if row.PaidAt != nil {
			if idx, ok := dayIndex[row.PaidAt.In(beijingTimeZone).Format("2006-01-02")]; ok {
				day := &out.Daily[idx]
				day.OrderCount++
				day.PaidAmount += row.TotalAmount
				day.DiscountAmount += discount
				day.CouponAmount += coupon
			}
		}
	}
	for _, row := range refundRows {
		if strings.HasPrefix(row.RefundNo, demoOrderNoPrefix) || strings.HasPrefix(row.OrderNo, demoOrderNoPrefix) {
			out.ExcludedDemoRefundCount++
			continue
		}
		out.RefundCount++
		out.RefundAmount += row.Amount
		if idx, ok := dayIndex[row.CreatedAt.In(beijingTimeZone).Format("2006-01-02")]; ok {
			day := &out.Daily[idx]
			day.RefundCount++
			day.RefundAmount += row.Amount
		}
	}
	out.NetAmount = out.PaidAmount - out.RefundAmount
	for i := range out.Daily {
		out.Daily[i].NetAmount = out.Daily[i].PaidAmount - out.Daily[i].RefundAmount
	}
	return out, nil
}
