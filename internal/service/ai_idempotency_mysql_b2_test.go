package service

// B-2: core real Go + MySQL 8 application-layer concurrency tests.
// Reuses the B-1 skeleton (ai_idempotency_mysql_test.go): dedicated DSN env
// gate, isolated random database, real schema.ApplyLatest migration chain,
// explicit connection pool, concurrency-safe stub, channel barriers.
// Production code is exercised as-is; no production changes in this batch.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"go-web-gin-health/internal/model"
)

const b2PoolMax = 24 // concurrency 16 + management/assertion connections

func b2Setup(t *testing.T) *gorm.DB {
	t.Helper()
	control, baseConfig := openAIIdempotencyMySQLIT(t)
	rawDB, _ := createAIIdempotencyITDatabase(t, control, baseConfig)
	var version, isolation string
	if err := rawDB.QueryRow(`SELECT VERSION(), @@transaction_isolation`).Scan(&version, &isolation); err != nil {
		t.Fatalf("read MySQL version/isolation: %v", err)
	}
	cfg := baseConfig.Clone()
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
	sqlDB.SetMaxOpenConns(b2PoolMax)
	sqlDB.SetMaxIdleConns(b2PoolMax)
	t.Cleanup(func() { _ = sqlDB.Close() })
	t.Logf("MySQL version=%s isolation=%s pool MaxOpenConns=%d MaxIdleConns=%d", version, isolation, b2PoolMax, b2PoolMax)
	return gdb
}

func b2SeedMerchant(t *testing.T, gdb *gorm.DB, merchantID uint) {
	t.Helper()
	if err := gdb.Exec(`INSERT INTO merchants (id, name, created_at, updated_at) VALUES (?, ?, NOW(), NOW())`,
		merchantID, fmt.Sprintf("b2-it-merchant-%d", merchantID)).Error; err != nil {
		t.Fatalf("seed merchant %d: %v", merchantID, err)
	}
}

func b2SeedBudget(t *testing.T, gdb *gorm.DB, merchantID uint, daily, monthly int64) {
	t.Helper()
	if err := gdb.Create(&model.MerchantAIBudget{
		MerchantID: merchantID, DailyBudgetCents: daily, MonthlyBudgetCents: monthly, OverLimitAction: "stop",
	}).Error; err != nil {
		t.Fatalf("seed budget merchant %d: %v", merchantID, err)
	}
}

func b2Ctx(merchantID, userID uint, key string) context.Context {
	ctx := context.WithValue(context.Background(), "ai_user_id", userID)
	ctx = context.WithValue(ctx, "ai_merchant_id", &merchantID)
	return context.WithValue(ctx, "ai_idempotency_key", key)
}

// b2RunConcurrent launches n goroutines parked at a deterministic barrier,
// releases them together, and waits with a hang-protection timeout only.
func b2RunConcurrent(t *testing.T, n int, fn func(i int)) {
	t.Helper()
	var started sync.WaitGroup
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		started.Add(1)
		go func(i int) {
			defer wg.Done()
			started.Done()
			<-start
			fn(i)
		}(i)
	}
	started.Wait()
	close(start)
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(60 * time.Second):
		t.Fatal("concurrent run did not finish within 60s (possible deadlock/lock wait)")
	}
}

func b2Occupation(t *testing.T, gdb *gorm.DB, merchantID uint) int64 {
	t.Helper()
	var occupied int64
	if err := gdb.Model(&model.MerchantAIUsageLog{}).
		Where("merchant_id = ? AND (status IS NULL OR status IN ('completed','reserved','uncertain'))", merchantID).
		Select("COALESCE(SUM(estimated_cost_cents),0)").Scan(&occupied).Error; err != nil {
		t.Fatalf("sum occupation: %v", err)
	}
	return occupied
}

