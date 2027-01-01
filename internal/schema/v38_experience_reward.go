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
	ExperienceRewardV38Version  = "schema-v38-experience-reward-20270102"
	ExperienceRewardV38Checksum = "64998cdb1b2eb323b0ce035515e0e1e198df7b2698c4d9312d71c37d31511589"
)

var experienceRewardV38NewTables = []string{"experience_rewards", "experience_reward_claims"}

// experienceRewardV38Statements adds merchant-defined physical/service
// rewards and customer claims for standalone 种草卡. No inventory, no
// automatic redemption; claims are confirmed manually by the merchant.
// All DATETIME(3) columns store UTC wall-clock values.
var experienceRewardV38Statements = []string{
	"CREATE TABLE `experience_rewards` (\n`id` bigint unsigned NOT NULL AUTO_INCREMENT,\n`merchant_id` bigint unsigned NOT NULL,\n`store_id` bigint unsigned NOT NULL,\n`name` varchar(60) COLLATE utf8mb4_unicode_ci NOT NULL,\n`image_url` varchar(1000) COLLATE utf8mb4_unicode_ci DEFAULT NULL,\n`description` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',\n`conditions` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',\n`fulfil_note` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',\n`valid_from` datetime(3) DEFAULT NULL,\n`valid_to` datetime(3) DEFAULT NULL,\n`claim_valid_days` int NOT NULL DEFAULT 7,\n`enabled` tinyint(1) NOT NULL DEFAULT 0,\n`active_store_id` bigint unsigned GENERATED ALWAYS AS (CASE WHEN `enabled` = 1 THEN `store_id` ELSE NULL END) STORED,\n`created_at` datetime(3) NOT NULL,\n`updated_at` datetime(3) NOT NULL,\nPRIMARY KEY (`id`),\nUNIQUE KEY `uk_reward_active_store` (`active_store_id`),\nKEY `idx_reward_scope` (`merchant_id`,`store_id`,`enabled`),\nCONSTRAINT `fk_experience_rewards_merchant` FOREIGN KEY (`merchant_id`) REFERENCES `merchants` (`id`) ON UPDATE RESTRICT ON DELETE RESTRICT,\nCONSTRAINT `fk_experience_rewards_store` FOREIGN KEY (`store_id`) REFERENCES `stores` (`id`) ON UPDATE RESTRICT ON DELETE RESTRICT\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci",
	"CREATE TABLE `experience_reward_claims` (\n`id` bigint unsigned NOT NULL AUTO_INCREMENT,\n`reward_id` bigint unsigned NOT NULL,\n`merchant_id` bigint unsigned NOT NULL,\n`store_id` bigint unsigned NOT NULL,\n`claim_token_hash` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,\n`claim_token_ciphertext` varchar(255) COLLATE utf8mb4_unicode_ci NOT NULL,\n`claim_token_key_version` smallint NOT NULL,\n`idempotency_key` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,\n`request_fingerprint` char(64) COLLATE utf8mb4_unicode_ci NOT NULL,\n`reward_name_snapshot` varchar(60) COLLATE utf8mb4_unicode_ci NOT NULL,\n`reward_description_snapshot` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',\n`reward_image_url_snapshot` varchar(1000) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',\n`reward_conditions_snapshot` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',\n`reward_fulfil_note_snapshot` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',\n`claim_valid_days_snapshot` int NOT NULL,\n`phone` varchar(20) COLLATE utf8mb4_unicode_ci DEFAULT NULL,\n`status` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'pending',\n`expires_at` datetime(3) NOT NULL,\n`status_changed_at` datetime(3) NOT NULL,\n`handled_at` datetime(3) DEFAULT NULL,\n`handler_id` bigint unsigned DEFAULT NULL,\n`handler_role` varchar(32) COLLATE utf8mb4_unicode_ci DEFAULT NULL,\n`reject_reason` varchar(200) COLLATE utf8mb4_unicode_ci DEFAULT NULL,\n`created_at` datetime(3) NOT NULL,\n`updated_at` datetime(3) NOT NULL,\nPRIMARY KEY (`id`),\nUNIQUE KEY `uk_claim_token_hash` (`claim_token_hash`),\nUNIQUE KEY `uk_claim_idempotency` (`merchant_id`,`store_id`,`idempotency_key`),\nKEY `idx_claim_merchant_list` (`merchant_id`,`store_id`,`status`,`created_at`),\nKEY `idx_claim_expiry` (`status`,`expires_at`),\nCONSTRAINT `fk_experience_reward_claims_reward` FOREIGN KEY (`reward_id`) REFERENCES `experience_rewards` (`id`) ON UPDATE RESTRICT ON DELETE RESTRICT,\nCONSTRAINT `fk_experience_reward_claims_merchant` FOREIGN KEY (`merchant_id`) REFERENCES `merchants` (`id`) ON UPDATE RESTRICT ON DELETE RESTRICT,\nCONSTRAINT `fk_experience_reward_claims_store` FOREIGN KEY (`store_id`) REFERENCES `stores` (`id`) ON UPDATE RESTRICT ON DELETE RESTRICT\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci",
}

