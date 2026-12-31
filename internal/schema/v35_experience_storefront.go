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
	ExperienceStorefrontV35Version  = "schema-v35-experience-storefront-20261231"
	ExperienceStorefrontV35Checksum = "316a2ce1ba47418104915c4445c65301ecfeb7c471adcc3b1dc4a74ffa0727e6"
)

var experienceStorefrontV35NewColumns = []schemaColumn{
	{table: "experience_share_configs", column: "logo_url"},
	{table: "experience_share_configs", column: "intro"},
	{table: "experience_share_configs", column: "brand_color"},
	{table: "experience_share_configs", column: "order_entry_url"},
}

// experienceStorefrontV35Statements adds the optional independent
// storefront fields to the experience-share config: merchant logo,
// intro, brand colour and original ordering entry link. Purely
// additive nullable columns; existing rows keep NULL and the customer
// page falls back to the default storefront.
var experienceStorefrontV35Statements = []string{
	"ALTER TABLE `experience_share_configs` ADD COLUMN `logo_url` varchar(1000) COLLATE utf8mb4_unicode_ci DEFAULT NULL, ADD COLUMN `intro` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT NULL, ADD COLUMN `brand_color` varchar(16) COLLATE utf8mb4_unicode_ci DEFAULT NULL, ADD COLUMN `order_entry_url` varchar(1000) COLLATE utf8mb4_unicode_ci DEFAULT NULL",
}

func validateExperienceStorefrontV35Definition() error {
	material := append([]string{ExperienceStorefrontV35Version}, experienceStorefrontV35Statements...)
	sum := sha256.Sum256([]byte(strings.Join(material, "\n")))
	if got := fmt.Sprintf("%x", sum); got != ExperienceStorefrontV35Checksum {
		return fmt.Errorf("experience storefront v35 checksum mismatch: definition %s, expected %s", got, ExperienceStorefrontV35Checksum)
	}
	return nil
}

