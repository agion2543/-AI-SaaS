package model

import "time"

// ExperiencePlatform is a merchant-configured destination.
type ExperiencePlatform struct {
	Key      string `json:"key"`
	URL      string `json:"url"`
	LinkType string `json:"link_type,omitempty"`
}

type ExperienceShareConfig struct {
	StoreID    uint                 `gorm:"primaryKey;autoIncrement:false" json:"store_id"`
	MerchantID uint                 `gorm:"not null;index" json:"merchant_id"`
	Enabled    bool                 `gorm:"not null;default:false" json:"enabled"`
	Platforms  []ExperiencePlatform `gorm:"serializer:json;type:text" json:"platforms"`
	// Independent storefront fields (v35, all optional): logo, intro,
	// brand colour and the merchant's original ordering entry link.
	LogoURL       *string   `gorm:"size:1000" json:"logo_url"`
	Intro         *string   `gorm:"size:500" json:"intro"`
	BrandColor    *string   `gorm:"size:16" json:"brand_color"`
	OrderEntryURL *string   `gorm:"size:1000" json:"order_entry_url"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type ExperienceShareEvent struct {
	BaseModel
	MerchantID uint   `gorm:"not null;index" json:"merchant_id"`
	StoreID    uint   `gorm:"not null;index" json:"store_id"`
	EventType  string `gorm:"size:32;not null;index" json:"event_type"`
	Platform   string `gorm:"size:32" json:"platform"`
}
