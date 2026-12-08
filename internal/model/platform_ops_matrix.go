package model

import "time"

// PlatformMatrixEntry is a super-admin manually entered snapshot of a
// store's external platform presence (Douyin/Meituan/etc.). It is never
// scraped or synced in real time: SourceNote records where the operator
// read the numbers and DataDate is the date they describe. Merchant side
// has no entry; data stays isolated per merchant/store.
type PlatformMatrixEntry struct {
	BaseModel
	MerchantID           uint      `gorm:"not null;index" json:"merchant_id"`
	StoreID              uint      `gorm:"not null;uniqueIndex:idx_matrix_store_platform_date,priority:1;index" json:"store_id"`
	Platform             string    `gorm:"size:24;not null;uniqueIndex:idx_matrix_store_platform_date,priority:2;index" json:"platform"`
	AccountName          string    `gorm:"size:120;not null;default:''" json:"account_name"`
	Followers            int64     `gorm:"not null;default:0" json:"followers"`
	Exposure             int64     `gorm:"not null;default:0" json:"exposure"`
	Interactions         int64     `gorm:"not null;default:0" json:"interactions"`
	GroupBuyOrders       int64     `gorm:"not null;default:0" json:"groupbuy_orders"`
	GroupBuyAmountCents  int64     `gorm:"not null;default:0" json:"groupbuy_amount_cents"`
	DataDate             time.Time `gorm:"type:date;not null;uniqueIndex:idx_matrix_store_platform_date,priority:3" json:"data_date"`
	SourceNote           string    `gorm:"size:255;not null;default:''" json:"source_note"`
	EnteredBy            uint      `gorm:"not null;default:0" json:"entered_by"`
	Source               string    `gorm:"-" json:"source"`
}

// ContentScheduleItem is a platform-side monthly content plan / todo for a
// store, maintained by the super-admin (agency-operations groundwork).
type ContentScheduleItem struct {
	BaseModel
	MerchantID  uint      `gorm:"not null;index" json:"merchant_id"`
	StoreID     uint      `gorm:"not null;index" json:"store_id"`
	Title       string    `gorm:"size:160;not null" json:"title"`
	Platform    string    `gorm:"size:24;not null" json:"platform"`
	ContentType string    `gorm:"size:40;not null;default:''" json:"content_type"`
	PlannedDate time.Time `gorm:"type:date;not null;index" json:"planned_date"`
	Status      string    `gorm:"size:20;not null;default:todo;index" json:"status"`
	Note        string    `gorm:"size:500;not null;default:''" json:"note"`
	EnteredBy   uint      `gorm:"not null;default:0" json:"entered_by"`
}
