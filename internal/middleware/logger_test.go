package middleware

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"go-web-gin-health/internal/observability"
)

func TestMaskClientIP(t *testing.T) {
	cases := map[string]string{
		"198.51.100.52":         "198.51.100.0",
		"2001:db8:abcd:1234::1": "2001:db8:abcd::",
		"not-an-ip":             "-",
		"":                      "-",
	}
	for input, want := range cases {
		if got := maskClientIP(input); got != want {
			t.Errorf("maskClientIP(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestLoggerMasksIPMarksSlowAndRecordsMetrics(t *testing.T) {
	gin.SetMode(gin.TestMode)
	previousWriter := gin.DefaultWriter
	var output bytes.Buffer
	gin.DefaultWriter = &output
	t.Cleanup(func() { gin.DefaultWriter = previousWriter })

	collector := observability.NewCollector(time.Millisecond)
	engine := gin.New()
	engine.Use(LoggerWithMetrics(collector))
	engine.GET("/api/v1/customer/stores/:id", func(c *gin.Context) {
		time.Sleep(3 * time.Millisecond)
		c.Status(http.StatusInternalServerError)
	})
	request := httptest.NewRequest(http.MethodGet, "/api/v1/customer/stores/42", nil)
	request.RemoteAddr = "198.51.100.52:42000"
	engine.ServeHTTP(httptest.NewRecorder(), request)

	logLine := output.String()
	if strings.Contains(logLine, "198.51.100.52") {
		t.Fatalf("access log must not contain full client IP: %q", logLine)
	}
	if !strings.Contains(logLine, "198.51.100.0") || !strings.Contains(logLine, "[SLOW]") {
		t.Fatalf("access log should show masked IP and slow marker: %q", logLine)
	}
	snap := collector.Snapshot()
	if snap.TotalRequests != 1 || snap.Status5xx != 1 || snap.SlowRequests != 1 {
		t.Fatalf("metrics not recorded: %+v", snap)
	}
	if len(snap.TopRoutes) != 1 || snap.TopRoutes[0].Route != "GET /api/v1/customer/stores/:id" {
		t.Fatalf("route template not recorded: %+v", snap.TopRoutes)
	}
}
