package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go-web-gin-health/internal/config"
	"go-web-gin-health/internal/model"
)

type fakeAIProvider struct {
	result *AIResult
	err    error
	calls  int
	last   AIRequest
}

func (f *fakeAIProvider) Name() string { return "fake" }
func (f *fakeAIProvider) Generate(_ context.Context, req AIRequest) (*AIResult, error) {
	f.calls++
	f.last = req
	return f.result, f.err
}

func TestB0CallAndRecordMatrix(t *testing.T) {
	cases := []struct {
		name       string
		result     *AIResult
		err        error
		wantRows   int64
		wantSucc   bool
		wantErrNil bool
	}{
		{"disabled", nil, ErrAIUnavailable, 0, false, false},
		{"rejected", nil, newAICallError(AIOutcomeRejected, "ai_rejected", 400, errors.New("x")), 1, false, false},
		{"unknown", nil, newAICallError(AIOutcomeUnknown, "ai_outcome_unknown", 502, errors.New("x")), 1, false, false},
		{"empty", &AIResult{Provider: "fake", Model: "m"}, nil, 1, false, false},
		{"success", &AIResult{Provider: "fake", Model: "m", Content: "文案", TotalTokens: 10}, nil, 1, true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := newAIUsageStoreTestDB(t)
			svc := NewMerchantService(&config.Config{}, db)
			merchant := createAIUsageStoreMerchant(t, db, "synthetic-b0-"+tc.name)
			svc.ai = NewAIServiceWithProvider(&fakeAIProvider{result: tc.result, err: tc.err})
			_, err := svc.callAIAndRecord(context.Background(), merchant.ID, "referral_poster", AIRequest{UserPrompt: "生成文案"})
			if (err == nil) != tc.wantErrNil {
				t.Fatalf("err=%v", err)
			}
			var rows []model.MerchantAIUsageLog
			db.Where("merchant_id=?", merchant.ID).Find(&rows)
			if int64(len(rows)) != tc.wantRows {
				t.Fatalf("rows=%d want %d", len(rows), tc.wantRows)
			}
			if len(rows) == 1 && rows[0].Success != tc.wantSucc {
				t.Fatalf("success=%v want %v row=%+v", rows[0].Success, tc.wantSucc, rows[0])
			}
			if tc.name == "unknown" && (rows[0].PromptTokens == 0 || !strings.Contains(rows[0].Error, "estimated_input_cost_lower_bound")) {
				t.Fatalf("unknown estimate marker missing: %+v", rows[0])
			}
		})
	}
}

func TestB0RecordFailureStillDelivers(t *testing.T) {
	db := newAIUsageStoreTestDB(t)
	svc := NewMerchantService(&config.Config{}, db)
	merchant := createAIUsageStoreMerchant(t, db, "synthetic-b0-record-fail")
	svc.ai = NewAIServiceWithProvider(&fakeAIProvider{result: &AIResult{Provider: "fake", Model: "m", Content: "文案"}})
	if err := db.Migrator().DropTable(&model.MerchantAIUsageLog{}); err != nil {
		t.Fatal(err)
	}
	result, err := svc.callAIAndRecord(context.Background(), merchant.ID, "referral_poster", AIRequest{UserPrompt: "x"})
	if err != nil || result == nil || result.Content != "文案" {
		t.Fatalf("result=%v err=%v", result, err)
	}
}

func TestB0PIIAndPromptLimit(t *testing.T) {
	fake := &fakeAIProvider{result: &AIResult{Content: "ok"}}
	svc := NewAIServiceWithProvider(fake)
	if _, err := svc.Generate(context.Background(), AIRequest{UserPrompt: "电话 +86 138-0013-8000 邮箱 a@b.com 价格138.00 日期2026-12-14 规格500g 数量2"}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(fake.last.UserPrompt, "138") && strings.Contains(fake.last.UserPrompt, "0013") {
		t.Fatalf("phone leaked: %s", fake.last.UserPrompt)
	}
	if !strings.Contains(fake.last.UserPrompt, "138.00") || !strings.Contains(fake.last.UserPrompt, "2026-12-14") {
		t.Fatalf("business numbers harmed: %s", fake.last.UserPrompt)
	}
	// Valid-checksum synthetic ID and Luhn bank card are rejected pre-call.
	for _, prompt := range []string{"身份证 110101199001011237", "银行卡 6222021234567894"} {
		before := fake.calls
		if _, err := svc.Generate(context.Background(), AIRequest{UserPrompt: prompt}); err == nil || fake.calls != before {
			t.Fatalf("prompt %q err=%v calls=%d", prompt, err, fake.calls)
		}
	}
	if _, err := svc.Generate(context.Background(), AIRequest{UserPrompt: strings.Repeat("文", 4001)}); err == nil {
		t.Fatal("overlong prompt accepted")
	}
}

func TestB0ProviderRetryMatrix(t *testing.T) {
	oldSleep := aiRetrySleep
	aiRetrySleep = func(context.Context, time.Duration) error { return nil }
	defer func() { aiRetrySleep = oldSleep }()
	cases := []struct {
		name      string
		responses []struct {
			status int
			body   string
		}
		wantCalls int64
		wantErr   bool
	}{
		{"503 no retry", []struct {
			status int
			body   string
		}{{503, `{}`}}, 1, true},
		{"429 unknown no retry", []struct {
			status int
			body   string
		}{{429, `{"error":{"code":"mystery"}}`}}, 1, true},
		{"429 quota no retry", []struct {
			status int
			body   string
		}{{429, `{"error":{"code":"insufficient_quota"}}`}}, 1, true},
		{"429 rate limit retry", []struct {
			status int
			body   string
		}{{429, `{"error":{"code":"rate_limit_exceeded"}}`}, {200, `{"choices":[{"message":{"content":"ok"}}]}`}}, 2, false},
		{"empty", []struct {
			status int
			body   string
		}{{200, `{"choices":[{"message":{"content":""}}],"usage":{"prompt_tokens":7,"total_tokens":7}}`}}, 1, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int64
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				i := int(calls.Add(1)) - 1
				if i >= len(tc.responses) {
					i = len(tc.responses) - 1
				}
				w.WriteHeader(tc.responses[i].status)
				_, _ = w.Write([]byte(tc.responses[i].body))
			}))
			defer server.Close()
			svc := NewAIService(&config.Config{AIEnabled: true, AIBaseURL: server.URL, AIAPIKey: "k", AIModel: "m", AITimeoutSeconds: 2})
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			_, err := svc.Generate(ctx, AIRequest{UserPrompt: "x"})
			if (err != nil) != tc.wantErr || calls.Load() != tc.wantCalls {
				t.Fatalf("err=%v calls=%d want %d", err, calls.Load(), tc.wantCalls)
			}
		})
	}
}

func TestB0InputValidationBeforeGate(t *testing.T) {
	if _, err := normalizeAIScenario("evil"); err == nil {
		t.Fatal("illegal scenario accepted")
	}
	if got, err := normalizeAIScenario("裂变海报"); err != nil || got != "referral_poster" {
		t.Fatalf("alias=%s err=%v", got, err)
	}
	if _, err := parseAIShareReviewRange("2026-12-10", "2026-12-01"); err == nil {
		t.Fatal("inverted range accepted")
	}
}
