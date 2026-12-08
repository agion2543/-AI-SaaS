package service

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-web-gin-health/internal/config"
	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/repository"
	"go-web-gin-health/internal/utils"
)

type AdminService struct {
	cfg       *config.Config
	db        *gorm.DB
	users     *repository.UserRepository
	merchants *repository.MerchantRepository
	stores    *repository.StoreRepository
	leads     *repository.CustomerLeadRepository
	plans     *repository.MerchantPlanRepository
	packages  *repository.PackageRepository
	cards     *repository.CardRepository
	systems   *repository.SystemRepository
}

type MerchantSubscriptionActor struct {
	ID        uint
	Type      string
	IP        string
	UserAgent string
}

type MerchantSettlementPrepare struct {
	MerchantID        uint          `json:"merchant_id"`
	OrderCount        int           `json:"order_count"`
	TotalAmountCents  int64         `json:"total_amount_cents"`
	RefundAmountCents int64         `json:"refund_amount_cents"`
	NetAmountCents    int64         `json:"net_amount_cents"`
	PeriodStart       *time.Time    `json:"settlement_period_start"`
	PeriodEnd         *time.Time    `json:"settlement_period_end"`
	Orders            []model.Order `json:"orders"`
}

type SecurityCheckItem struct {
	Key         string `json:"key"`
	Title       string `json:"title"`
	Status      string `json:"status"`
	Description string `json:"description"`
	Suggestion  string `json:"suggestion"`
}

type SecurityCheckReport struct {
	OverallStatus  string                 `json:"overall_status"`
	GeneratedAt    time.Time              `json:"generated_at"`
	Environment    string                 `json:"environment"`
	Items          []SecurityCheckItem    `json:"items"`
	HealthSections []OperationHealthBlock `json:"health_sections"`
}

type OperationHealthBlock struct {
	Key        string                  `json:"key"`
	Title      string                  `json:"title"`
	Status     string                  `json:"status"`
	Summary    string                  `json:"summary"`
	Suggestion string                  `json:"suggestion"`
	ActionText string                  `json:"action_text"`
	ActionPath string                  `json:"action_path"`
	Metrics    []OperationHealthMetric `json:"metrics"`
}

type OperationHealthMetric struct {
	Label  string `json:"label"`
	Value  int64  `json:"value"`
	Hint   string `json:"hint"`
	Status string `json:"status"`
}

type AIProviderPreset struct {
	Provider    string `json:"provider"`
	Name        string `json:"name"`
	BaseURL     string `json:"base_url"`
	Model       string `json:"model"`
	Description string `json:"description"`
}

type AIConfigPolicy struct {
	Provider                string `json:"provider"`
	BaseURL                 string `json:"base_url"`
	Model                   string `json:"model"`
	Enabled                 bool   `json:"enabled"`
	DailyQuotaPerMerchant   int    `json:"daily_quota_per_merchant"`
	DailyCostLimitCents     int64  `json:"daily_cost_limit_cents"`
	FailureRateAlertPercent int    `json:"failure_rate_alert_percent"`
	TimeoutSeconds          int    `json:"timeout_seconds"`
	Remark                  string `json:"remark"`
}

type AIConfigStatus struct {
	Enabled        bool               `json:"enabled"`
	Provider       string             `json:"provider"`
	BaseURL        string             `json:"base_url"`
	Model          string             `json:"model"`
	TimeoutSeconds int                `json:"timeout_seconds"`
	HasAPIKey      bool               `json:"has_api_key"`
	Ready          bool               `json:"ready"`
	Status         string             `json:"status"`
	Summary        string             `json:"summary"`
	Suggestion     string             `json:"suggestion"`
	EnvExample     string             `json:"env_example"`
	Presets        []AIProviderPreset `json:"presets"`
	Policy         AIConfigPolicy     `json:"policy"`
}

type AIUsageScenarioStat struct {
	Scenario string `json:"scenario"`
	Count    int64  `json:"count"`
}

type AIUsageOverview struct {
	TodayTotal         int64                 `json:"today_total"`
	TodaySuccess       int64                 `json:"today_success"`
	TodayFailed        int64                 `json:"today_failed"`
	TodayFallback      int64                 `json:"today_fallback"`
	ActiveMerchants    int64                 `json:"active_merchants"`
	AverageLatency     int64                 `json:"average_latency_ms"`
	FailureRate        int64                 `json:"failure_rate"`
	NearLimitMerchants int64                 `json:"near_limit_merchants"`
	EstimatedCostCents int64                 `json:"estimated_cost_cents"`
	CostLimitCents     int64                 `json:"cost_limit_cents"`
	CostAlert          bool                  `json:"cost_alert"`
	TopScenarios       []AIUsageScenarioStat `json:"top_scenarios"`
	Suggestion         string                `json:"suggestion"`
}

// MerchantListRow 是 GET /admin/merchants 一行的瘦身结构：只含列表页
// 需要的 9 个商家字段 + 14 个聚合/支付字段，不再内嵌整个 model.Merchant。
// 删掉的商家字段（updated_at / contact_email / subscription_note /
// subscription_plan_id / merchant_plan / subscription_pause_reason /
// subscription_paused_at）与聚合字段（pending_order_count /
// last_follow_up_at）没有任何前端调用点读取；详情页走 GetMerchant
// 返回裸 *model.Merchant，与本结构无关。
type MerchantListRow struct {
	ID                    uint       `json:"id"`
	CreatedAt             time.Time  `json:"created_at"`
	Name                  string     `json:"name"`
	ContactPhone          string     `json:"contact_phone"`
	Status                string     `json:"status"`
	SubscriptionPlan      string     `json:"subscription_plan"`
	SubscriptionStatus    string     `json:"subscription_status"`
	SubscriptionExpiredAt *time.Time `json:"subscription_expired_at"`
	SubscriptionExpireAt  *time.Time `json:"subscription_expire_at"`
	// Onboarding review (v17): a rejected merchant stays status=pending
	// with a non-empty ReviewReason and a non-NULL ReviewedAt; the review
	// page marks such rows "已拒绝" (P3-2 fix B).
	ReviewReason           string     `json:"review_reason"`
	ReviewedAt             *time.Time `json:"reviewed_at"`
	OrderCount             int64      `json:"order_count"`
	TradeAmount            int64      `json:"trade_amount"`
	RefundAmount           int64      `json:"refund_amount"`
	FailedOrderCount       int64      `json:"failed_order_count"`
	ReceivedOrderCount     int64      `json:"received_order_count"`
	ClosedOrderCount       int64      `json:"closed_order_count"`
	UnsettledOrderCount    int64      `json:"unsettled_order_count"`
	PendingSettlementCount int64      `json:"pending_settlement_count"`
	OpenFollowUpCount      int64      `json:"open_follow_up_count"`
	PaymentConfigStatus    string     `json:"payment_config_status"`
	PaymentConfigAudit     string     `json:"payment_config_audit"`
	PaymentConfigMode      string     `json:"payment_config_mode"`
	HasAlipayQRCode        bool       `json:"has_alipay_qr_code"`
	HasWechatQRCode        bool       `json:"has_wechat_qr_code"`
}

func NewAdminService(cfg *config.Config, db *gorm.DB) *AdminService {
	return &AdminService{
		cfg:       cfg,
		db:        db,
		users:     repository.NewUserRepository(db),
		merchants: repository.NewMerchantRepository(db),
		stores:    repository.NewStoreRepository(db),
		leads:     repository.NewCustomerLeadRepository(db),
		plans:     repository.NewMerchantPlanRepository(db),
		packages:  repository.NewPackageRepository(db),
		cards:     repository.NewCardRepository(db),
		systems:   repository.NewSystemRepository(db),
	}
}

func (s *AdminService) ListUsers(page, pageSize int) ([]model.User, int64, error) {
	return s.users.List((page-1)*pageSize, pageSize)
}

func (s *AdminService) ListUsersFiltered(page, pageSize int, filter repository.UserListFilter) ([]model.User, int64, error) {
	return s.users.ListFiltered(filter, (page-1)*pageSize, pageSize)
}

type CustomerProfileRow struct {
	CustomerPhone  string     `json:"customer_phone"`
	MerchantID     uint       `json:"merchant_id"`
	MerchantName   string     `json:"merchant_name"`
	StoreID        uint       `json:"store_id"`
	StoreName      string     `json:"store_name"`
	OrderCount     int64      `json:"order_count"`
	TotalAmount    int64      `json:"total_amount"`
	DiscountAmount int64      `json:"discount_amount"`
	LastOrderAt    time.Time  `json:"last_order_at"`
	LastPaidAt     *time.Time `json:"last_paid_at,omitempty"`
	LastStatus     string     `json:"last_status"`
	AITag          string     `json:"ai_tag"`
	AISuggestion   string     `json:"ai_suggestion"`
	DormantTier    string     `json:"dormant_tier"`
}

type CustomerProfileFilter struct {
	Keyword string
	// StoreID filters by the profile's most recent store
	// (customer_profiles.last_store_id, the same store shown as
	// 最近关联门店); 0 means all stores.
	StoreID   uint
	AITag     string
	Status    string
	SortBy    string
	SortOrder string
	// IncludeContact mirrors UserListFilter.IncludeContact: only an
	// authorized full-contact request may search/sort by phone.
	IncludeContact bool
}

