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
	LoginLockV21Version  = "schema-v21-login-lock-20261203"
	LoginLockV21Checksum = "e65a8cf8b0f8e2b709c97552966259a2b8924fa2f8f50ea60c47692060dd3935"
)

// loginLockV21NewColumns lists the columns v21 appends, so the stored v20
// fingerprint can be re-verified by excluding exactly these columns.
var loginLockV21NewColumns = []schemaColumn{
	{table: "users", column: "failed_login_attempts"},
	{table: "users", column: "last_failed_login_at"},
	{table: "users", column: "login_locked_until"},
	{table: "admin_users", column: "failed_login_attempts"},
	{table: "admin_users", column: "last_failed_login_at"},
	{table: "admin_users", column: "login_locked_until"},
}

// loginLockV21Statements adds persistent account-level password-login lock
// state for merchant/customer users and platform administrators. Existing
// accounts start unlocked with zero failures.
var loginLockV21Statements = []string{
	"ALTER TABLE `users` ADD COLUMN `failed_login_attempts` int unsigned NOT NULL DEFAULT 0",
	"ALTER TABLE `users` ADD COLUMN `last_failed_login_at` datetime(3) NULL",
	"ALTER TABLE `users` ADD COLUMN `login_locked_until` datetime(3) NULL",
	"ALTER TABLE `admin_users` ADD COLUMN `failed_login_attempts` int unsigned NOT NULL DEFAULT 0",
	"ALTER TABLE `admin_users` ADD COLUMN `last_failed_login_at` datetime(3) NULL",
	"ALTER TABLE `admin_users` ADD COLUMN `login_locked_until` datetime(3) NULL",
}

func validateLoginLockV21Definition() error {
	material := append([]string{LoginLockV21Version}, loginLockV21Statements...)
	sum := sha256.Sum256([]byte(strings.Join(material, "\n")))
	if got := fmt.Sprintf("%x", sum); got != LoginLockV21Checksum {
		return fmt.Errorf("login lock v21 checksum mismatch: definition %s, expected %s", got, LoginLockV21Checksum)
	}
	return nil
}

