package service

import (
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
)

func counterOrderTestDB(t *testing.T) (*gorm.DB, model.Merchant, model.Store, model.StoreProduct) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s?mode=memory&cache=shared", uuid.NewString())), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Merchant{}, &model.Store{}, &model.StoreProduct{}, &model.Order{}, &model.OrderItem{},
		&model.MerchantPaymentConfig{}, &model.StoreTableConfig{}, &model.StoreTable{},
		&model.PaymentRecord{}, &model.CustomerProfile{}, &model.MaintenancePlan{}); err != nil {
		t.Fatal(err)
	}
	expiry := time.Now().Add(24 * time.Hour)
	merchant := model.Merchant{Name: "counter-merchant", Status: "active", SubscriptionStatus: "active", SubscriptionExpireAt: &expiry}
	if err := db.Create(&merchant).Error; err != nil {
		t.Fatal(err)
	}
	store := model.Store{MerchantID: merchant.ID, Name: "counter-store", Status: "active", IsOpen: true}
	if err := db.Create(&store).Error; err != nil {
		t.Fatal(err)
	}
	product := model.StoreProduct{StoreID: store.ID, Name: "拿铁", Price: 1800, Category: "咖啡", Status: "active"}
	if err := db.Create(&product).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.StoreTableConfig{StoreID: store.ID, TableCount: 3}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.MerchantPaymentConfig{
		MerchantID: merchant.ID, Mode: "direct", Status: "enabled", AuditStatus: "approved",
		AccountName: "测试门店", AccountType: "merchant", WechatQRCode: "/uploads/merchant-payment/qr.png",
	}).Error; err != nil {
		t.Fatal(err)
	}
	return db, merchant, store, product
}

func TestCreateMerchantCounterOrder(t *testing.T) {
	db, merchant, store, product := counterOrderTestDB(t)
	svc := NewOrderService(db)

	order, config, err := svc.CreateMerchantCounterOrder(merchant.ID, dto.CreateCounterOrderRequest{
		StoreID: store.ID, TableNo: 2,
		Items: []dto.CustomerOrderItemRequest{{ProductID: product.ID, Quantity: 2}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if order.Channel != model.OrderChannelMerchantCounter || order.TotalAmount != 3600 || order.Status != "submitted" {
		t.Fatalf("unexpected order: channel=%s total=%d status=%s", order.Channel, order.TotalAmount, order.Status)
	}
	if order.MerchantNote != "代客点单 · 2号桌" {
		t.Fatalf("note=%q", order.MerchantNote)
	}
	if config == nil || config.WechatQRCode == "" {
		t.Fatal("payment QR config missing")
	}
	var items int64
	db.Model(&model.OrderItem{}).Where("order_id = ?", order.ID).Count(&items)
	if items != 1 {
		t.Fatalf("order_items=%d", items)
	}
	if !ValidOrderChannel(order.Channel) {
		t.Fatal("counter channel must be a valid order channel")
	}

	// Other merchant cannot order against this store; bad table rejected.
	if _, _, err := svc.CreateMerchantCounterOrder(merchant.ID+99, dto.CreateCounterOrderRequest{
		StoreID: store.ID, Items: []dto.CustomerOrderItemRequest{{ProductID: product.ID, Quantity: 1}},
	}); err == nil {
		t.Fatal("cross-merchant counter order must fail")
	}
	if _, _, err := svc.CreateMerchantCounterOrder(merchant.ID, dto.CreateCounterOrderRequest{
		StoreID: store.ID, TableNo: 9, Items: []dto.CustomerOrderItemRequest{{ProductID: product.ID, Quantity: 1}},
	}); err == nil {
		t.Fatal("unknown table must fail")
	}

	// Existing confirm flow: pending -> received after manual confirmation.
	confirmed, err := svc.ConfirmMerchantOrderPayment(merchant.ID, order.ID)
	if err != nil {
		t.Fatal(err)
	}
	if confirmed.PaidAt == nil || confirmed.Status != "received" {
		t.Fatalf("confirmed status=%s paid=%v", confirmed.Status, confirmed.PaidAt)
	}
}
