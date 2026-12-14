package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go-web-gin-health/internal/config"
)

func TestNewAIServiceIncompleteConfigStaysDisabledWithoutNetwork(t *testing.T) {
	var requests atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"must not be used"}}]}`))
	}))
	defer server.Close()

	for _, cfg := range []*config.Config{
		nil,
		{AIEnabled: false, AIBaseURL: server.URL, AIAPIKey: "k", AIModel: "m"},
		{AIEnabled: true, AIBaseURL: server.URL, AIModel: "m"},
		{AIEnabled: true, AIAPIKey: "k", AIModel: "m"},
		{AIEnabled: true, AIBaseURL: server.URL, AIAPIKey: "k"},
	} {
		result, err := NewAIService(cfg).Generate(context.Background(), AIRequest{UserPrompt: "synthetic"})
		if !errors.Is(err, ErrAIUnavailable) || result != nil {
			t.Fatalf("incomplete config must stay disabled: result=%#v err=%v", result, err)
		}
	}
	if got := requests.Load(); got != 0 {
		t.Fatalf("disabled provider must not call network, got %d", got)
	}
}

func TestNewAIServiceExplicitConfigCallsProviderAndRedactsPhone(t *testing.T) {
	var body []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"建议草稿"}}],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`))
	}))
	defer server.Close()

	service := NewAIService(&config.Config{
		AIEnabled: true, AIProvider: "synthetic-provider", AIBaseURL: server.URL,
		AIAPIKey: "synthetic-test-key", AIModel: "qwen3.8-flash", AITimeoutSeconds: 2,
	})
	result, err := service.Generate(context.Background(), AIRequest{
		SystemPrompt: "只给文字建议",
		UserPrompt:   "顾客手机号 13800138000 最近常来",
	})
	if err != nil || result == nil || result.Content != "建议草稿" || result.TotalTokens != 15 || result.Fallback {
		t.Fatalf("explicit config should call provider: result=%#v err=%v", result, err)
	}
	if !strings.Contains(string(body), `"enable_thinking":false`) || !strings.Contains(string(body), `"max_tokens":1500`) {
		t.Fatalf("qwen request must disable thinking and cap output: %s", body)
	}
	if strings.Contains(string(body), "13800138000") {
		t.Fatalf("customer phone must be redacted before provider call: %s", body)
	}
	var payload struct {
		Messages []chatMessage `json:"messages"`
	}
	if err := json.Unmarshal(body, &payload); err != nil || len(payload.Messages) != 2 ||
		!strings.Contains(payload.Messages[1].Content, "[手机号已脱敏]") {
		t.Fatalf("redaction marker missing: %s err=%v", body, err)
	}
}

func TestDisabledAIProviderReturnsExplicitUnavailableError(t *testing.T) {
	result, err := (DisabledAIProvider{}).Generate(context.Background(), AIRequest{UserPrompt: "synthetic prompt"})
	if !errors.Is(err, ErrAIUnavailable) || result != nil {
		t.Fatalf("disabled provider should return only the unavailable signal, result=%#v err=%v", result, err)
	}
}

func TestAIProviderRetriesTransientFailureOnce(t *testing.T) {
	var requests atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if requests.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":{"code":"rate_limit_exceeded"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"重试成功"}}],"usage":{"prompt_tokens":3,"completion_tokens":2,"total_tokens":5}}`))
	}))
	defer server.Close()
	service := NewAIService(&config.Config{AIEnabled: true, AIProvider: "template", AIBaseURL: server.URL, AIAPIKey: "k", AIModel: "qwen3.8-flash", AITimeoutSeconds: 2})
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	result, err := service.Generate(ctx, AIRequest{UserPrompt: "synthetic"})
	if err != nil || result == nil || result.Content != "重试成功" || requests.Load() != 2 {
		t.Fatalf("transient failure should retry once: result=%#v err=%v requests=%d", result, err, requests.Load())
	}
	encoded, _ := json.Marshal(result)
	for _, leaked := range []string{"provider", "model", "tokens", "estimated_cost", "fallback"} {
		if strings.Contains(string(encoded), leaked) {
			t.Fatalf("merchant AI result must not expose %s: %s", leaked, encoded)
		}
	}
}

func TestAIProviderNameDerivesBailianFromDashScope(t *testing.T) {
	provider := NewOpenAICompatibleAIProvider(&config.Config{AIProvider: "template", AIBaseURL: "https://dashscope.aliyuncs.com/compatible-mode/v1"})
	if provider.Name() != "aliyun-bailian" {
		t.Fatalf("provider=%s want aliyun-bailian", provider.Name())
	}
}
