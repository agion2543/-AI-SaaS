package model

import "time"

// OrderPaymentMarkEvent is one append-only structured fact in a customer
// payment-mark cycle (schema v28). Rows are only inserted and read by
// business code: never updated or deleted, so a rejection reason and the
// cycle that authorised a restricted confirmation stay traceable after
// the order-level projection columns are cleared.
type OrderPaymentMarkEvent struct {
	ID                uint       `gorm:"primaryKey" json:"id"`
	OrderID           uint       `gorm:"not null;uniqueIndex:uk_payment_mark_event_cycle_type,priority:1;index:idx_payment_mark_events_merchant_order,priority:2" json:"order_id"`
	MerchantID        uint       `gorm:"not null;index:idx_payment_mark_events_merchant_order,priority:1" json:"merchant_id"`
	Cycle             uint64     `gorm:"not null;uniqueIndex:uk_payment_mark_event_cycle_type,priority:2;index:idx_payment_mark_events_merchant_order,priority:3" json:"cycle"`
	EventType         string     `gorm:"size:20;not null;uniqueIndex:uk_payment_mark_event_cycle_type,priority:3" json:"event_type"`
	PreviousStatus    string     `gorm:"size:20;not null" json:"previous_status"`
	StatusBefore      string     `gorm:"size:20;not null" json:"status_before"`
	StatusAfter       string     `gorm:"size:20;not null" json:"status_after"`
	AmountCents       int64      `gorm:"not null" json:"amount_cents"`
	ReasonCode        string     `gorm:"size:40;not null;default:''" json:"reason_code"`
	ReasonNote        string     `gorm:"size:120;not null;default:''" json:"reason_note"`
	PaymentDeadlineAt *time.Time `json:"payment_deadline_at"`
	ActorID           uint       `gorm:"not null;default:0" json:"actor_id"`
	ActorRole         string     `gorm:"size:30;not null;default:''" json:"actor_role"`
	Result            string     `gorm:"size:20;not null;default:success" json:"result"`
	CreatedAt         time.Time  `json:"created_at"`
}

func (OrderPaymentMarkEvent) TableName() string {
	return "order_payment_mark_events"
}
