package service

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/utils"
)

const (
	aesRotationOldSecret = "0123456789abcdef0123456789abcdef"
	aesRotationNewSecret = "fedcba9876543210fedcba9876543210"
)

func newAESRotationTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open synthetic db: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("sql db: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&model.SystemConfig{}, &model.MerchantPaymentChannel{}, &model.AuditLog{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func TestAESRotationDryRunAndExecute(t *testing.T) {
	db := newAESRotationTestDB(t)
	cfgCipher, err := utils.EncryptString(aesRotationOldSecret, "synthetic-config-secret")
	if err != nil {
		t.Fatal(err)
	}
	keyCipher, err := utils.EncryptString(aesRotationOldSecret, "synthetic-api-key")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.SystemConfig{ConfigKey: "synthetic.secret", ConfigValue: cfgCipher, IsEncrypted: true}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.SystemConfig{ConfigKey: "synthetic.public", ConfigValue: "public", IsEncrypted: false}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.MerchantPaymentChannel{OwnerType: "merchant", Channel: "wechat", APIKeyEncrypted: keyCipher}).Error; err != nil {
		t.Fatal(err)
	}

	rotation := NewAESRotationService(db)
	plan, err := rotation.DryRun(aesRotationOldSecret, aesRotationNewSecret)
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if plan.SystemConfigs != 1 || plan.PaymentChannelFields != 1 {
		t.Fatalf("unexpected plan: %+v", plan)
	}
	var before model.SystemConfig
	if err := db.Where("config_key = ?", "synthetic.secret").First(&before).Error; err != nil {
		t.Fatal(err)
	}
	if before.ConfigValue != cfgCipher {
		t.Fatal("dry run must not write")
	}

	done, err := rotation.Execute(aesRotationOldSecret, aesRotationNewSecret, plan)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if done.Total() != 2 {
		t.Fatalf("unexpected done: %+v", done)
	}
	var after model.SystemConfig
	if err := db.Where("config_key = ?", "synthetic.secret").First(&after).Error; err != nil {
		t.Fatal(err)
	}
	plain, err := utils.DecryptString(aesRotationNewSecret, after.ConfigValue)
	if err != nil || plain != "synthetic-config-secret" {
		t.Fatalf("rotated config decrypt: %q %v", plain, err)
	}
	if _, err := utils.DecryptString(aesRotationOldSecret, after.ConfigValue); err == nil {
		t.Fatal("old key must no longer decrypt rotated value")
	}
	var channel model.MerchantPaymentChannel
	if err := db.First(&channel).Error; err != nil {
		t.Fatal(err)
	}
	plain, err = utils.DecryptString(aesRotationNewSecret, channel.APIKeyEncrypted)
	if err != nil || plain != "synthetic-api-key" {
		t.Fatalf("rotated channel decrypt: %q %v", plain, err)
	}
	var audits int64
	if err := db.Model(&model.AuditLog{}).Where("action = ?", "aes_key_rotation_executed").Count(&audits).Error; err != nil {
		t.Fatal(err)
	}
	if audits != 1 {
		t.Fatalf("audit rows = %d", audits)
	}
}

func TestAESRotationRefusesCountChangeAndBadCiphertext(t *testing.T) {
	db := newAESRotationTestDB(t)
	cipher, err := utils.EncryptString(aesRotationOldSecret, "synthetic")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.SystemConfig{ConfigKey: "synthetic.secret", ConfigValue: cipher, IsEncrypted: true}).Error; err != nil {
		t.Fatal(err)
	}
	rotation := NewAESRotationService(db)
	if _, err := rotation.Execute(aesRotationOldSecret, aesRotationNewSecret, AESRotationPlan{}); err == nil {
		t.Fatal("count mismatch must refuse")
	}
	if err := db.Create(&model.SystemConfig{ConfigKey: "synthetic.bad", ConfigValue: "v1:not-base64!!", IsEncrypted: true}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := rotation.DryRun(aesRotationOldSecret, aesRotationNewSecret); err == nil || strings.Contains(err.Error(), "synthetic") {
		t.Fatalf("bad ciphertext must refuse without leaking values: %v", err)
	}
	if _, err := rotation.DryRun(aesRotationOldSecret, aesRotationOldSecret); err == nil {
		t.Fatal("same key must refuse")
	}
}
