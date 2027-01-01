package model

import "time"

// ExperiencePlatform is a merchant-configured destination.
type ExperiencePlatform struct {
	Key      string `json:"key"`
	URL      string `json:"url"`
	LinkType string `json:"link_type,omitempty"`
}

// ExperienceEntry is one merchant-configured hub entry on the customer
// page (group-buy, WeChat, membership, WiFi, ordering). URL entries use
// URL; WeChat may carry a QR ImageURL; WiFi carries display Text.
type ExperienceEntry struct {
	Key      string `json:"key"`
	URL      string `json:"url,omitempty"`
	ImageURL string `json:"image_url,omitempty"`
	Text     string `json:"text,omitempty"`
}

type ExperienceShareConfig struct {
	StoreID    uint                 `gorm:"primaryKey;autoIncrement:false" json:"store_id"`
	MerchantID uint                 `gorm:"not null;index" json:"merchant_id"`
	Enabled    bool                 `gorm:"not null;default:false" json:"enabled"`
	Platforms  []ExperiencePlatform `gorm:"serializer:json;type:text" json:"platforms"`
	// Independent storefront fields (v35, all optional): logo, intro,
	// brand colour and the merchant's original ordering entry link.
	LogoURL       *string `gorm:"size:1000" json:"logo_url"`
	Intro         *string `gorm:"size:500" json:"intro"`
	BrandColor    *string `gorm:"size:16" json:"brand_color"`
	OrderEntryURL *string `gorm:"size:1000" json:"order_entry_url"`
	// Multi-entry hub + claimable coupon offer (v36).
	Entries         []ExperienceEntry `gorm:"serializer:json;type:text" json:"entries"`
	CouponEnabled   bool              `gorm:"not null;default:false" json:"coupon_enabled"`
	CouponTitle     *string           `gorm:"size:120" json:"coupon_title"`
	CouponAmount    *int64            `json:"coupon_amount"`
	CouponThreshold *int64            `json:"coupon_threshold"`
	CouponValidDays *int              `json:"coupon_valid_days"`
	UpdatedAt       time.Time         `json:"updated_at"`
}

type ExperienceShareEvent struct {
	BaseModel
	MerchantID uint   `gorm:"not null;index" json:"merchant_id"`
	StoreID    uint   `gorm:"not null;index" json:"store_id"`
	EventType  string `gorm:"size:32;not null;index" json:"event_type"`
	Platform   string `gorm:"size:32" json:"platform"`
}

// ExperienceFeedback is a private customer-to-store message. It is a
// communication channel only and never intercepts public reviews.
type ExperienceFeedback struct {
	BaseModel
	MerchantID  uint       `gorm:"not null;index" json:"merchant_id"`
	StoreID     uint       `gorm:"not null;index" json:"store_id"`
	Category    string     `gorm:"size:32;not null" json:"category"`
	Content     string     `gorm:"type:text;not null" json:"content"`
	Phone       string     `gorm:"size:20" json:"phone"`
	Source      string     `gorm:"size:16;not null;default:table" json:"source"`
	Status      string     `gorm:"size:16;not null;default:pending;index" json:"status"`
	HandlerNote *string    `gorm:"size:500" json:"handler_note"`
	HandledAt   *time.Time `json:"handled_at"`
}
