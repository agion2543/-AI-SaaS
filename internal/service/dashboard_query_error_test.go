package service

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"go-web-gin-health/internal/model"
)

// P1-7: every dashboard query is fail-fast. A database failure must abort
// the summary with the module name wrapped in instead of returning
// zero counts, zero amounts, or empty risk/patrol lists that look like
// real operating data. Faults are injected by dropping one table at a
// time from a fully migrated synthetic schema.
func newDashboardErrorTestDB(t *testing.T) (*gorm.DB, *sqlCaptureLogger) {
	t.Helper()
	capture := &sqlCaptureLogger{}
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{Logger: capture})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&model.User{}, &model.Merchant{}, &model.Store{}, &model.StoreProduct{},
		&model.Order{}, &model.PaymentRecord{}, &model.RefundRecord{}, &model.MerchantSettlement{},
		&model.MembershipPackage{}, &model.AuditLog{}); err != nil {
		t.Fatalf("migrate dashboard schema: %v", err)
	}
	capture.statements = nil
	return db, capture
}

func dropDashboardTable(t *testing.T, db *gorm.DB, capture *sqlCaptureLogger, table string) {
	t.Helper()
	if err := db.Migrator().DropTable(table); err != nil {
		t.Fatalf("drop %s: %v", table, err)
	}
	capture.statements = nil
}

func TestDashboardSummaryNormalEmptyDatabaseStillSucceeds(t *testing.T) {
	db, _ := newDashboardErrorTestDB(t)
	summary, err := NewDashboardService(db).SummaryWithRange("", "", true)
	if err != nil {
		t.Fatalf("SummaryWithRange on healthy empty schema: %v", err)
	}
	// Real zeros from a successful query stay zeros with the full shape.
	if summary["user_count"] != int64(0) || summary["total_revenue"] != int64(0) {
		t.Fatalf("healthy empty summary=%v, want real zeros", summary)
	}
	for _, key := range []string{"merchant_ops", "risk_merchants", "product_patrol", "order_patrol",
		"settlement_patrol", "refund_patrol", "recent_audit_logs", "user_trend", "package_revenue"} {
		if _, ok := summary[key]; !ok {
			t.Fatalf("dashboard key %q missing on healthy schema", key)
		}
	}
}

func TestDashboardSummaryBasicCountFailureAbortsImmediately(t *testing.T) {
	db, capture := newDashboardErrorTestDB(t)
	dropDashboardTable(t, db, capture, "users")

	summary, err := NewDashboardService(db).SummaryWithRange("", "", false)
	if err == nil || !strings.Contains(err.Error(), "dashboard user_count") {
		t.Fatalf("err=%v, want wrapped dashboard user_count failure", err)
	}
	if summary != nil {
		t.Fatalf("summary=%v, want nil on query failure (no partial success)", summary)
	}
	if len(capture.statements) != 1 {
		t.Fatalf("executed %d statements after first failure, want exactly 1 (fail-fast, no later queries): %v",
			len(capture.statements), capture.statements)
	}
}

func TestDashboardSummaryAmountFailureAbortsBeforeLaterQueries(t *testing.T) {
	db, capture := newDashboardErrorTestDB(t)
	dropDashboardTable(t, db, capture, "refund_records")

	summary, err := NewDashboardService(db).SummaryWithRange("", "", false)
	if err == nil || !strings.Contains(err.Error(), "dashboard total_refund_amount") {
		t.Fatalf("err=%v, want wrapped dashboard total_refund_amount failure", err)
	}
	if summary != nil {
		t.Fatalf("summary=%v, want nil on amount failure", summary)
	}
	for _, sql := range capture.statements {
		if strings.Contains(sql, "merchant_settlements") || strings.Contains(sql, "store_products") {
			t.Fatalf("later query ran after amount failure: %s", sql)
		}
	}
}

func TestDashboardSummaryPatrolFailureReturnsError(t *testing.T) {
	db, capture := newDashboardErrorTestDB(t)
	dropDashboardTable(t, db, capture, "store_products")

	summary, err := NewDashboardService(db).SummaryWithRange("", "", false)
	if err == nil || !strings.Contains(err.Error(), "dashboard product_patrol") {
		t.Fatalf("err=%v, want wrapped dashboard product_patrol failure", err)
	}
	if summary != nil {
		t.Fatalf("summary=%v, want nil on patrol failure", summary)
	}
}

func TestDashboardSummaryAuditFailureOnlyWhenIncluded(t *testing.T) {
	db, capture := newDashboardErrorTestDB(t)
	dropDashboardTable(t, db, capture, "audit_logs")

	// includeAudit=true: the audit query runs last and its failure aborts.
	summary, err := NewDashboardService(db).SummaryWithRange("", "", true)
	if err == nil || !strings.Contains(err.Error(), "dashboard recent_audit_logs") {
		t.Fatalf("err=%v, want wrapped dashboard recent_audit_logs failure", err)
	}
	if summary != nil {
		t.Fatalf("summary=%v, want nil on audit failure", summary)
	}

	// includeAudit=false keeps P1-8: audit table never queried, so its
	// absence cannot fail a dashboard the caller may read.
	capture.statements = nil
	summary, err = NewDashboardService(db).SummaryWithRange("", "", false)
	if err != nil {
		t.Fatalf("SummaryWithRange without audit permission: %v", err)
	}
	if _, ok := summary["recent_audit_logs"]; ok {
		t.Fatalf("recent_audit_logs must stay omitted without permission")
	}
	if got := capture.auditQueries(); got != 0 {
		t.Fatalf("audit_logs queried %d times without permission, want 0", got)
	}
}
