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
	CouponLockChannelV22Version  = "schema-v22-coupon-lock-channel-20261205"
	CouponLockChannelV22Checksum = "3b32177e2a46ae0ac2bea4f699229083c3708f580c1619468cb58a9c4bb9bb1a"
)

// couponLockChannelV22NewColumns lists the columns v22 appends, so the stored v21
// fingerprint can be re-verified by excluding exactly these columns.
var couponLockChannelV22NewColumns = []schemaColumn{
	{table: "referral_coupons", column: "channel_source"},
	{table: "referral_coupons", column: "locked_order_id"},
	{table: "referral_coupons", column: "locked_at"},
}

// couponLockChannelV22Statements adds coupon channel attribution and the
// unpaid-order lock. Legacy segment/poster coupons are backfilled by their
// issuing path; everything else remains manual.
var couponLockChannelV22Statements = []string{
	"ALTER TABLE `referral_coupons` ADD COLUMN `channel_source` varchar(30) NOT NULL DEFAULT 'manual'",
	"ALTER TABLE `referral_coupons` ADD COLUMN `locked_order_id` bigint unsigned NULL",
	"ALTER TABLE `referral_coupons` ADD COLUMN `locked_at` datetime(3) NULL",
	"UPDATE `referral_coupons` SET `channel_source` = 'targeted' WHERE `owner_type` LIKE 'segment\\_%' OR `remark` LIKE 'segment_coupon_batch:%'",
	"UPDATE `referral_coupons` SET `channel_source` = 'poster' WHERE `share_campaign_id` IS NOT NULL AND `channel_source` = 'manual'",
}

func validateCouponLockChannelV22Definition() error {
	material := append([]string{CouponLockChannelV22Version}, couponLockChannelV22Statements...)
	sum := sha256.Sum256([]byte(strings.Join(material, "\n")))
	if got := fmt.Sprintf("%x", sum); got != CouponLockChannelV22Checksum {
		return fmt.Errorf("coupon lock/channel v22 checksum mismatch: definition %s, expected %s", got, CouponLockChannelV22Checksum)
	}
	return nil
}

