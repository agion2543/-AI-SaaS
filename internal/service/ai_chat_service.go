package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
)

// MerchantAIChat is the read-only operating-assistant Q&A (3B minimal).
// Rules compute the aggregate facts; the model only summarises and
// suggests. It never writes business data: no price/coupon/payment/
// refund/permission changes, and customer identities or phone numbers
// are never put into the prompt. Saving a suggestion as a task is a
// separate explicit merchant action (CreateMerchantTask).
func (s *MerchantService) MerchantAIChat(ctx context.Context, merchantID uint, req dto.MerchantAIChatRequest) (map[string]interface{}, error) {
	message := strings.TrimSpace(req.Message)
	if message == "" {
		return nil, invalidAIRequest("message is required")
	}
	if err := checkAIRuneLimit("message", message, 500); err != nil {
		return nil, err
	}
	if len(req.History) > 6 {
		return nil, invalidAIRequest("history too long")
	}
	history := make([]string, 0, len(req.History))
	for _, item := range req.History {
		role := strings.TrimSpace(item.Role)
		content := strings.TrimSpace(item.Content)
		if (role != "user" && role != "assistant") || content == "" {
			return nil, invalidAIRequest("invalid history")
		}
		if err := checkAIRuneLimit("history", content, 500); err != nil {
			return nil, err
		}
		label := "商家"
		if role == "assistant" {
			label = "助手（上一轮回复，仅作上下文）"
		}
		history = append(history, label+"："+content)
	}
	merchant, err := s.merchants.FindByID(merchantID)
	if err != nil {
		return nil, errors.New("商家不存在")
	}
	decision, err := s.checkAIAccess(merchantID, "ai_chat")
	if err != nil {
		return nil, err
	}
	if _, err := s.ensureAIQuota(merchantID); err != nil {
		return nil, err
	}

	now := time.Now().In(beijingTimeZone)
	today := now.Format("2006-01-02")
	weekStart := now.AddDate(0, 0, -6).Format("2006-01-02")
	todayStats, err := s.MerchantTurnover(merchantID, today, today, 0)
	if err != nil {
		return nil, err
	}
	weekStats, err := s.MerchantTurnover(merchantID, weekStart, today, 0)
	if err != nil {
		return nil, err
	}
	var pendingConfirm int64
	if err := s.db.Model(&model.Order{}).
		Where("merchant_id = ? AND order_type = ? AND status = ?", merchantID, "store_order", "payment_confirming").
		Count(&pendingConfirm).Error; err != nil {
		return nil, err
	}
	anomalyLines := []string{}
	if review, reviewErr := s.OpsAnomalyReview(ctx, merchantID, false); reviewErr == nil && review != nil {
		for _, item := range review.Anomalies {
			if item.Severity == "none" {
				continue
			}
			anomalyLines = append(anomalyLines, fmt.Sprintf("- %s（%s）：%s 下一步：%s", item.Title, item.SeverityName, item.Evidence, item.NextAction))
			if len(anomalyLines) >= 3 {
				break
			}
		}
	}
	if len(anomalyLines) == 0 {
		anomalyLines = append(anomalyLines, "- 规则统计未发现需优先处理的异常（不等于经营没有问题）。")
	}

	goalLine := s.monthlyGoalFactLine(merchantID, now)
	shareFacts := s.experienceShareFacts(merchantID, now)
	shareLine := shareFacts.line()
	facts := fmt.Sprintf(`数据时点：%s（北京时间），门店范围：本商家全部门店，来源：系统记录。
今日（%s）：有效订单 %v 单，系统确认交易 %s，成功退款 %s，系统记录净额 %s。
近7天（%s 至 %s）：有效订单 %v 单，系统确认交易 %s，成功退款 %s，系统记录净额 %s。
%s
%s
当前待商家核对收款：%d 单（顾客标记付款不等于到账）。
规则异常（规则统计，需商家核对）：
%s
口径：有效订单为 paid_at 非空且金额大于 0 的门店订单；系统确认交易/净额不是支付渠道到账凭证，也不是利润。`,
		now.Format("2006-01-02 15:04"), today,
		todayStats["order_count"], formatFen(asInt64(todayStats["trade_amount"])), formatFen(asInt64(todayStats["refund_amount"])), formatFen(asInt64(todayStats["net_amount"])),
		weekStart, today,
		weekStats["order_count"], formatFen(asInt64(weekStats["trade_amount"])), formatFen(asInt64(weekStats["refund_amount"])), formatFen(asInt64(weekStats["net_amount"])),
		goalLine, shareLine,
		pendingConfirm, strings.Join(anomalyLines, "\n"))

	systemPrompt := "你是本地生活商家的 AI 经营助手，只读问答。只能依据给定的系统记录聚合事实回答；数字不得编造，数据不足就明说。区分事实、推测与建议，不宣称因果，不保证获客或收入。不得声称已执行任何操作：不能改价、发券、发消息、确认收款、退款或改权限。涉及顾客时不得索要或输出手机号等个人信息。回答用中文、适合手机阅读，按「结论 / 依据 / 建议 / 待你确认」分段，建议最多 3 条且可由小商家当天执行。"
	userPrompt := fmt.Sprintf("商家名称：%s\n\n【系统记录事实】\n%s\n\n【最近对话】\n%s\n\n【商家本轮问题】\n%s",
		merchant.Name, facts, strings.Join(history, "\n"), message)
	if len(history) == 0 {
		userPrompt = fmt.Sprintf("商家名称：%s\n\n【系统记录事实】\n%s\n\n【商家本轮问题】\n%s", merchant.Name, facts, message)
	}

	callCtx, cancel := s.aiCallContextFrom(ctx)
	defer cancel()
	result, err := s.callAIAndRecord(callCtx, merchantID, "ai_chat", AIRequest{
		Model: decision.DowngradeModel, SystemPrompt: systemPrompt, UserPrompt: userPrompt,
	})
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"answer": result.Content,
		// Rule-computed drafts only: nothing is persisted until the
		// merchant explicitly confirms one via CreateMerchantTask.
		"suggested_tasks": suggestedChatTasks(pendingConfirm, shareFacts),
		"facts":           facts,
		"as_of":           now.Format(time.RFC3339),
		"source":          EvidenceSystemRecorded,
		"read_only":       true,
		"quota":           mustQuota(s.AIQuota(merchantID)),
		"task_hint":       "建议不会自动执行；确认有用后可存为任务跟进。",
	}, nil
}

