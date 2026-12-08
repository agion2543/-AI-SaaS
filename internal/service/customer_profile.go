package service

import (
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/utils"
)

// Customer-profile materialization (v16).
//
// The old ListCustomerProfiles / ListMerchantCustomerProfiles aggregated the
// orders table on every read (GROUP BY + GROUP_CONCAT, then Go-side filter /
// sort / pagination). The facts now live in customer_profiles and are kept
// current by an O(1) delta at the moment an order becomes a valid trade, so
// reads never scan orders. Only facts are stored — no AITag, no refund
// amounts; buildCustomerInsight still derives the label at read time.
//
// Callers must invoke the upsert exactly on the PaidAt nil -> set transition
// (HandlePaymentCallback normal + duplicate/late branches,
// ConfirmMerchantOrderPayment). The upsert itself is idempotent for the
// latest order (LastOrderID match) but has no per-order ledger, so a second
// call for a non-latest order would double-count; the PaidAt guards at the
// call sites are what make that unreachable. Every helper takes the tx
// handle, never s.db: under the single-connection SQLite test fixtures a
// second handle inside a transaction deadlocks (same reason as
// refundReviewThresholdCentsTx).

// upsertCustomerProfileForPaidOrderTx folds one newly-paid store order into
// its (merchant_id, customer_phone) profile row. Non store orders, empty
// phones, unpaid orders and non-positive amounts are not profile events and
// are silently ignored, matching the old GROUP BY filter
// (order_type='store_order' AND customer_phone<>” AND paid_at IS NOT NULL
// AND total_amount > 0). Amounts are integer fen; refunds never touch the
// totals, exactly as the old gross-amount profiles did.
func upsertCustomerProfileForPaidOrderTx(tx *gorm.DB, order model.Order) error {
	if tx == nil {
		return errors.New("customer profile upsert requires a database handle")
	}
	if order.OrderType != "store_order" || order.MerchantID == nil || order.PaidAt == nil || order.TotalAmount <= 0 {
		return nil
	}
	phone := strings.TrimSpace(order.CustomerPhone)
	if phone == "" {
		return nil
	}
	storeName := customerProfileStoreNameTx(tx, order)

	var profile model.CustomerProfile
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("merchant_id = ? AND customer_phone = ?", *order.MerchantID, phone).
		First(&profile).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		createdAt := order.CreatedAt
		profile = model.CustomerProfile{
			MerchantID:          *order.MerchantID,
			CustomerPhone:       phone,
			LastStoreID:         order.StoreID,
			LastStoreName:       storeName,
			OrderCount:          1,
			TotalAmountCents:    order.TotalAmount,
			DiscountAmountCents: order.DiscountAmount,
			FirstPaidAt:         order.PaidAt,
			LastPaidAt:          order.PaidAt,
			LastOrderAt:         &createdAt,
			LastOrderID:         order.ID,
			LastStatus:          order.Status,
		}
		return tx.Create(&profile).Error
	}
	// The order was already folded in (its id is the recorded latest one):
	// a repeated payment callback for the same order must not count twice.
	if profile.LastOrderID == order.ID {
		return nil
	}
	profile.OrderCount++
	profile.TotalAmountCents += order.TotalAmount
	profile.DiscountAmountCents += order.DiscountAmount
	if profile.FirstPaidAt == nil || order.PaidAt.Before(*profile.FirstPaidAt) {
		profile.FirstPaidAt = order.PaidAt
	}
	if profile.LastPaidAt == nil || order.PaidAt.After(*profile.LastPaidAt) {
		profile.LastPaidAt = order.PaidAt
	}
	// last_* follows the latest order by (created_at, id): an older order
	// paying late still counts toward the totals, but must not move the
	// latest-order facts backwards.
	if customerProfileOrderIsLater(order, profile) {
		createdAt := order.CreatedAt
		profile.LastOrderAt = &createdAt
		profile.LastOrderID = order.ID
		profile.LastStatus = order.Status
		profile.LastStoreID = order.StoreID
		profile.LastStoreName = storeName
	}
	return tx.Save(&profile).Error
}

