package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go-web-gin-health/internal/model"
)

// AI 后台异常分析与建议效果复盘（增长版）。
//
// 口径红线：
// - 所有数字来自系统记录的真实订单/退款/商品明细/顾客档案，按冻结交易
//   口径（paid_at 不为空且金额大于 0）统计；
// - 异常判定与可能原因是规则统计/规则推断，不是模型结论，逐项标注
//   analysis_source=规则统计，可能原因需商家自行核对；
// - 模型只在商家主动点击“生成解释”时尝试调用，走既有门禁
//   （紧急开关 → 商家预算 → 超额策略 → 日配额）与用量记录；无模型、
//   门禁拒绝或配额用尽时返回模板解释并标注模板兜底，不记用量；
// - 本接口只读：不自动改价、不自动发消息、不生成评价、不承诺获客；
// - 免费版在中间件与服务层双重拦截，只保留 basic-diagnostics 的
//   聚合人数钩子，本接口不返回任何顾客名单或手机号。

const (
	// EvidenceRuleStats 规则统计：按固定规则对系统记录聚合判定。
	EvidenceRuleStats = "规则统计"
	// EvidenceModelExplanation 模型解释：模型基于系统记录汇总生成的解释。
	EvidenceModelExplanation = "模型解释"
)

// OpsAnomalyItem 是一项异常的规则统计结论。
type OpsAnomalyItem struct {
	Key            string   `json:"key"`
	Title          string   `json:"title"`
	Severity       string   `json:"severity"` // none | low | medium | high
	SeverityName   string   `json:"severity_name"`
	Current        int64    `json:"current"`
	Previous       int64    `json:"previous"`
	Delta          int64    `json:"delta"`
	Unit           string   `json:"unit"`
	Evidence       string   `json:"evidence"`
	PossibleCauses []string `json:"possible_causes"`
	NextAction     string   `json:"next_action"`
	Source         string   `json:"source"`
	AnalysisSource string   `json:"analysis_source"`
}

// OpsSuggestionReview 是一条已执行建议的执行后效果复盘。执行前后数字是
// 系统记录的同口径对比，只能说明同期变化，不能证明因果；效果备注是
// 商家自填，与系统数字分开标注。
type OpsSuggestionReview struct {
	ID               uint       `json:"id"`
	Title            string     `json:"title"`
	Source           string     `json:"source"`
	ExecutedAt       *time.Time `json:"executed_at"`
	EffectNote       string     `json:"effect_note"`
	EffectNoteSource string     `json:"effect_note_source"`
	BeforeOrderCount int64      `json:"before_order_count"`
	AfterOrderCount  int64      `json:"after_order_count"`
	BeforeNetCents   int64      `json:"before_net_amount_cents"`
	AfterNetCents    int64      `json:"after_net_amount_cents"`
	ObservationDays  int        `json:"observation_days"`
	Verdict          string     `json:"verdict"` // observing | improved | flat_or_down | insufficient_data
	VerdictName      string     `json:"verdict_name"`
	MetricsSource    string     `json:"metrics_source"`
	AnalysisSource   string     `json:"analysis_source"`
}

// OpsAnomalyExplanation 是异常解释：模型生成或模板兜底，二选一并标注。
type OpsAnomalyExplanation struct {
	Text        string `json:"text"`
	GeneratedBy string `json:"generated_by"` // ai | template
	Fallback    bool   `json:"fallback"`
	Source      string `json:"source"`
}

// OpsAnomalyReview 是异常分析与建议复盘的聚合结果。
type OpsAnomalyReview struct {
	MerchantID        uint                  `json:"merchant_id"`
	AsOfDate          string                `json:"as_of_date"`
	WindowDays        int                   `json:"window_days"`
	Anomalies         []OpsAnomalyItem      `json:"anomalies"`
	SuggestionReviews []OpsSuggestionReview `json:"suggestion_reviews"`
	Explanation       OpsAnomalyExplanation `json:"explanation"`
	Source            string                `json:"source"`
	AnalysisSource    string                `json:"analysis_source"`
	Note              string                `json:"note"`
}

func opsSeverityName(severity string) string {
	switch severity {
	case "high":
		return "需尽快处理"
	case "medium":
		return "建议关注"
	case "low":
		return "轻微"
	default:
		return "暂无异常"
	}
}

