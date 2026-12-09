package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"go-web-gin-health/internal/model"

	"gorm.io/gorm"
)

// MerchantFinanceFilter mirrors the merchant finance page filters. Dates are
// inclusive Asia/Shanghai calendar dates in YYYY-MM-DD form (never the
// server-local zone, which may be UTC). Order rows are matched
// by COALESCE(paid_at, updated_at, created_at), exactly as the previous
// frontend aggregation did; refund rows are matched by refund created_at.
type MerchantFinanceFilter struct {
	StartDate      string
	EndDate        string
	StoreID        *uint
	Status         string
	PaymentChannel string
}

type merchantFinanceRange struct {
	start *time.Time
	end   *time.Time // exclusive
}

func parseMerchantFinanceRange(filter MerchantFinanceFilter) (merchantFinanceRange, error) {
	var out merchantFinanceRange
	if strings.TrimSpace(filter.StartDate) != "" {
		start, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(filter.StartDate), beijingTimeZone)
		if err != nil {
			return out, errors.New("invalid start_date")
		}
		out.start = &start
	}
	if strings.TrimSpace(filter.EndDate) != "" {
		endDay, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(filter.EndDate), beijingTimeZone)
		if err != nil {
			return out, errors.New("invalid end_date")
		}
		end := endDay.AddDate(0, 0, 1)
		out.end = &end
	}
	if out.start != nil && out.end != nil && !out.start.Before(*out.end) {
		return out, errors.New("start_date must not be after end_date")
	}
	return out, nil
}

func merchantFinanceChannelCondition(channel string) (string, []interface{}, error) {
	switch strings.TrimSpace(channel) {
	case "":
		return "", nil, nil
	case "merchant_qr":
		return "payment_channel LIKE ?", []interface{}{"%merchant_qr%"}, nil
	case "alipay":
		return "payment_channel NOT LIKE ? AND payment_channel LIKE ?", []interface{}{"%merchant_qr%", "%alipay%"}, nil
	case "mock_wechat":
		return "payment_channel NOT LIKE ? AND payment_channel NOT LIKE ? AND (payment_channel LIKE ? OR payment_channel LIKE ?)",
			[]interface{}{"%merchant_qr%", "%alipay%", "%wechat%", "%mock%"}, nil
	case "other":
		return "(payment_channel IS NULL OR payment_channel = '' OR (payment_channel NOT LIKE ? AND payment_channel NOT LIKE ? AND payment_channel NOT LIKE ? AND payment_channel NOT LIKE ?))",
			[]interface{}{"%merchant_qr%", "%alipay%", "%wechat%", "%mock%"}, nil
	default:
		return "", nil, errors.New("invalid payment_channel")
	}
}

var ErrStoreNotOwned = errors.New("store does not belong to merchant")

func (s *OrderService) validateMerchantStore(merchantID uint, storeID *uint) error {
	if storeID == nil {
		return nil
	}
	var n int64
	if err := s.db.Model(&model.Store{}).Where("id=? AND merchant_id=?", *storeID, merchantID).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return ErrStoreNotOwned
	}
	return nil
}
func (s *OrderService) merchantFinanceOrderQuery(merchantID uint, filter MerchantFinanceFilter) (*gorm.DB, error) {
	if merchantID == 0 {
		return nil, errors.New("merchant id is required")
	}
	if err := s.validateMerchantStore(merchantID, filter.StoreID); err != nil {
		return nil, err
	}
	rng, err := parseMerchantFinanceRange(filter)
	if err != nil {
		return nil, err
	}
	query := s.db.Model(&model.Order{}).
		Where("merchant_id = ? AND order_type = ?", merchantID, "store_order")
	if rng.start != nil {
		query = query.Where("COALESCE(paid_at, updated_at, created_at) >= ?", *rng.start)
	}
	if rng.end != nil {
		query = query.Where("COALESCE(paid_at, updated_at, created_at) < ?", *rng.end)
	}
	if filter.StoreID != nil {
		query = query.Where("store_id = ?", *filter.StoreID)
	}
	if strings.TrimSpace(filter.Status) != "" {
		query = query.Where("status = ?", strings.TrimSpace(filter.Status))
	}
	condition, args, err := merchantFinanceChannelCondition(filter.PaymentChannel)
	if err != nil {
		return nil, err
	}
	if condition != "" {
		query = query.Where(condition, args...)
	}
	return query, nil
}