// ApplyCouponLockChannelV22 appends coupon lock/channel columns on an exact
// managed v21 schema. It creates no tables or constraints.
func ApplyCouponLockChannelV22(ctx context.Context, db *sql.DB) (Result, error) {
	base, err := loadBaseline()
	if err != nil {
		return "", err
	}
	v2, err := loadManualReviewV2()
	if err != nil {
		return "", err
	}
	v3, err := loadAdminAuthV3()
	if err != nil {
		return "", err
	}
	v4, err := loadOTPSafetyV4()
	if err != nil {
		return "", err
	}
	v5, err := loadEmailOTPSafetyV5()
	if err != nil {
		return "", err
	}
	v6, err := loadWholesaleRetailV6()
	if err != nil {
		return "", err
	}
	v7, err := loadPlatformExpensesV7()
	if err != nil {
		return "", err
	}
	v8, err := loadPlatformExpenseReversalsV8()
	if err != nil {
		return "", err
	}
	v9, err := loadTableOrderingV9()
	if err != nil {
		return "", err
	}
	if err := validateCouponLockChannelV22Definition(); err != nil {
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
	if err := verifyManagedSchemaV21(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err == nil {
		if err := applyCouponLockChannelV22(ctx, conn, base, v2, v7, v8, v9); err != nil {
			return "", err
		}
		return ResultApplied, nil
	}
	if err := verifyManagedSchemaV22(ctx, conn, objects, base, v2, v3, v4, v5, v6, v7, v8, v9); err != nil {
		return "", fmt.Errorf("refusing non-exact managed schema for v22 coupon lock/channel migration: %w", err)
	}
	return ResultAlready, nil
}

func applyCouponLockChannelV22(ctx context.Context, conn *sql.Conn, base baselineDefinition, v2 incrementalMigrationDefinition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if _, err := conn.ExecContext(ctx, `INSERT INTO `+ledgerTable+` (version, checksum, state) VALUES (?, ?, 'applying')`, CouponLockChannelV22Version, CouponLockChannelV22Checksum); err != nil {
		return fmt.Errorf("record v22 coupon lock/channel migration start: %w", err)
	}
	for i, statement := range couponLockChannelV22Statements {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("apply v22 coupon lock/channel change %d (v22 ledger remains incomplete): %w", i+1, err)
		}
	}
	if err := verifyCouponLockChannelV22Columns(ctx, conn); err != nil {
		return fmt.Errorf("verify v22 coupon lock/channel columns (v22 ledger remains incomplete): %w", err)
	}
	if err := verifyLoginLockV21Columns(ctx, conn); err != nil {
		return fmt.Errorf("verify v21 login lock columns during v22 migration (v22 ledger remains incomplete): %w", err)
	}
	objects, err := inspectObjects(ctx, conn)
	if err != nil {
		return err
	}
	if err := verifyObjectInventoryV18(objects, base, v2, v7, v8, v9); err != nil {
		return fmt.Errorf("post-apply v22 inventory verification failed (v22 ledger remains incomplete): %w", err)
	}
	v21Fingerprint, err := schemaFingerprintExcludingColumns(ctx, conn, nil, nil, couponLockChannelV22NewColumns)
	if err != nil {
		return fmt.Errorf("compute immutable v21 schema fingerprint during v22 migration: %w", err)
	}
	var storedV21 string
	if err := conn.QueryRowContext(ctx, "SELECT schema_fingerprint FROM "+ledgerTable+" WHERE version=? AND checksum=? AND state='applied'", LoginLockV21Version, LoginLockV21Checksum).Scan(&storedV21); err != nil {
		return fmt.Errorf("read immutable v21 schema fingerprint during v22 migration: %w", err)
	}
	if storedV21 != v21Fingerprint {
		return fmt.Errorf("refusing v21 schema drift during v22 migration: stored %s, actual %s", storedV21, v21Fingerprint)
	}
	fingerprint, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("compute v22 installed schema fingerprint: %w", err)
	}
	result, err := conn.ExecContext(ctx, `UPDATE `+ledgerTable+` SET state='applied', schema_fingerprint=?, applied_at=CURRENT_TIMESTAMP WHERE version=? AND checksum=? AND state='applying'`, fingerprint, CouponLockChannelV22Version, CouponLockChannelV22Checksum)
	if err != nil {
		return fmt.Errorf("complete v22 schema version ledger: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("verify v22 schema version ledger update: %w", err)
	}
	if rows != 1 {
		return errors.New("v22 schema version ledger did not transition exactly once; it remains incomplete")
	}
	return nil
}

func verifyManagedSchemaV22(ctx context.Context, conn *sql.Conn, objects schemaObjects, base baselineDefinition, v2 incrementalMigrationDefinition, v3 adminAuthV3Definition, v4 otpSafetyV4Definition, v5 emailOTPSafetyV5Definition, v6 wholesaleRetailV6Definition, v7 platformExpensesV7Definition, v8 platformExpenseReversalsV8Definition, v9 tableOrderingV9Definition) error {
	if err := verifyTableBoardStatesV19Constraint(ctx, conn); err != nil {
		return err
	}
	if err := verifyLoginLockV21Columns(ctx, conn); err != nil {
		return err
	}
	if err := verifyCouponLockChannelV22Columns(ctx, conn); err != nil {
		return err
	}
	if err := verifySupportTicketsV18Tables(ctx, conn); err != nil {
		return err
	}
	if err := verifyObjectInventoryV18(objects, base, v2, v7, v8, v9); err != nil {
		return err
	}
	rows, err := conn.QueryContext(ctx, "SELECT version, checksum, state, schema_fingerprint FROM "+ledgerTable+" ORDER BY version")
	if err != nil {
		return fmt.Errorf("read v22 schema version ledger: %w", err)
	}
	type ledgerEntry struct {
		version, checksum, state string
		fingerprint              sql.NullString
	}
	entries := make([]ledgerEntry, 0, 22)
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
	if len(entries) != 22 {
		return fmt.Errorf("refusing v22 ledger with %d rows; expected exactly immutable v1-v22 rows", len(entries))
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
	v21Actual, err := schemaFingerprintExcludingColumns(ctx, conn, nil, nil, couponLockChannelV22NewColumns)
	if err != nil {
		return fmt.Errorf("verify v21 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[LoginLockV21Version].fingerprint.String; stored != v21Actual {
		return fmt.Errorf("refusing v21 schema drift: stored fingerprint %s, actual %s", stored, v21Actual)
	}
	actual, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("verify v22 managed schema fingerprint: %w", err)
	}
	if stored := byVersion[CouponLockChannelV22Version].fingerprint.String; stored != actual {
		return fmt.Errorf("refusing v22 schema drift: stored fingerprint %s, actual %s", stored, actual)
	}
	_ = v6
	return nil
}

func verifyCouponLockChannelV22Columns(ctx context.Context, conn *sql.Conn) error {
	type columnSpec struct {
		columnType, nullable, defaultValue string
	}
	want := map[string]columnSpec{
		"channel_source":  {columnType: "varchar(30)", nullable: "NO", defaultValue: "manual"},
		"locked_order_id": {columnType: "bigint unsigned", nullable: "YES", defaultValue: "<NULL>"},
		"locked_at":       {columnType: "datetime(3)", nullable: "YES", defaultValue: "<NULL>"},
	}
	rows, err := conn.QueryContext(ctx, `SELECT COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE, COALESCE(CAST(COLUMN_DEFAULT AS CHAR), '<NULL>')
		FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='referral_coupons' AND COLUMN_NAME IN ('channel_source','locked_order_id','locked_at')
		ORDER BY COLUMN_NAME`)
	if err != nil {
		return fmt.Errorf("inspect v22 coupon lock/channel columns: %w", err)
	}
	defer rows.Close()
	found := 0
	for rows.Next() {
		var columnName string
		var got columnSpec
		if err := rows.Scan(&columnName, &got.columnType, &got.nullable, &got.defaultValue); err != nil {
			return err
		}
		expected, ok := want[columnName]
		if !ok || got != expected {
			return fmt.Errorf("v22 column referral_coupons.%s mismatch: found %+v, expected %+v", columnName, got, expected)
		}
		found++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if found != len(want) {
		return fmt.Errorf("v22 coupon lock/channel column count mismatch: found %d, expected %d", found, len(want))
	}
	return nil
}
