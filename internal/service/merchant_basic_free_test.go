package service

import (
	"errors"
	"testing"
	"time"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
)

func TestBasicFreeMerchantStoreLimitAndGrowthServiceGates(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	if err := db.AutoMigrate(&model.MerchantGroupBuyLink{}, &model.ShareActivityConfig{}); err != nil {
		t.Fatal(err)
	}
	merchant := model.Merchant{Name: "基础免费服务门禁商家", Status: "active", SubscriptionStatus: model.MerchantSubscriptionStatusFree, SubscriptionPlan: model.MerchantBasicFreePlanName}
	if err := db.Create(&merchant).Error; err != nil {
		t.Fatal(err)
	}
	service := NewMerchantService(nil, db)
	store, err := service.CreateStore(merchant.ID, dto.CreateStoreRequest{Name: "唯一门店", ContactPhone: "13800000001"})
	if err != nil {
		t.Fatalf("basic-free first store: %v", err)
	}
	if _, err := service.CreateStore(merchant.ID, dto.CreateStoreRequest{Name: "第二门店", ContactPhone: "13800000001"}); err == nil {
		t.Fatal("basic-free merchant unexpectedly created a second active store")
	}
	second := model.Store{MerchantID: merchant.ID, Name: "历史停用门店", Status: "inactive", ContactPhone: "13800000001"}
	if err := db.Create(&second).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := service.UpdateStore(merchant.ID, second.ID, dto.UpdateStoreRequest{Name: second.Name, ContactPhone: "13800000001", Status: "active"}); err == nil {
		t.Fatal("basic-free merchant unexpectedly reactivated a second store")
	}

	if _, err := service.SavePromotion(merchant.ID, 0, dto.SavePromotionRequest{Title: "增长活动", Type: "amount", Status: "draft", Threshold: 100, Discount: 10}); !errors.Is(err, errMerchantGrowthPlanRequired) {
		t.Fatalf("basic-free promotion err=%v, want growth-plan error", err)
	}
	if _, _, err := service.ListMerchantCustomers(merchant.ID, 1, 10, MerchantCustomerProfileFilter{}); !errors.Is(err, errMerchantGrowthPlanRequired) {
		t.Fatalf("basic-free customer list err=%v, want growth-plan error", err)
	}
	if _, err := service.OpsDailySummary(merchant.ID, time.Now().Format("2006-01-02")); !errors.Is(err, errMerchantGrowthPlanRequired) {
		t.Fatalf("basic-free ops dashboard err=%v, want growth-plan error", err)
	}
	if _, err := NewShareService(db).GetActivityConfig(merchant.ID); !errors.Is(err, errMerchantGrowthPlanRequired) {
		t.Fatalf("basic-free share config err=%v, want growth-plan error", err)
	}
	if _, err := NewMerchantGroupBuyService(db).List(merchant.ID, store.ID); !errors.Is(err, errMerchantGrowthPlanRequired) {
		t.Fatalf("basic-free group-buy list err=%v, want growth-plan error", err)
	}

	promotion := model.Promotion{MerchantID: merchant.ID, StoreID: &store.ID, Title: "历史活动", Type: "amount", Status: "active", Threshold: 100, Discount: 10}
	if err := db.Create(&promotion).Error; err != nil {
		t.Fatal(err)
	}
	publicPromotions, err := service.ListPublicPromotions(store.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(publicPromotions) != 0 {
		t.Fatalf("basic-free public promotions=%d, want 0", len(publicPromotions))
	}
}

func TestBasicFreeTurnoverWindowAndDiagnosticsUseRealAggregates(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	merchant := model.Merchant{Name: "基础免费诊断商家", Status: "active", SubscriptionStatus: model.MerchantSubscriptionStatusFree, SubscriptionPlan: model.MerchantBasicFreePlanName}
	if err := db.Create(&merchant).Error; err != nil {
		t.Fatal(err)
	}
	store := model.Store{MerchantID: merchant.ID, Name: "诊断门店", Status: "active", IsOpen: true}
	if err := db.Create(&store).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	old := now.AddDate(0, 0, -45)
	orders := []model.Order{
		{OrderNo: "FREE-DIAG-1", OrderType: "store_order", MerchantID: &merchant.ID, StoreID: &store.ID, CustomerPhone: "13800000001", TotalAmount: 1200, PaidAt: &now, Status: "completed", BaseModel: model.BaseModel{CreatedAt: now}},
		{OrderNo: "FREE-DIAG-2", OrderType: "store_order", MerchantID: &merchant.ID, StoreID: &store.ID, CustomerPhone: "13800000001", TotalAmount: 800, PaidAt: &now, Status: "completed", BaseModel: model.BaseModel{CreatedAt: now}},
		{OrderNo: "FREE-DIAG-3", OrderType: "store_order", MerchantID: &merchant.ID, StoreID: &store.ID, CustomerPhone: "13800000002", TotalAmount: 500, Status: "payment_confirming", BaseModel: model.BaseModel{CreatedAt: now}},
		{OrderNo: "FREE-DIAG-OLD", OrderType: "store_order", MerchantID: &merchant.ID, StoreID: &store.ID, CustomerPhone: "13800000003", TotalAmount: 9999, PaidAt: &old, Status: "completed", BaseModel: model.BaseModel{CreatedAt: old}},
	}
	for i := range orders {
		if err := db.Create(&orders[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Create(&model.StoreProduct{StoreID: store.ID, Name: "未动销诊断商品", Price: 100, Status: "active"}).Error; err != nil {
		t.Fatal(err)
	}
	service := NewMerchantService(nil, db)
	diagnostics, err := service.MerchantBasicDiagnostics(merchant.ID)
	if err != nil {
		t.Fatal(err)
	}
	if diagnostics["pending_payment_confirmation_count"] != int64(1) || diagnostics["recent_30d_order_count"] != int64(2) || diagnostics["recent_30d_sales_amount"] != int64(2000) || diagnostics["accumulated_customer_count"] != int64(3) || diagnostics["history_order_count"] != int64(1) || diagnostics["product_issue_count"] != int64(1) {
		t.Fatalf("diagnostics=%#v, want pending=1 recent orders=2 sales=2000 customers=3", diagnostics)
	}
	turnover, err := service.MerchantTurnover(merchant.ID, "2000-01-01", now.Format("2006-01-02"), 0)
	if err != nil {
		t.Fatal(err)
	}
	if turnover["order_count"] != int64(2) || turnover["trade_amount"] != int64(2000) {
		t.Fatalf("clamped turnover=%#v, want recent 2 orders / 2000", turnover)
	}
	if _, err := service.MerchantTurnover(merchant.ID, "2000-01-01", "2000-01-31", 0); err == nil {
		t.Fatal("basic-free merchant unexpectedly queried turnover older than 30 days")
	}
}
