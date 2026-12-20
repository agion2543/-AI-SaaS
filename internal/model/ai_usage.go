package model

import "time"

type MerchantAIUsageLog struct {
	BaseModel
	MerchantID uint     `gorm:"index;not null;uniqueIndex:uk_ai_usage_idempotency,priority:1" json:"merchant_id"`
	Merchant   Merchant `json:"merchant,omitempty"`
	UserID     *uint    `gorm:"index;uniqueIndex:uk_ai_usage_idempotency,priority:2" json:"user_id"`
	// StoreID 为调用归属门店；自 2026-11-28 起写入时解析商家的默认门店
	// （最早创建且在用的那家，见 MerchantService.defaultStoreID），
	// 商家无门店时仍为 NULL，按门店统计时归入“未指定门店”，不虚构归属。
	// 历史行（2026-11-28 前写入）的 NULL 保持原样，不回填。
	StoreID          *uint  `gorm:"index" json:"store_id"`
	Scenario         string `gorm:"size:120;uniqueIndex:uk_ai_usage_idempotency,priority:3" json:"scenario"`
	Model            string `gorm:"size:120" json:"model"`
	Provider         string `gorm:"size:80" json:"provider"`
	Fallback         bool   `gorm:"default:false" json:"fallback"`
	Success          bool   `json:"success"`
	Error            string `gorm:"size:500" json:"error"`
	DurationMS       int    `gorm:"default:0" json:"duration_ms"`
	PromptTokens     int    `gorm:"default:0" json:"prompt_tokens"`
	CompletionTokens int    `gorm:"default:0" json:"completion_tokens"`
	// CachedTokens 为命中缓存的输入 Token 数（供应商返回时才有，无则为 0），
	// 估算成本按缓存单价单独计，与输入 Token 分开。
	CachedTokens       int       `gorm:"default:0" json:"cached_tokens"`
	TotalTokens        int       `gorm:"default:0" json:"total_tokens"`
	EstimatedCostCents int64     `gorm:"default:0" json:"estimated_cost_cents"`
	UsedAt             time.Time `gorm:"index" json:"used_at"`
	// AI request idempotency (schema v29): nullable so historical rows
	// keep NULL request keys and coexist under the unique index.
	RequestKey  *string `gorm:"size:64;uniqueIndex:uk_ai_usage_idempotency,priority:4" json:"-"`
	ContentHash *string `gorm:"type:char(64)" json:"-"`
	Status      *string `gorm:"size:16" json:"-"`
	ResultText  *string `gorm:"type:text" json:"-"`
}
