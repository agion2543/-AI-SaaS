package service

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"
)

// callAIAndRecord is the shared lower layer for all six model entries:
// provider call, outcome classification, usage/cost recording and error
// logging. Business entries keep data queries, prompts, cache and fallback.
func (s *MerchantService) callAIAndRecord(ctx context.Context, merchantID uint, scenario string, req AIRequest) (*AIResult, error) {
	if s.ai == nil {
		return nil, newAICallError(AIOutcomeNotSent, "ai_unavailable", 503, ErrAIUnavailable)
	}
	start := time.Now()
	result, err := s.ai.Generate(ctx, req)
	outcome, code := aiErrorOutcome(err, result)
	if outcome == AIOutcomeSuccess {
		normalizeAIResultTokens(result, req)
	} else if outcome == AIOutcomeUnknown || outcome == AIOutcomeEmpty {
		if result == nil {
			result = &AIResult{Provider: normalizeAIProviderName(s.cfg), Model: firstNonEmpty(strings.TrimSpace(req.Model), strings.TrimSpace(s.cfg.AIModel))}
		}
		// Input-side estimate / cost lower bound only; never presented as
		// complete cost or a real supplier bill (see Error marker below).
		if result.PromptTokens <= 0 {
			result.PromptTokens = approximateTokens(req.SystemPrompt + "\n" + req.UserPrompt)
		}
		if result.TotalTokens <= 0 {
			result.TotalTokens = result.PromptTokens + result.CompletionTokens
		}
		if result.EstimatedCostCents <= 0 {
			result.EstimatedCostCents = estimateAICostCents(result.Provider, result.Model, result.PromptTokens, result.CompletionTokens)
		}
		if err == nil {
			err = newAICallError(outcome, code, 502, errors.New("ai empty result"))
		}
	}
	if outcome != AIOutcomeNotSent {
		recordErr := err
		if outcome != AIOutcomeSuccess {
			marker := code
			if outcome == AIOutcomeUnknown || outcome == AIOutcomeEmpty {
				marker = code + "_estimated_input_cost_lower_bound"
			}
			recordErr = errors.New(marker)
		}
		if recErr := s.recordAIUsageWithRetry(merchantID, scenario, result, recordErr, time.Since(start)); recErr != nil {
			// Content already generated is still delivered; never induce a
			// duplicate call by returning an ordinary error here.
			log.Printf("ERROR ai usage record failed merchant_id=%d scenario=%s outcome=%s provider=%s model=%s prompt_tokens=%d completion_tokens=%d total_tokens=%d estimated_cost_cents=%d duration_ms=%d err=%v",
				merchantID, scenario, outcome, resultProvider(result), resultModel(result), aiResultInt(result, "prompt"), aiResultInt(result, "completion"), aiResultInt(result, "total"), aiResultCost(result), time.Since(start).Milliseconds(), recErr)
		}
	}
	if outcome != AIOutcomeSuccess {
		return nil, err
	}
	return result, nil
}

func resultProvider(r *AIResult) string {
	if r == nil {
		return ""
	}
	return r.Provider
}
func resultModel(r *AIResult) string {
	if r == nil {
		return ""
	}
	return r.Model
}

func (s *MerchantService) recordAIUsageWithRetry(merchantID uint, scenario string, result *AIResult, callErr error, duration time.Duration) error {
	err := s.recordAIUsage(merchantID, scenario, result, callErr, duration)
	if err == nil {
		return nil
	}
	time.Sleep(50 * time.Millisecond)
	return s.recordAIUsage(merchantID, scenario, result, callErr, duration)
}

func (s *MerchantService) aiCallContext() (context.Context, context.CancelFunc) {
	timeout := 45 * time.Second
	if s != nil && s.cfg != nil && s.cfg.AITimeoutSeconds > 0 {
		timeout = time.Duration(s.cfg.AITimeoutSeconds) * time.Second
	}
	return context.WithTimeout(context.Background(), timeout)
}
func (s *MerchantService) aiCallContextFrom(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		return s.aiCallContext()
	}
	if _, ok := ctx.Deadline(); ok {
		return ctx, func() {}
	}
	timeout := 45 * time.Second
	if s != nil && s.cfg != nil && s.cfg.AITimeoutSeconds > 0 {
		timeout = time.Duration(s.cfg.AITimeoutSeconds) * time.Second
	}
	return context.WithTimeout(ctx, timeout)
}
