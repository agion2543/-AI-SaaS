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
	UpdatedAt  time.Time            `json:"updated_at"`
}

type ExperienceShareEvent struct {
	BaseModel
	MerchantID uint   `gorm:"not null;index" json:"merchant_id"`
	StoreID    uint   `gorm:"not null;index" json:"store_id"`
	EventType  string `gorm:"size:32;not null;index" json:"event_type"`
	Platform   string `gorm:"size:32" json:"platform"`
}
