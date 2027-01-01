package schema

import (
	"context"
	"testing"
)

func TestMySQLV36HubVerify(t *testing.T) {
	control, baseConfig := openSafeMySQLTestServer(t)
	db := createTestDatabase(t, control, baseConfig)
	ctx := context.Background()
	first, err := ApplyLatest(ctx, db)
	if err != nil || first != ResultApplied {
		t.Fatalf("apply latest: %q %v", first, err)
	}
	var rows, applied int
	if err := db.QueryRow("SELECT COUNT(*), SUM(state='applied') FROM " + ledgerTable).Scan(&rows, &applied); err != nil {
		t.Fatal(err)
	}
	if rows != 36 || applied != 36 {
		t.Fatalf("ledger rows=%d applied=%d want 36/36", rows, applied)
	}
	var cols int
	if err := db.QueryRow("SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='experience_share_configs' AND COLUMN_NAME IN ('entries','coupon_enabled','coupon_title','coupon_amount','coupon_threshold','coupon_valid_days')").Scan(&cols); err != nil {
		t.Fatal(err)
	}
	if cols != 6 {
		t.Fatalf("v36 columns=%d want 6", cols)
	}
	second, err := ApplyLatest(ctx, db)
	if err != nil || second != ResultAlready {
		t.Fatalf("rerun: %q %v", second, err)
	}
	t.Logf("v36 ledger 36/36 columns 6 rerun already")
}