func asInt64(v interface{}) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	default:
		return 0
	}
}

// CreateMerchantTask saves one merchant-confirmed suggestion (or manual
// item) into the existing suggestion-execution tracking table, which is
// the minimal task centre store. A pending task with the same merchant,
// source and title is returned instead of duplicated, so double taps do
// not create copies. The AI itself never calls this: only an explicit
// merchant click does.
func (s *MerchantService) CreateMerchantTask(merchantID uint, req dto.CreateMerchantTaskRequest, actor AuditActor) (*model.AISuggestionExecution, bool, error) {
	if s == nil || s.db == nil {
		return nil, false, errors.New("task database is unavailable")
	}
	if merchantID == 0 {
		return nil, false, errors.New("merchant id is required")
	}
	if err := requireNotBasicFreeMerchant(s.db, merchantID); err != nil {
		return nil, false, err
	}
	title := strings.TrimSpace(req.Title)
	content := strings.TrimSpace(req.Content)
	source := strings.TrimSpace(req.Source)
	if source == "" {
		source = model.SuggestionSourceManualTask
	}
	if source != model.SuggestionSourceAIChatTask && source != model.SuggestionSourceManualTask {
		return nil, false, errors.New("任务来源无效")
	}
	if title == "" || len([]rune(title)) > 200 {
		return nil, false, errors.New("任务标题不能为空且不超过200字")
	}
	if len([]rune(content)) > 2000 {
		return nil, false, errors.New("任务内容不超过2000字")
	}
	var existing model.AISuggestionExecution
	// Dedupe only an identical pending task (same content too), so two
	// intentionally separate tasks that share a title are not merged.
	err := s.db.Where("merchant_id = ? AND source = ? AND title = ? AND content_snapshot = ? AND status = ? AND (visibility = ? OR visibility = '' OR visibility IS NULL)",
		merchantID, source, title, content, model.SuggestionExecutionPending, model.SuggestionVisibilityMerchantVisible).
		Order("id DESC").First(&existing).Error
	if err == nil {
		existing.InternalNote = ""
		return &existing, false, nil
	}
	now := time.Now()
	entry := &model.AISuggestionExecution{
		MerchantID:      merchantID,
		Source:          source,
		Title:           title,
		ContentSnapshot: content,
		Status:          model.SuggestionExecutionPending,
		Visibility:      model.SuggestionVisibilityMerchantVisible,
		EvidencePeriod:  now.In(beijingTimeZone).Format("2006-01-02"),
		DueAt:           req.DueAt,
		PublishedAt:     &now,
		PublishedBy:     actor.ID,
		UpdatedBy:       actor.ID,
	}
	if err := s.db.Create(entry).Error; err != nil {
		return nil, false, err
	}
	return entry, true, nil
}

