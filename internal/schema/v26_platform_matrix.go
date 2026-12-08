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
	PlatformMatrixV26Version  = "schema-v26-platform-matrix-20261209"
	PlatformMatrixV26Checksum = "d10d2874e0cb5ea610e66f2ecabfff69600be70fb6fbc0b267dbadc24032407c"
)

var platformMatrixV26NewTables = []string{"platform_matrix_entries", "content_schedule_items"}

// platformMatrixV26Statements creates platform-matrix manual-entry tables:
// super-admin hand-entered external platform snapshots and content
// schedule items. Nothing is scraped or synced in real time.
var platformMatrixV26Statements = []string{
	"CREATE TABLE `platform_matrix_entries` (\n`id` bigint unsigned NOT NULL AUTO_INCREMENT,\n`created_at` datetime(3) DEFAULT NULL,\n`updated_at` datetime(3) DEFAULT NULL,\n`merchant_id` bigint unsigned NOT NULL,\n`store_id` bigint unsigned NOT NULL,\n`platform` varchar(24) COLLATE utf8mb4_unicode_ci NOT NULL,\n`account_name` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',\n`followers` bigint NOT NULL DEFAULT '0',\n`exposure` bigint NOT NULL DEFAULT '0',\n`interactions` bigint NOT NULL DEFAULT '0',\n`groupbuy_orders` bigint NOT NULL DEFAULT '0',\n`groupbuy_amount_cents` bigint NOT NULL DEFAULT '0',\n`data_date` date NOT NULL,\n`source_note` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',\n`entered_by` bigint unsigned NOT NULL DEFAULT '0',\nPRIMARY KEY (`id`),\nUNIQUE KEY `idx_matrix_store_platform_date` (`store_id`,`platform`,`data_date`),\nKEY `idx_platform_matrix_entries_merchant_id` (`merchant_id`),\nKEY `idx_platform_matrix_entries_store_id` (`store_id`),\nKEY `idx_platform_matrix_entries_platform` (`platform`)\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci",
	"CREATE TABLE `content_schedule_items` (\n`id` bigint unsigned NOT NULL AUTO_INCREMENT,\n`created_at` datetime(3) DEFAULT NULL,\n`updated_at` datetime(3) DEFAULT NULL,\n`merchant_id` bigint unsigned NOT NULL,\n`store_id` bigint unsigned NOT NULL,\n`title` varchar(160) COLLATE utf8mb4_unicode_ci NOT NULL,\n`platform` varchar(24) COLLATE utf8mb4_unicode_ci NOT NULL,\n`content_type` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',\n`planned_date` date NOT NULL,\n`status` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'todo',\n`note` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',\n`entered_by` bigint unsigned NOT NULL DEFAULT '0',\nPRIMARY KEY (`id`),\nKEY `idx_content_schedule_items_merchant_id` (`merchant_id`),\nKEY `idx_content_schedule_items_store_id` (`store_id`),\nKEY `idx_content_schedule_items_planned_date` (`planned_date`),\nKEY `idx_content_schedule_items_status` (`status`)\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci",
}

func validatePlatformMatrixV26Definition() error {
	material := append([]string{PlatformMatrixV26Version}, platformMatrixV26Statements...)
	sum := sha256.Sum256([]byte(strings.Join(material, "\n")))
	if got := fmt.Sprintf("%x", sum); got != PlatformMatrixV26Checksum {
		return fmt.Errorf("platform matrix v26 checksum mismatch: definition %s, expected %s", got, PlatformMatrixV26Checksum)
	}
	return nil
}

