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
	PaymentMarkEventsV28Version  = "schema-v28-payment-mark-events-20261218"
	PaymentMarkEventsV28Checksum = "5eee85c9fa6b01da89dc13efe3a2ebef64a90799b35c0016dbfaa85990556dba"
)

var paymentMarkEventsV28NewTables = []string{"order_payment_mark_events"}

var paymentMarkEventsV28NewColumns = []schemaColumn{
	{table: "orders", column: "payment_mark_previous_status"},
	{table: "orders", column: "payment_mark_deadline_at"},
	{table: "orders", column: "payment_mark_cycle"},
}

// paymentMarkEventsV28Statements adds the append-only structured
// payment-mark event table plus the three current-cycle projection
// columns on orders. Historical orders keep cycle 0 / empty projection:
// no source status is guessed from operation logs and no event is
// backfilled, so legacy payment_confirming orders keep only the
// merchant confirm-payment exit.
var paymentMarkEventsV28Statements = []string{
	"CREATE TABLE `order_payment_mark_events` (\n`id` bigint unsigned NOT NULL AUTO_INCREMENT,\n`order_id` bigint unsigned NOT NULL,\n`merchant_id` bigint unsigned NOT NULL,\n`cycle` bigint unsigned NOT NULL,\n`event_type` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,\n`previous_status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,\n`status_before` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,\n`status_after` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,\n`amount_cents` bigint NOT NULL,\n`reason_code` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',\n`reason_note` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',\n`payment_deadline_at` datetime(3) DEFAULT NULL,\n`actor_id` bigint unsigned NOT NULL DEFAULT '0',\n`actor_role` varchar(30) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',\n`result` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'success',\n`created_at` datetime(3) NOT NULL,\nPRIMARY KEY (`id`),\nUNIQUE KEY `uk_payment_mark_event_cycle_type` (`order_id`,`cycle`,`event_type`),\nKEY `idx_payment_mark_events_merchant_order` (`merchant_id`,`order_id`,`cycle`),\nCONSTRAINT `fk_order_payment_mark_events_order` FOREIGN KEY (`order_id`) REFERENCES `orders` (`id`) ON UPDATE RESTRICT ON DELETE RESTRICT,\nCONSTRAINT `fk_order_payment_mark_events_merchant` FOREIGN KEY (`merchant_id`) REFERENCES `merchants` (`id`) ON UPDATE RESTRICT ON DELETE RESTRICT,\nCONSTRAINT `chk_payment_mark_events_cycle` CHECK (`cycle` > 0),\nCONSTRAINT `chk_payment_mark_events_amount` CHECK (`amount_cents` > 0),\nCONSTRAINT `chk_payment_mark_events_type` CHECK (`event_type` IN ('marked','rejected','confirmed')),\nCONSTRAINT `chk_payment_mark_events_previous` CHECK (`previous_status` IN ('pending','submitted','preparing')),\nCONSTRAINT `chk_payment_mark_events_result` CHECK (`result` = 'success'),\nCONSTRAINT `chk_payment_mark_events_reason` CHECK ((`event_type` = 'rejected' AND `reason_code` IN ('not_received','amount_mismatch','wrong_account','other')) OR (`event_type` <> 'rejected' AND `reason_code` = '' AND `reason_note` = ''))\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci",
	"ALTER TABLE `orders` ADD COLUMN `payment_mark_previous_status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '', ADD COLUMN `payment_mark_deadline_at` datetime(3) DEFAULT NULL, ADD COLUMN `payment_mark_cycle` bigint unsigned NOT NULL DEFAULT '0', ADD INDEX `idx_orders_payment_mark_expiry` (`status`,`paid_at`,`payment_mark_deadline_at`,`created_at`,`id`)",
}

func validatePaymentMarkEventsV28Definition() error {
	material := append([]string{PaymentMarkEventsV28Version}, paymentMarkEventsV28Statements...)
	sum := sha256.Sum256([]byte(strings.Join(material, "\n")))
	if got := fmt.Sprintf("%x", sum); got != PaymentMarkEventsV28Checksum {
		return fmt.Errorf("payment mark events v28 checksum mismatch: definition %s, expected %s", got, PaymentMarkEventsV28Checksum)
	}
	return nil
}