// experienceShareDigest is the rule-computed 种草卡 digest fed to the
// read-only assistant. Counts only: feedback content, phone numbers and
// customer identities never enter the prompt. Platform jumps are clicks,
// never publication or sales; the model must not upgrade them.
type experienceShareDigest struct {
	enabled         bool
	today           map[string]int64
	yesterday       map[string]int64
	last7           map[string]int64
	pendingFeedback int64
	oldestPending   *time.Time
	feedbackByCat   map[string]int64
	pendingCoupons  int64
	now             time.Time
}

func (s *MerchantService) experienceShareFacts(merchantID uint, now time.Time) experienceShareDigest {
	d := experienceShareDigest{today: map[string]int64{}, yesterday: map[string]int64{}, last7: map[string]int64{}, feedbackByCat: map[string]int64{}, now: now}
	if s == nil || s.db == nil {
		return d
	}
	var enabled int64
	_ = s.db.Model(&model.ExperienceShareConfig{}).Where("merchant_id = ? AND enabled = ?", merchantID, true).Count(&enabled).Error
	d.enabled = enabled > 0
	if !d.enabled {
		return d
	}
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	counts := func(from, to time.Time) map[string]int64 {
		var rows []struct {
			EventType string
			Count     int64
		}
		_ = s.db.Model(&model.ExperienceShareEvent{}).
			Select("event_type, COUNT(*) AS count").
			Where("merchant_id = ? AND created_at >= ? AND created_at < ?", merchantID, from, to).
			Group("event_type").Scan(&rows).Error
		out := map[string]int64{}
		for _, r := range rows {
			typ := strings.TrimPrefix(strings.TrimPrefix(r.EventType, "order_"), "external_")
			out[typ] += r.Count
		}
		return out
	}
	d.today = counts(todayStart, now.Add(time.Second))
	d.yesterday = counts(todayStart.AddDate(0, 0, -1), todayStart)
	d.last7 = counts(todayStart.AddDate(0, 0, -6), now.Add(time.Second))
	_ = s.db.Model(&model.ExperienceFeedback{}).Where("merchant_id = ? AND status IN ?", merchantID, []string{"pending", "processing"}).Count(&d.pendingFeedback).Error
	if d.pendingFeedback > 0 {
		var oldest model.ExperienceFeedback
		if err := s.db.Where("merchant_id = ? AND status IN ?", merchantID, []string{"pending", "processing"}).Order("created_at ASC").First(&oldest).Error; err == nil {
			t := oldest.CreatedAt
			d.oldestPending = &t
		}
		var cats []struct {
			Category string
			Count    int64
		}
		_ = s.db.Model(&model.ExperienceFeedback{}).Select("category, COUNT(*) AS count").
			Where("merchant_id = ? AND status IN ?", merchantID, []string{"pending", "processing"}).
			Group("category").Scan(&cats).Error
		for _, c := range cats {
			d.feedbackByCat[c.Category] += c.Count
		}
	}
	_ = s.db.Model(&model.ReferralCoupon{}).Where("merchant_id = ? AND channel_source = ? AND status = ? AND (valid_to IS NULL OR valid_to >= ?)", merchantID, "experience_share", "unused", now).Count(&d.pendingCoupons).Error
	return d
}

