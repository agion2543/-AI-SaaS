package service

import (
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"

	"go-web-gin-health/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var merchantAnalyticsEvents = map[string]bool{
	"onboarding_completed": true, "hook_impression": true, "hook_click": true,
	"hook_dismiss": true, "subscription_page_view": true, "subscription_order_created": true,
}

var merchantHookSourceLabels = []struct{ key, label string }{
	{"dormant_customers", "沉睡顾客"}, {"accumulated_customers", "已积累顾客"},
	{"recent_orders", "近30天订单"}, {"second_store", "第二门店"},
	{"history", "历史数据"}, {"product_issue", "商品问题"}, {"renewal_14d", "到期前14天"},
	{"renewal_7d", "到期前7天"}, {"renewal_3d", "到期前3天"}, {"renewal_1d", "到期前1天"},
	{"renewal_expired", "已到期只读"}, {"dashboard", "经营看板"}, {"direct", "直接访问"},
}

func normalizeAnalyticsSource(source string) (string, bool) {
	source = strings.ToLower(strings.TrimSpace(source))
	if source == "" {
		return "direct", true
	}
	if len(source) > 80 {
		return "", false
	}
	for _, r := range source {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return "", false
		}
	}
	return source, true
}

func (s *MerchantService) RecordMerchantAnalyticsEvent(merchantID uint, event, source string) error {
	event = strings.TrimSpace(event)
	source, ok := normalizeAnalyticsSource(source)
	if merchantID == 0 || !merchantAnalyticsEvents[event] || !ok {
		return errors.New("invalid analytics event")
	}
	detail, _ := json.Marshal(map[string]string{"source": source})
	audit := &model.AuditLog{
		ActorType: "merchant", Action: "analytics_" + event, TargetType: "merchant",
		TargetID: merchantID, MerchantID: &merchantID, Detail: string(detail),
	}
	// Exposure-type events are deduplicated per merchant/source/Beijing day so
	// page refreshes and auto-refresh polling cannot inflate impression counts.
	// The dedupe row's primary key makes this atomic: concurrent duplicates
	// collapse on insert (schema v23) instead of racing a check-then-write.
	if event == "hook_impression" || event == "subscription_page_view" {
		now := time.Now().In(beijingTimeZone)
		day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, beijingTimeZone)
		key := strconv.FormatUint(uint64(merchantID), 10) + ":" + event + ":" + source + ":" + day.Format("2006-01-02")
		return s.db.Transaction(func(tx *gorm.DB) error {
			result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&model.MerchantAnalyticsDedupe{
				DedupeKey: key, MerchantID: merchantID, Event: event, Source: source, Day: day,
			})
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 0 {
				return nil
			}
			return tx.Create(audit).Error
		})
	}
	return s.db.Create(audit).Error
}

type hookSourceStats struct {
	label        string
	events       map[string]int64
	merchants    map[string]map[uint]bool
	seenExposure map[string]bool
}

func (s *MerchantService) hookSourceFunnel() ([]map[string]interface{}, error) {
	stats := map[string]*hookSourceStats{}
	order := []string{}
	ensure := func(source, label string) *hookSourceStats {
		if st, ok := stats[source]; ok {
			return st
		}
		st := &hookSourceStats{label: label, events: map[string]int64{}, merchants: map[string]map[uint]bool{}, seenExposure: map[string]bool{}}
		stats[source] = st
		order = append(order, source)
		return st
	}
	for _, item := range merchantHookSourceLabels {
		ensure(item.key, item.label)
	}
	var logs []model.AuditLog
	if err := s.db.Select("merchant_id", "action", "detail", "created_at").
		Where("merchant_id IS NOT NULL AND merchant_id > 0 AND action IN ?", []string{
			"analytics_hook_impression", "analytics_hook_click", "analytics_hook_dismiss",
			"analytics_subscription_page_view", "analytics_subscription_order_created",
		}).Find(&logs).Error; err != nil {
		return nil, err
	}
	for _, log := range logs {
		var detail map[string]string
		_ = json.Unmarshal([]byte(log.Detail), &detail)
		source, ok := normalizeAnalyticsSource(detail["source"])
		if !ok {
			continue
		}
		st := ensure(source, source)
		event := strings.TrimPrefix(log.Action, "analytics_")
		// Historical duplicate exposures (recorded before server dedupe) are
		// collapsed to one per merchant/source/Beijing day in the report.
		if event == "hook_impression" || event == "subscription_page_view" {
			dedupeKey := event + ":" + log.CreatedAt.In(beijingTimeZone).Format("2006-01-02") + ":" + strconv.FormatUint(uint64(*log.MerchantID), 10)
			if st.seenExposure[dedupeKey] {
				continue
			}
			st.seenExposure[dedupeKey] = true
		}
		st.events[event]++
		if st.merchants[event] == nil {
			st.merchants[event] = map[uint]bool{}
		}
		st.merchants[event][*log.MerchantID] = true
	}
	known := map[string]int{}
	for i, item := range merchantHookSourceLabels {
		known[item.key] = i
	}
	sort.Slice(order, func(i, j int) bool {
		ki, iok := known[order[i]]
		kj, jok := known[order[j]]
		if iok && jok {
			return ki < kj
		}
		if iok != jok {
			return iok
		}
		return order[i] < order[j]
	})
	rate := func(num, den int64) float64 {
		if den <= 0 {
			return 0
		}
		return float64(num) * 100 / float64(den)
	}
	out := []map[string]interface{}{}
	for _, source := range order {
		st := stats[source]
		m := func(event string) int64 { return int64(len(st.merchants[event])) }
		out = append(out, map[string]interface{}{
			"source": source, "label": st.label,
			"impressions": st.events["hook_impression"], "impression_merchants": m("hook_impression"),
			"clicks": st.events["hook_click"], "click_merchants": m("hook_click"),
			"dismissals": st.events["hook_dismiss"], "dismiss_merchants": m("hook_dismiss"),
			"subscription_views": st.events["subscription_page_view"], "subscription_view_merchants": m("subscription_page_view"),
			"subscription_orders": st.events["subscription_order_created"], "subscription_order_merchants": m("subscription_order_created"),
			"click_rate":         rate(m("hook_click"), m("hook_impression")),
			"view_to_order_rate": rate(m("subscription_order_created"), m("subscription_page_view")),
		})
	}
	return out, nil
}

