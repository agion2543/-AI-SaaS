package bootstrap

import (
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"go-web-gin-health/internal/config"
	"go-web-gin-health/internal/model"
)

func openInitialDataSeedTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s?mode=memory&cache=shared", uuid.NewString())), &gorm.Config{})
	if err != nil {
		t.Fatalf("open synthetic SQLite database: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get synthetic SQL database: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&model.AdminRole{}, &model.AdminUser{}, &model.MembershipPackage{}, &model.MerchantPlan{}); err != nil {
		t.Fatalf("migrate synthetic seed tables: %v", err)
	}
	return db
}

func runInitialDataSeed(t *testing.T, db *gorm.DB) {
	t.Helper()
	cfg := &config.Config{
		AppEnv:                 "production",
		InitialAdminUser:       "synthetic-admin",
		InitialAdminPass:       "synthetic-initial-seed-password",
		InitialDataSeedEnabled: true,
	}
	if err := seedConfiguredInitialData(db, cfg); err != nil {
		t.Fatalf("seed synthetic initial data: %v", err)
	}
}

func TestSeedConfiguredInitialDataDisabledDoesNotMutateManagedUpgradeData(t *testing.T) {
	db := openInitialDataSeedTestDB(t)
	existingRole := model.AdminRole{
		Name:        "Operator-managed role",
		Code:        "super_admin",
		Permissions: "custom_permissions",
	}
	if err := db.Create(&existingRole).Error; err != nil {
		t.Fatalf("create synthetic existing role: %v", err)
	}

	cfg := &config.Config{
		AppEnv:                 "production",
		InitialAdminUser:       "synthetic-admin",
		InitialAdminPass:       "synthetic-initial-seed-password",
		InitialDataSeedEnabled: false,
	}
	if err := seedConfiguredInitialData(db, cfg); err != nil {
		t.Fatalf("skip synthetic startup seeds: %v", err)
	}

	var savedRole model.AdminRole
	if err := db.First(&savedRole, existingRole.ID).Error; err != nil {
		t.Fatalf("load existing role after skipped seeds: %v", err)
	}
	if savedRole.Name != existingRole.Name || savedRole.Permissions != existingRole.Permissions {
		t.Fatalf("skipped seeds changed existing role: before=%#v after=%#v", existingRole, savedRole)
	}

	for name, modelValue := range map[string]interface{}{
		"admin users":         &model.AdminUser{},
		"membership packages": &model.MembershipPackage{},
		"merchant plans":      &model.MerchantPlan{},
	} {
		var count int64
		if err := db.Model(modelValue).Count(&count).Error; err != nil {
			t.Fatalf("count %s after skipped seeds: %v", name, err)
		}
		if count != 0 {
			t.Errorf("skipped seeds created %d %s; want none", count, name)
		}
	}
}

func TestSeedInitialDataCreatesPackageAndMerchantPlanDefaults(t *testing.T) {
	db := openInitialDataSeedTestDB(t)

	runInitialDataSeed(t, db)

	var packageCount int64
	if err := db.Model(&model.MembershipPackage{}).Count(&packageCount).Error; err != nil {
		t.Fatal(err)
	}
	if packageCount != 5 {
		t.Fatalf("got %d membership packages after initial seed, want 5", packageCount)
	}
	var monthlyPackage model.MembershipPackage
	if err := db.Where("code = ?", "month").First(&monthlyPackage).Error; err != nil {
		t.Fatal(err)
	}
	if monthlyPackage.Name != "月卡" || monthlyPackage.Price != 12900 || monthlyPackage.Quota != 500 {
		t.Fatalf("unexpected monthly package defaults: %#v", monthlyPackage)
	}

	var planCount int64
	if err := db.Model(&model.MerchantPlan{}).Count(&planCount).Error; err != nil {
		t.Fatal(err)
	}
	if planCount != 2 {
		t.Fatalf("got %d merchant plans after initial seed, want 2", planCount)
	}
	var monthlyPlan model.MerchantPlan
	if err := db.Where("name = ?", "月付").First(&monthlyPlan).Error; err != nil {
		t.Fatal(err)
	}
	if monthlyPlan.PriceCents != 19900 || monthlyPlan.DurationDays != 30 {
		t.Fatalf("unexpected monthly merchant plan defaults: %#v", monthlyPlan)
	}
}

