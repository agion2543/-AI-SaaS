package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"go-web-gin-health/internal/config"
)

var ErrAIUnavailable = errors.New("AI 服务当前未启用或配置不完整")

// AIProvider isolates model vendors from business services. A real adapter is
// wired only when explicitly enabled with a complete server-side config;
// otherwise DisabledAIProvider keeps every generation fail-closed.
type AIProvider interface {
	Name() string
	Generate(context.Context, AIRequest) (*AIResult, error)
}

type DisabledAIProvider struct{}

func (DisabledAIProvider) Name() string { return "not_connected" }
func (DisabledAIProvider) Generate(context.Context, AIRequest) (*AIResult, error) {
	return nil, ErrAIUnavailable
}

type AIService struct {
	provider AIProvider
}

// NewAIService installs the OpenAI-compatible adapter only when the operator
// explicitly sets AI_ENABLED=true together with AI_BASE_URL, AI_API_KEY and
// AI_MODEL (server environment / secret store only, never the database or
// admin UI). Any missing piece keeps the disabled provider, so a personal
// real-name API account can be connected before an operating subject exists
// without accidental calls from a partial config.
// aiConfigured reports whether the server-side AI adapter can make real
// calls. The API key itself is never exposed to admin or merchant pages.
func aiConfigured(cfg *config.Config) bool {
	return cfg != nil && cfg.AIEnabled &&
		strings.TrimSpace(cfg.AIBaseURL) != "" &&
		strings.TrimSpace(cfg.AIAPIKey) != "" &&
		strings.TrimSpace(cfg.AIModel) != ""
}

func NewAIService(cfg *config.Config) *AIService {
	if !aiConfigured(cfg) {
		return NewAIServiceWithProvider(DisabledAIProvider{})
	}
	return NewAIServiceWithProvider(NewOpenAICompatibleAIProvider(cfg))
}

// NewAIServiceWithProvider is the test/integration seam.
func NewAIServiceWithProvider(provider AIProvider) *AIService {
	if provider == nil {
		provider = DisabledAIProvider{}
	}
	return &AIService{provider: provider}
}

func (s *AIService) Generate(ctx context.Context, req AIRequest) (*AIResult, error) {
	if s == nil || s.provider == nil {
		return nil, ErrAIUnavailable
	}
	return s.provider.Generate(ctx, req)
}

type AIRequest struct {
	SystemPrompt string `json:"system_prompt"`
	UserPrompt   string `json:"user_prompt"`
	// Model 非空时覆盖配置默认模型（预算降级策略用）；空则用配置模型。
	Model string `json:"model,omitempty"`
}

// AIResult 的供应商、模型、Token 与成本只供平台内部记账和超管观测，
// 不序列化给商家端：商家只看生成内容与可执行动作。
type AIResult struct {
	Provider           string            `json:"-"`
	Model              string            `json:"-"`
	Content            string            `json:"content"`
	Structured         []AIOutputSection `json:"structured,omitempty"`
	Fallback           bool              `json:"-"`
	PromptTokens       int               `json:"-"`
	CompletionTokens   int               `json:"-"`
	CachedTokens       int               `json:"-"`
	TotalTokens        int               `json:"-"`
	EstimatedCostCents int64             `json:"-"`
}

type AIOutputSection struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Title  string `json:"title"`
	Text   string `json:"text"`
	Copy   string `json:"copy"`
	Action string `json:"action"`
}

var mainlandPhonePattern = regexp.MustCompile(`1[3-9]\d{9}`)

// redactAIPrompt removes mainland mobile numbers before any prompt leaves the
// platform; customer phone numbers must never be sent to a model provider.
func redactAIPrompt(text string) string {
	return mainlandPhonePattern.ReplaceAllString(text, "[手机号已脱敏]")
}

// OpenAICompatibleAIProvider calls an OpenAI-compatible chat endpoint. It is
// wired by NewAIService only under explicit complete configuration.
type OpenAICompatibleAIProvider struct {
	cfg    *config.Config
	client *http.Client
}

