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
	PartnerFeedbackV30Version  = "schema-v30-partner-feedback-tickets-20261223"
	PartnerFeedbackV30Checksum = "61d37dfb12e4a5cdf62da117a47f94de5257ef646e14d40a620b68f5708e4d1c"
)

var partnerFeedbackV30NewTables = []string{"partner_feedback_tickets"}

// partnerFeedbackV30Statements adds the Z-2a one-time partner ticket
// table. Purely additive: no existing table or data is changed.
var partnerFeedbackV30Statements = []string{
	"CREATE TABLE `partner_feedback_tickets` (\n`id` bigint unsigned NOT NULL AUTO_INCREMENT,\n`token_hash` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,\n`partner_id` varchar(64) COLLATE utf8mb4_unicode_ci NOT NULL,\n`merchant_id` bigint unsigned NOT NULL,\n`store_id` bigint unsigned NOT NULL,\n`order_id` bigint unsigned NOT NULL,\n`scope` varchar(40) COLLATE utf8mb4_unicode_ci NOT NULL,\n`expires_at` datetime(3) NOT NULL,\n`consumed_at` datetime(3) DEFAULT NULL,\n`revoked_at` datetime(3) DEFAULT NULL,\n`created_at` datetime(3) NOT NULL,\n`updated_at` datetime(3) NOT NULL,\nPRIMARY KEY (`id`),\nUNIQUE KEY `uk_partner_feedback_token_hash` (`token_hash`),\nKEY `idx_partner_feedback_merchant_order` (`merchant_id`,`order_id`),\nKEY `idx_partner_feedback_expires` (`expires_at`),\nCONSTRAINT `fk_partner_feedback_merchant` FOREIGN KEY (`merchant_id`) REFERENCES `merchants` (`id`) ON UPDATE RESTRICT ON DELETE RESTRICT,\nCONSTRAINT `fk_partner_feedback_store` FOREIGN KEY (`store_id`) REFERENCES `stores` (`id`) ON UPDATE RESTRICT ON DELETE RESTRICT,\nCONSTRAINT `fk_partner_feedback_order` FOREIGN KEY (`order_id`) REFERENCES `orders` (`id`) ON UPDATE RESTRICT ON DELETE RESTRICT\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci",
}

func validatePartnerFeedbackV30Definition() error {
	material := append([]string{PartnerFeedbackV30Version}, partnerFeedbackV30Statements...)
	sum := sha256.Sum256([]byte(strings.Join(material, "\n")))
	if got := fmt.Sprintf("%x", sum); got != PartnerFeedbackV30Checksum {
		return fmt.Errorf("partner feedback v30 checksum mismatch: definition %s, expected %s", got, PartnerFeedbackV30Checksum)
	}
	return nil
}

