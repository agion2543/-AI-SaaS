package schema

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// LatestVersion is the newest managed schema version ApplyLatest can
// install. Keep it in step with the last entry of the steps list in
// ApplyLatest so operator output never prints a stale version.
const LatestVersion = ExperienceRewardV38Version

// ApplyLatest installs v1 into a genuinely empty schema, then appends the
// subscription manual-review v2, administrator auth-version v3, phone OTP
// safety v4, email OTP safety v5, light wholesale/retail v6, append-only
// platform expenses v7, expense reversal v8, shared table-ordering v9,
// merchant table-label v10, order-items/channel v11, AI cost-control
// v12, announcements/maintenance/P3 data-foundation v13, and platform
// finance v14 (expense categories/fields, time logs, income records),
// refund review v15 (payment-record operator, refund review columns) and
// customer profiles v16 (materialized per-customer aggregates + backfill)
// and merchant onboarding v17 (review columns on merchants) and support
// tickets v18 (lightweight merchant support-ticket table), table-board
// service states v19 (dining/cleaning table-session statuses) and table
// add-dishes v20 (occupancy-cycle columns for multi-round dining) and login
// lock v21 (persistent account-level password failure state) and coupon
// lock/channel v22 (unpaid-order coupon lock + channel attribution) and
// analytics dedupe v23 (atomic exposure-event dedupe table) and query
// indexes v24 (composite indexes for audit/order/coupon/customer lists)
// and dynamic payment v25 (owner channel configs + payment intents)
// and platform matrix v26 (manual-entry platform snapshots + content
// schedule) and suggestion action v27 (visibility/evidence/feedback)
// and payment mark events v28 (append-only marked/rejected/confirmed
// events plus order cycle projection), partner feedback tickets v30
// merchant monthly goals v31, task due/completion v32 and payment
// account-type/evidence v33, experience-share v34 and experience storefront fields v35 and experience hub v36 and experience feedback v37 and experience reward v38 migrations.
// Existing schemas are accepted only when they are exact
// managed versions; legacy and unknown databases stay fail-closed.
func ApplyLatest(ctx context.Context, db *sql.DB) (Result, error) {
	type migrationStep struct {
		version string
		apply   func(context.Context, *sql.DB) (Result, error)
	}
	steps := []migrationStep{
		{ManualReviewV2Version, ApplyManualReviewV2},
		{AdminAuthV3Version, ApplyAdminAuthVersionV3},
		{OTPSafetyV4Version, ApplyOTPSafetyV4},
		{EmailOTPSafetyV5Version, ApplyEmailOTPSafetyV5},
		{WholesaleRetailV6Version, ApplyWholesaleRetailV6},
		{PlatformExpensesV7Version, ApplyPlatformExpensesV7},
		{PlatformExpenseReversalsV8Version, ApplyPlatformExpenseReversalsV8},
		{TableOrderingV9Version, ApplyTableOrderingV9},
		{TableLabelsV10Version, ApplyTableLabelsV10},
		{OrderItemsV11Version, ApplyOrderItemsV11},
		{AICostControlV12Version, ApplyAICostControlV12},
		{AnnouncementsMaintenanceV13Version, ApplyAnnouncementsMaintenanceV13},
		{PlatformFinanceV14Version, ApplyPlatformFinanceV14},
		{RefundReviewV15Version, ApplyRefundReviewV15},
		{CustomerProfilesV16Version, ApplyCustomerProfilesV16},
		{MerchantOnboardingV17Version, ApplyMerchantOnboardingV17},
		{SupportTicketsV18Version, ApplySupportTicketsV18},
		{TableBoardStatesV19Version, ApplyTableBoardStatesV19},
		{TableAddDishesV20Version, ApplyTableAddDishesV20},
		{LoginLockV21Version, ApplyLoginLockV21},
		{CouponLockChannelV22Version, ApplyCouponLockChannelV22},
		{AnalyticsDedupeV23Version, ApplyAnalyticsDedupeV23},
		{QueryIndexesV24Version, ApplyQueryIndexesV24},
		{DynamicPaymentV25Version, ApplyDynamicPaymentV25},
		{PlatformMatrixV26Version, ApplyPlatformMatrixV26},
		{SuggestionActionV27Version, ApplySuggestionActionV27},
		{PaymentMarkEventsV28Version, ApplyPaymentMarkEventsV28},
		{AIRequestIdempotencyV29Version, ApplyAIRequestIdempotencyV29},
		{PartnerFeedbackV30Version, ApplyPartnerFeedbackV30},
		{MerchantMonthlyGoalV31Version, ApplyMerchantMonthlyGoalV31},
		{TaskDueCompletionV32Version, ApplyTaskDueCompletionV32},
		{PaymentEvidenceV33Version, ApplyPaymentEvidenceV33},
		{ExperienceShareV34Version, ApplyExperienceShareV34},
		{ExperienceStorefrontV35Version, ApplyExperienceStorefrontV35},
		{ExperienceHubV36Version, ApplyExperienceHubV36},
		{ExperienceFeedbackV37Version, ApplyExperienceFeedbackV37},
		{ExperienceRewardV38Version, ApplyExperienceRewardV38},
	}
	continueFrom := func(version string, prior Result) (Result, error) {
		current := -1
		for i := range steps {
			if steps[i].version == version {
				current = i
				break
			}
		}
		if version == BaselineVersion {
			current = -1
		} else if current < 0 {
			return "", fmt.Errorf("unknown managed schema version %q", version)
		}
		applied := prior == ResultApplied
		for _, step := range steps[current+1:] {
			result, err := step.apply(ctx, db)
			if err != nil {
				return "", err
			}
			if result == ResultApplied {
				applied = true
			}
		}
		if applied {
			return ResultApplied, nil
		}
		return ResultAlready, nil
	}

	v1Result, v1Err := ApplyCandidate(ctx, db)
	if v1Err == nil {
		return continueFrom(BaselineVersion, v1Result)
	}

	// Probe from newest to oldest. Each migration verifies an exact managed
	// source schema before it can write, so failed probes leave the database
	// untouched; a successful probe is then advanced through every later step.
	probes := []migrationStep{
		{ExperienceRewardV38Version, ApplyExperienceRewardV38},
		{ExperienceFeedbackV37Version, ApplyExperienceFeedbackV37},
		{ExperienceHubV36Version, ApplyExperienceHubV36},
		{ExperienceStorefrontV35Version, ApplyExperienceStorefrontV35},
		{ExperienceShareV34Version, ApplyExperienceShareV34},
		{PaymentEvidenceV33Version, ApplyPaymentEvidenceV33},
		{TaskDueCompletionV32Version, ApplyTaskDueCompletionV32},
		{MerchantMonthlyGoalV31Version, ApplyMerchantMonthlyGoalV31},
		{PartnerFeedbackV30Version, ApplyPartnerFeedbackV30},
		{PaymentMarkEventsV28Version, ApplyPaymentMarkEventsV28},
		{AIRequestIdempotencyV29Version, ApplyAIRequestIdempotencyV29},
		{SuggestionActionV27Version, ApplySuggestionActionV27},
		{PlatformMatrixV26Version, ApplyPlatformMatrixV26},
		{DynamicPaymentV25Version, ApplyDynamicPaymentV25},
		{QueryIndexesV24Version, ApplyQueryIndexesV24},
		{AnalyticsDedupeV23Version, ApplyAnalyticsDedupeV23},
		{CouponLockChannelV22Version, ApplyCouponLockChannelV22},
		{LoginLockV21Version, ApplyLoginLockV21},
		{TableAddDishesV20Version, ApplyTableAddDishesV20},
		{TableBoardStatesV19Version, ApplyTableBoardStatesV19},
		{SupportTicketsV18Version, ApplySupportTicketsV18},
		{MerchantOnboardingV17Version, ApplyMerchantOnboardingV17},
		{CustomerProfilesV16Version, ApplyCustomerProfilesV16},
		{RefundReviewV15Version, ApplyRefundReviewV15},
		{PlatformFinanceV14Version, ApplyPlatformFinanceV14},
		{AnnouncementsMaintenanceV13Version, ApplyAnnouncementsMaintenanceV13},
		{AICostControlV12Version, ApplyAICostControlV12},
		{OrderItemsV11Version, ApplyOrderItemsV11},
		{TableLabelsV10Version, ApplyTableLabelsV10},
		{TableOrderingV9Version, ApplyTableOrderingV9},
		{PlatformExpenseReversalsV8Version, ApplyPlatformExpenseReversalsV8},
		{PlatformExpensesV7Version, ApplyPlatformExpensesV7},
		{WholesaleRetailV6Version, ApplyWholesaleRetailV6},
		{EmailOTPSafetyV5Version, ApplyEmailOTPSafetyV5},
		{OTPSafetyV4Version, ApplyOTPSafetyV4},
		{AdminAuthV3Version, ApplyAdminAuthVersionV3},
		{ManualReviewV2Version, ApplyManualReviewV2},
	}
	probeErrors := make([]error, 0, len(probes))
	for _, probe := range probes {
		result, err := probe.apply(ctx, db)
		if err != nil {
			probeErrors = append(probeErrors, err)
			continue
		}
		return continueFrom(probe.version, result)
	}
	// Preserve the baseline verifier's explicit checksum refusal. Otherwise,
	// prefer the most specific lower-version schema/ledger error over the
	// initial v1 probe error, which often only reports an inventory mismatch.
	if strings.Contains(v1Err.Error(), "checksum mismatch") {
		return "", v1Err
	}
	for _, probeErr := range probeErrors {
		if strings.Contains(probeErr.Error(), "v7 schema drift") {
			return "", probeErr
		}
	}
	// A corrupted ledger row (e.g. a tampered v2 checksum) makes every
	// probe fail, but only the newer probes name the ledger problem: the
	// oldest probe (v2) re-verifies v1 without excluding later versions
	// and reports a phantom v1 drift instead. Prefer the specific
	// ledger/checksum error, newest probe first, so the operator is told
	// the real cause.
	for _, probeErr := range probeErrors {
		if strings.Contains(probeErr.Error(), "ledger entry") || strings.Contains(probeErr.Error(), "checksum mismatch") {
			return "", probeErr
		}
	}
	for i := len(probeErrors) - 1; i >= 0; i-- {
		message := probeErrors[i].Error()
		if strings.Contains(message, "schema drift") || strings.Contains(message, "ledger entry") || strings.Contains(message, "checksum mismatch") {
			return "", probeErrors[i]
		}
	}
	return "", v1Err
}

