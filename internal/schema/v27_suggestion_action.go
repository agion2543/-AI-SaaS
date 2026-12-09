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
	SuggestionActionV27Version  = "schema-v27-suggestion-action-20261209"
	SuggestionActionV27Checksum = "57d91b8d8b64ec6bc7c6a045d10e0fb91b9c41f2e165e76649a838c2597e461a"
)

var suggestionActionV27NewColumns = []schemaColumn{
	{table: "ai_suggestion_executions", column: "visibility"},
	{table: "ai_suggestion_executions", column: "evidence_snapshot"},
	{table: "ai_suggestion_executions", column: "evidence_period"},
	{table: "ai_suggestion_executions", column: "internal_note"},
	{table: "ai_suggestion_executions", column: "merchant_feedback"},
	{table: "ai_suggestion_executions", column: "published_at"},
	{table: "ai_suggestion_executions", column: "published_by"},
	{table: "ai_suggestion_executions", column: "adopted_at"},
	{table: "ai_suggestion_executions", column: "completed_at"},
}

// suggestionActionV27Statements adds action-card visibility/evidence/feedback
// columns. Existing rows default to merchant_visible, preserving exactly
// what merchants could already see; no historical row is batch-hidden or
// batch-published. New platform diagnoses are created internal_pending_review
// by the service layer and published only after manual review.
var suggestionActionV27Statements = []string{
	"ALTER TABLE `ai_suggestion_executions` ADD COLUMN `visibility` varchar(32) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'merchant_visible', ADD COLUMN `evidence_snapshot` varchar(2000) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '', ADD COLUMN `evidence_period` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '', ADD COLUMN `internal_note` varchar(1000) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '', ADD COLUMN `merchant_feedback` varchar(1000) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '', ADD COLUMN `published_at` datetime(3) DEFAULT NULL, ADD COLUMN `published_by` bigint unsigned NOT NULL DEFAULT 0, ADD COLUMN `adopted_at` datetime(3) DEFAULT NULL, ADD COLUMN `completed_at` datetime(3) DEFAULT NULL",
	"ALTER TABLE `ai_suggestion_executions` DROP CHECK `chk_ai_suggestion_executions_status`, ADD CONSTRAINT `chk_ai_suggestion_executions_status` CHECK (`status` IN ('pending','adopted','in_progress','completed','rejected','ignored','executed'))",
}

func validateSuggestionActionV27Definition() error {
	material := append([]string{SuggestionActionV27Version}, suggestionActionV27Statements...)
	sum := sha256.Sum256([]byte(strings.Join(material, "\n")))
	if got := fmt.Sprintf("%x", sum); got != SuggestionActionV27Checksum {
		return fmt.Errorf("suggestion action v27 checksum mismatch: definition %s, expected %s", got, SuggestionActionV27Checksum)
	}
	return nil
}