func b2RowCount(t *testing.T, gdb *gorm.DB, merchantID uint) int64 {
	t.Helper()
	var n int64
	if err := gdb.Model(&model.MerchantAIUsageLog{}).Where("merchant_id = ?", merchantID).Count(&n).Error; err != nil {
		t.Fatalf("count rows: %v", err)
	}
	return n
}

func b2CallCode(err error) string {
	var callErr *AICallError
	if errors.As(err, &callErr) {
		return callErr.Code
	}
	return ""
}

// A1: same-key concurrent full chain through production callAIAndRecord.
// The stub gate holds the winner inside Generate so the other requests
// observe the reserved row (in_progress) or, if they arrive after
// completion, the completed replay. Model must be called exactly once.
func TestMySQLAIIdempotencyB2A1SameKeyConcurrentFullChain(t *testing.T) {
	gdb := b2Setup(t)
	const concurrency, rounds = 16, 3
	for round := 0; round < rounds; round++ {
		merchantID := uint(11100 + round)
		userID := uint(11200 + round)
		key := fmt.Sprintf("b2-a1-key-round-%d", round)
		b2SeedMerchant(t, gdb, merchantID)
		b2SeedBudget(t, gdb, merchantID, 100000, 100000)
		stub := &concurrentAIStub{
			entered: make(chan struct{}, concurrency),
			gate:    make(chan struct{}),
			result: &AIResult{Provider: "qwen", Model: "qwen3.8-flash", Content: "b2-a1-content",
				PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15, EstimatedCostCents: 3},
		}
		svc := NewMerchantService(aiTestConfig(), gdb)
		svc.ai = NewAIServiceWithProvider(stub)

		type outcome struct {
			content string
			code    string
			err     error
		}
		outcomes := make(chan outcome, concurrency)
		var started sync.WaitGroup
		start := make(chan struct{})
		for i := 0; i < concurrency; i++ {
			started.Add(1)
			go func() {
				started.Done()
				<-start
				res, err := svc.callAIAndRecord(b2Ctx(merchantID, userID, key), merchantID,
					"ops_content_script", AIRequest{UserPrompt: "生成文案"})
				oc := outcome{err: err, code: b2CallCode(err)}
				if res != nil {
					oc.content = res.Content
				}
				outcomes <- oc
			}()
		}
		started.Wait()
		close(start)
		// Winner must enter Generate exactly once while gated.
		select {
		case <-stub.entered:
		case <-time.After(30 * time.Second):
			t.Fatalf("round %d: stub never entered", round)
		}
		// Event-driven overlap: collect the non-winner outcomes while the
		// winner is still gated (they should resolve as in_progress). The
		// timeout only bounds waiting; assertions allow completed replays
		// for any request that arrives after release.
		collected := make([]outcome, 0, concurrency)
		deadline := time.After(10 * time.Second)
	collect:
		for len(collected) < concurrency-1 {
			select {
			case oc := <-outcomes:
				collected = append(collected, oc)
			case <-deadline:
				break collect
			}
		}
		overlap := len(collected)
		close(stub.gate)
		for len(collected) < concurrency {
			select {
			case oc := <-outcomes:
				collected = append(collected, oc)
			case <-time.After(30 * time.Second):
				t.Fatalf("round %d: outcomes incomplete %d/%d", round, len(collected), concurrency)
			}
		}

		if got := stub.callCount(); got != 1 {
			t.Fatalf("round %d: stub calls=%d, want exactly 1", round, got)
		}
		successes, inProgress := 0, 0
		for i, oc := range collected {
			if oc.err == nil {
				successes++
				if oc.content != "b2-a1-content" {
					t.Fatalf("round %d outcome %d: content=%q, want consistent result", round, i, oc.content)
				}
				continue
			}
			if oc.code != "idempotency_in_progress" && oc.code != "idempotency_uncertain" {
				t.Fatalf("round %d outcome %d: code=%q err=%v, want in_progress/uncertain", round, i, oc.code, oc.err)
			}
			inProgress++
		}
		if successes < 1 {
			t.Fatalf("round %d: successes=%d, want >=1 (winner plus optional replays)", round, successes)
		}
		if rows := b2RowCount(t, gdb, merchantID); rows != 1 {
			t.Fatalf("round %d: rows=%d, want exactly 1", round, rows)
		}
		var stored model.MerchantAIUsageLog
		if err := gdb.Where("merchant_id = ?", merchantID).First(&stored).Error; err != nil {
			t.Fatalf("round %d: load row: %v", round, err)
		}
		if stored.Status == nil || *stored.Status != "completed" {
			t.Fatalf("round %d: status=%v, want completed", round, stored.Status)
		}
		if stored.ResultText == nil || *stored.ResultText != "b2-a1-content" {
			t.Fatalf("round %d: result_text mismatch", round)
		}
		if occ := b2Occupation(t, gdb, merchantID); occ != stored.EstimatedCostCents || occ <= 0 {
			t.Fatalf("round %d: occupation=%d stored_cost=%d, want single positive occupation", round, occ, stored.EstimatedCostCents)
		}
		// successes includes the winner plus any legal completed replays;
		// content consistency, stub_calls=1, rows=1 asserted above.
		t.Logf("round %d: concurrency=%d overlap_outcomes=%d successes=%d completed_replays=%d in_progress=%d stub_calls=1 rows=1 status=completed cost=%d PASS",
			round, concurrency, overlap, successes, successes-1, inProgress, stored.EstimatedCostCents)
	}
}