// OpsAnomalyReview computes rule-based anomalies over the merchant's own
// records and reviews executed suggestions. When explain is true it also
// attempts one gated model explanation over aggregate facts only (no
// customer phones or identities ever leave in the prompt).
func (s *MerchantService) OpsAnomalyReview(ctx context.Context, merchantID uint, explain bool) (*OpsAnomalyReview, error) {
	if err := requireNotBasicFreeMerchant(s.db, merchantID); err != nil {
		return nil, err
	}
	if s == nil || s.db == nil {
		return nil, errors.New("经营数据暂不可用")
	}
	if merchantID == 0 {
		return nil, errors.New("merchant id is required")
	}
	now := time.Now().In(beijingTimeZone)
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, beijingTimeZone)
	windowStart := todayStart.AddDate(0, 0, -29)
	windowEnd := todayStart.AddDate(0, 0, 1)
	prevStart := windowStart.AddDate(0, 0, -30)

	result := &OpsAnomalyReview{
		MerchantID: merchantID, AsOfDate: todayStart.Format("2006-01-02"), WindowDays: 30,
		Anomalies: []OpsAnomalyItem{}, SuggestionReviews: []OpsSuggestionReview{},
		Source: EvidenceSystemRecorded, AnalysisSource: EvidenceRuleStats,
		Note: "数字来自系统记录，异常判定与可能原因是规则统计/规则推断，需商家核对后处理；系统不会自动改价、自动发消息或生成评价。建议复盘对比执行前后各7天同口径数字，只能说明同期变化，不能证明是建议带来的效果。",
	}

	// 1. 待核对收款积压：顾客已标记付款、商家未确认的订单。
	var backlog []model.Order
	if err := s.db.Where("merchant_id = ? AND order_type = ? AND status = ?", merchantID, "store_order", "payment_confirming").
		Order("created_at ASC").Find(&backlog).Error; err != nil {
		return nil, err
	}
	var backlogAmount int64
	oldestHours := int64(0)
	for _, order := range backlog {
		backlogAmount += order.TotalAmount
		if hours := int64(now.Sub(order.CreatedAt).Hours()); hours > oldestHours {
			oldestHours = hours
		}
	}
	backlogSeverity := "none"
	switch {
	case len(backlog) >= 5 || oldestHours >= 24:
		backlogSeverity = "high"
	case len(backlog) >= 1:
		backlogSeverity = "medium"
	}
	result.Anomalies = append(result.Anomalies, OpsAnomalyItem{
		Key: "payment_confirming_backlog", Title: "待核对收款积压",
		Severity: backlogSeverity, SeverityName: opsSeverityName(backlogSeverity),
		Current: int64(len(backlog)), Unit: "单",
		Evidence:       fmt.Sprintf("当前有 %d 单顾客已标记付款待商家核对，合计 %s，最久一单已等待约 %d 小时。顾客标记付款不等于到账，须在商家自己的收款账户核对。", len(backlog), formatCentsCNY(backlogAmount), oldestHours),
		PossibleCauses: []string{"高峰期未及时核对收款", "顾客付到其他账户或金额不一致", "顾客未真实付款就点了已付款"},
		NextAction:     "逐单在自己的微信/支付宝收款记录核对金额与时间，确认到账后再确认收款；未到账的联系顾客或关闭订单。",
		Source:         EvidenceSystemRecorded, AnalysisSource: EvidenceRuleStats,
	})

	// 2. 退款异常：近30天成功退款与上一周期对比，另看待复核退款。
	refundTotals := func(start, end time.Time) (count, amount int64, err error) {
		q := func() (int64, int64, error) {
			var c, a int64
			base := s.db.Model(&model.RefundRecord{}).
				Where("merchant_id = ? AND status = ? AND created_at >= ? AND created_at < ?", merchantID, "success", start, end)
			if err := base.Count(&c).Error; err != nil {
				return 0, 0, err
			}
			if err := base.Select("COALESCE(SUM(amount),0)").Scan(&a).Error; err != nil {
				return 0, 0, err
			}
			return c, a, nil
		}
		return q()
	}
	refundCount, refundAmount, err := refundTotals(windowStart, windowEnd)
	if err != nil {
		return nil, err
	}
	prevRefundCount, prevRefundAmount, err := refundTotals(prevStart, windowStart)
	if err != nil {
		return nil, err
	}
	var tradeAmount int64
	if err := s.db.Model(&model.Order{}).
		Where("merchant_id = ? AND order_type = ? AND "+ValidTradeAmountCondition, merchantID, "store_order").
		Where("paid_at >= ? AND paid_at < ?", windowStart, windowEnd).
		Select("COALESCE(SUM(total_amount),0)").Scan(&tradeAmount).Error; err != nil {
		return nil, err
	}
	var pendingReviewRefunds int64
	if err := s.db.Model(&model.RefundRecord{}).
		Where("merchant_id = ? AND status = ?", merchantID, "pending_review").
		Count(&pendingReviewRefunds).Error; err != nil {
		return nil, err
	}
	refundRate := 0.0
	if tradeAmount > 0 {
		refundRate = float64(refundAmount) * 100 / float64(tradeAmount)
	}
	refundSeverity := "none"
	switch {
	case pendingReviewRefunds > 0 || refundRate >= 10:
		refundSeverity = "high"
	case refundCount > prevRefundCount && refundCount >= 3 || refundRate >= 5:
		refundSeverity = "medium"
	case refundCount > 0:
		refundSeverity = "low"
	}
	result.Anomalies = append(result.Anomalies, OpsAnomalyItem{
		Key: "refund_anomaly", Title: "退款异常",
		Severity: refundSeverity, SeverityName: opsSeverityName(refundSeverity),
		Current: refundCount, Previous: prevRefundCount, Delta: refundCount - prevRefundCount, Unit: "笔",
		Evidence:       fmt.Sprintf("近30天成功退款 %d 笔 / %s（上一周期 %d 笔 / %s），退款占同期交易额 %.1f%%；另有 %d 笔大额退款待平台复核。", refundCount, formatCentsCNY(refundAmount), prevRefundCount, formatCentsCNY(prevRefundAmount), refundRate, pendingReviewRefunds),
		PossibleCauses: []string{"出品或等待时间问题集中出现", "顾客误下单/重复下单", "活动权益或价格沟通不清"},
		NextAction:     "在订单里逐笔看退款原因，同一原因出现多次先改流程；待复核退款等待平台处理，不要重复退款。",
		Source:         EvidenceSystemRecorded, AnalysisSource: EvidenceRuleStats,
	})

	// 3. 滞销商品：复用商品体检分级，只汇总计数与前几件名称。
	health, err := s.OpsProductHealth(merchantID, 30)
	if err != nil {
		return nil, err
	}
	var slowCount, unsoldCount int64
	slowNames := []string{}
	for _, row := range health.Rows {
		switch row.Status {
		case "slow":
			slowCount++
			if len(slowNames) < 3 {
				slowNames = append(slowNames, row.ProductName)
			}
		case "unsold":
			unsoldCount++
			if len(slowNames) < 3 {
				slowNames = append(slowNames, row.ProductName)
			}
		}
	}
	slowTotal := slowCount + unsoldCount
	slowSeverity := "none"
	switch {
	case slowTotal >= 5:
		slowSeverity = "medium"
	case slowTotal >= 1:
		slowSeverity = "low"
	}
	slowEvidence := fmt.Sprintf("近30天滞销 %d 件、未动销 %d 件。", slowCount, unsoldCount)
	if len(slowNames) > 0 {
		slowEvidence += "例如：" + strings.Join(slowNames, "、") + "。"
	}
	result.Anomalies = append(result.Anomalies, OpsAnomalyItem{
		Key: "slow_products", Title: "滞销商品",
		Severity: slowSeverity, SeverityName: opsSeverityName(slowSeverity),
		Current: slowTotal, Unit: "件",
		Evidence:       slowEvidence,
		PossibleCauses: []string{"菜单位置靠后顾客看不到", "价格或份量与周边同类相比不占优", "季节性商品过了时令"},
		NextAction:     "先调整菜单位置或做一次限时促销观察一轮，仍无起色再考虑下架；系统不会自动改价。",
		Source:         EvidenceSystemRecorded, AnalysisSource: EvidenceRuleStats,
	})

	// 4. 沉睡顾客增长：当前沉睡人数与近30天新进入沉睡人数。
	dormant, err := s.OpsDormantCustomers(merchantID)
	if err != nil {
		return nil, err
	}
	var dormantTotal int64
	for _, tier := range dormant.Tiers {
		dormantTotal += tier.Count
	}
	// 新进入沉睡：最后交易在 31–60 天前，即近30天内跨过31天门槛。
	var newlyDormant int64
	if err := s.db.Model(&model.CustomerProfile{}).
		Where("merchant_id = ? AND last_paid_at IS NOT NULL AND last_paid_at < ? AND last_paid_at >= ?",
			merchantID, todayStart.AddDate(0, 0, -30), todayStart.AddDate(0, 0, -60)).
		Count(&newlyDormant).Error; err != nil {
		return nil, err
	}
	dormantSeverity := "none"
	switch {
	case newlyDormant >= 10:
		dormantSeverity = "medium"
	case newlyDormant >= 1:
		dormantSeverity = "low"
	}
	result.Anomalies = append(result.Anomalies, OpsAnomalyItem{
		Key: "dormant_growth", Title: "沉睡顾客增长",
		Severity: dormantSeverity, SeverityName: opsSeverityName(dormantSeverity),
		Current: dormantTotal, Previous: dormantTotal - newlyDormant, Delta: newlyDormant, Unit: "人",
		Evidence:       fmt.Sprintf("当前沉睡顾客共 %d 人（31天以上未到店），其中近30天新进入沉睡约 %d 人。名单与打码抽样在沉睡顾客页查看。", dormantTotal, newlyDormant),
		PossibleCauses: []string{"老顾客自然流失未做召回", "近期活动或新品缺少触达", "周边新店分流"},
		NextAction:     "到沉睡顾客页用模板草稿自行联系轻度沉睡顾客，权益由商家填写；系统不会自动发送消息。",
		Source:         EvidenceSystemRecorded, AnalysisSource: EvidenceRuleStats,
	})

	// 5. 建议执行后效果复盘：执行前后各7天同口径对比。
	var executed []model.AISuggestionExecution
	// Exclude task-centre rows: completing a manual/AI-chat task is not an
	// executed operating suggestion and must not enter effect review.
	if err := s.db.Where("merchant_id = ? AND source NOT IN ? AND status IN ? AND executed_at IS NOT NULL AND (visibility = ? OR visibility = '' OR visibility IS NULL)", merchantID, []string{model.SuggestionSourceAIChatTask, model.SuggestionSourceManualTask}, []string{model.SuggestionExecutionExecuted, model.SuggestionExecutionCompleted, model.SuggestionExecutionInProgress}, model.SuggestionVisibilityMerchantVisible).
		Order("executed_at DESC, id DESC").Limit(10).Find(&executed).Error; err != nil {
		return nil, err
	}
	for _, row := range executed {
		review, err := s.reviewExecutedSuggestion(merchantID, row, now)
		if err != nil {
			return nil, err
		}
		result.SuggestionReviews = append(result.SuggestionReviews, review)
	}

	result.Explanation = opsAnomalyTemplateExplanation(result.Anomalies)
	if explain {
		if explanation, generated := s.generateOpsAnomalyExplanation(ctx, merchantID, result.Anomalies); generated {
			result.Explanation = explanation
		}
	}
	return result, nil
}

