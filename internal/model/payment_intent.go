package model

import "time"

// Dynamic payment infrastructure (schema v25). These tables prepare the
// merchant-own-merchant-account dynamic payment path for both customer
// orders and platform subscription orders. They do not move money: until a
// real merchant account, certificates and an HTTPS callback domain exist,
// every channel stays disabled and the static-QR manual-confirm flow remains
// the fallback. The platform never collects or re-settles funds.

const (
	PaymentChannelWechat = "wechat"
	PaymentChannelAlipay = "alipay"

	PaymentOwnerMerchant = "merchant" // customer money goes to the merchant's own account
	PaymentOwnerPlatform = "platform" // subscription money goes to the platform's own account

	PaymentAuthPending    = "pending"
	PaymentAuthAuthorized = "authorized"
	PaymentAuthRevoked    = "revoked"

	PaymentIntentCreated    = "created"
	PaymentIntentProcessing = "processing"
	PaymentIntentSucceeded  = "succeeded"
	PaymentIntentFailed     = "failed"
	PaymentIntentClosed     = "closed"
	PaymentIntentExpired    = "expired"
	PaymentIntentUnknown    = "unknown" // callback/query result not yet verified
)

// MerchantPaymentChannel is one owner's own merchant-account configuration
// for one channel. Secrets are stored AES-GCM encrypted (utils.EncryptString)
// and never returned by any API; only masked presence flags are exposed.
type MerchantPaymentChannel struct {
	BaseModel
	OwnerType            string     `gorm:"size:20;not null;default:merchant;uniqueIndex:idx_pay_channel_owner" json:"owner_type"`
	MerchantID           *uint      `gorm:"uniqueIndex:idx_pay_channel_owner" json:"merchant_id,omitempty"`
	Channel              string     `gorm:"size:20;not null;uniqueIndex:idx_pay_channel_owner" json:"channel"`
	MchID                string     `gorm:"size:64" json:"mch_id"`
	AppID                string     `gorm:"size:64" json:"app_id"`
	CertSerialNo         string     `gorm:"size:128" json:"cert_serial_no"`
	APIKeyEncrypted      string     `gorm:"type:text" json:"-"`
	PrivateKeyEncrypted  string     `gorm:"type:text" json:"-"`
	PlatformKeyEncrypted string     `gorm:"type:text" json:"-"`
	NotifyURL            string     `gorm:"size:500" json:"notify_url"`
	FeeRateBps           int        `gorm:"default:0" json:"fee_rate_bps"`
	AuthStatus           string     `gorm:"size:20;not null;default:pending;index" json:"auth_status"`
	Enabled              bool       `gorm:"default:false" json:"enabled"`
	AuthorizedAt         *time.Time `json:"authorized_at,omitempty"`
	LastCallbackAt       *time.Time `json:"last_callback_at,omitempty"`
	LastReconciledAt     *time.Time `json:"last_reconciled_at,omitempty"`
}

func (MerchantPaymentChannel) TableName() string { return "merchant_payment_channels" }

// PaymentIntent is the independent payment order / attempt record. One
// business order may have several attempts over time, but at most one
// non-terminal attempt; retries create a new attempt after the previous one
// reaches a terminal state. Amount is frozen from the order at creation.
type PaymentIntent struct {
	BaseModel
	PaymentNo       string     `gorm:"size:64;not null;uniqueIndex" json:"payment_no"`
	OrderID         uint       `gorm:"not null;index" json:"order_id"`
	OrderNo         string     `gorm:"size:50;not null;index" json:"order_no"`
	OrderType       string     `gorm:"size:40;not null;index" json:"order_type"`
	OwnerType       string     `gorm:"size:20;not null;index" json:"owner_type"`
	MerchantID      *uint      `gorm:"index" json:"merchant_id,omitempty"`
	ChannelConfigID *uint      `gorm:"index" json:"channel_config_id,omitempty"`
	Channel         string     `gorm:"size:20;not null;index" json:"channel"`
	MchID           string     `gorm:"size:64" json:"mch_id"`
	AmountCents     int64      `gorm:"not null" json:"amount_cents"`
	Status          string     `gorm:"size:20;not null;default:created;index" json:"status"`
	IdempotencyKey  string     `gorm:"size:120;not null;uniqueIndex" json:"idempotency_key"`
	ChannelTradeNo  string     `gorm:"size:128;index" json:"channel_trade_no"`
	ExpiresAt       *time.Time `json:"expires_at,omitempty"`
	PaidAt          *time.Time `json:"paid_at,omitempty"`
	CallbackCount   int        `gorm:"default:0" json:"callback_count"`
	QueryCount      int        `gorm:"default:0" json:"query_count"`
	LastError       string     `gorm:"size:500" json:"last_error,omitempty"`
}

func (PaymentIntent) TableName() string { return "payment_intents" }

// PaymentIntentTerminal reports whether no further transition is allowed.
func PaymentIntentTerminal(status string) bool {
	switch status {
	case PaymentIntentSucceeded, PaymentIntentFailed, PaymentIntentClosed, PaymentIntentExpired:
		return true
	}
	return false
}

// ValidPaymentIntentTransition is the payment-attempt state machine.
// succeeded is reachable only from processing/unknown (i.e. after a verified
// callback or active query), never directly from created.
func ValidPaymentIntentTransition(from, to string) bool {
	if from == to {
		return true // idempotent re-delivery
	}
	switch from {
	case PaymentIntentCreated:
		return to == PaymentIntentProcessing || to == PaymentIntentClosed || to == PaymentIntentExpired || to == PaymentIntentFailed
	case PaymentIntentProcessing:
		return to == PaymentIntentSucceeded || to == PaymentIntentFailed || to == PaymentIntentClosed || to == PaymentIntentExpired || to == PaymentIntentUnknown
	case PaymentIntentUnknown:
		return to == PaymentIntentSucceeded || to == PaymentIntentFailed || to == PaymentIntentClosed
	}
	return false
}