func NewOpenAICompatibleAIProvider(cfg *config.Config) *OpenAICompatibleAIProvider {
	timeout := 45 * time.Second
	if cfg != nil && cfg.AITimeoutSeconds > 0 {
		timeout = time.Duration(cfg.AITimeoutSeconds) * time.Second
	}
	return &OpenAICompatibleAIProvider{cfg: cfg, client: &http.Client{Timeout: timeout}}
}

func (p *OpenAICompatibleAIProvider) Name() string {
	if p == nil {
		return "openai-compatible"
	}
	return normalizeAIProviderName(p.cfg)
}

func normalizeAIProviderName(cfg *config.Config) string {
	if cfg == nil {
		return "openai-compatible"
	}
	provider := strings.ToLower(strings.TrimSpace(cfg.AIProvider))
	// 历史配置里 AI_PROVIDER 可能残留 template/not_connected；真实调用时
	// 按接口域名归属供应商，避免超管用量把真实调用误记为模板。
	if provider != "" && provider != "template" && provider != "not_connected" {
		return provider
	}
	base := strings.ToLower(cfg.AIBaseURL)
	switch {
	case strings.Contains(base, "dashscope.aliyuncs.com"), strings.Contains(base, "maas.aliyuncs.com"):
		return "aliyun-bailian"
	case strings.Contains(base, "api.deepseek.com"):
		return "deepseek"
	default:
		return "openai-compatible"
	}
}

func (p *OpenAICompatibleAIProvider) Generate(ctx context.Context, req AIRequest) (*AIResult, error) {
	if p == nil || p.cfg == nil {
		return nil, errors.New("AI provider is not configured")
	}
	if !p.cfg.AIEnabled || strings.TrimSpace(p.cfg.AIAPIKey) == "" || strings.TrimSpace(p.cfg.AIBaseURL) == "" || strings.TrimSpace(p.cfg.AIModel) == "" {
		return nil, ErrAIUnavailable
	}
	if p.client == nil {
		p.client = NewOpenAICompatibleAIProvider(p.cfg).client
	}

	model := modelName(req.Model, p.cfg)
	payload := struct {
		Model          string        `json:"model"`
		Messages       []chatMessage `json:"messages"`
		MaxTokens      int           `json:"max_tokens"`
		Temperature    float64       `json:"temperature"`
		EnableThinking *bool         `json:"enable_thinking,omitempty"`
	}{
		Model:       model,
		MaxTokens:   1500,
		Temperature: 0.7,
		Messages: []chatMessage{
			{Role: "system", Content: redactAIPrompt(strings.TrimSpace(req.SystemPrompt))},
			{Role: "user", Content: redactAIPrompt(strings.TrimSpace(req.UserPrompt))},
		},
	}
	// Qwen3.8-Flash defaults to thinking mode on DashScope, which pushed a
	// poster-copy generation past the browser timeout in real-device testing
	// (16.7s server-side). Merchant copy does not need chain-of-thought.
	if strings.Contains(strings.ToLower(model), "qwen") {
		thinking := false
		payload.EnableThinking = &thinking
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	endpoint := strings.TrimRight(p.cfg.AIBaseURL, "/") + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.cfg.AIAPIKey)
	// 瞬时限流/网关错误自动重试一次；超时不重试，避免供应商已处理时重复计费。
	var resp *http.Response
	var respBody []byte
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(600 * time.Millisecond):
			}
			httpReq.Body = io.NopCloser(bytes.NewReader(body))
			httpReq.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(body)), nil }
		}
		var err error
		resp, err = p.client.Do(httpReq)
		if err != nil {
			return nil, err
		}
		respBody, _ = io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			break
		}
		if attempt == 0 && (resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusBadGateway || resp.StatusCode == http.StatusServiceUnavailable || resp.StatusCode == http.StatusGatewayTimeout) {
			continue
		}
		return nil, fmt.Errorf("ai provider returned %d", resp.StatusCode)
	}
	var decoded chatResponse
	if err := json.Unmarshal(respBody, &decoded); err != nil {
		return nil, err
	}
	if decoded.Error != nil && decoded.Error.Message != "" {
		return nil, errors.New(decoded.Error.Message)
	}
	if len(decoded.Choices) == 0 || strings.TrimSpace(decoded.Choices[0].Message.Content) == "" {
		return nil, errors.New("ai provider returned empty content")
	}
	content := strings.TrimSpace(decoded.Choices[0].Message.Content)
	promptTokens := approximateTokens(req.SystemPrompt + "\n" + req.UserPrompt)
	completionTokens := approximateTokens(content)
	cachedTokens := 0
	totalTokens := promptTokens + completionTokens
	if decoded.Usage != nil {
		if decoded.Usage.PromptTokens > 0 {
			promptTokens = decoded.Usage.PromptTokens
		}
		if decoded.Usage.CompletionTokens > 0 {
			completionTokens = decoded.Usage.CompletionTokens
		}
		if decoded.Usage.PromptTokensDetails != nil && decoded.Usage.PromptTokensDetails.CachedTokens > 0 {
			cachedTokens = decoded.Usage.PromptTokensDetails.CachedTokens
		}
		if decoded.Usage.TotalTokens > 0 {
			totalTokens = decoded.Usage.TotalTokens
		} else {
			totalTokens = promptTokens + completionTokens
		}
	}
	provider := p.Name()
	modelName := modelName(req.Model, p.cfg)
	return &AIResult{
		Provider:           provider,
		Model:              modelName,
		Content:            content,
		Fallback:           false,
		PromptTokens:       promptTokens,
		CompletionTokens:   completionTokens,
		CachedTokens:       cachedTokens,
		TotalTokens:        totalTokens,
		EstimatedCostCents: estimateAICostCents(provider, modelName, promptTokens, completionTokens),
	}, nil
}

