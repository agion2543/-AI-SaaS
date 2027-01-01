//go:build cgo

package service

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"go-web-gin-health/internal/model"
)

func rewardTestDB(t *testing.T) (*gorm.DB, *ExperienceRewardService, model.Merchant, model.Store, model.ExperienceReward) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "reward.db")), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Merchant{}, &model.Store{}, &model.ExperienceShareConfig{},
		&model.ExperienceShareEvent{}, &model.ExperienceReward{}, &model.ExperienceRewardClaim{}); err != nil {
		t.Fatal(err)
	}
	merchant := model.Merchant{Name: "种草商户", Status: "active", SubscriptionPlan: model.MerchantZhongcaokaPlanName, SubscriptionStatus: "active"}
	if err := db.Create(&merchant).Error; err != nil {
		t.Fatal(err)
	}
	store := model.Store{MerchantID: merchant.ID, Name: "青禾小馆", Status: "active", IsOpen: true}
	if err := db.Create(&store).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.ExperienceShareConfig{StoreID: store.ID, MerchantID: merchant.ID, Enabled: true}).Error; err != nil {
		t.Fatal(err)
	}
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	svc := NewExperienceRewardServiceWithKeys(db, map[int][]byte{1: key}, 1)
	fixed := time.Date(2027, 1, 2, 4, 0, 0, 123000000, time.UTC)
	svc.SetNowFunc(func() time.Time { return fixed })
	reward, err := svc.CreateReward(merchant.ID, RewardInput{StoreID: store.ID, Name: "招牌饮料一杯", Conditions: "到店出示凭证", FulfilNote: "吧台领取", ClaimValidDays: 7})
	if err != nil {
		t.Fatal(err)
	}
	reward, err = svc.EnableReward(merchant.ID, reward.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	return db, svc, merchant, store, reward
}

func TestExperienceRewardClaimLifecycleAndIdempotency(t *testing.T) {
	db, svc, merchant, store, reward := rewardTestDB(t)
	idem := "123e4567-e89b-12d3-a456-426614174000"
	claim, token, replayed, err := svc.CreateClaim(store.ID, reward.ID, idem, "13800138000")
	if err != nil || replayed || !strings.HasPrefix(token, "sqr_") || len(token) != 47 {
		t.Fatalf("create claim=%+v token=%q replayed=%v err=%v", claim, token, replayed, err)
	}
	if claim.ExpiresAt.UTC().Sub(claim.CreatedAt.UTC()) != 7*24*time.Hour {
		t.Fatalf("expiry span %v", claim.ExpiresAt.UTC().Sub(claim.CreatedAt.UTC()))
	}
	again, token2, replayed, err := svc.CreateClaim(store.ID, reward.ID, idem, "13800138000")
	if err != nil || !replayed || token2 != token || again.ID != claim.ID {
		t.Fatalf("replay id=%d token match=%v replayed=%v err=%v", again.ID, token2 == token, replayed, err)
	}
	var count int64
	db.Model(&model.ExperienceRewardClaim{}).Count(&count)
	if count != 1 {
		t.Fatalf("claims=%d want 1", count)
	}
	if _, _, _, err := svc.CreateClaim(store.ID, reward.ID, idem, "13900139000"); err == nil {
		t.Fatal("same key different phone accepted")
	} else if re, ok := err.(*RewardError); !ok || re.Status != 409 || re.Code != "idempotency_conflict" {
		t.Fatalf("conflict err=%v", err)
	}
	// Config closed: replay still recovers, new claim unavailable.
	db.Model(&model.ExperienceShareConfig{}).Where("store_id = ?", store.ID).Update("enabled", false)
	if _, tok, replayed, err := svc.CreateClaim(store.ID, reward.ID, idem, "13800138000"); err != nil || !replayed || tok != token {
		t.Fatalf("closed-config replay tok match=%v replayed=%v err=%v", tok == token, replayed, err)
	}
	if _, _, _, err := svc.CreateClaim(store.ID, reward.ID, "223e4567-e89b-12d3-a456-426614174000", ""); err == nil {
		t.Fatal("new claim accepted while config closed")
	}
	db.Model(&model.ExperienceShareConfig{}).Where("store_id = ?", store.ID).Update("enabled", true)

	// Snapshot survives reward edits.
	if _, err := svc.UpdateReward(merchant.ID, reward.ID, RewardInput{StoreID: store.ID, Name: "改名奖励", ClaimValidDays: 3}); err != nil {
		t.Fatal(err)
	}
	status, _, err := svc.ClaimStatus(token)
	if err != nil || status.RewardNameSnapshot != "招牌饮料一杯" {
		t.Fatalf("snapshot=%q err=%v", status.RewardNameSnapshot, err)
	}
	// Cross-merchant detail hidden.
	if _, err := svc.ClaimDetail(merchant.ID+99, claim.ID); err == nil {
		t.Fatal("cross-merchant detail accepted")
	}
	// Staff confirm records handler; second confirm already_handled.
	done, err := svc.ConfirmClaim(merchant.ID, claim.ID, 42, "merchant_staff")
	if err != nil || done.Status != "completed" || done.HandlerID == nil || *done.HandlerID != 42 {
		t.Fatalf("confirm=%+v err=%v", done, err)
	}
	if _, err := svc.ConfirmClaim(merchant.ID, claim.ID, 42, "merchant_staff"); err == nil {
		t.Fatal("double confirm accepted")
	}
	var events int64
	db.Model(&model.ExperienceShareEvent{}).Where("event_type IN ?", []string{"reward_claimed", "reward_completed"}).Count(&events)
	if events != 2 {
		t.Fatalf("events=%d want 2", events)
	}
}

