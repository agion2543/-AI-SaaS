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
	AnalyticsDedupeV23Version  = "schema-v23-analytics-dedupe-20261205"
	AnalyticsDedupeV23Checksum = "147db4816215389aa2690d16a691b2839301e5dfbed331548a3907e7150d93a2"
)

var analyticsDedupeV23NewTables = []string{"merchant_analytics_dedupe"}

// analyticsDedupeV23Statements creates the atomic dedupe table for
// exposure-type merchant analytics events. The primary key is the
// merchant/event/source/Beijing-day dedupe key, so concurrent duplicate
// impressions collapse on insert instead of racing a check-then-write.
var analyticsDedupeV23Statements = []string{
	"CREATE TABLE `merchant_analytics_dedupe` (\n\t\t\t\t`dedupe_key` varchar(191) COLLATE utf8mb4_unicode_ci NOT NULL,\n\t\t\t\t`merchant_id` bigint unsigned NOT NULL,\n\t\t\t\t`event` varchar(60) COLLATE utf8mb4_unicode_ci NOT NULL,\n\t\t\t\t`source` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,\n\t\t\t\t`day` date NOT NULL,\n\t\t\t\t`created_at` datetime(3) NOT NULL,\n\t\t\t\tPRIMARY KEY (`dedupe_key`),\n\t\t\t\tKEY `idx_merchant_analytics_dedupe_merchant_id` (`merchant_id`)\n\t\t\t) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci",
}

func validateAnalyticsDedupeV23Definition() error {
	material := append([]string{AnalyticsDedupeV23Version}, analyticsDedupeV23Statements...)
	sum := sha256.Sum256([]byte(strings.Join(material, "\n")))
	if got := fmt.Sprintf("%x", sum); got != AnalyticsDedupeV23Checksum {
		return fmt.Errorf("analytics dedupe v23 checksum mismatch: definition %s, expected %s", got, AnalyticsDedupeV23Checksum)
	}
	return nil
}