func (s *MerchantService) AdminConversionFunnel() (map[string]interface{}, error) {
	count := func(query func() (int64, error)) (int64, error) { return query() }
	registered, err := count(func() (int64, error) {
		var n int64
		err := s.db.Model(&model.Merchant{}).Count(&n).Error
		return n, err
	})
	if err != nil {
		return nil, err
	}
	distinctMerchants := func(table, where string, args ...interface{}) (int64, error) {
		var n int64
		q := s.db.Table(table).Where("merchant_id IS NOT NULL AND merchant_id > 0")
		if where != "" {
			q = q.Where(where, args...)
		}
		err := q.Distinct("merchant_id").Count(&n).Error
		return n, err
	}
	onboarded, err := distinctMerchants("stores", "status = ?", "enabled")
	if err != nil {
		return nil, err
	}
	firstOrder, err := distinctMerchants("orders", "order_type = ?", "store_order")
	if err != nil {
		return nil, err
	}
	hookClick, err := distinctMerchants("audit_logs", "action = ?", "analytics_hook_click")
	if err != nil {
		return nil, err
	}
	subscriptionView, err := distinctMerchants("audit_logs", "action = ?", "analytics_subscription_page_view")
	if err != nil {
		return nil, err
	}
	subscriptionOrder, err := distinctMerchants("orders", "order_type = ?", "merchant_subscription")
	if err != nil {
		return nil, err
	}
	paid, err := distinctMerchants("orders", "order_type = ? AND paid_at IS NOT NULL AND total_amount > 0", "merchant_subscription")
	if err != nil {
		return nil, err
	}
	stages := []map[string]interface{}{}
	prev := int64(0)
	for i, item := range []struct {
		key, label string
		value      int64
	}{
		{"registered", "注册商家", registered}, {"onboarded", "已开通门店", onboarded},
		{"first_order", "产生首单", firstOrder}, {"hook_click", "点击升级钩子", hookClick},
		{"subscription_view", "查看订阅页", subscriptionView}, {"subscription_order", "创建订阅单", subscriptionOrder},
		{"paid", "订阅已确认", paid},
	} {
		rate := 0.0
		if i == 0 && item.value > 0 {
			rate = 100
		} else if prev > 0 {
			rate = float64(item.value) * 100 / float64(prev)
		}
		stages = append(stages, map[string]interface{}{"key": item.key, "label": item.label, "merchants": item.value, "conversion_rate": rate})
		prev = item.value
	}
	hookSources, err := s.hookSourceFunnel()
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{"stages": stages, "hook_sources": hookSources, "source": EvidenceSystemRecorded, "definitions": map[string]string{
		"stages":             "各阶段为累计去重商家数（系统记录）；转化率=本阶段商家数/上一阶段商家数，阶段之间不是同一批商家的严格先后漏斗",
		"hook_impression":    "钩子曝光按商家/来源/北京时间自然日去重（服务端原子去重，历史重复在报表折叠）",
		"click_rate":         "点击商家数/曝光商家数；点击只代表打开升级入口，不等于订阅成交",
		"view_to_order_rate": "创建订阅单商家数/查看订阅页商家数；订阅单创建不等于已付款，订阅已确认按 paid_at 非空且金额大于 0 计",
	}}, nil
}
