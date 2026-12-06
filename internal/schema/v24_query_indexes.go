package schema

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	QueryIndexesV24Version  = "schema-v24-query-indexes-20261206"
	QueryIndexesV24Checksum = "955ac6fd4b902850ea31bd81c35124b9ebdcbd13f44373f6fcc1ebd76439bc69"
)

// queryIndexesV24NewIndexes lists the composite indexes v24 adds to
// existing tables, so the stored v23 fingerprint can be re-verified by
// excluding exactly these indexes.
var queryIndexesV24NewIndexes = []schemaIndex{
	{table: "audit_logs", name: "idx_audit_logs_created_id"},
	{table: "audit_logs", name: "idx_audit_logs_merchant_created_id"},
	{table: "audit_logs", name: "idx_audit_logs_action_created_id"},
	{table: "audit_logs", name: "idx_audit_logs_review_created_id"},
	{table: "orders", name: "idx_orders_merchant_type_status_id"},
	{table: "orders", name: "idx_orders_merchant_type_paid"},
	{table: "referral_coupons", name: "idx_referral_coupons_merchant_status_id"},
	{table: "referral_coupons", name: "idx_referral_coupons_store_phone_status"},
	{table: "customer_profiles", name: "idx_customer_profiles_merchant_last_paid"},
	{table: "payment_records", name: "idx_payment_records_order_status"},
}

// queryIndexesV24Statements adds composite indexes for the high-frequency
// list queries: audit log time-range paging (created_at desc, id desc,
// optionally filtered by merchant/action/review status), merchant order
// list and paid-at turnover aggregation, merchant coupon list and
// customer coupon lookup, dormant-customer tier ranges, and payment
// record lookup by order and status. No tables or columns change.
var queryIndexesV24Statements = []string{
	"ALTER TABLE `audit_logs` ADD INDEX `idx_audit_logs_created_id` (`created_at`, `id`)",
	"ALTER TABLE `audit_logs` ADD INDEX `idx_audit_logs_merchant_created_id` (`merchant_id`, `created_at`, `id`)",
	"ALTER TABLE `audit_logs` ADD INDEX `idx_audit_logs_action_created_id` (`action`, `created_at`, `id`)",
	"ALTER TABLE `audit_logs` ADD INDEX `idx_audit_logs_review_created_id` (`review_status`, `created_at`, `id`)",
	"ALTER TABLE `orders` ADD INDEX `idx_orders_merchant_type_status_id` (`merchant_id`, `order_type`, `status`, `id`)",
	"ALTER TABLE `orders` ADD INDEX `idx_orders_merchant_type_paid` (`merchant_id`, `order_type`, `paid_at`)",
	"ALTER TABLE `referral_coupons` ADD INDEX `idx_referral_coupons_merchant_status_id` (`merchant_id`, `status`, `id`)",
	"ALTER TABLE `referral_coupons` ADD INDEX `idx_referral_coupons_store_phone_status` (`store_id`, `owner_phone`, `status`)",
	"ALTER TABLE `customer_profiles` ADD INDEX `idx_customer_profiles_merchant_last_paid` (`merchant_id`, `last_paid_at`)",
	"ALTER TABLE `payment_records` ADD INDEX `idx_payment_records_order_status` (`order_id`, `status`)",
}

func validateQueryIndexesV24Definition() error {
	material := append([]string{QueryIndexesV24Version}, queryIndexesV24Statements...)
	sum := sha256.Sum256([]byte(strings.Join(material, "\n")))
	if got := fmt.Sprintf("%x", sum); got != QueryIndexesV24Checksum {
		return fmt.Errorf("query indexes v24 checksum mismatch: definition %s, expected %s", got, QueryIndexesV24Checksum)
	}
	if len(queryIndexesV24Statements) != len(queryIndexesV24NewIndexes) {
		return fmt.Errorf("query indexes v24 statement/index inventory mismatch: %d statements, %d indexes", len(queryIndexesV24Statements), len(queryIndexesV24NewIndexes))
	}
	return nil
}

