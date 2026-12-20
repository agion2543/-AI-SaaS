package schema

import (
	"context"
	"strings"
	"testing"
)

func TestQueryIndexesV24DefinitionIsChecksumPinned(t *testing.T) {
	if err := validateQueryIndexesV24Definition(); err != nil {
		t.Fatal(err)
	}
	if QueryIndexesV24Version != "schema-v24-query-indexes-20261206" {
		t.Fatalf("v24 version=%q", QueryIndexesV24Version)
	}
	if LatestVersion != AIRequestIdempotencyV29Version {
		t.Fatalf("LatestVersion=%q, want %q", LatestVersion, QueryIndexesV24Version)
	}
	if len(queryIndexesV24Statements) != 10 {
		t.Fatalf("unexpected v24 statement inventory: %v", queryIndexesV24Statements)
	}
	for i, statement := range queryIndexesV24Statements {
		if !strings.HasPrefix(statement, "ALTER TABLE `"+queryIndexesV24NewIndexes[i].table+"` ADD INDEX `"+queryIndexesV24NewIndexes[i].name+"`") {
			t.Fatalf("v24 statement %d does not add its inventoried index: %q", i+1, statement)
		}
	}
}

func TestMySQLQueryIndexesV24Migration(t *testing.T) {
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
	if result, err := ApplyQueryIndexesV24(ctx, db); err != nil || result != ResultApplied {
		t.Fatalf("upgrade exact v23 to v24: result=%q err=%v", result, err)
	}
	if result, err := ApplyQueryIndexesV24(ctx, db); err != nil || result != ResultAlready {
		t.Fatalf("repeat exact v24 migration: result=%q err=%v", result, err)
	}
	if result, err := ApplyLatest(ctx, db); err != nil || result != ResultAlready {
		t.Fatalf("latest verification after v24 upgrade: result=%q err=%v", result, err)
	}
	assertLatestInventory(t, db)
}
