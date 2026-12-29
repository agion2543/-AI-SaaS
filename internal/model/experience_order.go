package model

import "time"

// Mapping paths refer to fields in a merchant's external order payload.
type ExperienceOrderMapping struct {
	Provider     string `json:"provider"`
	OrderRef     string `json:"order_ref"`
	OrderedAt    string `json:"ordered_at"`
	Total        string `json:"total"`
	Items        string `json:"items"`
	ItemName     string `json:"item_name"`
	ItemQuantity string `json:"item_quantity"`
	ItemPrice    string `json:"item_price"`
	ItemAmount   string `json:"item_amount"`
	MoneyUnit    string `json:"money_unit"`
}

type ExperienceOrderConnection struct {
	StoreID    uint                   `gorm:"primaryKey;autoIncrement:false" json:"store_id"`
	MerchantID uint                   `gorm:"not null;index" json:"merchant_id"`
	Mapping    ExperienceOrderMapping `gorm:"serializer:json;type:text" json:"mapping"`
	UpdatedAt  time.Time              `json:"updated_at"`
}

type ExperienceOrderItem struct {
	Name           string `json:"name"`
	Quantity       int64  `json:"quantity"`
	UnitPriceCents int64  `json:"unit_price_cents"`
	AmountCents    int64  `json:"amount_cents"`
}

type ExperienceExternalOrder struct {
	BaseModel
	MerchantID  uint                  `gorm:"not null;uniqueIndex:idx_experience_external_ref" json:"merchant_id"`
	StoreID     uint                  `gorm:"not null;uniqueIndex:idx_experience_external_ref" json:"store_id"`
	Provider    string                `gorm:"size:80;not null;uniqueIndex:idx_experience_external_ref" json:"provider"`
	ExternalRef string                `gorm:"size:120;not null;uniqueIndex:idx_experience_external_ref" json:"external_ref"`
	ShareCode   string                `gorm:"size:64;not null;uniqueIndex" json:"share_code"`
	OrderedAt   time.Time             `gorm:"not null;index" json:"ordered_at"`
	TotalCents  int64                 `gorm:"not null" json:"total_cents"`
	Items       []ExperienceOrderItem `gorm:"serializer:json;type:text" json:"items"`
}
