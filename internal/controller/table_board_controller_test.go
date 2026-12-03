package controller

import (
	"bytes"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/service"
)

func TestMerchantTableBoardControllerRequiresMerchantContextAndHidesSecrets(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(
		&model.Merchant{}, &model.Store{}, &model.StoreProduct{}, &model.Order{},
		&model.RefundRecord{}, &model.StoreTableConfig{}, &model.StoreTable{},
		&model.TableSession{}, &model.TableCartItem{}, &model.TableOrderDetail{},
	); err != nil {
		t.Fatal(err)
	}
	expiry := time.Now().Add(time.Hour)
	merchant := model.Merchant{Name: "合成桌台商家", Status: "active", SubscriptionStatus: "active", SubscriptionExpireAt: &expiry}
	if err := db.Create(&merchant).Error; err != nil {
		t.Fatal(err)
	}
	store := model.Store{MerchantID: merchant.ID, Name: "合成桌台门店", Status: "active", IsOpen: true}
	if err := db.Create(&store).Error; err != nil {
		t.Fatal(err)
	}
	tableService := service.NewTableOrderingService(db, service.NewOrderService(db))
	config, err := tableService.ConfigureStoreTables(merchant.ID, store.ID, 1, nil, func(_ int, code string) string { return code })
	if err != nil {
		t.Fatal(err)
	}
	tableCode := config.Tables[0].URL
	order := model.Order{
		OrderNo: "TABLE-BOARD-CONTROLLER", OrderType: "store_order", MerchantID: &merchant.ID, StoreID: &store.ID,
		CustomerPhone: "13800138000", TotalAmount: 500, Items: `[{"name":"合成餐品","price":500,"quantity":1,"line_amount":500}]`,
		Status: "completed", Channel: model.OrderChannelTable,
	}
	paidAt := time.Now()
	order.PaidAt = &paidAt
	if err := db.Create(&order).Error; err != nil {
		t.Fatal(err)
	}
	session := model.TableSession{StoreID: store.ID, TableNo: 1, Status: "dining", CheckoutOrderID: &order.ID, LockedAt: &paidAt}
	if err := db.Create(&session).Error; err != nil {
		t.Fatal(err)
	}
	controller := NewTableOrderingController(tableService)

	unauthorized := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(unauthorized)
	ctx.Request = httptest.NewRequest("GET", fmt.Sprintf("/merchant/store-tables/%d/board", store.ID), nil)
	ctx.Params = gin.Params{{Key: "storeId", Value: fmt.Sprint(store.ID)}}
	controller.GetMerchantTableBoard(ctx)
	if unauthorized.Code != 403 {
		t.Fatalf("missing merchant context status=%d body=%s", unauthorized.Code, unauthorized.Body.String())
	}

	recorder := httptest.NewRecorder()
	ctx, _ = gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest("GET", fmt.Sprintf("/merchant/store-tables/%d/board", store.ID), nil)
	ctx.Params = gin.Params{{Key: "storeId", Value: fmt.Sprint(store.ID)}}
	ctx.Set("merchant_id", &merchant.ID)
	controller.GetMerchantTableBoard(ctx)
	if recorder.Code != 200 {
		t.Fatalf("board status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	if !strings.Contains(body, `"status":"dining"`) || strings.Contains(body, tableCode) || strings.Contains(body, "13800138000") {
		t.Fatalf("board response leaked secret/phone or missed dining status: %s", body)
	}

	actionRecorder := httptest.NewRecorder()
	ctx, _ = gin.CreateTestContext(actionRecorder)
	ctx.Request = httptest.NewRequest("POST", fmt.Sprintf("/merchant/store-tables/%d/1/actions", store.ID), bytes.NewBufferString(`{"action":"mark_left"}`))
	ctx.Request.Header.Set("Content-Type", "application/json")
	ctx.Params = gin.Params{{Key: "storeId", Value: fmt.Sprint(store.ID)}, {Key: "tableNo", Value: "1"}}
	ctx.Set("merchant_id", &merchant.ID)
	controller.MerchantTableBoardAction(ctx)
	if actionRecorder.Code != 200 || !strings.Contains(actionRecorder.Body.String(), `"status":"cleaning"`) {
		t.Fatalf("mark-left status=%d body=%s", actionRecorder.Code, actionRecorder.Body.String())
	}

	invalidRecorder := httptest.NewRecorder()
	ctx, _ = gin.CreateTestContext(invalidRecorder)
	ctx.Request = httptest.NewRequest("POST", fmt.Sprintf("/merchant/store-tables/%d/1/actions", store.ID), bytes.NewBufferString(`{"action":"delete_everything"}`))
	ctx.Request.Header.Set("Content-Type", "application/json")
	ctx.Params = gin.Params{{Key: "storeId", Value: fmt.Sprint(store.ID)}, {Key: "tableNo", Value: "1"}}
	ctx.Set("merchant_id", &merchant.ID)
	controller.MerchantTableBoardAction(ctx)
	if invalidRecorder.Code != 400 {
		t.Fatalf("invalid action status=%d body=%s", invalidRecorder.Code, invalidRecorder.Body.String())
	}
}