// ApplyQueryIndexesV24 adds composite query indexes on an exact managed
// v23 schema. It creates no tables or columns.
func ApplyQueryIndexesV24(ctx context.Context, db *sql.DB) (Result, error) {
	base, v2, v3, v4, v5, v6, v7, v8, v9, err := loadV23Deps()
	if err != nil {
		return "", err
	}
	if err := validateQueryIndexesV24Definition(); err != nil {
		return "", err
	}
	if db == nil {
		return "", errors.New("database handle is required")
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return "", fmt.Errorf("get dedicated database connection: %w", err)
	}
	defer conn.Close()
	var databaseName sql.NullString
	if err := conn.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&databaseName); err != nil {
		return "", fmt.Errorf("read selected database: %w", err)
	}
	if !databaseName.Valid || strings.TrimSpace(databaseName.String) == "" {
		return "", errors.New("MYSQL_DSN must select an existing target database")
	}
	lockName := advisoryLockName(databaseName.String)
	var lockResult sql.NullInt64
	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK(?, 0)", lockName).Scan(&lockResult); err != nil {
		return "", fmt.Errorf("acquire schema migration lock: %w", err)
	}
	if !lockResult.Valid || lockResult.Int64 != 1 {
		return "", fmt.Errorf("another schema migration holds the lock for database %q", databaseName.String)
	}
	defer func() {
		releaseCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, _ = conn.ExecContext(releaseCtx, "SELECT RELEASE_LOCK(?)", lockName)
	}()
	objects, err := inspectObjects(ctx, conn)
	if err != nil {
		return "", err
	}
	if err := verifyManagedSchemaV23(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err == nil {
		if err := applyQueryIndexesV24(ctx, conn, base, v2, v7, v8, v9); err != nil {
			return "", err
		}
		return ResultApplied, nil
	}
	if err := verifyManagedSchemaV24(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err != nil {
		return "", fmt.Errorf("refusing non-exact managed schema for v24 query indexes migration: %w", err)
	}
	return ResultAlready, nil
}

func applyQueryIndexesV24(ctx context.Context, conn *sql.Conn, base baselineDefinition, v2 incrementalMigrationDefinition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if _, err := conn.ExecContext(ctx, `INSERT INTO `+ledgerTable+` (version, checksum, state) VALUES (?, ?, 'applying')`, QueryIndexesV24Version, QueryIndexesV24Checksum); err != nil {
		return fmt.Errorf("record v24 query indexes migration start: %w", err)
	}
	for i, statement := range queryIndexesV24Statements {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("apply v24 query indexes change %d (v24 ledger remains incomplete): %w", i+1, err)
		}
	}
	if err := verifyQueryIndexesV24(ctx, conn); err != nil {
		return fmt.Errorf("verify v24 query indexes (v24 ledger remains incomplete): %w", err)
	}
	objects, err := inspectObjects(ctx, conn)
	if err != nil {
		return err
	}
	if err := verifyObjectInventoryV23(objects, base, v2, v7, v8, v9); err != nil {
		return fmt.Errorf("post-apply v24 inventory verification failed (v24 ledger remains incomplete): %w", err)
	}
	v23Fingerprint, err := schemaFingerprintExcludingIndexes(ctx, conn, queryIndexesV24NewIndexes)
	if err != nil {
		return fmt.Errorf("compute immutable v23 schema fingerprint during v24 migration: %w", err)
	}
	var storedV23 string
	if err := conn.QueryRowContext(ctx, "SELECT schema_fingerprint FROM "+ledgerTable+" WHERE version=? AND checksum=? AND state='applied'", AnalyticsDedupeV23Version, AnalyticsDedupeV23Checksum).Scan(&storedV23); err != nil {
		return fmt.Errorf("read immutable v23 schema fingerprint during v24 migration: %w", err)
	}
	if storedV23 != v23Fingerprint {
		return fmt.Errorf("refusing v23 schema drift during v24 migration: stored %s, actual %s", storedV23, v23Fingerprint)
	}
	fingerprint, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("compute v24 installed schema fingerprint: %w", err)
	}
	result, err := conn.ExecContext(ctx, `UPDATE `+ledgerTable+` SET state='applied', schema_fingerprint=?, applied_at=CURRENT_TIMESTAMP WHERE version=? AND checksum=? AND state='applying'`, fingerprint, QueryIndexesV24Version, QueryIndexesV24Checksum)
	if err != nil {
		return fmt.Errorf("complete v24 schema version ledger: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("verify v24 schema version ledger update: %w", err)
	}
	if rows != 1 {
		return errors.New("v24 schema version ledger did not transition exactly once; it remains incomplete")
	}
	return nil
}