func shareFunnel(c map[string]int64) string {
	return fmt.Sprintf("扫码打开 %d 次，分享整理 %d 次，平台跳转 %d 次（只是点击记录，不代表已发布或成交），领券登记 %d 张，核销确认 %d 张",
		c["entry_viewed"], c["draft_prepared"], c["platform_clicked"], c["coupon_claimed"], c["coupon_redeemed"])
}

func (d experienceShareDigest) line() string {
	if !d.enabled {
		return "种草卡尚未开启，无获客记录。"
	}
	feedback := fmt.Sprintf("当前私下反馈待处理 %d 条", d.pendingFeedback)
	if d.pendingFeedback > 0 && d.oldestPending != nil {
		days := int(d.now.Sub(*d.oldestPending).Hours() / 24)
		feedback += fmt.Sprintf("（最久一条已等待约 %d 天", days)
		if len(d.feedbackByCat) > 0 {
			parts := []string{}
			for cat, n := range d.feedbackByCat {
				parts = append(parts, fmt.Sprintf("%s %d 条", cat, n))
			}
			// deterministic order for prompts/tests
			for i := 0; i < len(parts); i++ {
				for j := i + 1; j < len(parts); j++ {
					if parts[j] < parts[i] {
						parts[i], parts[j] = parts[j], parts[i]
					}
				}
			}
			feedback += "，分类：" + strings.Join(parts, "、")
		}
		feedback += "；反馈原文与顾客联系方式不进入 AI）"
	}
	return fmt.Sprintf("种草卡今日（系统记录）：%s。昨日：%s。近7天：%s。%s，已领未核销券 %d 张。",
		shareFunnel(d.today), shareFunnel(d.yesterday), shareFunnel(d.last7), feedback, d.pendingCoupons)
}

// suggestedChatTasks turns rule facts into merchant-confirmable task
// drafts. It writes nothing: saving still requires the merchant's
// explicit CreateMerchantTask call.
func suggestedChatTasks(pendingConfirm int64, d experienceShareDigest) []map[string]interface{} {
	tasks := []map[string]interface{}{}
	add := func(title, content, reason string) {
		tasks = append(tasks, map[string]interface{}{"title": title, "content": content, "reason": reason, "source": model.SuggestionSourceAIChatTask})
	}
	if pendingConfirm > 0 {
		add("核对待确认收款", fmt.Sprintf("逐单核对 %d 单待确认收款的实际到账，确认后再处理订单；顾客标记付款不等于到账。", pendingConfirm), "系统记录有待核对收款")
	}
	if d.pendingFeedback > 0 {
		add("处理私下反馈", fmt.Sprintf("查看并处理 %d 条待处理私下反馈，处理后标记状态；不要把私下反馈与公开评价混为一谈。", d.pendingFeedback), "种草卡有待处理反馈")
	}
	if d.enabled && d.last7["entry_viewed"] == 0 {
		add("检查种草卡桌牌入口", "近7天扫码打开为 0，检查桌牌二维码是否摆在桌上、链接是否可打开、种草卡开关是否开启。", "近7天无扫码打开记录")
	} else if d.enabled && d.last7["draft_prepared"] > 0 && d.last7["platform_clicked"] == 0 {
		add("检查平台跳转链接", "近7天有分享整理但平台跳转为 0，逐个打开已配置的平台链接确认可达。", "整理后无人跳转")
	}
	if len(tasks) > 3 {
		tasks = tasks[:3]
	}
	return tasks
}