// updateCustomerProfileLastStatusTx refreshes last_status after a merchant
// accepts / completes / closes an order, but only when that order is the
// customer's latest one (LastOrderID match). A status change on an older
// order must not rewrite what the latest order says about the customer.
func updateCustomerProfileLastStatusTx(tx *gorm.DB, order model.Order) error {
	if tx == nil {
		return errors.New("customer profile status update requires a database handle")
	}
	if order.OrderType != "store_order" || order.MerchantID == nil {
		return nil
	}
	phone := strings.TrimSpace(order.CustomerPhone)
	if phone == "" {
		return nil
	}
	var profile model.CustomerProfile
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("merchant_id = ? AND customer_phone = ?", *order.MerchantID, phone).
		First(&profile).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if profile.LastOrderID != order.ID || profile.LastStatus == order.Status {
		return nil
	}
	profile.LastStatus = order.Status
	return tx.Save(&profile).Error
}

func customerProfileOrderIsLater(order model.Order, profile model.CustomerProfile) bool {
	if profile.LastOrderAt == nil {
		return true
	}
	if order.CreatedAt.After(*profile.LastOrderAt) {
		return true
	}
	return order.CreatedAt.Equal(*profile.LastOrderAt) && order.ID > profile.LastOrderID
}

func customerProfileStoreNameTx(tx *gorm.DB, order model.Order) string {
	if order.Store != nil && order.Store.Name != "" {
		if order.StoreID == nil || order.Store.ID == *order.StoreID {
			return order.Store.Name
		}
	}
	if order.StoreID == nil {
		return ""
	}
	var store model.Store
	if err := tx.Select("id", "name").First(&store, *order.StoreID).Error; err != nil {
		return ""
	}
	return store.Name
}

// --- read side ---

// customerProfileListRow is one materialized profile row joined with its
// merchant name, in the same shape CustomerProfileRow carries to callers.
type customerProfileListRow struct {
	CustomerPhone  string     `gorm:"column:customer_phone"`
	MerchantID     uint       `gorm:"column:merchant_id"`
	MerchantName   string     `gorm:"column:merchant_name"`
	StoreID        uint       `gorm:"column:store_id"`
	StoreName      string     `gorm:"column:store_name"`
	OrderCount     int64      `gorm:"column:order_count"`
	TotalAmount    int64      `gorm:"column:total_amount"`
	DiscountAmount int64      `gorm:"column:discount_amount"`
	LastOrderAt    time.Time  `gorm:"column:last_order_at"`
	LastPaidAt     *time.Time `gorm:"column:last_paid_at"`
	LastStatus     string     `gorm:"column:last_status"`
}

// customerProfileBaseQuery builds the keyword-filtered profile query.
// searchPhone must be true only for callers authorized to see full
// customer phones (admin contact-view, or a merchant searching its own
// customers); otherwise keyword matches merchant/store names only, so
// masked rows cannot be used as a phone-substring oracle. LIKE
// wildcards in the keyword are escaped and matched literally.
func customerProfileBaseQuery(db *gorm.DB, keyword string, searchPhone bool) *gorm.DB {
	query := db.Table("customer_profiles").
		Joins("LEFT JOIN merchants ON merchants.id = customer_profiles.merchant_id")
	if keyword = strings.TrimSpace(keyword); keyword != "" {
		escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(keyword)
		like := "%" + escaped + "%"
		if searchPhone {
			query = query.Where("customer_profiles.customer_phone LIKE ? ESCAPE '\\' OR merchants.name LIKE ? ESCAPE '\\' OR customer_profiles.last_store_name LIKE ? ESCAPE '\\'", like, like, like)
		} else {
			query = query.Where("merchants.name LIKE ? ESCAPE '\\' OR customer_profiles.last_store_name LIKE ? ESCAPE '\\'", like, like)
		}
	}
	return query
}

