package service

import (
	"errors"
	"fmt"
	"testing"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"

	"go-web-gin-health/internal/model"
)

func wrappedMySQLError(number uint16) error {
	return fmt.Errorf("reserve tx: %w", &mysqlDriver.MySQLError{Number: number, Message: "synthetic"})
}

func TestAIReserveRetryableErrorCodes(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"wrapped deadlock 1213", wrappedMySQLError(1213), true},
		{"wrapped lock wait 1205", wrappedMySQLError(1205), true},
		{"wrapped duplicate 1062", wrappedMySQLError(1062), true},
		{"ordinary mysql 1146", wrappedMySQLError(1146), false},
		{"ordinary mysql 1045", wrappedMySQLError(1045), false},
		{"deadlock text without code", errors.New("Deadlock found when trying to get lock"), false},
		{"budget exceeded", errors.New("merchant ai daily budget exceeded"), false},
		{"parameter error", errors.New("ai reserve cost unavailable"), false},
		{"duplicate text retained", errors.New("UNIQUE constraint failed"), true},
		{"nil", nil, false},
	}
	for _, tc := range cases {
		if got := aiReserveRetryable(tc.err); got != tc.want {
			t.Errorf("%s: retryable=%v want %v", tc.name, got, tc.want)
		}
	}
}

func withNoReserveSleep(t *testing.T) *[]time.Duration {
	t.Helper()
	var sleeps []time.Duration
	old := aiReserveSleep
	aiReserveSleep = func(d time.Duration) { sleeps = append(sleeps, d) }
	t.Cleanup(func() { aiReserveSleep = old })
	return &sleeps
}

func TestRunAIReserveWithRetrySucceedsAfterDeadlocks(t *testing.T) {
	sleeps := withNoReserveSleep(t)
	attempts := 0
	row, existing, err := runAIReserveWithRetry(func() (*model.MerchantAIUsageLog, bool, error) {
		attempts++
		if attempts < 3 {
			return nil, false, wrappedMySQLError(1213)
		}
		r := &model.MerchantAIUsageLog{}
		r.ID = 9
		return r, true, nil
	})
	if err != nil || row == nil || row.ID != 9 || !existing {
		t.Fatalf("row=%v existing=%v err=%v", row, existing, err)
	}
	if attempts != 3 {
		t.Fatalf("attempts=%d want 3", attempts)
	}
	if len(*sleeps) != 2 || (*sleeps)[0] != 10*time.Millisecond || (*sleeps)[1] != 20*time.Millisecond {
		t.Fatalf("backoff=%v want [10ms 20ms]", *sleeps)
	}
}

func TestRunAIReserveWithRetryNoRetryOrdinaryAndBudget(t *testing.T) {
	withNoReserveSleep(t)
	for _, tc := range []error{wrappedMySQLError(1146), errors.New("merchant ai monthly budget exceeded")} {
		attempts := 0
		_, _, err := runAIReserveWithRetry(func() (*model.MerchantAIUsageLog, bool, error) {
			attempts++
			return nil, false, tc
		})
		if attempts != 1 {
			t.Fatalf("err=%v attempts=%d want 1 (no retry)", tc, attempts)
		}
		if !errors.Is(err, tc) && err.Error() != tc.Error() {
			t.Fatalf("returned err=%v want original %v", err, tc)
		}
	}
}

func TestRunAIReserveWithRetryMaxAttemptsExplicitFailure(t *testing.T) {
	sleeps := withNoReserveSleep(t)
	attempts := 0
	_, _, err := runAIReserveWithRetry(func() (*model.MerchantAIUsageLog, bool, error) {
		attempts++
		return nil, false, wrappedMySQLError(1205)
	})
	if attempts != aiReserveMaxAttempts {
		t.Fatalf("attempts=%d want %d", attempts, aiReserveMaxAttempts)
	}
	var myErr *mysqlDriver.MySQLError
	if !errors.As(err, &myErr) || myErr.Number != 1205 {
		t.Fatalf("final err=%v want explicit MySQL 1205", err)
	}
	if len(*sleeps) != aiReserveMaxAttempts-1 {
		t.Fatalf("sleeps=%v want %d capped backoffs", *sleeps, aiReserveMaxAttempts-1)
	}
	for _, d := range *sleeps {
		if d > 50*time.Millisecond {
			t.Fatalf("backoff %v exceeds cap", d)
		}
	}
}
