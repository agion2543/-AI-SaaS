package model

import "time"

// MerchantAnalyticsDedupe is the atomic dedupe guard for exposure-type
// merchant analytics events (schema v23). DedupeKey is the primary key:
// merchant/event/source/Beijing-day, so concurrent duplicate impressions
// collapse on insert instead of racing a check-then-write.
type MerchantAnalyticsDedupe struct {
	DedupeKey  string    `gorm:"size:191;primaryKey" json:"dedupe_key"`
	MerchantID uint      `gorm:"index;not null" json:"merchant_id"`
	Event      string    `gorm:"size:60;not null" json:"event"`
	Source     string    `gorm:"size:80;not null" json:"source"`
	Day        time.Time `gorm:"type:date;not null" json:"day"`
	CreatedAt  time.Time `json:"created_at"`
}

func (MerchantAnalyticsDedupe) TableName() string { return "merchant_analytics_dedupe" }
