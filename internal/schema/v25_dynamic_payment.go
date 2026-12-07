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
	DynamicPaymentV25Version  = "schema-v25-dynamic-payment-20261207"
	DynamicPaymentV25Checksum = "376b2b708fe80d32d92003bb1bb1318223ad7a71f99191696645082d080164d1"
)

var dynamicPaymentV25NewTables = []string{"merchant_payment_channels", "payment_intents"}

// dynamicPaymentV25Statements creates the dynamic-payment skeleton tables:
// owner merchant-account channel configs (secrets encrypted) and independent
// payment intents/attempts shared by customer and subscription orders.
var dynamicPaymentV25Statements = []string{
	"CREATE TABLE `merchant_payment_channels` (\n`id` bigint unsigned NOT NULL AUTO_INCREMENT,\n`created_at` datetime(3) DEFAULT NULL,\n`updated_at` datetime(3) DEFAULT NULL,\n`owner_type` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'merchant',\n`merchant_id` bigint unsigned DEFAULT NULL,\n`channel` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,\n`mch_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL,\n`app_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL,\n`cert_serial_no` varchar(128) COLLATE utf8mb4_unicode_ci DEFAULT NULL,\n`api_key_encrypted` text COLLATE utf8mb4_unicode_ci,\n`private_key_encrypted` text COLLATE utf8mb4_unicode_ci,\n`platform_key_encrypted` text COLLATE utf8mb4_unicode_ci,\n`notify_url` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT NULL,\n`fee_rate_bps` bigint DEFAULT '0',\n`auth_status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'pending',\n`enabled` tinyint(1) DEFAULT '0',\n`authorized_at` datetime(3) DEFAULT NULL,\n`last_callback_at` datetime(3) DEFAULT NULL,\n`last_reconciled_at` datetime(3) DEFAULT NULL,\nPRIMARY KEY (`id`),\nUNIQUE KEY `idx_pay_channel_owner` (`owner_type`,`merchant_id`,`channel`),\nKEY `idx_merchant_payment_channels_auth_status` (`auth_status`)\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci",
	"CREATE TABLE `payment_intents` (\n`id` bigint unsigned NOT NULL AUTO_INCREMENT,\n`created_at` datetime(3) DEFAULT NULL,\n`updated_at` datetime(3) DEFAULT NULL,\n`payment_no` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,\n`order_id` bigint unsigned NOT NULL,\n`order_no` varchar(50) COLLATE utf8mb4_unicode_ci NOT NULL,\n`order_type` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,\n`owner_type` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,\n`merchant_id` bigint unsigned DEFAULT NULL,\n`channel_config_id` bigint unsigned DEFAULT NULL,\n`channel` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,\n`mch_id` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL,\n`amount_cents` bigint NOT NULL,\n`status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'created',\n`idempotency_key` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,\n`channel_trade_no` varchar(128) COLLATE utf8mb4_unicode_ci DEFAULT NULL,\n`expires_at` datetime(3) DEFAULT NULL,\n`paid_at` datetime(3) DEFAULT NULL,\n`callback_count` bigint DEFAULT '0',\n`query_count` bigint DEFAULT '0',\n`last_error` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT NULL,\nPRIMARY KEY (`id`),\nUNIQUE KEY `idx_payment_intents_payment_no` (`payment_no`),\nUNIQUE KEY `idx_payment_intents_idempotency_key` (`idempotency_key`),\nKEY `idx_payment_intents_order_id` (`order_id`),\nKEY `idx_payment_intents_order_no` (`order_no`),\nKEY `idx_payment_intents_order_type` (`order_type`),\nKEY `idx_payment_intents_owner_type` (`owner_type`),\nKEY `idx_payment_intents_merchant_id` (`merchant_id`),\nKEY `idx_payment_intents_channel_config_id` (`channel_config_id`),\nKEY `idx_payment_intents_channel` (`channel`),\nKEY `idx_payment_intents_status` (`status`),\nKEY `idx_payment_intents_channel_trade_no` (`channel_trade_no`)\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci",
}