// ApplyManualReviewV2 adds the narrowly scoped append-only historical
// subscription review record and audit tables to a checksum-pinned managed v1.
func ApplyManualReviewV2(ctx context.Context, db *sql.DB) (Result, error) {
	base, err := loadBaseline()
	if err != nil {
		return "", err
	}
	migration, err := loadManualReviewV2()
	if err != nil {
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
	if verifyObjectInventory(objects, base) == nil {
		if err := verifyManagedSchema(ctx, conn, objects, base); err != nil {
			return "", fmt.Errorf("refusing v2 migration from an invalid v1 database: %w", err)
		}
		if err := applyManualReviewV2(ctx, conn, base, migration); err != nil {
			return "", err
		}
		return ResultApplied, nil
	}
	if err := verifyManagedSchemaV2(ctx, conn, objects, base, migration); err != nil {
		return "", fmt.Errorf("refusing non-exact managed schema for v2 migration: %w", err)
	}
	return ResultAlready, nil
}

func applyManualReviewV2(ctx context.Context, conn *sql.Conn, base baselineDefinition, migration incrementalMigrationDefinition) error {
	if _, err := conn.ExecContext(ctx, `INSERT INTO `+ledgerTable+` (version, checksum, state) VALUES (?, ?, 'applying')`, migration.version, migration.checksum); err != nil {
		return fmt.Errorf("record v2 subscription manual review migration start: %w", err)
	}
	// The audit table has a restrictive FK to the immutable review record, so
	// create the parent first rather than relying on lexical map ordering.
	tableNames := []string{"merchant_subscription_manual_reviews", "merchant_subscription_manual_review_audits"}
	for _, name := range tableNames {
		if _, err := conn.ExecContext(ctx, migration.tables[name]); err != nil {
			return fmt.Errorf("apply v2 subscription manual review table %q (v2 ledger remains incomplete): %w", name, err)
		}
	}
	triggerNames := make([]string, 0, len(migration.triggers))
	for name := range migration.triggers {
		triggerNames = append(triggerNames, name)
	}
	sort.Strings(triggerNames)
	for _, name := range triggerNames {
		if _, err := conn.ExecContext(ctx, migration.triggers[name].stmt); err != nil {
			return fmt.Errorf("apply v2 subscription manual review trigger %q (v2 ledger remains incomplete): %w", name, err)
		}
	}
	objects, err := inspectObjects(ctx, conn)
	if err != nil {
		return err
	}
	if err := verifyObjectInventoryV2(objects, base, migration); err != nil {
		return fmt.Errorf("post-apply v2 inventory verification failed (v2 ledger remains incomplete): %w", err)
	}
	v1Fingerprint, err := schemaFingerprintExcluding(ctx, conn, manualReviewV2TableNames(), manualReviewV2TriggerNames())
	if err != nil {
		return fmt.Errorf("verify v1 schema remained unchanged during v2 migration: %w", err)
	}
	var storedV1Fingerprint string
	if err := conn.QueryRowContext(ctx, "SELECT schema_fingerprint FROM "+ledgerTable+" WHERE version=? AND checksum=? AND state='applied'", BaselineVersion, base.checksum).Scan(&storedV1Fingerprint); err != nil {
		return fmt.Errorf("read immutable v1 fingerprint after v2 migration: %w", err)
	}
	if storedV1Fingerprint != v1Fingerprint {
		return fmt.Errorf("refusing v2 completion because the exact v1 schema fingerprint changed: stored %s, actual %s", storedV1Fingerprint, v1Fingerprint)
	}
	fingerprint, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("compute v2 installed schema fingerprint: %w", err)
	}
	result, err := conn.ExecContext(ctx, `UPDATE `+ledgerTable+`
		SET state='applied', schema_fingerprint=?, applied_at=CURRENT_TIMESTAMP
		WHERE version=? AND checksum=? AND state='applying'`, fingerprint, migration.version, migration.checksum)
	if err != nil {
		return fmt.Errorf("complete v2 schema version ledger: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("verify v2 schema version ledger update: %w", err)
	}
	if rows != 1 {
		return errors.New("v2 schema version ledger did not transition exactly once; it remains incomplete")
	}
	return nil
}

func verifyManagedSchemaV2(ctx context.Context, conn *sql.Conn, objects schemaObjects, base baselineDefinition, migration incrementalMigrationDefinition) error {
	if err := verifyObjectInventoryV2(objects, base, migration); err != nil {
		return err
	}
	rows, err := conn.QueryContext(ctx, "SELECT version, checksum, state, schema_fingerprint FROM "+ledgerTable+" ORDER BY version")
	if err != nil {
		return fmt.Errorf("read v2 schema version ledger: %w", err)
	}
	defer rows.Close()
	type ledgerEntry struct {
		version     string
		checksum    string
		state       string
		fingerprint sql.NullString
	}
	entries := make([]ledgerEntry, 0, 3)
	for rows.Next() {
		var entry ledgerEntry
		if err := rows.Scan(&entry.version, &entry.checksum, &entry.state, &entry.fingerprint); err != nil {
			return fmt.Errorf("scan v2 schema version ledger: %w", err)
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read v2 schema version ledger rows: %w", err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("close v2 schema version ledger rows: %w", err)
	}
	if len(entries) != 2 {
		return fmt.Errorf("refusing v2 ledger with %d rows; expected exactly the immutable v1 and v2 rows", len(entries))
	}
	entryByVersion := make(map[string]ledgerEntry, len(entries))
	for _, entry := range entries {
		entryByVersion[entry.version] = entry
	}
	v1, ok := entryByVersion[BaselineVersion]
	if !ok || v1.checksum != base.checksum || v1.state != "applied" || !v1.fingerprint.Valid || v1.fingerprint.String == "" {
		return errors.New("refusing missing, altered, or incomplete immutable v1 ledger entry")
	}
	v2, ok := entryByVersion[migration.version]
	if !ok || v2.checksum != migration.checksum || v2.state != "applied" || !v2.fingerprint.Valid || v2.fingerprint.String == "" {
		return errors.New("refusing missing, altered, or incomplete v2 ledger entry")
	}
	v1Fingerprint, err := schemaFingerprintExcluding(ctx, conn, manualReviewV2TableNames(), manualReviewV2TriggerNames())
	if err != nil {
		return fmt.Errorf("verify original v1 schema fingerprint: %w", err)
	}
	if v1.fingerprint.String != v1Fingerprint {
		return fmt.Errorf("refusing v1 schema drift: stored fingerprint %s, actual %s", v1.fingerprint.String, v1Fingerprint)
	}
	actualFingerprint, err := schemaFingerprint(ctx, conn)
	if err != nil {
		return fmt.Errorf("verify v2 managed schema fingerprint: %w", err)
	}
	if v2.fingerprint.String != actualFingerprint {
		return fmt.Errorf("refusing v2 schema drift: stored fingerprint %s, actual %s", v2.fingerprint.String, actualFingerprint)
	}
	return nil
}

func verifyObjectInventoryV2(objects schemaObjects, base baselineDefinition, migration incrementalMigrationDefinition) error {
	wantTables := make([]string, 0, len(base.tables)+len(migration.tables)+1)
	for name := range base.tables {
		wantTables = append(wantTables, name)
	}
	for name := range migration.tables {
		wantTables = append(wantTables, name)
	}
	wantTables = append(wantTables, ledgerTable)
	sort.Strings(wantTables)
	if !equalStringSets(objects.tables, wantTables) {
		return fmt.Errorf("table inventory mismatch: found %v, expected %v", objects.tables, wantTables)
	}
	wantTriggers := make([]string, 0, len(base.triggers)+len(migration.triggers))
	for name := range base.triggers {
		wantTriggers = append(wantTriggers, name)
	}
	for name := range migration.triggers {
		wantTriggers = append(wantTriggers, name)
	}
	sort.Strings(wantTriggers)
	if !equalStringSets(objects.triggers, wantTriggers) {
		return fmt.Errorf("trigger inventory mismatch: found %v, expected %v", objects.triggers, wantTriggers)
	}
	if len(objects.views) != 0 || len(objects.routines) != 0 || len(objects.events) != 0 {
		return fmt.Errorf("unexpected views, routines, or events found (views=%v routines=%v events=%v)", objects.views, objects.routines, objects.events)
	}
	return nil
}

func manualReviewV2TableNames() []string {
	return []string{"merchant_subscription_manual_review_audits", "merchant_subscription_manual_reviews"}
}

func equalStringSets(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	leftCopy := append([]string(nil), left...)
	rightCopy := append([]string(nil), right...)
	sort.Strings(leftCopy)
	sort.Strings(rightCopy)
	return equalStrings(leftCopy, rightCopy)
}

func manualReviewV2TriggerNames() []string {
	return []string{
		"trg_subscription_manual_review_audits_no_delete",
		"trg_subscription_manual_review_audits_no_update",
		"trg_subscription_manual_reviews_no_delete",
		"trg_subscription_manual_reviews_no_update",
	}
}
