package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-web-gin-health/internal/model"
)

var aiRequestKeyPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{8,64}$`)

// aiIdempotencyIdentity reads trusted identity injected by auth middleware.
func aiIdempotencyIdentity(ctx context.Context, merchantID ...uint) (uint, string, error) {
	if ctx == nil {
		return 0, "", errors.New("missing idempotency identity")
	}
	userID, _ := ctx.Value("ai_user_id").(uint)
	key, _ := ctx.Value("ai_idempotency_key").(string)
	key = strings.TrimSpace(key)
	if len(merchantID) > 0 {
		var ctxMerchant uint
		switch v := ctx.Value("ai_merchant_id").(type) {
		case *uint:
			if v != nil {
				ctxMerchant = *v
			}
		case uint:
			ctxMerchant = v
		}
		if ctxMerchant == 0 || ctxMerchant != merchantID[0] {
			return 0, "", errors.New("merchant identity mismatch")
		}
	}
	if userID == 0 {
		return 0, "", errors.New("missing trusted user_id")
	}
	if !aiRequestKeyPattern.MatchString(key) {
		return 0, "", errors.New("invalid Idempotency-Key")
	}
	return userID, key, nil
}

func aiContentHash(scenario string, req AIRequest) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{scenario, req.Model, req.SystemPrompt, req.UserPrompt}, "\x00")))
	return hex.EncodeToString(sum[:])
}

// reserveAIRequest locks the merchant budget row, checks existing key and
// inserts a reserved row in one transaction. Returns existing row when the
// key was already used.
func (s *MerchantService) reserveAIRequest(merchantID, userID uint, scenario, key, hash string, reservedCostCents ...int64) (*model.MerchantAIUsageLog, bool, error) {
	if len(reservedCostCents) == 0 || reservedCostCents[0] <= 0 {
		return nil, false, errors.New("ai reserve cost unavailable")
	}
	reserveCost := reservedCostCents[0]
	return runAIReserveWithRetry(func() (*model.MerchantAIUsageLog, bool, error) {
		var reserved *model.MerchantAIUsageLog
		var existing bool
		err := s.db.Transaction(func(tx *gorm.DB) error {
			var budget model.MerchantAIBudget
			err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("merchant_id = ?", merchantID).First(&budget).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				newBudget := model.MerchantAIBudget{MerchantID: merchantID}
				var global model.MerchantAIBudget
				if err := tx.Where("merchant_id = ?", 0).First(&global).Error; err == nil {
					newBudget.DailyBudgetCents = global.DailyBudgetCents
					newBudget.MonthlyBudgetCents = global.MonthlyBudgetCents
					newBudget.OverLimitAction = global.OverLimitAction
				}
				if err := tx.Create(&newBudget).Error; err != nil {
					return err
				}
				if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("merchant_id = ?", merchantID).First(&budget).Error; err != nil {
					return err
				}
			} else if err != nil {
				return err
			}
			var row model.MerchantAIUsageLog
			err = tx.Where("merchant_id = ? AND user_id = ? AND scenario = ? AND request_key = ?", merchantID, userID, scenario, key).First(&row).Error
			if err == nil {
				reserved, existing = &row, true
				return nil
			}
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			now := time.Now().In(time.Local)
			dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
			monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
			for _, period := range []struct {
				limit int64
				since time.Time
				name  string
			}{{budget.DailyBudgetCents, dayStart, "daily"}, {budget.MonthlyBudgetCents, monthStart, "monthly"}} {
				if period.limit <= 0 {
					continue // explicit 0 = unlimited for this merchant
				}
				var used int64
				if err := tx.Model(&model.MerchantAIUsageLog{}).
					Where("merchant_id = ? AND used_at >= ? AND (status IS NULL OR status IN ('completed','reserved','uncertain'))", merchantID, period.since).
					Select("COALESCE(SUM(estimated_cost_cents),0)").Scan(&used).Error; err != nil {
					return err
				}
				if reserveCost > period.limit-used {
					return errors.New("merchant ai " + period.name + " budget exceeded")
				}
			}
			status := "reserved"
			row = model.MerchantAIUsageLog{MerchantID: merchantID, UserID: &userID, Scenario: scenario, RequestKey: &key, ContentHash: &hash, Status: &status, EstimatedCostCents: reserveCost, UsedAt: time.Now()}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
			reserved = &row
			return nil
		})
		if err != nil {
			return nil, false, err
		}
		return reserved, existing, nil
	})
}

// aiReserveMaxAttempts bounds total reserve attempts (1 initial + retries).
const aiReserveMaxAttempts = 4

// Retry observability counters (also read by MySQL integration tests).
var (
	aiReserveDeadlockRetries  atomic.Int64
	aiReserveLockWaitRetries  atomic.Int64
	aiReserveDuplicateRetries atomic.Int64
)

// aiReserveRetryable reports whether err is a transient reserve conflict:
// MySQL 1213 deadlock / 1205 lock-wait timeout identified by driver error
// code via errors.As (never by message text), plus the pre-existing
// duplicate/unique race (1062 or message, e.g. sqlite in unit tests).
// Budget, parameter and ordinary database errors are not retryable.
func aiReserveRetryable(err error) bool {
	if err == nil {
		return false
	}
	var myErr *mysqlDriver.MySQLError
	if errors.As(err, &myErr) {
		switch myErr.Number {
		case 1213:
			aiReserveDeadlockRetries.Add(1)
			return true
		case 1205:
			aiReserveLockWaitRetries.Add(1)
			return true
		case 1062:
			aiReserveDuplicateRetries.Add(1)
			return true
		default:
			return false
		}
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "duplicate") || strings.Contains(msg, "unique") {
		aiReserveDuplicateRetries.Add(1)
		return true
	}
	return false
}

// aiReserveBackoff is capped exponential backoff between attempts.
func aiReserveBackoff(attempt int) time.Duration {
	d := 10 * time.Millisecond << attempt // 10, 20, 40ms
	if d > 50*time.Millisecond {
		d = 50 * time.Millisecond
	}
	return d
}

var aiReserveSleep = time.Sleep

// runAIReserveWithRetry reruns the whole reserve transaction on transient
// conflicts. Each attempt opens a fresh transaction; the failed attempt's
// transaction has already rolled back (gorm Transaction / deadlock victim).
// Final failure returns the last error explicitly.
func runAIReserveWithRetry(attemptFn func() (*model.MerchantAIUsageLog, bool, error)) (*model.MerchantAIUsageLog, bool, error) {
	var err error
	for attempt := 0; attempt < aiReserveMaxAttempts; attempt++ {
		var row *model.MerchantAIUsageLog
		var existing bool
		row, existing, err = attemptFn()
		if err == nil {
			return row, existing, nil
		}
		if attempt == aiReserveMaxAttempts-1 || !aiReserveRetryable(err) {
			return nil, false, err
		}
		aiReserveSleep(aiReserveBackoff(attempt))
	}
	return nil, false, err
}

func (s *MerchantService) transitionAIRequest(id uint, status, resultText string) error {
	updates := map[string]interface{}{"status": status}
	if resultText != "" {
		updates["result_text"] = resultText
	}
	res := s.db.Model(&model.MerchantAIUsageLog{}).Where("id = ? AND status = ?", id, "reserved").Updates(updates)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return errors.New("ai request state transition rejected")
	}
	return nil
}

// aiModelRateKnown: exact provider/model combinations with known rates
// (Aliyun Bailian public prices checked 2026-12; see estimateAICostCents).
func aiModelRateKnown(provider, model string) bool {
	switch strings.ToLower(strings.TrimSpace(provider)) + "/" + strings.ToLower(strings.TrimSpace(model)) {
	case "qwen/qwen3.8-flash", "qwen/qwen-flash", "qwen/qwen-plus", "qwen/qwen-turbo",
		"deepseek/deepseek-chat", "deepseek/deepseek-reasoner",
		"moonshot/kimi-k2", "kimi/kimi-k2":
		return true
	}
	return false
}
