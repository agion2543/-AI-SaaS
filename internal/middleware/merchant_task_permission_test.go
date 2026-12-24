package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// Staff bypassing the frontend must be rejected by the backend allowlist
// for every task-centre / AI-chat endpoint, on both API prefixes.
func TestMerchantStaffRejectedFromTaskAndAIChatRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	routes := []struct{ method, path string }{
		{http.MethodGet, "/suggestion-executions"},
		{http.MethodPut, "/suggestion-executions/:id"},
		{http.MethodPost, "/ai/tasks"},
		{http.MethodPost, "/ai/chat"},
	}
	for _, prefix := range []string{"/api/v1/merchant", "/api/merchant"} {
		for _, role := range []string{"merchant_staff", "merchant_admin"} {
			engine := gin.New()
			engine.Use(func(c *gin.Context) { c.Set("role", role) }, MerchantStaffMiddleware())
			for _, r := range routes {
				engine.Handle(r.method, prefix+r.path, func(c *gin.Context) { c.Status(http.StatusNoContent) })
			}
			for _, r := range routes {
				path := prefix + r.path
				if r.path == "/suggestion-executions/:id" {
					path = prefix + "/suggestion-executions/1"
				}
				rec := httptest.NewRecorder()
				engine.ServeHTTP(rec, httptest.NewRequest(r.method, path, nil))
				want := http.StatusNoContent
				if role == "merchant_staff" {
					want = http.StatusForbidden
				}
				if rec.Code != want {
					t.Errorf("%s %s %s status=%d want %d", role, r.method, path, rec.Code, want)
				}
			}
		}
	}
}