func TestSeedInitialDataPreservesEditsCreatesMissingPackagesAndDoesNotRecreateMerchantPlanDefaults(t *testing.T) {
	db := openInitialDataSeedTestDB(t)
	runInitialDataSeed(t, db)

	var pkg model.MembershipPackage
	if err := db.Where("code = ?", "day").First(&pkg).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&pkg).Updates(map[string]interface{}{
		"name":  "自定义日卡",
		"price": 1777,
		"quota": 17,
	}).Error; err != nil {
		t.Fatalf("customize synthetic membership package: %v", err)
	}

	var plan model.MerchantPlan
	if err := db.Where("name = ?", "月付").First(&plan).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&plan).Updates(map[string]interface{}{
		"name":          "自定义月付",
		"price_cents":   18888,
		"duration_days": 33,
	}).Error; err != nil {
		t.Fatalf("customize synthetic merchant plan: %v", err)
	}
	if err := db.Where("name = ?", "年付").Delete(&model.MerchantPlan{}).Error; err != nil {
		t.Fatalf("remove synthetic merchant plan seed: %v", err)
	}

	if err := db.Where("code = ?", "week").Delete(&model.MembershipPackage{}).Error; err != nil {
		t.Fatalf("remove synthetic package seed: %v", err)
	}

	runInitialDataSeed(t, db)

	var savedPackage model.MembershipPackage
	if err := db.Where("code = ?", "day").First(&savedPackage).Error; err != nil {
		t.Fatal(err)
	}
	if savedPackage.ID != pkg.ID || savedPackage.Name != "自定义日卡" || savedPackage.Price != 1777 || savedPackage.Quota != 17 {
		t.Fatalf("edited membership package changed during reseed: %#v", savedPackage)
	}

	var savedPlan model.MerchantPlan
	if err := db.First(&savedPlan, plan.ID).Error; err != nil {
		t.Fatal(err)
	}
	if savedPlan.Name != "自定义月付" || savedPlan.PriceCents != 18888 || savedPlan.DurationDays != 33 {
		t.Fatalf("edited merchant plan changed during reseed: %#v", savedPlan)
	}

	var recreatedPackage model.MembershipPackage
	if err := db.Where("code = ?", "week").First(&recreatedPackage).Error; err != nil {
		t.Fatalf("missing package seed was not recreated: %v", err)
	}
	if recreatedPackage.Name != "周卡" || recreatedPackage.Price != 4990 || recreatedPackage.Quota != 100 {
		t.Fatalf("recreated package has unexpected defaults: %#v", recreatedPackage)
	}

	var savedPlanCount int64
	if err := db.Model(&model.MerchantPlan{}).Count(&savedPlanCount).Error; err != nil {
		t.Fatal(err)
	}
	if savedPlanCount != 1 {
		t.Fatalf("got %d merchant plans after reseed with an existing renamed plan, want only the original plan", savedPlanCount)
	}
	var defaultPlanCount int64
	if err := db.Model(&model.MerchantPlan{}).Where("name IN ?", []string{"月付", "年付"}).Count(&defaultPlanCount).Error; err != nil {
		t.Fatal(err)
	}
	if defaultPlanCount != 0 {
		t.Fatalf("reseed recreated %d named default merchant plans after one was renamed and another deleted", defaultPlanCount)
	}
}

