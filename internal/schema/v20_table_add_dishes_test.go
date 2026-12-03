package schema

import (
	"context"
	"database/sql"
	"strings"
	"testing"
)

func TestTableAddDishesV20DefinitionIsChecksumPinned(t *testing.T) {
	if err := validateTableAddDishesV20Definition(); err != nil {
		t.Fatal(err)
	}
	if TableAddDishesV20Version != "schema-v20-table-add-dishes-20261203" {
		t.Fatalf("v20 version=%q", TableAddDishesV20Version)
	}
	if LatestVersion != TableAddDishesV20Version {
		t.Fatalf("LatestVersion=%q, want %q", LatestVersion, TableAddDishesV20Version)
	}
	if len(tableAddDishesV20Statements) != 4 ||
		!strings.Contains(tableAddDishesV20Statements[0], "table_sessions` ADD COLUMN `cycle_no`") ||
		!strings.Contains(tableAddDishesV20Statements[1], "table_order_details` ADD COLUMN `cycle_no`") ||
		!strings.Contains(tableAddDishesV20Statements[2], "checkout_order_id") ||
		!strings.Contains(tableAddDishesV20Statements[3], "status` <> 'open'") {
		t.Fatalf("unexpected v20 statement inventory: %v", tableAddDishesV20Statements)
	}
}

func TestMySQLTableAddDishesV20Migration(t *testing.T) {
	control, baseConfig := openSafeMySQLTestServer(t)
	ctx := context.Background()

	t.Run("exact v19 upgrade backfills only current checkout cycle", func(t *testing.T) {
		db := createTestDatabase(t, control, baseConfig)
		createExactV19TableAddDishesSchema(t, ctx, db)
		seedV20TableCycleData(t, db)

		if result, err := ApplyTableAddDishesV20(ctx, db); err != nil || result != ResultApplied {
			t.Fatalf("upgrade exact v19 to v20: result=%q err=%v", result, err)
		}
		var sessionCycle, currentDetailCycle, historicalDetailCycle int
		if err := db.QueryRow(`SELECT cycle_no FROM table_sessions WHERE id=1`).Scan(&sessionCycle); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(`SELECT cycle_no FROM table_order_details WHERE order_id=2`).Scan(&currentDetailCycle); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(`SELECT cycle_no FROM table_order_details WHERE order_id=1`).Scan(&historicalDetailCycle); err != nil {
			t.Fatal(err)
		}
		if sessionCycle != 1 || currentDetailCycle != 1 || historicalDetailCycle != 0 {
			t.Fatalf("cycle backfill session=%d current=%d historical=%d, want 1/1/0", sessionCycle, currentDetailCycle, historicalDetailCycle)
		}
		if countWhere(t, db, "table_cart_items", "session_id = ?", 1) != 0 {
			t.Fatal("retained dining cart was not cleared by v20")
		}
		if countWhere(t, db, "table_cart_items", "session_id = ?", 2) != 1 {
			t.Fatal("open cart must survive v20")
		}
		if result, err := ApplyTableAddDishesV20(ctx, db); err != nil || result != ResultAlready {
			t.Fatalf("repeat exact v20 migration: result=%q err=%v", result, err)
		}
		if result, err := ApplyLatest(ctx, db); err != nil || result != ResultAlready {
			t.Fatalf("latest verification after v20 upgrade: result=%q err=%v", result, err)
		}
		if countWhere(t, db, "app_schema_migrations", "version = ? AND checksum = ? AND state = 'applied'", TableAddDishesV20Version, TableAddDishesV20Checksum) != 1 {
			t.Fatal("v20 ledger row is missing after upgrade")
		}
		assertLatestInventory(t, db)
	})

	t.Run("v19 schema drift is refused without adding cycle columns", func(t *testing.T) {
		db := createTestDatabase(t, control, baseConfig)
		createExactV19TableAddDishesSchema(t, ctx, db)
		if _, err := db.Exec(`ALTER TABLE platform_expenses ADD COLUMN unexpected_v19_marker INT NULL`); err != nil {
			t.Fatalf("create synthetic v19 drift: %v", err)
		}
		before := snapshotDatabaseTables(t, db)
		if _, err := ApplyTableAddDishesV20(ctx, db); err == nil {
			t.Fatal("v20 unexpectedly accepted a drifted v19 schema")
		}
		if after := snapshotDatabaseTables(t, db); after != before {
			t.Fatalf("v19 drift refusal mutated the database:\nBEFORE:\n%s\nAFTER:\n%s", before, after)
		}
		if countWhere(t, db, "app_schema_migrations", "version = ?", TableAddDishesV20Version) != 0 {
			t.Fatal("v20 ledger row was written after refusing v19 drift")
		}
	})
}

func createExactV19TableAddDishesSchema(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()
	createExactV18TableBoardSchema(t, ctx, db)
	if result, err := ApplyTableBoardStatesV19(ctx, db); err != nil || result != ResultApplied {
		t.Fatalf("create exact v19 schema: result=%q err=%v", result, err)
	}
}

func seedV20TableCycleData(t *testing.T, db *sql.DB) {
	t.Helper()
	statements := []string{
		`INSERT INTO merchants (id, name, created_at, updated_at) VALUES (1, 'V20 桌台商家', NOW(3), NOW(3))`,
		`INSERT INTO stores (id, merchant_id, name, created_at, updated_at) VALUES (1, 1, 'V20 桌台门店', NOW(3), NOW(3))`,
		`INSERT INTO store_tables (store_id, table_no, table_code, created_at, updated_at) VALUES (1, 1, 'synthetic-v20-table-code-1', NOW(3), NOW(3))`,
		`INSERT INTO store_tables (store_id, table_no, table_code, created_at, updated_at) VALUES (1, 2, 'synthetic-v20-table-code-2', NOW(3), NOW(3))`,
		`INSERT INTO store_products (id, store_id, name, price, created_at, updated_at) VALUES (1, 1, '合成商品', 250, NOW(3), NOW(3))`,
		`INSERT INTO orders (id, order_no, order_type, merchant_id, store_id, amount, total_amount, status, created_at, updated_at) VALUES (1, 'V20-HISTORICAL', 'store_order', 1, 1, 250, 250, 'completed', NOW(3), NOW(3))`,
		`INSERT INTO orders (id, order_no, order_type, merchant_id, store_id, amount, total_amount, status, created_at, updated_at) VALUES (2, 'V20-CURRENT', 'store_order', 1, 1, 500, 500, 'completed', NOW(3), NOW(3))`,
		`INSERT INTO table_sessions (id, store_id, table_no, status, cart_version, checkout_order_id, locked_at, created_at, updated_at) VALUES (1, 1, 1, 'dining', 3, 2, NOW(3), NOW(3), NOW(3))`,
		`INSERT INTO table_sessions (id, store_id, table_no, status, cart_version, created_at, updated_at) VALUES (2, 1, 2, 'open', 1, NOW(3), NOW(3))`,
		`INSERT INTO table_order_details (order_id, session_id, table_no, created_at, updated_at) VALUES (1, 1, 1, NOW(3), NOW(3))`,
		`INSERT INTO table_order_details (order_id, session_id, table_no, created_at, updated_at) VALUES (2, 1, 1, NOW(3), NOW(3))`,
		`INSERT INTO table_cart_items (session_id, product_id, quantity, created_at, updated_at) VALUES (1, 1, 2, NOW(3), NOW(3))`,
		`INSERT INTO table_cart_items (session_id, product_id, quantity, created_at, updated_at) VALUES (2, 1, 1, NOW(3), NOW(3))`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("seed v20 table cycle data %q: %v", statement, err)
		}
	}
}
