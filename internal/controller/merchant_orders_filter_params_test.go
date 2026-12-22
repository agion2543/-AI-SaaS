package controller

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// H5-2B2-B: parameter validation happens before any service call, so a
// nil-service controller is enough to prove rejection paths.
func TestMerchantOrdersFilterParamRejection(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctl := &OrderController{}
	for _, target := range []string{
		"/merchant/orders?status=submitted&statuses=received",
		"/merchant/orders?statuses=bogus",
		"/merchant/orders?statuses=submitted,,received",
		"/merchant/orders?statuses=",
		"/merchant/orders?refunded=2",
		"/merchant/orders?refunded=yes",
	} {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodGet, target, nil)
		c.Set("merchant_id", uint(1))
		ctl.MerchantOrders(c)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: code=%d want 400 body=%s", target, rec.Code, rec.Body.String())
		}
	}
}
