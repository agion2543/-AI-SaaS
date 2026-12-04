package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestAdminPermissionMatrixRepresentativeRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	routes := []struct {
		name, method, path string
		allowed            map[string]bool
	}{
		{"dashboard", http.MethodGet, "/dashboard", map[string]bool{"read_only": true}},
		{"merchant read", http.MethodGet, "/merchants", map[string]bool{"read_only": true, "operations": true}},
		{"merchant write", http.MethodPut, "/merchants/:id/status", map[string]bool{"operations": true}},
		{"finance orders", http.MethodGet, "/orders", map[string]bool{"finance": true}},
		{"platform finance", http.MethodGet, "/platform-finance/mrr", map[string]bool{}},
		{"system audit", http.MethodGet, "/audit-logs", map[string]bool{"system_admin": true}},
		{"customer export", http.MethodGet, "/customers/export", map[string]bool{}},
		{"order export", http.MethodGet, "/orders/export", map[string]bool{}},
		{"settlement export", http.MethodGet, "/settlements/:id/export", map[string]bool{}},
		{"user status", http.MethodPut, "/users/:id/status", map[string]bool{}},
		{"user phone", http.MethodPut, "/users/:id/phone", map[string]bool{}},
		{"platform payment qrcode upload", http.MethodPost, "/payment-qrcode/upload", map[string]bool{}},
		{"system configs read", http.MethodGet, "/configs", map[string]bool{"system_admin": true}},
		{"system configs save", http.MethodPost, "/configs", map[string]bool{"system_admin": true}},
		{"access admins", http.MethodGet, "/access/admins", map[string]bool{}},
	}
	permissionSets := []string{
		"", "read_only", "operations", "finance", "platform_finance",
		"system_admin", "customer_contact_view", "customer_order_export",
		"read_only,customer_order_export", "operations,customer_order_export",
		"finance,customer_order_export", "finance,customer_contact_view",
	}
	for _, prefix := range []string{"/api/admin", "/api/v1/admin"} {
		for _, route := range routes {
			for _, permissions := range permissionSets {
				allowed := false
				for permission := range route.allowed {
					if strings.Contains(","+permissions+",", ","+permission+",") {
						allowed = true
					}
				}
				if route.name == "customer export" && (permissions == "read_only,customer_order_export" || permissions == "operations,customer_order_export") {
					allowed = true
				}
				if route.name == "order export" && permissions == "finance,customer_order_export" {
					allowed = true
				}
				if route.name == "settlement export" && permissions == "finance,customer_order_export" {
					allowed = true
				}
				engine := gin.New()
				fullPath := prefix + route.path
				engine.Handle(route.method, fullPath, func(c *gin.Context) {
					c.Set("role", "admin")
					c.Set("admin_permissions", permissions)
					c.Next()
				}, AdminAuthorization(), func(c *gin.Context) { c.Status(http.StatusNoContent) })
				response := httptest.NewRecorder()
				engine.ServeHTTP(response, httptest.NewRequest(route.method, strings.ReplaceAll(fullPath, ":id", "1"), nil))
				want := http.StatusForbidden
				if allowed {
					want = http.StatusNoContent
				}
				if response.Code != want {
					t.Errorf("%s %s permissions=%q status=%d, want %d", route.method, fullPath, permissions, response.Code, want)
				}
			}

			engine := gin.New()
			fullPath := prefix + route.path
			engine.Handle(route.method, fullPath, func(c *gin.Context) {
				c.Set("role", "super_admin")
				c.Set("admin_permissions", "")
				c.Next()
			}, AdminAuthorization(), func(c *gin.Context) { c.Status(http.StatusNoContent) })
			response := httptest.NewRecorder()
			engine.ServeHTTP(response, httptest.NewRequest(route.method, strings.ReplaceAll(fullPath, ":id", "1"), nil))
			if response.Code != http.StatusNoContent {
				t.Errorf("super_admin %s %s status=%d, want 204", route.method, fullPath, response.Code)
			}
		}
	}
}
