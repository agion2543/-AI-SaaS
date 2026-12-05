package middleware

import (
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"go-web-gin-health/internal/observability"
)

// Logger records request metrics and writes one access line per request.
// It must run outside gin.Recovery so panics converted to 500 responses are
// still counted and logged.
func Logger() gin.HandlerFunc {
	return LoggerWithMetrics(observability.NewCollector(time.Second))
}

func LoggerWithMetrics(collector *observability.Collector) gin.HandlerFunc {
	var mu sync.Mutex
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		duration := time.Since(start)
		status := c.Writer.Status()

		// Only Gin's route template is recorded or logged, never raw URL
		// paths or query strings. Unmatched requests use a placeholder
		// rather than echoing attacker input. Group-buy redirect codes
		// therefore never reach metrics or logs.
		path := c.FullPath()
		if collector != nil {
			collector.Record(c.Request.Method, path, status, duration)
		}
		if isGroupBuyRedirectRequest(c) {
			return
		}
		if path == "" {
			path = "-"
		}
		marker := "[GIN]"
		if collector != nil && duration >= collector.SlowThreshold() {
			marker = "[SLOW]"
		}
		line := fmt.Sprintf("%s %s | %3d | %13v | %15s | %-7s %s\n",
			marker,
			time.Now().Format("2006/01/02 - 15:04:05"),
			status,
			duration,
			maskClientIP(c.ClientIP()),
			c.Request.Method,
			path,
		)

		mu.Lock()
		_, _ = gin.DefaultWriter.Write([]byte(line))
		mu.Unlock()
	}
}

// maskClientIP keeps only the network part of the client address in logs:
// IPv4 /24, IPv6 /48. Full addresses stay out of access logs; audit records
// apply their own desensitization.
func maskClientIP(raw string) string {
	ip := net.ParseIP(strings.TrimSpace(raw))
	if ip == nil {
		return "-"
	}
	if v4 := ip.To4(); v4 != nil {
		return fmt.Sprintf("%d.%d.%d.0", v4[0], v4[1], v4[2])
	}
	masked := ip.Mask(net.CIDRMask(48, 128))
	if masked == nil {
		return "-"
	}
	return masked.String()
}

func isGroupBuyRedirectRequest(c *gin.Context) bool {
	return strings.HasPrefix(c.Request.URL.Path, "/api/v1/group-buy/r/")
}
