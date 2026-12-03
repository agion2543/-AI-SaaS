package service

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"go-web-gin-health/internal/model"
)

func newQuickOnboardingTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s?mode=memory&cache=shared", uuid.NewString())), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(
		&model.Merchant{}, &model.Store{}, &model.StoreProduct{},
		&model.StoreTableConfig{}, &model.StoreTable{}, &model.MerchantPaymentConfig{},
		&model.Promotion{}, &model.ShareActivityConfig{}, &model.ReferralCoupon{},
	); err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	return db
}

func quickOnboardingByKey(summary *MerchantQuickOnboardingSummary) map[string]MerchantQuickOnboardingItem {
	items := make(map[string]MerchantQuickOnboardingItem, len(summary.Items))
	for _, item := range summary.Items {
		items[item.Key] = item
	}
	return items
}

func TestMerchantQuickOnboardingMissingItemsAndTenantIsolation(t *testing.T) {
	db := newQuickOnboardingTestDB(t)
	merchant := model.Merchant{Name: "quick-missing", Status: "active"}
	other := model.Merchant{Name: "quick-other", Status: "active"}
	for _, row := range []*model.Merchant{&merchant, &other} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	// A complete-looking other tenant must not complete this merchant.
	otherStore := model.Store{MerchantID: other.ID, Name: "其他门店", Address: "其他地址", ContactPhone: "13800138000", BusinessHours: "09:00-21:00", Status: "active", IsOpen: true}
	if err := db.Create(&otherStore).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.StoreProduct{StoreID: otherStore.ID, Name: "其他商品", Price: 100, Status: "active"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.MerchantPaymentConfig{MerchantID: other.ID, Mode: "direct", Status: "enabled", AuditStatus: "approved", WechatQRCode: "other-qr"}).Error; err != nil {
		t.Fatal(err)
	}

	summary, err := (&MerchantService{db: db}).merchantQuickOnboardingAt(merchant.ID, time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if summary.ReadyToOpen || summary.RequiredTotal != 4 || summary.RequiredCompleted != 0 || summary.OptionalTotal != 1 || summary.OptionalCompleted != 0 {
		t.Fatalf("unexpected missing summary: %+v", summary)
	}
	items := quickOnboardingByKey(summary)
	for _, key := range []string{"store_info", "products", "tables", "payment", "coupons"} {
		if items[key].Completed || items[key].Reason == "" || items[key].PCPath == "" || items[key].MobilePath == "" {
			t.Fatalf("item %s should be incomplete with reason and links: %+v", key, items[key])
		}
	}
	if items["coupons"].Required {
		t.Fatal("coupons must stay optional")
	}
}

func TestMerchantQuickOnboardingCompleteAndPaymentReviewBoundary(t *testing.T) {
	db := newQuickOnboardingTestDB(t)
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	merchant := model.Merchant{Name: "quick-ready", Status: "active"}
	if err := db.Create(&merchant).Error; err != nil {
		t.Fatal(err)
	}
	store := model.Store{MerchantID: merchant.ID, Name: "山风小馆", Address: "演示路 1 号", ContactPhone: "13800138000", BusinessHours: "09:00-21:00", Status: "active", IsOpen: true}
	if err := db.Create(&store).Error; err != nil {
		t.Fatal(err)
	}
	stock := 5
	if err := db.Create(&model.StoreProduct{StoreID: store.ID, Name: "演示面", Price: 1800, Status: "active", Stock: &stock}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.StoreTableConfig{StoreID: store.ID, TableCount: 2}).Error; err != nil {
		t.Fatal(err)
	}
	for _, no := range []int{1, 2} {
		if err := db.Create(&model.StoreTable{StoreID: store.ID, TableNo: no, TableCode: fmt.Sprintf("quick-table-%d", no)}).Error; err != nil {
			t.Fatal(err)
		}
	}
	payment := model.MerchantPaymentConfig{MerchantID: merchant.ID, Mode: "direct", Status: "disabled", AuditStatus: "pending", WechatQRCode: "merchant-qr"}
	if err := db.Create(&payment).Error; err != nil {
		t.Fatal(err)
	}
	expiredTo := now.Add(-time.Hour)
	if err := db.Create(&model.Promotion{MerchantID: merchant.ID, Title: "过期活动", Status: "published", ValidTo: &expiredTo}).Error; err != nil {
		t.Fatal(err)
	}

	service := &MerchantService{db: db}
	summary, err := service.merchantQuickOnboardingAt(merchant.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	items := quickOnboardingByKey(summary)
	if summary.ReadyToOpen || summary.RequiredCompleted != 3 {
		t.Fatalf("pending payment review must block readiness: %+v", summary)
	}
	if items["payment"].Completed || items["payment"].StatusText != "待审核" {
		t.Fatalf("unexpected payment item: %+v", items["payment"])
	}
	if items["coupons"].Completed {
		t.Fatalf("expired promotion must not count: %+v", items["coupons"])
	}

	if err := db.Model(&payment).Updates(map[string]interface{}{"status": "enabled", "audit_status": "approved"}).Error; err != nil {
		t.Fatal(err)
	}
	validTo := now.Add(24 * time.Hour)
	if err := db.Create(&model.Promotion{MerchantID: merchant.ID, Title: "开业活动", Status: "published", ValidTo: &validTo}).Error; err != nil {
		t.Fatal(err)
	}
	summary, err = service.merchantQuickOnboardingAt(merchant.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	items = quickOnboardingByKey(summary)
	if !summary.ReadyToOpen || summary.RequiredCompleted != 4 || summary.OptionalCompleted != 1 {
		t.Fatalf("unexpected ready summary: %+v", summary)
	}
	if items["products"].StoreID == nil || *items["products"].StoreID != store.ID || items["tables"].StoreID == nil || *items["tables"].StoreID != store.ID {
		t.Fatalf("product and table actions must carry the store id for direct links: %+v %+v", items["products"], items["tables"])
	}
	if !strings.Contains(items["payment"].Reason, "核对实际到账") {
		t.Fatalf("payment reason must state manual receipt check: %+v", items["payment"])
	}
}