// A3: first budget-row creation race. No merchant budget row pre-seeded;
// global default (merchant_id=0) exists. Concurrent same-key reserves must
// end with exactly one budget row (copied from global), one idempotency
// row, one winner. Duplicate/retry behaviour is recorded, not assumed.
func TestMySQLAIIdempotencyB2A3FirstBudgetRowRace(t *testing.T) {
	gdb := b2Setup(t)
	b2SeedBudget(t, gdb, 0, 50000, 60000) // real global default row
	const concurrency, rounds = 16, 10
	const hash = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	svc := &MerchantService{db: gdb}
	for round := 0; round < rounds; round++ {
		merchantID := uint(12100 + round)
		userID := uint(12200 + round)
		key := fmt.Sprintf("b2-a3-key-round-%d", round)
		b2SeedMerchant(t, gdb, merchantID)
		// Deliberately no merchant budget row.

		type outcome struct {
			id       uint
			existing bool
			err      error
		}
		outcomes := make([]outcome, concurrency)
		deadlockBefore := aiReserveDeadlockRetries.Load()
		lockWaitBefore := aiReserveLockWaitRetries.Load()
		duplicateBefore := aiReserveDuplicateRetries.Load()
		b2RunConcurrent(t, concurrency, func(i int) {
			row, existing, err := svc.reserveAIRequest(merchantID, userID, "ops_content_script", key, hash, 7)
			oc := outcome{existing: existing, err: err}
			if row != nil {
				oc.id = row.ID
			}
			outcomes[i] = oc
		})
		winners, errs := 0, 0
		var winnerID uint
		for i, oc := range outcomes {
			if oc.err != nil {
				errs++
				t.Logf("round %d goroutine %d: reserve error (recorded, not assumed): %v", round, i, oc.err)
				continue
			}
			if !oc.existing {
				winners++
				winnerID = oc.id
			}
		}
		if errs > 0 {
			t.Fatalf("round %d: %d reserve errors surfaced to callers; duplicate-retry did not absorb the race", round, errs)
		}
		if winners != 1 {
			t.Fatalf("round %d: winners=%d, want exactly 1", round, winners)
		}
		for i, oc := range outcomes {
			if oc.id != winnerID {
				t.Fatalf("round %d goroutine %d: row ID=%d, want %d", round, i, oc.id, winnerID)
			}
		}
		var budgetRows []model.MerchantAIBudget
		if err := gdb.Where("merchant_id = ?", merchantID).Find(&budgetRows).Error; err != nil {
			t.Fatalf("round %d: load budget rows: %v", round, err)
		}
		if len(budgetRows) != 1 {
			t.Fatalf("round %d: budget rows=%d, want exactly 1", round, len(budgetRows))
		}
		if budgetRows[0].DailyBudgetCents != 50000 || budgetRows[0].MonthlyBudgetCents != 60000 {
			t.Fatalf("round %d: budget copied daily=%d monthly=%d, want global 50000/60000",
				round, budgetRows[0].DailyBudgetCents, budgetRows[0].MonthlyBudgetCents)
		}
		if rows := b2RowCount(t, gdb, merchantID); rows != 1 {
			t.Fatalf("round %d: idempotency rows=%d, want 1", round, rows)
		}
		if occ := b2Occupation(t, gdb, merchantID); occ != 7 {
			t.Fatalf("round %d: occupation=%d, want 7", round, occ)
		}
		t.Logf("round %d: concurrency=%d winners=1 existing=%d budget_rows=1 daily=50000 monthly=60000 rows=1 occupation=7 errors=0 retries_deadlock1213=%d retries_lockwait1205=%d retries_duplicate=%d PASS",
			round, concurrency, concurrency-1,
			aiReserveDeadlockRetries.Load()-deadlockBefore,
			aiReserveLockWaitRetries.Load()-lockWaitBefore,
			aiReserveDuplicateRetries.Load()-duplicateBefore)
	}
}

