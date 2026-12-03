package schema

import (
	"context"
	"database/sql"
	"strings"
	"testing"
)

func TestTableBoardStatesV19DefinitionIsChecksumPinned(t *testing.T) {
	if err := validateTableBoardStatesV19Definition(); err != nil {
		t.Fatal(err)
	}
	if TableBoardStatesV19Version != "schema-v19-table-board-states-20261203" {
		t.Fatalf("v19 version=%q", TableBoardStatesV19Version)
	}
	if LatestVersion != TableBoardStatesV19Version {
		t.Fatalf("LatestVersion=%q, want %q", LatestVersion, TableBoardStatesV19Version)
	}
	if len(tableBoardStatesV19Statements) != 2 ||
		!strings.Contains(tableBoardStatesV19Statements[0], "DROP CHECK `chk_table_sessions_status`") ||
		!strings.Contains(tableBoardStatesV19Statements[1], "'dining','cleaning'") {
		t.Fatalf("unexpected v19 DDL inventory: %v", tableBoardStatesV19Statements)
	}
}

func TestMySQLTableBoardStatesV19Migration(t *testing.T) {
	control, baseConfig := openSafeMySQLTestServer(t)
	ctx := context.Background()

	t.Run("exact v18 upgrade allows dining and cleaning sessions", func(t *testing.T) {
		db := createTestDatabase(t, control, baseConfig)
		createExactV18TableBoardSchema(t, ctx, db)

		if result, err := ApplyTableBoardStatesV19(ctx, db); err != nil || result != ResultApplied {
			t.Fatalf("upgrade exact v18 to v19: result=%q err=%v", result, err)
		}
		if _, err := db.Exec(`INSERT INTO merchants (id, name, created_at, updated_at) VALUES (1, 'V19 桌台商家', NOW(3), NOW(3))`); err != nil {
			t.Fatalf("insert synthetic v19 merchant: %v", err)
		}
		if _, err := db.Exec(`INSERT INTO stores (id, merchant_id, name, created_at, updated_at) VALUES (1, 1, 'V19 桌台门店', NOW(3), NOW(3))`); err != nil {
			t.Fatalf("insert synthetic v19 store: %v", err)
		}
		for tableNo := 1; tableNo <= 3; tableNo++ {
			if _, err := db.Exec(`INSERT INTO store_tables (store_id, table_no, table_code, created_at, updated_at) VALUES (1, ?, ?, NOW(3), NOW(3))`, tableNo, "synthetic-v19-table-code-"+string(rune('0'+tableNo))); err != nil {
				t.Fatalf("insert synthetic v19 table %d: %v", tableNo, err)
			}
		}
		for tableNo, status := range map[int]string{1: "dining", 2: "cleaning"} {
			if _, err := db.Exec(`INSERT INTO table_sessions (store_id, table_no, status, cart_version, created_at, updated_at) VALUES (1, ?, ?, 0, NOW(3), NOW(3))`, tableNo, status); err != nil {
				t.Fatalf("insert %s table session: %v", status, err)
			}
		}
		if _, err := db.Exec(`INSERT INTO table_sessions (store_id, table_no, status, cart_version, created_at, updated_at) VALUES (1, 3, 'unknown', 0, NOW(3), NOW(3))`); err == nil {
			t.Fatal("v19 constraint unexpectedly accepted an unknown table-session status")
		}
		if result, err := ApplyTableBoardStatesV19(ctx, db); err != nil || result != ResultAlready {
			t.Fatalf("repeat exact v19 migration: result=%q err=%v", result, err)
		}
		if result, err := ApplyLatest(ctx, db); err != nil || result != ResultAlready {
			t.Fatalf("latest verification after v19 upgrade: result=%q err=%v", result, err)
		}
		if countWhere(t, db, "app_schema_migrations", "version = ? AND checksum = ? AND state = 'applied'", TableBoardStatesV19Version, TableBoardStatesV19Checksum) != 1 {
			t.Fatal("v19 ledger row is missing after upgrade")
		}
		assertLatestInventory(t, db)
	})

	t.Run("v18 schema drift is refused without changing the constraint", func(t *testing.T) {
		db := createTestDatabase(t, control, baseConfig)
		createExactV18TableBoardSchema(t, ctx, db)
		if _, err := db.Exec(`ALTER TABLE platform_expenses ADD COLUMN unexpected_v18_marker INT NULL`); err != nil {
			t.Fatalf("create synthetic v18 drift: %v", err)
		}
		before := snapshotDatabaseTables(t, db)
		if _, err := ApplyTableBoardStatesV19(ctx, db); err == nil {
			t.Fatal("v19 unexpectedly accepted a drifted v18 schema")
		}
		if after := snapshotDatabaseTables(t, db); after != before {
			t.Fatalf("v18 drift refusal mutated the database:\nBEFORE:\n%s\nAFTER:\n%s", before, after)
		}
		if countWhere(t, db, "app_schema_migrations", "version = ?", TableBoardStatesV19Version) != 0 {
			t.Fatal("v19 ledger row was written after refusing v18 drift")
		}
	})
}

func createExactV18TableBoardSchema(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()
	createExactV17SupportTicketsSchema(t, ctx, db)
	if result, err := ApplySupportTicketsV18(ctx, db); err != nil || result != ResultApplied {
		t.Fatalf("create exact v18 schema: result=%q err=%v", result, err)
	}
}
