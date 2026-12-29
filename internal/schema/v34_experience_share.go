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
	ExperienceShareV34Version  = "schema-v34-experience-share-20261229"
	ExperienceShareV34Checksum = "b54899471b02e296ef4e27bec14f31fb03adf5d72dfd6cc32321d4841cce8cee"
)

var experienceShareV34NewTables = []string{"experience_share_configs", "experience_share_events", "experience_order_connections", "experience_external_orders"}

// experienceShareV34Statements adds the self-built experience-share
// (种草卡) tables: per-store platform config, anonymous interaction
// events, external-order field mapping and imported external order
// snapshots. Purely additive; no welfare/reward columns exist by
// design (sharing is voluntary and never tied to reviews).
var experienceShareV34Statements = []string{
	"CREATE TABLE `experience_share_configs` (\n`store_id` bigint unsigned NOT NULL,\n`merchant_id` bigint unsigned NOT NULL,\n`enabled` tinyint(1) NOT NULL DEFAULT '0',\n`platforms` text COLLATE utf8mb4_unicode_ci,\n`updated_at` datetime(3) NOT NULL,\nPRIMARY KEY (`store_id`),\nKEY `idx_experience_config_merchant` (`merchant_id`),\nCONSTRAINT `fk_experience_share_configs_merchant` FOREIGN KEY (`merchant_id`) REFERENCES `merchants` (`id`) ON UPDATE RESTRICT ON DELETE RESTRICT,\nCONSTRAINT `fk_experience_share_configs_store` FOREIGN KEY (`store_id`) REFERENCES `stores` (`id`) ON UPDATE RESTRICT ON DELETE RESTRICT\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci",
	"CREATE TABLE `experience_share_events` (\n`id` bigint unsigned NOT NULL AUTO_INCREMENT,\n`merchant_id` bigint unsigned NOT NULL,\n`store_id` bigint unsigned NOT NULL,\n`event_type` varchar(32) COLLATE utf8mb4_unicode_ci NOT NULL,\n`platform` varchar(32) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '',\n`created_at` datetime(3) NOT NULL,\n`updated_at` datetime(3) NOT NULL,\nPRIMARY KEY (`id`),\nKEY `idx_experience_event_scope` (`merchant_id`,`store_id`,`created_at`),\nCONSTRAINT `fk_experience_share_events_merchant` FOREIGN KEY (`merchant_id`) REFERENCES `merchants` (`id`) ON UPDATE RESTRICT ON DELETE RESTRICT,\nCONSTRAINT `fk_experience_share_events_store` FOREIGN KEY (`store_id`) REFERENCES `stores` (`id`) ON UPDATE RESTRICT ON DELETE RESTRICT\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci",
	"CREATE TABLE `experience_order_connections` (\n`store_id` bigint unsigned NOT NULL,\n`merchant_id` bigint unsigned NOT NULL,\n`mapping` text COLLATE utf8mb4_unicode_ci NOT NULL,\n`updated_at` datetime(3) NOT NULL,\nPRIMARY KEY (`store_id`),\nKEY `idx_experience_connection_merchant` (`merchant_id`),\nCONSTRAINT `fk_experience_order_connections_merchant` FOREIGN KEY (`merchant_id`) REFERENCES `merchants` (`id`) ON UPDATE RESTRICT ON DELETE RESTRICT,\nCONSTRAINT `fk_experience_order_connections_store` FOREIGN KEY (`store_id`) REFERENCES `stores` (`id`) ON UPDATE RESTRICT ON DELETE RESTRICT\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci",
	"CREATE TABLE `experience_external_orders` (\n`id` bigint unsigned NOT NULL AUTO_INCREMENT,\n`merchant_id` bigint unsigned NOT NULL,\n`store_id` bigint unsigned NOT NULL,\n`provider` varchar(80) COLLATE utf8mb4_unicode_ci NOT NULL,\n`external_ref` varchar(120) COLLATE utf8mb4_unicode_ci NOT NULL,\n`share_code` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,\n`ordered_at` datetime(3) NOT NULL,\n`total_cents` bigint NOT NULL,\n`items` text COLLATE utf8mb4_unicode_ci NOT NULL,\n`created_at` datetime(3) NOT NULL,\n`updated_at` datetime(3) NOT NULL,\nPRIMARY KEY (`id`),\nUNIQUE KEY `idx_experience_external_ref` (`merchant_id`,`store_id`,`provider`,`external_ref`),\nUNIQUE KEY `idx_experience_external_code` (`share_code`),\nKEY `idx_experience_external_time` (`ordered_at`),\nCONSTRAINT `fk_experience_external_orders_merchant` FOREIGN KEY (`merchant_id`) REFERENCES `merchants` (`id`) ON UPDATE RESTRICT ON DELETE RESTRICT,\nCONSTRAINT `fk_experience_external_orders_store` FOREIGN KEY (`store_id`) REFERENCES `stores` (`id`) ON UPDATE RESTRICT ON DELETE RESTRICT\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci",
}

func validateExperienceShareV34Definition() error {
	material := append([]string{ExperienceShareV34Version}, experienceShareV34Statements...)
	sum := sha256.Sum256([]byte(strings.Join(material, "\n")))
	if got := fmt.Sprintf("%x", sum); got != ExperienceShareV34Checksum {
		return fmt.Errorf("experience share v34 checksum mismatch: definition %s, expected %s", got, ExperienceShareV34Checksum)
	}
	return nil
}