// modelName 返回请求指定的模型（预算降级用），否则返回配置模型。
func modelName(requestModel string, cfg *config.Config) string {
	if strings.TrimSpace(requestModel) != "" {
		return strings.TrimSpace(requestModel)
	}
	if cfg == nil {
		return ""
	}
	return strings.TrimSpace(cfg.AIModel)
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens        int `json:"prompt_tokens"`
		CompletionTokens    int `json:"completion_tokens"`
		TotalTokens         int `json:"total_tokens"`
		PromptTokensDetails *struct {
			CachedTokens int `json:"cached_tokens"`
		} `json:"prompt_tokens_details,omitempty"`
	} `json:"usage,omitempty"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func approximateTokens(text string) int {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0
	}
	count := len([]rune(text)) / 2
	if count <= 0 {
		return 1
	}
	return count
}

func estimateAICostCents(provider, model string, promptTokens, completionTokens int) int64 {
	provider = strings.ToLower(strings.TrimSpace(provider))
	model = strings.ToLower(strings.TrimSpace(model))
	inputRateCentsPerMillion := int64(200)
	outputRateCentsPerMillion := int64(800)
	switch {
	case strings.Contains(model, "qwen3.8-flash"), strings.Contains(model, "qwen-flash"):
		// 阿里云百炼公开价（2026-12 核对）：输入 0.8 元、输出 2.7 元/百万 Token。
		inputRateCentsPerMillion = 80
		outputRateCentsPerMillion = 270
	case strings.Contains(provider, "qwen") || strings.Contains(model, "qwen-plus"):
		inputRateCentsPerMillion = 80
		outputRateCentsPerMillion = 200
	case strings.Contains(model, "qwen-turbo"):
		inputRateCentsPerMillion = 30
		outputRateCentsPerMillion = 60
	case strings.Contains(provider, "deepseek") && strings.Contains(model, "reasoner"):
		inputRateCentsPerMillion = 400
		outputRateCentsPerMillion = 1600
	case strings.Contains(provider, "deepseek"):
		inputRateCentsPerMillion = 200
		outputRateCentsPerMillion = 800
	case strings.Contains(provider, "moonshot") || strings.Contains(provider, "kimi"):
		inputRateCentsPerMillion = 300
		outputRateCentsPerMillion = 1200
	}
	cost := ceilTokenCost(promptTokens, inputRateCentsPerMillion) + ceilTokenCost(completionTokens, outputRateCentsPerMillion)
	if cost < 0 {
		return 0
	}
	return cost
}

func ceilTokenCost(tokens int, rateCentsPerMillion int64) int64 {
	if tokens <= 0 || rateCentsPerMillion <= 0 {
		return 0
	}
	return (int64(tokens)*rateCentsPerMillion + 999999) / 1000000
}
