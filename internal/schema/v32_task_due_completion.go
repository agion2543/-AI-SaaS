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
	TaskDueCompletionV32Version  = "schema-v32-task-due-completion-20261227"
	TaskDueCompletionV32Checksum = "4e3f95723ca631ebfeba83239bcbbd4670ba7a9556869fe88369d0e426df6d85"
)

var taskDueCompletionV32NewColumns = []schemaColumn{
	{table: "ai_suggestion_executions", column: "due_at"},
	{table: "ai_suggestion_executions", column: "completion_note"},
}

// taskDueCompletionV32Statements adds the batch-D task deadline and
// merchant completion-result columns to the existing task store.
// Purely additive: existing rows get due_at NULL and an empty note;
// no status is changed and overdue never auto-transitions a task.
var taskDueCompletionV32Statements = []string{
	"ALTER TABLE `ai_suggestion_executions` ADD COLUMN `due_at` datetime(3) DEFAULT NULL, ADD COLUMN `completion_note` varchar(1000) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT ''",
}

func validateTaskDueCompletionV32Definition() error {
	material := append([]string{TaskDueCompletionV32Version}, taskDueCompletionV32Statements...)
	sum := sha256.Sum256([]byte(strings.Join(material, "\n")))
	if got := fmt.Sprintf("%x", sum); got != TaskDueCompletionV32Checksum {
		return fmt.Errorf("task due completion v32 checksum mismatch: definition %s, expected %s", got, TaskDueCompletionV32Checksum)
	}
	return nil
}