const merchantFinanceExceptionCondition = `(
	status IN ('pending', 'failed', 'payment_confirming')
	OR refunded_amount > 0
	OR refund_status IN ('partial', 'full')
	OR (status IN ('accepted', 'completed') AND paid_at IS NOT NULL AND total_amount > 0 AND settlement_id IS NULL)
	OR (status IN ('received', 'accepted', 'completed') AND total_amount > 0 AND paid_at IS NULL)
)`

// MerchantFinanceSummary is the backend aggregate behind the PC finance
// page. Definitions intentionally match the old page:
//   - receivable: SUM(total_amount) for filtered store orders;
//   - paid/trade: paid_at IS NOT NULL AND total_amount > 0;
//   - refund: SUM(refund_records.amount) for successful refunds
//     (status = 'success' only; processing/unknown/pending_review/failed
//     rows are not money returned yet) created in range (store filter
//     uses refund store, falling back to the order store);
//   - net: paid_amount - refund_amount, not floored.
type MerchantFinanceSummary struct {
	OrderCount              int64             `json:"order_count"`
	ReceivableAmount        int64             `json:"receivable_amount"`
	PendingCustomerCount    int64             `json:"pending_customer_count"`
	PendingCustomerAmount   int64             `json:"pending_customer_amount"`
	UnconfirmedCount        int64             `json:"unconfirmed_count"`
	UnconfirmedAmount       int64             `json:"unconfirmed_amount"`
	PaidCount               int64             `json:"paid_count"`
	PaidAmount              int64             `json:"paid_amount"`
	RefundCount             int64             `json:"refund_count"`
	RefundAmount            int64             `json:"refund_amount"`
	NetAmount               int64             `json:"net_amount"`
	MerchantConfirmedAmount int64             `json:"merchant_confirmed_amount"`
	UnverifiedAmount        int64             `json:"unverified_amount"`
	ManualRefundAmount      int64             `json:"manual_refund_amount"`
	UnverifiedRefundAmount  int64             `json:"unverified_refund_amount"`
	AvgOrderAmount          int64             `json:"avg_order_amount"`
	RefundRatePercent       int64             `json:"refund_rate_percent"`
	ExceptionCount          int64             `json:"exception_count"`
	PendingSettlementCount  int64             `json:"pending_settlement_count"`
	Definitions             map[string]string `json:"definitions"`
}

