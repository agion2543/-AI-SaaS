package schema

import (
	"context"
	"strings"
	"testing"
)

func TestCouponLockChannelV22DefinitionIsChecksumPinned(t *testing.T) {
	if err := validateCouponLockChannelV22Definition(); err != nil {
		t.Fatal(err)
	}
	if CouponLockChannelV22Version != "schema-v22-coupon-lock-channel-20261205" {
		t.Fatalf("v22 version=%q", CouponLockChannelV22Version)
	}
	if LatestVersion != AIRequestIdempotencyV29Version {
		t.Fatalf("LatestVersion=%q, want %q", LatestVersion, QueryIndexesV24Version)
	}
	if len(couponLockChannelV22Statements) != 5 || !strings.Contains(couponLockChannelV22Statements[0], "channel_source") || !strings.Contains(couponLockChannelV22Statements[1], "locked_order_id") {
		t.Fatalf("unexpected v22 statement inventory: %v", couponLockChannelV22Statements)
	}
}

func TestMySQLCouponLockChannelV22Migration(t *testing.T) {
	control, baseConfig := openSafeMySQLTestServer(t)
	ctx := context.Background()
	db := createTestDatabase(t, control, baseConfig)
	createExactV20LoginLockSchema(t, ctx, db)
	if result, err := ApplyLoginLockV21(ctx, db); err != nil || result != ResultApplied {
		t.Fatalf("create exact v21 schema: result=%q err=%v", result, err)
	}
	if result, err := ApplyCouponLockChannelV22(ctx, db); err != nil || result != ResultApplied {
		t.Fatalf("upgrade exact v21 to v22: result=%q err=%v", result, err)
	}
	if result, err := ApplyCouponLockChannelV22(ctx, db); err != nil || result != ResultAlready {
		t.Fatalf("repeat exact v22 migration: result=%q err=%v", result, err)
	}
	if result, err := ApplyLatest(ctx, db); err != nil || result != ResultApplied {
		t.Fatalf("latest upgrade after v22 to v23: result=%q err=%v", result, err)
	}
	if result, err := ApplyLatest(ctx, db); err != nil || result != ResultAlready {
		t.Fatalf("latest verification after v23 upgrade: result=%q err=%v", result, err)
	}
	assertLatestInventory(t, db)
}
