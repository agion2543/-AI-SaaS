package middleware

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSecurityHeadersAndBodyLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(SecurityHeaders(), RequestBodyLimit())
	engine.POST("/api/test", func(c *gin.Context) {
		body, err := io.ReadAll(c.Request.Body)
		if err != nil {
			c.Status(http.StatusRequestEntityTooLarge)
			return
		}
		c.String(http.StatusOK, "%d", len(body))
	})

	req := httptest.NewRequest(http.MethodPost, "/api/test", strings.NewReader(strings.Repeat("x", defaultRequestBodyMaxBytes+1)))
	resp := httptest.NewRecorder()
	engine.ServeHTTP(resp, req)
	if resp.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body status=%d", resp.Code)
	}
	for header, want := range map[string]string{
		"X-Content-Type-Options":  "nosniff",
		"X-Frame-Options":         "DENY",
		"Referrer-Policy":         "no-referrer",
		"Cache-Control":           "no-store",
		"Content-Security-Policy": "default-src 'none'; frame-ancestors 'none'; base-uri 'none'; sandbox",
	} {
		if got := resp.Header().Get(header); got != want {
			t.Fatalf("%s=%q want %q", header, got, want)
		}
	}
}

func TestSensitiveRateLimitClassesAreSeparate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(SensitiveRateLimit())
	for _, path := range []string{"/api/v1/admin/auth/login", "/api/v1/merchant/login", "/api/v1/customer/stores/1/leads", "/api/v1/customer/orders"} {
		engine.POST(path, func(c *gin.Context) { c.Status(http.StatusNoContent) })
	}
	request := func(path string) int {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		req.RemoteAddr = "198.51.100.90:42000"
		resp := httptest.NewRecorder()
		engine.ServeHTTP(resp, req)
		if resp.Code == http.StatusTooManyRequests && resp.Header().Get("Retry-After") == "" {
			t.Fatal("rate-limited response must carry Retry-After")
		}
		return resp.Code
	}
	for i := 0; i < 10; i++ {
		if code := request("/api/v1/admin/auth/login"); code != http.StatusNoContent {
			t.Fatalf("admin login %d status=%d", i+1, code)
		}
	}
	if code := request("/api/v1/admin/auth/login"); code != http.StatusTooManyRequests {
		t.Fatalf("admin login over limit status=%d", code)
	}
	if code := request("/api/v1/merchant/login"); code != http.StatusNoContent {
		t.Fatalf("merchant login must use a separate bucket, status=%d", code)
	}
	if code := request("/api/v1/customer/orders"); code != http.StatusNoContent {
		t.Fatalf("customer order must use a separate bucket, status=%d", code)
	}
}

func TestCORSOnlyAllowsConfiguredOrigin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(CORS("https://merchant.example.invalid/app"))
	engine.GET("/api/test", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	for origin, want := range map[string]string{
		"https://merchant.example.invalid": "https://merchant.example.invalid",
		"https://attacker.example.invalid": "",
	} {
		req := httptest.NewRequest(http.MethodGet, "/api/test", nil)
		req.Header.Set("Origin", origin)
		resp := httptest.NewRecorder()
		engine.ServeHTTP(resp, req)
		if got := resp.Header().Get("Access-Control-Allow-Origin"); got != want {
			t.Fatalf("origin %s ACAO=%q want %q", origin, got, want)
		}
	}
}

func TestB0AIRequestBodyAndContentScriptRateClass(t *testing.T) {
	if class, limit := sensitiveRouteClass(http.MethodGet, "/merchant/ops-dashboard/content-scripts"); class != "ai-generation" || limit != 20 {
		t.Fatalf("content-scripts class=%s limit=%d", class, limit)
	}
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(RequestBodyLimit())
	engine.POST("/api/v1/merchant/ai/marketing-copy", func(c *gin.Context) {
		if _, err := io.ReadAll(c.Request.Body); err != nil {
			c.Status(http.StatusRequestEntityTooLarge)
			return
		}
		c.Status(http.StatusOK)
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/merchant/ai/marketing-copy", strings.NewReader(strings.Repeat("x", 64<<10+1)))
	resp := httptest.NewRecorder()
	engine.ServeHTTP(resp, req)
	if resp.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("AI oversized body status=%d", resp.Code)
	}
}