func (s *AdminService) ListCustomerProfiles(page, pageSize int, filter CustomerProfileFilter) ([]CustomerProfileRow, int64, error) {
	if page <= 0 {
		page = 1
	}
	sortClause := customerProfileSortClause(filter.SortBy, filter.SortOrder, filter.IncludeContact)
	aiTag := strings.TrimSpace(filter.AITag)
	status := strings.TrimSpace(filter.Status)

	// Status is the materialized last_status column, so it filters in
	// SQL. AITag is derived at read time (buildCustomerInsight) and
	// cannot be pushed down: only when it is set do we fetch the
	// keyword/status-filtered, SQL-sorted rows and filter + paginate
	// in Go. Otherwise count and page both come from SQL.
	baseQuery := func() *gorm.DB {
		query := customerProfileBaseQuery(s.db, filter.Keyword, filter.IncludeContact)
		if filter.StoreID > 0 {
			query = query.Where("customer_profiles.last_store_id = ?", filter.StoreID)
		}
		if status != "" {
			query = query.Where("customer_profiles.last_status = ?", status)
		}
		return query
	}
	if aiTag != "" {
		var scanned []customerProfileListRow
		if err := customerProfileListSelect(baseQuery()).
			Order(sortClause).Scan(&scanned).Error; err != nil {
			return nil, 0, err
		}
		rows := customerProfileRowsFromListRows(scanned)
		filtered := rows[:0]
		for _, row := range rows {
			if row.AITag != aiTag {
				continue
			}
			filtered = append(filtered, row)
		}
		rows = filtered
		total := int64(len(rows))
		start := (page - 1) * pageSize
		if start >= len(rows) {
			return []CustomerProfileRow{}, total, nil
		}
		end := start + pageSize
		if end > len(rows) {
			end = len(rows)
		}
		return rows[start:end], total, nil
	}

	var total int64
	if err := baseQuery().Model(&model.CustomerProfile{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var scanned []customerProfileListRow
	if err := customerProfileListSelect(baseQuery()).
		Order(sortClause).Offset((page - 1) * pageSize).Limit(pageSize).Scan(&scanned).Error; err != nil {
		return nil, 0, err
	}
	return customerProfileRowsFromListRows(scanned), total, nil
}

// CustomerProfileStoreOption is one selectable store for the platform
// customer list store filter.
type CustomerProfileStoreOption struct {
	StoreID      uint   `json:"store_id" gorm:"column:store_id"`
	StoreName    string `json:"store_name" gorm:"column:store_name"`
	MerchantID   uint   `json:"merchant_id" gorm:"column:merchant_id"`
	MerchantName string `json:"merchant_name" gorm:"column:merchant_name"`
}

// ListCustomerProfileStores returns the distinct most-recent stores that
// appear in customer profiles, for the platform store filter dropdown.
// Read-only; callers are already admin-authorized by the router.
func (s *AdminService) ListCustomerProfileStores() ([]CustomerProfileStoreOption, error) {
	var options []CustomerProfileStoreOption
	err := s.db.Table("customer_profiles").
		Select("stores.id AS store_id, stores.name AS store_name, customer_profiles.merchant_id AS merchant_id, COALESCE(merchants.name, '') AS merchant_name").
		Joins("JOIN stores ON stores.id = customer_profiles.last_store_id").
		Joins("LEFT JOIN merchants ON merchants.id = customer_profiles.merchant_id").
		Group("stores.id, stores.name, customer_profiles.merchant_id, merchants.name").
		Order("merchant_name ASC, store_name ASC, stores.id ASC").
		Scan(&options).Error
	if options == nil {
		options = []CustomerProfileStoreOption{}
	}
	return options, err
}

func (s *AdminService) ListMerchantCustomerProfiles(merchantID uint, limit int) ([]CustomerProfileRow, error) {
	if limit <= 0 {
		limit = 10
	}
	var scanned []customerProfileListRow
	err := customerProfileListSelect(customerProfileBaseQuery(s.db, "", false)).
		Where("customer_profiles.merchant_id = ?", merchantID).
		Order("customer_profiles.total_amount_cents DESC, customer_profiles.last_order_at DESC, customer_profiles.id ASC").
		Limit(limit).
		Scan(&scanned).Error
	if err != nil {
		return nil, err
	}
	rows := customerProfileRowsFromListRows(scanned)
	for i := range rows {
		rows[i].CustomerPhone = utils.MaskPhone(rows[i].CustomerPhone)
	}
	return rows, nil
}

func buildCustomerInsight(row CustomerProfileRow) (string, string) {
	// 沉睡口径与 dormant_tier / 经营看板沉睡分层一致：以 last_paid_at
	// （最后一次有效交易）按北京时间自然日计，31 天起算沉睡（30 天内
	// 不算）。不再用 last_order_at 的 30 天口径，避免同一顾客在 ai_tag
	// 与 dormant_tier 两处结论不一致。
	if dormantTierForPaidAt(row.LastPaidAt, time.Now()) != "" {
		return "沉睡顾客", "建议推送限时唤醒券，并优先展示近期热销商品。"
	}
	if row.TotalAmount >= 10000 || row.OrderCount >= 5 {
		return "高价值顾客", "建议进入重点维护名单，可配置会员专属券或新品优先通知。"
	}
	if row.OrderCount >= 2 {
		return "复购顾客", "建议在下单后 3-7 天推送复购优惠，提升再次转化。"
	}
	if row.LastStatus == "closed" {
		return "流失风险", "最近订单已关闭，建议检查支付或履约体验，并投放低门槛优惠。"
	}
	return "新顾客", "建议发送首单感谢和二次到店优惠，尽快形成复购。"
}

// merchantListAggregates 是 ListMerchants 一页（或统计全量）商家行的
// 聚合数据：订单、待结算、跟进、收款配置各一次 IN 查询拼 map，
// 与旧实现相同的四张表、同一口径；第 3 件瘦身 MerchantListRow 时
// 只改行结构，这里不动。
type merchantListAggregates struct {
	orders      map[uint]merchantOrderAgg
	settlements map[uint]int64
	follows     map[uint]merchantFollowAgg
	payments    map[uint]model.MerchantPaymentConfig
}

type merchantOrderAgg struct {
	MerchantID          uint
	OrderCount          int64
	TradeAmount         int64
	RefundAmount        int64
	PendingOrderCount   int64
	FailedOrderCount    int64
	ReceivedOrderCount  int64
	ClosedOrderCount    int64
	UnsettledOrderCount int64
}

type merchantFollowAgg struct {
	MerchantID     uint
	OpenCount      int64
	LastFollowUpAt *time.Time
}

func (s *AdminService) loadMerchantListAggregates(ids []uint) (*merchantListAggregates, error) {
	agg := &merchantListAggregates{
		orders:      make(map[uint]merchantOrderAgg),
		settlements: make(map[uint]int64),
		follows:     make(map[uint]merchantFollowAgg),
		payments:    make(map[uint]model.MerchantPaymentConfig),
	}
	if len(ids) == 0 {
		return agg, nil
	}
	var orderAggs []merchantOrderAgg
	if err := s.db.Table("orders").
		Select(`merchant_id,
			COUNT(*) AS order_count,
			COALESCE(SUM(CASE WHEN paid_at IS NOT NULL AND total_amount > 0 THEN total_amount ELSE 0 END),0) AS trade_amount,
			COALESCE(SUM(refunded_amount),0) AS refund_amount,
			SUM(CASE WHEN status = 'pending' THEN 1 ELSE 0 END) AS pending_order_count,
			SUM(CASE WHEN status = 'failed' THEN 1 ELSE 0 END) AS failed_order_count,
			SUM(CASE WHEN status = 'received' THEN 1 ELSE 0 END) AS received_order_count,
			SUM(CASE WHEN status = 'closed' THEN 1 ELSE 0 END) AS closed_order_count,
			SUM(CASE WHEN settlement_id IS NULL AND paid_at IS NOT NULL AND total_amount > 0 AND status IN ('received','accepted','completed') THEN 1 ELSE 0 END) AS unsettled_order_count`).
		Where("merchant_id IN ? AND order_type = ?", ids, "store_order").
		Group("merchant_id").
		Scan(&orderAggs).Error; err != nil {
		return nil, err
	}
	for _, item := range orderAggs {
		agg.orders[item.MerchantID] = item
	}

	type settlementAgg struct {
		MerchantID uint
		Count      int64
	}
	var settlementAggs []settlementAgg
	if err := s.db.Table("merchant_settlements").
		Select("merchant_id, COUNT(*) AS count").
		Where("merchant_id IN ? AND status = ?", ids, "pending").
		Group("merchant_id").
		Scan(&settlementAggs).Error; err != nil {
		return nil, err
	}
	for _, item := range settlementAggs {
		agg.settlements[item.MerchantID] = item.Count
	}

	// MAX(created_at) 直接扫 *time.Time 在 MySQL 下正常，但在 SQLite
	// 下驱动返回字符串会 Scan 失败（旧测试从未建跟进记录，故没暴露）。
	// 先按字符串扫，再按两种驱动格式解析，口径不变。
	type merchantFollowAggScan struct {
		MerchantID     uint
		OpenCount      int64
		LastFollowUpAt string
	}
	var followScans []merchantFollowAggScan
	if err := s.db.Table("merchant_follow_ups").
		Select("merchant_id, SUM(CASE WHEN status = 'open' THEN 1 ELSE 0 END) AS open_count, MAX(created_at) AS last_follow_up_at").
		Where("merchant_id IN ?", ids).
		Group("merchant_id").
		Scan(&followScans).Error; err != nil {
		return nil, err
	}
	for _, item := range followScans {
		row := merchantFollowAgg{MerchantID: item.MerchantID, OpenCount: item.OpenCount}
		if strings.TrimSpace(item.LastFollowUpAt) != "" {
			parsed, parseErr := parseMerchantFollowUpTime(item.LastFollowUpAt)
			if parseErr != nil {
				return nil, parseErr
			}
			row.LastFollowUpAt = &parsed
		}
		agg.follows[item.MerchantID] = row
	}

	// 只取派生值需要的列：不再整行读 QR 码原文（最长 1000 字符）与
	// 账号等敏感字段。agg.payments 的全部消费方（行拼装、风险分、
	// 风险筛查、MerchantStats）只读 status / audit_status / mode /
	// alipay_qr_code / wechat_qr_code 五列。
	var paymentConfigs []model.MerchantPaymentConfig
	if err := s.db.Select("merchant_id", "status", "audit_status", "mode", "alipay_qr_code", "wechat_qr_code").Where("merchant_id IN ?", ids).Find(&paymentConfigs).Error; err != nil {
		return nil, err
	}
	for _, item := range paymentConfigs {
		agg.payments[item.MerchantID] = item
	}
	return agg, nil
}

// parseMerchantFollowUpTime 解析 MAX(created_at) 的扫描值：MySQL 驱动
// 返回 time.Time（database/sql 转字符串后为 RFC3339Nano），SQLite
// 返回 "2006-01-02 15:04:05" 文本（含小数秒时同理）。
func parseMerchantFollowUpTime(value string) (time.Time, error) {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05.999999999-07:00", "2006-01-02 15:04:05-07:00", "2006-01-02 15:04:05.999999999", "2006-01-02 15:04:05"} {
		if parsed, err := time.ParseInLocation(layout, value, time.Local); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, fmt.Errorf("parse last follow-up time %q", value)
}

func merchantListRowsFromAggregates(merchants []model.Merchant, agg *merchantListAggregates) []MerchantListRow {
	rows := make([]MerchantListRow, 0, len(merchants))
	for _, merchant := range merchants {
		row := MerchantListRow{
			ID:                    merchant.ID,
			CreatedAt:             merchant.CreatedAt,
			Name:                  merchant.Name,
			ContactPhone:          merchant.ContactPhone,
			Status:                merchant.Status,
			SubscriptionPlan:      merchant.SubscriptionPlan,
			SubscriptionStatus:    merchant.SubscriptionStatus,
			SubscriptionExpiredAt: merchant.SubscriptionExpiredAt,
			SubscriptionExpireAt:  merchant.SubscriptionExpireAt,
			ReviewReason:          merchant.ReviewReason,
			ReviewedAt:            merchant.ReviewedAt,
		}
		if item, ok := agg.orders[merchant.ID]; ok {
			row.OrderCount = item.OrderCount
			row.TradeAmount = item.TradeAmount
			row.RefundAmount = item.RefundAmount
			row.FailedOrderCount = item.FailedOrderCount
			row.ReceivedOrderCount = item.ReceivedOrderCount
			row.ClosedOrderCount = item.ClosedOrderCount
			row.UnsettledOrderCount = item.UnsettledOrderCount
		}
		row.PendingSettlementCount = agg.settlements[merchant.ID]
		if item, ok := agg.follows[merchant.ID]; ok {
			row.OpenFollowUpCount = item.OpenCount
		}
		if config, ok := agg.payments[merchant.ID]; ok {
			row.PaymentConfigStatus = config.Status
			row.PaymentConfigAudit = config.AuditStatus
			row.PaymentConfigMode = config.Mode
			row.HasAlipayQRCode = strings.TrimSpace(config.AlipayQRCode) != ""
			row.HasWechatQRCode = strings.TrimSpace(config.WechatQRCode) != ""
		}
		rows = append(rows, row)
	}
	return rows
}

// merchantSubscriptionValid 与前端 MerchantsView 的 subscriptionValid
// 同口径：subscription_status=active 且当前到期日（expire_at 优先，
// 否则 expired_at）在未来。
func merchantSubscriptionValid(merchant model.Merchant, now time.Time) bool {
	if merchant.SubscriptionStatus != "active" {
		return false
	}
	expire := merchant.SubscriptionExpireAt
	if expire == nil {
		expire = merchant.SubscriptionExpiredAt
	}
	return expire != nil && expire.After(now)
}

// merchantRiskScore 与前端 MerchantsView 的 riskLevel 同口径（0 正常 /
// 1 观察 / 2 需关注 / 3 高风险），供服务端风险筛查、风险排序与统计
// 共用；前端只负责按行展示，不再本地算分过滤。
func merchantRiskScore(merchant model.Merchant, agg *merchantListAggregates, now time.Time) int {
	order := agg.orders[merchant.ID]
	follow := agg.follows[merchant.ID]
	payment, hasPayment := agg.payments[merchant.ID]
	refundRate := float64(0)
	if order.TradeAmount > 0 {
		refundRate = float64(order.RefundAmount) / float64(order.TradeAmount)
	}
	cancelRate := float64(0)
	if order.OrderCount > 0 {
		cancelRate = float64(order.ClosedOrderCount) / float64(order.OrderCount)
	}
	paymentMissingQR := hasPayment && payment.Mode == "direct" &&
		strings.TrimSpace(payment.AlipayQRCode) == "" && strings.TrimSpace(payment.WechatQRCode) == ""
	if merchant.Status == "suspended" || refundRate >= 0.35 || cancelRate >= 0.5 ||
		order.FailedOrderCount >= 3 || paymentMissingQR {
		return 3
	}
	if refundRate >= 0.2 || cancelRate >= 0.3 || follow.OpenCount > 0 ||
		order.ReceivedOrderCount > 0 || (hasPayment && payment.AuditStatus == "pending") {
		return 2
	}
	if !merchantSubscriptionValid(merchant, now) ||
		agg.settlements[merchant.ID] > 0 || order.UnsettledOrderCount > 0 {
		return 1
	}
	return 0
}

func merchantMatchesRiskFilter(merchant model.Merchant, agg *merchantListAggregates, risk string, now time.Time) bool {
	switch risk {
	case "high":
		return merchantRiskScore(merchant, agg, now) >= 3
	case "watch":
		return merchantRiskScore(merchant, agg, now) == 2
	case "follow_up":
		return agg.follows[merchant.ID].OpenCount > 0
	case "settlement":
		return agg.settlements[merchant.ID] > 0 || agg.orders[merchant.ID].UnsettledOrderCount > 0
	case "payment_pending":
		if payment, ok := agg.payments[merchant.ID]; ok {
			return payment.AuditStatus == "pending"
		}
		return false
	case "payment_missing_qr":
		payment, ok := agg.payments[merchant.ID]
		return ok && payment.Mode == "direct" &&
			strings.TrimSpace(payment.AlipayQRCode) == "" && strings.TrimSpace(payment.WechatQRCode) == ""
	default:
		return true
	}
}

// merchantListAggregateSort  reports whether sortBy needs the aggregate
// path (risk score / trade amount / open follow-up count) instead of
// the repository's plain-column sort.
func merchantListAggregateSort(sortBy string) bool {
	switch sortBy {
	case "risk_score", "trade_amount", "open_follow_up_count":
		return true
	default:
		return false
	}
}

func sortMerchantsByAggregate(merchants []model.Merchant, agg *merchantListAggregates, sortBy, sortOrder string, now time.Time) {
	ascending := strings.EqualFold(sortOrder, "asc")
	less := func(a, b model.Merchant) bool { return false }
	switch sortBy {
	case "name":
		less = func(a, b model.Merchant) bool {
			if a.Name != b.Name {
				if ascending {
					return a.Name < b.Name
				}
				return a.Name > b.Name
			}
			return a.ID > b.ID
		}
	case "created_at":
		less = func(a, b model.Merchant) bool {
			if !a.CreatedAt.Equal(b.CreatedAt) {
				if ascending {
					return a.CreatedAt.Before(b.CreatedAt)
				}
				return a.CreatedAt.After(b.CreatedAt)
			}
			return a.ID > b.ID
		}
	case "subscription_expire_at":
		expireOf := func(m model.Merchant) time.Time {
			if m.SubscriptionExpireAt != nil {
				return *m.SubscriptionExpireAt
			}
			if m.SubscriptionExpiredAt != nil {
				return *m.SubscriptionExpiredAt
			}
			return time.Time{}
		}
		less = func(a, b model.Merchant) bool {
			av, bv := expireOf(a), expireOf(b)
			if !av.Equal(bv) {
				if ascending {
					return av.Before(bv)
				}
				return av.After(bv)
			}
			return a.ID > b.ID
		}
	case "id":
		less = func(a, b model.Merchant) bool {
			if ascending {
				return a.ID < b.ID
			}
			return a.ID > b.ID
		}
	case "risk_score":
		less = func(a, b model.Merchant) bool {
			av, bv := merchantRiskScore(a, agg, now), merchantRiskScore(b, agg, now)
			if av != bv {
				if ascending {
					return av < bv
				}
				return av > bv
			}
			return a.ID > b.ID
		}
	case "trade_amount":
		less = func(a, b model.Merchant) bool {
			av, bv := agg.orders[a.ID].TradeAmount, agg.orders[b.ID].TradeAmount
			if av != bv {
				if ascending {
					return av < bv
				}
				return av > bv
			}
			return a.ID > b.ID
		}
	case "open_follow_up_count":
		less = func(a, b model.Merchant) bool {
			av, bv := agg.follows[a.ID].OpenCount, agg.follows[b.ID].OpenCount
			if av != bv {
				if ascending {
					return av < bv
				}
				return av > bv
			}
			return a.ID > b.ID
		}
	}
	sort.SliceStable(merchants, func(i, j int) bool { return less(merchants[i], merchants[j]) })
}

// ListMerchants 返回一页商家行 + 筛选后总数。筛选/排序全部在服务端：
// 关键字/状态/订阅/即将到期走仓库；风险筛查与聚合排序（risk_score /
// trade_amount / open_follow_up_count）需聚合，先全量算分再切片——
// 商家量级下一次聚合查询可接受，且 total 始终是筛选后计数。
func (s *AdminService) ListMerchants(page, pageSize int, filter repository.MerchantListFilter) ([]MerchantListRow, int64, error) {
	now := time.Now()
	if merchantListAggregateSort(filter.SortBy) || strings.TrimSpace(filter.Risk) != "" {
		matched, err := s.merchants.ListAllFiltered(filter)
		if err != nil {
			return nil, 0, err
		}
		ids := make([]uint, 0, len(matched))
		for _, merchant := range matched {
			ids = append(ids, merchant.ID)
		}
		agg, err := s.loadMerchantListAggregates(ids)
		if err != nil {
			return nil, 0, err
		}
		if risk := strings.TrimSpace(filter.Risk); risk != "" {
			kept := matched[:0]
			for _, merchant := range matched {
				if merchantMatchesRiskFilter(merchant, agg, risk, now) {
					kept = append(kept, merchant)
				}
			}
			matched = kept
		}
		sortBy := filter.SortBy
		if sortBy == "" {
			sortBy = "risk_score"
		}
		sortMerchantsByAggregate(matched, agg, sortBy, filter.SortOrder, now)
		total := int64(len(matched))
		start := (page - 1) * pageSize
		if start < 0 {
			start = 0
		}
		if start >= len(matched) {
			return []MerchantListRow{}, total, nil
		}
		end := start + pageSize
		if end > len(matched) {
			end = len(matched)
		}
		return merchantListRowsFromAggregates(matched[start:end], agg), total, nil
	}
	merchants, total, err := s.merchants.ListFiltered(filter, (page-1)*pageSize, pageSize)
	if err != nil || len(merchants) == 0 {
		return []MerchantListRow{}, total, err
	}
	ids := make([]uint, 0, len(merchants))
	for _, merchant := range merchants {
		ids = append(ids, merchant.ID)
	}
	agg, err := s.loadMerchantListAggregates(ids)
	if err != nil {
		return nil, 0, err
	}
	return merchantListRowsFromAggregates(merchants, agg), total, nil
}

// MerchantStats 是商家列表页指标卡与风险快捷条的服务端统计：
// 全部按全量商家算，不再由前端拿当前页拼凑。
type MerchantStats struct {
	Total                          int64 `json:"total"`
	SubscribedCount                int64 `json:"subscribed_count"`
	HighRiskCount                  int64 `json:"high_risk_count"`
	WatchCount                     int64 `json:"watch_count"`
	OpenFollowUpCount              int64 `json:"open_follow_up_count"`
	PaymentPendingCount            int64 `json:"payment_pending_count"`
	PaymentMissingQRCount          int64 `json:"payment_missing_qr_count"`
	PendingSettlementMerchantCount int64 `json:"pending_settlement_merchant_count"`
}

// MerchantStats 聚合全量商家：一次商家全量 + 一次聚合查询，
// 与 ListMerchants 共用 merchantRiskScore / merchantSubscriptionValid。
func (s *AdminService) MerchantStats() (*MerchantStats, error) {
	now := time.Now()
	merchants, err := s.merchants.ListAllFiltered(repository.MerchantListFilter{})
	if err != nil {
		return nil, err
	}
	ids := make([]uint, 0, len(merchants))
	for _, merchant := range merchants {
		ids = append(ids, merchant.ID)
	}
	agg, err := s.loadMerchantListAggregates(ids)
	if err != nil {
		return nil, err
	}
	stats := &MerchantStats{Total: int64(len(merchants))}
	for _, merchant := range merchants {
		if merchantSubscriptionValid(merchant, now) {
			stats.SubscribedCount++
		}
		switch merchantRiskScore(merchant, agg, now) {
		case 3:
			stats.HighRiskCount++
		case 2:
			stats.WatchCount++
		}
		stats.OpenFollowUpCount += agg.follows[merchant.ID].OpenCount
		if payment, ok := agg.payments[merchant.ID]; ok {
			if payment.AuditStatus == "pending" {
				stats.PaymentPendingCount++
			}
			if payment.Mode == "direct" &&
				strings.TrimSpace(payment.AlipayQRCode) == "" && strings.TrimSpace(payment.WechatQRCode) == "" {
				stats.PaymentMissingQRCount++
			}
		}
		if agg.settlements[merchant.ID] > 0 || agg.orders[merchant.ID].UnsettledOrderCount > 0 {
			stats.PendingSettlementMerchantCount++
		}
	}
	return stats, nil
}

func (s *AdminService) ListMerchantPlans() ([]model.MerchantPlan, error) {
	return s.plans.List()
}

func (s *AdminService) SaveMerchantPlan(id uint, req dto.SaveMerchantPlanRequest, actor AuditActor) (*model.MerchantPlan, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, errors.New("套餐名称不能为空")
	}
	if req.PriceCents < 0 {
		return nil, errors.New("套餐价格不能为负数")
	}
	if req.DurationDays <= 0 {
		return nil, errors.New("套餐周期必须大于 0 天")
	}

	var saved model.MerchantPlan
	err := s.db.Transaction(func(tx *gorm.DB) error {
		plan := &model.MerchantPlan{}
		var before *merchantPlanAuditSnapshot
		if id > 0 {
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(plan, id).Error; err != nil {
				return err
			}
			previous := merchantPlanSnapshot(*plan)
			before = &previous
		}
		plan.Name = name
		plan.PriceCents = req.PriceCents
		plan.DurationDays = req.DurationDays
		plan.Sort = req.Sort
		if err := tx.Save(plan).Error; err != nil {
			return err
		}
		action := "merchant_plan_create"
		if id > 0 {
			action = "merchant_plan_update"
		}
		if err := appendPlanPackageAuditTx(tx, actor, action, "merchant_plan", plan.ID, before, merchantPlanSnapshot(*plan)); err != nil {
			return err
		}
		saved = *plan
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &saved, nil
}

func (s *AdminService) UpdateMerchantStatus(id uint, status string, audit ...AuditEvent) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var merchant model.Merchant
		if err := tx.First(&merchant, id).Error; err != nil {
			return err
		}
		// P3 fix: pending merchants must be activated through the onboarding
		// review API only (ReviewMerchantOnboarding). The generic status
		// endpoint must not bypass that review, so pending→active is
		// rejected here before any write or audit. All other transitions
		// (e.g. suspended→active manual unfreeze) are unchanged.
		if merchant.Status == "pending" && status == "active" {
			return errors.New("待审核商家须通过入驻审核接口开通，不能直接改状态")
		}
		merchant.Status = status
		if err := tx.Save(&merchant).Error; err != nil {
			return err
		}
		if len(audit) > 0 {
			event := audit[0]
			event.Input.TargetType = "merchant"
			event.Input.TargetID = merchant.ID
			event.Input.TargetName = merchant.Name
			event.Input.MerchantID = &merchant.ID
			if event.Input.Detail == nil {
				event.Input.Detail = map[string]interface{}{}
			}
			event.Input.Detail["status"] = status
			return appendOptionalAuditTx(tx, []AuditEvent{event})
		}
		return nil
	})
}

