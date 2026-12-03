package service

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"go-web-gin-health/internal/config"
	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/utils"
)

func newLoginLockTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s?mode=memory&cache=shared", uuid.NewString())), &gorm.Config{})
	if err != nil {
		t.Fatalf("open SQLite test database: %v", err)
	}
	if err := db.AutoMigrate(&model.Merchant{}, &model.User{}, &model.AdminRole{}, &model.AdminUser{}, &model.AuditLog{}); err != nil {
		t.Fatalf("migrate login lock test schema: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	return db
}

func TestMerchantPasswordLoginLocksAfterFiveFailuresAndAudits(t *testing.T) {
	db := newLoginLockTestDB(t)
	hash, err := utils.HashPassword("correct-password")
	if err != nil {
		t.Fatal(err)
	}
	merchant := &model.Merchant{Name: "锁定测试商家", Status: "active"}
	if err := db.Create(merchant).Error; err != nil {
		t.Fatal(err)
	}
	user := &model.User{
		UUID: uuid.NewString(), Email: "lock-merchant@pending.local", Phone: "13800000101",
		MerchantID: &merchant.ID, Role: "merchant_admin", PasswordHash: hash,
		DisplayName: "锁定测试商家", Status: "active",
	}
	if err := db.Create(user).Error; err != nil {
		t.Fatal(err)
	}
	service := NewMerchantService(&config.Config{JWTSecret: strings.Repeat("k", 32)}, db)

	for i := 1; i < maxPasswordLoginFailures; i++ {
		_, _, _, err := service.Login(dto.MerchantLoginRequest{Phone: user.Phone, Password: "wrong-password"})
		if err == nil || err.Error() != "账号或密码错误" {
			t.Fatalf("failure %d err=%v, want generic credential error", i, err)
		}
	}
	_, _, _, err = service.Login(dto.MerchantLoginRequest{Phone: user.Phone, Password: "wrong-password"})
	var locked *LoginLockedError
	if !errors.As(err, &locked) {
		t.Fatalf("fifth failure err=%v, want LoginLockedError", err)
	}
	if locked.RetryAfter <= 14*time.Minute || locked.RetryAfter > passwordLoginLockDuration {
		t.Fatalf("retry after=%v, want about %v", locked.RetryAfter, passwordLoginLockDuration)
	}
	// Even the correct password is refused while the lock is active, and
	// repeated locked attempts do not write more audit rows.
	_, _, _, err = service.Login(dto.MerchantLoginRequest{Phone: user.Phone, Password: "correct-password"})
	if !errors.As(err, &locked) {
		t.Fatalf("correct password while locked err=%v, want LoginLockedError", err)
	}
	var saved model.User
	if err := db.First(&saved, user.ID).Error; err != nil {
		t.Fatal(err)
	}
	if saved.FailedLoginAttempts != maxPasswordLoginFailures || saved.LoginLockedUntil == nil || !saved.LoginLockedUntil.After(time.Now()) {
		t.Fatalf("saved lock state attempts=%d until=%v", saved.FailedLoginAttempts, saved.LoginLockedUntil)
	}
	var auditCount int64
	if err := db.Model(&model.AuditLog{}).Where("action = ? AND target_id = ? AND merchant_id = ?", "merchant_login_locked", user.ID, merchant.ID).Count(&auditCount).Error; err != nil {
		t.Fatal(err)
	}
	if auditCount != 1 {
		t.Fatalf("merchant lock audit rows=%d, want 1", auditCount)
	}

	// Once the lock expires, a correct password succeeds and clears state.
	expired := time.Now().Add(-time.Minute)
	if err := db.Model(&model.User{}).Where("id = ?", user.ID).Update("login_locked_until", expired).Error; err != nil {
		t.Fatal(err)
	}
	if _, _, token, err := service.Login(dto.MerchantLoginRequest{Phone: user.Phone, Password: "correct-password"}); err != nil || token == "" {
		t.Fatalf("login after lock expiry token=%q err=%v", token, err)
	}
	saved = model.User{}
	if err := db.First(&saved, user.ID).Error; err != nil {
		t.Fatal(err)
	}
	if saved.FailedLoginAttempts != 0 || saved.LastFailedLoginAt != nil || saved.LoginLockedUntil != nil {
		t.Fatalf("lock state not cleared after success: %+v", saved)
	}
}

func TestAdminPasswordLoginLocksAndSuccessClearsFailures(t *testing.T) {
	db := newLoginLockTestDB(t)
	hash, err := utils.HashPassword("admin-correct-password")
	if err != nil {
		t.Fatal(err)
	}
	role := &model.AdminRole{Name: "Super Admin", Code: "super_admin", Permissions: "system_admin"}
	if err := db.Create(role).Error; err != nil {
		t.Fatal(err)
	}
	admin := &model.AdminUser{Username: "lock-admin", PasswordHash: hash, DisplayName: "锁定超管", Status: "active", RoleID: role.ID}
	if err := db.Create(admin).Error; err != nil {
		t.Fatal(err)
	}
	service := NewAuthService(&config.Config{JWTSecret: strings.Repeat("k", 32)}, db)

	// A success before the threshold clears the consecutive-failure count.
	for i := 0; i < maxPasswordLoginFailures-1; i++ {
		if _, _, err := service.AdminLogin(dto.AdminLoginRequest{Username: admin.Username, Password: "wrong-password"}); err == nil {
			t.Fatal("wrong admin password unexpectedly succeeded")
		}
	}
	if _, token, err := service.AdminLogin(dto.AdminLoginRequest{Username: admin.Username, Password: "admin-correct-password"}); err != nil || token == "" {
		t.Fatalf("admin login before lock token=%q err=%v", token, err)
	}
	var saved model.AdminUser
	if err := db.First(&saved, admin.ID).Error; err != nil {
		t.Fatal(err)
	}
	if saved.FailedLoginAttempts != 0 || saved.LoginLockedUntil != nil {
		t.Fatalf("admin failures not cleared: attempts=%d until=%v", saved.FailedLoginAttempts, saved.LoginLockedUntil)
	}

	for i := 0; i < maxPasswordLoginFailures; i++ {
		_, _, err = service.AdminLogin(dto.AdminLoginRequest{Username: admin.Username, Password: "wrong-password"})
	}
	var locked *LoginLockedError
	if !errors.As(err, &locked) {
		t.Fatalf("admin fifth failure err=%v, want LoginLockedError", err)
	}
	var auditCount int64
	if err := db.Model(&model.AuditLog{}).Where("action = ? AND target_type = ? AND target_id = ?", "admin_login_locked", "admin_user", admin.ID).Count(&auditCount).Error; err != nil {
		t.Fatal(err)
	}
	if auditCount != 1 {
		t.Fatalf("admin lock audit rows=%d, want 1", auditCount)
	}
}

func TestLoginLockFailureWindowResetsStaleAttempts(t *testing.T) {
	now := time.Date(2026, 12, 3, 23, 0, 0, 0, time.Local)
	stale := now.Add(-passwordLoginFailureWindow - time.Second)
	state := loginLockState{attempts: maxPasswordLoginFailures - 1, lastFailed: &stale}
	if locked := state.recordFailure(now); locked {
		t.Fatal("stale failures should not trigger a lock")
	}
	if state.attempts != 1 {
		t.Fatalf("attempts=%d, want reset to 1", state.attempts)
	}
}
