package service

// B-1: real Go + MySQL 8 application-layer idempotency test skeleton.
//
// These tests call the production reserveAIRequest() against a real MySQL 8
// server (CI service or a disposable local instance). They are gated by the
// dedicated AI_IDEMPOTENCY_MYSQL_IT_DSN environment variable: when it is not
// set the tests Skip, so Offline regression is unaffected. Ambient
// MYSQL_DSN/MYSQL_PWD are deliberately ignored.
//
// Safety: the DSN host must be an explicitly allowed local/CI MySQL service
// (127.0.0.1, localhost, ::1, the CI service name "mysql", or a unix socket
// under /tmp). The full DSN and password are never printed. Each test creates
// its own randomly named database, applies the real v29 migration chain via
// schema.ApplyLatest, and drops the database afterwards.
//
// DSN parameters are forced to match production (internal/config default:
// charset=utf8mb4&parseTime=True&loc=Local). In particular clientFoundRows
// is NOT set, matching production RowsAffected semantics (preflight risk R5).

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/schema"
)

const aiIdempotencyMySQLITEnv = "AI_IDEMPOTENCY_MYSQL_IT_DSN"

// concurrentAIStub is a concurrency-safe AIProvider stub for B-2/B-3 full-chain
// tests: atomic call counting plus an optional channel gate that blocks
// Generate until released. It never calls a real model API. The legacy
// fakeAIProvider is left untouched.
type concurrentAIStub struct {
	calls   atomic.Int64
	entered chan struct{} // optional: signaled (non-blocking) on each entry
	gate    chan struct{} // optional: Generate blocks until gate is closed
	result  *AIResult
	err     error
}

func (s *concurrentAIStub) Name() string { return "concurrent-stub" }

func (s *concurrentAIStub) Generate(ctx context.Context, _ AIRequest) (*AIResult, error) {
	s.calls.Add(1)
	if s.entered != nil {
		select {
		case s.entered <- struct{}{}:
		default:
		}
	}
	if s.gate != nil {
		select {
		case <-s.gate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return s.result, s.err
}

func (s *concurrentAIStub) callCount() int64 { return s.calls.Load() }

// TestConcurrentAIStubGate verifies the stub itself deterministically (no
// MySQL needed): calls are counted atomically and the gate blocks/releases.
func TestConcurrentAIStubGate(t *testing.T) {
	stub := &concurrentAIStub{
		entered: make(chan struct{}, 4),
		gate:    make(chan struct{}),
		result:  &AIResult{Provider: "qwen", Model: "qwen3.8-flash", Content: "ok"},
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := stub.Generate(context.Background(), AIRequest{}); err != nil {
				t.Errorf("stub Generate: %v", err)
			}
		}()
	}
	for i := 0; i < 4; i++ {
		select {
		case <-stub.entered:
		case <-time.After(10 * time.Second):
			t.Fatal("stub entries did not arrive")
		}
	}
	if got := stub.callCount(); got != 4 {
		t.Fatalf("stub calls=%d, want 4", got)
	}
	close(stub.gate)
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("stub gate release did not unblock Generate")
	}
}

