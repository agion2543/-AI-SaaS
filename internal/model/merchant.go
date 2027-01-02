package model

import "time"

type Merchant struct {
	BaseModel
	Name                    string        `gorm:"size:120;uniqueIndex" json:"name"`
	ContactPhone            string        `gorm:"size:30" json:"contact_phone"`
	ContactEmail            string        `gorm:"size:120" json:"contact_email"`
	Status                  string        `gorm:"size:20;default:pending" json:"status"`
	SubscriptionPlan        string        `gorm:"size:40;default:none" json:"subscription_plan"`
	SubscriptionStatus      string        `gorm:"size:20;default:inactive;index" json:"subscription_status"`
	SubscriptionExpiredAt   *time.Time    `json:"subscription_expired_at"`
	SubscriptionNote        string        `gorm:"size:255" json:"subscription_note"`
	SubscriptionPlanID      *uint         `gorm:"index" json:"subscription_plan_id"`
	MerchantPlan            *MerchantPlan `gorm:"foreignKey:SubscriptionPlanID" json:"merchant_plan,omitempty"`
	SubscriptionExpireAt    *time.Time    `json:"subscription_expire_at"`
	SubscriptionPauseReason string        `gorm:"size:255" json:"subscription_pause_reason,omitempty"`
	SubscriptionPausedAt    *time.Time    `json:"subscription_paused_at,omitempty"`
	// Onboarding review (v17): a rejected merchant stays status=pending
	// with a non-empty ReviewReason and a non-NULL ReviewedAt; resubmission
	// clears all three columns back to a clean pending state.
	ReviewReason string     `gorm:"size:255" json:"review_reason"`
	ReviewedBy   uint       `json:"reviewed_by"`
	ReviewedAt   *time.Time `json:"reviewed_at"`
}

const (
	MerchantSubscriptionStatusFree = "free"
	MerchantBasicFreePlanName      = "基础免费版"
	MerchantZhongcaokaPlanName     = "种草卡独立版"
	// ZhongcaokaTrialDays is the free trial for a newly registered
	// independent 种草卡 merchant. After it ends without a paid
	// subscription the customer share page pauses (thanks page) while
	// merchant configuration is retained for renewal.
	ZhongcaokaTrialDays = 14
)

// IsBasicFree reports the self-service basic entitlement. It is deliberately
// separate from a paid subscription: there is no expiry and it never unlocks
// growth features by itself.
func (m Merchant) IsBasicFree() bool {
	return m.Status == "active" && m.SubscriptionStatus == MerchantSubscriptionStatusFree && m.SubscriptionPlan != MerchantZhongcaokaPlanName
}

// IsZhongcaokaOnly: independent 种草卡 product line (评价宣传获客 only).
// Same account/store/product/customer base as 商擎; plan name is the marker,
// upgrading to a growth plan keeps all data and unlocks ordering/AI.
func (m Merchant) IsZhongcaokaOnly() bool {
	return m.Status == "active" && m.SubscriptionPlan == MerchantZhongcaokaPlanName
}

// ZhongcaokaAccessAt reports trial/subscription access for the
// independent product line: "trial" (free, before expiry), "active"
// (paid or legacy account without an expiry), "expired" (trial or
// subscription ended) or "not_applicable" for 商擎 merchants.
func (m Merchant) ZhongcaokaAccessAt(now time.Time) string {
	if !m.IsZhongcaokaOnly() {
		return "not_applicable"
	}
	expireAt := m.SubscriptionExpireAt
	if expireAt == nil {
		expireAt = m.SubscriptionExpiredAt
	}
	if expireAt == nil {
		return "active"
	}
	if !expireAt.After(now) {
		return "expired"
	}
	if m.SubscriptionStatus == MerchantSubscriptionStatusFree {
		return "trial"
	}
	return "active"
}

func (m Merchant) ZhongcaokaPausedAt(now time.Time) bool {
	return m.ZhongcaokaAccessAt(now) == "expired"
}

func (m Merchant) ProductLine() string {
	if m.IsZhongcaokaOnly() {
		return "zhongcaoka"
	}
	return "shangqing"
}
func (m Merchant) HasActiveSubscriptionAt(now time.Time) bool {
	if m.SubscriptionStatus != "active" {
		return false
	}

	expireAt := m.SubscriptionExpireAt
	if expireAt == nil {
		expireAt = m.SubscriptionExpiredAt
	}
	return expireAt != nil && expireAt.After(now)
}

type MerchantPlan struct {
	BaseModel
	Name         string `gorm:"size:80;not null" json:"name"`
	PriceCents   int64  `gorm:"not null" json:"price_cents"`
	DurationDays int    `gorm:"not null" json:"duration_days"`
	Sort         int    `gorm:"default:0" json:"sort"`
}

