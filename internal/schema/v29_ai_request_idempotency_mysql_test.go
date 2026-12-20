package schema

import (
	"context"
	"testing"
)

// TestMySQLAIRequestIdempotencyV29Evidence provides pass-level evidence for
// the v29 migration: full-chain upgrade, idempotent rerun, unknown-object
// rejection, and v28-structure drift rejection.
func TestMySQLAIRequestIdempotencyV29Evidence(t *testing.T) {
	control, baseConfig := openSafeMySQLTestServer(t)
	ctx := context.Background()
	db := createTestDatabase(t, control, baseConfig)

	first, err := ApplyLatest(ctx, db)
	if err != nil || first != ResultApplied {
		t.Fatalf("upgrade to v29: result=%q err=%v", first, err)
	}
	second, err := ApplyLatest(ctx, db)
	if err != nil || second != ResultAlready {
		t.Fatalf("rerun ApplyLatest: result=%q err=%v", second, err)
	}
	var cols int
	if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='merchant_ai_usage_logs' AND COLUMN_NAME IN ('request_key','content_hash','status','result_text') AND IS_NULLABLE='YES'`).Scan(&cols); err != nil || cols != 4 {
		t.Fatalf("v29 nullable columns=%d err=%v", cols, err)
	}

	if _, err := db.Exec(`ALTER TABLE merchant_ai_usage_logs ADD COLUMN unknown_probe_col int NULL`); err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyLatest(ctx, db); err == nil {
		t.Fatal("unknown column was not rejected")
	}
	if _, err := db.Exec(`ALTER TABLE merchant_ai_usage_logs DROP COLUMN unknown_probe_col`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`ALTER TABLE merchant_ai_usage_logs ADD INDEX idx_unknown_probe (scenario)`); err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyLatest(ctx, db); err == nil {
		t.Fatal("unknown index was not rejected")
	}
	if _, err := db.Exec(`ALTER TABLE merchant_ai_usage_logs DROP INDEX idx_unknown_probe`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`ALTER TABLE orders DROP INDEX idx_orders_payment_mark_expiry`); err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyLatest(ctx, db); err == nil {
		t.Fatal("v28 original index modification was not rejected")
	}
	if _, err := db.Exec(`ALTER TABLE orders MODIFY COLUMN payment_mark_cycle int unsigned NOT NULL DEFAULT 0`); err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyLatest(ctx, db); err == nil {
		t.Fatal("v28 structure drift was not rejected")
	}
}
