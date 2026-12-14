package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	defaultRequestBodyMaxBytes = 1 << 20
	uploadRequestBodyMaxBytes  = 4 << 20
)

// SecurityHeaders applies conservative headers to API and uploaded-file
// responses. The frontend is served separately, so API documents never need
// to be framed or execute subresources.
func SecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.Writer.Header()
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("X-Frame-Options", "DENY")
		header.Set("Referrer-Policy", "no-referrer")
		header.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		header.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'; sandbox")
		if strings.HasPrefix(c.Request.URL.Path, "/api/") {
			header.Set("Cache-Control", "no-store")
		}
		if c.Request.TLS != nil {
			header.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		c.Next()
	}
}

// RequestBodyLimit bounds JSON/form bodies before handlers parse them.
// Uploads get enough room for the existing 3 MiB image limit plus multipart
// framing; all other requests are capped at 1 MiB.
func RequestBodyLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Body != nil && c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
			limit := int64(defaultRequestBodyMaxBytes)
			normalized := normalizedAPIPath(c.Request.URL.Path)
			if strings.HasPrefix(normalized, "/merchant/ai/") || normalized == "/merchant/ops-dashboard/campaign-plan" || normalized == "/merchant/promotions/ai-draft" {
				limit = 64 << 10
			}
			if strings.Contains(c.Request.URL.Path, "/upload") {
				limit = uploadRequestBodyMaxBytes
			}
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		}
		c.Next()
	}
}

// SensitiveRateLimit adds route-class buckets on top of the global per-IP
// limit. Limits are deliberately above normal in-store use (including shared
// NAT) while slowing credential guessing, lead/share spam, order abuse and
// expensive authenticated generation calls.
func SensitiveRateLimit() gin.HandlerFunc {
	return rateLimitWithPolicy(func(c *gin.Context) (string, int, bool) {
		path := normalizedAPIPath(c.Request.URL.Path)
		method := c.Request.Method
		class, limit := sensitiveRouteClass(method, path)
		if class == "" {
			return "", 0, false
		}
		return "sensitive:" + class + ":" + c.ClientIP(), limit, true
	})
}

func normalizedAPIPath(path string) string {
	if strings.HasPrefix(path, "/api/v1/") {
		return strings.TrimPrefix(path, "/api/v1")
	}
	return strings.TrimPrefix(path, "/api")
}

func sensitiveRouteClass(method, path string) (string, int) {
	if method == http.MethodPost {
		switch {
		case path == "/admin/auth/login":
			return "admin-login", 10
		case strings.HasSuffix(path, "/login"),
			strings.HasSuffix(path, "/login-by-phone"),
			strings.HasSuffix(path, "/register"),
			strings.HasSuffix(path, "/password/reset"),
			strings.HasSuffix(path, "/forgot-password"),
			strings.HasSuffix(path, "/dev/reset-password"):
			return "auth", 20
		case strings.HasPrefix(path, "/customer/stores/") && strings.HasSuffix(path, "/leads"):
			return "customer-lead", 10
		case strings.HasPrefix(path, "/share/") && strings.HasSuffix(path, "/scan"):
			return "share-scan", 60
		case strings.Contains(path, "/upload"):
			return "upload", 20
		case strings.HasPrefix(path, "/merchant/ai/"),
			path == "/merchant/promotions/ai-draft",
			path == "/merchant/ops-dashboard/generate-suggestions",
			path == "/merchant/ops-dashboard/campaign-plan":
			return "ai-generation", 20
		}
	}

	if method == http.MethodGet && path == "/merchant/ops-dashboard/anomaly-review" || path == "/merchant/ops-dashboard/content-scripts" {
		return "ai-generation", 20
	}

	if strings.HasPrefix(path, "/customer/") {
		if strings.HasSuffix(path, "/coupons") {
			return "", 0 // dedicated IP+phone limiter already applies
		}
		if method == http.MethodPost || method == http.MethodPut || method == http.MethodDelete {
			return "customer-write", 90
		}
		if method == http.MethodGet && (strings.HasPrefix(path, "/customer/orders/") || strings.HasPrefix(path, "/customer/table-sessions/")) {
			return "customer-token-read", 90
		}
	}
	return "", 0
}
