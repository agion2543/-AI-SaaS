package controller

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go-web-gin-health/internal/dto"
)

func TestB0BindAIJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		body string
		want int
	}{{"", 200}, {"{}", 200}, {"{bad", 400}, {`{"goal":123}`, 400}, {`{"goal":"` + strings.Repeat("文", 501) + `"}`, 400}} {
		engine := gin.New()
		engine.POST("/x", func(c *gin.Context) {
			var req dto.GenerateAIMarketingCopyRequest
			if bindAIJSON(c, &req) {
				c.Status(http.StatusOK)
			}
		})
		req := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		resp := httptest.NewRecorder()
		engine.ServeHTTP(resp, req)
		if resp.Code != tc.want {
			t.Fatalf("body %.20q status=%d want %d resp=%s", tc.body, resp.Code, tc.want, resp.Body.String())
		}
		if tc.want == 400 && !strings.Contains(resp.Body.String(), "invalid_request") {
			t.Fatalf("missing error_code: %s", resp.Body.String())
		}
	}
}