// B: different keys concurrently compete for a budget that fits exactly k
// reservations. Direct reserveAIRequest keeps cost deterministic.
func TestMySQLAIIdempotencyB2BDifferentKeysBudgetCompetition(t *testing.T) {
	gdb := b2Setup(t)
	const concurrency, rounds, k, cost = 16, 3, 4, int64(10)
	const hash = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	svc := &MerchantService{db: gdb}
	for round := 0; round < rounds; round++ {
		merchantID := uint(13100 + round)
		userID := uint(13200 + round)
		b2SeedMerchant(t, gdb, merchantID)
		b2SeedBudget(t, gdb, merchantID, k*cost, k*cost)
		errs := make([]error, concurrency)
		ids := make([]uint, concurrency)
		b2RunConcurrent(t, concurrency, func(i int) {
			row, existing, err := svc.reserveAIRequest(merchantID, userID, "ops_content_script",
				fmt.Sprintf("b2-b-key-%d-%d", round, i), hash, cost)
			if err == nil && existing {
				err = fmt.Errorf("distinct key unexpectedly existing")
			}
			if row != nil {
				ids[i] = row.ID
			}
			errs[i] = err
		})
		success, rejected := 0, 0
		seen := map[uint]bool{}
		for i, err := range errs {
			if err == nil {
				success++
				if ids[i] == 0 || seen[ids[i]] {
					t.Fatalf("round %d goroutine %d: duplicate/zero row ID %d", round, i, ids[i])
				}
				seen[ids[i]] = true
				continue
			}
			if !strings.Contains(err.Error(), "budget exceeded") {
				t.Fatalf("round %d goroutine %d: error=%v, want budget exceeded", round, i, err)
			}
			rejected++
		}
		if success != k || rejected != concurrency-k {
			t.Fatalf("round %d: success=%d rejected=%d, want %d/%d", round, success, rejected, k, concurrency-k)
		}
		if rows := b2RowCount(t, gdb, merchantID); rows != k {
			t.Fatalf("round %d: rows=%d, want %d (rejected requests leave no row)", round, rows, k)
		}
		if occ := b2Occupation(t, gdb, merchantID); occ != k*cost {
			t.Fatalf("round %d: occupation=%d, want %d (never over budget)", round, occ, k*cost)
		}
		t.Logf("round %d: concurrency=%d k=%d success=%d rejected=%d rows=%d occupation=%d PASS",
			round, concurrency, k, success, rejected, k, k*cost)
	}

	// Full-chain complement: a budget-rejected request must not call the model.
	merchantID := uint(13199)
	b2SeedMerchant(t, gdb, merchantID)
	b2SeedBudget(t, gdb, merchantID, 1, 1) // reserve estimate for the prompt exceeds 1 cent
	stub := &concurrentAIStub{result: &AIResult{Provider: "qwen", Model: "qwen3.8-flash", Content: "x"}}
	svcFull := NewMerchantService(aiTestConfig(), gdb)
	svcFull.ai = NewAIServiceWithProvider(stub)
	_, err := svcFull.callAIAndRecord(b2Ctx(merchantID, 13299, "b2-b-fullchain-key"), merchantID,
		"ops_content_script", AIRequest{UserPrompt: "生成文案"})
	if b2CallCode(err) != "idempotency_reserve_failed" {
		t.Fatalf("full-chain rejected: code=%q err=%v, want idempotency_reserve_failed", b2CallCode(err), err)
	}
	if got := stub.callCount(); got != 0 {
		t.Fatalf("full-chain rejected: stub calls=%d, want 0", got)
	}
	if rows := b2RowCount(t, gdb, merchantID); rows != 0 {
		t.Fatalf("full-chain rejected: rows=%d, want 0", rows)
	}
	t.Logf("full-chain budget rejection: stub_calls=0 rows=0 PASS")
}

