package schema

import (
	"context"
	"strings"
	"testing"
)

func TestAnalyticsDedupeV23DefinitionIsChecksumPinned(t *testing.T) {
	if err := validateAnalyticsDedupeV23Definition(); err != nil {
		t.Fatal(err)
	}
	if AnalyticsDedupeV23Version != "schema-v23-analytics-dedupe-20261205" {
		t.Fatalf("v23 version=%q", AnalyticsDedupeV23Version)
	}
	if LatestVersion != AIRequestIdempotencyV29Version {
		t.Fatalf("LatestVersion=%q, want %q", LatestVersion, QueryIndexesV24Version)
	}
	if len(analyticsDedupeV23Statements) != 1 || !strings.Contains(analyticsDedupeV23Statements[0], "merchant_analytics_dedupe") || !strings.Contains(analyticsDedupeV23Statements[0], "PRIMARY KEY (`dedupe_key`)") {
		t.Fatalf("unexpected v23 statement inventory: %v", analyticsDedupeV23Statements)
	}
}

func TestMySQLAnalyticsDedupeV23Migration(t *testing.T) {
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
	if result, err := ApplyAnalyticsDedupeV23(ctx, db); err != nil || result != ResultApplied {
		t.Fatalf("upgrade exact v22 to v23: result=%q err=%v", result, err)
	}
	if result, err := ApplyAnalyticsDedupeV23(ctx, db); err != nil || result != ResultAlready {
		t.Fatalf("repeat exact v23 migration: result=%q err=%v", result, err)
	}
	if result, err := ApplyLatest(ctx, db); err != nil || result != ResultApplied {
		t.Fatalf("latest upgrade after v23 to v24: result=%q err=%v", result, err)
	}
	if result, err := ApplyLatest(ctx, db); err != nil || result != ResultAlready {
		t.Fatalf("latest verification after v24 upgrade: result=%q err=%v", result, err)
	}
	assertLatestInventory(t, db)
}
