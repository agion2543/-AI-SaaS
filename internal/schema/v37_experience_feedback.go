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
	ExperienceFeedbackV37Version  = "schema-v37-experience-feedback-20270101"
	ExperienceFeedbackV37Checksum = "a5dbb35b1c10c764b613af9e5b91b5afd4f5242b9b8f4a133a647927db34c8f0"
)

var experienceFeedbackV37NewTables = []string{"experience_feedbacks"}

// experienceFeedbackV37Statements adds the private customer feedback
// table. It is a communication channel only; it never intercepts or
// alters public reviews.
var experienceFeedbackV37Statements = []string{
	"CREATE TABLE `experience_feedbacks` (\n`id` bigint unsigned NOT NULL AUTO_INCREMENT,\n`merchant_id` bigint unsigned NOT NULL,\n`store_id` bigint unsigned NOT NULL,\n`category` varchar(32) COLLATE utf8mb4_unicode_ci NOT NULL,\n`content` text COLLATE utf8mb4_unicode_ci NOT NULL,\n`phone` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',\n`source` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'table',\n`status` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'pending',\n`handler_note` varchar(500) COLLATE utf8mb4_unicode_ci DEFAULT NULL,\n`handled_at` datetime(3) DEFAULT NULL,\n`created_at` datetime(3) NOT NULL,\n`updated_at` datetime(3) NOT NULL,\nPRIMARY KEY (`id`),\nKEY `idx_experience_feedback_scope` (`merchant_id`,`store_id`,`status`,`created_at`),\nCONSTRAINT `fk_experience_feedbacks_merchant` FOREIGN KEY (`merchant_id`) REFERENCES `merchants` (`id`) ON UPDATE RESTRICT ON DELETE RESTRICT,\nCONSTRAINT `fk_experience_feedbacks_store` FOREIGN KEY (`store_id`) REFERENCES `stores` (`id`) ON UPDATE RESTRICT ON DELETE RESTRICT\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci",
}

func validateExperienceFeedbackV37Definition() error {
	material := append([]string{ExperienceFeedbackV37Version}, experienceFeedbackV37Statements...)
	sum := sha256.Sum256([]byte(strings.Join(material, "\n")))
	if got := fmt.Sprintf("%x", sum); got != ExperienceFeedbackV37Checksum {
		return fmt.Errorf("experience feedback v37 checksum mismatch: definition %s, expected %s", got, ExperienceFeedbackV37Checksum)
	}
	return nil
}