func validateDynamicPaymentV25Definition() error {
	material := append([]string{DynamicPaymentV25Version}, dynamicPaymentV25Statements...)
	sum := sha256.Sum256([]byte(strings.Join(material, "\n")))
	if got := fmt.Sprintf("%x", sum); got != DynamicPaymentV25Checksum {
		return fmt.Errorf("dynamic payment v25 checksum mismatch: definition %s, expected %s", got, DynamicPaymentV25Checksum)
	}
	return nil
}

func loadV25Deps() (baselineDefinition, incrementalMigrationDefinition, adminAuthV3Definition, otpSafetyV4Definition, emailOTPSafetyV5Definition, wholesaleRetailV6Definition, platformExpensesV7Definition, platformExpenseReversalsV8Definition, tableOrderingV9Definition, error) {
	base, err := loadBaseline()
	if err != nil {
		return base, incrementalMigrationDefinition{}, adminAuthV3Definition{}, otpSafetyV4Definition{}, emailOTPSafetyV5Definition{}, wholesaleRetailV6Definition{}, platformExpensesV7Definition{}, platformExpenseReversalsV8Definition{}, tableOrderingV9Definition{}, err
	}
	v2, err := loadManualReviewV2()
	if err != nil {
		return base, v2, adminAuthV3Definition{}, otpSafetyV4Definition{}, emailOTPSafetyV5Definition{}, wholesaleRetailV6Definition{}, platformExpensesV7Definition{}, platformExpenseReversalsV8Definition{}, tableOrderingV9Definition{}, err
	}
	v3, err := loadAdminAuthV3()
	if err != nil {
		return base, v2, v3, otpSafetyV4Definition{}, emailOTPSafetyV5Definition{}, wholesaleRetailV6Definition{}, platformExpensesV7Definition{}, platformExpenseReversalsV8Definition{}, tableOrderingV9Definition{}, err
	}
	v4, err := loadOTPSafetyV4()
	if err != nil {
		return base, v2, v3, v4, emailOTPSafetyV5Definition{}, wholesaleRetailV6Definition{}, platformExpensesV7Definition{}, platformExpenseReversalsV8Definition{}, tableOrderingV9Definition{}, err
	}
	v5, err := loadEmailOTPSafetyV5()
	if err != nil {
		return base, v2, v3, v4, v5, wholesaleRetailV6Definition{}, platformExpensesV7Definition{}, platformExpenseReversalsV8Definition{}, tableOrderingV9Definition{}, err
	}
	v6, err := loadWholesaleRetailV6()
	if err != nil {
		return base, v2, v3, v4, v5, v6, platformExpensesV7Definition{}, platformExpenseReversalsV8Definition{}, tableOrderingV9Definition{}, err
	}
	v7, err := loadPlatformExpensesV7()
	if err != nil {
		return base, v2, v3, v4, v5, v6, v7, platformExpenseReversalsV8Definition{}, tableOrderingV9Definition{}, err
	}
	v8, err := loadPlatformExpenseReversalsV8()
	if err != nil {
		return base, v2, v3, v4, v5, v6, v7, v8, tableOrderingV9Definition{}, err
	}
	v9, err := loadTableOrderingV9()
	return base, v2, v3, v4, v5, v6, v7, v8, v9, err
}

