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
		if recErr := s.recordAIUsage(merchantID, scenario, result, recordErr, time.Since(start)); recErr != nil {
			// Content already generated is still delivered; never induce a
			// duplicate call by returning an ordinary error here. Recording
			// is attempted exactly once: a blind retry could duplicate the
			// row if the first insert committed but its reply was lost, so
			// a rare under-record is left for reconciliation (B1 ledger).
			log.Printf("ERROR ai usage record failed merchant_id=%d scenario=%s outcome=%s provider=%s model=%s prompt_tokens=%d completion_tokens=%d total_tokens=%d estimated_cost_cents=%d duration_ms=%d db_error_class=%s",
				merchantID, scenario, outcome, resultProvider(result), resultModel(result), aiResultInt(result, "prompt"), aiResultInt(result, "completion"), aiResultInt(result, "total"), aiResultCost(result), time.Since(start).Milliseconds(), classifyAIUsageRecordError(recErr))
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

// classifyAIUsageRecordError keeps the ERROR log useful for reconciliation
// without copying raw database errors (which can embed SQL or values).
func classifyAIUsageRecordError(err error) string {
	if err == nil {
		return "none"
	}
	text := strings.ToLower(err.Error())
	switch {
	case strings.Contains(text, "deadline"), strings.Contains(text, "timeout"), strings.Contains(text, "timed out"):
		return "timeout"
	case strings.Contains(text, "connection"), strings.Contains(text, "dial"), strings.Contains(text, "broken pipe"), strings.Contains(text, "eof"):
		return "connection"
	case strings.Contains(text, "deadlock"), strings.Contains(text, "lock wait"):
		return "lock_conflict"
	case strings.Contains(text, "duplicate"), strings.Contains(text, "unique"), strings.Contains(text, "constraint"):
		return "constraint"
	case strings.Contains(text, "no such table"), strings.Contains(text, "doesn't exist"), strings.Contains(text, "unknown column"), strings.Contains(text, "no such column"):
		return "schema"
	default:
		return "database_error"
	}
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
