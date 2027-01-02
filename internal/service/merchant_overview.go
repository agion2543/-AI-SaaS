package service

import (
	"errors"
	"time"

	"go-web-gin-health/internal/model"
)

// MerchantOverview is the daily cockpit summary: P0-graded core metrics for
// the selected store/date, a light 7-day trend, current operations state and
// real reminders only. No inventory source exists, so no inventory warning
// is fabricated. Finance figures come from opsAnalytics (backend), never
// from frontend arithmetic.
type MerchantOverview struct {
	Summary     *OpsAnalytics      `json:"summary"`
	Trend       []OpsAnalyticsDay  `json:"trend"`
	Operations  OverviewOperations `json:"operations"`
	Reminders   []OverviewReminder `json:"reminders"`
	Recent      []OverviewRecent   `json:"recent"`
	UpdatedAt   string             `json:"updated_at"`
	Definitions map[string]string  `json:"definitions"`
}

type OverviewOperations struct {
	TablesInUse        int   `json:"tables_in_use"`
	TablesTotal        int   `json:"tables_total"`
	TablesAttention    int   `json:"tables_attention"`
	PendingOrders      int64 `json:"pending_orders"`
	PaymentConfirming  int64 `json:"payment_confirming"`
	AwaitingAcceptance int64 `json:"awaiting_acceptance"`
}

type OverviewReminder struct {
	Key     string `json:"key"`
	Title   string `json:"title"`
	Count   int64  `json:"count"`
	Detail  string `json:"detail"`
	Target  string `json:"target"` // orders | finance | payment | tables
}

type OverviewRecent struct {
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Time   string `json:"time"`
	Target string `json:"target"`
}

func (s *MerchantService) MerchantOverview(merchantID uint, f OpsAnalyticsFilter) (*MerchantOverview, error) {
	if s == nil || s.db == nil || merchantID == 0 {
		return nil, errors.New("经营数据暂不可用")
	}
	if err := s.validateOpsStore(merchantID, f.StoreID); err != nil {
		return nil, err
	}
	summary, err := s.opsAnalytics(merchantID, f)
	if err != nil {
		return nil, err
	}
	// Trend: multi-day ranges (custom/week/month, e.g. the mobile 经营数据
	// page's 近7天/近30天/自定义) return the full selected range day by day so
	// every bar reconciles with the summary; single-day today/yesterday keep
	// the 7 days ending at the selected day.
	trend := summary.Daily
	if summary.Period == "today" || summary.Period == "yesterday" {
		endDay, err := time.ParseInLocation("2006-01-02", summary.EndDate, beijingTimeZone)
		if err != nil {
			return nil, err
		}
		trendRes, err := s.opsAnalytics(merchantID, OpsAnalyticsFilter{
			Period: "custom", StoreID: f.StoreID,
			StartDate: endDay.AddDate(0, 0, -6).Format("2006-01-02"),
			EndDate:   summary.EndDate,
		})
		if err != nil {
			return nil, err
		}
		trend = trendRes.Daily
	}

	ops := OverviewOperations{}
	countOrders := func(statuses ...string) (int64, error) {
		q := s.db.Model(&model.Order{}).Where("merchant_id = ? AND status IN ?", merchantID, statuses)
		if f.StoreID != 0 {
			q = q.Where("store_id = ?", f.StoreID)
		}
		var n int64
		err := q.Count(&n).Error
		return n, err
	}
	if ops.PaymentConfirming, err = countOrders("payment_confirming"); err != nil {
		return nil, err
	}
	if ops.AwaitingAcceptance, err = countOrders("submitted", "received"); err != nil {
		return nil, err
	}
	paymentIssues, err := countOrders("pending", "failed")
	if err != nil {
		return nil, err
	}
	ops.PendingOrders = ops.PaymentConfirming + ops.AwaitingAcceptance

	// Tables: reuse the table-board service per store, summary only.
	var storeIDs []uint
	sq := s.db.Model(&model.Store{}).Where("merchant_id = ?", merchantID)
	if f.StoreID != 0 {
		sq = sq.Where("id = ?", f.StoreID)
	}
	if err := sq.Pluck("id", &storeIDs).Error; err != nil {
		return nil, err
	}
	boardSvc := NewTableOrderingService(s.db, nil)
	for _, storeID := range storeIDs {
		board, err := boardSvc.MerchantTableBoard(merchantID, storeID)
		if err != nil {
			return nil, err
		}
		ops.TablesTotal += board.TableCount
		ops.TablesInUse += board.TableCount - board.Counts[TableBoardStatusAvailable]
		for _, t := range board.Tables {
			if t.Attention {
				ops.TablesAttention++
			}
		}
	}

	reminders := []OverviewReminder{}
	if ops.PaymentConfirming > 0 {
		reminders = append(reminders, OverviewReminder{Key: "payment_confirming", Title: "待确认收款", Count: ops.PaymentConfirming, Detail: "顾客已标记付款，请核对到账后确认", Target: "orders"})
	}
	if ops.AwaitingAcceptance > 0 {
		reminders = append(reminders, OverviewReminder{Key: "awaiting_acceptance", Title: "待接单", Count: ops.AwaitingAcceptance, Detail: "尽快接单，避免顾客久等", Target: "orders"})
	}
	if paymentIssues > 0 {
		reminders = append(reminders, OverviewReminder{Key: "payment_issue", Title: "支付未完成", Count: paymentIssues, Detail: "待支付或支付失败，不计入系统确认交易", Target: "orders"})
	}
	if summary.RefundCount > 0 {
		reminders = append(reminders, OverviewReminder{Key: "refunds", Title: "所选周期系统记录退款", Count: summary.RefundCount, Detail: "查看退款来源与原因", Target: "finance"})
	}
	var payCfg model.MerchantPaymentConfig
	if err := s.db.Where("merchant_id = ?", merchantID).First(&payCfg).Error; err != nil || payCfg.AuditStatus != "approved" {
		reminders = append(reminders, OverviewReminder{Key: "payment_config", Title: "收款配置待完善", Count: 1, Detail: "收款配置未审核通过会影响收款核对", Target: "payment"})
	}

	// Recent important records only (actionable or completed orders), max 5.
	recent := []OverviewRecent{}
	rq := s.db.Model(&model.Order{}).Where("merchant_id = ? AND status IN ?", merchantID,
		[]string{"payment_confirming", "submitted", "received", "completed"})
	if f.StoreID != 0 {
		rq = rq.Where("store_id = ?", f.StoreID)
	}
	var recentOrders []model.Order
	if err := rq.Order("created_at DESC").Limit(5).Find(&recentOrders).Error; err != nil {
		return nil, err
	}
	statusLabel := map[string]string{"payment_confirming": "待确认收款", "submitted": "已提交", "received": "待接单", "completed": "已完成"}
	for _, o := range recentOrders {
		recent = append(recent, OverviewRecent{
			Title: statusLabel[o.Status], Detail: o.OrderNo,
			Time: o.CreatedAt.In(beijingTimeZone).Format("01-02 15:04"), Target: "orders",
		})
	}

	return &MerchantOverview{
		Summary: summary, Trend: trend, Operations: ops, Reminders: reminders, Recent: recent,
		UpdatedAt:   time.Now().In(beijingTimeZone).Format("2006-01-02 15:04:05"),
		Definitions: summary.Definitions,
	}, nil
}