func customerProfileListSelect(query *gorm.DB) *gorm.DB {
	// No GROUP BY: the merchants join is 1:1 on the primary key, so each
	// profile row joins at most one merchant name.
	return query.Select(`customer_profiles.customer_phone AS customer_phone,
		customer_profiles.merchant_id AS merchant_id,
		COALESCE(merchants.name, '') AS merchant_name,
		COALESCE(customer_profiles.last_store_id, 0) AS store_id,
		customer_profiles.last_store_name AS store_name,
		customer_profiles.order_count AS order_count,
		customer_profiles.total_amount_cents AS total_amount,
		customer_profiles.discount_amount_cents AS discount_amount,
		customer_profiles.last_order_at AS last_order_at,
		customer_profiles.last_paid_at AS last_paid_at,
		customer_profiles.last_status AS last_status`)
}

// customerProfileSortClause maps the caller-facing sort key to the
// materialized columns. Unknown keys fall back to last_order_at, as the old
// Go sort did. The trailing keys keep the order deterministic when the
// primary key ties. Sorting (or tie-breaking) by customer_phone is only
// allowed when sortByPhone is true (full-contact authorized caller, or a
// merchant listing its own customers); otherwise ordering masked rows by
// the full phone would leak it, so the phone key falls back to
// last_order_at and ties break on the row id.
func customerProfileSortClause(sortBy, sortOrder string, sortByPhone bool) string {
	column := "customer_profiles.last_order_at"
	switch strings.TrimSpace(sortBy) {
	case "order_count":
		column = "customer_profiles.order_count"
	case "total_amount":
		column = "customer_profiles.total_amount_cents"
	case "discount_amount":
		column = "customer_profiles.discount_amount_cents"
	case "customer_phone":
		if sortByPhone {
			column = "customer_profiles.customer_phone"
		}
	}
	direction := "DESC"
	if strings.ToLower(strings.TrimSpace(sortOrder)) == "asc" {
		direction = "ASC"
	}
	if strings.TrimSpace(sortBy) == "customer_phone" && !sortByPhone {
		// Unauthorized phone sort is ignored entirely (default order),
		// including its direction.
		direction = "DESC"
	}
	tieBreaker := "customer_profiles.id ASC"
	if sortByPhone {
		tieBreaker = "customer_profiles.customer_phone ASC"
	}
	if column == "customer_profiles.last_order_at" {
		return column + " " + direction + ", " + tieBreaker
	}
	// The old Go sort broke primary-key ties with last_order_at in the
	// same direction as the primary key; keep that so paginated results
	// match the legacy order row for row.
	return column + " " + direction + ", customer_profiles.last_order_at " + direction + ", " + tieBreaker
}

func customerProfileRowFromListRow(row customerProfileListRow) CustomerProfileRow {
	out := CustomerProfileRow{
		CustomerPhone:  row.CustomerPhone,
		MerchantID:     row.MerchantID,
		MerchantName:   row.MerchantName,
		StoreID:        row.StoreID,
		StoreName:      row.StoreName,
		OrderCount:     row.OrderCount,
		TotalAmount:    row.TotalAmount,
		DiscountAmount: row.DiscountAmount,
		LastOrderAt:    row.LastOrderAt,
		LastPaidAt:     row.LastPaidAt,
		LastStatus:     row.LastStatus,
	}
	out.AITag, out.AISuggestion = buildCustomerInsight(out)
	return out
}

func customerProfileRowsFromListRows(scanned []customerProfileListRow) []CustomerProfileRow {
	rows := make([]CustomerProfileRow, 0, len(scanned))
	for _, item := range scanned {
		rows = append(rows, customerProfileRowFromListRow(item))
	}
	return rows
}

