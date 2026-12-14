package service

import (
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"go-web-gin-health/internal/model"
)

type DashboardService struct {
	db *gorm.DB
}

func NewDashboardService(db *gorm.DB) *DashboardService {
	return &DashboardService{db: db}
}

// SummaryWithRange aggregates the platform dashboard. includeAudit must
// come from the caller's authenticated admin permissions (super_admin or
// the system_admin permission, matching the audit-logs route gate): when
// false the audit-log query is skipped entirely and recent_audit_logs is
// omitted from the result, so dashboard access (read_only) can never be
// used as a bypass around the audit-log permission. Every query is
// fail-fast: the first database error aborts the summary with the module
// name wrapped in, so a failed query can never masquerade as zero users,
// zero revenue, or an empty risk/patrol list (P1-7).
func (s *DashboardService) SummaryWithRange(startValue, endValue string, includeAudit bool) (map[string]interface{}, error) {
	start, end := dashboardRange(startValue, endValue)
	var userCount int64
	var merchantCount int64
	var orderCount int64
	var paymentCount int64
	var totalRevenue int64
	var platformSubscriptionRevenue int64
	var customerTradeRevenue int64
	var totalRefundAmount int64
	var rangeRefundAmount int64
	var pendingSettlementCount int64
	var pendingSettlementAmount int64
	var pendingRefundCount int64
	var todayUsers int64
	var rangeUsers int64
	var rangeOrders int64
	var rangeRevenue int64

	if err := s.db.Model(&model.User{}).Count(&userCount).Error; err != nil {
		return nil, fmt.Errorf("dashboard user_count: %w", err)
	}
	if err := s.db.Model(&model.Merchant{}).Count(&merchantCount).Error; err != nil {
		return nil, fmt.Errorf("dashboard merchant_count: %w", err)
	}
	if err := s.db.Model(&model.Order{}).Count(&orderCount).Error; err != nil {
		return nil, fmt.Errorf("dashboard order_count: %w", err)
	}
	if err := s.db.Model(&model.PaymentRecord{}).Count(&paymentCount).Error; err != nil {
		return nil, fmt.Errorf("dashboard payment_count: %w", err)
	}
	if err := s.db.Model(&model.PaymentRecord{}).Where("status = ?", "success").Select("COALESCE(SUM(amount),0)").Scan(&totalRevenue).Error; err != nil {
		return nil, fmt.Errorf("dashboard total_revenue: %w", err)
	}
	if err := s.db.Model(&model.Order{}).Where("status = ? AND paid_at IS NOT NULL AND order_type = ?", "paid", "merchant_subscription").Select("COALESCE(SUM(total_amount),0)").Scan(&platformSubscriptionRevenue).Error; err != nil {
		return nil, fmt.Errorf("dashboard platform_subscription_revenue: %w", err)
	}
	if err := s.db.Model(&model.Order{}).Where(ValidTradeAmountCondition+" AND order_type = ?", "store_order").Select("COALESCE(SUM(total_amount),0)").Scan(&customerTradeRevenue).Error; err != nil {
		return nil, fmt.Errorf("dashboard customer_trade_revenue: %w", err)
	}
	if err := s.db.Model(&model.RefundRecord{}).Where("status = ?", "success").Select("COALESCE(SUM(amount),0)").Scan(&totalRefundAmount).Error; err != nil {
		return nil, fmt.Errorf("dashboard total_refund_amount: %w", err)
	}
	if err := s.db.Model(&model.RefundRecord{}).Where("status = ? AND created_at BETWEEN ? AND ?", "success", start, end).Select("COALESCE(SUM(amount),0)").Scan(&rangeRefundAmount).Error; err != nil {
		return nil, fmt.Errorf("dashboard range_refund_amount: %w", err)
	}
	if err := s.db.Model(&model.MerchantSettlement{}).Where("status = ?", "pending").Count(&pendingSettlementCount).Error; err != nil {
		return nil, fmt.Errorf("dashboard pending_settlement_count: %w", err)
	}
	if err := s.db.Model(&model.MerchantSettlement{}).Where("status = ?", "pending").Select("COALESCE(SUM(net_amount_cents),0)").Scan(&pendingSettlementAmount).Error; err != nil {
		return nil, fmt.Errorf("dashboard pending_settlement_amount: %w", err)
	}
	if err := s.db.Model(&model.RefundRecord{}).Where("created_at BETWEEN ? AND ?", start, end).Count(&pendingRefundCount).Error; err != nil {
		return nil, fmt.Errorf("dashboard range_refund_count: %w", err)
	}
	if err := s.db.Model(&model.User{}).Where("created_at BETWEEN ? AND ?", start, end).Count(&rangeUsers).Error; err != nil {
		return nil, fmt.Errorf("dashboard range_user_count: %w", err)
	}
	if err := s.db.Model(&model.Order{}).Where("created_at BETWEEN ? AND ?", start, end).Count(&rangeOrders).Error; err != nil {
		return nil, fmt.Errorf("dashboard range_order_count: %w", err)
	}
	if err := s.db.Model(&model.PaymentRecord{}).Where("status = ? AND created_at BETWEEN ? AND ?", "success", start, end).Select("COALESCE(SUM(amount),0)").Scan(&rangeRevenue).Error; err != nil {
		return nil, fmt.Errorf("dashboard range_revenue: %w", err)
	}
	todayStart := time.Now().Truncate(24 * time.Hour)
	if err := s.db.Model(&model.User{}).Where("created_at >= ?", todayStart).Count(&todayUsers).Error; err != nil {
		return nil, fmt.Errorf("dashboard today_user_count: %w", err)
	}

	var userTrend []map[string]interface{}
	if err := s.db.Model(&model.User{}).
		Select("DATE(created_at) AS date, COUNT(*) AS count").
		Where("created_at BETWEEN ? AND ?", start, end).
		Group("DATE(created_at)").
		Order("date asc").
		Scan(&userTrend).Error; err != nil {
		return nil, fmt.Errorf("dashboard user_trend: %w", err)
	}

	var revenueTrend []map[string]interface{}
	if err := s.db.Model(&model.PaymentRecord{}).
		Select("DATE(created_at) AS date, COALESCE(SUM(amount),0) AS amount").
		Where("status = ? AND created_at BETWEEN ? AND ?", "success", start, end).
		Group("DATE(created_at)").
		Order("date asc").
		Scan(&revenueTrend).Error; err != nil {
		return nil, fmt.Errorf("dashboard revenue_trend: %w", err)
	}

	var memberStats []map[string]interface{}
	if err := s.db.Model(&model.User{}).
		Select("member_level AS level, COUNT(*) AS count").
		Group("member_level").
		Order("count desc").
		Scan(&memberStats).Error; err != nil {
		return nil, fmt.Errorf("dashboard member_stats: %w", err)
	}

	var packageRevenue []map[string]interface{}
	if err := s.db.Table("orders").
		Select("membership_packages.name AS name, membership_packages.code AS code, COALESCE(SUM(orders.amount),0) AS amount, COUNT(orders.id) AS count").
		Joins("LEFT JOIN membership_packages ON membership_packages.id = orders.package_id").
		Where("orders.status = ? AND orders.paid_at BETWEEN ? AND ?", "paid", start, end).
		Group("membership_packages.id, membership_packages.name, membership_packages.code").
		Order("amount desc").
		Scan(&packageRevenue).Error; err != nil {
		return nil, fmt.Errorf("dashboard package_revenue: %w", err)
	}

	var merchantOps []map[string]interface{}
	if err := s.db.Table("merchants").
		Select(`merchants.id AS merchant_id,
			merchants.name AS merchant_name,
			merchants.status AS status,
			merchants.subscription_status AS subscription_status,
			COUNT(orders.id) AS order_count,
			`+ValidTradeAmountSumExpression("orders")+` AS trade_amount,
			COALESCE((SELECT SUM(refund_records.amount) FROM refund_records WHERE refund_records.merchant_id = merchants.id AND refund_records.status = 'success' AND refund_records.created_at BETWEEN ? AND ?),0) AS refund_amount,
			`+ValidTradeAmountAvgExpression("orders")+` AS avg_order_amount,
			COALESCE(SUM(CASE WHEN orders.status IN ('accepted','completed') THEN 1 ELSE 0 END),0) AS accepted_count,
			COALESCE(SUM(CASE WHEN orders.status = 'closed' THEN 1 ELSE 0 END),0) AS closed_count`, start, end).
		Joins("LEFT JOIN orders ON orders.merchant_id = merchants.id AND orders.order_type = ? AND orders.created_at BETWEEN ? AND ?", "store_order", start, end).
		Group("merchants.id, merchants.name, merchants.status, merchants.subscription_status").
		Order("trade_amount desc, order_count desc").
		Limit(20).
		Scan(&merchantOps).Error; err != nil {
		return nil, fmt.Errorf("dashboard merchant_ops: %w", err)
	}

	var revenueMix []map[string]interface{}
	if err := s.db.Table("orders").
		Select("order_type, COALESCE(SUM(total_amount),0) AS amount, COUNT(id) AS count").
		Where(ValidTradeAmountCondition+" AND created_at BETWEEN ? AND ?", start, end).
		Group("order_type").
		Order("amount desc").
		Scan(&revenueMix).Error; err != nil {
		return nil, fmt.Errorf("dashboard revenue_mix: %w", err)
	}

	var merchantRevenueTrend []map[string]interface{}
	if err := s.db.Table("orders").
		Select("DATE(created_at) AS date, COALESCE(SUM(total_amount),0) AS amount").
		Where("order_type = ? AND status = ? AND created_at BETWEEN ? AND ?", "merchant_subscription", "paid", start, end).
		Group("DATE(created_at)").
		Order("date asc").
		Scan(&merchantRevenueTrend).Error; err != nil {
		return nil, fmt.Errorf("dashboard merchant_revenue_trend: %w", err)
	}

	var storeOrderTrend []map[string]interface{}
	if err := s.db.Table("orders").
		Select("DATE(created_at) AS date, COALESCE(SUM(total_amount),0) AS amount, COUNT(id) AS count").
		Where("order_type = ? AND "+ValidTradeAmountCondition+" AND created_at BETWEEN ? AND ?", "store_order", start, end).
		Group("DATE(created_at)").
		Order("date asc").
		Scan(&storeOrderTrend).Error; err != nil {
		return nil, fmt.Errorf("dashboard store_order_trend: %w", err)
	}

	var riskMerchants []map[string]interface{}
	if err := s.db.Table("merchants").
		Select(`merchants.id AS merchant_id,
			merchants.name AS merchant_name,
			merchants.status AS status,
			COUNT(orders.id) AS order_count,
			COALESCE(SUM(CASE WHEN orders.status = 'closed' THEN 1 ELSE 0 END),0) AS closed_count,
			`+ValidTradeAmountSumExpression("orders")+` AS trade_amount`).
		Joins("LEFT JOIN orders ON orders.merchant_id = merchants.id AND orders.order_type = ? AND orders.created_at BETWEEN ? AND ?", "store_order", start, end).
		Group("merchants.id, merchants.name, merchants.status").
		Having("COUNT(orders.id) > 0").
		Order("closed_count desc, order_count desc").
		Limit(8).
		Scan(&riskMerchants).Error; err != nil {
		return nil, fmt.Errorf("dashboard risk_merchants: %w", err)
	}

	var productPatrol []map[string]interface{}
	if err := s.db.Table("store_products").
		Select("store_products.id AS product_id, store_products.name AS product_name, store_products.status, store_products.price, stores.name AS store_name, merchants.name AS merchant_name").
		Joins("LEFT JOIN stores ON stores.id = store_products.store_id").
		Joins("LEFT JOIN merchants ON merchants.id = stores.merchant_id").
		Order("store_products.updated_at desc").
		Limit(8).
		Scan(&productPatrol).Error; err != nil {
		return nil, fmt.Errorf("dashboard product_patrol: %w", err)
	}

	var orderPatrol []map[string]interface{}
	if err := s.db.Table("orders").
		Select("orders.id, orders.order_no, orders.order_type, orders.status, orders.total_amount, stores.name AS store_name, merchants.name AS merchant_name, orders.created_at").
		Joins("LEFT JOIN stores ON stores.id = orders.store_id").
		Joins("LEFT JOIN merchants ON merchants.id = orders.merchant_id").
		Where("orders.order_type = ? AND orders.created_at BETWEEN ? AND ?", "store_order", start, end).
		Order("orders.id desc").
		Limit(8).
		Scan(&orderPatrol).Error; err != nil {
		return nil, fmt.Errorf("dashboard order_patrol: %w", err)
	}

	var settlementPatrol []map[string]interface{}
	if err := s.db.Table("merchant_settlements").
		Select("merchant_settlements.id, merchants.name AS merchant_name, merchant_settlements.order_count, merchant_settlements.net_amount_cents, merchant_settlements.status, merchant_settlements.created_at, merchant_settlements.paid_at").
		Joins("LEFT JOIN merchants ON merchants.id = merchant_settlements.merchant_id").
		Order("merchant_settlements.id desc").
		Limit(8).
		Scan(&settlementPatrol).Error; err != nil {
		return nil, fmt.Errorf("dashboard settlement_patrol: %w", err)
	}

	var refundPatrol []map[string]interface{}
	if err := s.db.Table("refund_records").
		Select("refund_records.id, refund_records.refund_no, refund_records.amount, refund_records.reason, refund_records.status, merchants.name AS merchant_name, stores.name AS store_name, refund_records.created_at").
		Joins("LEFT JOIN merchants ON merchants.id = refund_records.merchant_id").
		Joins("LEFT JOIN stores ON stores.id = refund_records.store_id").
		Order("refund_records.id desc").
		Limit(8).
		Scan(&refundPatrol).Error; err != nil {
		return nil, fmt.Errorf("dashboard refund_patrol: %w", err)
	}

	var recentAuditLogs []model.AuditLog
	if includeAudit {
		if err := s.db.Model(&model.AuditLog{}).Order("id desc").Limit(8).Find(&recentAuditLogs).Error; err != nil {
			return nil, fmt.Errorf("dashboard recent_audit_logs: %w", err)
		}
	}

	result := map[string]interface{}{
		"user_count":                    userCount,
		"merchant_count":                merchantCount,
		"order_count":                   orderCount,
		"payment_count":                 paymentCount,
		"total_revenue":                 totalRevenue,
		"platform_subscription_revenue": platformSubscriptionRevenue,
		"customer_trade_revenue":        customerTradeRevenue,
		"total_refund_amount":           totalRefundAmount,
		"customer_trade_net":            customerTradeRevenue - totalRefundAmount,
		"range": map[string]interface{}{
			"start": start.Format("2006-01-02"),
			"end":   end.Format("2006-01-02"),
		},
		"today_user_count":          todayUsers,
		"range_user_count":          rangeUsers,
		"range_order_count":         rangeOrders,
		"range_revenue":             rangeRevenue,
		"range_refund_amount":       rangeRefundAmount,
		"range_net_revenue":         rangeRevenue - rangeRefundAmount,
		"pending_settlement_count":  pendingSettlementCount,
		"pending_settlement_amount": pendingSettlementAmount,
		"range_refund_count":        pendingRefundCount,
		"user_trend":                userTrend,
		"revenue_trend":             revenueTrend,
		"member_stats":              memberStats,
		"package_revenue":           packageRevenue,
		"merchant_ops":              merchantOps,
		"revenue_mix":               revenueMix,
		"merchant_revenue_trend":    merchantRevenueTrend,
		"store_order_trend":         storeOrderTrend,
		"risk_merchants":            riskMerchants,
		"product_patrol":            productPatrol,
		"order_patrol":              orderPatrol,
		"settlement_patrol":         settlementPatrol,
		"refund_patrol":             refundPatrol,
	}
	if includeAudit {
		result["recent_audit_logs"] = recentAuditLogs
	}
	return result, nil
}

func (s *DashboardService) Summary() (map[string]interface{}, error) {
	// Fail closed: no caller context means no audit data.
	return s.SummaryWithRange("", "", false)
}

// dashboardRange resolves the dashboard/turnover date window in Beijing
// time (Asia/Shanghai, fixed UTC+8). It must not use time.Local: on a UTC
// container the day boundary would shift by 8 hours and trades near
// midnight would be attributed to the wrong day.
func dashboardRange(startValue, endValue string) (time.Time, time.Time) {
	now := time.Now().In(beijingTimeZone)
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, beijingTimeZone)
	end := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 0, beijingTimeZone)
	if strings.TrimSpace(startValue) != "" {
		if parsed, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(startValue), beijingTimeZone); err == nil {
			start = parsed
		}
	}
	if strings.TrimSpace(endValue) != "" {
		if parsed, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(endValue), beijingTimeZone); err == nil {
			end = time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 23, 59, 59, 0, beijingTimeZone)
		}
	}
	if start.After(end) {
		return end, start
	}
	return start, end
}