// openAIIdempotencyMySQLIT validates the dedicated DSN and returns a control
// connection (no database selected) plus the parsed base config. It Skips
// when the env var is unset and refuses unknown hosts. The DSN/password are
// never included in messages.
func openAIIdempotencyMySQLIT(t *testing.T) (*sql.DB, *mysqlDriver.Config) {
	t.Helper()
	raw := strings.TrimSpace(os.Getenv(aiIdempotencyMySQLITEnv))
	if raw == "" {
		t.Skipf("set %s to a disposable local/CI MySQL 8 DSN to run", aiIdempotencyMySQLITEnv)
	}
	cfg, err := mysqlDriver.ParseDSN(raw)
	if err != nil {
		t.Fatalf("parse %s: invalid DSN", aiIdempotencyMySQLITEnv)
	}
	switch cfg.Net {
	case "tcp", "":
		host, _, splitErr := net.SplitHostPort(cfg.Addr)
		if splitErr != nil {
			host = cfg.Addr
		}
		switch strings.ToLower(host) {
		case "127.0.0.1", "localhost", "::1", "mysql":
		default:
			t.Fatalf("refusing %s: host %q is not an allowed local/CI MySQL service", aiIdempotencyMySQLITEnv, host)
		}
	case "unix":
		if !strings.HasPrefix(filepath.Clean(cfg.Addr), "/tmp/") {
			t.Fatalf("refusing %s: unix socket must be under /tmp", aiIdempotencyMySQLITEnv)
		}
	default:
		t.Fatalf("refusing %s: unsupported network %q", aiIdempotencyMySQLITEnv, cfg.Net)
	}
	// Force production-matching parameters (see file header / risk R5).
	cfg.ParseTime = true
	cfg.Loc = time.Local
	cfg.ClientFoundRows = false
	if cfg.Params == nil {
		cfg.Params = map[string]string{}
	}
	cfg.Params["charset"] = "utf8mb4"
	delete(cfg.Params, "clientFoundRows")

	controlConfig := cfg.Clone()
	controlConfig.DBName = ""
	control, err := sql.Open("mysql", controlConfig.FormatDSN())
	if err != nil {
		t.Fatalf("open control connection: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := control.PingContext(ctx); err != nil {
		_ = control.Close()
		t.Fatalf("connect to MySQL test server: %v", err)
	}
	t.Cleanup(func() { _ = control.Close() })
	return control, cfg
}

// createAIIdempotencyITDatabase creates an isolated randomly named database,
// applies the real migration chain (schema.ApplyLatest, through v29), and
// registers cleanup that drops it. Create/migrate/cleanup failures are
// reported, never swallowed.
func createAIIdempotencyITDatabase(t *testing.T, control *sql.DB, base *mysqlDriver.Config) (*sql.DB, string) {
	t.Helper()
	var suffix [6]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		t.Fatalf("random suffix: %v", err)
	}
	databaseName := fmt.Sprintf("ai_idempotency_it_%d_%s", time.Now().UnixNano(), hex.EncodeToString(suffix[:]))
	if _, err := control.Exec("CREATE DATABASE `" + databaseName + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"); err != nil {
		t.Fatalf("create isolated test database: %v", err)
	}
	t.Cleanup(func() {
		if _, err := control.Exec("DROP DATABASE `" + databaseName + "`"); err != nil {
			t.Errorf("cleanup: drop isolated test database %s: %v", databaseName, err)
		}
	})
	cfg := base.Clone()
	cfg.DBName = databaseName
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatalf("open isolated test database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	result, err := schema.ApplyLatest(context.Background(), db)
	if err != nil {
		t.Fatalf("ApplyLatest (real migration chain through v29): %v", err)
	}
	t.Logf("isolated database %s created, ApplyLatest result=%q", databaseName, result)
	return db, databaseName
}

// TestMySQLAIIdempotencyA2SameKeyConcurrentReserve is B-1 scenario A2: many
// goroutines concurrently call the production reserveAIRequest() with the
// same merchant/user/scenario/request_key/content_hash. Exactly one must win
// (existing=false), the rest must observe the same existing row, and the
// database must hold exactly one reserved record with one budget occupation.
func TestMySQLAIIdempotencyA2SameKeyConcurrentReserve(t *testing.T) {
	control, baseConfig := openAIIdempotencyMySQLIT(t)
	rawDB, _ := createAIIdempotencyITDatabase(t, control, baseConfig)

	var version, isolation string
	if err := rawDB.QueryRow(`SELECT VERSION(), @@transaction_isolation`).Scan(&version, &isolation); err != nil {
		t.Fatalf("read MySQL version/isolation: %v", err)
	}

	const (
		concurrency     = 16
		rounds          = 3
		reserveCost     = int64(7)
		budgetLimit     = int64(100000)
		scenario        = "ops_content_script"
		contentHash     = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		poolMaxOpen     = concurrency + 4 // concurrent requests + management/assertion connections
		poolMaxIdle     = concurrency + 4
		roundTimeoutSec = 60
	)
	t.Logf("MySQL version=%s isolation=%s pool MaxOpenConns=%d MaxIdleConns=%d concurrency=%d rounds=%d",
		version, isolation, poolMaxOpen, poolMaxIdle, concurrency, rounds)

	cfg := baseConfig.Clone()
	// Recover the isolated database name from the raw connection.
	if err := rawDB.QueryRow(`SELECT DATABASE()`).Scan(&cfg.DBName); err != nil {
		t.Fatalf("read isolated database name: %v", err)
	}
	gdb, err := gorm.Open(mysql.Open(cfg.FormatDSN()), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatalf("open GORM on isolated database: %v", err)
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		t.Fatalf("GORM sql.DB: %v", err)
	}
	// Explicit pool sizing so concurrency is not artificially serialized by
	// the connection pool; each goroutine's transaction gets its own conn.
	sqlDB.SetMaxOpenConns(poolMaxOpen)
	sqlDB.SetMaxIdleConns(poolMaxIdle)
	t.Cleanup(func() { _ = sqlDB.Close() })

	svc := &MerchantService{db: gdb}

	for round := 0; round < rounds; round++ {
		merchantID := uint(9100 + round)
		userID := uint(9200 + round)
		requestKey := fmt.Sprintf("a2-same-key-round-%d", round)
		// merchant_ai_usage_logs has an FK to merchants(id) in the real
		// schema, so seed the merchant row first (test data only).
		if err := gdb.Exec(`INSERT INTO merchants (id, name, created_at, updated_at) VALUES (?, ?, NOW(), NOW())`,
			merchantID, fmt.Sprintf("b1-it-merchant-%d", round)).Error; err != nil {
			t.Fatalf("round %d: seed merchant row: %v", round, err)
		}
		// Pre-seed the budget row: A2 tests same-key reservation, not the
		// first-creation race (that is A3 in B-2).
		if err := gdb.Create(&model.MerchantAIBudget{
			MerchantID:         merchantID,
			DailyBudgetCents:   budgetLimit,
			MonthlyBudgetCents: budgetLimit,
			OverLimitAction:    "stop",
		}).Error; err != nil {
			t.Fatalf("round %d: seed budget row: %v", round, err)
		}

		type outcome struct {
			id       uint
			existing bool
			err      error
		}
		outcomes := make([]outcome, concurrency)
		var started sync.WaitGroup // goroutines launched and parked at the barrier
		var entered atomic.Int64   // goroutines that reached the production call
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := 0; i < concurrency; i++ {
			wg.Add(1)
			started.Add(1)
			go func(i int) {
				defer wg.Done()
				started.Done()
				<-start // deterministic starting barrier (broadcast)
				entered.Add(1)
				row, existing, err := svc.reserveAIRequest(merchantID, userID, scenario, requestKey, contentHash, reserveCost)
				oc := outcome{existing: existing, err: err}
				if row != nil {
					oc.id = row.ID
				}
				outcomes[i] = oc
			}(i)
		}
		started.Wait() // all goroutines launched; this does not prove they entered reserveAIRequest
		close(start)
		done := make(chan struct{})
		go func() { wg.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(roundTimeoutSec * time.Second):
			t.Fatalf("round %d: concurrent reserve did not finish within %ds (possible deadlock/lock wait)", round, roundTimeoutSec)
		}
		if got := entered.Load(); got != concurrency {
			t.Fatalf("round %d: entered production call=%d, want %d", round, got, concurrency)
		}

		winners := 0
		var winnerID uint
		for i, oc := range outcomes {
			if oc.err != nil {
				t.Fatalf("round %d goroutine %d: reserveAIRequest error: %v", round, i, oc.err)
			}
			if oc.id == 0 {
				t.Fatalf("round %d goroutine %d: returned row ID is 0", round, i)
			}
			if !oc.existing {
				winners++
				winnerID = oc.id
			}
		}
		if winners != 1 {
			t.Fatalf("round %d: existing=false count=%d, want exactly 1", round, winners)
		}
		for i, oc := range outcomes {
			if oc.id != winnerID {
				t.Fatalf("round %d goroutine %d: row ID=%d, want winner ID=%d", round, i, oc.id, winnerID)
			}
		}

		var rowCount int64
		if err := gdb.Model(&model.MerchantAIUsageLog{}).
			Where("merchant_id = ? AND user_id = ? AND scenario = ? AND request_key = ?", merchantID, userID, scenario, requestKey).
			Count(&rowCount).Error; err != nil {
			t.Fatalf("round %d: count idempotency rows: %v", round, err)
		}
		if rowCount != 1 {
			t.Fatalf("round %d: idempotency rows=%d, want exactly 1", round, rowCount)
		}
		var stored model.MerchantAIUsageLog
		if err := gdb.First(&stored, winnerID).Error; err != nil {
			t.Fatalf("round %d: load stored row: %v", round, err)
		}
		if stored.Status == nil || *stored.Status != "reserved" {
			t.Fatalf("round %d: stored status=%v, want reserved", round, stored.Status)
		}
		if stored.EstimatedCostCents != reserveCost {
			t.Fatalf("round %d: stored estimated_cost_cents=%d, want %d", round, stored.EstimatedCostCents, reserveCost)
		}
		if stored.ContentHash == nil || *stored.ContentHash != contentHash {
			t.Fatalf("round %d: stored content_hash mismatch", round)
		}
		// No duplicate budget occupation: exactly one reserveCost counted.
		var occupied int64
		if err := gdb.Model(&model.MerchantAIUsageLog{}).
			Where("merchant_id = ? AND (status IS NULL OR status IN ('completed','reserved','uncertain'))", merchantID).
			Select("COALESCE(SUM(estimated_cost_cents),0)").Scan(&occupied).Error; err != nil {
			t.Fatalf("round %d: sum occupation: %v", round, err)
		}
		if occupied != reserveCost {
			t.Fatalf("round %d: budget occupation=%d, want exactly one reservation %d", round, occupied, reserveCost)
		}
		var budgetRows int64
		if err := gdb.Model(&model.MerchantAIBudget{}).Where("merchant_id = ?", merchantID).Count(&budgetRows).Error; err != nil {
			t.Fatalf("round %d: count budget rows: %v", round, err)
		}
		if budgetRows != 1 {
			t.Fatalf("round %d: budget rows=%d, want 1", round, budgetRows)
		}
		t.Logf("round %d: concurrency=%d winners=1 existing=%d rowID=%d rows=1 occupation=%d PASS",
			round, concurrency, concurrency-1, winnerID, occupied)
	}
}