// ApplyLoginLockV21 appends login-lock columns on an exact managed v20
// schema. It creates no tables, indexes or constraints.
func ApplyLoginLockV21(ctx context.Context, db *sql.DB) (Result, error) {
	base, err := loadBaseline()
	if err != nil {
		return "", err
	}
	v2, err := loadManualReviewV2()
	if err != nil {
		return "", err
	}
	v3, err := loadAdminAuthV3()
	if err != nil {
		return "", err
	}
	v4, err := loadOTPSafetyV4()
	if err != nil {
		return "", err
	}
	v5, err := loadEmailOTPSafetyV5()
	if err != nil {
		return "", err
	}
	v6, err := loadWholesaleRetailV6()
	if err != nil {
		return "", err
	}
	v7, err := loadPlatformExpensesV7()
	if err != nil {
		return "", err
	}
	v8, err := loadPlatformExpenseReversalsV8()
	if err != nil {
		return "", err
	}
	v9, err := loadTableOrderingV9()
	if err != nil {
		return "", err
	}
	if err := validateLoginLockV21Definition(); err != nil {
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
	if err := verifyManagedSchemaV20(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err == nil {
		if err := applyLoginLockV21(ctx, conn, base, v2, v7, v8, v9); err != nil {
			return "", err
		}
		return ResultApplied, nil
	}
	if err := verifyManagedSchemaV21(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err != nil {
		return "", fmt.Errorf("refusing non-exact managed schema for v21 login lock migration: %w", err)
	}
	return ResultAlready, nil
}

func applyLoginLockV21(ctx context.Context, conn *sql.Conn, base baselineDefinition, v2 incrementalMigrationDefinition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if _, err := conn.ExecContext(ctx, `INSERT INTO `+ledgerTable+` (version, checksum, state) VALUES (?, ?, 'applying')`, LoginLockV21Version, LoginLockV21Checksum); err != nil {
		return fmt.Errorf("record v21 login lock migration start: %w", err)
	}
	for i, statement := range loginLockV21Statements {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("apply v21 login lock change %d (v21 ledger remains incomplete): %w", i+1, err)
		}
	}
	if err := verifyLoginLockV21Columns(ctx, conn); err != nil {
		return fmt.Errorf("verify v21 login lock columns (v21 ledger remains incomplete): %w", err)
	}
	if err := verifyTableAddDishesV20Columns(ctx, conn); err != nil {
		return fmt.Errorf("verify v20 table add dishes columns during v21 migration (v21 ledger remains incomplete): %w", err)
	}
	objects, err := inspectObjects(ctx, conn)
	if err != nil {
		return err
	}
	if err := verifyObjectInventoryV18(objects, base, v2, v7, v8, v9); err != nil {
		return fmt.Errorf("post-apply v21 inventory verification failed (v21 ledger remains incomplete): %w", err)
	}
	v20Fingerprint, err := schemaFingerprintExcludingColumns(ctx, conn, nil, nil, loginLockV21NewColumns)
	if err != nil {
		return fmt.Errorf("compute immutable v20 schema fingerprint during v21 migration: %w", err)
	}
	var storedV20 string
	if err := conn.QueryRowContext(ctx, "SELECT schema_fingerprint FROM "+ledgerTable+" WHERE version=? AND checksum=? AND state='applied'", TableAddDishesV20Version, TableAddDishesV20Checksum).Scan(&storedV20); err != nil {
		return fmt.Errorf("read immutable v20 schema fingerprint during v21 migration: %w", err)
	}
	if storedV20 != v20Fingerprint {
		return fmt.Errorf("refusing v20 schema drift during v21 migration: stored %s, actual %s", storedV20, v20Fingerprint)
	}
	fingerprint, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("compute v21 installed schema fingerprint: %w", err)
	}
	result, err := conn.ExecContext(ctx, `UPDATE `+ledgerTable+` SET state='applied', schema_fingerprint=?, applied_at=CURRENT_TIMESTAMP WHERE version=? AND checksum=? AND state='applying'`, fingerprint, LoginLockV21Version, LoginLockV21Checksum)
	if err != nil {
		return fmt.Errorf("complete v21 schema version ledger: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("verify v21 schema version ledger update: %w", err)
	}
	if rows != 1 {
		return errors.New("v21 schema version ledger did not transition exactly once; it remains incomplete")
	}
	return nil
}

func verifyManagedSchemaV21(ctx context.Context, conn *sql.Conn, objects schemaObjects, base baselineDefinition, v2 incrementalMigrationDefinition, v3 adminAuthV3Definition, v4 otpSafetyV4Definition, v5 emailOTPSafetyV5Definition, v6 wholesaleRetailV6Definition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if err := verifyTableBoardStatesV19Constraint(ctx, conn); err != nil {
		return err
	}
	if err := verifyTableAddDishesV20Columns(ctx, conn); err != nil {
		return err
	}
	if err := verifyLoginLockV21Columns(ctx, conn); err != nil {
		return err
	}
	if err := verifySupportTicketsV18Tables(ctx, conn); err != nil {
		return err
	}
	if err := verifyObjectInventoryV18(objects, base, v2, v7, v8, v9); err != nil {
		return err
	}
	rows, err := conn.QueryContext(ctx, "SELECT version, checksum, state, schema_fingerprint FROM "+ledgerTable+" ORDER BY version")
	if err != nil {
		return fmt.Errorf("read v21 schema version ledger: %w", err)
	}
	type ledgerEntry struct {
		version, checksum, state string
		fingerprint              sql.NullString
	}
	entries := make([]ledgerEntry, 0, 21)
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
	if len(entries) != 21 {
		return fmt.Errorf("refusing v21 ledger with %d rows; expected exactly immutable v1-v21 rows", len(entries))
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
	v20Actual, err := schemaFingerprintExcludingColumns(ctx, conn, nil, nil, loginLockV21NewColumns)
	if err != nil {
		return fmt.Errorf("verify v20 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[TableAddDishesV20Version].fingerprint.String; stored != v20Actual {
		return fmt.Errorf("refusing v20 schema drift: stored fingerprint %s, actual %s", stored, v20Actual)
	}
	actual, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("verify v21 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[LoginLockV21Version].fingerprint.String; stored != actual {
		return fmt.Errorf("refusing v21 schema drift: stored fingerprint %s, actual %s", stored, actual)
	}
	_ = v6
	return nil
}

func verifyLoginLockV21Columns(ctx context.Context, conn *sql.Conn) error {
	type columnSpec struct {
		columnType, nullable, defaultValue string
	}
	want := map[string]columnSpec{}
	for _, table := range []string{"users", "admin_users"} {
		want[table+".failed_login_attempts"] = columnSpec{columnType: "int unsigned", nullable: "NO", defaultValue: "0"}
		want[table+".last_failed_login_at"] = columnSpec{columnType: "datetime(3)", nullable: "YES", defaultValue: "<NULL>"}
		want[table+".login_locked_until"] = columnSpec{columnType: "datetime(3)", nullable: "YES", defaultValue: "<NULL>"}
	}
	rows, err := conn.QueryContext(ctx, `SELECT TABLE_NAME, COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE, COALESCE(CAST(COLUMN_DEFAULT AS CHAR), '<NULL>')
		FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME IN ('users','admin_users') AND COLUMN_NAME IN ('failed_login_attempts','last_failed_login_at','login_locked_until')
		ORDER BY TABLE_NAME, COLUMN_NAME`)
	if err != nil {
		return fmt.Errorf("inspect v21 login lock columns: %w", err)
	}
	defer rows.Close()
	found := 0
	for rows.Next() {
		var tableName, columnName string
		var got columnSpec
		if err := rows.Scan(&tableName, &columnName, &got.columnType, &got.nullable, &got.defaultValue); err != nil {
			return err
		}
		key := tableName + "." + columnName
		expected, ok := want[key]
		if !ok || got != expected {
			return fmt.Errorf("v21 column %s mismatch: found %+v, expected %+v", key, got, expected)
		}
		found++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if found != len(want) {
		return fmt.Errorf("v21 login lock column count mismatch: found %d, expected %d", found, len(want))
	}
	return nil
}
