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

// Boss sees/updates only own merchant's tasks; cross-merchant and
// missing-context requests are rejected. merchant_id comes from the
// login context, never from client input.
func TestMerchantTaskListUpdateTenantIsolation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s?mode=memory&cache=shared", uuid.NewString())), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.AISuggestionExecution{}, &model.AuditLog{}, &model.Merchant{}); err != nil {
		t.Fatal(err)
	}
	own := model.AISuggestionExecution{MerchantID: 1, Source: model.SuggestionSourceManualTask, Title: "自家任务", Status: model.SuggestionExecutionPending, Visibility: model.SuggestionVisibilityMerchantVisible, InternalNote: "内部备注"}
	other := model.AISuggestionExecution{MerchantID: 2, Source: model.SuggestionSourceAIChatTask, Title: "他家任务", Status: model.SuggestionExecutionPending, Visibility: model.SuggestionVisibilityMerchantVisible}
	internal := model.AISuggestionExecution{MerchantID: 1, Source: model.SuggestionGeneratedBySystem, Title: "内部待审核", Status: model.SuggestionExecutionPending, Visibility: model.SuggestionVisibilityInternalPendingReview}
	for _, row := range []*model.AISuggestionExecution{&own, &other, &internal} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	ctl := NewMerchantController(service.NewMerchantService(&config.Config{}, db), service.NewAdminService(nil, db), nil, nil)
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		if v := c.GetHeader("X-Test-Merchant"); v != "" {
			var id uint
			fmt.Sscan(v, &id)
			c.Set("merchant_id", &id)
			c.Set("role", "merchant_admin")
			c.Set("user_id", uint(9))
		}
	})
	engine.GET("/api/v1/merchant/suggestion-executions", ctl.ListAISuggestionExecutions)
	engine.PUT("/api/v1/merchant/suggestion-executions/:id", ctl.UpdateAISuggestionExecution)
	engine.POST("/api/v1/merchant/ai/tasks", ctl.CreateMerchantTask)
	do := func(method, path, merchant, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if merchant != "" {
			req.Header.Set("X-Test-Merchant", merchant)
		}
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		return rec
	}
	// Unauthenticated / no merchant context.
	if rec := do(http.MethodGet, "/api/v1/merchant/suggestion-executions", "", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("no-context list status=%d body=%s", rec.Code, rec.Body)
	}
	// Boss list: own visible only, no internal note / other merchant / internal row.
	rec := do(http.MethodGet, "/api/v1/merchant/suggestion-executions?merchant_id=2", "1", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "自家任务") ||
		strings.Contains(rec.Body.String(), "他家任务") || strings.Contains(rec.Body.String(), "内部待审核") ||
		strings.Contains(rec.Body.String(), "内部备注") {
		t.Fatalf("boss list status=%d body=%s", rec.Code, rec.Body)
	}
	// Cross-merchant update rejected and row unchanged.
	if rec := do(http.MethodPut, fmt.Sprintf("/api/v1/merchant/suggestion-executions/%d", other.ID), "1", `{"status":"adopted"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-merchant update status=%d body=%s", rec.Code, rec.Body)
	}
	// Own update works; illegal pending->completed rejected.
	if rec := do(http.MethodPut, fmt.Sprintf("/api/v1/merchant/suggestion-executions/%d", own.ID), "1", `{"status":"completed"}`); rec.Code == http.StatusOK {
		t.Fatalf("illegal transition accepted body=%s", rec.Body)
	}
	if rec := do(http.MethodPut, fmt.Sprintf("/api/v1/merchant/suggestion-executions/%d", own.ID), "1", `{"status":"adopted","visibility":"internal_pending_review","internal_note":"x"}`); rec.Code != http.StatusOK {
		t.Fatalf("own update status=%d body=%s", rec.Code, rec.Body)
	}
	var saved model.AISuggestionExecution
	if err := db.First(&saved, own.ID).Error; err != nil || saved.Status != model.SuggestionExecutionAdopted || saved.Visibility != model.SuggestionVisibilityMerchantVisible {
		t.Fatalf("saved=%+v err=%v", saved, err)
	}
	// Manual task creation persists task_manual source for context merchant.
	if rec := do(http.MethodPost, "/api/v1/merchant/ai/tasks", "1", `{"title":"手动事项","content":"说明","source":"task_manual","merchant_id":2}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"source":"task_manual"`) {
		t.Fatalf("create manual status=%d body=%s", rec.Code, rec.Body)
	}
}