func (s *OrderService) MerchantFinanceSummary(merchantID uint, filter MerchantFinanceFilter) (*MerchantFinanceSummary, error) {
	query, err := s.merchantFinanceOrderQuery(merchantID, filter)
	if err != nil {
		return nil, err
	}
	var row struct {
		OrderCount              int64
		ReceivableAmount        int64
		PendingCustomerCount    int64
		PendingCustomerAmount   int64
		UnconfirmedCount        int64
		UnconfirmedAmount       int64
		PaidCount               int64
		PaidAmount              int64
		MerchantConfirmedAmount int64
		UnverifiedAmount        int64
		ExceptionCount          int64
		PendingSettlementCount  int64
	}
	err = query.Select(`
		COUNT(*) AS order_count,
		COALESCE(SUM(total_amount), 0) AS receivable_amount,
		COALESCE(SUM(CASE WHEN status IN ('pending', 'failed') THEN 1 ELSE 0 END), 0) AS pending_customer_count,
		COALESCE(SUM(CASE WHEN status IN ('pending', 'failed') THEN total_amount ELSE 0 END), 0) AS pending_customer_amount,
		COALESCE(SUM(CASE WHEN status = 'payment_confirming' THEN 1 ELSE 0 END), 0) AS unconfirmed_count,
		COALESCE(SUM(CASE WHEN status = 'payment_confirming' THEN total_amount ELSE 0 END), 0) AS unconfirmed_amount,
		COALESCE(SUM(CASE WHEN paid_at IS NOT NULL AND total_amount > 0 THEN 1 ELSE 0 END), 0) AS paid_count,
		COALESCE(SUM(CASE WHEN paid_at IS NOT NULL AND total_amount > 0 THEN total_amount ELSE 0 END), 0) AS paid_amount,
		COALESCE(SUM(CASE WHEN paid_at IS NOT NULL AND total_amount > 0 AND payment_channel='merchant_qr' THEN total_amount ELSE 0 END),0) AS merchant_confirmed_amount,
		COALESCE(SUM(CASE WHEN paid_at IS NOT NULL AND total_amount > 0 AND COALESCE(payment_channel,'')<>'merchant_qr' THEN total_amount ELSE 0 END),0) AS unverified_amount,
		COALESCE(SUM(CASE WHEN ` + merchantFinanceExceptionCondition + ` THEN 1 ELSE 0 END), 0) AS exception_count,
		COALESCE(SUM(CASE WHEN status IN ('accepted', 'completed') AND paid_at IS NOT NULL AND total_amount > 0 AND settlement_id IS NULL THEN 1 ELSE 0 END), 0) AS pending_settlement_count
	`).Scan(&row).Error
	if err != nil {
		return nil, err
	}

	rng, _ := parseMerchantFinanceRange(filter)
	refundQuery := s.db.Model(&model.RefundRecord{}).
		Joins("LEFT JOIN orders ON orders.id = refund_records.order_id").
		Where("refund_records.merchant_id = ? AND refund_records.status = ?", merchantID, "success")
	if rng.start != nil {
		refundQuery = refundQuery.Where("refund_records.created_at >= ?", *rng.start)
	}
	if rng.end != nil {
		refundQuery = refundQuery.Where("refund_records.created_at < ?", *rng.end)
	}
	if filter.StoreID != nil {
		refundQuery = refundQuery.Where("COALESCE(refund_records.store_id, orders.store_id) = ?", *filter.StoreID)
	}
	var refundRow struct {
		RefundCount            int64
		RefundAmount           int64
		ManualRefundAmount     int64
		UnverifiedRefundAmount int64
	}
	if err := refundQuery.Select("COUNT(*) AS refund_count, COALESCE(SUM(refund_records.amount),0) AS refund_amount, COALESCE(SUM(CASE WHEN refund_records.raw_payload LIKE '%\"manual_record\"%' THEN refund_records.amount ELSE 0 END),0) AS manual_refund_amount, COALESCE(SUM(CASE WHEN COALESCE(refund_records.raw_payload,'') NOT LIKE '%\"manual_record\"%' THEN refund_records.amount ELSE 0 END),0) AS unverified_refund_amount").Scan(&refundRow).Error; err != nil {
		return nil, err
	}

	summary := &MerchantFinanceSummary{
		OrderCount:            row.OrderCount,
		ReceivableAmount:      row.ReceivableAmount,
		PendingCustomerCount:  row.PendingCustomerCount,
		PendingCustomerAmount: row.PendingCustomerAmount,
		UnconfirmedCount:      row.UnconfirmedCount,
		UnconfirmedAmount:     row.UnconfirmedAmount,
		PaidCount:             row.PaidCount,
		PaidAmount:            row.PaidAmount, MerchantConfirmedAmount: row.MerchantConfirmedAmount, UnverifiedAmount: row.UnverifiedAmount, ManualRefundAmount: refundRow.ManualRefundAmount, UnverifiedRefundAmount: refundRow.UnverifiedRefundAmount,
		RefundCount:            refundRow.RefundCount,
		RefundAmount:           refundRow.RefundAmount,
		ExceptionCount:         row.ExceptionCount,
		PendingSettlementCount: row.PendingSettlementCount,
		Definitions: map[string]string{
			"receivable_amount": "筛选范围内门店订单 total_amount 合计",
			"paid_amount":       "paid_at 非空且 total_amount 大于 0 的订单 total_amount 合计",
			"refund_amount":     "筛选范围内创建的成功退款（status=success）amount 合计，处理中/待复核/失败退款不计",
			"net_amount":        "系统记录净额=系统确认交易金额-系统记录退款金额，不截断可为负，非完整经营净收入、非计税凭证", "paid_amount_note": "系统确认交易金额，含商家确认与来源未核实，不等于渠道到账",
		},
	}
	summary.NetAmount = summary.PaidAmount - summary.RefundAmount
	if summary.PaidCount > 0 {
		summary.AvgOrderAmount = summary.PaidAmount / summary.PaidCount
	}
	if summary.PaidAmount > 0 {
		summary.RefundRatePercent = (summary.RefundAmount*100 + summary.PaidAmount/2) / summary.PaidAmount
	}
	return summary, nil
}