// --- dormant tiers (shared with OpsDormantCustomers) ---
//
// 沉睡分层口径与经营看板完全一致：基准是 last_paid_at（最后一次有效交易
// 的付款时间），按北京时间自然日计天数；轻度 31–60 天、中度 61–90 天、
// 重度 91 天以上，30 天以内不算沉睡。沉睡优先于新客/常客：新客
// （order_count==1）与常客（order_count>=2）的划分只在 dormant_tier==""
// 时成立，由调用方按 order_count 区分，本函数只返回沉睡档。
// buildCustomerInsight 的 ai_tag 沉睡标签用同一口径（last_paid_at、
// 北京时间自然日、31 天起），与 dormant_tier 结论一致。
func dormantTierForDays(days int) string {
	switch {
	case days >= 91:
		return "deep"
	case days >= 61:
		return "medium"
	case days >= 31:
		return "light"
	default:
		return ""
	}
}

// dormantDaysSince counts whole Beijing calendar days between the date of
// lastPaid (in Beijing) and today (Beijing): days = 今天(北京 00:00) −
// last_paid_at 落在北京的日期，与 OpsDormantCustomers 逐行一致。
func dormantDaysSince(lastPaid, now time.Time) int {
	nowBeijing := now.In(beijingTimeZone)
	today := time.Date(nowBeijing.Year(), nowBeijing.Month(), nowBeijing.Day(), 0, 0, 0, 0, beijingTimeZone)
	paid := lastPaid.In(beijingTimeZone)
	lastDate := time.Date(paid.Year(), paid.Month(), paid.Day(), 0, 0, 0, 0, beijingTimeZone)
	return int(today.Sub(lastDate).Hours() / 24)
}

// dormantTierForPaidAt derives the dormant tier from last_paid_at. A nil
// last_paid_at cannot occur for a materialized profile (a row only exists
// after a valid paid trade); if one shows up it is treated as not dormant
// rather than silently filed under a tier.
func dormantTierForPaidAt(lastPaidAt *time.Time, now time.Time) string {
	if lastPaidAt == nil {
		return ""
	}
	return dormantTierForDays(dormantDaysSince(*lastPaidAt, now))
}

// dormantTierPaidAtRange returns the [from, before) last_paid_at window
// for a dormant tier, equivalent to dormantTierForDays(dormantDaysSince)
// with Beijing calendar days: days>=31 means the Beijing paid date is at
// most today-31, i.e. last_paid_at < today-30 (Beijing midnight). Either
// bound may be nil for an open side. "active" is handled separately
// because a nil last_paid_at also counts as active.
func dormantTierPaidAtRange(tier string, now time.Time) (from, before *time.Time, ok bool) {
	nowBeijing := now.In(beijingTimeZone)
	today := time.Date(nowBeijing.Year(), nowBeijing.Month(), nowBeijing.Day(), 0, 0, 0, 0, beijingTimeZone)
	at := func(daysAgo int) *time.Time {
		t := today.AddDate(0, 0, -daysAgo)
		return &t
	}
	switch tier {
	case "light": // 31-60 days
		return at(60), at(30), true
	case "medium": // 61-90 days
		return at(90), at(60), true
	case "deep": // 91+ days
		return nil, at(90), true
	case "active": // <=30 days (nil last_paid_at handled by caller)
		return at(30), nil, true
	}
	return nil, nil, false
}

// applyDormantTierFilter pushes a dormant-tier filter into SQL on
// customer_profiles.last_paid_at so list queries paginate in the
// database instead of fetching every profile row. Unknown tiers leave
// the query unchanged.
func applyDormantTierFilter(query *gorm.DB, tier string, now time.Time) *gorm.DB {
	from, before, ok := dormantTierPaidAtRange(tier, now)
	if !ok {
		return query
	}
	if tier == "active" {
		return query.Where("(customer_profiles.last_paid_at IS NULL OR customer_profiles.last_paid_at >= ?)", *from)
	}
	if from != nil {
		query = query.Where("customer_profiles.last_paid_at >= ?", *from)
	}
	if before != nil {
		query = query.Where("customer_profiles.last_paid_at < ?", *before)
	}
	return query
}