// ApplySuggestionActionV27 creates platform matrix tables on an exact
// managed v26 schema.
func ApplySuggestionActionV27(ctx context.Context, db *sql.DB) (Result, error) {
	base, v2, v3, v4, v5, v6, v7, v8, v9, err := loadV26Deps()
	if err != nil {
		return "", err
	}
	if err := validateSuggestionActionV27Definition(); err != nil {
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
	if err := verifyManagedSchemaV26(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err == nil {
		if err := applySuggestionActionV27(ctx, conn, base, v2, v7, v8, v9); err != nil {
			return "", err
		}
		return ResultApplied, nil
	}
	if err := verifyManagedSchemaV27(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err != nil {
		return "", fmt.Errorf("refusing non-exact managed schema for v27 suggestion action migration: %w", err)
	}
	return ResultAlready, nil
}

func applySuggestionActionV27(ctx context.Context, conn *sql.Conn, base baselineDefinition, v2 incrementalMigrationDefinition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if _, err := conn.ExecContext(ctx, `INSERT INTO `+ledgerTable+` (version, checksum, state) VALUES (?, ?, 'applying')`, SuggestionActionV27Version, SuggestionActionV27Checksum); err != nil {
		return fmt.Errorf("record v27 suggestion action migration start: %w", err)
	}
	for i, statement := range suggestionActionV27Statements {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("apply v27 suggestion action change %d (v27 ledger remains incomplete): %w", i+1, err)
		}
	}
	if err := verifySuggestionActionV27Columns(ctx, conn); err != nil {
		return fmt.Errorf("verify v27 suggestion action columns (v27 ledger remains incomplete): %w", err)
	}
	objects, err := inspectObjects(ctx, conn)
	if err != nil {
		return err
	}
	if err := verifyObjectInventoryV26(objects, base, v2, v7, v8, v9); err != nil {
		return fmt.Errorf("post-apply v27 inventory verification failed (v27 ledger remains incomplete): %w", err)
	}
	v26Fingerprint, err := schemaFingerprintExcludingColumns(ctx, conn, nil, nil, suggestionActionV27NewColumns)
	if err != nil {
		return fmt.Errorf("compute immutable v26 schema fingerprint during v27 migration: %w", err)
	}
	var storedV26 string
	if err := conn.QueryRowContext(ctx, "SELECT schema_fingerprint FROM "+ledgerTable+" WHERE version=? AND checksum=? AND state='applied'", PlatformMatrixV26Version, PlatformMatrixV26Checksum).Scan(&storedV26); err != nil {
		return fmt.Errorf("read immutable v26 schema fingerprint during v27 migration: %w", err)
	}
	if storedV26 != v26Fingerprint {
		return fmt.Errorf("refusing v26 schema drift during v27 migration: stored %s, actual %s", storedV26, v26Fingerprint)
	}
	fingerprint, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("compute v27 installed schema fingerprint: %w", err)
	}
	result, err := conn.ExecContext(ctx, `UPDATE `+ledgerTable+` SET state='applied', schema_fingerprint=?, applied_at=CURRENT_TIMESTAMP WHERE version=? AND checksum=? AND state='applying'`, fingerprint, SuggestionActionV27Version, SuggestionActionV27Checksum)
	if err != nil {
		return fmt.Errorf("complete v27 schema version ledger: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("verify v27 schema version ledger update: %w", err)
	}
	if rows != 1 {
		return errors.New("v27 schema version ledger did not transition exactly once; it remains incomplete")
	}
	return nil
}

func verifyManagedSchemaV27(ctx context.Context, conn *sql.Conn, objects schemaObjects, base baselineDefinition, v2 incrementalMigrationDefinition, v3 adminAuthV3Definition, v4 otpSafetyV4Definition, v5 emailOTPSafetyV5Definition, v6 wholesaleRetailV6Definition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if err := verifySuggestionActionV27Columns(ctx, conn); err != nil {
		return err
	}
	if err := verifyObjectInventoryV26(objects, base, v2, v7, v8, v9); err != nil {
		return err
	}
	rows, err := conn.QueryContext(ctx, "SELECT version, checksum, state, schema_fingerprint FROM "+ledgerTable+" ORDER BY version")
	if err != nil {
		return fmt.Errorf("read v27 schema version ledger: %w", err)
	}
	type ledgerEntry struct {
		version, checksum, state string
		fingerprint              sql.NullString
	}
	entries := make([]ledgerEntry, 0, 27)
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
	if len(entries) != 27 {
		return fmt.Errorf("refusing v27 ledger with %d rows; expected exactly immutable v1-v27 rows", len(entries))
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
		{SuggestionActionV27Version, SuggestionActionV27Checksum},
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
	v26Actual, err := schemaFingerprintExcludingColumns(ctx, conn, nil, nil, suggestionActionV27NewColumns)
	if err != nil {
		return fmt.Errorf("verify v26 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[PlatformMatrixV26Version].fingerprint.String; stored != v26Actual {
		return fmt.Errorf("refusing v26 schema drift: stored fingerprint %s, actual %s", stored, v26Actual)
	}
	actual, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("verify v27 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[SuggestionActionV27Version].fingerprint.String; stored != actual {
		return fmt.Errorf("refusing v27 schema drift: stored fingerprint %s, actual %s", stored, actual)
	}
	return nil
}

func verifySuggestionActionV27Columns(ctx context.Context, conn *sql.Conn) error {
	want := map[string][2]string{
		"visibility": {"varchar(32)", "NO"}, "evidence_snapshot": {"varchar(2000)", "NO"},
		"evidence_period": {"varchar(120)", "NO"}, "internal_note": {"varchar(1000)", "NO"},
		"merchant_feedback": {"varchar(1000)", "NO"}, "published_at": {"datetime(3)", "YES"},
		"published_by": {"bigint unsigned", "NO"}, "adopted_at": {"datetime(3)", "YES"},
		"completed_at": {"datetime(3)", "YES"},
	}
	rows, err := conn.QueryContext(ctx, `SELECT COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='ai_suggestion_executions' AND COLUMN_NAME IN ('visibility','evidence_snapshot','evidence_period','internal_note','merchant_feedback','published_at','published_by','adopted_at','completed_at')`)
	if err != nil {
		return fmt.Errorf("inspect v27 suggestion columns: %w", err)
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
			return fmt.Errorf("v27 column %s mismatch: found %v, expected %v", name, got, want[name])
		}
		found++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if found != len(want) {
		return fmt.Errorf("v27 suggestion column count mismatch: found %d, expected %d", found, len(want))
	}
	return nil
}