// ReviewMerchantOnboarding handles historical/risk pending merchants.
// Approving activates basic-free access (unless already paid) and clears any earlier rejection;
// rejecting keeps status=pending and records the reason, reviewer and time.
// Only a pending merchant can be reviewed: the generic
// UpdateMerchantStatus path is deliberately not reused here, so the audit
// can tell "review approved" apart from a manual status change.
func (s *AdminService) ReviewMerchantOnboarding(id uint, approve bool, reason string, reviewerID uint, audit ...AuditEvent) (*model.Merchant, error) {
	reason = strings.TrimSpace(reason)
	if !approve {
		if reason == "" {
			return nil, errors.New("拒绝入驻审核需要填写原因")
		}
		if len([]rune(reason)) > 255 {
			return nil, errors.New("拒绝原因不能超过 255 字")
		}
	}
	var merchant model.Merchant
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&merchant, id).Error; err != nil {
			return errors.New("商家信息不存在")
		}
		if merchant.Status != "pending" {
			return fmt.Errorf("商家当前状态为 %q，不是待审核", merchant.Status)
		}
		now := time.Now()
		merchant.ReviewedBy = reviewerID
		merchant.ReviewedAt = &now
		if approve {
			merchant.Status = "active"
			merchant.ReviewReason = ""
			if !merchant.HasActiveSubscriptionAt(now) {
				merchant.SubscriptionStatus = model.MerchantSubscriptionStatusFree
				merchant.SubscriptionPlan = model.MerchantBasicFreePlanName
				merchant.SubscriptionPlanID = nil
				merchant.SubscriptionExpireAt = nil
				merchant.SubscriptionExpiredAt = nil
			}
		} else {
			merchant.ReviewReason = reason
		}
		if err := tx.Save(&merchant).Error; err != nil {
			return err
		}
		if len(audit) > 0 {
			event := audit[0]
			event.Input.TargetType = "merchant"
			event.Input.TargetID = merchant.ID
			event.Input.TargetName = merchant.Name
			event.Input.MerchantID = &merchant.ID
			return appendOptionalAuditTx(tx, []AuditEvent{event})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &merchant, nil
}

func (s *AdminService) ListMerchantFollowUps(merchantID uint) ([]model.MerchantFollowUp, error) {
	var rows []model.MerchantFollowUp
	if err := s.db.Where("merchant_id = ?", merchantID).Order("status desc, id desc").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *AdminService) ListAllMerchantFollowUps(status, priority string) ([]model.MerchantFollowUp, error) {
	var rows []model.MerchantFollowUp
	query := s.db.Preload("Merchant").Model(&model.MerchantFollowUp{})
	if value := strings.TrimSpace(status); value != "" {
		query = query.Where("status = ?", value)
	}
	if value := strings.TrimSpace(priority); value != "" {
		query = query.Where("priority = ?", value)
	}
	if err := query.Order("status desc, next_follow_at asc, id desc").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *AdminService) CreateMerchantFollowUp(merchantID, operatorID uint, operatorRole string, req dto.CreateMerchantFollowUpRequest, audit AuditEvent) (*model.MerchantFollowUp, error) {
	if _, err := s.merchants.FindByID(merchantID); err != nil {
		return nil, err
	}
	content := strings.TrimSpace(req.Content)
	if content == "" {
		return nil, errors.New("follow-up content is required")
	}
	if len([]rune(content)) > 1000 {
		return nil, errors.New("follow-up content cannot exceed 1000 characters")
	}
	followType := strings.TrimSpace(req.Type)
	if followType == "" {
		followType = "risk"
	}
	priority := strings.TrimSpace(req.Priority)
	if priority == "" {
		priority = "normal"
	}
	var nextFollowAt *time.Time
	if value := strings.TrimSpace(req.NextFollowAt); value != "" {
		parsed, err := parseFollowUpTime(value)
		if err != nil {
			return nil, err
		}
		nextFollowAt = &parsed
	}
	var orderID *uint
	if req.OrderID > 0 {
		orderID = &req.OrderID
	}
	row := &model.MerchantFollowUp{
		MerchantID:   merchantID,
		Type:         followType,
		Priority:     priority,
		Status:       "open",
		Content:      content,
		Source:       trimTo(strings.TrimSpace(req.Source), 40),
		SourceID:     req.SourceID,
		OrderID:      orderID,
		OrderNo:      trimTo(strings.TrimSpace(req.OrderNo), 60),
		NextFollowAt: nextFollowAt,
		OperatorID:   operatorID,
		OperatorRole: strings.TrimSpace(operatorRole),
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(row).Error; err != nil {
			return err
		}
		event := audit
		event.Input.TargetType = "merchant_follow_up"
		event.Input.TargetID = row.ID
		event.Input.MerchantID = &row.MerchantID
		return AppendAuditTx(tx, event)
	})
	if err != nil {
		return nil, err
	}
	return row, nil
}

