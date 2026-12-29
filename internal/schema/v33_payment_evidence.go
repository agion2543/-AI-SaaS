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
	PaymentEvidenceV33Version  = "schema-v33-payment-account-type-evidence-20261227"
	PaymentEvidenceV33Checksum = "c7d6d83913f160a961c13acb43ad1fb4a84294fb0e0e5932092cec8aedc4dae8"
)

var paymentEvidenceV33NewColumns = []schemaColumn{
	{table: "merchant_payment_configs", column: "account_type"},
	{table: "payment_records", column: "evidence_note"},
	{table: "payment_records", column: "actual_amount_cents"},
	{table: "payment_records", column: "evidence_paid_at"},
}

// paymentEvidenceV33Statements adds batch-L columns: the receiving
// account type declaration (personal/merchant, empty on legacy rows
// until the merchant re-saves) and the subscription manual-confirm
// evidence fields on payment_records. Purely additive.
var paymentEvidenceV33Statements = []string{
	"ALTER TABLE `merchant_payment_configs` ADD COLUMN `account_type` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT ''",
	"ALTER TABLE `payment_records` ADD COLUMN `evidence_note` varchar(500) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT '', ADD COLUMN `actual_amount_cents` bigint NOT NULL DEFAULT '0', ADD COLUMN `evidence_paid_at` datetime(3) DEFAULT NULL",
}

func validatePaymentEvidenceV33Definition() error {
	material := append([]string{PaymentEvidenceV33Version}, paymentEvidenceV33Statements...)
	sum := sha256.Sum256([]byte(strings.Join(material, "\n")))
	if got := fmt.Sprintf("%x", sum); got != PaymentEvidenceV33Checksum {
		return fmt.Errorf("payment evidence v33 checksum mismatch: definition %s, expected %s", got, PaymentEvidenceV33Checksum)
	}
	return nil
}