func ApplyExperienceFeedbackV37(ctx context.Context, db *sql.DB) (Result, error) {
	base, v2, v3, v4, v5, v6, v7, v8, v9, err := loadV26Deps()
	if err != nil {
		return "", err
	}
	if err := validateExperienceFeedbackV37Definition(); err != nil {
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
	if err := verifyManagedSchemaV36(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err == nil {
		if err := applyExperienceFeedbackV37(ctx, conn, base, v2, v7, v8, v9); err != nil {
			return "", err
		}
		return ResultApplied, nil
	}
	if err := verifyManagedSchemaV37(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err != nil {
		return "", fmt.Errorf("refusing non-exact managed schema for v37 experience feedback migration: %w", err)
	}
	return ResultAlready, nil
}

func verifyObjectInventoryV37(objects schemaObjects, base baselineDefinition, v2 incrementalMigrationDefinition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	filtered := objects
	for _, name := range experienceFeedbackV37NewTables {
		if !containsSchemaName(objects.tables, name) {
			return fmt.Errorf("v37 table %q is missing", name)
		}
		filtered.tables = removeSchemaName(filtered.tables, name)
	}
	return verifyObjectInventoryV34(filtered, base, v2, v7, v8, v9)
}

func experienceFeedbackV36Fingerprint(ctx context.Context, conn *sql.Conn) (string, error) {
	return schemaFingerprintExcluding(ctx, conn, experienceFeedbackV37NewTables, nil)
}

func applyExperienceFeedbackV37(ctx context.Context, conn *sql.Conn, base baselineDefinition, v2 incrementalMigrationDefinition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if _, err := conn.ExecContext(ctx, `INSERT INTO `+ledgerTable+` (version, checksum, state) VALUES (?, ?, 'applying')`, ExperienceFeedbackV37Version, ExperienceFeedbackV37Checksum); err != nil {
		return fmt.Errorf("record v37 experience feedback migration start: %w", err)
	}
	for i, statement := range experienceFeedbackV37Statements {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("apply v37 experience feedback change %d (v37 ledger remains incomplete): %w", i+1, err)
		}
	}
	if err := verifyExperienceFeedbackV37Table(ctx, conn); err != nil {
		return fmt.Errorf("verify v37 experience feedback table (v37 ledger remains incomplete): %w", err)
	}
	objects, err := inspectObjects(ctx, conn)
	if err != nil {
		return err
	}
	if err := verifyObjectInventoryV37(objects, base, v2, v7, v8, v9); err != nil {
		return fmt.Errorf("post-apply v37 inventory verification failed (v37 ledger remains incomplete): %w", err)
	}
	v36Fingerprint, err := experienceFeedbackV36Fingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("compute immutable v36 schema fingerprint during v37 migration: %w", err)
	}
	var storedV36 string
	if err := conn.QueryRowContext(ctx, "SELECT schema_fingerprint FROM "+ledgerTable+" WHERE version=? AND checksum=? AND state='applied'", ExperienceHubV36Version, ExperienceHubV36Checksum).Scan(&storedV36); err != nil {
		return fmt.Errorf("read immutable v36 schema fingerprint during v37 migration: %w", err)
	}
	if storedV36 != v36Fingerprint {
		return fmt.Errorf("refusing v36 schema drift during v37 migration: stored %s, actual %s", storedV36, v36Fingerprint)
	}
	fingerprint, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("compute v37 installed schema fingerprint: %w", err)
	}
	result, err := conn.ExecContext(ctx, `UPDATE `+ledgerTable+` SET state='applied', schema_fingerprint=?, applied_at=CURRENT_TIMESTAMP WHERE version=? AND checksum=? AND state='applying'`, fingerprint, ExperienceFeedbackV37Version, ExperienceFeedbackV37Checksum)
	if err != nil {
		return fmt.Errorf("complete v37 schema version ledger: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("verify v37 schema version ledger update: %w", err)
	}
	if rows != 1 {
		return errors.New("v37 schema version ledger did not transition exactly once; it remains incomplete")
	}
	return nil
}

func verifyManagedSchemaV37(ctx context.Context, conn *sql.Conn, objects schemaObjects, base baselineDefinition, v2 incrementalMigrationDefinition, v3 adminAuthV3Definition, v4 otpSafetyV4Definition, v5 emailOTPSafetyV5Definition, v6 wholesaleRetailV6Definition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if err := verifyExperienceFeedbackV37Table(ctx, conn); err != nil {
		return err
	}
	if err := verifyObjectInventoryV37(objects, base, v2, v7, v8, v9); err != nil {
		return err
	}
	rows, err := conn.QueryContext(ctx, "SELECT version, checksum, state, schema_fingerprint FROM "+ledgerTable+" ORDER BY version")
	if err != nil {
		return fmt.Errorf("read v37 schema version ledger: %w", err)
	}
	type ledgerEntry struct {
		version, checksum, state string
		fingerprint              sql.NullString
	}
	entries := make([]ledgerEntry, 0, 37)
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
	if len(entries) != 37 {
		return fmt.Errorf("refusing v37 ledger with %d rows; expected exactly immutable v1-v37 rows", len(entries))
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
		{ExperienceHubV36Version, ExperienceHubV36Checksum},
		{ExperienceFeedbackV37Version, ExperienceFeedbackV37Checksum},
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
	v36Actual, err := experienceFeedbackV36Fingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("verify v36 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[ExperienceHubV36Version].fingerprint.String; stored != v36Actual {
		return fmt.Errorf("refusing v36 schema drift: stored fingerprint %s, actual %s", stored, v36Actual)
	}
	actual, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("verify v36 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[ExperienceFeedbackV37Version].fingerprint.String; stored != actual {
		return fmt.Errorf("refusing v37 schema drift: stored fingerprint %s, actual %s", stored, actual)
	}
	return nil
}

func verifyExperienceFeedbackV37Table(ctx context.Context, conn *sql.Conn) error {
	var count int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='experience_feedbacks'").Scan(&count); err != nil {
		return fmt.Errorf("inspect v37 feedback table: %w", err)
	}
	if count != 1 {
		return fmt.Errorf("v37 feedback table count mismatch: found %d, expected 1", count)
	}
	return nil
}