func ApplyPartnerFeedbackV30(ctx context.Context, db *sql.DB) (Result, error) {
	base, v2, v3, v4, v5, v6, v7, v8, v9, err := loadV26Deps()
	if err != nil {
		return "", err
	}
	if err := validatePartnerFeedbackV30Definition(); err != nil {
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
	if err := verifyManagedSchemaV29(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err == nil {
		if err := applyPartnerFeedbackV30(ctx, conn, base, v2, v7, v8, v9); err != nil {
			return "", err
		}
		return ResultApplied, nil
	}
	if err := verifyManagedSchemaV30(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err != nil {
		return "", fmt.Errorf("refusing non-exact managed schema for v30 partner feedback migration: %w", err)
	}
	return ResultAlready, nil
}

func verifyObjectInventoryV30(objects schemaObjects, base baselineDefinition, v2 incrementalMigrationDefinition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	filtered := objects
	for _, name := range partnerFeedbackV30NewTables {
		if !containsSchemaName(objects.tables, name) {
			return fmt.Errorf("v30 table %q is missing", name)
		}
		filtered.tables = removeSchemaName(filtered.tables, name)
	}
	return verifyObjectInventoryV29(filtered, base, v2, v7, v8, v9)
}

func partnerFeedbackV29Fingerprint(ctx context.Context, conn *sql.Conn) (string, error) {
	return schemaFingerprintExcluding(ctx, conn, partnerFeedbackV30NewTables, nil)
}

func applyPartnerFeedbackV30(ctx context.Context, conn *sql.Conn, base baselineDefinition, v2 incrementalMigrationDefinition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if _, err := conn.ExecContext(ctx, `INSERT INTO `+ledgerTable+` (version, checksum, state) VALUES (?, ?, 'applying')`, PartnerFeedbackV30Version, PartnerFeedbackV30Checksum); err != nil {
		return fmt.Errorf("record v30 partner feedback migration start: %w", err)
	}
	for i, statement := range partnerFeedbackV30Statements {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("apply v30 partner feedback change %d (v30 ledger remains incomplete): %w", i+1, err)
		}
	}
	objects, err := inspectObjects(ctx, conn)
	if err != nil {
		return err
	}
	if err := verifyObjectInventoryV30(objects, base, v2, v7, v8, v9); err != nil {
		return fmt.Errorf("post-apply v30 inventory verification failed (v30 ledger remains incomplete): %w", err)
	}
	v29Fingerprint, err := partnerFeedbackV29Fingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("compute immutable v29 schema fingerprint during v30 migration: %w", err)
	}
	var storedV29 string
	if err := conn.QueryRowContext(ctx, "SELECT schema_fingerprint FROM "+ledgerTable+" WHERE version=? AND checksum=? AND state='applied'", AIRequestIdempotencyV29Version, AIRequestIdempotencyV29Checksum).Scan(&storedV29); err != nil {
		return fmt.Errorf("read immutable v29 schema fingerprint during v30 migration: %w", err)
	}
	if storedV29 != v29Fingerprint {
		return fmt.Errorf("refusing v29 schema drift during v30 migration: stored %s, actual %s", storedV29, v29Fingerprint)
	}
	fingerprint, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("compute v30 installed schema fingerprint: %w", err)
	}
	result, err := conn.ExecContext(ctx, `UPDATE `+ledgerTable+` SET state='applied', schema_fingerprint=?, applied_at=CURRENT_TIMESTAMP WHERE version=? AND checksum=? AND state='applying'`, fingerprint, PartnerFeedbackV30Version, PartnerFeedbackV30Checksum)
	if err != nil {
		return fmt.Errorf("complete v30 schema version ledger: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("verify v30 schema version ledger update: %w", err)
	}
	if rows != 1 {
		return errors.New("v30 schema version ledger did not transition exactly once; it remains incomplete")
	}
	return nil
}

func verifyManagedSchemaV30(ctx context.Context, conn *sql.Conn, objects schemaObjects, base baselineDefinition, v2 incrementalMigrationDefinition, v3 adminAuthV3Definition, v4 otpSafetyV4Definition, v5 emailOTPSafetyV5Definition, v6 wholesaleRetailV6Definition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if err := verifyObjectInventoryV30(objects, base, v2, v7, v8, v9); err != nil {
		return err
	}
	rows, err := conn.QueryContext(ctx, "SELECT version, checksum, state, schema_fingerprint FROM "+ledgerTable+" ORDER BY version")
	if err != nil {
		return fmt.Errorf("read v30 schema version ledger: %w", err)
	}
	type ledgerEntry struct {
		version, checksum, state string
		fingerprint              sql.NullString
	}
	entries := make([]ledgerEntry, 0, 30)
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
	if len(entries) != 30 {
		return fmt.Errorf("refusing v30 ledger with %d rows; expected exactly immutable v1-v30 rows", len(entries))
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
	v29Actual, err := partnerFeedbackV29Fingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("verify v29 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[AIRequestIdempotencyV29Version].fingerprint.String; stored != v29Actual {
		return fmt.Errorf("refusing v29 schema drift: stored fingerprint %s, actual %s", stored, v29Actual)
	}
	actual, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("verify v30 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[PartnerFeedbackV30Version].fingerprint.String; stored != actual {
		return fmt.Errorf("refusing v30 schema drift: stored fingerprint %s, actual %s", stored, actual)
	}
	return nil
}