// B row-lock evidence: an independent transaction holding the budget row
// FOR UPDATE blocks reserveAIRequest until released. This proves the row
// lock (not only the unique index) serializes reservations.
func TestMySQLAIIdempotencyB2BudgetRowLockBlocksReserve(t *testing.T) {
	gdb := b2Setup(t)
	merchantID := uint(13500)
	b2SeedMerchant(t, gdb, merchantID)
	b2SeedBudget(t, gdb, merchantID, 100000, 100000)
	svc := &MerchantService{db: gdb}

	tx := gdb.Begin()
	if tx.Error != nil {
		t.Fatalf("begin lock tx: %v", tx.Error)
	}
	var budget model.MerchantAIBudget
	if err := tx.Raw(`SELECT * FROM merchant_ai_budgets WHERE merchant_id = ? FOR UPDATE`, merchantID).Scan(&budget).Error; err != nil {
		t.Fatalf("hold budget row lock: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		_, _, err := svc.reserveAIRequest(merchantID, 13501, "ops_content_script", "b2-lock-key-0001",
			"dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd", 7)
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("reserve completed while budget row lock held (err=%v); row lock not effective", err)
	case <-time.After(800 * time.Millisecond):
		t.Logf("reserve blocked >=800ms while budget row lock held (lock-wait evidence)")
	}
	if err := tx.Commit().Error; err != nil {
		t.Fatalf("commit lock tx: %v", err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("reserve after lock release: %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("reserve did not complete after lock release")
	}
	if rows := b2RowCount(t, gdb, merchantID); rows != 1 {
		t.Fatalf("rows=%d, want 1", rows)
	}
	t.Logf("budget row lock blocks reserve until release, then succeeds rows=1 PASS")
}

// B2: occupation accounting by status and period boundary, verified through
// production reserveAIRequest accept/reject decisions (not only SQL sums).
func TestMySQLAIIdempotencyB2BudgetOccupationStatusesAndPeriods(t *testing.T) {
	gdb := b2Setup(t)
	svc := &MerchantService{db: gdb}
	now := time.Now().In(time.Local)
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
	t.Logf("period boundaries: now=%s dayStart=%s monthStart=%s tz=%s",
		now.Format(time.RFC3339), dayStart.Format(time.RFC3339), monthStart.Format(time.RFC3339), time.Local)

	seedRow := func(merchantID uint, status *string, cost int64, usedAt time.Time, keySuffix string) {
		t.Helper()
		row := model.MerchantAIUsageLog{
			MerchantID: merchantID, Scenario: "ops_content_script",
			EstimatedCostCents: cost, UsedAt: usedAt, Status: status,
		}
		if status != nil {
			key := "b2-b2-seed-" + keySuffix
			hash := strings.Repeat("e", 64)
			uid := uint(14001)
			row.UserID, row.RequestKey, row.ContentHash = &uid, &key, &hash
		}
		if err := gdb.Create(&row).Error; err != nil {
			t.Fatalf("seed usage row %s: %v", keySuffix, err)
		}
	}
	strp := func(s string) *string { return &s }
	hash := strings.Repeat("f", 64)

	// Case 1 (daily): completed+reserved+uncertain+NULL today count (40),
	// failed today (10) is released. Daily limit 49: reserve 10 rejects,
	// reserve 9 accepts.
	m1 := uint(14100)
	b2SeedMerchant(t, gdb, m1)
	b2SeedBudget(t, gdb, m1, 49, 1000000)
	for i, st := range []*string{strp("completed"), strp("reserved"), strp("uncertain"), strp("failed"), nil} {
		seedRow(m1, st, 10, now, fmt.Sprintf("daily-%d", i))
	}
	if _, _, err := svc.reserveAIRequest(m1, 14001, "ops_content_script", "b2-b2-daily-reject", hash, 10); err == nil ||
		!strings.Contains(err.Error(), "daily budget exceeded") {
		t.Fatalf("daily occupation 40 + reserve 10 over limit 49: err=%v, want daily budget exceeded", err)
	}
	if _, existing, err := svc.reserveAIRequest(m1, 14001, "ops_content_script", "b2-b2-daily-accept", hash, 9); err != nil || existing {
		t.Fatalf("daily occupation 40 + reserve 9 within limit 49: existing=%v err=%v, want accept", existing, err)
	}
	t.Logf("daily: completed+reserved+uncertain+NULL=40 counted, failed=10 released; +10 rejected, +9 accepted PASS")

	// Case 2 (monthly): this-month completed 30 counts; last-month 100 and
	// this-month failed 100 do not. Monthly limit 39, daily unlimited-ish.
	m2 := uint(14200)
	b2SeedMerchant(t, gdb, m2)
	b2SeedBudget(t, gdb, m2, 1000000, 39)
	seedRow(m2, strp("completed"), 30, monthStart.Add(time.Hour), "monthly-this")
	seedRow(m2, strp("completed"), 100, monthStart.Add(-time.Hour), "monthly-last")
	seedRow(m2, strp("failed"), 100, monthStart.Add(2*time.Hour), "monthly-failed")
	if _, _, err := svc.reserveAIRequest(m2, 14001, "ops_content_script", "b2-b2-month-reject", hash, 10); err == nil ||
		!strings.Contains(err.Error(), "monthly budget exceeded") {
		t.Fatalf("monthly occupation 30 + reserve 10 over limit 39: err=%v, want monthly budget exceeded", err)
	}
	if _, existing, err := svc.reserveAIRequest(m2, 14001, "ops_content_script", "b2-b2-month-accept", hash, 9); err != nil || existing {
		t.Fatalf("monthly occupation 30 + reserve 9 within limit 39: existing=%v err=%v, want accept", existing, err)
	}
	t.Logf("monthly: this-month=30 counted, last-month=100 and failed=100 excluded; +10 rejected, +9 accepted PASS")

	// Case 3 (day boundary): row exactly at dayStart counts toward today;
	// row one second before does not. Daily limit 29.
	m3 := uint(14300)
	b2SeedMerchant(t, gdb, m3)
	b2SeedBudget(t, gdb, m3, 29, 1000000)
	seedRow(m3, strp("completed"), 20, dayStart, "boundary-at")
	seedRow(m3, strp("completed"), 20, dayStart.Add(-time.Second), "boundary-before")
	if _, _, err := svc.reserveAIRequest(m3, 14001, "ops_content_script", "b2-b2-bound-reject", hash, 10); err == nil ||
		!strings.Contains(err.Error(), "daily budget exceeded") {
		t.Fatalf("day-boundary occupation 20 + reserve 10 over limit 29: err=%v, want daily budget exceeded", err)
	}
	if _, existing, err := svc.reserveAIRequest(m3, 14001, "ops_content_script", "b2-b2-bound-accept", hash, 9); err != nil || existing {
		t.Fatalf("day-boundary occupation 20 + reserve 9 within limit 29: existing=%v err=%v, want accept", existing, err)
	}
	t.Logf("day boundary: at dayStart counted, dayStart-1s excluded; +10 rejected, +9 accepted PASS")
}

// C: same key, different content — serial replay after completion and
// concurrent two-content race. Original row must never be overwritten and
// the model must not be called again for the conflicting content.
func TestMySQLAIIdempotencyB2CSameKeyDifferentContent(t *testing.T) {
	gdb := b2Setup(t)

	// Serial: complete first, then replay same key with different prompt.
	merchantID := uint(15100)
	b2SeedMerchant(t, gdb, merchantID)
	b2SeedBudget(t, gdb, merchantID, 100000, 100000)
	stub := &concurrentAIStub{result: &AIResult{Provider: "qwen", Model: "qwen3.8-flash", Content: "c-original",
		PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15, EstimatedCostCents: 3}}
	svc := NewMerchantService(aiTestConfig(), gdb)
	svc.ai = NewAIServiceWithProvider(stub)
	res, err := svc.callAIAndRecord(b2Ctx(merchantID, 15200, "b2-c-serial-key"), merchantID,
		"ops_content_script", AIRequest{UserPrompt: "原始内容"})
	if err != nil || res == nil || res.Content != "c-original" {
		t.Fatalf("serial first call: res=%+v err=%v", res, err)
	}
	var before model.MerchantAIUsageLog
	if err := gdb.Where("merchant_id = ?", merchantID).First(&before).Error; err != nil {
		t.Fatalf("load original row: %v", err)
	}
	_, err = svc.callAIAndRecord(b2Ctx(merchantID, 15200, "b2-c-serial-key"), merchantID,
		"ops_content_script", AIRequest{UserPrompt: "不同内容"})
	if b2CallCode(err) != "idempotency_conflict" {
		t.Fatalf("serial conflict: code=%q err=%v, want idempotency_conflict", b2CallCode(err), err)
	}
	if got := stub.callCount(); got != 1 {
		t.Fatalf("serial conflict: stub calls=%d, want 1", got)
	}
	var after model.MerchantAIUsageLog
	if err := gdb.First(&after, before.ID).Error; err != nil {
		t.Fatalf("reload row: %v", err)
	}
	if after.ContentHash == nil || before.ContentHash == nil || *after.ContentHash != *before.ContentHash ||
		after.ResultText == nil || *after.ResultText != "c-original" ||
		after.EstimatedCostCents != before.EstimatedCostCents ||
		after.Status == nil || *after.Status != "completed" {
		t.Fatalf("serial conflict overwrote original row: before=%+v after=%+v", before, after)
	}
	if rows := b2RowCount(t, gdb, merchantID); rows != 1 {
		t.Fatalf("serial conflict: rows=%d, want 1", rows)
	}
	t.Logf("serial same-key different-content: conflict, stub_calls=1, original row unchanged PASS")

	// Concurrent: two content groups, one key, gated stub.
	const perGroup, rounds = 8, 3
	for round := 0; round < rounds; round++ {
		mID := uint(15300 + round)
		b2SeedMerchant(t, gdb, mID)
		b2SeedBudget(t, gdb, mID, 100000, 100000)
		stub2 := &concurrentAIStub{
			entered: make(chan struct{}, 2*perGroup),
			gate:    make(chan struct{}),
			result: &AIResult{Provider: "qwen", Model: "qwen3.8-flash", Content: "c-winner",
				PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15, EstimatedCostCents: 3},
		}
		svc2 := NewMerchantService(aiTestConfig(), gdb)
		svc2.ai = NewAIServiceWithProvider(stub2)
		prompts := []string{"内容甲", "内容乙"}
		type outcome struct {
			group   int
			content string
			code    string
			err     error
		}
		outcomes := make(chan outcome, 2*perGroup)
		var started sync.WaitGroup
		start := make(chan struct{})
		for g := 0; g < 2; g++ {
			for i := 0; i < perGroup; i++ {
				started.Add(1)
				go func(g int) {
					started.Done()
					<-start
					res, err := svc2.callAIAndRecord(b2Ctx(mID, 15400, fmt.Sprintf("b2-c-race-key-%d", round)), mID,
						"ops_content_script", AIRequest{UserPrompt: prompts[g]})
					oc := outcome{group: g, code: b2CallCode(err), err: err}
					if res != nil {
						oc.content = res.Content
					}
					outcomes <- oc
				}(g)
			}
		}
		started.Wait()
		close(start)
		select {
		case <-stub2.entered:
		case <-time.After(30 * time.Second):
			t.Fatalf("round %d: stub never entered", round)
		}
		collected := make([]outcome, 0, 2*perGroup)
		deadline := time.After(10 * time.Second)
	collect:
		for len(collected) < 2*perGroup-1 {
			select {
			case oc := <-outcomes:
				collected = append(collected, oc)
			case <-deadline:
				break collect
			}
		}
		close(stub2.gate)
		for len(collected) < 2*perGroup {
			select {
			case oc := <-outcomes:
				collected = append(collected, oc)
			case <-time.After(30 * time.Second):
				t.Fatalf("round %d: outcomes incomplete", round)
			}
		}
		if got := stub2.callCount(); got != 1 {
			t.Fatalf("round %d: stub calls=%d, want exactly 1", round, got)
		}
		successByGroup := [2]int{}
		conflicts := 0
		for _, oc := range collected {
			if oc.err == nil {
				successByGroup[oc.group]++
				if oc.content != "c-winner" {
					t.Fatalf("round %d: success content=%q", round, oc.content)
				}
				continue
			}
			switch oc.code {
			case "idempotency_conflict":
				conflicts++
			case "idempotency_in_progress":
				// Only acceptable for the winning group.
			default:
				t.Fatalf("round %d: unexpected code=%q err=%v", round, oc.code, oc.err)
			}
		}
		winnerGroups := 0
		for _, n := range successByGroup {
			if n > 0 {
				winnerGroups++
			}
		}
		if winnerGroups != 1 {
			t.Fatalf("round %d: success groups=%v, want exactly one winning content group", round, successByGroup)
		}
		// Every member of the losing group must be an explicit conflict.
		loser := 0
		if successByGroup[0] > 0 {
			loser = 1
		}
		for _, oc := range collected {
			if oc.group == loser && oc.code != "idempotency_conflict" {
				t.Fatalf("round %d: losing group outcome code=%q err=%v, want idempotency_conflict", round, oc.code, oc.err)
			}
		}
		if rows := b2RowCount(t, gdb, mID); rows != 1 {
			t.Fatalf("round %d: rows=%d, want 1", round, rows)
		}
		var stored model.MerchantAIUsageLog
		if err := gdb.Where("merchant_id = ?", mID).First(&stored).Error; err != nil {
			t.Fatalf("round %d: load row: %v", round, err)
		}
		wantHash := aiContentHash("ops_content_script", AIRequest{UserPrompt: prompts[1-loser]})
		if stored.ContentHash == nil || *stored.ContentHash != wantHash {
			t.Fatalf("round %d: stored hash does not match winning group content", round)
		}
		if stored.Status == nil || *stored.Status != "completed" {
			t.Fatalf("round %d: status=%v, want completed", round, stored.Status)
		}
		t.Logf("round %d: concurrency=%d winner_group=%d successes=%v conflicts=%d stub_calls=1 rows=1 PASS",
			round, 2*perGroup, 1-loser, successByGroup, conflicts)
	}
}