func ApplyTaskDueCompletionV32(ctx context.Context, db *sql.DB) (Result, error) {
	base, v2, v3, v4, v5, v6, v7, v8, v9, err := loadV26Deps()
	if err != nil {
		return "", err
	}
	if err := validateTaskDueCompletionV32Definition(); err != nil {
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
	if err := verifyManagedSchemaV31(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err == nil {
		if err := applyTaskDueCompletionV32(ctx, conn, base, v2, v7, v8, v9); err != nil {
			return "", err
		}
		return ResultApplied, nil
	}
	if err := verifyManagedSchemaV32(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err != nil {
		return "", fmt.Errorf("refusing non-exact managed schema for v32 task due completion migration: %w", err)
	}
	return ResultAlready, nil
}

func taskDueCompletionV31Fingerprint(ctx context.Context, conn *sql.Conn) (string, error) {
	return schemaFingerprintExcludingColumns(ctx, conn, nil, nil, taskDueCompletionV32NewColumns)
}

func applyTaskDueCompletionV32(ctx context.Context, conn *sql.Conn, base baselineDefinition, v2 incrementalMigrationDefinition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if _, err := conn.ExecContext(ctx, `INSERT INTO `+ledgerTable+` (version, checksum, state) VALUES (?, ?, 'applying')`, TaskDueCompletionV32Version, TaskDueCompletionV32Checksum); err != nil {
		return fmt.Errorf("record v32 task due completion migration start: %w", err)
	}
	for i, statement := range taskDueCompletionV32Statements {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("apply v32 task due completion change %d (v32 ledger remains incomplete): %w", i+1, err)
		}
	}
	if err := verifyTaskDueCompletionV32Columns(ctx, conn); err != nil {
		return fmt.Errorf("verify v32 task due completion columns (v32 ledger remains incomplete): %w", err)
	}
	objects, err := inspectObjects(ctx, conn)
	if err != nil {
		return err
	}
	if err := verifyObjectInventoryV31(objects, base, v2, v7, v8, v9); err != nil {
		return fmt.Errorf("post-apply v32 inventory verification failed (v32 ledger remains incomplete): %w", err)
	}
	v31Fingerprint, err := taskDueCompletionV31Fingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("compute immutable v31 schema fingerprint during v32 migration: %w", err)
	}
	var storedV31 string
	if err := conn.QueryRowContext(ctx, "SELECT schema_fingerprint FROM "+ledgerTable+" WHERE version=? AND checksum=? AND state='applied'", MerchantMonthlyGoalV31Version, MerchantMonthlyGoalV31Checksum).Scan(&storedV31); err != nil {
		return fmt.Errorf("read immutable v31 schema fingerprint during v32 migration: %w", err)
	}
	if storedV31 != v31Fingerprint {
		return fmt.Errorf("refusing v31 schema drift during v32 migration: stored %s, actual %s", storedV31, v31Fingerprint)
	}
	fingerprint, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("compute v32 installed schema fingerprint: %w", err)
	}
	result, err := conn.ExecContext(ctx, `UPDATE `+ledgerTable+` SET state='applied', schema_fingerprint=?, applied_at=CURRENT_TIMESTAMP WHERE version=? AND checksum=? AND state='applying'`, fingerprint, TaskDueCompletionV32Version, TaskDueCompletionV32Checksum)
	if err != nil {
		return fmt.Errorf("complete v32 schema version ledger: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("verify v32 schema version ledger update: %w", err)
	}
	if rows != 1 {
		return errors.New("v32 schema version ledger did not transition exactly once; it remains incomplete")
	}
	return nil
}

func verifyManagedSchemaV32(ctx context.Context, conn *sql.Conn, objects schemaObjects, base baselineDefinition, v2 incrementalMigrationDefinition, v3 adminAuthV3Definition, v4 otpSafetyV4Definition, v5 emailOTPSafetyV5Definition, v6 wholesaleRetailV6Definition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if err := verifyTaskDueCompletionV32Columns(ctx, conn); err != nil {
		return err
	}
	if err := verifyObjectInventoryV31(objects, base, v2, v7, v8, v9); err != nil {
		return err
	}
	rows, err := conn.QueryContext(ctx, "SELECT version, checksum, state, schema_fingerprint FROM "+ledgerTable+" ORDER BY version")
	if err != nil {
		return fmt.Errorf("read v32 schema version ledger: %w", err)
	}
	type ledgerEntry struct {
		version, checksum, state string
		fingerprint              sql.NullString
	}
	entries := make([]ledgerEntry, 0, 32)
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
	if len(entries) != 32 {
		return fmt.Errorf("refusing v32 ledger with %d rows; expected exactly immutable v1-v32 rows", len(entries))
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
		{AIRequestIdempotencyV29Version, AIRequestIdempotencyV29Checksum},
		{PartnerFeedbackV30Version, PartnerFeedbackV30Checksum},
		{MerchantMonthlyGoalV31Version, MerchantMonthlyGoalV31Checksum},
		{TaskDueCompletionV32Version, TaskDueCompletionV32Checksum},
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
	v31Actual, err := taskDueCompletionV31Fingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("verify v31 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[MerchantMonthlyGoalV31Version].fingerprint.String; stored != v31Actual {
		return fmt.Errorf("refusing v31 schema drift: stored fingerprint %s, actual %s", stored, v31Actual)
	}
	actual, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("verify v32 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[TaskDueCompletionV32Version].fingerprint.String; stored != actual {
		return fmt.Errorf("refusing v32 schema drift: stored fingerprint %s, actual %s", stored, actual)
	}
	return nil
}

func verifyTaskDueCompletionV32Columns(ctx context.Context, conn *sql.Conn) error {
	want := map[string][2]string{
		"due_at": {"datetime(3)", "YES"}, "completion_note": {"varchar(1000)", "NO"},
	}
	rows, err := conn.QueryContext(ctx, `SELECT COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='ai_suggestion_executions' AND COLUMN_NAME IN ('due_at','completion_note')`)
	if err != nil {
		return fmt.Errorf("inspect v32 task columns: %w", err)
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
			return fmt.Errorf("v32 column %s mismatch: found %v, expected %v", name, got, want[name])
		}
		found++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if found != len(want) {
		return fmt.Errorf("v32 task column count mismatch: found %d, expected %d", found, len(want))
	}
	return nil
}