func TestHistoricalCleanPendingMerchantsBecomeBasicFreeButRejectedAndPausedDoNot(t *testing.T) {
	db := openInitialDataSeedTestDB(t)
	if err := db.AutoMigrate(&model.Merchant{}, &model.AuditLog{}); err != nil {
		t.Fatalf("migrate synthetic merchant tables: %v", err)
	}
	reviewedAt := time.Now().Add(-time.Hour)
	future := time.Now().Add(24 * time.Hour)
	clean := model.Merchant{Name: "合成历史干净待处理商家", Status: "pending"}
	rejected := model.Merchant{Name: "合成历史拒绝商家", Status: "pending", ReviewReason: "资料不完整", ReviewedAt: &reviewedAt, ReviewedBy: 7}
	suspended := model.Merchant{Name: "合成冻结商家", Status: "suspended", SubscriptionStatus: "active", SubscriptionExpireAt: &future}
	paused := model.Merchant{Name: "合成暂停商家", Status: "active", SubscriptionStatus: "paused", SubscriptionExpireAt: &future}
	paidPending := model.Merchant{Name: "合成历史已付费待处理商家", Status: "pending", SubscriptionStatus: "active", SubscriptionPlan: "month", SubscriptionExpireAt: &future}
	for _, merchant := range []*model.Merchant{&clean, &rejected, &suspended, &paused, &paidPending} {
		if err := db.Create(merchant).Error; err != nil {
			t.Fatalf("create synthetic merchant: %v", err)
		}
	}

	if err := activateHistoricalCleanPendingMerchants(db); err != nil {
		t.Fatalf("activate historical clean pending merchants: %v", err)
	}
	// Idempotent: a second startup pass must not duplicate the audit row.
	if err := activateHistoricalCleanPendingMerchants(db); err != nil {
		t.Fatalf("second activation pass: %v", err)
	}

	var savedClean model.Merchant
	if err := db.First(&savedClean, clean.ID).Error; err != nil {
		t.Fatal(err)
	}
	if savedClean.Status != "active" || savedClean.SubscriptionStatus != model.MerchantSubscriptionStatusFree || savedClean.SubscriptionPlan != model.MerchantBasicFreePlanName || savedClean.SubscriptionExpireAt != nil {
		t.Fatalf("clean pending merchant=%+v, want active basic-free", savedClean)
	}
	var savedRejected model.Merchant
	if err := db.First(&savedRejected, rejected.ID).Error; err != nil {
		t.Fatal(err)
	}
	if savedRejected.Status != "pending" || savedRejected.ReviewReason == "" {
		t.Fatalf("rejected merchant=%+v, want still pending with reason", savedRejected)
	}
	var savedSuspended model.Merchant
	if err := db.First(&savedSuspended, suspended.ID).Error; err != nil {
		t.Fatal(err)
	}
	if savedSuspended.Status != "suspended" || savedSuspended.SubscriptionStatus != "active" {
		t.Fatalf("suspended merchant changed: %+v", savedSuspended)
	}
	var savedPaused model.Merchant
	if err := db.First(&savedPaused, paused.ID).Error; err != nil {
		t.Fatal(err)
	}
	if savedPaused.Status != "active" || savedPaused.SubscriptionStatus != "paused" {
		t.Fatalf("paused merchant changed: %+v", savedPaused)
	}
	var savedPaid model.Merchant
	if err := db.First(&savedPaid, paidPending.ID).Error; err != nil {
		t.Fatal(err)
	}
	if savedPaid.Status != "active" || savedPaid.SubscriptionStatus != "active" || savedPaid.SubscriptionExpireAt == nil {
		t.Fatalf("paid pending merchant=%+v, want active paid state preserved", savedPaid)
	}
	var auditCount int64
	if err := db.Model(&model.AuditLog{}).Where("action = ? AND merchant_id = ?", "merchant_historical_pending_free_activated", clean.ID).Count(&auditCount).Error; err != nil {
		t.Fatal(err)
	}
	if auditCount != 1 {
		t.Fatalf("historical activation audit count=%d, want 1", auditCount)
	}
}
