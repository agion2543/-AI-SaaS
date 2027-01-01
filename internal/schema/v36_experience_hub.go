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
	ExperienceHubV36Version  = "schema-v36-experience-hub-20270101"
	ExperienceHubV36Checksum = "93c4e9bdae605e77d5c7ee1848dd7b1c7d197017cf889e7401a2839f3f1e0828"
)

var experienceHubV36NewColumns = []schemaColumn{
	{table: "experience_share_configs", column: "entries"},
	{table: "experience_share_configs", column: "coupon_enabled"},
	{table: "experience_share_configs", column: "coupon_title"},
	{table: "experience_share_configs", column: "coupon_amount"},
	{table: "experience_share_configs", column: "coupon_threshold"},
	{table: "experience_share_configs", column: "coupon_valid_days"},
}

// experienceHubV36Statements adds multi-entry hub config and the
// claimable-coupon offer fields. Additive columns only; existing rows
// keep NULL/0 and the customer page shows no extra entries or coupon.
var experienceHubV36Statements = []string{
	"ALTER TABLE `experience_share_configs` ADD COLUMN `entries` text COLLATE utf8mb4_unicode_ci, ADD COLUMN `coupon_enabled` tinyint(1) NOT NULL DEFAULT 0, ADD COLUMN `coupon_title` varchar(120) COLLATE utf8mb4_unicode_ci DEFAULT NULL, ADD COLUMN `coupon_amount` bigint DEFAULT NULL, ADD COLUMN `coupon_threshold` bigint DEFAULT NULL, ADD COLUMN `coupon_valid_days` int DEFAULT NULL",
}

func validateExperienceHubV36Definition() error {
	material := append([]string{ExperienceHubV36Version}, experienceHubV36Statements...)
	sum := sha256.Sum256([]byte(strings.Join(material, "\n")))
	if got := fmt.Sprintf("%x", sum); got != ExperienceHubV36Checksum {
		return fmt.Errorf("experience hub v36 checksum mismatch: definition %s, expected %s", got, ExperienceHubV36Checksum)
	}
	return nil
}

