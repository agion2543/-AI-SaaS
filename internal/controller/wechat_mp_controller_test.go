package controller

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"go-web-gin-health/internal/config"
)

func TestWechatMPSkeletonDisabledWithoutAppID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctl := NewWechatMPController(&config.Config{})
	for _, handler := range []gin.HandlerFunc{ctl.Login, ctl.JSAPIPay} {
		rec := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(rec)
		ctx.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{}`))
		handler(ctx)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503, got %d body=%s", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "未开通") {
			t.Fatalf("expected explicit disabled message, got %s", rec.Body.String())
		}
	}
}