func (s *AdminService) UpdateMerchantFollowUpStatus(id uint, status string, audit AuditEvent) (*model.MerchantFollowUp, error) {
	var row model.MerchantFollowUp
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.First(&row, id).Error; err != nil {
			return err
		}
		row.Status = status
		if err := tx.Save(&row).Error; err != nil {
			return err
		}
		event := audit
		event.Input.TargetType = "merchant_follow_up"
		event.Input.TargetID = row.ID
		event.Input.MerchantID = &row.MerchantID
		return AppendAuditTx(tx, event)
	})
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (s *AdminService) OpenMerchantSubscription(id uint, req dto.OpenMerchantSubscriptionRequest, audit ...AuditEvent) (*model.Merchant, error) {
	plan := strings.TrimSpace(req.Plan)
	note := strings.TrimSpace(req.Note)
	days := req.DurationDays
	if days < 0 {
		return nil, errors.New("subscription duration must be greater than zero")
	}
	if plan != "month" && plan != "year" {
		return nil, errors.New("subscription plan is invalid")
	}
	var merchant model.Merchant
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.First(&merchant, id).Error; err != nil {
			return err
		}
		merchantPlanName := map[string]string{"month": "月付", "year": "年付"}[plan]
		var merchantPlan model.MerchantPlan
		if err := tx.Where("name = ?", merchantPlanName).First(&merchantPlan).Error; err != nil {
			return errors.New("merchant subscription plan is not initialized")
		}
		durationDays := days
		if durationDays == 0 {
			durationDays = merchantPlan.DurationDays
		}
		if durationDays <= 0 {
			return errors.New("subscription duration must be greater than zero")
		}
		merchant.SubscriptionPlan = plan
		merchant.SubscriptionStatus = "active"
		merchant.SubscriptionNote = note
		merchant.SubscriptionPauseReason = ""
		merchant.SubscriptionPausedAt = nil
		baseTime := time.Now()
		if merchant.SubscriptionExpireAt != nil && merchant.SubscriptionExpireAt.After(baseTime) {
			baseTime = *merchant.SubscriptionExpireAt
		} else if merchant.SubscriptionExpiredAt != nil && merchant.SubscriptionExpiredAt.After(baseTime) {
			baseTime = *merchant.SubscriptionExpiredAt
		}
		expiredAt := baseTime.AddDate(0, 0, durationDays)
		if expiredAt.Before(time.Now()) {
			merchant.SubscriptionStatus = "inactive"
		}
		merchant.SubscriptionExpiredAt = &expiredAt
		merchant.SubscriptionPlanID = &merchantPlan.ID
		merchant.SubscriptionExpireAt = &expiredAt
		if err := tx.Save(&merchant).Error; err != nil {
			return err
		}
		if len(audit) > 0 {
			event := audit[0]
			event.Input.TargetType = "merchant"
			event.Input.TargetID = merchant.ID
			event.Input.TargetName = merchant.Name
			event.Input.MerchantID = &merchant.ID
			if event.Input.Detail == nil {
				event.Input.Detail = map[string]interface{}{}
			}
			event.Input.Detail["plan"] = plan
			event.Input.Detail["duration_days"] = durationDays
			event.Input.Detail["note"] = note
			event.Input.Detail["expire_at"] = expiredAt
			return appendOptionalAuditTx(tx, []AuditEvent{event})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &merchant, nil
}

func (s *AdminService) StopMerchantSubscription(id uint, audit ...AuditEvent) (*model.Merchant, error) {
	var merchant model.Merchant
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.First(&merchant, id).Error; err != nil {
			return err
		}
		merchant.SubscriptionStatus = "inactive"
		merchant.SubscriptionExpireAt = nil
		merchant.SubscriptionExpiredAt = nil
		if err := tx.Save(&merchant).Error; err != nil {
			return err
		}
		if len(audit) > 0 {
			event := audit[0]
			event.Input.TargetType = "merchant"
			event.Input.TargetID = merchant.ID
			event.Input.TargetName = merchant.Name
			event.Input.MerchantID = &merchant.ID
			return appendOptionalAuditTx(tx, []AuditEvent{event})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &merchant, nil
}

type merchantSubscriptionAuditState struct {
	Status   string     `json:"status"`
	ExpireAt *time.Time `json:"expire_at"`
	PausedAt *time.Time `json:"paused_at,omitempty"`
}

func subscriptionAuditState(merchant model.Merchant) merchantSubscriptionAuditState {
	return merchantSubscriptionAuditState{
		Status:   merchant.SubscriptionStatus,
		ExpireAt: subscriptionExpiry(&merchant),
		PausedAt: merchant.SubscriptionPausedAt,
	}
}

func subscriptionExpiry(merchant *model.Merchant) *time.Time {
	if merchant.SubscriptionExpireAt != nil {
		return merchant.SubscriptionExpireAt
	}
	return merchant.SubscriptionExpiredAt
}

func (s *AdminService) PauseMerchantSubscription(id uint, reason string, actor MerchantSubscriptionActor) (*model.Merchant, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, errors.New("pause reason is required")
	}
	if len([]rune(reason)) > 255 {
		return nil, errors.New("pause reason must be 255 characters or fewer")
	}

	now := time.Now()
	var updated model.Merchant
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var merchant model.Merchant
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&merchant, id).Error; err != nil {
			return err
		}
		if !merchant.HasActiveSubscriptionAt(now) {
			return errors.New("only an unexpired active subscription can be paused")
		}

		before := subscriptionAuditState(merchant)
		result := tx.Model(&model.Merchant{}).
			Where("id = ? AND subscription_status = ?", id, "active").
			Updates(map[string]interface{}{
				"subscription_status":       "paused",
				"subscription_pause_reason": reason,
				"subscription_paused_at":    now,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("subscription changed while pausing; reload and try again")
		}

		merchant.SubscriptionStatus = "paused"
		merchant.SubscriptionPauseReason = reason
		merchant.SubscriptionPausedAt = &now
		if err := recordMerchantSubscriptionAudit(tx, id, merchant.Name, "merchant_subscription_pause", reason, before, subscriptionAuditState(merchant), actor, now); err != nil {
			return err
		}
		updated = merchant
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

func (s *AdminService) ResumeMerchantSubscription(id uint, actor MerchantSubscriptionActor) (*model.Merchant, error) {
	now := time.Now()
	var updated model.Merchant
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var merchant model.Merchant
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&merchant, id).Error; err != nil {
			return err
		}
		if merchant.SubscriptionStatus != "paused" {
			return errors.New("only a subscription paused through this flow can be resumed")
		}
		expireAt := subscriptionExpiry(&merchant)
		if expireAt == nil || !expireAt.After(now) {
			return errors.New("paused subscription has expired and must be renewed")
		}

		before := subscriptionAuditState(merchant)
		reason := merchant.SubscriptionPauseReason
		result := tx.Model(&model.Merchant{}).
			Where("id = ? AND subscription_status = ?", id, "paused").
			Updates(map[string]interface{}{
				"subscription_status":       "active",
				"subscription_pause_reason": "",
				"subscription_paused_at":    nil,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("subscription changed while resuming; reload and try again")
		}

		merchant.SubscriptionStatus = "active"
		merchant.SubscriptionPauseReason = ""
		merchant.SubscriptionPausedAt = nil
		if err := recordMerchantSubscriptionAudit(tx, id, merchant.Name, "merchant_subscription_resume", reason, before, subscriptionAuditState(merchant), actor, now); err != nil {
			return err
		}
		updated = merchant
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

func recordMerchantSubscriptionAudit(tx *gorm.DB, merchantID uint, merchantName, action, reason string, before, after merchantSubscriptionAuditState, actor MerchantSubscriptionActor, at time.Time) error {
	role := strings.TrimSpace(actor.Type)
	if role == "" {
		role = "unknown"
	}
	_ = reason // Pause reason stays on the merchant record, never in audit Detail.
	detail, err := json.Marshal(map[string]interface{}{
		"purpose":   auditPurposeForAction(action),
		"action":    action,
		"timestamp": at,
		"before":    before,
		"after":     after,
	})
	if err != nil {
		return err
	}
	merchantIDCopy := merchantID
	log := &model.AuditLog{
		BaseModel:  model.BaseModel{CreatedAt: at, UpdatedAt: at},
		ActorID:    actor.ID,
		ActorType:  role,
		ActorName:  "",
		Action:     action,
		TargetType: "merchant",
		TargetID:   merchantID,
		TargetName: "",
		MerchantID: &merchantIDCopy,
		IP:         sanitizeAuditIP(actor.IP),
		UserAgent:  truncateAuditUserAgent(actor.UserAgent),
		Detail:     string(detail),
	}
	return tx.Create(log).Error
}

func merchantSubscriptionActorName(tx *gorm.DB, actorID uint, actorType string) string {
	if actorID == 0 {
		return "system"
	}
	if actorType == "admin" || actorType == "super_admin" {
		var admin model.AdminUser
		if err := tx.Select("id", "username", "display_name").First(&admin, actorID).Error; err == nil {
			if admin.DisplayName != "" {
				return admin.DisplayName
			}
			return admin.Username
		}
		return "unknown"
	}
	var user model.User
	if err := tx.Select("id", "display_name", "phone", "email").First(&user, actorID).Error; err == nil {
		if user.DisplayName != "" {
			return user.DisplayName
		}
		if user.Phone != "" {
			return user.Phone
		}
		if user.Email != "" {
			return user.Email
		}
	}
	return "unknown"
}

func (s *AdminService) GetMerchant(id uint) (*model.Merchant, error) {
	return s.merchants.FindByID(id)
}

func (s *AdminService) ListMerchantSubscriptionOrders(merchantID uint) ([]model.Order, error) {
	var orders []model.Order
	err := s.db.Preload("MerchantPlan").
		Where("merchant_id = ? AND order_type = ?", merchantID, "merchant_subscription").
		Order("created_at desc, id desc").
		Limit(20).
		Find(&orders).Error
	return orders, err
}

func (s *AdminService) ListMerchantStoreOrders(merchantID uint, limit int) ([]model.Order, error) {
	if limit <= 0 {
		limit = 10
	}
	var orders []model.Order
	err := s.db.Preload("Store").Preload("Promotion").
		Where("merchant_id = ? AND order_type = ?", merchantID, "store_order").
		Order("created_at desc, id desc").
		Limit(limit).
		Find(&orders).Error
	return orders, err
}

func (s *AdminService) PrepareMerchantSettlement(merchantID uint) (*MerchantSettlementPrepare, error) {
	if _, err := s.merchants.FindByID(merchantID); err != nil {
		return nil, errors.New("商家不存在")
	}
	orders, err := s.unsettledMerchantOrders(merchantID)
	if err != nil {
		return nil, err
	}
	prepare := &MerchantSettlementPrepare{
		MerchantID: merchantID,
		Orders:     orders,
	}
	for i := range orders {
		order := orders[i]
		prepare.OrderCount++
		prepare.TotalAmountCents += settlementOrderAmount(order)
		prepare.RefundAmountCents += order.RefundedAmount
		if prepare.PeriodStart == nil || order.CreatedAt.Before(*prepare.PeriodStart) {
			t := order.CreatedAt
			prepare.PeriodStart = &t
		}
		if prepare.PeriodEnd == nil || order.CreatedAt.After(*prepare.PeriodEnd) {
			t := order.CreatedAt
			prepare.PeriodEnd = &t
		}
	}
	prepare.NetAmountCents = prepare.TotalAmountCents - prepare.RefundAmountCents
	if prepare.NetAmountCents < 0 {
		prepare.NetAmountCents = 0
	}
	return prepare, nil
}

func (s *AdminService) CreateMerchantSettlement(merchantID uint, req dto.CreateMerchantSettlementRequest, audit ...AuditEvent) (*model.MerchantSettlement, []model.Order, error) {
	if _, err := s.merchants.FindByID(merchantID); err != nil {
		return nil, nil, errors.New("商家不存在")
	}
	remark := strings.TrimSpace(req.Remark)
	var settlement model.MerchantSettlement
	var settledOrders []model.Order
	err := s.db.Transaction(func(tx *gorm.DB) error {
		orders, err := s.unsettledMerchantOrdersTx(tx, merchantID)
		if err != nil {
			return err
		}
		if len(orders) == 0 {
			return errors.New("暂无可结算订单")
		}
		var total, refunded int64
		var periodStart, periodEnd *time.Time
		orderIDs := make([]uint, 0, len(orders))
		for i := range orders {
			order := orders[i]
			orderIDs = append(orderIDs, order.ID)
			total += settlementOrderAmount(order)
			refunded += order.RefundedAmount
			if periodStart == nil || order.CreatedAt.Before(*periodStart) {
				t := order.CreatedAt
				periodStart = &t
			}
			if periodEnd == nil || order.CreatedAt.After(*periodEnd) {
				t := order.CreatedAt
				periodEnd = &t
			}
		}
		net := total - refunded
		if net < 0 {
			net = 0
		}
		settlement = model.MerchantSettlement{
			MerchantID:            merchantID,
			SettlementPeriodStart: periodStart,
			SettlementPeriodEnd:   periodEnd,
			OrderCount:            len(orders),
			TotalAmountCents:      total,
			RefundAmountCents:     refunded,
			NetAmountCents:        net,
			Status:                "pending",
			Remark:                remark,
		}
		if err := tx.Create(&settlement).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.Order{}).Where("id IN ?", orderIDs).Update("settlement_id", settlement.ID).Error; err != nil {
			return err
		}
		settledOrders = orders
		if len(audit) > 0 {
			event := audit[0]
			event.Input.TargetType = "merchant_settlement"
			event.Input.TargetID = settlement.ID
			event.Input.MerchantID = &merchantID
			if event.Input.Detail == nil {
				event.Input.Detail = map[string]interface{}{}
			}
			event.Input.Detail["order_count"] = settlement.OrderCount
			event.Input.Detail["net_amount"] = settlement.NetAmountCents
			return appendOptionalAuditTx(tx, []AuditEvent{event})
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return &settlement, settledOrders, nil
}

func (s *AdminService) ListMerchantSettlements(merchantID uint) ([]model.MerchantSettlement, error) {
	var list []model.MerchantSettlement
	err := s.db.Where("merchant_id = ?", merchantID).Order("id desc").Find(&list).Error
	return list, err
}

func (s *AdminService) GetMerchantSettlement(id uint) (*model.MerchantSettlement, []model.Order, error) {
	var settlement model.MerchantSettlement
	if err := s.db.Preload("Merchant").First(&settlement, id).Error; err != nil {
		return nil, nil, err
	}
	var orders []model.Order
	err := s.db.Preload("Store").
		Where("settlement_id = ?", settlement.ID).
		Order("created_at desc").
		Find(&orders).Error
	return &settlement, orders, err
}

func (s *AdminService) MarkMerchantSettlementPaid(id uint, req dto.MarkMerchantSettlementPaidRequest, audit ...AuditEvent) (*model.MerchantSettlement, error) {
	var settlement model.MerchantSettlement
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.First(&settlement, id).Error; err != nil {
			return err
		}
		now := time.Now()
		settlement.Status = "paid"
		settlement.PaidAt = &now
		if remark := strings.TrimSpace(req.Remark); remark != "" {
			settlement.Remark = remark
		}
		if err := tx.Save(&settlement).Error; err != nil {
			return err
		}
		if len(audit) > 0 {
			event := audit[0]
			event.Input.TargetType = "merchant_settlement"
			event.Input.TargetID = settlement.ID
			event.Input.MerchantID = &settlement.MerchantID
			if event.Input.Detail == nil {
				event.Input.Detail = map[string]interface{}{}
			}
			event.Input.Detail["net_amount"] = settlement.NetAmountCents
			return appendOptionalAuditTx(tx, []AuditEvent{event})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &settlement, nil
}

func (s *AdminService) unsettledMerchantOrders(merchantID uint) ([]model.Order, error) {
	return s.unsettledMerchantOrdersTx(s.db, merchantID)
}

func (s *AdminService) unsettledMerchantOrdersTx(tx *gorm.DB, merchantID uint) ([]model.Order, error) {
	var orders []model.Order
	err := tx.Preload("Store").
		Where("merchant_id = ? AND order_type = ? AND settlement_id IS NULL", merchantID, "store_order").
		Where("status IN ? AND paid_at IS NOT NULL AND total_amount > 0", []string{"accepted", "completed"}).
		Order("created_at asc").
		Find(&orders).Error
	return orders, err
}

func (s *AdminService) ListMerchantStores(merchantID uint, page, pageSize int) ([]model.Store, int64, error) {
	if _, err := s.merchants.FindByID(merchantID); err != nil {
		return nil, 0, errors.New("商家不存在")
	}
	return s.stores.ListByMerchant(merchantID, (page-1)*pageSize, pageSize)
}

func (s *AdminService) ListMerchantLeads(merchantID uint, page, pageSize int) ([]model.CustomerLead, int64, error) {
	if _, err := s.merchants.FindByID(merchantID); err != nil {
		return nil, 0, errors.New("\u5546\u5bb6\u4e0d\u5b58\u5728")
	}
	return s.leads.ListByMerchant(merchantID, (page-1)*pageSize, pageSize)
}

func (s *AdminService) MerchantLeadStats(merchantID uint) (map[string]int64, error) {
	if _, err := s.merchants.FindByID(merchantID); err != nil {
		return nil, errors.New("\u5546\u5bb6\u4e0d\u5b58\u5728")
	}
	return s.leads.CountByStatus(merchantID)
}

func (s *AdminService) GenerateMerchantInsights(merchantID uint) (map[string]interface{}, error) {
	merchant, err := s.merchants.FindByID(merchantID)
	if err != nil {
		return nil, errors.New("\u5546\u5bb6\u4e0d\u5b58\u5728")
	}

	stores, storeTotal, err := s.stores.ListByMerchant(merchantID, 0, 100)
	if err != nil {
		return nil, err
	}
	stats, err := s.leads.CountByStatus(merchantID)
	if err != nil {
		return nil, err
	}
	orderStats := s.merchantOrderStats(merchantID)
	hotProducts := s.hotProducts(merchantID, true)
	slowProducts := s.hotProducts(merchantID, false)
	customerProfiles, err := s.ListMerchantCustomerProfiles(merchantID, 8)
	if err != nil {
		return nil, err
	}
	customerSummary := summarizeCustomerProfiles(customerProfiles)

	activeStores := int64(0)
	for _, store := range stores {
		if store.Status == "active" {
			activeStores++
		}
	}

	totalLeads := stats["new"] + stats["contacted"] + stats["converted"] + stats["invalid"]
	conversionRate := 0.0
	if totalLeads > 0 {
		conversionRate = float64(stats["converted"]) / float64(totalLeads)
	}

	insights := make([]map[string]string, 0, 5)
	if merchant.Status != "active" {
		insights = append(insights, map[string]string{
			"type":    "warning",
			"title":   "\u5148\u5b8c\u6210\u5546\u5bb6\u542f\u7528",
			"content": "\u5f53\u524d\u5546\u5bb6\u5c1a\u672a\u542f\u7528\uff0c\u987e\u5ba2\u7ebf\u7d22\u4f1a\u53d7\u9650\u3002\u5efa\u8bae\u5148\u5b8c\u6210\u5ba1\u6838\u548c\u670d\u52a1\u5f00\u901a\u3002",
		})
	}
	if merchant.SubscriptionStatus != "active" {
		insights = append(insights, map[string]string{
			"type":    "warning",
			"title":   "\u5efa\u8bae\u5f00\u901a\u5546\u5bb6\u670d\u52a1",
			"content": "\u8be5\u5546\u5bb6\u6682\u672a\u5904\u4e8e\u670d\u52a1\u4e2d\uff0c\u540e\u7eed AI \u8fd0\u8425\u3001\u7ebf\u7d22\u5206\u6790\u7b49\u80fd\u529b\u53ef\u4e0e\u5957\u9910\u7ed1\u5b9a\u3002",
		})
	}
	if storeTotal == 0 || activeStores == 0 {
		insights = append(insights, map[string]string{
			"type":    "warning",
			"title":   "\u5148\u5efa\u7acb\u95e8\u5e97\u5165\u53e3",
			"content": "\u5f53\u524d\u6ca1\u6709\u53ef\u7528\u95e8\u5e97\u5165\u53e3\uff0c\u5efa\u8bae\u5148\u4e3a\u5546\u5bb6\u521b\u5efa\u5e76\u542f\u7528\u95e8\u5e97\uff0c\u518d\u63a8\u5e7f\u987e\u5ba2\u626b\u7801\u94fe\u63a5\u3002",
		})
	}
	if totalLeads == 0 {
		insights = append(insights, map[string]string{
			"type":    "info",
			"title":   "\u5efa\u8bae\u5f3a\u5316\u626b\u7801\u8f6c\u5316",
			"content": "\u76ee\u524d\u8fd8\u6ca1\u6709\u987e\u5ba2\u7ebf\u7d22\uff0c\u53ef\u5728\u95e8\u5e97\u9875\u589e\u52a0\u4f18\u60e0\u3001\u9884\u7ea6\u6216\u8fdb\u5e97\u798f\u5229\u6587\u6848\u3002",
		})
	} else {
		if stats["new"] > 0 {
			insights = append(insights, map[string]string{
				"type":    "action",
				"title":   "\u4f18\u5148\u5904\u7406\u65b0\u7ebf\u7d22",
				"content": "\u5f53\u524d\u8fd8\u6709\u65b0\u7ebf\u7d22\u672a\u8ddf\u8fdb\uff0c\u5efa\u8bae\u5728 24 \u5c0f\u65f6\u5185\u8054\u7cfb\uff0c\u907f\u514d\u610f\u5411\u964d\u4f4e\u3002",
			})
		}
		if stats["contacted"] > stats["converted"] {
			insights = append(insights, map[string]string{
				"type":    "action",
				"title":   "\u8ddf\u8fdb\u5df2\u8054\u7cfb\u5ba2\u6237",
				"content": "\u5df2\u8054\u7cfb\u7ebf\u7d22\u591a\u4e8e\u5df2\u6210\u4ea4\u7ebf\u7d22\uff0c\u5efa\u8bae\u751f\u6210\u4e8c\u6b21\u8ddf\u8fdb\u8bdd\u672f\u6216\u63d0\u4f9b\u9650\u65f6\u4f18\u60e0\u3002",
			})
		}
		if conversionRate >= 0.3 {
			insights = append(insights, map[string]string{
				"type":    "success",
				"title":   "\u7ebf\u7d22\u8f6c\u5316\u8868\u73b0\u4e0d\u9519",
				"content": "\u5f53\u524d\u6210\u4ea4\u5360\u6bd4\u8f83\u597d\uff0c\u5efa\u8bae\u590d\u7528\u73b0\u6709\u95e8\u5e97\u9875\u6587\u6848\u548c\u8ddf\u8fdb\u65b9\u5f0f\u3002",
			})
		}
	}
	if orderStats["order_count"] > 0 {
		cancelRate := float64(orderStats["closed_count"]) / float64(orderStats["order_count"])
		if cancelRate >= 0.3 {
			insights = append(insights, map[string]string{
				"type":    "warning",
				"title":   "订单取消率偏高",
				"content": "近期取消订单占比较高，建议检查商品上下架状态、营业时间和接单响应速度，必要时先暂停接单避免继续损失体验。",
			})
		}
		if len(hotProducts) > 0 {
			insights = append(insights, map[string]string{
				"type":    "success",
				"title":   "发现热销商品",
				"content": "热销商品可以放到分类靠前位置，并搭配满减活动提升客单价。",
			})
		}
		if len(slowProducts) > 0 {
			insights = append(insights, map[string]string{
				"type":    "action",
				"title":   "低动销商品需要优化",
				"content": "部分商品近期销量偏低，可尝试改标题、换图片，或创建折扣活动进行测试。",
			})
		}
	}
	if customerSummary["sleeping"] > 0 || customerSummary["risk"] > 0 {
		insights = append(insights, map[string]string{
			"type":    "action",
			"title":   "优先召回风险顾客",
			"content": "已有顾客出现沉睡或订单关闭信号，建议创建低门槛优惠券，并结合热销商品进行召回。",
		})
	}
	if customerSummary["high_value"] > 0 {
		insights = append(insights, map[string]string{
			"type":    "success",
			"title":   "维护高价值顾客",
			"content": "发现高价值顾客，可设置专属折扣、生日权益或新品优先通知，提升长期复购。",
		})
	}

	if len(insights) == 0 {
		insights = append(insights, map[string]string{
			"type":    "info",
			"title":   "\u8fd0\u8425\u72b6\u6001\u7a33\u5b9a",
			"content": "\u5f53\u524d\u6570\u636e\u6682\u65e0\u660e\u663e\u98ce\u9669\uff0c\u5efa\u8bae\u7ee7\u7eed\u89c2\u5bdf\u7ebf\u7d22\u589e\u957f\u548c\u8f6c\u5316\u7387\u3002",
		})
	}

	return map[string]interface{}{
		"summary": map[string]interface{}{
			"total_leads":     totalLeads,
			"active_stores":   activeStores,
			"conversion_rate": conversionRate,
		},
		"lead_stats":        stats,
		"order_stats":       orderStats,
		"hot_products":      hotProducts,
		"slow_products":     slowProducts,
		"customer_profiles": customerProfiles,
		"customer_summary":  customerSummary,
		"insights":          insights,
		"engine":            "order_rule_based_v2",
	}, nil
}

func summarizeCustomerProfiles(rows []CustomerProfileRow) map[string]int64 {
	result := map[string]int64{
		"total":      int64(len(rows)),
		"new":        0,
		"repeat":     0,
		"high_value": 0,
		"sleeping":   0,
		"risk":       0,
	}
	for _, row := range rows {
		switch row.AITag {
		case "新顾客":
			result["new"]++
		case "复购顾客":
			result["repeat"]++
		case "高价值顾客":
			result["high_value"]++
		case "沉睡顾客":
			result["sleeping"]++
		case "流失风险":
			result["risk"]++
		}
	}
	return result
}

func (s *AdminService) merchantOrderStats(merchantID uint) map[string]int64 {
	var rows []struct {
		Status string
		Count  int64
		Amount int64
	}
	s.db.Model(&model.Order{}).
		Select("status, COUNT(*) AS count, COALESCE(SUM(CASE WHEN paid_at IS NOT NULL AND total_amount > 0 THEN total_amount ELSE 0 END),0) AS amount").
		Where("merchant_id = ? AND order_type = ?", merchantID, "store_order").
		Group("status").
		Scan(&rows)

	result := map[string]int64{"order_count": 0, "trade_amount": 0, "closed_count": 0, "completed_count": 0, "accepted_count": 0}
	for _, row := range rows {
		result["order_count"] += row.Count
		result["trade_amount"] += row.Amount
		if row.Status == "closed" {
			result["closed_count"] = row.Count
		}
		if row.Status == "completed" {
			result["completed_count"] = row.Count
		}
		if row.Status == "accepted" || row.Status == "completed" {
			result["accepted_count"] += row.Count
		}
	}
	return result
}

func (s *AdminService) hotProducts(merchantID uint, desc bool) []map[string]interface{} {
	var orders []model.Order
	if err := s.db.Where("merchant_id = ? AND order_type = ? AND paid_at IS NOT NULL AND total_amount > 0", merchantID, "store_order").Find(&orders).Error; err != nil {
		return []map[string]interface{}{}
	}
	type productAgg struct {
		Name     string
		Quantity int
		Amount   int64
	}
	stats := map[string]*productAgg{}
	for _, order := range orders {
		var items []StoreOrderItemSnapshot
		if err := json.Unmarshal([]byte(order.Items), &items); err != nil {
			continue
		}
		for _, item := range items {
			key := item.Name
			if stats[key] == nil {
				stats[key] = &productAgg{Name: item.Name}
			}
			stats[key].Quantity += item.Quantity
			stats[key].Amount += item.LineAmount
		}
	}
	rows := make([]map[string]interface{}, 0, len(stats))
	for _, item := range stats {
		rows = append(rows, map[string]interface{}{"name": item.Name, "quantity": item.Quantity, "amount": item.Amount})
	}
	sort.Slice(rows, func(i, j int) bool {
		if desc {
			return rows[i]["quantity"].(int) > rows[j]["quantity"].(int)
		}
		return rows[i]["quantity"].(int) < rows[j]["quantity"].(int)
	})
	if len(rows) > 5 {
		return rows[:5]
	}
	return rows
}

func (s *AdminService) UpdateMerchantLead(merchantID, leadID uint, req dto.UpdateCustomerLeadRequest, audit AuditEvent) (*model.CustomerLead, error) {
	status := strings.TrimSpace(req.Status)
	note := strings.TrimSpace(req.FollowUpNote)
	if status != "new" && status != "contacted" && status != "converted" && status != "invalid" {
		return nil, errors.New("\u7ebf\u7d22\u72b6\u6001\u65e0\u6548")
	}
	if len(note) > 500 {
		return nil, errors.New("\u8ddf\u8fdb\u5907\u6ce8\u4e0d\u80fd\u8d85\u8fc7 500 \u5b57")
	}

	var updated model.CustomerLead
	err := s.db.Transaction(func(tx *gorm.DB) error {
		lead, err := repository.NewCustomerLeadRepository(tx).FindByMerchantAndID(merchantID, leadID)
		if err != nil {
			return errors.New("线索不存在")
		}
		lead.Status = status
		lead.FollowUpNote = note
		if err := tx.Save(lead).Error; err != nil {
			return err
		}

		audit.Input.Action = "admin_customer_lead_update"
		audit.Input.TargetType = "merchant_customer_lead"
		audit.Input.TargetID = lead.ID
		audit.Input.TargetName = ""
		audit.Input.MerchantID = &lead.MerchantID
		audit.Input.Detail = nil
		if err := AppendAuditTx(tx, audit); err != nil {
			return fmt.Errorf("persist customer lead update audit: %w", err)
		}
		updated = *lead
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

func (s *AdminService) SaveMerchantStore(merchantID, storeID uint, req dto.AdminSaveStoreRequest, audit AuditEvent) (*model.Store, error) {
	name := strings.TrimSpace(req.Name)
	address := strings.TrimSpace(req.Address)
	phone := strings.TrimSpace(req.ContactPhone)
	status := strings.TrimSpace(req.Status)
	businessHours := strings.TrimSpace(req.BusinessHours)
	pauseReason := strings.TrimSpace(req.PauseReason)
	isOpen := true
	if req.IsOpen != nil {
		isOpen = *req.IsOpen
	}

	if name == "" {
		return nil, errors.New("门店名称不能为空")
	}
	if !isValidAdminManagedPhone(phone) {
		return nil, errors.New("门店联系电话必须为 11 位手机号")
	}
	if status == "" {
		status = "active"
	}
	if status != "active" && status != "inactive" {
		return nil, errors.New("门店状态无效")
	}
	var saved *model.Store
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if _, err := repository.NewMerchantRepository(tx).FindByID(merchantID); err != nil {
			return errors.New("商家不存在")
		}
		stores := repository.NewStoreRepository(tx)
		if storeID == 0 {
			if _, err := stores.FindByMerchantAndName(merchantID, name); err == nil {
				return errors.New("同一商家下门店名称不能重复")
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			saved = &model.Store{
				MerchantID:    merchantID,
				Name:          name,
				Address:       address,
				ContactPhone:  phone,
				Status:        status,
				IsOpen:        isOpen,
				BusinessHours: businessHours,
				PauseReason:   pauseReason,
			}
			if err := stores.Create(saved); err != nil {
				return err
			}
			audit.Input.Action = "admin_merchant_store_create"
		} else {
			store, err := stores.FindByMerchantAndID(merchantID, storeID)
			if err != nil {
				return errors.New("门店不存在")
			}
			if store.Name != name {
				if existing, err := stores.FindByMerchantAndName(merchantID, name); err == nil && existing.ID != storeID {
					return errors.New("同一商家下门店名称不能重复")
				} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
					return err
				}
			}
			store.Name = name
			store.Address = address
			store.ContactPhone = phone
			store.Status = status
			store.BusinessHours = businessHours
			store.PauseReason = pauseReason
			if req.IsOpen != nil {
				store.IsOpen = *req.IsOpen
			}
			if err := stores.Save(store); err != nil {
				return err
			}
			saved = store
			audit.Input.Action = "admin_merchant_store_update"
		}
		audit.Input.TargetType = "merchant_store"
		audit.Input.TargetID = saved.ID
		audit.Input.TargetName = ""
		audit.Input.MerchantID = &merchantID
		audit.Input.Detail = nil
		if err := AppendAuditTx(tx, audit); err != nil {
			return fmt.Errorf("persist merchant store audit: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return saved, nil
}

func (s *AdminService) DisableMerchantStore(merchantID, storeID uint, audit AuditEvent) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		store, err := repository.NewStoreRepository(tx).FindByMerchantAndID(merchantID, storeID)
		if err != nil {
			return errors.New("门店不存在")
		}
		store.Status = "inactive"
		if err := tx.Save(store).Error; err != nil {
			return err
		}
		audit.Input.Action = "admin_merchant_store_disable"
		audit.Input.TargetType = "merchant_store"
		audit.Input.TargetID = store.ID
		audit.Input.TargetName = ""
		audit.Input.MerchantID = &merchantID
		audit.Input.Detail = nil
		if err := AppendAuditTx(tx, audit); err != nil {
			return fmt.Errorf("persist merchant store audit: %w", err)
		}
		return nil
	})
}

func (s *AdminService) UpdateUserStatus(id uint, status string, audit ...AuditEvent) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var user model.User
		if err := tx.First(&user, id).Error; err != nil {
			return err
		}
		user.Status = status
		if err := tx.Save(&user).Error; err != nil {
			return err
		}
		if len(audit) > 0 {
			event := audit[0]
			event.Input.TargetType = "user"
			event.Input.TargetID = user.ID
			event.Input.TargetName = user.DisplayName
			if event.Input.Detail == nil {
				event.Input.Detail = map[string]interface{}{}
			}
			event.Input.Detail["status"] = status
			return appendOptionalAuditTx(tx, []AuditEvent{event})
		}
		return nil
	})
}

func (s *AdminService) ManualOpenMember(id, packageID uint) error {
	user, err := s.users.FindByID(id)
	if err != nil {
		return err
	}
	if packageID == 0 {
		return errors.New("package_id is required")
	}
	pkg, err := s.packages.FindByID(packageID)
	if err != nil {
		return err
	}
	orderService := NewOrderService(s.db)
	return orderService.applyPackageToUser(user, pkg, false)
}

func (s *AdminService) AdjustUserMember(id uint, req dto.ManualOpenMemberRequest, audit ...AuditEvent) (*model.User, error) {
	var user model.User
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.First(&user, id).Error; err != nil {
			return err
		}
		if req.PackageID > 0 {
			var pkg model.MembershipPackage
			if err := tx.First(&pkg, req.PackageID).Error; err != nil {
				return err
			}
			if err := NewOrderService(tx).applyPackageToUserTx(tx, &user, &pkg, req.AutoRenew); err != nil {
				return err
			}
		}

		level := strings.TrimSpace(req.MemberLevel)
		if level != "" {
			user.MemberLevel = level
		}
		if req.DurationDays > 0 {
			now := time.Now()
			base := now
			if user.ExpiredAt != nil && user.ExpiredAt.After(now) {
				base = *user.ExpiredAt
			}
			expiredAt := base.AddDate(0, 0, req.DurationDays)
			user.ExpiredAt = &expiredAt
		}
		if strings.TrimSpace(req.ExpiredAt) != "" {
			expiredAt, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(req.ExpiredAt), time.Local)
			if err != nil {
				return errors.New("expired_at format must be YYYY-MM-DD")
			}
			expiredAt = time.Date(expiredAt.Year(), expiredAt.Month(), expiredAt.Day(), 23, 59, 59, 0, time.Local)
			user.ExpiredAt = &expiredAt
		}
		if req.QuotaDelta != 0 {
			user.RemainingQuota += req.QuotaDelta
			if user.RemainingQuota < 0 {
				user.RemainingQuota = 0
			}
		}
		user.AutoRenew = req.AutoRenew
		if err := tx.Save(&user).Error; err != nil {
			return err
		}
		if len(audit) > 0 {
			event := audit[0]
			event.Input.TargetType = "user"
			event.Input.TargetID = user.ID
			event.Input.TargetName = user.DisplayName
			return appendOptionalAuditTx(tx, []AuditEvent{event})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (s *AdminService) UpdateUserPhone(id uint, phone string, audit AuditEvent) error {
	phone = strings.TrimSpace(phone)
	if !isValidAdminManagedPhone(phone) {
		return errors.New("phone must be 11 digits")
	}

	return s.db.Transaction(func(tx *gorm.DB) error {
		var user model.User
		if err := tx.First(&user, id).Error; err != nil {
			return err
		}

		if user.Phone != phone {
			var existing model.User
			err := tx.Where("phone = ?", phone).First(&existing).Error
			if err == nil && existing.ID != id {
				return errors.New("phone already in use")
			}
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}

		user.Phone = phone
		if err := tx.Save(&user).Error; err != nil {
			return err
		}

		audit.Input.Action = "user_phone_update"
		audit.Input.TargetType = "user"
		audit.Input.TargetID = user.ID
		audit.Input.TargetName = ""
		audit.Input.MerchantID = nil
		audit.Input.Detail = nil
		return AppendAuditTx(tx, audit)
	})
}

func (s *AdminService) GenerateCards(req dto.BatchCardRequest, actor AuditActor) ([]model.CardCode, error) {
	var cards []model.CardCode
	err := s.db.Transaction(func(tx *gorm.DB) error {
		pkg, err := repository.NewPackageRepository(tx).FindByID(req.PackageID)
		if err != nil {
			return err
		}

		cards = make([]model.CardCode, 0, req.Count)
		batchNo := time.Now().Format("20060102150405")
		for i := 0; i < req.Count; i++ {
			random := make([]byte, 8)
			_, _ = rand.Read(random)
			cards = append(cards, model.CardCode{
				BatchNo:   "BATCH" + batchNo,
				Code:      "CARD-" + hex.EncodeToString(random),
				PackageID: pkg.ID,
				Quota:     req.Quota,
				Status:    "unused",
			})
		}

		if err := repository.NewCardRepository(tx).CreateBatch(cards); err != nil {
			return err
		}
		return appendCardBatchAuditTx(tx, actor, *pkg, req.Count, req.Quota)
	})
	if err != nil {
		return nil, err
	}
	return cards, nil
}

// SaveSystemConfig saves the full config including platform payment
// keys; callers must gate it to super-admin.
func (s *AdminService) SaveSystemConfig(req dto.SaveSystemConfigRequest, actor AuditActor) error {
	return s.saveSystemConfig(req, actor, true)
}

// SaveOrdinarySystemConfig saves only ordinary site config
// (site_name/filing_info/notice) for system_admin. Platform payment
// fields in req are ignored and existing values are preserved, so a
// system_admin can neither read (Configs filters them) nor change
// payment_gateway / platform收款码 through this path.
func (s *AdminService) SaveOrdinarySystemConfig(req dto.SaveSystemConfigRequest, actor AuditActor) error {
	return s.saveSystemConfig(req, actor, false)
}

func (s *AdminService) saveSystemConfig(req dto.SaveSystemConfigRequest, actor AuditActor, includePlatformPayment bool) error {
	if s == nil || s.db == nil {
		return errors.New("system config database is unavailable")
	}
	type configValue struct {
		key       string
		value     string
		encrypted bool
	}
	// Keep the historical key order so audit metadata is stable.
	values := []configValue{{key: "site_name", value: req.SiteName}}
	if includePlatformPayment {
		if s.cfg == nil {
			return errors.New("system config encryption is unavailable")
		}
		encrypted, err := utils.EncryptString(s.cfg.AESSecret, req.PaymentGateway)
		if err != nil {
			return err
		}
		values = append(values,
			configValue{key: "payment_gateway", value: encrypted, encrypted: true},
			configValue{key: "platform_alipay_qr_code", value: strings.TrimSpace(req.PlatformAlipayQRCode)},
			configValue{key: "platform_wechat_qr_code", value: strings.TrimSpace(req.PlatformWechatQRCode)},
			configValue{key: "platform_subscription_note", value: strings.TrimSpace(req.PlatformSubscriptionNote)},
		)
	}
	values = append(values,
		configValue{key: "filing_info", value: req.FilingInfo},
		configValue{key: "notice", value: req.Notice},
	)
	keys := make([]string, 0, len(values))
	for _, item := range values {
		keys = append(keys, item.key)
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		systems := repository.NewSystemRepository(tx)
		for _, item := range values {
			if err := systems.Upsert(item.key, item.value, item.encrypted); err != nil {
				return err
			}
		}
		return appendSystemConfigAuditTx(tx, actor, "platform_system_config_update", "平台系统配置更新", keys)
	})
}

func (s *AdminService) ListCards() ([]model.CardCode, error) {
	return s.cards.ListAll()
}

func (s *AdminService) ListSystemConfigs() ([]model.SystemConfig, error) {
	if s == nil || s.cfg == nil {
		return nil, errors.New("system config encryption is not configured")
	}
	list, err := s.systems.List()
	if err != nil {
		return nil, err
	}

	for idx := range list {
		if list[idx].IsEncrypted && list[idx].ConfigValue != "" {
			decrypted, decryptErr := utils.DecryptString(s.cfg.AESSecret, list[idx].ConfigValue)
			if decryptErr != nil {
				return nil, fmt.Errorf("decrypt encrypted system config %q: %w", list[idx].ConfigKey, decryptErr)
			}
			list[idx].ConfigValue = decrypted
		}
	}

	return list, nil
}

// GetRefundReviewThreshold returns the M2 refund-review threshold in
// cents (default 100000 = 1000 yuan when the key is missing, unparsable,
// or out of range). It reads the same SystemConfig key the refund path
// enforces, so the value shown to the super-admin is the value in force.
func (s *AdminService) GetRefundReviewThreshold() (int64, error) {
	if s == nil || s.systems == nil {
		return 0, errors.New("system config database is unavailable")
	}
	config, err := s.systems.Get(RefundReviewThresholdConfigKey)
	if err != nil {
		return RefundReviewThresholdDefaultCents, nil
	}
	parsed, parseErr := strconv.ParseInt(strings.TrimSpace(config.ConfigValue), 10, 64)
	if parseErr != nil || parsed < 0 || parsed > RefundReviewThresholdMaxCents {
		return RefundReviewThresholdDefaultCents, nil
	}
	return parsed, nil
}

// SetRefundReviewThreshold stores the M2 refund-review threshold in cents
// (0..100000000; 0 means every refund needs review). The write and its
// audit row commit in one transaction, like SaveSystemConfig.
func (s *AdminService) SetRefundReviewThreshold(cents int64, actor AuditActor) error {
	if s == nil || s.db == nil {
		return errors.New("system config database is unavailable")
	}
	if cents < 0 || cents > RefundReviewThresholdMaxCents {
		return fmt.Errorf("refund review threshold must be between 0 and %d cents", RefundReviewThresholdMaxCents)
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := repository.NewSystemRepository(tx).Upsert(RefundReviewThresholdConfigKey, strconv.FormatInt(cents, 10), false); err != nil {
			return err
		}
		return appendSystemConfigAuditTx(tx, actor, "admin_refund_review_threshold_update", "退款复核阈值更新", []string{RefundReviewThresholdConfigKey})
	})
}

func (s *AdminService) SaveAIConfigPolicy(req dto.SaveAIConfigPolicyRequest, actor AuditActor) (AIConfigPolicy, error) {
	if req.Enabled {
		return AIConfigPolicy{}, errors.New("AI 启用由服务器环境配置控制，后台策略不能单独开启真实调用")
	}
	provider := strings.ToLower(strings.TrimSpace(req.Provider))
	if provider == "" {
		return AIConfigPolicy{}, errors.New("AI 供应商不能为空")
	}
	modelName := strings.TrimSpace(req.Model)
	if modelName == "" {
		return AIConfigPolicy{}, errors.New("AI 模型不能为空")
	}
	baseURL := strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
	quota := req.DailyQuotaPerMerchant
	if quota <= 0 {
		quota = 30
	}
	if quota > 5000 {
		return AIConfigPolicy{}, errors.New("单商家日额度不能超过 5000 次")
	}
	alertRate := req.FailureRateAlertPercent
	if alertRate <= 0 {
		alertRate = 20
	}
	if alertRate > 100 {
		return AIConfigPolicy{}, errors.New("失败率告警阈值不能超过 100%")
	}
	timeoutSeconds := req.TimeoutSeconds
	if timeoutSeconds <= 0 {
		timeoutSeconds = 20
	}
	if timeoutSeconds > 120 {
		return AIConfigPolicy{}, errors.New("AI 超时时间不能超过 120 秒")
	}
	costLimit := req.DailyCostLimitCents
	if costLimit < 0 {
		return AIConfigPolicy{}, errors.New("每日成本上限不能小于 0")
	}
	remark := trimRunes(strings.TrimSpace(req.Remark), 300)

	values := []struct {
		key   string
		value string
	}{
		{key: "ai_policy_provider", value: provider},
		{key: "ai_policy_base_url", value: baseURL},
		{key: "ai_policy_model", value: modelName},
		{key: "ai_policy_enabled", value: strconv.FormatBool(req.Enabled)},
		{key: "ai_policy_daily_quota_per_merchant", value: strconv.Itoa(quota)},
		{key: "ai_policy_daily_cost_limit_cents", value: strconv.FormatInt(costLimit, 10)},
		{key: "ai_policy_failure_rate_alert_percent", value: strconv.Itoa(alertRate)},
		{key: "ai_policy_timeout_seconds", value: strconv.Itoa(timeoutSeconds)},
		{key: "ai_policy_remark", value: remark},
	}
	keys := make([]string, 0, len(values))
	for _, item := range values {
		keys = append(keys, item.key)
	}
	if s == nil || s.db == nil {
		return AIConfigPolicy{}, errors.New("AI policy database is unavailable")
	}
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		systems := repository.NewSystemRepository(tx)
		for _, item := range values {
			if err := systems.Upsert(item.key, item.value, false); err != nil {
				return err
			}
		}
		return appendSystemConfigAuditTx(tx, actor, "ai_config_policy_update", "AI 策略配置更新", keys)
	}); err != nil {
		return AIConfigPolicy{}, err
	}
	return AIConfigPolicy{
		Provider:                provider,
		BaseURL:                 baseURL,
		Model:                   modelName,
		Enabled:                 req.Enabled,
		DailyQuotaPerMerchant:   quota,
		DailyCostLimitCents:     costLimit,
		FailureRateAlertPercent: alertRate,
		TimeoutSeconds:          timeoutSeconds,
		Remark:                  remark,
	}, nil
}

func appendSystemConfigAuditTx(tx *gorm.DB, actor AuditActor, action, purpose string, keys []string) error {
	if tx == nil {
		return errors.New("system config audit transaction is unavailable")
	}
	actorType := strings.TrimSpace(actor.Type)
	if actorType == "" {
		actorType = "unknown"
	}
	detail, err := json.Marshal(struct {
		Purpose      string   `json:"purpose"`
		UpdatedKeys  []string `json:"updated_keys"`
		UpdatedCount int      `json:"updated_count"`
	}{Purpose: purpose, UpdatedKeys: keys, UpdatedCount: len(keys)})
	if err != nil {
		return err
	}
	return tx.Create(&model.AuditLog{
		ActorID:    actor.ID,
		ActorType:  actorType,
		Action:     action,
		TargetType: "platform_system_config",
		IP:         sanitizeAuditIP(actor.IP),
		UserAgent:  truncateAuditUserAgent(actor.UserAgent),
		Detail:     string(detail),
	}).Error
}

func (s *AdminService) SecurityCheck() SecurityCheckReport {
	items := []SecurityCheckItem{
		s.checkAdminPassword(),
		s.checkProductionEnv(),
		s.checkSecrets(),
		s.checkDatabaseConfig(),
		s.checkAlipayConfig(),
		s.checkAIConfig(),
		s.checkBackupScripts(),
		s.checkRateLimit(),
		s.checkCORS(),
		s.checkBootstrapSafety(),
		s.checkLogging(),
	}
	healthSections := s.operationHealthSections()
	overall := "pass"
	for _, item := range items {
		if item.Status == "danger" {
			overall = "danger"
			break
		}
		if item.Status == "warning" && overall != "danger" {
			overall = "warning"
		}
	}
	for _, section := range healthSections {
		if section.Status == "danger" {
			overall = "danger"
			break
		}
		if section.Status == "warning" && overall != "danger" {
			overall = "warning"
		}
	}
	return SecurityCheckReport{
		OverallStatus:  overall,
		GeneratedAt:    time.Now(),
		Environment:    s.cfg.AppEnv,
		Items:          items,
		HealthSections: healthSections,
	}
}

func (s *AdminService) AIConfigStatus() AIConfigStatus {
	policy := s.loadAIConfigPolicy()
	if aiConfigured(s.cfg) {
		policy.Enabled = true
		policy.Provider = normalizeAIProviderName(s.cfg)
		policy.BaseURL = strings.TrimRight(strings.TrimSpace(s.cfg.AIBaseURL), "/")
		policy.Model = strings.TrimSpace(s.cfg.AIModel)
		return AIConfigStatus{
			Enabled:    true,
			Provider:   policy.Provider,
			Ready:      true,
			Status:     "warning",
			Summary:    "AI 已接入试用：真实调用已启用，用量与估算成本在成本中心查看；商家端不展示模型、Token 或成本。当前免费额度仅供测试演示，正式商用仍待付费额度与经营主体落地。",
			Suggestion: "继续观察成本中心用量、失败率与预算硬闸；正式商用前切换付费额度并完成主体、备案与合规告知。生成内容仍须商家人工确认后发布。",
			EnvExample: "AI_ENABLED=true\n# AI_BASE_URL / AI_API_KEY / AI_MODEL 只保存在服务器环境，不在后台录入或展示密钥",
			Presets:    aiProviderPresets(),
			Policy:     policy,
		}
	}
	policy.Enabled = false
	return AIConfigStatus{
		Enabled:    false,
		Provider:   "not_enabled",
		Ready:      false,
		Status:     "warning",
		Summary:    "AI 当前未启用或服务器配置不完整，不会发起真实调用；用量与成本记录仍可在成本中心查看。",
		Suggestion: "在服务器环境完整配置 AI_ENABLED、AI_BASE_URL、AI_API_KEY 与 AI_MODEL 后重启服务，再到成本中心核对真实调用记录。",
		EnvExample: "AI_ENABLED=true\n# AI_BASE_URL / AI_API_KEY / AI_MODEL 只保存在服务器环境，不在后台录入或展示密钥",
		Presets:    aiProviderPresets(),
		Policy:     policy,
	}
}

func (s *AdminService) loadAIConfigPolicy() AIConfigPolicy {
	policy := AIConfigPolicy{
		Provider:                firstNonEmpty(strings.TrimSpace(s.cfg.AIProvider), "deepseek"),
		BaseURL:                 strings.TrimRight(strings.TrimSpace(s.cfg.AIBaseURL), "/"),
		Model:                   firstNonEmpty(strings.TrimSpace(s.cfg.AIModel), "deepseek-chat"),
		Enabled:                 s.cfg.AIEnabled,
		DailyQuotaPerMerchant:   30,
		DailyCostLimitCents:     5000,
		FailureRateAlertPercent: 20,
		TimeoutSeconds:          s.cfg.AITimeoutSeconds,
		Remark:                  "API Key 保存在服务器环境变量；后台只维护供应商、模型、额度和告警策略。",
	}
	if policy.TimeoutSeconds <= 0 {
		policy.TimeoutSeconds = 20
	}
	values := s.systemConfigMap()
	if value := strings.TrimSpace(values["ai_policy_provider"]); value != "" {
		policy.Provider = value
	}
	if value := strings.TrimRight(strings.TrimSpace(values["ai_policy_base_url"]), "/"); value != "" {
		policy.BaseURL = value
	}
	if value := strings.TrimSpace(values["ai_policy_model"]); value != "" {
		policy.Model = value
	}
	if value := strings.TrimSpace(values["ai_policy_enabled"]); value != "" {
		if parsed, err := strconv.ParseBool(value); err == nil {
			policy.Enabled = parsed
		}
	}
	if value := strings.TrimSpace(values["ai_policy_daily_quota_per_merchant"]); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil && parsed > 0 {
			policy.DailyQuotaPerMerchant = parsed
		}
	}
	if value := strings.TrimSpace(values["ai_policy_daily_cost_limit_cents"]); value != "" {
		if parsed, err := strconv.ParseInt(value, 10, 64); err == nil && parsed >= 0 {
			policy.DailyCostLimitCents = parsed
		}
	}
	if value := strings.TrimSpace(values["ai_policy_failure_rate_alert_percent"]); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil && parsed > 0 {
			policy.FailureRateAlertPercent = parsed
		}
	}
	if value := strings.TrimSpace(values["ai_policy_timeout_seconds"]); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil && parsed > 0 {
			policy.TimeoutSeconds = parsed
		}
	}
	if value := strings.TrimSpace(values["ai_policy_remark"]); value != "" {
		policy.Remark = value
	}
	return policy
}

