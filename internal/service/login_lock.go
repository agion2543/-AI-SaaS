package service

import (
	"errors"
	"fmt"
	"math"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/utils"
)

const (
	maxPasswordLoginFailures   = 5
	passwordLoginFailureWindow = 15 * time.Minute
	passwordLoginLockDuration  = 15 * time.Minute
)

// LoginLockedError is returned when an account-level password lock is active.
// Controllers translate it to HTTP 429 with Retry-After instead of the generic
// credential failure response.
type LoginLockedError struct {
	RetryAfter time.Duration
}

func (e *LoginLockedError) Error() string {
	minutes := int(math.Ceil(e.RetryAfter.Minutes()))
	if minutes < 1 {
		minutes = 1
	}
	return fmt.Sprintf("密码错误次数过多，账号已暂时锁定，请 %d 分钟后再试", minutes)
}

type loginLockState struct {
	attempts    int
	lastFailed  *time.Time
	lockedUntil *time.Time
}

func (s *loginLockState) normalize(now time.Time) {
	if s.lockedUntil != nil && !s.lockedUntil.After(now) {
		s.attempts = 0
		s.lastFailed = nil
		s.lockedUntil = nil
	}
}

func (s loginLockState) lockedError(now time.Time) error {
	if s.lockedUntil != nil && s.lockedUntil.After(now) {
		return &LoginLockedError{RetryAfter: s.lockedUntil.Sub(now)}
	}
	return nil
}

func (s *loginLockState) recordFailure(now time.Time) bool {
	s.normalize(now)
	if s.lastFailed == nil || !s.lastFailed.After(now.Add(-passwordLoginFailureWindow)) {
		s.attempts = 0
	}
	s.attempts++
	failedAt := now
	s.lastFailed = &failedAt
	if s.attempts >= maxPasswordLoginFailures {
		lockedUntil := now.Add(passwordLoginLockDuration)
		s.lockedUntil = &lockedUntil
		return true
	}
	return false
}

func (s *loginLockState) reset() {
	s.attempts = 0
	s.lastFailed = nil
	s.lockedUntil = nil
}

func loginLockColumns(state loginLockState) map[string]interface{} {
	return map[string]interface{}{
		"failed_login_attempts": state.attempts,
		"last_failed_login_at":  state.lastFailed,
		"login_locked_until":    state.lockedUntil,
	}
}

func clearUserLoginLock(user *model.User) {
	if user == nil {
		return
	}
	user.FailedLoginAttempts = 0
	user.LastFailedLoginAt = nil
	user.LoginLockedUntil = nil
}

func clearAdminLoginLock(admin *model.AdminUser) {
	if admin == nil {
		return
	}
	admin.FailedLoginAttempts = 0
	admin.LastFailedLoginAt = nil
	admin.LoginLockedUntil = nil
}

func resetUserLoginLock(db *gorm.DB, userID uint) error {
	if db == nil || userID == 0 {
		return errors.New("login lock database is unavailable")
	}
	return db.Model(&model.User{}).Where("id = ?", userID).UpdateColumns(loginLockColumns(loginLockState{})).Error
}

// authenticateUserPassword verifies a user/merchant password under the
// account row lock. Holding the row lock across bcrypt verification and the
// counter update prevents parallel guesses from racing past the threshold.
// Only the lock-triggering failure writes an audit row, so repeated attempts
// while already locked cannot flood the audit table.
func authenticateUserPassword(db *gorm.DB, userID uint, password, auditAction string, merchantID *uint) (*model.User, error) {
	if db == nil || userID == 0 {
		return nil, errors.New("账号或密码错误")
	}
	var authenticated *model.User
	var resultErr error
	err := db.Transaction(func(tx *gorm.DB) error {
		var user model.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, userID).Error; err != nil {
			resultErr = errors.New("账号或密码错误")
			return nil
		}
		if user.Status != "active" {
			resultErr = errors.New("账号已被禁用")
			return nil
		}
		now := time.Now()
		state := loginLockState{attempts: user.FailedLoginAttempts, lastFailed: user.LastFailedLoginAt, lockedUntil: user.LoginLockedUntil}
		state.normalize(now)
		if err := state.lockedError(now); err != nil {
			resultErr = err
			return nil
		}
		if !utils.CheckPassword(user.PasswordHash, password) {
			locked := state.recordFailure(now)
			if err := tx.Model(&model.User{}).Where("id = ?", user.ID).UpdateColumns(loginLockColumns(state)).Error; err != nil {
				return err
			}
			if locked {
				if err := AppendAuditTx(tx, AuditEvent{
					Actor: AuditActor{Type: "system"},
					Input: AuditRecordInput{Action: auditAction, TargetType: "user", TargetID: user.ID, MerchantID: merchantID},
				}); err != nil {
					return err
				}
				resultErr = &LoginLockedError{RetryAfter: passwordLoginLockDuration}
			} else {
				resultErr = errors.New("账号或密码错误")
			}
			return nil
		}
		if user.FailedLoginAttempts != 0 || user.LastFailedLoginAt != nil || user.LoginLockedUntil != nil {
			state.reset()
			if err := tx.Model(&model.User{}).Where("id = ?", user.ID).UpdateColumns(loginLockColumns(state)).Error; err != nil {
				return err
			}
			clearUserLoginLock(&user)
		}
		authenticated = &user
		return nil
	})
	if err != nil {
		return nil, err
	}
	if resultErr != nil {
		return nil, resultErr
	}
	return authenticated, nil
}

func authenticateAdminPassword(db *gorm.DB, adminID uint, password string) (*model.AdminUser, error) {
	if db == nil || adminID == 0 {
		return nil, errors.New("账号或密码错误")
	}
	var authenticated *model.AdminUser
	var resultErr error
	err := db.Transaction(func(tx *gorm.DB) error {
		var admin model.AdminUser
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Preload("Role").First(&admin, adminID).Error; err != nil {
			resultErr = errors.New("账号或密码错误")
			return nil
		}
		if admin.Status != "active" {
			resultErr = errors.New("账号已被禁用")
			return nil
		}
		now := time.Now()
		state := loginLockState{attempts: admin.FailedLoginAttempts, lastFailed: admin.LastFailedLoginAt, lockedUntil: admin.LoginLockedUntil}
		state.normalize(now)
		if err := state.lockedError(now); err != nil {
			resultErr = err
			return nil
		}
		if !utils.CheckPassword(admin.PasswordHash, password) {
			locked := state.recordFailure(now)
			if err := tx.Model(&model.AdminUser{}).Where("id = ?", admin.ID).UpdateColumns(loginLockColumns(state)).Error; err != nil {
				return err
			}
			if locked {
				if err := AppendAuditTx(tx, AuditEvent{
					Actor: AuditActor{Type: "system"},
					Input: AuditRecordInput{Action: "admin_login_locked", TargetType: "admin_user", TargetID: admin.ID},
				}); err != nil {
					return err
				}
				resultErr = &LoginLockedError{RetryAfter: passwordLoginLockDuration}
			} else {
				resultErr = errors.New("账号或密码错误")
			}
			return nil
		}
		if admin.FailedLoginAttempts != 0 || admin.LastFailedLoginAt != nil || admin.LoginLockedUntil != nil {
			state.reset()
			if err := tx.Model(&model.AdminUser{}).Where("id = ?", admin.ID).UpdateColumns(loginLockColumns(state)).Error; err != nil {
				return err
			}
			clearAdminLoginLock(&admin)
		}
		authenticated = &admin
		return nil
	})
	if err != nil {
		return nil, err
	}
	if resultErr != nil {
		return nil, resultErr
	}
	return authenticated, nil
}