func loadV23Deps() (baselineDefinition, incrementalMigrationDefinition, adminAuthV3Definition, otpSafetyV4Definition, emailOTPSafetyV5Definition, wholesaleRetailV6Definition, platformExpensesV7Definition, platformExpenseReversalsV8Definition, tableOrderingV9Definition, error) {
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

// ApplyAnalyticsDedupeV23 creates merchant_analytics_dedupe on an exact
// managed v22 schema.
func ApplyAnalyticsDedupeV23(ctx context.Context, db *sql.DB) (Result, error) {
	base, v2, v3, v4, v5, v6, v7, v8, v9, err := loadV23Deps()
	if err != nil {
		return "", err
	}
	if err := validateAnalyticsDedupeV23Definition(); err != nil {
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
	if err := verifyManagedSchemaV22(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err == nil {
		if err := applyAnalyticsDedupeV23(ctx, conn, base, v2, v7, v8, v9); err != nil {
			return "", err
		}
		return ResultApplied, nil
	}
	if err := verifyManagedSchemaV23(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err != nil {
		return "", fmt.Errorf("refusing non-exact managed schema for v23 analytics dedupe migration: %w", err)
	}
	return ResultAlready, nil
}

func verifyObjectInventoryV23(objects schemaObjects, base baselineDefinition, v2 incrementalMigrationDefinition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	filtered := objects
	for _, name := range analyticsDedupeV23NewTables {
		if !containsSchemaName(objects.tables, name) {
			return fmt.Errorf("v23 table %q is missing", name)
		}
		filtered.tables = removeSchemaName(filtered.tables, name)
	}
	return verifyObjectInventoryV18(filtered, base, v2, v7, v8, v9)
}

func applyAnalyticsDedupeV23(ctx context.Context, conn *sql.Conn, base baselineDefinition, v2 incrementalMigrationDefinition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if _, err := conn.ExecContext(ctx, `INSERT INTO `+ledgerTable+` (version, checksum, state) VALUES (?, ?, 'applying')`, AnalyticsDedupeV23Version, AnalyticsDedupeV23Checksum); err != nil {
		return fmt.Errorf("record v23 analytics dedupe migration start: %w", err)
	}
	for i, statement := range analyticsDedupeV23Statements {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("apply v23 analytics dedupe change %d (v23 ledger remains incomplete): %w", i+1, err)
		}
	}
	if err := verifyAnalyticsDedupeV23Table(ctx, conn); err != nil {
		return fmt.Errorf("verify v23 analytics dedupe table (v23 ledger remains incomplete): %w", err)
	}
	objects, err := inspectObjects(ctx, conn)
	if err != nil {
		return err
	}
	if err := verifyObjectInventoryV23(objects, base, v2, v7, v8, v9); err != nil {
		return fmt.Errorf("post-apply v23 inventory verification failed (v23 ledger remains incomplete): %w", err)
	}
	v22Fingerprint, err := schemaFingerprintExcludingColumns(ctx, conn, analyticsDedupeV23NewTables, nil, nil)
	if err != nil {
		return fmt.Errorf("compute immutable v22 schema fingerprint during v23 migration: %w", err)
	}
	var storedV22 string
	if err := conn.QueryRowContext(ctx, "SELECT schema_fingerprint FROM "+ledgerTable+" WHERE version=? AND checksum=? AND state='applied'", CouponLockChannelV22Version, CouponLockChannelV22Checksum).Scan(&storedV22); err != nil {
		return fmt.Errorf("read immutable v22 schema fingerprint during v23 migration: %w", err)
	}
	if storedV22 != v22Fingerprint {
		return fmt.Errorf("refusing v22 schema drift during v23 migration: stored %s, actual %s", storedV22, v22Fingerprint)
	}
	fingerprint, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("compute v23 installed schema fingerprint: %w", err)
	}
	result, err := conn.ExecContext(ctx, `UPDATE `+ledgerTable+` SET state='applied', schema_fingerprint=?, applied_at=CURRENT_TIMESTAMP WHERE version=? AND checksum=? AND state='applying'`, fingerprint, AnalyticsDedupeV23Version, AnalyticsDedupeV23Checksum)
	if err != nil {
		return fmt.Errorf("complete v23 schema version ledger: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("verify v23 schema version ledger update: %w", err)
	}
	if rows != 1 {
		return errors.New("v23 schema version ledger did not transition exactly once; it remains incomplete")
	}
	return nil
}

func verifyManagedSchemaV23(ctx context.Context, conn *sql.Conn, objects schemaObjects, base baselineDefinition, v2 incrementalMigrationDefinition, v3 adminAuthV3Definition, v4 otpSafetyV4Definition, v5 emailOTPSafetyV5Definition, v6 wholesaleRetailV6Definition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if err := verifyAnalyticsDedupeV23Table(ctx, conn); err != nil {
		return err
	}
	if err := verifyObjectInventoryV23(objects, base, v2, v7, v8, v9); err != nil {
		return err
	}
	rows, err := conn.QueryContext(ctx, "SELECT version, checksum, state, schema_fingerprint FROM "+ledgerTable+" ORDER BY version")
	if err != nil {
		return fmt.Errorf("read v23 schema version ledger: %w", err)
	}
	type ledgerEntry struct {
		version, checksum, state string
		fingerprint              sql.NullString
	}
	entries := make([]ledgerEntry, 0, 23)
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
	if len(entries) != 23 {
		return fmt.Errorf("refusing v23 ledger with %d rows; expected exactly immutable v1-v23 rows", len(entries))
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
	v22Actual, err := schemaFingerprintExcludingColumns(ctx, conn, analyticsDedupeV23NewTables, nil, nil)
	if err != nil {
		return fmt.Errorf("verify v22 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[CouponLockChannelV22Version].fingerprint.String; stored != v22Actual {
		return fmt.Errorf("refusing v22 schema drift: stored fingerprint %s, actual %s", stored, v22Actual)
	}
	actual, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("verify v23 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[AnalyticsDedupeV23Version].fingerprint.String; stored != actual {
		return fmt.Errorf("refusing v23 schema drift: stored fingerprint %s, actual %s", stored, actual)
	}
	return nil
}

func verifyAnalyticsDedupeV23Table(ctx context.Context, conn *sql.Conn) error {
	rows, err := conn.QueryContext(ctx, `SELECT COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='merchant_analytics_dedupe' ORDER BY ORDINAL_POSITION`)
	if err != nil {
		return fmt.Errorf("inspect v23 analytics dedupe table: %w", err)
	}
	defer rows.Close()
	want := [][3]string{
		{"dedupe_key", "varchar(191)", "NO"},
		{"merchant_id", "bigint unsigned", "NO"},
		{"event", "varchar(60)", "NO"},
		{"source", "varchar(80)", "NO"},
		{"day", "date", "NO"},
		{"created_at", "datetime(3)", "NO"},
	}
	found := 0
	for rows.Next() {
		var got [3]string
		if err := rows.Scan(&got[0], &got[1], &got[2]); err != nil {
			return err
		}
		if found >= len(want) || got != want[found] {
			return fmt.Errorf("v23 merchant_analytics_dedupe column %d mismatch: found %v", found, got)
		}
		found++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if found != len(want) {
		return fmt.Errorf("v23 merchant_analytics_dedupe column count mismatch: found %d, expected %d", found, len(want))
	}
	var pk string
	if err := conn.QueryRowContext(ctx, `SELECT GROUP_CONCAT(COLUMN_NAME ORDER BY SEQ_IN_INDEX) FROM information_schema.STATISTICS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='merchant_analytics_dedupe' AND INDEX_NAME='PRIMARY'`).Scan(&pk); err != nil {
		return fmt.Errorf("inspect v23 analytics dedupe primary key: %w", err)
	}
	if pk != "dedupe_key" {
		return fmt.Errorf("v23 merchant_analytics_dedupe primary key mismatch: %q", pk)
	}
	return nil
}