func validateExperienceRewardV38Definition() error {
	material := append([]string{ExperienceRewardV38Version}, experienceRewardV38Statements...)
	sum := sha256.Sum256([]byte(strings.Join(material, "\n")))
	if got := fmt.Sprintf("%x", sum); got != ExperienceRewardV38Checksum {
		return fmt.Errorf("experience reward v38 checksum mismatch: definition %s, expected %s", got, ExperienceRewardV38Checksum)
	}
	return nil
}

func ApplyExperienceRewardV38(ctx context.Context, db *sql.DB) (Result, error) {
	base, v2, v3, v4, v5, v6, v7, v8, v9, err := loadV26Deps()
	if err != nil {
		return "", err
	}
	if err := validateExperienceRewardV38Definition(); err != nil {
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
	if err := verifyManagedSchemaV37(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err == nil {
		if err := applyExperienceRewardV38(ctx, conn, base, v2, v7, v8, v9); err != nil {
			return "", err
		}
		return ResultApplied, nil
	}
	if err := verifyManagedSchemaV38(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err != nil {
		return "", fmt.Errorf("refusing non-exact managed schema for v38 experience reward migration: %w", err)
	}
	return ResultAlready, nil
}

func verifyObjectInventoryV38(objects schemaObjects, base baselineDefinition, v2 incrementalMigrationDefinition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	filtered := objects
	for _, name := range append(append([]string{}, experienceRewardV38NewTables...), experienceFeedbackV37NewTables...) {
		if !containsSchemaName(objects.tables, name) {
			return fmt.Errorf("v38 table %q is missing", name)
		}
		filtered.tables = removeSchemaName(filtered.tables, name)
	}
	return verifyObjectInventoryV34(filtered, base, v2, v7, v8, v9)
}

func experienceRewardV37Fingerprint(ctx context.Context, conn *sql.Conn) (string, error) {
	return schemaFingerprintExcluding(ctx, conn, experienceRewardV38NewTables, nil)
}

func applyExperienceRewardV38(ctx context.Context, conn *sql.Conn, base baselineDefinition, v2 incrementalMigrationDefinition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if _, err := conn.ExecContext(ctx, `INSERT INTO `+ledgerTable+` (version, checksum, state) VALUES (?, ?, 'applying')`, ExperienceRewardV38Version, ExperienceRewardV38Checksum); err != nil {
		return fmt.Errorf("record v38 experience reward migration start: %w", err)
	}
	for i, statement := range experienceRewardV38Statements {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("apply v38 experience reward change %d (v38 ledger remains incomplete): %w", i+1, err)
		}
	}
	if err := verifyExperienceRewardV38Tables(ctx, conn); err != nil {
		return fmt.Errorf("verify v38 experience reward tables (v38 ledger remains incomplete): %w", err)
	}
	objects, err := inspectObjects(ctx, conn)
	if err != nil {
		return err
	}
	if err := verifyObjectInventoryV38(objects, base, v2, v7, v8, v9); err != nil {
		return fmt.Errorf("post-apply v38 inventory verification failed (v38 ledger remains incomplete): %w", err)
	}
	v37Fingerprint, err := experienceRewardV37Fingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("compute immutable v37 schema fingerprint during v38 migration: %w", err)
	}
	var storedV37 string
	if err := conn.QueryRowContext(ctx, "SELECT schema_fingerprint FROM "+ledgerTable+" WHERE version=? AND checksum=? AND state='applied'", ExperienceFeedbackV37Version, ExperienceFeedbackV37Checksum).Scan(&storedV37); err != nil {
		return fmt.Errorf("read immutable v37 schema fingerprint during v38 migration: %w", err)
	}
	if storedV37 != v37Fingerprint {
		return fmt.Errorf("refusing v37 schema drift during v38 migration: stored %s, actual %s", storedV37, v37Fingerprint)
	}
	fingerprint, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("compute v38 installed schema fingerprint: %w", err)
	}
	result, err := conn.ExecContext(ctx, `UPDATE `+ledgerTable+` SET state='applied', schema_fingerprint=?, applied_at=CURRENT_TIMESTAMP WHERE version=? AND checksum=? AND state='applying'`, fingerprint, ExperienceRewardV38Version, ExperienceRewardV38Checksum)
	if err != nil {
		return fmt.Errorf("complete v38 schema version ledger: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("verify v38 schema version ledger update: %w", err)
	}
	if rows != 1 {
		return errors.New("v38 schema version ledger did not transition exactly once; it remains incomplete")
	}
	return nil
}

func verifyManagedSchemaV38(ctx context.Context, conn *sql.Conn, objects schemaObjects, base baselineDefinition, v2 incrementalMigrationDefinition, v3 adminAuthV3Definition, v4 otpSafetyV4Definition, v5 emailOTPSafetyV5Definition, v6 wholesaleRetailV6Definition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if err := verifyExperienceRewardV38Tables(ctx, conn); err != nil {
		return err
	}
	if err := verifyObjectInventoryV38(objects, base, v2, v7, v8, v9); err != nil {
		return err
	}
	rows, err := conn.QueryContext(ctx, "SELECT version, checksum, state, schema_fingerprint FROM "+ledgerTable+" ORDER BY version")
	if err != nil {
		return fmt.Errorf("read v38 schema version ledger: %w", err)
	}
	type ledgerEntry struct {
		version, checksum, state string
		fingerprint              sql.NullString
	}
	entries := make([]ledgerEntry, 0, 38)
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
	if len(entries) != 38 {
		return fmt.Errorf("refusing v38 ledger with %d rows; expected exactly immutable v1-v38 rows", len(entries))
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
		{ExperienceFeedbackV37Version, ExperienceFeedbackV37Checksum},
		{ExperienceRewardV38Version, ExperienceRewardV38Checksum},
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
	v37Actual, err := experienceRewardV37Fingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("verify v37 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[ExperienceFeedbackV37Version].fingerprint.String; stored != v37Actual {
		return fmt.Errorf("refusing v37 schema drift: stored fingerprint %s, actual %s", stored, v37Actual)
	}
	actual, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("verify v37 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[ExperienceRewardV38Version].fingerprint.String; stored != actual {
		return fmt.Errorf("refusing v38 schema drift: stored fingerprint %s, actual %s", stored, actual)
	}
	return nil
}

func verifyExperienceRewardV38Tables(ctx context.Context, conn *sql.Conn) error {
	for _, table := range experienceRewardV38NewTables {
		var count int
		if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=?", table).Scan(&count); err != nil {
			return fmt.Errorf("inspect v38 reward table %s: %w", table, err)
		}
		if count != 1 {
			return fmt.Errorf("v38 reward table %s count mismatch: found %d, expected 1", table, count)
		}
	}
	// Every time column must be DATETIME(3) with the designed nullability;
	// a VARCHAR/TIMESTAMP drift (e.g. from custom-type inference) fails here.
	expected := map[string]map[string]string{
		"experience_rewards":       {"valid_from": "YES", "valid_to": "YES", "created_at": "NO", "updated_at": "NO"},
		"experience_reward_claims": {"expires_at": "NO", "status_changed_at": "NO", "handled_at": "YES", "created_at": "NO", "updated_at": "NO"},
	}
	for table, columns := range expected {
		for column, nullable := range columns {
			var dataType string
			var precision sql.NullInt64
			var isNullable string
			err := conn.QueryRowContext(ctx, "SELECT DATA_TYPE, DATETIME_PRECISION, IS_NULLABLE FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=? AND COLUMN_NAME=?", table, column).Scan(&dataType, &precision, &isNullable)
			if err != nil {
				return fmt.Errorf("inspect v38 column %s.%s: %w", table, column, err)
			}
			if dataType != "datetime" || !precision.Valid || precision.Int64 != 3 || isNullable != nullable {
				return fmt.Errorf("v38 column %s.%s type mismatch: %s precision=%v nullable=%s", table, column, dataType, precision, isNullable)
			}
		}
	}
	return nil
}
