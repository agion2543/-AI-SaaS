package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"go-web-gin-health/internal/model"
)

// sqlCaptureLogger records every executed statement so tests can prove a
// query was never issued, not merely filtered out afterwards.
type sqlCaptureLogger struct {
	statements []string
}

func (l *sqlCaptureLogger) LogMode(gormlogger.LogLevel) gormlogger.Interface { return l }
func (l *sqlCaptureLogger) Info(context.Context, string, ...interface{})     {}
func (l *sqlCaptureLogger) Warn(context.Context, string, ...interface{})     {}
func (l *sqlCaptureLogger) Error(context.Context, string, ...interface{})    {}
func (l *sqlCaptureLogger) Trace(_ context.Context, _ time.Time, fc func() (string, int64), _ error) {
	sql, _ := fc()
	l.statements = append(l.statements, sql)
}

func (l *sqlCaptureLogger) auditQueries() int {
	count := 0
	for _, sql := range l.statements {
		if strings.Contains(sql, "audit_logs") {
			count++
		}
	}
	return count
}

func newDashboardAuditTestDB(t *testing.T) (*gorm.DB, *sqlCaptureLogger) {
	t.Helper()
	capture := &sqlCaptureLogger{}
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{Logger: capture})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&model.User{}, &model.Merchant{}, &model.Store{}, &model.StoreProduct{}, &model.Order{}, &model.PaymentRecord{}, &model.RefundRecord{}, &model.MerchantSettlement{}, &model.MembershipPackage{}, &model.AuditLog{}); err != nil {
		t.Fatalf("migrate audit logs: %v", err)
	}
	if err := db.Create(&model.AuditLog{
		ActorType: "admin", ActorName: "合成管理员", Action: "synthetic_action",
		TargetType: "merchant", TargetName: "合成商家", IP: "127.0.0.1",
	}).Error; err != nil {
		t.Fatalf("seed audit log: %v", err)
	}
	capture.statements = nil
	return db, capture
}

// P1-8: without audit permission the dashboard must skip the audit-log
// query entirely (no SQL against audit_logs) and omit recent_audit_logs,
// while the remaining statistics still return. The fixture migrates every
// dashboard table so all queries succeed for real (P1-7 fail-fast).
func TestDashboardSummarySkipsAuditQueryWithoutPermission(t *testing.T) {
	db, capture := newDashboardAuditTestDB(t)

	summary, err := NewDashboardService(db).SummaryWithRange("", "", false)
	if err != nil {
		t.Fatalf("SummaryWithRange: %v", err)
	}
	if _, ok := summary["recent_audit_logs"]; ok {
		t.Fatalf("recent_audit_logs must be omitted without audit permission, got %v", summary["recent_audit_logs"])
	}
	if got := capture.auditQueries(); got != 0 {
		t.Fatalf("audit_logs queried %d times without permission, want 0 (skip, not post-filter)", got)
	}
	for _, key := range []string{"user_count", "merchant_count", "order_count", "pending_settlement_count", "merchant_ops", "refund_patrol"} {
		if _, ok := summary[key]; !ok {
			t.Fatalf("dashboard key %q missing without audit permission", key)
		}
	}
}

func TestDashboardSummaryIncludesAuditLogsWithPermission(t *testing.T) {
	db, capture := newDashboardAuditTestDB(t)

	summary, err := NewDashboardService(db).SummaryWithRange("", "", true)
	if err != nil {
		t.Fatalf("SummaryWithRange: %v", err)
	}
	logs, ok := summary["recent_audit_logs"].([]model.AuditLog)
	if !ok || len(logs) != 1 || logs[0].Action != "synthetic_action" {
		t.Fatalf("recent_audit_logs=%v, want the seeded record", summary["recent_audit_logs"])
	}
	if got := capture.auditQueries(); got != 1 {
		t.Fatalf("audit_logs queried %d times with permission, want 1", got)
	}
}
