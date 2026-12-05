package schema

import (
	"context"
	"database/sql"
	"strings"
	"testing"
)

func TestLoginLockV21DefinitionIsChecksumPinned(t *testing.T) {
	if err := validateLoginLockV21Definition(); err != nil {
		t.Fatal(err)
	}
	if LoginLockV21Version != "schema-v21-login-lock-20261203" {
		t.Fatalf("v21 version=%q", LoginLockV21Version)
	}
	if LatestVersion != CouponLockChannelV22Version {
		t.Fatalf("LatestVersion=%q, want %q", LatestVersion, CouponLockChannelV22Version)
	}
	if len(loginLockV21Statements) != 6 ||
		!strings.Contains(loginLockV21Statements[0], "users` ADD COLUMN `failed_login_attempts`") ||
		!strings.Contains(loginLockV21Statements[3], "admin_users` ADD COLUMN `failed_login_attempts`") {
		t.Fatalf("unexpected v21 statement inventory: %v", loginLockV21Statements)
	}
}

func TestMySQLLoginLockV21Migration(t *testing.T) {
	control, baseConfig := openSafeMySQLTestServer(t)
	ctx := context.Background()

	t.Run("exact v20 upgrade adds unlocked login state", func(t *testing.T) {
		db := createTestDatabase(t, control, baseConfig)
		createExactV20LoginLockSchema(t, ctx, db)

		if result, err := ApplyLoginLockV21(ctx, db); err != nil || result != ResultApplied {
			t.Fatalf("upgrade exact v20 to v21: result=%q err=%v", result, err)
		}
		if result, err := ApplyLoginLockV21(ctx, db); err != nil || result != ResultAlready {
			t.Fatalf("repeat exact v21 migration: result=%q err=%v", result, err)
		}
		if result, err := ApplyLatest(ctx, db); err != nil || result != ResultApplied {
			t.Fatalf("latest upgrade after v21: result=%q err=%v", result, err)
		}
		if countWhere(t, db, "app_schema_migrations", "version = ? AND checksum = ? AND state = 'applied'", LoginLockV21Version, LoginLockV21Checksum) != 1 {
			t.Fatal("v21 ledger row is missing after upgrade")
		}
		assertLatestInventory(t, db)
	})

	t.Run("v20 schema drift is refused without adding login lock columns", func(t *testing.T) {
		db := createTestDatabase(t, control, baseConfig)
		createExactV20LoginLockSchema(t, ctx, db)
		if _, err := db.Exec(`ALTER TABLE platform_expenses ADD COLUMN unexpected_v20_marker INT NULL`); err != nil {
			t.Fatalf("create synthetic v20 drift: %v", err)
		}
		before := snapshotDatabaseTables(t, db)
		if _, err := ApplyLoginLockV21(ctx, db); err == nil {
			t.Fatal("v21 unexpectedly accepted a drifted v20 schema")
		}
		if after := snapshotDatabaseTables(t, db); after != before {
			t.Fatalf("v20 drift refusal mutated the database:\nBEFORE:\n%s\nAFTER:\n%s", before, after)
		}
		if countWhere(t, db, "app_schema_migrations", "version = ?", LoginLockV21Version) != 0 {
			t.Fatal("v21 ledger row was written after refusing v20 drift")
		}
	})
}

func createExactV20LoginLockSchema(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()
	createExactV19TableAddDishesSchema(t, ctx, db)
	if result, err := ApplyTableAddDishesV20(ctx, db); err != nil || result != ResultApplied {
		t.Fatalf("create exact v20 schema: result=%q err=%v", result, err)
	}
}
