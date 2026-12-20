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
	AIRequestIdempotencyV29Version  = "schema-v29-ai-request-idempotency-20261220"
	AIRequestIdempotencyV29Checksum = "3fb3051cce6ddf0dd52d518ddf64c26a8568d7ec5999a2dafa606cbb0aeab51e"
)

var aiRequestIdempotencyV29NewTables = []string{}

var aiRequestIdempotencyV29NewColumns = []schemaColumn{
	{table: "merchant_ai_usage_logs", column: "request_key"},
	{table: "merchant_ai_usage_logs", column: "content_hash"},
	{table: "merchant_ai_usage_logs", column: "status"},
	{table: "merchant_ai_usage_logs", column: "result_text"},
}

// aiRequestIdempotencyV29Statements adds the append-only structured
// payment-mark event table plus the three current-cycle projection
// columns on orders. Historical orders keep cycle 0 / empty projection:
// no source status is guessed from operation logs and no event is
// backfilled, so legacy payment_confirming orders keep only the
// merchant confirm-payment exit.
var aiRequestIdempotencyV29Statements = []string{
	"ALTER TABLE `merchant_ai_usage_logs` ADD COLUMN `request_key` varchar(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL, ADD COLUMN `content_hash` char(64) COLLATE utf8mb4_unicode_ci DEFAULT NULL, ADD COLUMN `status` varchar(16) COLLATE utf8mb4_unicode_ci DEFAULT NULL, ADD COLUMN `result_text` text COLLATE utf8mb4_unicode_ci",
	"ALTER TABLE `merchant_ai_usage_logs` ADD UNIQUE KEY `uk_ai_usage_idempotency` (`merchant_id`,`user_id`,`scenario`,`request_key`)",
}

func validateAIRequestIdempotencyV29Definition() error {
	material := append([]string{AIRequestIdempotencyV29Version}, aiRequestIdempotencyV29Statements...)
	sum := sha256.Sum256([]byte(strings.Join(material, "\n")))
	if got := fmt.Sprintf("%x", sum); got != AIRequestIdempotencyV29Checksum {
		return fmt.Errorf("ai request idempotency v29 checksum mismatch: definition %s, expected %s", got, AIRequestIdempotencyV29Checksum)
	}
	return nil
}