func ApplyPaymentEvidenceV33(ctx context.Context, db *sql.DB) (Result, error) {
	base, v2, v3, v4, v5, v6, v7, v8, v9, err := loadV26Deps()
	if err != nil {
		return "", err
	}
	if err := validatePaymentEvidenceV33Definition(); err != nil {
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
	if err := verifyManagedSchemaV32(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err == nil {
		if err := applyPaymentEvidenceV33(ctx, conn, base, v2, v7, v8, v9); err != nil {
			return "", err
		}
		return ResultApplied, nil
	}
	if err := verifyManagedSchemaV33(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err != nil {
		return "", fmt.Errorf("refusing non-exact managed schema for v33 payment evidence migration: %w", err)
	}
	return ResultAlready, nil
}

func paymentEvidenceV32Fingerprint(ctx context.Context, conn *sql.Conn) (string, error) {
	return schemaFingerprintExcludingColumns(ctx, conn, nil, nil, paymentEvidenceV33NewColumns)
}

func applyPaymentEvidenceV33(ctx context.Context, conn *sql.Conn, base baselineDefinition, v2 incrementalMigrationDefinition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if _, err := conn.ExecContext(ctx, `INSERT INTO `+ledgerTable+` (version, checksum, state) VALUES (?, ?, 'applying')`, PaymentEvidenceV33Version, PaymentEvidenceV33Checksum); err != nil {
		return fmt.Errorf("record v33 payment evidence migration start: %w", err)
	}
	for i, statement := range paymentEvidenceV33Statements {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("apply v33 payment evidence change %d (v33 ledger remains incomplete): %w", i+1, err)
		}
	}
	if err := verifyPaymentEvidenceV33Columns(ctx, conn); err != nil {
		return fmt.Errorf("verify v33 payment evidence columns (v33 ledger remains incomplete): %w", err)
	}
	objects, err := inspectObjects(ctx, conn)
	if err != nil {
		return err
	}
	if err := verifyObjectInventoryV31(objects, base, v2, v7, v8, v9); err != nil {
		return fmt.Errorf("post-apply v33 inventory verification failed (v33 ledger remains incomplete): %w", err)
	}
	v32Fingerprint, err := paymentEvidenceV32Fingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("compute immutable v32 schema fingerprint during v33 migration: %w", err)
	}
	var storedV32 string
	if err := conn.QueryRowContext(ctx, "SELECT schema_fingerprint FROM "+ledgerTable+" WHERE version=? AND checksum=? AND state='applied'", TaskDueCompletionV32Version, TaskDueCompletionV32Checksum).Scan(&storedV32); err != nil {
		return fmt.Errorf("read immutable v32 schema fingerprint during v33 migration: %w", err)
	}
	if storedV32 != v32Fingerprint {
		return fmt.Errorf("refusing v32 schema drift during v33 migration: stored %s, actual %s", storedV32, v32Fingerprint)
	}
	fingerprint, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("compute v33 installed schema fingerprint: %w", err)
	}
	result, err := conn.ExecContext(ctx, `UPDATE `+ledgerTable+` SET state='applied', schema_fingerprint=?, applied_at=CURRENT_TIMESTAMP WHERE version=? AND checksum=? AND state='applying'`, fingerprint, PaymentEvidenceV33Version, PaymentEvidenceV33Checksum)
	if err != nil {
		return fmt.Errorf("complete v33 schema version ledger: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("verify v33 schema version ledger update: %w", err)
	}
	if rows != 1 {
		return errors.New("v33 schema version ledger did not transition exactly once; it remains incomplete")
	}
	return nil
}

func verifyManagedSchemaV33(ctx context.Context, conn *sql.Conn, objects schemaObjects, base baselineDefinition, v2 incrementalMigrationDefinition, v3 adminAuthV3Definition, v4 otpSafetyV4Definition, v5 emailOTPSafetyV5Definition, v6 wholesaleRetailV6Definition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if err := verifyPaymentEvidenceV33Columns(ctx, conn); err != nil {
		return err
	}
	if err := verifyObjectInventoryV31(objects, base, v2, v7, v8, v9); err != nil {
		return err
	}
	rows, err := conn.QueryContext(ctx, "SELECT version, checksum, state, schema_fingerprint FROM "+ledgerTable+" ORDER BY version")
	if err != nil {
		return fmt.Errorf("read v33 schema version ledger: %w", err)
	}
	type ledgerEntry struct {
		version, checksum, state string
		fingerprint              sql.NullString
	}
	entries := make([]ledgerEntry, 0, 33)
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
	if len(entries) != 33 {
		return fmt.Errorf("refusing v33 ledger with %d rows; expected exactly immutable v1-v33 rows", len(entries))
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
		{TaskDueCompletionV32Version, TaskDueCompletionV32Checksum},
		{PaymentEvidenceV33Version, PaymentEvidenceV33Checksum},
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
	v32Actual, err := paymentEvidenceV32Fingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("verify v32 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[TaskDueCompletionV32Version].fingerprint.String; stored != v32Actual {
		return fmt.Errorf("refusing v32 schema drift: stored fingerprint %s, actual %s", stored, v32Actual)
	}
	actual, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("verify v33 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[PaymentEvidenceV33Version].fingerprint.String; stored != actual {
		return fmt.Errorf("refusing v33 schema drift: stored fingerprint %s, actual %s", stored, actual)
	}
	return nil
}

func verifyPaymentEvidenceV33Columns(ctx context.Context, conn *sql.Conn) error {
	want := map[string][3]string{
		"merchant_payment_configs.account_type": {"varchar(20)", "NO", "merchant_payment_configs"},
		"payment_records.evidence_note":         {"varchar(500)", "NO", "payment_records"},
		"payment_records.actual_amount_cents":   {"bigint", "NO", "payment_records"},
		"payment_records.evidence_paid_at":      {"datetime(3)", "YES", "payment_records"},
	}
	rows, err := conn.QueryContext(ctx, `SELECT TABLE_NAME, COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND ((TABLE_NAME='merchant_payment_configs' AND COLUMN_NAME='account_type') OR (TABLE_NAME='payment_records' AND COLUMN_NAME IN ('evidence_note','actual_amount_cents','evidence_paid_at')))`)
	if err != nil {
		return fmt.Errorf("inspect v33 payment evidence columns: %w", err)
	}
	defer rows.Close()
	found := 0
	for rows.Next() {
		var table, name, columnType, nullable string
		if err := rows.Scan(&table, &name, &columnType, &nullable); err != nil {
			return err
		}
		key := table + "." + name
		if want[key][0] != columnType || want[key][1] != nullable {
			return fmt.Errorf("v33 column %s mismatch: found %s/%s, expected %v", key, columnType, nullable, want[key])
		}
		found++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if found != len(want) {
		return fmt.Errorf("v33 payment evidence column count mismatch: found %d, expected %d", found, len(want))
	}
	return nil
}
