package service

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"go-web-gin-health/internal/model"
)

func shareActivityConfigTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	// File-backed SQLite in WAL mode: unlike the shared-cache in-memory DB,
	// concurrent writers serialize through the busy handler instead of
	// failing at once with SQLITE_LOCKED ("database table is locked"), so
	// the losers reach the unique-key error exactly like on MySQL (1062).
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(10000)&_pragma=synchronous(NORMAL)", filepath.Join(t.TempDir(), "share-config-test.db"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open SQLite test database: %v", err)
	}
	if err := db.AutoMigrate(&model.Merchant{}, &model.ShareActivityConfig{}); err != nil {
		t.Fatalf("migrate share activity config test schema: %v", err)
	}
	return db
}

func TestGetActivityConfigConcurrentFirstOpenCreatesSingleRow(t *testing.T) {
	db := shareActivityConfigTestDB(t)
	merchant := model.Merchant{Name: "并发首开商家", Status: "active"}
	if err := db.Create(&merchant).Error; err != nil {
		t.Fatalf("create synthetic merchant: %v", err)
	}

	svc := NewShareService(db)
	const callers = 32
	errs := make([]error, callers)
	configs := make([]*model.ShareActivityConfig, callers)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			configs[i], errs[i] = svc.GetActivityConfig(merchant.ID)
		}(i)
	}
	close(start)
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("caller %d failed: %v", i, err)
		}
	}
	var count int64
	if err := db.Model(&model.ShareActivityConfig{}).Where("merchant_id = ?", merchant.ID).Count(&count).Error; err != nil {
		t.Fatalf("count configs: %v", err)
	}
	if count != 1 {
		t.Fatalf("concurrent first open created %d config rows, want 1", count)
	}
	for i, cfg := range configs {
		if cfg == nil || cfg.ID == 0 {
			t.Fatalf("caller %d got no config", i)
		}
		if cfg.ID != configs[0].ID {
			t.Fatalf("caller %d got config id %d, want %d", i, cfg.ID, configs[0].ID)
		}
		if cfg.MerchantID != merchant.ID || cfg.Enabled || cfg.FriendCouponAmount != 500 || cfg.FriendCouponThreshold != 3000 || cfg.ValidDays != 30 {
			t.Fatalf("caller %d got unexpected config: %+v", i, cfg)
		}
	}
}

// TestGetActivityConfigReReadsExistingRowOnDuplicateInsert covers the
// re-read path deterministically: it simulates the race loser by inserting
// for a merchant that already has a config, so the INSERT must hit the
// unique key on merchant_id and the helper must return the existing row
// instead of the duplicate-key error.
func TestGetActivityConfigReReadsExistingRowOnDuplicateInsert(t *testing.T) {
	db := shareActivityConfigTestDB(t)
	merchant := model.Merchant{Name: "重读商家", Status: "active"}
	if err := db.Create(&merchant).Error; err != nil {
		t.Fatalf("create synthetic merchant: %v", err)
	}
	existing := model.ShareActivityConfig{
		MerchantID:              merchant.ID,
		Enabled:                 true,
		PosterTitle:             "已存在标题",
		PosterCopy:              "已存在文案",
		FriendCouponAmount:      800,
		FriendCouponThreshold:   5000,
		ReferrerCouponAmount:    800,
		ReferrerCouponThreshold: 5000,
		ValidDays:               15,
		Status:                  "active",
	}
	if err := db.Create(&existing).Error; err != nil {
		t.Fatalf("create existing config: %v", err)
	}

	candidate := model.ShareActivityConfig{
		MerchantID:              merchant.ID,
		Enabled:                 false,
		PosterTitle:             "好友扫码领券",
		PosterCopy:              "分享给好友，好友扫码领券下单，你也可获得复购奖励。",
		FriendCouponAmount:      500,
		FriendCouponThreshold:   3000,
		ReferrerCouponAmount:    500,
		ReferrerCouponThreshold: 3000,
		ValidDays:               30,
		Status:                  "active",
	}
	if err := NewShareService(db).createActivityConfig(&candidate); err != nil {
		t.Fatalf("createActivityConfig on duplicate key: %v", err)
	}
	if candidate.ID != existing.ID {
		t.Fatalf("re-read returned config id %d, want existing %d", candidate.ID, existing.ID)
	}
	if !candidate.Enabled || candidate.PosterTitle != "已存在标题" || candidate.FriendCouponAmount != 800 || candidate.ValidDays != 15 {
		t.Fatalf("re-read returned wrong row: %+v", candidate)
	}
	var count int64
	if err := db.Model(&model.ShareActivityConfig{}).Where("merchant_id = ?", merchant.ID).Count(&count).Error; err != nil {
		t.Fatalf("count configs: %v", err)
	}
	if count != 1 {
		t.Fatalf("duplicate insert left %d config rows, want 1", count)
	}
}

func TestGetActivityConfigSequentialFirstOpenCreatesThenReuses(t *testing.T) {
	db := shareActivityConfigTestDB(t)
	merchant := model.Merchant{Name: "顺序首开商家", Status: "active"}
	if err := db.Create(&merchant).Error; err != nil {
		t.Fatalf("create synthetic merchant: %v", err)
	}
	svc := NewShareService(db)
	first, err := svc.GetActivityConfig(merchant.ID)
	if err != nil {
		t.Fatalf("first GetActivityConfig: %v", err)
	}
	if first.ID == 0 || first.MerchantID != merchant.ID || first.Enabled || first.FriendCouponAmount != 500 || first.ValidDays != 30 {
		t.Fatalf("first call returned unexpected config: %+v", first)
	}
	second, err := svc.GetActivityConfig(merchant.ID)
	if err != nil {
		t.Fatalf("second GetActivityConfig: %v", err)
	}
	if first.ID != second.ID {
		t.Fatalf("second call created a new config: %d vs %d", first.ID, second.ID)
	}
	var count int64
	if err := db.Model(&model.ShareActivityConfig{}).Where("merchant_id = ?", merchant.ID).Count(&count).Error; err != nil {
		t.Fatalf("count configs: %v", err)
	}
	if count != 1 {
		t.Fatalf("sequential first open created %d config rows, want 1", count)
	}
}