func verifyManagedSchemaV24(ctx context.Context, conn *sql.Conn, objects schemaObjects, base baselineDefinition, v2 incrementalMigrationDefinition, v3 adminAuthV3Definition, v4 otpSafetyV4Definition, v5 emailOTPSafetyV5Definition, v6 wholesaleRetailV6Definition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if err := verifyAnalyticsDedupeV23Table(ctx, conn); err != nil {
		return err
	}
	if err := verifyQueryIndexesV24(ctx, conn); err != nil {
		return err
	}
	if err := verifyObjectInventoryV23(objects, base, v2, v7, v8, v9); err != nil {
		return err
	}
	rows, err := conn.QueryContext(ctx, "SELECT version, checksum, state, schema_fingerprint FROM "+ledgerTable+" ORDER BY version")
	if err != nil {
		return fmt.Errorf("read v24 schema version ledger: %w", err)
	}
	type ledgerEntry struct {
		version, checksum, state string
		fingerprint              sql.NullString
	}
	entries := make([]ledgerEntry, 0, 24)
	for rows.Next() {
		var entry ledgerEntry
		if err := rows.Scan(&entry.version, &entry.checksum, &entry.state, &entry.fingerprint); err != nil {
			rows.Close()
			return err
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if len(entries) != 24 {
		return fmt.Errorf("refusing v24 ledger with %d rows; expected exactly immutable v1-v24 rows", len(entries))
	}
	expected := []struct{ version, checksum string }{
		{BaselineVersion, base.checksum}, {v2.version, v2.checksum}, {v3.version, v3.checksum}, {v4.version, v4.checksum},
		{v5.version, v5.checksum}, {v6.version, v6.checksum}, {v7.version, v7.checksum}, {v8.version, v8.checksum},
		{v9.version, v9.checksum}, {TableLabelsV10Version, TableLabelsV10Checksum}, {OrderItemsV11Version, OrderItemsV11Checksum},
		{AICostControlV12Version, AICostControlV12Checksum},
		{AnnouncementsMaintenanceV13Version, AnnouncementsMaintenanceV13Checksum},
		{PlatformFinanceV14Version, PlatformFinanceV14Checksum},
		{RefundReviewV15Version, RefundReviewV15Checksum},
		{CustomerProfilesV16Version, CustomerProfilesV16Checksum},
		{MerchantOnboardingV17Version, MerchantOnboardingV17Checksum},
		{SupportTicketsV18Version, SupportTicketsV18Checksum},
		{TableBoardStatesV19Version, TableBoardStatesV19Checksum},
		{TableAddDishesV20Version, TableAddDishesV20Checksum},
		{LoginLockV21Version, LoginLockV21Checksum},
		{CouponLockChannelV22Version, CouponLockChannelV22Checksum},
		{AnalyticsDedupeV23Version, AnalyticsDedupeV23Checksum},
		{QueryIndexesV24Version, QueryIndexesV24Checksum},
	}
	byVersion := make(map[string]ledgerEntry, len(entries))
	for _, entry := range entries {
		byVersion[entry.version] = entry
	}
	for _, want := range expected {
		entry, ok := byVersion[want.version]
		if !ok || entry.checksum != want.checksum || entry.state != "applied" || !entry.fingerprint.Valid || entry.fingerprint.String == "" {
			return fmt.Errorf("refusing missing, altered, or incomplete %s ledger entry", want.version)
		}
	}
	v23Actual, err := schemaFingerprintExcludingIndexes(ctx, conn, queryIndexesV24NewIndexes)
	if err != nil {
		return fmt.Errorf("verify v23 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[AnalyticsDedupeV23Version].fingerprint.String; stored != v23Actual {
		return fmt.Errorf("refusing v23 schema drift: stored fingerprint %s, actual %s", stored, v23Actual)
	}
	actual, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("verify v24 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[QueryIndexesV24Version].fingerprint.String; stored != actual {
		return fmt.Errorf("refusing v24 schema drift: stored fingerprint %s, actual %s", stored, actual)
	}
	_ = v6
	return nil
}

func verifyQueryIndexesV24(ctx context.Context, conn *sql.Conn) error {
	want := map[string]string{
		"audit_logs.idx_audit_logs_created_id":                       "created_at,id",
		"audit_logs.idx_audit_logs_merchant_created_id":              "merchant_id,created_at,id",
		"audit_logs.idx_audit_logs_action_created_id":                "action,created_at,id",
		"audit_logs.idx_audit_logs_review_created_id":                "review_status,created_at,id",
		"orders.idx_orders_merchant_type_status_id":                  "merchant_id,order_type,status,id",
		"orders.idx_orders_merchant_type_paid":                       "merchant_id,order_type,paid_at",
		"referral_coupons.idx_referral_coupons_merchant_status_id":   "merchant_id,status,id",
		"referral_coupons.idx_referral_coupons_store_phone_status":   "store_id,owner_phone,status",
		"customer_profiles.idx_customer_profiles_merchant_last_paid": "merchant_id,last_paid_at",
		"payment_records.idx_payment_records_order_status":           "order_id,status",
	}
	rows, err := conn.QueryContext(ctx, `SELECT TABLE_NAME, INDEX_NAME, GROUP_CONCAT(COLUMN_NAME ORDER BY SEQ_IN_INDEX), MAX(NON_UNIQUE)
		FROM information_schema.STATISTICS
		WHERE TABLE_SCHEMA=DATABASE() AND INDEX_NAME IN (
			'idx_audit_logs_created_id','idx_audit_logs_merchant_created_id','idx_audit_logs_action_created_id','idx_audit_logs_review_created_id',
			'idx_orders_merchant_type_status_id','idx_orders_merchant_type_paid',
			'idx_referral_coupons_merchant_status_id','idx_referral_coupons_store_phone_status',
			'idx_customer_profiles_merchant_last_paid','idx_payment_records_order_status')
		GROUP BY TABLE_NAME, INDEX_NAME`)
	if err != nil {
		return fmt.Errorf("inspect v24 query indexes: %w", err)
	}
	defer rows.Close()
	found := 0
	for rows.Next() {
		var table, name, columns string
		var nonUnique int
		if err := rows.Scan(&table, &name, &columns, &nonUnique); err != nil {
			return err
		}
		expected, ok := want[table+"."+name]
		if !ok || columns != expected || nonUnique != 1 {
			return fmt.Errorf("v24 index %s.%s mismatch: columns=%q non_unique=%d, expected %q non-unique", table, name, columns, nonUnique, expected)
		}
		found++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if found != len(want) {
		return fmt.Errorf("v24 query index count mismatch: found %d, expected %d", found, len(want))
	}
	return nil
}
