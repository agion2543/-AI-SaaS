package bootstrap

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestSafeGORMConfigSuppressesRoutineSQLAndParameterizesErrors(t *testing.T) {
	var out bytes.Buffer
	logger := safeGORMConfig(&out).Logger
	logger.Trace(context.Background(), time.Now(), func() (string, int64) {
		return "SELECT * FROM users WHERE phone = ?", 1
	}, nil)
	if out.Len() != 0 {
		t.Fatalf("routine SQL must not be logged, got %q", out.String())
	}

	logger.Trace(context.Background(), time.Now(), func() (string, int64) {
		return "SELECT * FROM users WHERE phone = ?", 0
	}, errors.New("synthetic database failure"))
	if !strings.Contains(out.String(), "phone = ?") {
		t.Fatalf("error SQL should remain parameterized, got %q", out.String())
	}
	if strings.Contains(out.String(), "13800138000") {
		t.Fatal("phone number leaked into database log")
	}
}