func (s *MerchantService) reviewExecutedSuggestion(merchantID uint, row model.AISuggestionExecution, now time.Time) (OpsSuggestionReview, error) {
	executedAt := *row.ExecutedAt
	afterEnd := executedAt.AddDate(0, 0, 7)
	observationDays := int(now.Sub(executedAt).Hours() / 24)
	if observationDays > 7 {
		observationDays = 7
	}
	if observationDays < 0 {
		observationDays = 0
	}
	if afterEnd.After(now) {
		afterEnd = now
	}
	totals := func(start, end time.Time) (orders, net int64, err error) {
		var trade, refunds int64
		base := s.db.Model(&model.Order{}).
			Where("merchant_id = ? AND order_type = ? AND "+ValidTradeAmountCondition, merchantID, "store_order").
			Where("paid_at >= ? AND paid_at < ?", start, end)
		if err := base.Count(&orders).Error; err != nil {
			return 0, 0, err
		}
		if err := base.Select("COALESCE(SUM(total_amount),0)").Scan(&trade).Error; err != nil {
			return 0, 0, err
		}
		if err := s.db.Model(&model.RefundRecord{}).
			Where("merchant_id = ? AND status = ? AND created_at >= ? AND created_at < ?", merchantID, "success", start, end).
			Select("COALESCE(SUM(amount),0)").Scan(&refunds).Error; err != nil {
			return 0, 0, err
		}
		return orders, trade - refunds, nil
	}
	beforeOrders, beforeNet, err := totals(executedAt.AddDate(0, 0, -7), executedAt)
	if err != nil {
		return OpsSuggestionReview{}, err
	}
	afterOrders, afterNet, err := totals(executedAt, afterEnd)
	if err != nil {
		return OpsSuggestionReview{}, err
	}
	verdict, verdictName := "flat_or_down", "执行后未见改善"
	switch {
	case observationDays < 7:
		verdict, verdictName = "observing", "观察中（未满7天）"
	case beforeOrders == 0 && afterOrders == 0:
		verdict, verdictName = "insufficient_data", "数据不足"
	case afterNet > beforeNet:
		verdict, verdictName = "improved", "执行后净额高于执行前"
	}
	return OpsSuggestionReview{
		ID: row.ID, Title: row.Title, Source: row.Source, ExecutedAt: row.ExecutedAt,
		EffectNote: row.EffectNote, EffectNoteSource: EvidenceMerchantInput,
		BeforeOrderCount: beforeOrders, AfterOrderCount: afterOrders,
		BeforeNetCents: beforeNet, AfterNetCents: afterNet,
		ObservationDays: observationDays, Verdict: verdict, VerdictName: verdictName,
		MetricsSource: EvidenceSystemRecorded, AnalysisSource: EvidenceRuleStats,
	}, nil
}

