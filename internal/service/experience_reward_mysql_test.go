package service

// Real MySQL 8 evidence for rev4.1 batch 1: v38 migration through the
// real ApplyLatest chain, DATETIME(3) column types, UTC raw storage under
// loc=Local, idempotent concurrent claims, claim-vs-close and
// claim-vs-switch consistency, concurrent switch. Gated by
// AI_IDEMPOTENCY_MYSQL_IT_DSN like the other isolated-MySQL tests.

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	gormlogger "gorm.io/gorm/logger"

	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/schema"
)

func TestMySQLExperienceRewardLifecycle(t *testing.T) {
	control, baseConfig := openAIIdempotencyMySQLIT(t)
	rawDB, _ := createAIIdempotencyITDatabase(t, control, baseConfig)
	var version string
	if err := rawDB.QueryRow(`SELECT VERSION()`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	t.Logf("MySQL version=%s TZ=%s", version, time.Local.String())
	var ledger int
	if err := rawDB.QueryRow(`SELECT COUNT(*) FROM app_schema_migrations WHERE state='applied'`).Scan(&ledger); err != nil || ledger != 38 {
		t.Fatalf("ledger applied=%d err=%v want 38", ledger, err)
	}
	var badCols int
	if err := rawDB.QueryRow(`SELECT COUNT(*) FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME IN ('experience_rewards','experience_reward_claims')
		AND COLUMN_NAME IN ('valid_from','valid_to','expires_at','status_changed_at','handled_at','created_at','updated_at')
		AND (DATA_TYPE<>'datetime' OR DATETIME_PRECISION<>3)`).Scan(&badCols); err != nil || badCols != 0 {
		t.Fatalf("bad datetime cols=%d err=%v", badCols, err)
	}

	if r, err := schema.ApplyLatest(context.Background(), rawDB); err != nil || r != schema.ResultAlready {
		t.Fatalf("rerun ApplyLatest: %q %v", r, err)
	}
	if r, err := schema.ApplyExperienceRewardV38(context.Background(), rawDB); err != nil || r != schema.ResultAlready {
		t.Fatalf("v38 probe: %q %v", r, err)
	}
	cfg := baseConfig.Clone()
	if err := rawDB.QueryRow(`SELECT DATABASE()`).Scan(&cfg.DBName); err != nil {
		t.Fatal(err)
	}
	gdb, err := gorm.Open(mysql.Open(cfg.FormatDSN()), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := gdb.DB()
	sqlDB.SetMaxOpenConns(30)
	t.Cleanup(func() { _ = sqlDB.Close() })

	merchant := model.Merchant{Name: "mysql种草商户", Status: "active", SubscriptionPlan: model.MerchantZhongcaokaPlanName, SubscriptionStatus: "active"}
	if err := gdb.Create(&merchant).Error; err != nil {
		t.Fatal(err)
	}
	store := model.Store{MerchantID: merchant.ID, Name: "青禾小馆", Status: "active", IsOpen: true}
	if err := gdb.Create(&store).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Create(&model.ExperienceShareConfig{StoreID: store.ID, MerchantID: merchant.ID, Enabled: true}).Error; err != nil {
		t.Fatal(err)
	}
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 3)
	}
	svc := NewExperienceRewardServiceWithKeys(gdb, map[int][]byte{1: key}, 1)
	fixed := time.Date(2027, 1, 2, 4, 5, 6, 123000000, time.UTC)
	svc.SetNowFunc(func() time.Time { return fixed })
	reward, err := svc.CreateReward(merchant.ID, RewardInput{StoreID: store.ID, Name: "饮料", ClaimValidDays: 7})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.EnableReward(merchant.ID, reward.ID, false); err != nil {
		t.Fatal(err)
	}

	// Concurrent same idempotency key: one row, same token for all.
	idem := "a23e4567-e89b-12d3-a456-426614174000"
	var wg sync.WaitGroup
	tokens := make(chan string, 8)
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, token, _, err := svc.CreateClaim(store.ID, reward.ID, idem, "13800138000")
			tokens <- token
			errs <- err
		}()
	}
	wg.Wait()
	close(tokens)
	close(errs)
	first := ""
	for token := range tokens {
		if first == "" {
			first = token
		} else if token != first {
			t.Fatalf("concurrent tokens differ")
		}
	}
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent claim err=%v", err)
		}
	}
	var rows int64
	gdb.Model(&model.ExperienceRewardClaim{}).Where("idempotency_key = ?", idem).Count(&rows)
	if rows != 1 {
		t.Fatalf("idempotent rows=%d want 1", rows)
	}
	// Raw UTC storage independent of process TZ / loc=Local.
	var rawCreated string
	if err := rawDB.QueryRow(`SELECT DATE_FORMAT(created_at,'%Y-%m-%d %H:%i:%s.%f') FROM experience_reward_claims WHERE idempotency_key=?`, idem).Scan(&rawCreated); err != nil {
		t.Fatal(err)
	}
	if rawCreated != "2027-01-02 04:05:06.123000" {
		t.Fatalf("raw created_at=%q want UTC wall clock", rawCreated)
	}

	// Claim vs close-config race: exactly one consistent outcome.
	for round := 0; round < 5; round++ {
		gdb.Model(&model.ExperienceShareConfig{}).Where("store_id = ?", store.ID).Update("enabled", true)
		raceKey := fmt.Sprintf("b23e4567-e89b-12d3-a456-42661417400%d", round)
		var claimErr, closeErr error
		var wg2 sync.WaitGroup
		wg2.Add(2)
		go func() {
			defer wg2.Done()
			_, _, _, claimErr = svc.CreateClaim(store.ID, reward.ID, raceKey, "")
		}()
		go func() {
			defer wg2.Done()
			closeErr = gdb.Transaction(func(tx *gorm.DB) error {
				var cfgRow model.ExperienceShareConfig
				if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("store_id = ?", store.ID).First(&cfgRow).Error; err != nil {
					return err
				}
				return tx.Model(&model.ExperienceShareConfig{}).Where("store_id = ?", store.ID).Update("enabled", false).Error
			})
		}()
		wg2.Wait()
		if closeErr != nil {
			t.Fatalf("close err=%v", closeErr)
		}
		var n int64
		gdb.Model(&model.ExperienceRewardClaim{}).Where("idempotency_key = ?", raceKey).Count(&n)
		if claimErr == nil && n != 1 {
			t.Fatalf("round %d claim succeeded but rows=%d", round, n)
		}
		if claimErr != nil && n != 0 {
			t.Fatalf("round %d claim failed (%v) but rows=%d", round, claimErr, n)
		}
	}
	gdb.Model(&model.ExperienceShareConfig{}).Where("store_id = ?", store.ID).Update("enabled", true)

	// Concurrent switch to two targets: exactly one enabled afterwards.
	r2, _ := svc.CreateReward(merchant.ID, RewardInput{StoreID: store.ID, Name: "礼品", ClaimValidDays: 7})
	r3, _ := svc.CreateReward(merchant.ID, RewardInput{StoreID: store.ID, Name: "小吃", ClaimValidDays: 7})
	var wg3 sync.WaitGroup
	for _, target := range []uint{r2.ID, r3.ID} {
		wg3.Add(1)
		go func(id uint) {
			defer wg3.Done()
			_, _ = svc.EnableReward(merchant.ID, id, true)
		}(target)
	}
	wg3.Wait()
	var enabled int64
	gdb.Model(&model.ExperienceReward{}).Where("store_id = ? AND enabled = ?", store.ID, true).Count(&enabled)
	if enabled != 1 {
		t.Fatalf("enabled after concurrent switch=%d want 1", enabled)
	}
	// Claim against whichever reward ended enabled succeeds; disabled fails.
	var active model.ExperienceReward
	gdb.Where("store_id = ? AND enabled = ?", store.ID, true).First(&active)
	if _, _, _, err := svc.CreateClaim(store.ID, active.ID, "c23e4567-e89b-12d3-a456-426614174000", ""); err != nil {
		t.Fatalf("claim active reward: %v", err)
	}
	if _, _, _, err := svc.CreateClaim(store.ID, reward.ID, "d23e4567-e89b-12d3-a456-426614174000", ""); err == nil {
		t.Fatal("claim disabled reward accepted on MySQL")
	}
}
