package controller

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"go-web-gin-health/internal/service"
)

func TestWriteLoginErrorReturns429ForLockedAccount(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/merchant/login", nil)

	writeLoginError(c, &service.LoginLockedError{RetryAfter: 14*time.Minute + 30*time.Second})

	if recorder.Code != http.StatusTooManyRequests {
		t.Fatalf("status=%d, want 429; body=%s", recorder.Code, recorder.Body.String())
	}
	if got := recorder.Header().Get("Retry-After"); got != "870" {
		t.Fatalf("Retry-After=%q, want 870", got)
	}
}