func ApplyExperienceStorefrontV35(ctx context.Context, db *sql.DB) (Result, error) {
	base, v2, v3, v4, v5, v6, v7, v8, v9, err := loadV26Deps()
	if err != nil {
		return "", err
	}
	if err := validateExperienceStorefrontV35Definition(); err != nil {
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
	if err := verifyManagedSchemaV34(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err == nil {
		if err := applyExperienceStorefrontV35(ctx, conn, base, v2, v7, v8, v9); err != nil {
			return "", err
		}
		return ResultApplied, nil
	}
	if err := verifyManagedSchemaV35(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err != nil {
		return "", fmt.Errorf("refusing non-exact managed schema for v35 experience storefront migration: %w", err)
	}
	return ResultAlready, nil
}

func experienceStorefrontV34Fingerprint(ctx context.Context, conn *sql.Conn) (string, error) {
	return schemaFingerprintExcludingColumns(ctx, conn, nil, nil, experienceStorefrontV35NewColumns)
}

func applyExperienceStorefrontV35(ctx context.Context, conn *sql.Conn, base baselineDefinition, v2 incrementalMigrationDefinition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if _, err := conn.ExecContext(ctx, `INSERT INTO `+ledgerTable+` (version, checksum, state) VALUES (?, ?, 'applying')`, ExperienceStorefrontV35Version, ExperienceStorefrontV35Checksum); err != nil {
		return fmt.Errorf("record v35 experience storefront migration start: %w", err)
	}
	for i, statement := range experienceStorefrontV35Statements {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("apply v35 experience storefront change %d (v35 ledger remains incomplete): %w", i+1, err)
		}
	}
	if err := verifyExperienceStorefrontV35Columns(ctx, conn); err != nil {
		return fmt.Errorf("verify v35 experience storefront columns (v35 ledger remains incomplete): %w", err)
	}
	objects, err := inspectObjects(ctx, conn)
	if err != nil {
		return err
	}
	if err := verifyObjectInventoryV34(objects, base, v2, v7, v8, v9); err != nil {
		return fmt.Errorf("post-apply v35 inventory verification failed (v35 ledger remains incomplete): %w", err)
	}
	v34Fingerprint, err := experienceStorefrontV34Fingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("compute immutable v34 schema fingerprint during v35 migration: %w", err)
	}
	var storedV34 string
	if err := conn.QueryRowContext(ctx, "SELECT schema_fingerprint FROM "+ledgerTable+" WHERE version=? AND checksum=? AND state='applied'", ExperienceShareV34Version, ExperienceShareV34Checksum).Scan(&storedV34); err != nil {
		return fmt.Errorf("read immutable v34 schema fingerprint during v35 migration: %w", err)
	}
	if storedV34 != v34Fingerprint {
		return fmt.Errorf("refusing v34 schema drift during v35 migration: stored %s, actual %s", storedV34, v34Fingerprint)
	}
	fingerprint, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("compute v35 installed schema fingerprint: %w", err)
	}
	result, err := conn.ExecContext(ctx, `UPDATE `+ledgerTable+` SET state='applied', schema_fingerprint=?, applied_at=CURRENT_TIMESTAMP WHERE version=? AND checksum=? AND state='applying'`, fingerprint, ExperienceStorefrontV35Version, ExperienceStorefrontV35Checksum)
	if err != nil {
		return fmt.Errorf("complete v35 schema version ledger: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("verify v35 schema version ledger update: %w", err)
	}
	if rows != 1 {
		return errors.New("v35 schema version ledger did not transition exactly once; it remains incomplete")
	}
	return nil
}

func verifyManagedSchemaV35(ctx context.Context, conn *sql.Conn, objects schemaObjects, base baselineDefinition, v2 incrementalMigrationDefinition, v3 adminAuthV3Definition, v4 otpSafetyV4Definition, v5 emailOTPSafetyV5Definition, v6 wholesaleRetailV6Definition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if err := verifyExperienceStorefrontV35Columns(ctx, conn); err != nil {
		return err
	}
	if err := verifyObjectInventoryV34(objects, base, v2, v7, v8, v9); err != nil {
		return err
	}
	rows, err := conn.QueryContext(ctx, "SELECT version, checksum, state, schema_fingerprint FROM "+ledgerTable+" ORDER BY version")
	if err != nil {
		return fmt.Errorf("read v35 schema version ledger: %w", err)
	}
	type ledgerEntry struct {
		version, checksum, state string
		fingerprint              sql.NullString
	}
	entries := make([]ledgerEntry, 0, 35)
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
	if len(entries) != 35 {
		return fmt.Errorf("refusing v35 ledger with %d rows; expected exactly immutable v1-v35 rows", len(entries))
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
		{ExperienceShareV34Version, ExperienceShareV34Checksum},
		{ExperienceStorefrontV35Version, ExperienceStorefrontV35Checksum},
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
	v34Actual, err := experienceStorefrontV34Fingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("verify v34 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[ExperienceShareV34Version].fingerprint.String; stored != v34Actual {
		return fmt.Errorf("refusing v34 schema drift: stored fingerprint %s, actual %s", stored, v34Actual)
	}
	actual, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("verify v35 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[ExperienceStorefrontV35Version].fingerprint.String; stored != actual {
		return fmt.Errorf("refusing v35 schema drift: stored fingerprint %s, actual %s", stored, actual)
	}
	return nil
}

func verifyExperienceStorefrontV35Columns(ctx context.Context, conn *sql.Conn) error {
	want := map[string][2]string{
		"logo_url": {"varchar(1000)", "YES"}, "intro": {"varchar(500)", "YES"},
		"brand_color": {"varchar(16)", "YES"}, "order_entry_url": {"varchar(1000)", "YES"},
	}
	rows, err := conn.QueryContext(ctx, `SELECT COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='experience_share_configs' AND COLUMN_NAME IN ('logo_url','intro','brand_color','order_entry_url')`)
	if err != nil {
		return fmt.Errorf("inspect v35 storefront columns: %w", err)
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
			return fmt.Errorf("v35 column %s mismatch: found %v, expected %v", name, got, want[name])
		}
		found++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if found != len(want) {
		return fmt.Errorf("v35 storefront column count mismatch: found %d, expected %d", found, len(want))
	}
	return nil
}
