package service

import (
	"errors"
	"fmt"
	"math"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-web-gin-health/internal/model"
)

// MonthlyGoalView is the batch-C minimal operating goal: the owner's
// target for the current Beijing calendar month plus rule-computed
// progress from the system-recorded net amount (same calibre as the
// merchant overview net_cents). Target/progress fields are nil when no
// goal is set; nothing is fabricated.
type MonthlyGoalView struct {
	Month             string   `json:"month"`
	HasGoal           bool     `json:"has_goal"`
	TargetAmountCents *int64   `json:"target_amount_cents"`
	MonthNetCents     int64    `json:"month_net_cents"`
	MonthOrderCount   int64    `json:"month_order_count"`
	ProgressPercent   *float64 `json:"progress_percent"`
	RemainingCents    *int64   `json:"remaining_cents"`
	Source            string   `json:"source"`
	Definition        string   `json:"definition"`
}

const monthlyGoalDefinition = "本月系统记录净额（系统确认交易减系统记录退款）与商家自设目标的对比；系统记录不代表渠道实际到账，也不是利润。"

func monthlyGoalMonth(now time.Time) (month string, startDate, endDate string) {
	local := now.In(beijingTimeZone)
	month = local.Format("2006-01")
	startDate = month + "-01"
	endDate = local.Format("2006-01-02")
	return month, startDate, endDate
}

func (s *MerchantService) monthlyGoalView(merchantID uint, now time.Time) (*MonthlyGoalView, error) {
	if s == nil || s.db == nil || merchantID == 0 {
		return nil, errors.New("经营数据暂不可用")
	}
	month, startDate, endDate := monthlyGoalMonth(now)
	summary, err := s.opsAnalytics(merchantID, OpsAnalyticsFilter{
		Period: "custom", StoreID: 0, StartDate: startDate, EndDate: endDate,
	})
	if err != nil {
		return nil, err
	}
	view := &MonthlyGoalView{
		Month:           month,
		MonthNetCents:   summary.NetCents,
		MonthOrderCount: summary.OrderCount,
		Source:          EvidenceSystemRecorded,
		Definition:      monthlyGoalDefinition,
	}
	var goal model.MerchantMonthlyGoal
	err = s.db.Where("merchant_id = ? AND goal_month = ?", merchantID, month).First(&goal).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return view, nil
	}
	if err != nil {
		return nil, err
	}
	if goal.TargetAmountCents <= 0 {
		return view, nil
	}
	target := goal.TargetAmountCents
	remaining := target - summary.NetCents
	if remaining < 0 {
		remaining = 0
	}
	progress := math.Round(float64(summary.NetCents)/float64(target)*1000) / 10
	view.HasGoal = true
	view.TargetAmountCents = &target
	view.RemainingCents = &remaining
	view.ProgressPercent = &progress
	return view, nil
}

// GetMonthlyGoal returns the current month goal view for the merchant
// from login context. Callers enforce the owner-only role.
func (s *MerchantService) GetMonthlyGoal(merchantID uint) (*MonthlyGoalView, error) {
	return s.monthlyGoalView(merchantID, time.Now())
}

// SetMonthlyGoal upserts the current month target (cents). Only the
// merchant owner reaches this; the controller rejects staff.
func (s *MerchantService) SetMonthlyGoal(merchantID uint, targetAmountCents int64, actor AuditActor) (*MonthlyGoalView, error) {
	if s == nil || s.db == nil || merchantID == 0 {
		return nil, errors.New("经营数据暂不可用")
	}
	if targetAmountCents <= 0 || targetAmountCents > 100000000000 {
		return nil, errors.New("目标金额须大于 0")
	}
	month, _, _ := monthlyGoalMonth(time.Now())
	entry := model.MerchantMonthlyGoal{
		MerchantID:        merchantID,
		GoalMonth:         month,
		TargetAmountCents: targetAmountCents,
		CreatedBy:         actor.ID,
		UpdatedBy:         actor.ID,
	}
	if err := s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "merchant_id"}, {Name: "goal_month"}},
		DoUpdates: clause.AssignmentColumns([]string{"target_amount_cents", "updated_by", "updated_at"}),
	}).Create(&entry).Error; err != nil {
		return nil, err
	}
	return s.monthlyGoalView(merchantID, time.Now())
}

// ClearMonthlyGoal removes the current month target.
func (s *MerchantService) ClearMonthlyGoal(merchantID uint) (*MonthlyGoalView, error) {
	if s == nil || s.db == nil || merchantID == 0 {
		return nil, errors.New("经营数据暂不可用")
	}
	month, _, _ := monthlyGoalMonth(time.Now())
	if err := s.db.Where("merchant_id = ? AND goal_month = ?", merchantID, month).
		Delete(&model.MerchantMonthlyGoal{}).Error; err != nil {
		return nil, err
	}
	return s.monthlyGoalView(merchantID, time.Now())
}

// monthlyGoalFactLine renders the goal as one rule-computed fact line
// for the AI chat prompt. The model only summarises these numbers.
func (s *MerchantService) monthlyGoalFactLine(merchantID uint, now time.Time) string {
	view, err := s.monthlyGoalView(merchantID, now)
	if err != nil || view == nil {
		return "本月经营目标：目标数据暂时无法读取，不得推测目标或进度。"
	}
	if !view.HasGoal {
		return fmt.Sprintf("本月经营目标：商家尚未设置本月目标；本月系统记录净额 %s（%d 单），不得编造完成百分比。",
			formatFen(view.MonthNetCents), view.MonthOrderCount)
	}
	return fmt.Sprintf("本月经营目标：目标 %s，本月系统记录净额 %s（%d 单），完成进度 %.1f%%，还差 %s。目标为商家自设参考值，进度按系统记录净额计算，不代表渠道实际到账。",
		formatFen(*view.TargetAmountCents), formatFen(view.MonthNetCents), view.MonthOrderCount,
		*view.ProgressPercent, formatFen(*view.RemainingCents))
}
