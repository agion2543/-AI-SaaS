package model

import "time"

// PartnerFeedbackTicket is a short-lived, single-use authorization for a
// partner to read one completed order's minimal feedback data (Z-2a).
// Only the SHA-256 hash of the ticket is stored; the plaintext is shown
// to the customer exactly once at issuance and never logged.
type PartnerFeedbackTicket struct {
	BaseModel
	TokenHash  string     `gorm:"size:64;not null;uniqueIndex" json:"-"`
	PartnerID  string     `gorm:"size:64;not null;index" json:"partner_id"`
	MerchantID uint       `gorm:"not null;index:idx_partner_feedback_merchant_order" json:"merchant_id"`
	StoreID    uint       `gorm:"not null;index" json:"store_id"`
	OrderID    uint       `gorm:"not null;index:idx_partner_feedback_merchant_order" json:"order_id"`
	Scope      string     `gorm:"size:40;not null" json:"scope"`
	ExpiresAt  time.Time  `gorm:"not null;index" json:"expires_at"`
	ConsumedAt *time.Time `json:"consumed_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
}

func (PartnerFeedbackTicket) TableName() string { return "partner_feedback_tickets" }
