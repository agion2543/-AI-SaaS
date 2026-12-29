package model

// MerchantMonthlyGoal is the merchant owner's own monthly operating
// target (batch C minimal): one target amount in cents per merchant per
// calendar month (Beijing). It is a merchant-set reference value only;
// progress is computed from system-recorded net amount and never implies
// channel arrival or profit.
type MerchantMonthlyGoal struct {
	BaseModel
	MerchantID        uint   `gorm:"not null;uniqueIndex:uk_merchant_monthly_goals_scope,priority:1;index:idx_merchant_monthly_goals_merchant" json:"merchant_id"`
	GoalMonth         string `gorm:"size:7;not null;uniqueIndex:uk_merchant_monthly_goals_scope,priority:2" json:"goal_month"`
	TargetAmountCents int64  `gorm:"not null;default:0" json:"target_amount_cents"`
	CreatedBy         uint   `gorm:"not null;default:0" json:"created_by"`
	UpdatedBy         uint   `gorm:"not null;default:0" json:"updated_by"`
}

func (MerchantMonthlyGoal) TableName() string { return "merchant_monthly_goals" }