func (s *AdminService) systemConfigMap() map[string]string {
	values := make(map[string]string)
	list, err := s.systems.List()
	if err != nil {
		return values
	}
	for _, item := range list {
		values[item.ConfigKey] = item.ConfigValue
	}
	return values
}

func (s *AdminService) AIUsageOverview() (AIUsageOverview, error) {
	now := time.Now()
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	end := start.AddDate(0, 0, 1)
	base := s.db.Model(&model.MerchantAIUsageLog{}).Where("used_at >= ? AND used_at < ?", start, end)
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return AIUsageOverview{}, err
	}
	var success int64
	if err := base.Where("success = ?", true).Count(&success).Error; err != nil {
		return AIUsageOverview{}, err
	}
	var failed int64
	if err := base.Where("success = ?", false).Count(&failed).Error; err != nil {
		return AIUsageOverview{}, err
	}
	var fallback int64
	if err := base.Where("fallback = ?", true).Count(&fallback).Error; err != nil {
		return AIUsageOverview{}, err
	}
	var activeMerchants int64
	if err := base.Distinct("merchant_id").Count(&activeMerchants).Error; err != nil {
		return AIUsageOverview{}, err
	}
	var avgLatency struct {
		Value *float64
	}
	if err := base.Select("AVG(duration_ms) AS value").Scan(&avgLatency).Error; err != nil {
		return AIUsageOverview{}, err
	}
	var scenarios []AIUsageScenarioStat
	if err := base.Select("scenario, COUNT(*) AS count").
		Group("scenario").
		Order("count DESC").
		Limit(5).
		Scan(&scenarios).Error; err != nil {
		return AIUsageOverview{}, err
	}
	var estimatedCost int64
	if err := base.Select("COALESCE(SUM(estimated_cost_cents),0)").Scan(&estimatedCost).Error; err != nil {
		return AIUsageOverview{}, err
	}
	policy := s.loadAIConfigPolicy()
	var usageRows []struct {
		MerchantID uint
		Count      int64
	}
	if err := base.Select("merchant_id, COUNT(*) AS count").
		Group("merchant_id").
		Scan(&usageRows).Error; err != nil {
		return AIUsageOverview{}, err
	}
	nearLimitMerchants := int64(0)
	baseLimit := policy.DailyQuotaPerMerchant
	if baseLimit <= 0 {
		baseLimit = 30
	}
	for _, row := range usageRows {
		if row.Count*100 >= int64(baseLimit*80) {
			nearLimitMerchants++
		}
	}
	failureRate := int64(0)
	if total > 0 {
		failureRate = failed * 100 / total
	}
	latency := int64(0)
	if avgLatency.Value != nil {
		latency = int64(*avgLatency.Value)
	}
	return AIUsageOverview{
		TodayTotal:         total,
		TodaySuccess:       success,
		TodayFailed:        failed,
		TodayFallback:      fallback,
		ActiveMerchants:    activeMerchants,
		AverageLatency:     latency,
		FailureRate:        failureRate,
		NearLimitMerchants: nearLimitMerchants,
		EstimatedCostCents: estimatedCost,
		CostLimitCents:     policy.DailyCostLimitCents,
		CostAlert:          policy.DailyCostLimitCents > 0 && estimatedCost >= policy.DailyCostLimitCents,
		TopScenarios:       scenarios,
		Suggestion:         aiUsageSuggestion(total, failed, fallback, nearLimitMerchants, estimatedCost, policy.DailyCostLimitCents),
	}, nil
}