func ApplyExperienceHubV36(ctx context.Context, db *sql.DB) (Result, error) {
	base, v2, v3, v4, v5, v6, v7, v8, v9, err := loadV26Deps()
	if err != nil {
		return "", err
	}
	if err := validateExperienceHubV36Definition(); err != nil {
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
	if err := verifyManagedSchemaV35(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err == nil {
		if err := applyExperienceHubV36(ctx, conn, base, v2, v7, v8, v9); err != nil {
			return "", err
		}
		return ResultApplied, nil
	}
	if err := verifyManagedSchemaV36(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err != nil {
		return "", fmt.Errorf("refusing non-exact managed schema for v36 experience hub migration: %w", err)
	}
	return ResultAlready, nil
}

func experienceHubV35Fingerprint(ctx context.Context, conn *sql.Conn) (string, error) {
	return schemaFingerprintExcludingColumns(ctx, conn, nil, nil, experienceHubV36NewColumns)
}

func applyExperienceHubV36(ctx context.Context, conn *sql.Conn, base baselineDefinition, v2 incrementalMigrationDefinition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if _, err := conn.ExecContext(ctx, `INSERT INTO `+ledgerTable+` (version, checksum, state) VALUES (?, ?, 'applying')`, ExperienceHubV36Version, ExperienceHubV36Checksum); err != nil {
		return fmt.Errorf("record v36 experience hub migration start: %w", err)
	}
	for i, statement := range experienceHubV36Statements {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("apply v36 experience hub change %d (v36 ledger remains incomplete): %w", i+1, err)
		}
	}
	if err := verifyExperienceHubV36Columns(ctx, conn); err != nil {
		return fmt.Errorf("verify v36 experience hub columns (v36 ledger remains incomplete): %w", err)
	}
	objects, err := inspectObjects(ctx, conn)
	if err != nil {
		return err
	}
	if err := verifyObjectInventoryV34(objects, base, v2, v7, v8, v9); err != nil {
		return fmt.Errorf("post-apply v36 inventory verification failed (v36 ledger remains incomplete): %w", err)
	}
	v35Fingerprint, err := experienceHubV35Fingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("compute immutable v35 schema fingerprint during v36 migration: %w", err)
	}
	var storedV35 string
	if err := conn.QueryRowContext(ctx, "SELECT schema_fingerprint FROM "+ledgerTable+" WHERE version=? AND checksum=? AND state='applied'", ExperienceStorefrontV35Version, ExperienceStorefrontV35Checksum).Scan(&storedV35); err != nil {
		return fmt.Errorf("read immutable v35 schema fingerprint during v36 migration: %w", err)
	}
	if storedV35 != v35Fingerprint {
		return fmt.Errorf("refusing v35 schema drift during v36 migration: stored %s, actual %s", storedV35, v35Fingerprint)
	}
	fingerprint, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("compute v36 installed schema fingerprint: %w", err)
	}
	result, err := conn.ExecContext(ctx, `UPDATE `+ledgerTable+` SET state='applied', schema_fingerprint=?, applied_at=CURRENT_TIMESTAMP WHERE version=? AND checksum=? AND state='applying'`, fingerprint, ExperienceHubV36Version, ExperienceHubV36Checksum)
	if err != nil {
		return fmt.Errorf("complete v36 schema version ledger: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("verify v36 schema version ledger update: %w", err)
	}
	if rows != 1 {
		return errors.New("v36 schema version ledger did not transition exactly once; it remains incomplete")
	}
	return nil
}

func verifyManagedSchemaV36(ctx context.Context, conn *sql.Conn, objects schemaObjects, base baselineDefinition, v2 incrementalMigrationDefinition, v3 adminAuthV3Definition, v4 otpSafetyV4Definition, v5 emailOTPSafetyV5Definition, v6 wholesaleRetailV6Definition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if err := verifyExperienceHubV36Columns(ctx, conn); err != nil {
		return err
	}
	if err := verifyObjectInventoryV34(objects, base, v2, v7, v8, v9); err != nil {
		return err
	}
	rows, err := conn.QueryContext(ctx, "SELECT version, checksum, state, schema_fingerprint FROM "+ledgerTable+" ORDER BY version")
	if err != nil {
		return fmt.Errorf("read v36 schema version ledger: %w", err)
	}
	type ledgerEntry struct {
		version, checksum, state string
		fingerprint              sql.NullString
	}
	entries := make([]ledgerEntry, 0, 36)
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
	if len(entries) != 36 {
		return fmt.Errorf("refusing v36 ledger with %d rows; expected exactly immutable v1-v36 rows", len(entries))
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
		{PaymentEvidenceV33Version, PaymentEvidenceV33Checksum},
		{ExperienceStorefrontV35Version, ExperienceStorefrontV35Checksum},
		{ExperienceHubV36Version, ExperienceHubV36Checksum},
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
	v35Actual, err := experienceHubV35Fingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("verify v35 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[ExperienceStorefrontV35Version].fingerprint.String; stored != v35Actual {
		return fmt.Errorf("refusing v35 schema drift: stored fingerprint %s, actual %s", stored, v35Actual)
	}
	actual, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("verify v36 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[ExperienceHubV36Version].fingerprint.String; stored != actual {
		return fmt.Errorf("refusing v36 schema drift: stored fingerprint %s, actual %s", stored, actual)
	}
	return nil
}

func verifyExperienceHubV36Columns(ctx context.Context, conn *sql.Conn) error {
	want := map[string][2]string{
		"entries": {"text", "YES"}, "coupon_enabled": {"tinyint(1)", "NO"},
		"coupon_title": {"varchar(120)", "YES"}, "coupon_amount": {"bigint", "YES"},
		"coupon_threshold": {"bigint", "YES"}, "coupon_valid_days": {"int", "YES"},
	}
	rows, err := conn.QueryContext(ctx, `SELECT COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='experience_share_configs' AND COLUMN_NAME IN ('entries','coupon_enabled','coupon_title','coupon_amount','coupon_threshold','coupon_valid_days')`)
	if err != nil {
		return fmt.Errorf("inspect v36 hub columns: %w", err)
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
			return fmt.Errorf("v36 column %s mismatch: found %v, expected %v", name, got, want[name])
		}
		found++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if found != len(want) {
		return fmt.Errorf("v36 hub column count mismatch: found %d, expected %d", found, len(want))
	}
	return nil
}