func TestExperienceRewardCancelRejectExpireAndSwitch(t *testing.T) {
	db, svc, merchant, store, reward := rewardTestDB(t)
	second, err := svc.CreateReward(merchant.ID, RewardInput{StoreID: store.ID, Name: "小礼品", ClaimValidDays: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.EnableReward(merchant.ID, second.ID, false); err == nil {
		t.Fatal("second enable without switch accepted")
	}
	if _, err := svc.EnableReward(merchant.ID, second.ID, true); err != nil {
		t.Fatal(err)
	}
	var enabled int64
	db.Model(&model.ExperienceReward{}).Where("store_id = ? AND enabled = ?", store.ID, true).Count(&enabled)
	if enabled != 1 {
		t.Fatalf("enabled=%d want 1", enabled)
	}
	// Old reward claim now unavailable.
	if _, _, _, err := svc.CreateClaim(store.ID, reward.ID, "323e4567-e89b-12d3-a456-426614174000", ""); err == nil {
		t.Fatal("claim on switched-out reward accepted")
	}
	claim, token, _, err := svc.CreateClaim(store.ID, second.ID, "423e4567-e89b-12d3-a456-426614174000", "")
	if err != nil {
		t.Fatal(err)
	}
	cancelled, _, err := svc.CancelClaim(token)
	if err != nil || cancelled.Status != "cancelled" {
		t.Fatalf("cancel=%+v err=%v", cancelled, err)
	}
	claim2, _, _, err := svc.CreateClaim(store.ID, second.ID, "523e4567-e89b-12d3-a456-426614174000", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RejectClaim(merchant.ID, claim2.ID, 7, "merchant_admin", ""); err == nil {
		t.Fatal("reject without reason accepted")
	}
	rejected, err := svc.RejectClaim(merchant.ID, claim2.ID, 7, "merchant_admin", "今日已兑完")
	if err != nil || rejected.Status != "rejected" {
		t.Fatalf("reject=%+v err=%v", rejected, err)
	}
	// Expiry boundary: advance exactly to expires_at.
	claim3, token3, _, err := svc.CreateClaim(store.ID, second.ID, "623e4567-e89b-12d3-a456-426614174000", "")
	if err != nil {
		t.Fatal(err)
	}
	svc.SetNowFunc(func() time.Time { return claim3.ExpiresAt.UTC() })
	status, _, err := svc.ClaimStatus(token3)
	if err != nil || status.Status != "expired" {
		t.Fatalf("expired status=%q err=%v", status.Status, err)
	}
	if _, err := svc.ConfirmClaim(merchant.ID, claim3.ID, 7, "merchant_admin"); err == nil {
		t.Fatal("confirm expired accepted")
	} else if re, ok := err.(*RewardError); !ok || re.Code != "claim_expired" {
		t.Fatalf("expired confirm err=%v", err)
	}
	_ = claim
}

func TestExperienceRewardMissingHistoricalKey(t *testing.T) {
	db, svc, _, store, reward := rewardTestDB(t)
	idem := "723e4567-e89b-12d3-a456-426614174000"
	_, token, _, err := svc.CreateClaim(store.ID, reward.ID, idem, "")
	if err != nil {
		t.Fatal(err)
	}
	// Simulate rotation losing v1: current v2 only.
	key2 := make([]byte, 32)
	for i := range key2 {
		key2[i] = byte(100 + i)
	}
	svc2 := NewExperienceRewardServiceWithKeys(db, map[int][]byte{2: key2}, 2)
	svc2.SetNowFunc(svc.now)
	if _, _, _, err := svc2.CreateClaim(store.ID, reward.ID, idem, ""); err == nil {
		t.Fatal("recovery with missing historical key accepted")
	} else if re, ok := err.(*RewardError); !ok || re.Status != 503 {
		t.Fatalf("missing key err=%v", err)
	}
	// Hash path still works.
	if status, _, err := svc2.ClaimStatus(token); err != nil || status.Status != "pending" {
		t.Fatalf("status with missing key=%q err=%v", status.Status, err)
	}
	// New claim with current key works.
	if _, _, _, err := svc2.CreateClaim(store.ID, reward.ID, "823e4567-e89b-12d3-a456-426614174000", ""); err != nil {
		t.Fatalf("new claim after rotation: %v", err)
	}
}
