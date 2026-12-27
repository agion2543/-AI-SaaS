package middleware

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"go-web-gin-health/internal/model"
)

// Batch L item 5: expired merchants keep in-flight order writes but
// nothing else.
func TestBatchLExpiredMerchantInFlightWrites(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s?mode=memory&cache=shared", uuid.NewString())), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Merchant{}); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Hour)
	expired := model.Merchant{Name: "expired-batch-l", Status: "active", SubscriptionStatus: "active", SubscriptionExpireAt: &past}
	if err := db.Create(&expired).Error; err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		id, _ := strconv.ParseUint(c.GetHeader("X-Test-Merchant-ID"), 10, 64)
		merchantID := uint(id)
		c.Set("role", "merchant_admin")
		c.Set("merchant_id", &merchantID)
		c.Next()
	})
	guard := MerchantSubscriptionMiddleware(db)
	read := func(c *gin.Context) { c.Status(http.StatusNoContent) }
	for _, route := range []struct{ method, path string }{
		{http.MethodPut, "/api/v1/merchant/orders/:id/accept"},
		{http.MethodPut, "/api/v1/merchant/orders/:id/confirm-payment"},
		{http.MethodPut, "/api/v1/merchant/orders/:id/confirm-payment-complete"},
		{http.MethodPut, "/api/v1/merchant/orders/:id/reject-payment-mark"},
		{http.MethodPut, "/api/v1/merchant/orders/:id/complete"},
		{http.MethodPost, "/api/v1/merchant/orders/:id/refund"},
		{http.MethodPost, "/api/v1/merchant/orders/:id/refund/manual-record"},
		{http.MethodPut, "/api/v1/merchant/orders/:id/close"},
		{http.MethodPut, "/api/v1/merchant/payment-config"},
		{http.MethodPost, "/api/v1/merchant/ai/chat"},
		{http.MethodPost, "/api/v1/merchant/products"},
	} {
		engine.Handle(route.method, route.path, guard, read)
	}
	request := func(method, path string) int {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("X-Test-Merchant-ID", strconv.FormatUint(uint64(expired.ID), 10))
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, req)
		return response.Code
	}
	for _, path := range []string{
		"/api/v1/merchant/orders/42/accept",
		"/api/v1/merchant/orders/42/confirm-payment",
		"/api/v1/merchant/orders/42/confirm-payment-complete",
		"/api/v1/merchant/orders/42/reject-payment-mark",
		"/api/v1/merchant/orders/42/complete",
	} {
		if got := request(http.MethodPut, path); got != http.StatusNoContent {
			t.Errorf("expired PUT %s = %d, want 204", path, got)
		}
	}
	for _, path := range []string{
		"/api/v1/merchant/orders/42/refund",
		"/api/v1/merchant/orders/42/refund/manual-record",
	} {
		if got := request(http.MethodPost, path); got != http.StatusNoContent {
			t.Errorf("expired POST %s = %d, want 204", path, got)
		}
	}
	if got := request(http.MethodPut, "/api/v1/merchant/orders/42/close"); got != http.StatusForbidden {
		t.Errorf("expired close = %d, want 403", got)
	}
	if got := request(http.MethodPut, "/api/v1/merchant/payment-config"); got != http.StatusForbidden {
		t.Errorf("expired payment-config write = %d, want 403", got)
	}
	if got := request(http.MethodPost, "/api/v1/merchant/ai/chat"); got != http.StatusForbidden {
		t.Errorf("expired AI = %d, want 403", got)
	}
	if got := request(http.MethodPost, "/api/v1/merchant/products"); got != http.StatusForbidden {
		t.Errorf("expired product create = %d, want 403", got)
	}
}