// opsAnomalyTemplateExplanation is the no-model fallback: it only restates
// the rule conclusions and is labelled 模板生成/模板兜底.
func opsAnomalyTemplateExplanation(anomalies []OpsAnomalyItem) OpsAnomalyExplanation {
	parts := []string{}
	for _, item := range anomalies {
		if item.Severity == "none" {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s：%s", item.Title, item.NextAction))
	}
	text := "当前没有需要优先处理的异常，继续保持日常核对收款与菜单维护即可。"
	if len(parts) > 0 {
		text = "优先处理顺序建议：" + strings.Join(parts, "；")
	}
	return OpsAnomalyExplanation{Text: text, GeneratedBy: "template", Fallback: true, Source: EvidenceTemplate}
}

// generateOpsAnomalyExplanation attempts one gated model explanation over
// aggregate anomaly facts only. Denied gate, exhausted quota, no wired
// model or provider failure returns generated=false and records no usage
// for gate/quota/ErrAIUnavailable, mirroring OpsContentScripts.
func (s *MerchantService) generateOpsAnomalyExplanation(ctx context.Context, merchantID uint, anomalies []OpsAnomalyItem) (OpsAnomalyExplanation, bool) {
	if s.ai == nil {
		return OpsAnomalyExplanation{}, false
	}
	decision, err := s.checkAIAccess(merchantID, "ops_anomaly_review")
	if err != nil || !decision.Allowed {
		return OpsAnomalyExplanation{}, false
	}
	if _, err := s.ensureAIQuota(merchantID); err != nil {
		return OpsAnomalyExplanation{}, false
	}
	facts := make([]string, 0, len(anomalies))
	for _, item := range anomalies {
		facts = append(facts, fmt.Sprintf("%s（%s）：%s", item.Title, item.SeverityName, item.Evidence))
	}
	ctx, cancel := s.aiCallContextFrom(ctx)
	defer cancel()
	result, err := s.callAIAndRecord(ctx, merchantID, "ops_anomaly_review", AIRequest{
		Model:        decision.DowngradeModel,
		SystemPrompt: "你是本地生活商家经营分析助手。只能基于给出的系统记录汇总解释异常可能原因并给下一步动作。绝不编造数字，绝不承诺获客或收入，绝不建议自动改价、自动发消息或生成顾客评价；不确定的地方明确说需商家核对。",
		UserPrompt:   "以下是本店近30天规则统计的异常汇总，请用简洁中文解释优先处理顺序：\n" + strings.Join(facts, "\n"),
	})
	if err != nil || result == nil || strings.TrimSpace(result.Content) == "" {
		return OpsAnomalyExplanation{}, false
	}
	return OpsAnomalyExplanation{
		Text: strings.TrimSpace(result.Content), GeneratedBy: "ai",
		Fallback: result.Fallback, Source: EvidenceModelExplanation,
	}, true
}