// MerchantFinanceOrders returns one page of income or exception detail rows.
// kind=income keeps only confirmed-paid orders; kind=exception keeps the
// finance page's exception definition. Other kinds return filtered orders.
func (s *OrderService) MerchantFinanceOrders(merchantID uint, filter MerchantFinanceFilter, kind string, page, pageSize int) ([]model.Order, int64, error) {
	query, err := s.merchantFinanceOrderQuery(merchantID, filter)
	if err != nil {
		return nil, 0, err
	}
	switch strings.TrimSpace(kind) {
	case "", "all":
	case "income":
		query = query.Where("paid_at IS NOT NULL AND total_amount > 0")
	case "exception":
		query = query.Where(merchantFinanceExceptionCondition)
	default:
		return nil, 0, errors.New("invalid finance order kind")
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var orders []model.Order
	if err := query.Preload("Store").Order("id desc").Offset((page - 1) * pageSize).Limit(pageSize).Find(&orders).Error; err != nil {
		return nil, 0, err
	}
	if err := NewTableOrderingService(s.db, s).AttachTableNumbers(orders); err != nil {
		return nil, 0, err
	}
	return orders, total, nil
}

// MerchantRefundsPage is the refund detail list behind the finance page.
// Unlike the summary aggregate it keeps every status visible (with the
// status on each row) so the merchant can reconcile processing or
// pending-review refunds; only the summary counts success rows as money
// returned.
func (s *OrderService) MerchantRefundsPage(merchantID uint, filter MerchantFinanceFilter, page, pageSize int) ([]model.RefundRecord, int64, error) {
	if merchantID == 0 {
		return nil, 0, errors.New("merchant id is required")
	}
	if err := s.validateMerchantStore(merchantID, filter.StoreID); err != nil {
		return nil, 0, err
	}
	rng, err := parseMerchantFinanceRange(filter)
	if err != nil {
		return nil, 0, err
	}
	query := s.db.Model(&model.RefundRecord{}).
		Joins("LEFT JOIN orders ON orders.id = refund_records.order_id").
		Where("refund_records.merchant_id = ?", merchantID)
	if rng.start != nil {
		query = query.Where("refund_records.created_at >= ?", *rng.start)
	}
	if rng.end != nil {
		query = query.Where("refund_records.created_at < ?", *rng.end)
	}
	if filter.StoreID != nil {
		query = query.Where("COALESCE(refund_records.store_id, orders.store_id) = ?", *filter.StoreID)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []model.RefundRecord
	err = query.Preload("Order").Preload("Order.Store").
		Order("refund_records.id desc").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error
	return list, total, err
}

func (s *OrderService) merchantSettlementSummary(merchantID uint) (*MerchantSettlementSummary, error) {
	var settlementRow struct {
		SettlementCount        int64
		PendingSettlementCount int64
		PaidSettlementCount    int64
		PaidSettlementAmount   int64
	}
	err := s.db.Model(&model.MerchantSettlement{}).
		Where("merchant_id = ?", merchantID).
		Select(`
			COUNT(*) AS settlement_count,
			COALESCE(SUM(CASE WHEN status = 'pending' THEN 1 ELSE 0 END), 0) AS pending_settlement_count,
			COALESCE(SUM(CASE WHEN status = 'paid' THEN 1 ELSE 0 END), 0) AS paid_settlement_count,
			COALESCE(SUM(CASE WHEN status = 'paid' THEN net_amount_cents ELSE 0 END), 0) AS paid_settlement_amount
		`).Scan(&settlementRow).Error
	if err != nil {
		return nil, err
	}
	var pendingRow struct {
		PendingOrderCount   int64
		PendingOrderAmount  int64
		PendingRefundAmount int64
	}
	err = s.db.Model(&model.Order{}).
		Where("merchant_id = ? AND order_type = ? AND settlement_id IS NULL", merchantID, "store_order").
		Where("status IN ? AND paid_at IS NOT NULL AND total_amount > 0", []string{"accepted", "completed"}).
		Select(`
			COUNT(*) AS pending_order_count,
			COALESCE(SUM(total_amount), 0) AS pending_order_amount,
			COALESCE(SUM(refunded_amount), 0) AS pending_refund_amount
		`).Scan(&pendingRow).Error
	if err != nil {
		return nil, err
	}
	summary := &MerchantSettlementSummary{
		PendingOrderCount:      pendingRow.PendingOrderCount,
		PendingOrderAmount:     pendingRow.PendingOrderAmount,
		PendingRefundAmount:    pendingRow.PendingRefundAmount,
		SettlementCount:        settlementRow.SettlementCount,
		PendingSettlementCount: settlementRow.PendingSettlementCount,
		PaidSettlementCount:    settlementRow.PaidSettlementCount,
		PaidSettlementAmount:   settlementRow.PaidSettlementAmount,
	}
	summary.PendingNetAmount = summary.PendingOrderAmount - summary.PendingRefundAmount
	if summary.PendingNetAmount < 0 {
		summary.PendingNetAmount = 0
	}
	return summary, nil
}

func (s *OrderService) MerchantSettlementsPage(merchantID uint, page, pageSize int) (*MerchantSettlementSummary, []model.MerchantSettlement, int64, error) {
	summary, err := s.merchantSettlementSummary(merchantID)
	if err != nil {
		return nil, nil, 0, err
	}
	var total int64
	query := s.db.Model(&model.MerchantSettlement{}).Where("merchant_id = ?", merchantID)
	if err := query.Count(&total).Error; err != nil {
		return nil, nil, 0, err
	}
	var list []model.MerchantSettlement
	if err := query.Order("id desc").Offset((page - 1) * pageSize).Limit(pageSize).Find(&list).Error; err != nil {
		return nil, nil, 0, err
	}
	return summary, list, total, nil
}

type MerchantFinanceMonthlyDay struct {
	Day     string `json:"day"`
	Orders  int64  `json:"orders"`
	Revenue int64  `json:"revenue"`
}

// MerchantFinanceMonthly mirrors the mobile finance page under the P1-B
// unified evidence grading: order counts by created_at month; trade
// L1=L2+L3+L0 by paid_at month (ValidTradeAmountCondition, L3 channel
// verification not connected = null); refund R1=R1-M+R2+R1-U from
// successful refund_records by refund created_at month (R2 null);
// net = L1-R1 not floored. Orders and refunds are aggregated separately
// (no JOIN-then-SUM). All month boundaries are Asia/Shanghai.
type MerchantFinanceMonthly struct {
	Month              string `json:"month"`
	MonthOrders        int64  `json:"month_orders"`
	PaidCount          int64  `json:"paid_count"`
	PaidAmount         int64  `json:"paid_amount"`
	AvgPaidOrderAmount int64  `json:"avg_paid_order_amount"`
	RefundAmount       int64  `json:"refund_amount"`
	// Evidence grading aligned with OpsAnalytics (P1-B). Channel fields
	// stay nil (JSON null) while channel verification is not connected.
	MerchantConfirmedAmount int64                       `json:"merchant_confirmed_amount"` // L2
	ChannelVerifiedAmount   *int64                      `json:"channel_verified_amount"`   // L3, null
	UnverifiedAmount        int64                       `json:"unverified_amount"`         // L0
	ManualRefundAmount      int64                       `json:"manual_refund_amount"`      // R1-M
	ChannelRefundAmount     *int64                      `json:"channel_refund_amount"`     // R2, null
	UnverifiedRefundAmount  int64                       `json:"unverified_refund_amount"`  // R1-U
	NetAmount               int64                       `json:"net_amount"`                // L1-R1, may be negative
	CompletedCount          int64                       `json:"completed_count"`
	RefundedOrderCount      int64                       `json:"refunded_order_count"`
	RefundRatePercent       float64                     `json:"refund_rate_percent"`
	Daily                   []MerchantFinanceMonthlyDay `json:"daily"`
}

func (s *OrderService) MerchantFinanceMonthly(merchantID uint, month string) (*MerchantFinanceMonthly, error) {
	if merchantID == 0 {
		return nil, errors.New("merchant id is required")
	}
	start, err := time.ParseInLocation("2006-01", strings.TrimSpace(month), beijingTimeZone)
	if err != nil {
		return nil, errors.New("invalid month")
	}
	end := start.AddDate(0, 1, 0)
	base := func() *gorm.DB {
		return s.db.Model(&model.Order{}).Where("merchant_id = ? AND order_type = ?", merchantID, "store_order")
	}
	var createdRow struct {
		MonthOrders        int64
		CompletedCount     int64
		RefundedOrderCount int64
	}
	err = base().Where("created_at >= ? AND created_at < ?", start, end).Select(`
		COUNT(*) AS month_orders,
		COALESCE(SUM(CASE WHEN status = 'completed' THEN 1 ELSE 0 END), 0) AS completed_count,
		COALESCE(SUM(CASE WHEN refunded_amount > 0 THEN 1 ELSE 0 END), 0) AS refunded_order_count
	`).Scan(&createdRow).Error
	if err != nil {
		return nil, err
	}
	var paidRow struct {
		PaidCount  int64
		PaidAmount int64
		Confirmed  int64
		Unverif    int64
	}
	err = base().Where("paid_at >= ? AND paid_at < ? AND "+ValidTradeAmountCondition, start, end).
		Select(`COUNT(*) AS paid_count, COALESCE(SUM(total_amount), 0) AS paid_amount,
			COALESCE(SUM(CASE WHEN payment_channel='merchant_qr' THEN total_amount ELSE 0 END),0) AS confirmed,
			COALESCE(SUM(CASE WHEN COALESCE(payment_channel,'')<>'merchant_qr' THEN total_amount ELSE 0 END),0) AS unverif`).Scan(&paidRow).Error
	if err != nil {
		return nil, err
	}
	var refundRow struct {
		Amount int64
		Manual int64
		Unver  int64
	}
	err = s.db.Model(&model.RefundRecord{}).
		Where("merchant_id = ? AND status = ? AND created_at >= ? AND created_at < ?", merchantID, "success", start, end).
		Select(`COALESCE(SUM(amount),0) AS amount,
			COALESCE(SUM(CASE WHEN raw_payload LIKE '%"manual_record"%' THEN amount ELSE 0 END),0) AS manual,
			COALESCE(SUM(CASE WHEN COALESCE(raw_payload,'') NOT LIKE '%"manual_record"%' THEN amount ELSE 0 END),0) AS unver`).Scan(&refundRow).Error
	if err != nil {
		return nil, err
	}
	out := &MerchantFinanceMonthly{
		Month:                   start.Format("2006-01"),
		MonthOrders:             createdRow.MonthOrders,
		PaidCount:               paidRow.PaidCount,
		PaidAmount:              paidRow.PaidAmount,
		RefundAmount:            refundRow.Amount,
		MerchantConfirmedAmount: paidRow.Confirmed,
		UnverifiedAmount:        paidRow.Unverif,
		ManualRefundAmount:      refundRow.Manual,
		UnverifiedRefundAmount:  refundRow.Unver,
		NetAmount:               paidRow.PaidAmount - refundRow.Amount,
		CompletedCount:          createdRow.CompletedCount,
		RefundedOrderCount:      createdRow.RefundedOrderCount,
		Daily:                   []MerchantFinanceMonthlyDay{},
	}
	if out.PaidCount > 0 {
		out.AvgPaidOrderAmount = out.PaidAmount / out.PaidCount
	}
	if out.MonthOrders > 0 {
		out.RefundRatePercent = float64(out.RefundedOrderCount) * 100 / float64(out.MonthOrders)
	}
	daysInMonth := end.AddDate(0, 0, -1).Day()
	firstDay := daysInMonth - 13
	if firstDay < 1 {
		firstDay = 1
	}
	for day := firstDay; day <= daysInMonth; day++ {
		dayStart := time.Date(start.Year(), start.Month(), day, 0, 0, 0, 0, beijingTimeZone)
		dayEnd := dayStart.AddDate(0, 0, 1)
		var dayRow struct {
			Orders  int64
			Revenue int64
		}
		err = base().Where("paid_at >= ? AND paid_at < ? AND total_amount > 0", dayStart, dayEnd).
			Select("COUNT(*) AS orders, COALESCE(SUM(total_amount), 0) AS revenue").Scan(&dayRow).Error
		if err != nil {
			return nil, err
		}
		out.Daily = append(out.Daily, MerchantFinanceMonthlyDay{
			Day: fmt.Sprintf("%02d", day), Orders: dayRow.Orders, Revenue: dayRow.Revenue,
		})
	}
	return out, nil
}

type MerchantPromotionEffect struct {
	PromotionID    uint  `json:"promotion_id"`
	OrderCount     int64 `json:"order_count"`
	PaidCount      int64 `json:"paid_count"`
	DiscountAmount int64 `json:"discount_amount"`
	RevenueAmount  int64 `json:"revenue_amount"`
}

type MerchantPromotionEffects struct {
	Summary         MerchantPromotionEffect   `json:"summary"`
	Effects         []MerchantPromotionEffect `json:"effects"`
	PromotionCounts map[string]int64          `json:"promotion_counts"`
	Definitions     map[string]string         `json:"definitions"`
}

// MerchantPromotionEffects aggregates promotion-attributed store orders in
// SQL. Only confirmed-paid orders count (paid_at non-null and
// total_amount > 0, the frozen valid-trade definition): an unpaid order
// locked a promotion but produced no effect yet. orders.discount_amount
// mixes the promotion discount with any reward-coupon discount spent on
// the same order, so the coupon face amount (joined via
// orders.referral_coupon_id) is subtracted back out — the coupon part is
// reported by the coupon/share stats and must not be counted twice as
// promotion effect. For a paid order with total_amount > 0 the coupon was
// applied in full (a capped coupon would have zeroed the payable), so the
// subtraction is exact; the per-order floor at 0 only guards legacy rows.
func (s *OrderService) MerchantPromotionEffects(merchantID uint) (*MerchantPromotionEffects, error) {
	if merchantID == 0 {
		return nil, errors.New("merchant id is required")
	}
	var effects []MerchantPromotionEffect
	err := s.db.Model(&model.Order{}).
		Joins("LEFT JOIN referral_coupons ON referral_coupons.id = orders.referral_coupon_id AND referral_coupons.merchant_id = orders.merchant_id").
		Where("orders.merchant_id = ? AND orders.order_type = ? AND orders.promotion_id IS NOT NULL", merchantID, "store_order").
		Where(ValidTradeAmountConditionFor("orders")).
		Select(`
			orders.promotion_id AS promotion_id,
			COUNT(*) AS order_count,
			COUNT(*) AS paid_count,
			COALESCE(SUM(CASE WHEN orders.discount_amount > COALESCE(referral_coupons.amount, 0) THEN orders.discount_amount - COALESCE(referral_coupons.amount, 0) ELSE 0 END), 0) AS discount_amount,
			COALESCE(SUM(orders.total_amount), 0) AS revenue_amount
		`).
		Group("orders.promotion_id").Order("orders.promotion_id ASC").Scan(&effects).Error
	if err != nil {
		return nil, err
	}
	if effects == nil {
		effects = []MerchantPromotionEffect{}
	}
	out := &MerchantPromotionEffects{
		Effects:         effects,
		PromotionCounts: map[string]int64{"published": 0, "draft": 0, "inactive": 0},
		Definitions: map[string]string{
			"order_count":     "关联该活动且已支付（paid_at 非空且 total_amount 大于 0）的门店订单数，未支付订单不计",
			"paid_count":      "同 order_count：活动效果只统计已支付订单",
			"discount_amount": "已支付关联订单的活动优惠合计（discount_amount 扣除同单使用的奖励券面额，奖励券不在活动效果里重复计）",
			"revenue_amount":  "已支付关联订单 total_amount 合计",
		},
	}
	for _, effect := range effects {
		out.Summary.OrderCount += effect.OrderCount
		out.Summary.PaidCount += effect.PaidCount
		out.Summary.DiscountAmount += effect.DiscountAmount
		out.Summary.RevenueAmount += effect.RevenueAmount
	}
	type statusCount struct {
		Status string
		Count  int64
	}
	var counts []statusCount
	if err := s.db.Model(&model.Promotion{}).Where("merchant_id = ?", merchantID).
		Select("status, COUNT(*) AS count").Group("status").Scan(&counts).Error; err != nil {
		return nil, err
	}
	for _, row := range counts {
		out.PromotionCounts[row.Status] = row.Count
	}
	return out, nil
}