// ApplyPaymentMarkEventsV28 creates the payment-mark event table and
// order projection columns on an exact managed v27 schema. Fresh
// installs reach it through the same ApplyLatest step chain, so new
// and upgraded databases share this single v28 definition.
func ApplyPaymentMarkEventsV28(ctx context.Context, db *sql.DB) (Result, error) {
	base, v2, v3, v4, v5, v6, v7, v8, v9, err := loadV26Deps()
	if err != nil {
		return "", err
	}
	if err := validatePaymentMarkEventsV28Definition(); err != nil {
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
	if err := verifyManagedSchemaV27(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err == nil {
		if err := applyPaymentMarkEventsV28(ctx, conn, base, v2, v7, v8, v9); err != nil {
			return "", err
		}
		return ResultApplied, nil
	}
	if err := verifyManagedSchemaV28(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err != nil {
		return "", fmt.Errorf("refusing non-exact managed schema for v28 payment mark events migration: %w", err)
	}
	return ResultAlready, nil
}

func verifyObjectInventoryV28(objects schemaObjects, base baselineDefinition, v2 incrementalMigrationDefinition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	filtered := objects
	for _, name := range paymentMarkEventsV28NewTables {
		if !containsSchemaName(objects.tables, name) {
			return fmt.Errorf("v28 table %q is missing", name)
		}
		filtered.tables = removeSchemaName(filtered.tables, name)
	}
	return verifyObjectInventoryV26(filtered, base, v2, v7, v8, v9)
}

// paymentMarkEventsV27Fingerprint recomputes the immutable v27
// fingerprint on a v28 schema by excluding the new table, the three
// projection columns, and the expiry index.
func paymentMarkEventsV27Fingerprint(ctx context.Context, conn *sql.Conn) (string, error) {
	return schemaFingerprintFilteredIndexes(ctx, conn, paymentMarkEventsV28NewTables, nil, append(append([]schemaColumn{}, paymentMarkEventsV28NewColumns...), aiRequestIdempotencyV29NewColumns...), []schemaIndex{{table: "orders", name: "idx_orders_payment_mark_expiry"}, {table: "merchant_ai_usage_logs", name: "uk_ai_usage_idempotency"}})
}

func applyPaymentMarkEventsV28(ctx context.Context, conn *sql.Conn, base baselineDefinition, v2 incrementalMigrationDefinition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if _, err := conn.ExecContext(ctx, `INSERT INTO `+ledgerTable+` (version, checksum, state) VALUES (?, ?, 'applying')`, PaymentMarkEventsV28Version, PaymentMarkEventsV28Checksum); err != nil {
		return fmt.Errorf("record v28 payment mark events migration start: %w", err)
	}
	for i, statement := range paymentMarkEventsV28Statements {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("apply v28 payment mark events change %d (v28 ledger remains incomplete): %w", i+1, err)
		}
	}
	if err := verifyPaymentMarkEventsV28Columns(ctx, conn); err != nil {
		return fmt.Errorf("verify v28 payment mark events columns (v28 ledger remains incomplete): %w", err)
	}
	objects, err := inspectObjects(ctx, conn)
	if err != nil {
		return err
	}
	if err := verifyObjectInventoryV28(objects, base, v2, v7, v8, v9); err != nil {
		return fmt.Errorf("post-apply v28 inventory verification failed (v28 ledger remains incomplete): %w", err)
	}
	v27Fingerprint, err := paymentMarkEventsV27Fingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("compute immutable v27 schema fingerprint during v28 migration: %w", err)
	}
	var storedV27 string
	if err := conn.QueryRowContext(ctx, "SELECT schema_fingerprint FROM "+ledgerTable+" WHERE version=? AND checksum=? AND state='applied'", SuggestionActionV27Version, SuggestionActionV27Checksum).Scan(&storedV27); err != nil {
		return fmt.Errorf("read immutable v27 schema fingerprint during v28 migration: %w", err)
	}
	if storedV27 != v27Fingerprint {
		return fmt.Errorf("refusing v27 schema drift during v28 migration: stored %s, actual %s", storedV27, v27Fingerprint)
	}
	fingerprint, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("compute v28 installed schema fingerprint: %w", err)
	}
	result, err := conn.ExecContext(ctx, `UPDATE `+ledgerTable+` SET state='applied', schema_fingerprint=?, applied_at=CURRENT_TIMESTAMP WHERE version=? AND checksum=? AND state='applying'`, fingerprint, PaymentMarkEventsV28Version, PaymentMarkEventsV28Checksum)
	if err != nil {
		return fmt.Errorf("complete v28 schema version ledger: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("verify v28 schema version ledger update: %w", err)
	}
	if rows != 1 {
		return errors.New("v28 schema version ledger did not transition exactly once; it remains incomplete")
	}
	return nil
}

func verifyManagedSchemaV28(ctx context.Context, conn *sql.Conn, objects schemaObjects, base baselineDefinition, v2 incrementalMigrationDefinition, v3 adminAuthV3Definition, v4 otpSafetyV4Definition, v5 emailOTPSafetyV5Definition, v6 wholesaleRetailV6Definition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if err := verifyPaymentMarkEventsV28Columns(ctx, conn); err != nil {
		return err
	}
	if err := verifyObjectInventoryV28(objects, base, v2, v7, v8, v9); err != nil {
		return err
	}
	rows, err := conn.QueryContext(ctx, "SELECT version, checksum, state, schema_fingerprint FROM "+ledgerTable+" ORDER BY version")
	if err != nil {
		return fmt.Errorf("read v28 schema version ledger: %w", err)
	}
	type ledgerEntry struct {
		version, checksum, state string
		fingerprint              sql.NullString
	}
	entries := make([]ledgerEntry, 0, 28)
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
	if len(entries) != 28 {
		return fmt.Errorf("refusing v28 ledger with %d rows; expected exactly immutable v1-v28 rows", len(entries))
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
		{DynamicPaymentV25Version, DynamicPaymentV25Checksum},
		{PlatformMatrixV26Version, PlatformMatrixV26Checksum},
		{SuggestionActionV27Version, SuggestionActionV27Checksum},
		{PaymentMarkEventsV28Version, PaymentMarkEventsV28Checksum},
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
	v27Actual, err := paymentMarkEventsV27Fingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("verify v27 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[SuggestionActionV27Version].fingerprint.String; stored != v27Actual {
		return fmt.Errorf("refusing v27 schema drift: stored fingerprint %s, actual %s", stored, v27Actual)
	}
	actual, err := schemaFingerprintFilteredIndexes(ctx, conn, nil, nil, aiRequestIdempotencyV29NewColumns, []schemaIndex{{table: "merchant_ai_usage_logs", name: "uk_ai_usage_idempotency"}})
	if err != nil {
		return fmt.Errorf("verify v28 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[PaymentMarkEventsV28Version].fingerprint.String; stored != actual {
		return fmt.Errorf("refusing v28 schema drift: stored fingerprint %s, actual %s", stored, actual)
	}
	return nil
}

func verifyPaymentMarkEventsV28Columns(ctx context.Context, conn *sql.Conn) error {
	want := map[string][][3]string{
		"order_payment_mark_events": {
			{"id", "bigint unsigned", "NO"}, {"order_id", "bigint unsigned", "NO"},
			{"merchant_id", "bigint unsigned", "NO"}, {"cycle", "bigint unsigned", "NO"},
			{"event_type", "varchar(20)", "NO"}, {"previous_status", "varchar(20)", "NO"},
			{"status_before", "varchar(20)", "NO"}, {"status_after", "varchar(20)", "NO"},
			{"amount_cents", "bigint", "NO"}, {"reason_code", "varchar(40)", "NO"},
			{"reason_note", "varchar(120)", "NO"}, {"payment_deadline_at", "datetime(3)", "YES"},
			{"actor_id", "bigint unsigned", "NO"}, {"actor_role", "varchar(30)", "NO"},
			{"result", "varchar(20)", "NO"}, {"created_at", "datetime(3)", "NO"},
		},
	}
	for table, columns := range want {
		rows, err := conn.QueryContext(ctx, `SELECT COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=? ORDER BY ORDINAL_POSITION`, table)
		if err != nil {
			return fmt.Errorf("inspect v28 table %s: %w", table, err)
		}
		found := 0
		for rows.Next() {
			var got [3]string
			if err := rows.Scan(&got[0], &got[1], &got[2]); err != nil {
				rows.Close()
				return err
			}
			if found >= len(columns) || got != columns[found] {
				rows.Close()
				return fmt.Errorf("v28 %s column %d mismatch: found %v", table, found, got)
			}
			found++
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		if found != len(columns) {
			return fmt.Errorf("v28 %s column count mismatch: found %d, expected %d", table, found, len(columns))
		}
	}
	orderWant := map[string][2]string{
		"payment_mark_previous_status": {"varchar(20)", "NO"},
		"payment_mark_deadline_at":     {"datetime(3)", "YES"},
		"payment_mark_cycle":           {"bigint unsigned", "NO"},
	}
	rows, err := conn.QueryContext(ctx, `SELECT COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='orders' AND COLUMN_NAME IN ('payment_mark_previous_status','payment_mark_deadline_at','payment_mark_cycle')`)
	if err != nil {
		return fmt.Errorf("inspect v28 order columns: %w", err)
	}
	defer rows.Close()
	found := 0
	for rows.Next() {
		var name string
		var got [2]string
		if err := rows.Scan(&name, &got[0], &got[1]); err != nil {
			return err
		}
		if orderWant[name] != got {
			return fmt.Errorf("v28 order column %s mismatch: found %v, expected %v", name, got, orderWant[name])
		}
		found++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if found != len(orderWant) {
		return fmt.Errorf("v28 order column count mismatch: found %d, expected %d", found, len(orderWant))
	}
	return nil
}