func ApplyExperienceShareV34(ctx context.Context, db *sql.DB) (Result, error) {
	base, v2, v3, v4, v5, v6, v7, v8, v9, err := loadV26Deps()
	if err != nil {
		return "", err
	}
	if err := validateExperienceShareV34Definition(); err != nil {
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
	if err := verifyManagedSchemaV33(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err == nil {
		if err := applyExperienceShareV34(ctx, conn, base, v2, v7, v8, v9); err != nil {
			return "", err
		}
		return ResultApplied, nil
	}
	if err := verifyManagedSchemaV34(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err != nil {
		return "", fmt.Errorf("refusing non-exact managed schema for v34 experience share migration: %w", err)
	}
	return ResultAlready, nil
}

func verifyObjectInventoryV34(objects schemaObjects, base baselineDefinition, v2 incrementalMigrationDefinition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	filtered := objects
	for _, name := range experienceShareV34NewTables {
		if !containsSchemaName(objects.tables, name) {
			return fmt.Errorf("v34 table %q is missing", name)
		}
		filtered.tables = removeSchemaName(filtered.tables, name)
	}
	return verifyObjectInventoryV31(filtered, base, v2, v7, v8, v9)
}

func experienceShareV33Fingerprint(ctx context.Context, conn *sql.Conn) (string, error) {
	return schemaFingerprintExcluding(ctx, conn, experienceShareV34NewTables, nil)
}

func applyExperienceShareV34(ctx context.Context, conn *sql.Conn, base baselineDefinition, v2 incrementalMigrationDefinition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if _, err := conn.ExecContext(ctx, `INSERT INTO `+ledgerTable+` (version, checksum, state) VALUES (?, ?, 'applying')`, ExperienceShareV34Version, ExperienceShareV34Checksum); err != nil {
		return fmt.Errorf("record v34 experience share migration start: %w", err)
	}
	for i, statement := range experienceShareV34Statements {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("apply v34 experience share change %d (v34 ledger remains incomplete): %w", i+1, err)
		}
	}
	objects, err := inspectObjects(ctx, conn)
	if err != nil {
		return err
	}
	if err := verifyObjectInventoryV34(objects, base, v2, v7, v8, v9); err != nil {
		return fmt.Errorf("post-apply v34 inventory verification failed (v34 ledger remains incomplete): %w", err)
	}
	v33Fingerprint, err := experienceShareV33Fingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("compute immutable v33 schema fingerprint during v34 migration: %w", err)
	}
	var storedV33 string
	if err := conn.QueryRowContext(ctx, "SELECT schema_fingerprint FROM "+ledgerTable+" WHERE version=? AND checksum=? AND state='applied'", PaymentEvidenceV33Version, PaymentEvidenceV33Checksum).Scan(&storedV33); err != nil {
		return fmt.Errorf("read immutable v33 schema fingerprint during v34 migration: %w", err)
	}
	if storedV33 != v33Fingerprint {
		return fmt.Errorf("refusing v33 schema drift during v34 migration: stored %s, actual %s", storedV33, v33Fingerprint)
	}
	fingerprint, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("compute v34 installed schema fingerprint: %w", err)
	}
	result, err := conn.ExecContext(ctx, `UPDATE `+ledgerTable+` SET state='applied', schema_fingerprint=?, applied_at=CURRENT_TIMESTAMP WHERE version=? AND checksum=? AND state='applying'`, fingerprint, ExperienceShareV34Version, ExperienceShareV34Checksum)
	if err != nil {
		return fmt.Errorf("complete v34 schema version ledger: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("verify v34 schema version ledger update: %w", err)
	}
	if rows != 1 {
		return errors.New("v34 schema version ledger did not transition exactly once; it remains incomplete")
	}
	return nil
}

func verifyManagedSchemaV34(ctx context.Context, conn *sql.Conn, objects schemaObjects, base baselineDefinition, v2 incrementalMigrationDefinition, v3 adminAuthV3Definition, v4 otpSafetyV4Definition, v5 emailOTPSafetyV5Definition, v6 wholesaleRetailV6Definition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if err := verifyObjectInventoryV34(objects, base, v2, v7, v8, v9); err != nil {
		return err
	}
	rows, err := conn.QueryContext(ctx, "SELECT version, checksum, state, schema_fingerprint FROM "+ledgerTable+" ORDER BY version")
	if err != nil {
		return fmt.Errorf("read v34 schema version ledger: %w", err)
	}
	type ledgerEntry struct {
		version, checksum, state string
		fingerprint              sql.NullString
	}
	entries := make([]ledgerEntry, 0, 34)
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
	if len(entries) != 34 {
		return fmt.Errorf("refusing v34 ledger with %d rows; expected exactly immutable v1-v34 rows", len(entries))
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
		{PaymentEvidenceV33Version, PaymentEvidenceV33Checksum},
		{ExperienceShareV34Version, ExperienceShareV34Checksum},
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
	v33Actual, err := experienceShareV33Fingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("verify v33 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[PaymentEvidenceV33Version].fingerprint.String; stored != v33Actual {
		return fmt.Errorf("refusing v33 schema drift: stored fingerprint %s, actual %s", stored, v33Actual)
	}
	actual, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("verify v34 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[ExperienceShareV34Version].fingerprint.String; stored != actual {
		return fmt.Errorf("refusing v34 schema drift: stored fingerprint %s, actual %s", stored, actual)
	}
	return nil
}