type MerchantPaymentConfig struct {
	BaseModel
	MerchantID  uint     `gorm:"uniqueIndex" json:"merchant_id"`
	Merchant    Merchant `json:"merchant,omitempty"`
	Channel     string   `gorm:"size:30;default:alipay" json:"channel"`
	Mode        string   `gorm:"size:30;default:direct" json:"mode"`
	AccountName string   `gorm:"size:120" json:"account_name"`
	// AccountType declares whether the receiving code is a personal
	// account or a merchant (business) account: personal | merchant.
	// Empty only on rows saved before schema v33; new saves require it.
	AccountType  string `gorm:"size:20;not null;default:''" json:"account_type"`
	AccountNo    string `gorm:"size:120" json:"account_no"`
	AlipayQRCode string `gorm:"size:1000" json:"alipay_qr_code"`
	WechatQRCode string `gorm:"size:1000" json:"wechat_qr_code"`
	AppID        string `gorm:"size:120" json:"app_id"`
	Status       string `gorm:"size:20;default:disabled;index" json:"status"`
	AuditStatus  string `gorm:"size:20;default:pending;index" json:"audit_status"`
	AuditRemark  string `gorm:"size:255" json:"audit_remark"`
	ContactPhone string `gorm:"size:30" json:"contact_phone"`
	Remark       string `gorm:"size:255" json:"remark"`
}

type MerchantSettlement struct {
	BaseModel
	MerchantID            uint       `gorm:"index;not null" json:"merchant_id"`
	Merchant              Merchant   `json:"merchant,omitempty"`
	SettlementPeriodStart *time.Time `json:"settlement_period_start"`
	SettlementPeriodEnd   *time.Time `json:"settlement_period_end"`
	OrderCount            int        `gorm:"default:0" json:"order_count"`
	TotalAmountCents      int64      `gorm:"default:0" json:"total_amount_cents"`
	RefundAmountCents     int64      `gorm:"default:0" json:"refund_amount_cents"`
	NetAmountCents        int64      `gorm:"default:0" json:"net_amount_cents"`
	Status                string     `gorm:"size:20;default:pending;index" json:"status"`
	PaidAt                *time.Time `json:"paid_at"`
	Remark                string     `gorm:"size:255" json:"remark"`
}

type MerchantFollowUp struct {
	BaseModel
	MerchantID   uint       `gorm:"index;not null" json:"merchant_id"`
	Merchant     Merchant   `json:"merchant,omitempty"`
	Type         string     `gorm:"size:30;default:risk;index" json:"type"`
	Priority     string     `gorm:"size:20;default:normal;index" json:"priority"`
	Status       string     `gorm:"size:20;default:open;index" json:"status"`
	Content      string     `gorm:"size:1000" json:"content"`
	Source       string     `gorm:"size:40;index" json:"source"`
	SourceID     uint       `gorm:"index" json:"source_id"`
	OrderID      *uint      `gorm:"index" json:"order_id"`
	OrderNo      string     `gorm:"size:60;index" json:"order_no"`
	NextFollowAt *time.Time `json:"next_follow_at"`
	OperatorID   uint       `gorm:"index" json:"operator_id"`
	OperatorRole string     `gorm:"size:30" json:"operator_role"`
}

// SupportTicket is a lightweight merchant→platform service request (v18).
// Only the latest super-admin reply is kept inline (Reply / RepliedBy /
// RepliedAt): there is no replies table and no multi-round conversation,
// so a merchant follow-up question needs a new ticket and an overwritten
// reply is no longer visible on the ticket row. The status machine is
// open → in_progress → resolved → closed (open may jump straight to
// resolved/closed; resolved may reopen to in_progress); only a super-admin
// may change the status, a merchant may not. Category is one of
// order/payment/subscription/store/account/other; there is no priority —
// tickets are handled first-come first-served by submission time.
type SupportTicket struct {
	BaseModel
	MerchantID uint       `gorm:"index;not null" json:"merchant_id"`
	Merchant   Merchant   `json:"merchant,omitempty"`
	Title      string     `gorm:"size:120;not null" json:"title"`
	Content    string     `gorm:"size:1000;not null" json:"content"`
	Category   string     `gorm:"size:30;not null" json:"category"`
	Status     string     `gorm:"size:20;default:open;index" json:"status"`
	Reply      string     `gorm:"size:1000" json:"reply"`
	RepliedBy  uint       `json:"replied_by"`
	RepliedAt  *time.Time `json:"replied_at"`
}