func (s *AdminService) operationHealthSections() []OperationHealthBlock {
	return []OperationHealthBlock{
		s.transactionHealthBlock(),
		s.paymentRefundHealthBlock(),
		s.settlementHealthBlock(),
		s.merchantOpsHealthBlock(),
		s.productReadinessHealthBlock(),
		s.aiUsageHealthBlock(),
		s.deploymentReadinessHealthBlock(),
	}
}

func (s *AdminService) transactionHealthBlock() OperationHealthBlock {
	pending := s.countOrders("order_type = ? AND status = ?", "store_order", "pending")
	failed := s.countOrders("order_type = ? AND status = ?", "store_order", "failed")
	paymentConfirming := s.countOrders("order_type = ? AND status = ?", "store_order", "payment_confirming")
	received := s.countOrders("order_type = ? AND status = ? AND paid_at IS NOT NULL AND total_amount > 0", "store_order", "received")
	staleAccepted := s.countOrders("order_type = ? AND status = ? AND paid_at IS NOT NULL AND total_amount > 0 AND updated_at < ?", "store_order", "accepted", time.Now().Add(-2*time.Hour))
	status := healthStatus(paymentConfirming+received+staleAccepted, pending+failed)
	return OperationHealthBlock{
		Key:        "transaction",
		Title:      "交易运行风险",
		Status:     status,
		Summary:    fmt.Sprintf("待支付 %d 单，支付失败 %d 单，待确认收款 %d 单，待接单 %d 单，长时间履约中 %d 单。", pending, failed, paymentConfirming, received, staleAccepted),
		Suggestion: "优先处理待确认收款、已支付未接单和长时间未完成订单；支付失败订单只做核对和顾客引导。",
		ActionText: "进入订单异常",
		ActionPath: "/admin/orders?exception=all",
		Metrics: []OperationHealthMetric{
			healthMetric("待支付", pending, "顾客尚未完成付款", warningIfPositive(pending)),
			healthMetric("支付失败", failed, "需要核对支付或引导重试", warningIfPositive(failed)),
			healthMetric("待确认收款", paymentConfirming, "顾客已标记付款，商家需要核对到账", dangerIfPositive(paymentConfirming)),
			healthMetric("待接单", received, "已付款，商家需要处理", dangerIfPositive(received)),
			healthMetric("履约超时", staleAccepted, "已接单超过 2 小时未完成", dangerIfPositive(staleAccepted)),
		},
	}
}

