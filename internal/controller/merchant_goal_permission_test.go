package controller

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"go-web-gin-health/internal/config"
	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/service"
)

// Monthly goal is owner-only: staff are rejected by the handler itself,
// merchant_id comes from login context, and one merchant cannot see or
// clear another merchant's goal.
func TestMerchantMonthlyGoalOwnerOnlyAndIsolation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s?mode=memory&cache=shared", uuid.NewString())), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Merchant{}, &model.Store{}, &model.Order{}, &model.RefundRecord{}, &model.MerchantMonthlyGoal{}, &model.OrderItem{}); err != nil {
		t.Fatal(err)
	}
	ctl := NewMerchantController(service.NewMerchantService(&config.Config{}, db), service.NewAdminService(nil, db), nil, nil)
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		if v := c.GetHeader("X-Test-Merchant"); v != "" {
			var id uint
			fmt.Sscan(v, &id)
			c.Set("merchant_id", &id)
			c.Set("role", c.GetHeader("X-Test-Role"))
			c.Set("user_id", uint(9))
		}
	})
	engine.GET("/api/v1/merchant/monthly-goal", ctl.GetMonthlyGoal)
	engine.PUT("/api/v1/merchant/monthly-goal", ctl.SetMonthlyGoal)
	engine.DELETE("/api/v1/merchant/monthly-goal", ctl.ClearMonthlyGoal)
	do := func(method, merchant, role, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/api/v1/merchant/monthly-goal", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if merchant != "" {
			req.Header.Set("X-Test-Merchant", merchant)
			req.Header.Set("X-Test-Role", role)
		}
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		return rec
	}

	if rec := do(http.MethodPut, "1", "merchant_staff", `{"target_amount_cents":500000}`); rec.Code != http.StatusForbidden {
		t.Fatalf("staff set status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodGet, "1", "merchant_staff", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("staff get status=%d", rec.Code)
	}
	if rec := do(http.MethodPut, "", "merchant_admin", `{"target_amount_cents":500000}`); rec.Code != http.StatusForbidden {
		t.Fatalf("no-context status=%d", rec.Code)
	}
	if rec := do(http.MethodPut, "1", "merchant_admin", `{"target_amount_cents":500000,"merchant_id":2}`); rec.Code != http.StatusOK {
		t.Fatalf("boss set status=%d body=%s", rec.Code, rec.Body.String())
	}
	var row model.MerchantMonthlyGoal
	if err := db.First(&row).Error; err != nil || row.MerchantID != 1 || row.TargetAmountCents != 500000 {
		t.Fatalf("goal row=%+v err=%v (client merchant_id must be ignored)", row, err)
	}
	if rec := do(http.MethodGet, "2", "merchant_admin", ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"has_goal":false`) {
		t.Fatalf("other merchant view status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodDelete, "2", "merchant_admin", ""); rec.Code != http.StatusOK {
		t.Fatalf("other clear status=%d", rec.Code)
	}
	if err := db.First(&row).Error; err != nil {
		t.Fatalf("other merchant clear must not delete owner goal: %v", err)
	}
	if rec := do(http.MethodDelete, "1", "merchant_admin", ""); rec.Code != http.StatusOK {
		t.Fatalf("boss clear status=%d", rec.Code)
	}
	var count int64
	db.Model(&model.MerchantMonthlyGoal{}).Count(&count)
	if count != 0 {
		t.Fatalf("goal rows after clear=%d", count)
	}
}