func loadV26Deps() (baselineDefinition, incrementalMigrationDefinition, adminAuthV3Definition, otpSafetyV4Definition, emailOTPSafetyV5Definition, wholesaleRetailV6Definition, platformExpensesV7Definition, platformExpenseReversalsV8Definition, tableOrderingV9Definition, error) {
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

// ApplyPlatformMatrixV26 creates platform matrix tables on an exact
// managed v25 schema.
func ApplyPlatformMatrixV26(ctx context.Context, db *sql.DB) (Result, error) {
	base, v2, v3, v4, v5, v6, v7, v8, v9, err := loadV26Deps()
	if err != nil {
		return "", err
	}
	if err := validatePlatformMatrixV26Definition(); err != nil {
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
	if err := verifyManagedSchemaV25(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err == nil {
		if err := applyPlatformMatrixV26(ctx, conn, base, v2, v7, v8, v9); err != nil {
			return "", err
		}
		return ResultApplied, nil
	}
	if err := verifyManagedSchemaV26(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err != nil {
		return "", fmt.Errorf("refusing non-exact managed schema for v26 platform matrix migration: %w", err)
	}
	return ResultAlready, nil
}

func verifyObjectInventoryV26(objects schemaObjects, base baselineDefinition, v2 incrementalMigrationDefinition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	filtered := objects
	for _, name := range platformMatrixV26NewTables {
		if !containsSchemaName(objects.tables, name) {
			return fmt.Errorf("v26 table %q is missing", name)
		}
		filtered.tables = removeSchemaName(filtered.tables, name)
	}
	return verifyObjectInventoryV25(filtered, base, v2, v7, v8, v9)
}

func applyPlatformMatrixV26(ctx context.Context, conn *sql.Conn, base baselineDefinition, v2 incrementalMigrationDefinition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if _, err := conn.ExecContext(ctx, `INSERT INTO `+ledgerTable+` (version, checksum, state) VALUES (?, ?, 'applying')`, PlatformMatrixV26Version, PlatformMatrixV26Checksum); err != nil {
		return fmt.Errorf("record v26 platform matrix migration start: %w", err)
	}
	for i, statement := range platformMatrixV26Statements {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("apply v26 platform matrix change %d (v26 ledger remains incomplete): %w", i+1, err)
		}
	}
	if err := verifyPlatformMatrixV26Tables(ctx, conn); err != nil {
		return fmt.Errorf("verify v26 platform matrix tables (v26 ledger remains incomplete): %w", err)
	}
	objects, err := inspectObjects(ctx, conn)
	if err != nil {
		return err
	}
	if err := verifyObjectInventoryV26(objects, base, v2, v7, v8, v9); err != nil {
		return fmt.Errorf("post-apply v26 inventory verification failed (v26 ledger remains incomplete): %w", err)
	}
	v25Fingerprint, err := schemaFingerprintExcludingColumns(ctx, conn, platformMatrixV26NewTables, nil, nil)
	if err != nil {
		return fmt.Errorf("compute immutable v25 schema fingerprint during v26 migration: %w", err)
	}
	var storedV25 string
	if err := conn.QueryRowContext(ctx, "SELECT schema_fingerprint FROM "+ledgerTable+" WHERE version=? AND checksum=? AND state='applied'", DynamicPaymentV25Version, DynamicPaymentV25Checksum).Scan(&storedV25); err != nil {
		return fmt.Errorf("read immutable v25 schema fingerprint during v26 migration: %w", err)
	}
	if storedV25 != v25Fingerprint {
		return fmt.Errorf("refusing v25 schema drift during v26 migration: stored %s, actual %s", storedV25, v25Fingerprint)
	}
	fingerprint, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("compute v26 installed schema fingerprint: %w", err)
	}
	result, err := conn.ExecContext(ctx, `UPDATE `+ledgerTable+` SET state='applied', schema_fingerprint=?, applied_at=CURRENT_TIMESTAMP WHERE version=? AND checksum=? AND state='applying'`, fingerprint, PlatformMatrixV26Version, PlatformMatrixV26Checksum)
	if err != nil {
		return fmt.Errorf("complete v26 schema version ledger: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("verify v26 schema version ledger update: %w", err)
	}
	if rows != 1 {
		return errors.New("v26 schema version ledger did not transition exactly once; it remains incomplete")
	}
	return nil
}

func verifyManagedSchemaV26(ctx context.Context, conn *sql.Conn, objects schemaObjects, base baselineDefinition, v2 incrementalMigrationDefinition, v3 adminAuthV3Definition, v4 otpSafetyV4Definition, v5 emailOTPSafetyV5Definition, v6 wholesaleRetailV6Definition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if err := verifyPlatformMatrixV26Tables(ctx, conn); err != nil {
		return err
	}
	if err := verifyObjectInventoryV26(objects, base, v2, v7, v8, v9); err != nil {
		return err
	}
	rows, err := conn.QueryContext(ctx, "SELECT version, checksum, state, schema_fingerprint FROM "+ledgerTable+" ORDER BY version")
	if err != nil {
		return fmt.Errorf("read v26 schema version ledger: %w", err)
	}
	type ledgerEntry struct {
		version, checksum, state string
		fingerprint              sql.NullString
	}
	entries := make([]ledgerEntry, 0, 26)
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
	if len(entries) != 26 {
		return fmt.Errorf("refusing v26 ledger with %d rows; expected exactly immutable v1-v26 rows", len(entries))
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
		{DynamicPaymentV25Version, DynamicPaymentV25Checksum},
		{PlatformMatrixV26Version, PlatformMatrixV26Checksum},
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
	v25Actual, err := schemaFingerprintExcludingColumns(ctx, conn, platformMatrixV26NewTables, nil, nil)
	if err != nil {
		return fmt.Errorf("verify v25 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[DynamicPaymentV25Version].fingerprint.String; stored != v25Actual {
		return fmt.Errorf("refusing v25 schema drift: stored fingerprint %s, actual %s", stored, v25Actual)
	}
	actual, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("verify v26 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[PlatformMatrixV26Version].fingerprint.String; stored != actual {
		return fmt.Errorf("refusing v26 schema drift: stored fingerprint %s, actual %s", stored, actual)
	}
	return nil
}


func verifyPlatformMatrixV26Tables(ctx context.Context, conn *sql.Conn) error {
	want := map[string][][3]string{
		"platform_matrix_entries": {
			{"id", "bigint unsigned", "NO"}, {"created_at", "datetime(3)", "YES"}, {"updated_at", "datetime(3)", "YES"},
			{"merchant_id", "bigint unsigned", "NO"}, {"store_id", "bigint unsigned", "NO"}, {"platform", "varchar(24)", "NO"},
			{"account_name", "varchar(120)", "NO"}, {"followers", "bigint", "NO"}, {"exposure", "bigint", "NO"},
			{"interactions", "bigint", "NO"}, {"groupbuy_orders", "bigint", "NO"}, {"groupbuy_amount_cents", "bigint", "NO"},
			{"data_date", "date", "NO"}, {"source_note", "varchar(255)", "NO"}, {"entered_by", "bigint unsigned", "NO"},
		},
		"content_schedule_items": {
			{"id", "bigint unsigned", "NO"}, {"created_at", "datetime(3)", "YES"}, {"updated_at", "datetime(3)", "YES"},
			{"merchant_id", "bigint unsigned", "NO"}, {"store_id", "bigint unsigned", "NO"}, {"title", "varchar(160)", "NO"},
			{"platform", "varchar(24)", "NO"}, {"content_type", "varchar(40)", "NO"}, {"planned_date", "date", "NO"},
			{"status", "varchar(20)", "NO"}, {"note", "varchar(500)", "NO"}, {"entered_by", "bigint unsigned", "NO"},
		},
	}
	for table, columns := range want {
		rows, err := conn.QueryContext(ctx, `SELECT COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=? ORDER BY ORDINAL_POSITION`, table)
		if err != nil {
			return fmt.Errorf("inspect v26 table %s: %w", table, err)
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
				return fmt.Errorf("v26 %s column %d mismatch: found %v", table, found, got)
			}
			found++
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		if found != len(columns) {
			return fmt.Errorf("v26 %s column count mismatch: found %d, expected %d", table, found, len(columns))
		}
	}
	return nil
}