func (s *AdminService) paymentRefundHealthBlock() OperationHealthBlock {
	refundsToday := s.countRefunds("created_at >= ?", beginningOfDay(time.Now()))
	refundsWithoutReason := s.countRefunds("reason = '' OR reason IS NULL")
	refundedOrders := s.countOrders("order_type = ? AND refunded_amount > 0", "store_order")
	status := healthStatus(refundsWithoutReason, refundsToday+refundedOrders)
	return OperationHealthBlock{
		Key:        "payment_refund",
		Title:      "支付退款风险",
		Status:     status,
		Summary:    fmt.Sprintf("今日退款记录 %d 条，累计有退款订单 %d 单，缺少退款原因 %d 条。", refundsToday, refundedOrders, refundsWithoutReason),
		Suggestion: "退款要保留原因和操作记录；真实支付接入后，需要同步核对支付渠道退款结果。",
		ActionText: "查看退款售后",
		ActionPath: "/admin/orders?exception=refund",
		Metrics: []OperationHealthMetric{
			healthMetric("今日退款", refundsToday, "当天产生的退款记录", warningIfPositive(refundsToday)),
			healthMetric("退款订单", refundedOrders, "已有退款金额的订单", warningIfPositive(refundedOrders)),
			healthMetric("缺少原因", refundsWithoutReason, "退款记录原因为空", dangerIfPositive(refundsWithoutReason)),
			healthMetric("支付配置", boolToCount(s.cfg.AlipaySandbox), "仍处于支付宝沙箱会影响真实收款", warningIf(s.cfg.AlipaySandbox)),
		},
	}
}

func (s *AdminService) settlementHealthBlock() OperationHealthBlock {
	pendingSettlements := s.countRows(&model.MerchantSettlement{}, "status = ?", "pending")
	overdueSettlements := s.countRows(&model.MerchantSettlement{}, "status = ? AND created_at < ?", "pending", time.Now().AddDate(0, 0, -7))
	unsettledOrders := s.countOrders("order_type = ? AND settlement_id IS NULL AND paid_at IS NOT NULL AND total_amount > 0 AND status IN ?", "store_order", []string{"received", "accepted", "completed"})
	paymentConfigPending := s.countRows(&model.MerchantPaymentConfig{}, "audit_status = ?", "pending")
	status := healthStatus(overdueSettlements+paymentConfigPending, pendingSettlements+unsettledOrders)
	return OperationHealthBlock{
		Key:        "settlement",
		Title:      "结算风险",
		Status:     status,
		Summary:    fmt.Sprintf("待结算单 %d 个，超过 7 天未处理 %d 个，未入结算订单 %d 单。", pendingSettlements, overdueSettlements, unsettledOrders),
		Suggestion: "优先核对待结算和商家收款配置，避免人工打款遗漏或退款后结算口径不一致。",
		ActionText: "进入商家运营",
		ActionPath: "/admin/merchants?risk=settlement",
		Metrics: []OperationHealthMetric{
			healthMetric("待结算单", pendingSettlements, "平台已生成但未标记打款", warningIfPositive(pendingSettlements)),
			healthMetric("结算超期", overdueSettlements, "超过 7 天未完成", dangerIfPositive(overdueSettlements)),
			healthMetric("未入结算", unsettledOrders, "已支付订单还未纳入结算单", warningIfPositive(unsettledOrders)),
			healthMetric("收款待审", paymentConfigPending, "商家收款配置等待审核", dangerIfPositive(paymentConfigPending)),
		},
	}
}

func (s *AdminService) merchantOpsHealthBlock() OperationHealthBlock {
	suspended := s.countRows(&model.Merchant{}, "status = ?", "suspended")
	pendingMerchants := s.countRows(&model.Merchant{}, "status = ?", "pending")
	openFollowUps := s.countRows(&model.MerchantFollowUp{}, "status = ?", "open")
	expiringSubscriptions := s.countRows(&model.Merchant{}, "subscription_status = ? AND subscription_expire_at BETWEEN ? AND ?", "active", time.Now(), time.Now().AddDate(0, 0, 7))
	status := healthStatus(suspended+openFollowUps, pendingMerchants+expiringSubscriptions)
	return OperationHealthBlock{
		Key:        "merchant_ops",
		Title:      "商家运营风险",
		Status:     status,
		Summary:    fmt.Sprintf("冻结商家 %d 个，待审核商家 %d 个，未处理跟进 %d 条，7 天内到期 %d 个。", suspended, pendingMerchants, openFollowUps, expiringSubscriptions),
		Suggestion: "商家明细仍在商家运营页处理；健康中心只提示优先级和跳转入口。",
		ActionText: "查看商家运营",
		ActionPath: "/admin/merchants",
		Metrics: []OperationHealthMetric{
			healthMetric("冻结商家", suspended, "可能影响门店营业", dangerIfPositive(suspended)),
			healthMetric("待审核", pendingMerchants, "新商家等待平台处理", warningIfPositive(pendingMerchants)),
			healthMetric("未处理跟进", openFollowUps, "平台运营事项未关闭", dangerIfPositive(openFollowUps)),
			healthMetric("订阅将到期", expiringSubscriptions, "7 天内到期商家", warningIfPositive(expiringSubscriptions)),
		},
	}
}

func (s *AdminService) productReadinessHealthBlock() OperationHealthBlock {
	activeStores := s.countRows(&model.Store{}, "status = ? AND is_open = ?", "active", true)
	pausedStores := s.countRows(&model.Store{}, "status <> ? OR is_open = ?", "active", false)
	activeProducts := s.countRows(&model.StoreProduct{}, "status = ?", "active")
	noImageProducts := s.countRows(&model.StoreProduct{}, "status = ? AND (image_url = '' OR image_url IS NULL)", "active")
	status := healthStatus(boolToCount(activeStores == 0 || activeProducts == 0), pausedStores+noImageProducts)
	return OperationHealthBlock{
		Key:        "product_readiness",
		Title:      "顾客下单与商品准备",
		Status:     status,
		Summary:    fmt.Sprintf("营业门店 %d 个，暂停/不可用门店 %d 个，上架商品 %d 个，无图商品 %d 个。", activeStores, pausedStores, activeProducts, noImageProducts),
		Suggestion: "推广前应确认有可营业门店、商品信息完整且上下架状态准确；缺少图片可能影响转化。",
		ActionText: "进入商家商品",
		ActionPath: "/admin/merchants",
		Metrics: []OperationHealthMetric{
			healthMetric("营业门店", activeStores, "顾客可扫码下单的门店", dangerIfZero(activeStores)),
			healthMetric("暂停门店", pausedStores, "暂停接单或非 active 门店", warningIfPositive(pausedStores)),
			healthMetric("上架商品", activeProducts, "顾客端可见商品", dangerIfZero(activeProducts)),
			healthMetric("无图商品", noImageProducts, "影响顾客端转化", warningIfPositive(noImageProducts)),
		},
	}
}

func (s *AdminService) aiUsageHealthBlock() OperationHealthBlock {
	overview, err := s.AIUsageOverview()
	if err != nil {
		return OperationHealthBlock{
			Key:        "ai_usage",
			Title:      "AI 调用与成本风险",
			Status:     "warning",
			Summary:    "AI 调用统计读取失败。",
			Suggestion: "检查 merchant_ai_usage_logs 表结构和迁移脚本是否已执行。",
			ActionText: "查看 AI 配置",
			ActionPath: "/admin/system",
		}
	}
	policy := s.loadAIConfigPolicy()
	status := "pass"
	warningCount := overview.NearLimitMerchants + overview.TodayFailed
	if policy.DailyCostLimitCents > 0 && overview.EstimatedCostCents >= policy.DailyCostLimitCents {
		status = "danger"
	} else if warningCount > 0 || overview.FailureRate >= int64(policy.FailureRateAlertPercent) {
		status = "warning"
	}
	return OperationHealthBlock{
		Key:        "ai_usage",
		Title:      "AI 调用与成本风险",
		Status:     status,
		Summary:    fmt.Sprintf("今日调用 %d 次，失败 %d 次，接近额度商家 %d 个，预估成本 ¥%.2f。", overview.TodayTotal, overview.TodayFailed, overview.NearLimitMerchants, float64(overview.EstimatedCostCents)/100),
		Suggestion: "优先处理失败率、接近额度和成本异常；真实接入 API 后建议按套餐限制高频生成和长文本输出。",
		ActionText: "查看 AI 配置",
		ActionPath: "/admin/system",
		Metrics: []OperationHealthMetric{
			healthMetric("今日调用", overview.TodayTotal, "平台商家端 AI 总调用次数", "pass"),
			healthMetric("调用失败", overview.TodayFailed, "供应商、Key、网络或超时异常", warningIfPositive(overview.TodayFailed)),
			healthMetric("接近额度", overview.NearLimitMerchants, "商家今日用量达到额度 80%", warningIfPositive(overview.NearLimitMerchants)),
			healthMetric("成本分", overview.EstimatedCostCents, "按 token 粗略折算，单位为分", warningIf(policy.DailyCostLimitCents > 0 && overview.EstimatedCostCents >= policy.DailyCostLimitCents)),
		},
	}
}

