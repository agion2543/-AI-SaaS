package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/repository"
	"gorm.io/gorm"
)

const (
	otpLifetime          = 10 * time.Minute
	otpSendCooldown      = time.Minute
	otpSendWindow        = time.Hour
	otpMaxSendsPerWindow = 5
	otpMaxFailedAttempts = 5
	minimumOTPKeyLength  = 32
	legacyOTPRedacted    = "REDACTED"
	// hostedOTPMarker is hashed (bound to phone+scene) into CodeHash for
	// provider-hosted codes: the plaintext lives only with the provider,
	// the local row binds scene/user/expiry/attempts and rate limits.
	hostedOTPMarker = "pnvs-hosted-v1"
)

var (
	errSMSProviderNotConfigured = errors.New("短信服务尚未配置，暂不可发送验证码")
	errSMSSendRateLimited       = errors.New("验证码发送过于频繁，请稍后再试")
	errSMSInvalidCode           = errors.New("验证码错误或已过期")
	errOTPHashKeyTooShort       = errors.New("JWT_SECRET must contain at least 32 bytes for safe verification code storage")
)

func generateMockSMSCode(allowMock bool) (string, error) {
	if !allowMock {
		return "", errSMSProviderNotConfigured
	}
	return devFixedSMSCode, nil
}

// hashSMSCode binds the digest to its phone and purpose so a code cannot be
// replayed against another account or verification flow.
func hashSMSCode(secret, phone, scene, code string) (string, error) {
	if len(secret) < minimumOTPKeyLength {
		return "", errOTPHashKeyTooShort
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte("sms-otp-v1\x00"))
	_, _ = mac.Write([]byte(phone))
	_, _ = mac.Write([]byte{'\x00'})
	_, _ = mac.Write([]byte(scene))
	_, _ = mac.Write([]byte{'\x00'})
	_, _ = mac.Write([]byte(strings.TrimSpace(code)))
	return hex.EncodeToString(mac.Sum(nil)), nil
}

func issueSMSVerificationCode(db *gorm.DB, allowMock bool, secret, phone, scene string, userID *uint) error {
	return issueSMSVerificationCodeWithRuntime(db, smsRuntime{allowMock: allowMock, secret: secret}, phone, scene, userID)
}

// issueSMSVerificationCodeWithRuntime reserves the local record first
// (per-phone 60s cooldown, 5/hour, prior active codes for the phone
// invalidated across scenes) and only then asks the hosted provider to
// send. A provider failure invalidates the reservation and returns an
// explicit error: nothing ever pretends a code was sent. Without a
// provider only the explicit-development fixed code is issued.
func issueSMSVerificationCodeWithRuntime(db *gorm.DB, rt smsRuntime, phone, scene string, userID *uint) error {
	hosted := rt.provider != nil
	code := hostedOTPMarker
	if !hosted {
		var err error
		code, err = generateMockSMSCode(rt.allowMock)
		if err != nil {
			return err
		}
	}
	digest, err := hashSMSCode(rt.secret, phone, scene, code)
	if err != nil {
		return err
	}

	var recordID uint
	err = db.Transaction(func(tx *gorm.DB) error {
		codes := repository.NewVerificationCodeRepository(tx)
		if err := codes.LockPhone(phone); err != nil {
			return err
		}
		now := time.Now()
		hourCount, err := codes.CountIssuedSince(phone, now.Add(-otpSendWindow))
		if err != nil {
			return err
		}
		if hourCount >= otpMaxSendsPerWindow {
			return errSMSSendRateLimited
		}
		minuteCount, err := codes.CountIssuedSince(phone, now.Add(-otpSendCooldown))
		if err != nil {
			return err
		}
		if minuteCount > 0 {
			return errSMSSendRateLimited
		}
		if err := codes.InvalidateActiveForPhone(phone); err != nil {
			return err
		}
		record := &model.VerificationCode{
			Phone:          phone,
			Scene:          scene,
			Code:           legacyOTPRedacted,
			CodeHash:       digest,
			FailedAttempts: 0,
			UserID:         userID,
			ExpiresAt:      now.Add(otpLifetime),
		}
		if err := codes.Create(record); err != nil {
			return err
		}
		recordID = record.ID
		return nil
	})
	if err != nil {
		return err
	}
	if !hosted {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := rt.provider.Send(ctx, phone); err != nil {
		now := time.Now()
		_ = db.Model(&model.VerificationCode{}).
			Where("id = ? AND consumed_at IS NULL", recordID).
			Update("consumed_at", now).Error
		return err
	}
	return nil
}

func consumeSMSVerificationCode(db *gorm.DB, secret, phone, scene, code string, userID *uint) error {
	return consumeSMSVerificationCodeWithRuntime(db, smsRuntime{secret: secret}, phone, scene, code, userID)
}

func consumeSMSVerificationCodeWithRuntime(db *gorm.DB, rt smsRuntime, phone, scene, code string, userID *uint) error {
	valid := false
	err := db.Transaction(func(tx *gorm.DB) error {
		var err error
		valid, err = consumeSMSVerificationCodeInTransactionWithRuntime(tx, rt, phone, scene, code, userID)
		return err
	})
	if err != nil {
		return err
	}
	if !valid {
		return errSMSInvalidCode
	}
	return nil
}

func consumeSMSVerificationCodeInTransaction(tx *gorm.DB, secret, phone, scene, code string, userID *uint) (bool, error) {
	return consumeSMSVerificationCodeInTransactionWithRuntime(tx, smsRuntime{secret: secret}, phone, scene, code, userID)
}

// consumeSMSVerificationCodeInTransactionWithRuntime commits failed-attempt
// updates when the caller returns nil for an invalid code; successful
// consumption can share the caller's transaction with the protected account
// change. Hosted records are checked with the provider; the local row still
// enforces scene, user, expiry, single use and the failed-attempt lock.
func consumeSMSVerificationCodeInTransactionWithRuntime(tx *gorm.DB, rt smsRuntime, phone, scene, code string, userID *uint) (bool, error) {
	digest, err := hashSMSCode(rt.secret, phone, scene, code)
	if err != nil {
		return false, err
	}
	hostedDigest, err := hashSMSCode(rt.secret, phone, scene, hostedOTPMarker)
	if err != nil {
		return false, err
	}
	codes := repository.NewVerificationCodeRepository(tx)
	now := time.Now()
	record, err := codes.FindActiveForUpdate(phone, scene, userID, now)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if record.FailedAttempts >= otpMaxFailedAttempts {
		return false, nil
	}

	valid := false
	if subtle.ConstantTimeCompare([]byte(record.CodeHash), []byte(hostedDigest)) == 1 {
		if rt.provider == nil {
			return false, errSMSProviderNotConfigured
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		pass, err := rt.provider.Verify(ctx, phone, code)
		if err != nil {
			return false, err
		}
		valid = pass
	} else {
		valid = subtle.ConstantTimeCompare([]byte(record.CodeHash), []byte(digest)) == 1
	}
	if !valid {
		record.FailedAttempts++
		return false, codes.RecordFailedAttempt(record, now, otpMaxFailedAttempts)
	}

	record.ConsumedAt = &now
	if err := codes.Save(record); err != nil {
		return false, err
	}
	return true, nil
}
