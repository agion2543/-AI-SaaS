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
	TableAddDishesV20Version  = "schema-v20-table-add-dishes-20261203"
	TableAddDishesV20Checksum = "6ecb5f2ae5a34d1179740e236561f861bfe3340a9c5737e58057bc88f7fb9ef3"
)

// tableAddDishesV20NewColumns lists the columns v20 appends, so the stored
// v19 fingerprint can be re-verified by excluding exactly these columns.
var tableAddDishesV20NewColumns = []schemaColumn{
	{table: "table_sessions", column: "cycle_no"},
	{table: "table_order_details", column: "cycle_no"},
}

// tableAddDishesV20Statements adds occupancy-cycle tracking for dining
// add-dishes rounds. Existing sessions start at cycle 1. Only each session's
// current checkout detail is backfilled into that cycle; older historical
// details keep cycle 0 and therefore never pollute the current party's
// table-board totals. Retained carts on non-open sessions are the submitted
// round under the old model, so they are cleared; open carts are untouched.
var tableAddDishesV20Statements = []string{
	"ALTER TABLE `table_sessions` ADD COLUMN `cycle_no` bigint unsigned NOT NULL DEFAULT 1",
	"ALTER TABLE `table_order_details` ADD COLUMN `cycle_no` bigint unsigned NOT NULL DEFAULT 0",
	"UPDATE `table_order_details` d JOIN `table_sessions` s ON s.`id` = d.`session_id` AND s.`checkout_order_id` = d.`order_id` SET d.`cycle_no` = s.`cycle_no`",
	"DELETE c FROM `table_cart_items` c JOIN `table_sessions` s ON s.`id` = c.`session_id` WHERE s.`status` <> 'open'",
}

func validateTableAddDishesV20Definition() error {
	material := append([]string{TableAddDishesV20Version}, tableAddDishesV20Statements...)
	sum := sha256.Sum256([]byte(strings.Join(material, "\n")))
	if got := fmt.Sprintf("%x", sum); got != TableAddDishesV20Checksum {
		return fmt.Errorf("table add dishes v20 checksum mismatch: definition %s, expected %s", got, TableAddDishesV20Checksum)
	}
	return nil
}

