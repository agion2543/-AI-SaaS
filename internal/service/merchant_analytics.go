package service

import (
	"encoding/json"
	"errors"
	"strings"

	"go-web-gin-health/internal/model"
)

var merchantAnalyticsEvents = map[string]bool{
	"onboarding_completed": true, "hook_impression": true, "hook_click": true,
	"hook_dismiss": true, "subscription_page_view": true, "subscription_order_created": true,
}

func (s *MerchantService) RecordMerchantAnalyticsEvent(merchantID uint, event, source string) error {
	event = strings.TrimSpace(event)
	source = strings.TrimSpace(source)
	if merchantID == 0 || !merchantAnalyticsEvents[event] || len(source) > 80 {
		return errors.New("invalid analytics event")
	}
	detail, _ := json.Marshal(map[string]string{"source": source})
	return s.db.Create(&model.AuditLog{
		ActorType: "merchant", Action: "analytics_" + event, TargetType: "merchant",
		TargetID: merchantID, MerchantID: &merchantID, Detail: string(detail),
	}).Error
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
	paid, err := distinctMerchants("orders", "order_type = ? AND paid_at IS NOT NULL", "merchant_subscription")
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
	return map[string]interface{}{"stages": stages, "source": "system_recorded"}, nil
}