// ApplyDynamicPaymentV25 creates dynamic payment tables on an exact
// managed v24 schema.
func ApplyDynamicPaymentV25(ctx context.Context, db *sql.DB) (Result, error) {
	base, v2, v3, v4, v5, v6, v7, v8, v9, err := loadV25Deps()
	if err != nil {
		return "", err
	}
	if err := validateDynamicPaymentV25Definition(); err != nil {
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
	if err := verifyManagedSchemaV24(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err == nil {
		if err := applyDynamicPaymentV25(ctx, conn, base, v2, v7, v8, v9); err != nil {
			return "", err
		}
		return ResultApplied, nil
	}
	if err := verifyManagedSchemaV25(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err != nil {
		return "", fmt.Errorf("refusing non-exact managed schema for v25 dynamic payment migration: %w", err)
	}
	return ResultAlready, nil
}

func verifyObjectInventoryV25(objects schemaObjects, base baselineDefinition, v2 incrementalMigrationDefinition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	filtered := objects
	for _, name := range dynamicPaymentV25NewTables {
		if !containsSchemaName(objects.tables, name) {
			return fmt.Errorf("v25 table %q is missing", name)
		}
		filtered.tables = removeSchemaName(filtered.tables, name)
	}
	return verifyObjectInventoryV23(filtered, base, v2, v7, v8, v9)
}

func applyDynamicPaymentV25(ctx context.Context, conn *sql.Conn, base baselineDefinition, v2 incrementalMigrationDefinition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if _, err := conn.ExecContext(ctx, `INSERT INTO `+ledgerTable+` (version, checksum, state) VALUES (?, ?, 'applying')`, DynamicPaymentV25Version, DynamicPaymentV25Checksum); err != nil {
		return fmt.Errorf("record v25 dynamic payment migration start: %w", err)
	}
	for i, statement := range dynamicPaymentV25Statements {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("apply v25 dynamic payment change %d (v25 ledger remains incomplete): %w", i+1, err)
		}
	}
	if err := verifyDynamicPaymentV25Tables(ctx, conn); err != nil {
		return fmt.Errorf("verify v25 dynamic payment tables (v25 ledger remains incomplete): %w", err)
	}
	objects, err := inspectObjects(ctx, conn)
	if err != nil {
		return err
	}
	if err := verifyObjectInventoryV25(objects, base, v2, v7, v8, v9); err != nil {
		return fmt.Errorf("post-apply v25 inventory verification failed (v25 ledger remains incomplete): %w", err)
	}
	v24Fingerprint, err := schemaFingerprintExcludingColumns(ctx, conn, dynamicPaymentV25NewTables, nil, nil)
	if err != nil {
		return fmt.Errorf("compute immutable v24 schema fingerprint during v25 migration: %w", err)
	}
	var storedV24 string
	if err := conn.QueryRowContext(ctx, "SELECT schema_fingerprint FROM "+ledgerTable+" WHERE version=? AND checksum=? AND state='applied'", QueryIndexesV24Version, QueryIndexesV24Checksum).Scan(&storedV24); err != nil {
		return fmt.Errorf("read immutable v24 schema fingerprint during v25 migration: %w", err)
	}
	if storedV24 != v24Fingerprint {
		return fmt.Errorf("refusing v24 schema drift during v25 migration: stored %s, actual %s", storedV24, v24Fingerprint)
	}
	fingerprint, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("compute v25 installed schema fingerprint: %w", err)
	}
	result, err := conn.ExecContext(ctx, `UPDATE `+ledgerTable+` SET state='applied', schema_fingerprint=?, applied_at=CURRENT_TIMESTAMP WHERE version=? AND checksum=? AND state='applying'`, fingerprint, DynamicPaymentV25Version, DynamicPaymentV25Checksum)
	if err != nil {
		return fmt.Errorf("complete v25 schema version ledger: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("verify v25 schema version ledger update: %w", err)
	}
	if rows != 1 {
		return errors.New("v25 schema version ledger did not transition exactly once; it remains incomplete")
	}
	return nil
}

func verifyManagedSchemaV25(ctx context.Context, conn *sql.Conn, objects schemaObjects, base baselineDefinition, v2 incrementalMigrationDefinition, v3 adminAuthV3Definition, v4 otpSafetyV4Definition, v5 emailOTPSafetyV5Definition, v6 wholesaleRetailV6Definition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if err := verifyDynamicPaymentV25Tables(ctx, conn); err != nil {
		return err
	}
	if err := verifyObjectInventoryV25(objects, base, v2, v7, v8, v9); err != nil {
		return err
	}
	rows, err := conn.QueryContext(ctx, "SELECT version, checksum, state, schema_fingerprint FROM "+ledgerTable+" ORDER BY version")
	if err != nil {
		return fmt.Errorf("read v25 schema version ledger: %w", err)
	}
	type ledgerEntry struct {
		version, checksum, state string
		fingerprint              sql.NullString
	}
	entries := make([]ledgerEntry, 0, 25)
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
	if len(entries) != 25 {
		return fmt.Errorf("refusing v25 ledger with %d rows; expected exactly immutable v1-v25 rows", len(entries))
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
	v24Actual, err := schemaFingerprintExcludingColumns(ctx, conn, dynamicPaymentV25NewTables, nil, nil)
	if err != nil {
		return fmt.Errorf("verify v24 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[QueryIndexesV24Version].fingerprint.String; stored != v24Actual {
		return fmt.Errorf("refusing v24 schema drift: stored fingerprint %s, actual %s", stored, v24Actual)
	}
	actual, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("verify v25 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[DynamicPaymentV25Version].fingerprint.String; stored != actual {
		return fmt.Errorf("refusing v25 schema drift: stored fingerprint %s, actual %s", stored, actual)
	}
	return nil
}

func verifyDynamicPaymentV25Tables(ctx context.Context, conn *sql.Conn) error {
	want := map[string][][3]string{
		"merchant_payment_channels": {
			{"id", "bigint unsigned", "NO"}, {"created_at", "datetime(3)", "YES"}, {"updated_at", "datetime(3)", "YES"},
			{"owner_type", "varchar(20)", "NO"}, {"merchant_id", "bigint unsigned", "YES"}, {"channel", "varchar(20)", "NO"},
			{"mch_id", "varchar(64)", "YES"}, {"app_id", "varchar(64)", "YES"}, {"cert_serial_no", "varchar(128)", "YES"},
			{"api_key_encrypted", "text", "YES"}, {"private_key_encrypted", "text", "YES"}, {"platform_key_encrypted", "text", "YES"},
			{"notify_url", "varchar(500)", "YES"}, {"fee_rate_bps", "bigint", "YES"}, {"auth_status", "varchar(20)", "NO"},
			{"enabled", "tinyint(1)", "YES"}, {"authorized_at", "datetime(3)", "YES"}, {"last_callback_at", "datetime(3)", "YES"},
			{"last_reconciled_at", "datetime(3)", "YES"},
		},
		"payment_intents": {
			{"id", "bigint unsigned", "NO"}, {"created_at", "datetime(3)", "YES"}, {"updated_at", "datetime(3)", "YES"},
			{"payment_no", "varchar(64)", "NO"}, {"order_id", "bigint unsigned", "NO"}, {"order_no", "varchar(50)", "NO"},
			{"order_type", "varchar(40)", "NO"}, {"owner_type", "varchar(20)", "NO"}, {"merchant_id", "bigint unsigned", "YES"},
			{"channel_config_id", "bigint unsigned", "YES"}, {"channel", "varchar(20)", "NO"}, {"mch_id", "varchar(64)", "YES"},
			{"amount_cents", "bigint", "NO"}, {"status", "varchar(20)", "NO"}, {"idempotency_key", "varchar(120)", "NO"},
			{"channel_trade_no", "varchar(128)", "YES"}, {"expires_at", "datetime(3)", "YES"}, {"paid_at", "datetime(3)", "YES"},
			{"callback_count", "bigint", "YES"}, {"query_count", "bigint", "YES"}, {"last_error", "varchar(500)", "YES"},
		},
	}
	for table, columns := range want {
		rows, err := conn.QueryContext(ctx, `SELECT COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=? ORDER BY ORDINAL_POSITION`, table)
		if err != nil {
			return fmt.Errorf("inspect v25 table %s: %w", table, err)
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
				return fmt.Errorf("v25 %s column %d mismatch: found %v", table, found, got)
			}
			found++
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		if found != len(columns) {
			return fmt.Errorf("v25 %s column count mismatch: found %d, expected %d", table, found, len(columns))
		}
	}
	return nil
}