// MerchantCustomerProfileFilter is the merchant-side customer list filter.
// DormantTier is "" (no filter) or light/medium/deep/active; any other
// value is treated as no filter. "active" means not dormant: last_paid_at
// within 30 days (today included), i.e. the row belongs to no dormant tier
// (dormant_tier == ""); a nil last_paid_at counts as active too, matching
// dormantTierForPaidAt. StoreID matches only the customer's latest order
// store (last_store_id); 0 means no filter.
type MerchantCustomerProfileFilter struct {
	Keyword     string
	DormantTier string
	StoreID     uint
	SortBy      string
	SortOrder   string
}

// ListMerchantCustomers returns one merchant's own customer profiles,
// paginated, with masked phones. merchantID always comes from the login
// context (the handler passes it); there is no client-supplied merchant
// parameter. Amounts are integer fen; no export, no cross-merchant totals.
// Note: there is no customer name anywhere in the data — store orders and
// customer_profiles carry only customer_phone (orders have no name field;
// User.DisplayName belongs to platform membership buyers, not store
// customers) — so keyword search matches phone / merchant name / latest
// store name only, and the row carries no name field.
func (s *MerchantService) ListMerchantCustomers(merchantID uint, page, pageSize int, filter MerchantCustomerProfileFilter) ([]CustomerProfileRow, int64, error) {
	if s == nil || s.db == nil {
		return nil, 0, errors.New("经营数据暂不可用")
	}
	if merchantID == 0 {
		return nil, 0, errors.New("merchant id is required")
	}
	if err := requireNotBasicFreeMerchant(s.db, merchantID); err != nil {
		return nil, 0, err
	}
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 10
	}
	dormantFilter := strings.TrimSpace(filter.DormantTier)
	// "active" means not dormant: last_paid_at within 30 days (today
	// included) or nil, matching dormantTierForPaidAt.
	hasDormantFilter := dormantFilter == "light" || dormantFilter == "medium" || dormantFilter == "deep" || dormantFilter == "active"
	now := time.Now()
	baseQuery := func() *gorm.DB {
		// A merchant searching its own customers by phone fragment is the
		// established product behaviour; the admin oracle restriction is
		// applied in ListCustomerProfiles via IncludeContact.
		query := customerProfileBaseQuery(s.db, filter.Keyword, true).
			Where("customer_profiles.merchant_id = ?", merchantID)
		if filter.StoreID > 0 {
			query = query.Where("customer_profiles.last_store_id = ?", filter.StoreID)
		}
		if hasDormantFilter {
			query = applyDormantTierFilter(query, dormantFilter, now)
		}
		return query
	}
	sortClause := customerProfileSortClause(filter.SortBy, filter.SortOrder, true)

	// Every returned row carries its dormant tier (derived from
	// last_paid_at) and a masked phone; there is no full-number branch.
	toMerchantRows := func(scanned []customerProfileListRow) []CustomerProfileRow {
		rows := customerProfileRowsFromListRows(scanned)
		for i := range rows {
			rows[i].DormantTier = dormantTierForPaidAt(rows[i].LastPaidAt, now)
			rows[i].CustomerPhone = utils.MaskPhone(rows[i].CustomerPhone)
		}
		return rows
	}

	// dormant_tier is derived from last_paid_at, but the tier boundaries
	// are Beijing-calendar-day ranges, so the filter is pushed into SQL
	// (applyDormantTierFilter) and count + pagination stay in the
	// database; rows still carry the derived tier for display.
	var total int64
	if err := baseQuery().Model(&model.CustomerProfile{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var scanned []customerProfileListRow
	if err := customerProfileListSelect(baseQuery()).
		Order(sortClause).Offset((page - 1) * pageSize).Limit(pageSize).Scan(&scanned).Error; err != nil {
		return nil, 0, err
	}
	return toMerchantRows(scanned), total, nil
}

// --- rebuild (reconciliation / backfill for tests and later ops) ---

// RebuildCustomerProfiles recomputes the materialized profiles from the
// orders table, for one merchant (merchantID > 0) or all merchants (0), and
// overwrites whatever is stored. It is the service-side twin of the v16
// migration backfill, used by tests and later reconciliation. It
// deliberately avoids GROUP_CONCAT (MySQL-only): the per-group aggregates
// are a plain GROUP BY over integers, and the latest / earliest / last-paid
// facts come from plain ordered row lookups, so it runs on SQLite as well as
// MySQL. Returns the number of profiles rebuilt.
func (s *AdminService) RebuildCustomerProfiles(merchantID uint) (int64, error) {
	return rebuildCustomerProfiles(s.db, merchantID)
}

func rebuildCustomerProfiles(db *gorm.DB, merchantID uint) (int64, error) {
	var rebuilt int64
	err := db.Transaction(func(tx *gorm.DB) error {
		type profileAgg struct {
			MerchantID     uint   `gorm:"column:merchant_id"`
			Phone          string `gorm:"column:phone"`
			OrderCount     int64  `gorm:"column:order_count"`
			TotalAmount    int64  `gorm:"column:total_amount"`
			DiscountAmount int64  `gorm:"column:discount_amount"`
		}
		var aggs []profileAgg
		aggQuery := tx.Table("orders").
			Select(`merchant_id,
				customer_phone AS phone,
				COUNT(*) AS order_count,
				COALESCE(SUM(total_amount),0) AS total_amount,
				COALESCE(SUM(discount_amount),0) AS discount_amount`).
			Where("order_type = ? AND customer_phone <> '' AND merchant_id IS NOT NULL", "store_order").
			Where(ValidTradeAmountConditionFor("orders")).
			Group("merchant_id, customer_phone")
		if merchantID > 0 {
			aggQuery = aggQuery.Where("merchant_id = ?", merchantID)
		}
		if err := aggQuery.Scan(&aggs).Error; err != nil {
			return err
		}

		deleteQuery := tx.Session(&gorm.Session{AllowGlobalUpdate: true})
		if merchantID > 0 {
			deleteQuery = tx.Where("merchant_id = ?", merchantID)
		}
		if err := deleteQuery.Delete(&model.CustomerProfile{}).Error; err != nil {
			return err
		}

		for _, agg := range aggs {
			paidScope := tx.Where("merchant_id = ? AND customer_phone = ? AND order_type = ?", agg.MerchantID, agg.Phone, "store_order").
				Where(ValidTradeAmountCondition)
			var latest model.Order
			if err := paidScope.Session(&gorm.Session{}).Preload("Store").Order("created_at DESC, id DESC").First(&latest).Error; err != nil {
				return err
			}
			var earliestPaid model.Order
			if err := paidScope.Session(&gorm.Session{}).Order("paid_at ASC, id ASC").First(&earliestPaid).Error; err != nil {
				return err
			}
			var lastPaid model.Order
			if err := paidScope.Session(&gorm.Session{}).Order("paid_at DESC, id DESC").First(&lastPaid).Error; err != nil {
				return err
			}
			createdAt := latest.CreatedAt
			profile := model.CustomerProfile{
				MerchantID:          agg.MerchantID,
				CustomerPhone:       agg.Phone,
				LastStoreID:         latest.StoreID,
				LastStoreName:       customerProfileStoreNameTx(tx, latest),
				OrderCount:          agg.OrderCount,
				TotalAmountCents:    agg.TotalAmount,
				DiscountAmountCents: agg.DiscountAmount,
				FirstPaidAt:         earliestPaid.PaidAt,
				LastPaidAt:          lastPaid.PaidAt,
				LastOrderAt:         &createdAt,
				LastOrderID:         latest.ID,
				LastStatus:          latest.Status,
			}
			if err := tx.Create(&profile).Error; err != nil {
				return err
			}
			rebuilt++
		}
		return nil
	})
	return rebuilt, err
}