// ApplyAIRequestIdempotencyV29 creates the payment-mark event table and
// order projection columns on an exact managed v28 schema. Fresh
// installs reach it through the same ApplyLatest step chain, so new
// and upgraded databases share this single v28 definition.
func ApplyAIRequestIdempotencyV29(ctx context.Context, db *sql.DB) (Result, error) {
	base, v2, v3, v4, v5, v6, v7, v8, v9, err := loadV26Deps()
	if err != nil {
		return "", err
	}
	if err := validateAIRequestIdempotencyV29Definition(); err != nil {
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
	if err := verifyManagedSchemaV28(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err == nil {
		if err := applyAIRequestIdempotencyV29(ctx, conn, base, v2, v7, v8, v9); err != nil {
			return "", err
		}
		return ResultApplied, nil
	}
	if err := verifyManagedSchemaV29(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err != nil {
		return "", fmt.Errorf("refusing non-exact managed schema for v29 ai request idempotency migration: %w", err)
	}
	return ResultAlready, nil
}

func verifyObjectInventoryV29(objects schemaObjects, base baselineDefinition, v2 incrementalMigrationDefinition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	filtered := objects
	for _, name := range aiRequestIdempotencyV29NewTables {
		if !containsSchemaName(objects.tables, name) {
			return fmt.Errorf("v29 table %q is missing", name)
		}
		filtered.tables = removeSchemaName(filtered.tables, name)
	}
	return verifyObjectInventoryV28(filtered, base, v2, v7, v8, v9)
}

// aiRequestIdempotencyV28Fingerprint recomputes the immutable v27
// fingerprint on a v29 schema by excluding the new table, the three
// projection columns, and the expiry index.
func aiRequestIdempotencyV28Fingerprint(ctx context.Context, conn *sql.Conn) (string, error) {
	return schemaFingerprintFilteredIndexes(ctx, conn, aiRequestIdempotencyV29NewTables, nil, aiRequestIdempotencyV29NewColumns, []schemaIndex{{table: "merchant_ai_usage_logs", name: "uk_ai_usage_idempotency"}})
}

func applyAIRequestIdempotencyV29(ctx context.Context, conn *sql.Conn, base baselineDefinition, v2 incrementalMigrationDefinition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if _, err := conn.ExecContext(ctx, `INSERT INTO `+ledgerTable+` (version, checksum, state) VALUES (?, ?, 'applying')`, AIRequestIdempotencyV29Version, AIRequestIdempotencyV29Checksum); err != nil {
		return fmt.Errorf("record v29 ai request idempotency migration start: %w", err)
	}
	for i, statement := range aiRequestIdempotencyV29Statements {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("apply v29 ai request idempotency change %d (v29 ledger remains incomplete): %w", i+1, err)
		}
	}
	if err := verifyAIRequestIdempotencyV29Columns(ctx, conn); err != nil {
		return fmt.Errorf("verify v29 ai request idempotency columns (v29 ledger remains incomplete): %w", err)
	}
	objects, err := inspectObjects(ctx, conn)
	if err != nil {
		return err
	}
	if err := verifyObjectInventoryV29(objects, base, v2, v7, v8, v9); err != nil {
		return fmt.Errorf("post-apply v28 inventory verification failed (v29 ledger remains incomplete): %w", err)
	}
	v28Fingerprint, err := aiRequestIdempotencyV28Fingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("compute immutable v28 schema fingerprint during v28 migration: %w", err)
	}
	var storedV28 string
	if err := conn.QueryRowContext(ctx, "SELECT schema_fingerprint FROM "+ledgerTable+" WHERE version=? AND checksum=? AND state='applied'", PaymentMarkEventsV28Version, PaymentMarkEventsV28Checksum).Scan(&storedV28); err != nil {
		return fmt.Errorf("read immutable v28 schema fingerprint during v28 migration: %w", err)
	}
	if storedV28 != v28Fingerprint {
		return fmt.Errorf("refusing v28 schema drift during v28 migration: stored %s, actual %s", storedV28, v28Fingerprint)
	}
	fingerprint, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("compute v29 installed schema fingerprint: %w", err)
	}
	result, err := conn.ExecContext(ctx, `UPDATE `+ledgerTable+` SET state='applied', schema_fingerprint=?, applied_at=CURRENT_TIMESTAMP WHERE version=? AND checksum=? AND state='applying'`, fingerprint, AIRequestIdempotencyV29Version, AIRequestIdempotencyV29Checksum)
	if err != nil {
		return fmt.Errorf("complete v29 schema version ledger: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("verify v29 schema version ledger update: %w", err)
	}
	if rows != 1 {
		return errors.New("v29 schema version ledger did not transition exactly once; it remains incomplete")
	}
	return nil
}

func verifyManagedSchemaV29(ctx context.Context, conn *sql.Conn, objects schemaObjects, base baselineDefinition, v2 incrementalMigrationDefinition, v3 adminAuthV3Definition, v4 otpSafetyV4Definition, v5 emailOTPSafetyV5Definition, v6 wholesaleRetailV6Definition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if err := verifyAIRequestIdempotencyV29Columns(ctx, conn); err != nil {
		return err
	}
	if err := verifyObjectInventoryV29(objects, base, v2, v7, v8, v9); err != nil {
		return err
	}
	rows, err := conn.QueryContext(ctx, "SELECT version, checksum, state, schema_fingerprint FROM "+ledgerTable+" ORDER BY version")
	if err != nil {
		return fmt.Errorf("read v29 schema version ledger: %w", err)
	}
	type ledgerEntry struct {
		version, checksum, state string
		fingerprint              sql.NullString
	}
	entries := make([]ledgerEntry, 0, 29)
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
	if len(entries) != 29 {
		return fmt.Errorf("refusing v29 ledger with %d rows; expected exactly immutable v1-v29 rows", len(entries))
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
		{PaymentMarkEventsV28Version, PaymentMarkEventsV28Checksum},
		{AIRequestIdempotencyV29Version, AIRequestIdempotencyV29Checksum},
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
	v28Actual, err := aiRequestIdempotencyV28Fingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("verify v28 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[PaymentMarkEventsV28Version].fingerprint.String; stored != v28Actual {
		return fmt.Errorf("refusing v28 schema drift: stored fingerprint %s, actual %s", stored, v28Actual)
	}
	actual, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("verify v29 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[AIRequestIdempotencyV29Version].fingerprint.String; stored != actual {
		return fmt.Errorf("refusing v29 schema drift: stored fingerprint %s, actual %s", stored, actual)
	}
	return nil
}

func verifyAIRequestIdempotencyV29Columns(ctx context.Context, conn *sql.Conn) error {
	want := map[string][2]string{
		"request_key": {"varchar(64)", "YES"},
		"content_hash": {"char(64)", "YES"},
		"status": {"varchar(16)", "YES"},
		"result_text": {"text", "YES"},
	}
	rows, err := conn.QueryContext(ctx, `SELECT COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='merchant_ai_usage_logs' AND COLUMN_NAME IN ('request_key','content_hash','status','result_text')`)
	if err != nil {
		return fmt.Errorf("inspect v29 usage columns: %w", err)
	}
	defer rows.Close()
	found := 0
	for rows.Next() {
		var name string
		var got [2]string
		if err := rows.Scan(&name, &got[0], &got[1]); err != nil {
			return err
		}
		if want[name] != got {
			return fmt.Errorf("v29 usage column %s mismatch: found %v, expected %v", name, got, want[name])
		}
		found++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if found != len(want) {
		return fmt.Errorf("v29 usage column count mismatch: found %d, expected %d", found, len(want))
	}
	return nil
}