func (s *AdminService) deploymentReadinessHealthBlock() OperationHealthBlock {
	configWarnings := int64(0)
	if !strings.EqualFold(s.cfg.AppEnv, "production") {
		configWarnings++
	}
	if strings.Contains(strings.ToLower(s.cfg.FrontendURL), "localhost") || strings.Contains(strings.ToLower(s.cfg.AppURL), "localhost") {
		configWarnings++
	}
	if s.cfg.JWTSecret == "replace-with-a-very-strong-secret" || s.cfg.AESSecret == "0123456789abcdef0123456789abcdef" {
		configWarnings++
	}
	migrationFiles := countMigrationFiles()
	backupScriptFiles := boolToCount(fileExists("scripts/backup-mysql.ps1")) + boolToCount(fileExists("scripts/backup-mysql.sh"))
	status := healthStatus(configWarnings, 1)
	return OperationHealthBlock{
		Key:        "deployment",
		Title:      "部署与迁移准备",
		Status:     status,
		Summary:    fmt.Sprintf("生产配置风险 %d 项，迁移 SQL %d 个；系统未记录备份执行与恢复演练证据。", configWarnings, migrationFiles),
		Suggestion: "上线前在部署环境独立确认备份任务、最近成功备份、校验和隔离恢复；当前系统不采集这些记录，仓库脚本文件不构成成功证据。",
		ActionText: "查看配置检查",
		ActionPath: "/admin/system",
		Metrics: []OperationHealthMetric{
			healthMetric("配置风险", configWarnings, "APP_ENV、域名或密钥仍偏开发态", dangerIfPositive(configWarnings)),
			healthMetric("迁移文件", migrationFiles, "sql/migrations 与 migrations 下的升级脚本", "pass"),
			healthMetric("仓库脚本文件", backupScriptFiles, "Windows/Linux 脚本文件数；仅表示代码文件存在，不表示任务已配置或运行", "warning"),
			healthMetric("备份执行证据", 0, "系统未采集成功时间、文件校验或备份位置；不能据此判断部署环境是否已有备份", "warning"),
			healthMetric("恢复演练证据", 0, "系统未采集恢复验证记录；当前无法确认备份可恢复", "warning"),
		},
	}
}

func (s *AdminService) checkAdminPassword() SecurityCheckItem {
	username := strings.TrimSpace(s.cfg.InitialAdminUser)
	if username == "" {
		username = "admin"
	}
	var admin model.AdminUser
	err := s.db.Where("username = ?", username).First(&admin).Error
	if err != nil {
		return securityItem("admin_password", "管理员密码", "warning", fmt.Sprintf("未找到初始化管理员账号 %s。", username), "确认生产环境至少存在一个独立管理员账号，并妥善保管密码。")
	}
	initialPassword := strings.TrimSpace(s.cfg.InitialAdminPass)
	if initialPassword == "" {
		return securityItem("admin_password", "管理员密码", "warning", "未配置初始管理员密码，无法与现有账号密码进行对照。", "确认已有管理员使用独立强密码；新数据库首次创建管理员时须显式配置 INITIAL_ADMIN_PASSWORD。")
	}
	if utils.CheckPassword(admin.PasswordHash, initialPassword) {
		status := "warning"
		if strings.EqualFold(s.cfg.AppEnv, "production") {
			status = "danger"
		}
		return securityItem("admin_password", "初始化管理员密码", status, "管理员密码仍为项目初始化密码。", "本地开发可继续使用；生产上线前请在后台修改为独立强密码，避免初始化密码长期暴露。")
	}
	return securityItem("admin_password", "管理员密码", "pass", "管理员密码已脱离旧默认值和初始化密码。", "继续定期轮换管理员密码，并启用强密码策略。")
}

func (s *AdminService) checkProductionEnv() SecurityCheckItem {
	if strings.EqualFold(s.cfg.AppEnv, "production") {
		return securityItem("app_env", "生产环境标识", "pass", "APP_ENV 已设置为 production。", "保持生产环境与测试环境配置隔离。")
	}
	return securityItem("app_env", "生产环境标识", "warning", "当前 APP_ENV 不是 production。", "正式上线前将 APP_ENV 设置为 production，关闭开发测试能力。")
}

func (s *AdminService) checkSecrets() SecurityCheckItem {
	weakJWT := s.cfg.JWTSecret == "" ||
		s.cfg.JWTSecret == "replace-with-a-very-strong-secret" ||
		s.cfg.JWTSecret == "replace-with-a-long-random-production-secret" ||
		len(s.cfg.JWTSecret) < 32
	weakAES := s.cfg.AESSecret == "" ||
		s.cfg.AESSecret == "0123456789abcdef0123456789abcdef" ||
		s.cfg.AESSecret == "replace-with-32-char-production-key" ||
		len(s.cfg.AESSecret) != 32
	if weakJWT || weakAES {
		return securityItem("secrets", "密钥配置", "danger", "JWT_SECRET 或 AES_SECRET 仍为默认/弱配置。", "生产环境使用随机生成的强密钥，AES_SECRET 必须为 32 字符。")
	}
	return securityItem("secrets", "密钥配置", "pass", "JWT 与 AES 密钥格式符合上线要求。", "不要把生产密钥提交到 GitHub。")
}

func (s *AdminService) checkDatabaseConfig() SecurityCheckItem {
	dsn := strings.ToLower(s.cfg.MySQLDSN)
	if strings.Contains(dsn, "root:") || strings.Contains(dsn, "127.0.0.1") || strings.Contains(dsn, "localhost") {
		return securityItem("database", "数据库配置", "warning", "数据库仍使用本地或 root 连接配置。", "生产环境建议创建独立 MySQL 用户，限制权限并配置备份策略。")
	}
	return securityItem("database", "数据库配置", "pass", "数据库连接看起来已使用非本地生产配置。", "继续确认数据库安全组、备份和最小权限。")
}

func (s *AdminService) checkAlipayConfig() SecurityCheckItem {
	appID := strings.TrimSpace(s.cfg.AlipayAppID)
	privateKey := strings.TrimSpace(s.cfg.AlipayPrivateKey)
	publicKey := strings.TrimSpace(s.cfg.AlipayPublicKey)
	if appID == "" || appID == "2021000000000000" ||
		privateKey == "" || strings.Contains(privateKey, "YOUR_ALIPAY") ||
		publicKey == "" || strings.Contains(publicKey, "YOUR_ALIPAY") {
		return securityItem("alipay", "支付宝配置", "danger", "支付宝 APPID、应用私钥或支付宝公钥未完整配置。", "上线前填写支付宝正式环境配置，并使用公网 HTTPS 回调地址。")
	}
	if s.cfg.AlipaySandbox {
		return securityItem("alipay", "支付宝配置", "warning", "当前仍处于支付宝沙箱模式。", "正式上线前切换到正式应用，并重新验证支付、回调和退款。")
	}
	if !strings.HasPrefix(strings.ToLower(s.cfg.AlipayNotifyURL), "https://") {
		return securityItem("alipay", "支付宝配置", "warning", "支付宝回调地址不是 HTTPS。", "生产环境必须使用公网 HTTPS 回调地址。")
	}
	return securityItem("alipay", "支付宝配置", "pass", "支付宝正式配置看起来完整。", "上线前做一笔小额真实支付和退款验证。")
}

func (s *AdminService) checkAIConfig() SecurityCheckItem {
	if aiConfigured(s.cfg) {
		return securityItem("ai", "AI 模型接入", "warning", "AI 已接入试用并可真实调用；当前免费额度仅供测试演示，正式商用仍待付费额度与经营主体落地。", "在成本中心核对用量、估算成本与预算硬闸；商家端不展示模型、Token 或成本。正式商用前切换付费额度并完成主体、备案与合规告知。")
	}
	return securityItem("ai", "AI 模型接入", "warning", "AI 当前未启用或服务器配置不完整，商家端不会发起真实调用。", "完整配置服务器环境中的 AI_ENABLED、AI_BASE_URL、AI_API_KEY 与 AI_MODEL 后重启，并到成本中心核对调用记录。")
}

func (s *AdminService) checkBackupScripts() SecurityCheckItem {
	return securityItem("backup", "数据库备份证据", "warning", "系统未记录计划任务配置、备份成功时间、文件校验或恢复演练；脚本文件存在不代表已配置、已执行或可恢复。", "在实际部署环境独立核实备份任务、备份产物与隔离恢复；当前系统不读取外部计划任务，也不执行或记录备份/恢复。")
}

func (s *AdminService) checkRateLimit() SecurityCheckItem {
	if s.cfg.RateLimitPerMinute <= 0 {
		return securityItem("rate_limit", "限流中间件", "danger", "RATE_LIMIT_PER_MINUTE 未启用或配置无效。", "生产环境必须开启 API 限流，建议按业务压测后设置。")
	}
	if s.cfg.RateLimitPerMinute > 600 {
		return securityItem("rate_limit", "限流中间件", "warning", "当前限流阈值偏高。", "根据业务量设置更合理的限流阈值。")
	}
	return securityItem("rate_limit", "限流中间件", "pass", "限流中间件已配置。", "继续观察登录、支付、短信验证码等高风险接口。")
}

func (s *AdminService) checkCORS() SecurityCheckItem {
	frontend := strings.ToLower(s.cfg.FrontendURL)
	if frontend == "" || strings.Contains(frontend, "localhost") || strings.Contains(frontend, "127.0.0.1") {
		return securityItem("cors", "跨域配置", "warning", "FRONTEND_URL 仍是本地开发地址。", "生产环境改为正式域名，避免宽泛跨域。")
	}
	if !strings.HasPrefix(frontend, "https://") {
		return securityItem("cors", "跨域配置", "warning", "FRONTEND_URL 不是 HTTPS。", "生产环境建议全站 HTTPS。")
	}
	return securityItem("cors", "跨域配置", "pass", "跨域来源已指向正式 HTTPS 域名。", "保持只允许可信前端域名。")
}

func (s *AdminService) checkBootstrapSafety() SecurityCheckItem {
	if strings.EqualFold(s.cfg.AppEnv, "production") {
		return securityItem("bootstrap_safety", "启动初始化保护", "pass", "生产环境不会自动激活待审核商家，也不会覆盖已修改的管理员密码。", "继续保持商家审核、订阅开通和收款审核由平台端人工确认。")
	}
	return securityItem("bootstrap_safety", "启动初始化保护", "warning", "当前为开发环境，待审核商家会自动激活，便于本地测试。", "正式上线前必须设置 APP_ENV=production，确保商家审核流程不会被绕过。")
}

func (s *AdminService) checkLogging() SecurityCheckItem {
	if strings.EqualFold(s.cfg.AppEnv, "production") {
		return securityItem("logging", "请求日志与审计", "pass", "请求日志和操作审计已在后端注册。", "生产环境建议接入日志文件轮转或云日志服务。")
	}
	return securityItem("logging", "请求日志与审计", "warning", "当前为开发环境日志。", "上线前配置日志留存、错误告警和审计查询。")
}

func (s *AdminService) countRows(modelValue interface{}, query string, args ...interface{}) int64 {
	var count int64
	db := s.db.Model(modelValue)
	if strings.TrimSpace(query) != "" {
		db = db.Where(query, args...)
	}
	_ = db.Count(&count).Error
	return count
}

func (s *AdminService) countOrders(query string, args ...interface{}) int64 {
	return s.countRows(&model.Order{}, query, args...)
}

func (s *AdminService) countRefunds(query string, args ...interface{}) int64 {
	return s.countRows(&model.RefundRecord{}, query, args...)
}

func healthMetric(label string, value int64, hint string, status string) OperationHealthMetric {
	return OperationHealthMetric{Label: label, Value: value, Hint: hint, Status: status}
}

func healthStatus(dangerCount, warningCount int64) string {
	if dangerCount > 0 {
		return "danger"
	}
	if warningCount > 0 {
		return "warning"
	}
	return "pass"
}

func warningIfPositive(value int64) string {
	if value > 0 {
		return "warning"
	}
	return "pass"
}

func dangerIfPositive(value int64) string {
	if value > 0 {
		return "danger"
	}
	return "pass"
}

func warningIf(value bool) string {
	if value {
		return "warning"
	}
	return "pass"
}

func dangerIfZero(value int64) string {
	if value <= 0 {
		return "danger"
	}
	return "pass"
}

func boolToCount(value bool) int64 {
	if value {
		return 1
	}
	return 0
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func beginningOfDay(value time.Time) time.Time {
	return time.Date(value.Year(), value.Month(), value.Day(), 0, 0, 0, 0, value.Location())
}

func countMigrationFiles() int64 {
	var count int64
	for _, dir := range []string{"sql/migrations", "migrations"} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasSuffix(strings.ToLower(entry.Name()), ".sql") {
				count++
			}
		}
	}
	return count
}

func securityItem(key, title, status, description, suggestion string) SecurityCheckItem {
	return SecurityCheckItem{Key: key, Title: title, Status: status, Description: description, Suggestion: suggestion}
}

func aiProviderPresets() []AIProviderPreset {
	return []AIProviderPreset{
		{
			Provider:    "deepseek",
			Name:        "DeepSeek",
			BaseURL:     "https://api.deepseek.com/v1",
			Model:       "deepseek-chat",
			Description: "适合 MVP 和小规模商家试运营，成本相对友好。",
		},
		{
			Provider:    "qwen",
			Name:        "阿里云百炼通义千问",
			BaseURL:     "https://dashscope.aliyuncs.com/compatible-mode/v1",
			Model:       "qwen-plus",
			Description: "适合国内云资源整合和稳定商用。",
		},
		{
			Provider:    "zhipu",
			Name:        "智谱开放平台",
			BaseURL:     "请填写官方 OpenAI-compatible 地址",
			Model:       "请填写官方兼容模型名",
			Description: "作为国内备选供应商，正式接入前以控制台最新地址为准。",
		},
		{
			Provider:    "moonshot",
			Name:        "Moonshot / Kimi",
			BaseURL:     "请填写官方 OpenAI-compatible 地址",
			Model:       "请填写官方兼容模型名",
			Description: "适合长文本营销素材备选，正式接入前确认兼容模式。",
		},
	}
}

func aiEnvExample(_, _, _ string) string {
	return "AI_ENABLED=true\n# AI_BASE_URL / AI_API_KEY / AI_MODEL 只保存在服务器环境"
}

func aiUsageSuggestion(total, failed, fallback, nearLimitMerchants, estimatedCost, costLimit int64) string {
	if total == 0 {
		return "今日暂无 AI 调用记录；真实调用后用量与估算成本会在成本中心同步。"
	}
	if costLimit > 0 && estimatedCost >= costLimit {
		return "今日 AI 预估成本已达到后台设置上限，建议暂停高频生成、降低长文本输出或切换更低成本模型。"
	}
	if nearLimitMerchants > 0 {
		return "今日已有商家接近 AI 调用额度，建议关注是否需要升级套餐或临时调整额度。"
	}
	if failed > 0 {
		return "今日存在 AI 调用失败，建议检查供应商额度、Key、网络和超时设置。"
	}
	if fallback > 0 {
		return "发现旧版本记录的 fallback 标记；这不代表真实模型调用或有效 AI 结果，需与后续真实验证数据分开审阅。"
	}
	return "今日 AI 调用正常，后续建议继续接入套餐额度、缓存和成本预警。"
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func parseFollowUpTime(value string) (time.Time, error) {
	layouts := []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02"}
	for _, layout := range layouts {
		if parsed, err := time.ParseInLocation(layout, value, time.Local); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, errors.New("next follow-up time is invalid")
}

func isValidAdminManagedPhone(phone string) bool {
	if len(phone) != 11 {
		return false
	}
	if !strings.HasPrefix(phone, "1") {
		return false
	}
	for _, char := range phone {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}

func defaultSubscriptionDays(plan string) int {
	switch plan {
	case "trial":
		return 7
	case "month":
		return 30
	case "year":
		return 365
	default:
		return 0
	}
}