// ApplyTableAddDishesV20 appends occupancy-cycle columns on an exact managed
// v19 schema. It creates no tables, indexes or constraints.
func ApplyTableAddDishesV20(ctx context.Context, db *sql.DB) (Result, error) {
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
	if err := validateTableAddDishesV20Definition(); err != nil {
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
	if err := verifyManagedSchemaV19(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err == nil {
		if err := applyTableAddDishesV20(ctx, conn, base, v2, v7, v8, v9); err != nil {
			return "", err
		}
		return ResultApplied, nil
	}
	if err := verifyManagedSchemaV20(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err != nil {
		return "", fmt.Errorf("refusing non-exact managed schema for v20 table add dishes migration: %w", err)
	}
	return ResultAlready, nil
}

func applyTableAddDishesV20(ctx context.Context, conn *sql.Conn, base baselineDefinition, v2 incrementalMigrationDefinition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if _, err := conn.ExecContext(ctx, `INSERT INTO `+ledgerTable+` (version, checksum, state) VALUES (?, ?, 'applying')`, TableAddDishesV20Version, TableAddDishesV20Checksum); err != nil {
		return fmt.Errorf("record v20 table add dishes migration start: %w", err)
	}
	for i, statement := range tableAddDishesV20Statements {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("apply v20 table add dishes change %d (v20 ledger remains incomplete): %w", i+1, err)
		}
	}
	if err := verifyTableAddDishesV20Columns(ctx, conn); err != nil {
		return fmt.Errorf("verify v20 table add dishes columns (v20 ledger remains incomplete): %w", err)
	}
	if err := verifyTableBoardStatesV19Constraint(ctx, conn); err != nil {
		return fmt.Errorf("verify v19 table-session constraint during v20 migration (v20 ledger remains incomplete): %w", err)
	}
	objects, err := inspectObjects(ctx, conn)
	if err != nil {
		return err
	}
	if err := verifyObjectInventoryV18(objects, base, v2, v7, v8, v9); err != nil {
		return fmt.Errorf("post-apply v20 inventory verification failed (v20 ledger remains incomplete): %w", err)
	}
	v19Fingerprint, err := schemaFingerprintExcludingColumns(ctx, conn, nil, nil, tableAddDishesV20NewColumns)
	if err != nil {
		return fmt.Errorf("compute immutable v19 schema fingerprint during v20 migration: %w", err)
	}
	var storedV19 string
	if err := conn.QueryRowContext(ctx, "SELECT schema_fingerprint FROM "+ledgerTable+" WHERE version=? AND checksum=? AND state='applied'", TableBoardStatesV19Version, TableBoardStatesV19Checksum).Scan(&storedV19); err != nil {
		return fmt.Errorf("read immutable v19 schema fingerprint during v20 migration: %w", err)
	}
	if storedV19 != v19Fingerprint {
		return fmt.Errorf("refusing v19 schema drift during v20 migration: stored %s, actual %s", storedV19, v19Fingerprint)
	}
	fingerprint, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("compute v20 installed schema fingerprint: %w", err)
	}
	result, err := conn.ExecContext(ctx, `UPDATE `+ledgerTable+` SET state='applied', schema_fingerprint=?, applied_at=CURRENT_TIMESTAMP WHERE version=? AND checksum=? AND state='applying'`, fingerprint, TableAddDishesV20Version, TableAddDishesV20Checksum)
	if err != nil {
		return fmt.Errorf("complete v20 schema version ledger: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("verify v20 schema version ledger update: %w", err)
	}
	if rows != 1 {
		return errors.New("v20 schema version ledger did not transition exactly once; it remains incomplete")
	}
	return nil
}

func verifyManagedSchemaV20(ctx context.Context, conn *sql.Conn, objects schemaObjects, base baselineDefinition, v2 incrementalMigrationDefinition, v3 adminAuthV3Definition, v4 otpSafetyV4Definition, v5 emailOTPSafetyV5Definition, v6 wholesaleRetailV6Definition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if err := verifyTableBoardStatesV19Constraint(ctx, conn); err != nil {
		return err
	}
	if err := verifyTableAddDishesV20Columns(ctx, conn); err != nil {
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
		return fmt.Errorf("read v20 schema version ledger: %w", err)
	}
	type ledgerEntry struct {
		version, checksum, state string
		fingerprint              sql.NullString
	}
	entries := make([]ledgerEntry, 0, 20)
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
	if len(entries) != 20 {
		return fmt.Errorf("refusing v20 ledger with %d rows; expected exactly immutable v1-v20 rows", len(entries))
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
	v19Actual, err := schemaFingerprintExcludingColumns(ctx, conn, nil, nil, tableAddDishesV20NewColumns)
	if err != nil {
		return fmt.Errorf("verify v19 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[TableBoardStatesV19Version].fingerprint.String; stored != v19Actual {
		return fmt.Errorf("refusing v19 schema drift: stored fingerprint %s, actual %s", stored, v19Actual)
	}
	actual, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("verify v20 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[TableAddDishesV20Version].fingerprint.String; stored != actual {
		return fmt.Errorf("refusing v20 schema drift: stored fingerprint %s, actual %s", stored, actual)
	}
	_ = v6
	return nil
}

func verifyTableAddDishesV20Columns(ctx context.Context, conn *sql.Conn) error {
	type columnSpec struct {
		columnType, nullable, defaultValue string
	}
	want := map[string]columnSpec{
		"table_sessions.cycle_no":      {columnType: "bigint unsigned", nullable: "NO", defaultValue: "1"},
		"table_order_details.cycle_no": {columnType: "bigint unsigned", nullable: "NO", defaultValue: "0"},
	}
	rows, err := conn.QueryContext(ctx, `SELECT TABLE_NAME, COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE, COALESCE(CAST(COLUMN_DEFAULT AS CHAR), '<NULL>')
		FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA=DATABASE() AND ((TABLE_NAME='table_sessions' AND COLUMN_NAME='cycle_no') OR (TABLE_NAME='table_order_details' AND COLUMN_NAME='cycle_no'))
		ORDER BY TABLE_NAME, COLUMN_NAME`)
	if err != nil {
		return fmt.Errorf("inspect v20 cycle columns: %w", err)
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
			return fmt.Errorf("v20 column %s mismatch: found %+v, expected %+v", key, got, expected)
		}
		found++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if found != len(want) {
		return fmt.Errorf("v20 cycle column count mismatch: found %d, expected %d", found, len(want))
	}
	return nil
}
