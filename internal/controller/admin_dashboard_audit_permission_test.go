package controller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/service"
)

// P1-8: the dashboard must only include recent audit logs for super_admin
// or admins holding the system_admin permission (the audit-logs route
// gate). Identity comes solely from the authenticated context; forged
// query parameters must not grant access.
func TestAdminDashboardAuditLogPermissionGate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"),
		&gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&model.User{}, &model.Merchant{}, &model.Store{}, &model.StoreProduct{}, &model.Order{}, &model.PaymentRecord{}, &model.RefundRecord{}, &model.MerchantSettlement{}, &model.MembershipPackage{}, &model.AuditLog{}); err != nil {
		t.Fatalf("migrate audit logs: %v", err)
	}
	if err := db.Create(&model.AuditLog{
		ActorType: "admin", ActorName: "合成管理员", Action: "synthetic_action",
		TargetType: "merchant", TargetName: "合成商家", IP: "127.0.0.1",
		Detail: `{"synthetic":true}`,
	}).Error; err != nil {
		t.Fatalf("seed audit log: %v", err)
	}
	ctl := NewAdminController(nil, service.NewDashboardService(db), nil)

	cases := []struct {
		name        string
		role        string
		permissions string
		target      string
		wantAudit   bool
	}{
		{"super admin", "super_admin", "", "/admin/dashboard", true},
		{"system admin permission", "admin", "read_only,system_admin", "/admin/dashboard", true},
		{"read only", "admin", "read_only", "/admin/dashboard", false},
		{"operations", "admin", "read_only,operations", "/admin/dashboard", false},
		{"finance", "admin", "read_only,finance", "/admin/dashboard", false},
		{"no permissions", "admin", "", "/admin/dashboard", false},
		{"forged query params", "admin", "read_only", "/admin/dashboard?role=super_admin&permissions=system_admin&admin_permissions=system_admin&include_audit=true", false},
		{"non-admin role", "merchant_admin", "system_admin", "/admin/dashboard", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodGet, tc.target, nil)
			c.Set("role", tc.role)
			c.Set("admin_permissions", tc.permissions)
			ctl.Dashboard(c)
			if recorder.Code != http.StatusOK {
				t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
			}
			var payload struct {
				Data map[string]json.RawMessage `json:"data"`
			}
			if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			raw, present := payload.Data["recent_audit_logs"]
			if tc.wantAudit {
				if !present || !strings.Contains(string(raw), "synthetic_action") {
					t.Fatalf("recent_audit_logs=%s, want seeded record", raw)
				}
			} else {
				if present {
					t.Fatalf("recent_audit_logs leaked without system_admin: %s", raw)
				}
				if strings.Contains(recorder.Body.String(), "synthetic_action") {
					t.Fatalf("audit detail leaked in dashboard body: %s", recorder.Body.String())
				}
			}
			// Other dashboard statistics keep returning either way.
			for _, key := range []string{"user_count", "merchant_count", "pending_settlement_count"} {
				if _, ok := payload.Data[key]; !ok {
					t.Fatalf("dashboard key %q missing", key)
				}
			}
		})
	}
}

// P1-7: a dashboard query failure must surface as HTTP 500 with a generic
// message. Internal SQL/table/driver errors stay in the server log and
// never reach the client, and the response is never a 200 with zero data.
func TestAdminDashboardQueryFailureReturnsGeneric500(t *testing.T) {
	gin.SetMode(gin.TestMode)
	// No tables migrated: the first dashboard query fails for real.
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"),
		&gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	ctl := NewAdminController(nil, service.NewDashboardService(db), nil)

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/admin/dashboard", nil)
	c.Set("role", "super_admin")
	ctl.Dashboard(c)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d body=%s, want 500", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	if !strings.Contains(body, "平台总览数据暂时无法加载，请稍后重试") {
		t.Fatalf("body=%s, want generic dashboard failure message", body)
	}
	for _, leak := range []string{"no such table", "users", "SELECT", "dashboard user_count"} {
		if strings.Contains(body, leak) {
			t.Fatalf("internal error detail %q leaked to client: %s", leak, body)
		}
	}
}
