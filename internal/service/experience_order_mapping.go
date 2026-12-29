package service

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go-web-gin-health/internal/model"
)

var experienceMoneyPattern = regexp.MustCompile(`^[0-9]+(\.[0-9]{1,2})?$`)

func experienceField(data map[string]interface{}, path string) interface{} {
	var value interface{} = data
	for _, part := range strings.Split(path, ".") {
		object, ok := value.(map[string]interface{})
		if !ok || part == "" {
			return nil
		}
		value = object[part]
	}
	return value
}

func ValidateExperienceMapping(m model.ExperienceOrderMapping) error {
	if strings.TrimSpace(m.Provider) == "" || len([]rune(m.Provider)) > 80 {
		return fmt.Errorf("请填写来源名称，最多 80 字")
	}
	if m.MoneyUnit != "yuan" && m.MoneyUnit != "cents" {
		return fmt.Errorf("金额单位须为元或分")
	}
	for _, path := range []string{m.OrderRef, m.OrderedAt, m.Total, m.Items, m.ItemName, m.ItemQuantity, m.ItemPrice, m.ItemAmount} {
		if strings.TrimSpace(path) == "" || len(path) > 200 {
			return fmt.Errorf("请填写完整字段路径")
		}
	}
	return nil
}

func experienceCents(value interface{}, unit string) (int64, error) {
	text := strings.TrimSpace(fmt.Sprint(value))
	if !experienceMoneyPattern.MatchString(text) {
		return 0, fmt.Errorf("金额格式无效")
	}
	if unit == "cents" {
		n, err := strconv.ParseInt(text, 10, 64)
		if err != nil || n > 100000000000000 {
			return 0, fmt.Errorf("金额超出范围")
		}
		return n, nil
	}
	parts := strings.Split(text, ".")
	fraction := "00"
	if len(parts) == 2 {
		fraction = (parts[1] + "00")[:2]
	}
	n, err := strconv.ParseInt(parts[0]+fraction, 10, 64)
	if err != nil || n > 100000000000000 {
		return 0, fmt.Errorf("金额超出范围")
	}
	return n, nil
}

// MapExperienceOrder converts a provider payload into the shared order snapshot.
func MapExperienceOrder(m model.ExperienceOrderMapping, payload map[string]interface{}) (model.ExperienceExternalOrder, error) {
	var order model.ExperienceExternalOrder
	if err := ValidateExperienceMapping(m); err != nil {
		return order, err
	}
	ref := experienceField(payload, m.OrderRef)
	if ref == nil {
		return order, fmt.Errorf("缺少订单编号")
	}
	order.ExternalRef = strings.TrimSpace(fmt.Sprint(ref))
	if order.ExternalRef == "" || len([]rune(order.ExternalRef)) > 120 {
		return order, fmt.Errorf("订单编号无效")
	}
	at, err := time.Parse(time.RFC3339, fmt.Sprint(experienceField(payload, m.OrderedAt)))
	if err != nil {
		return order, fmt.Errorf("订单时间请使用带时区的 RFC3339 格式")
	}
	order.OrderedAt = at
	order.TotalCents, err = experienceCents(experienceField(payload, m.Total), m.MoneyUnit)
	if err != nil {
		return order, fmt.Errorf("订单总金额无效")
	}
	items, ok := experienceField(payload, m.Items).([]interface{})
	if !ok || len(items) == 0 || len(items) > 200 {
		return order, fmt.Errorf("订单须包含 1 至 200 条菜品")
	}
	for _, raw := range items {
		item, ok := raw.(map[string]interface{})
		if !ok {
			return order, fmt.Errorf("菜品格式无效")
		}
		nameValue := experienceField(item, m.ItemName)
		if nameValue == nil {
			return order, fmt.Errorf("缺少菜品名称")
		}
		name := strings.TrimSpace(fmt.Sprint(nameValue))
		if name == "" || len([]rune(name)) > 128 {
			return order, fmt.Errorf("菜品名称无效")
		}
		qty, err := strconv.ParseInt(fmt.Sprint(experienceField(item, m.ItemQuantity)), 10, 64)
		if err != nil || qty <= 0 || qty > 1000000 {
			return order, fmt.Errorf("菜品数量无效")
		}
		price, err := experienceCents(experienceField(item, m.ItemPrice), m.MoneyUnit)
		if err != nil {
			return order, fmt.Errorf("菜品单价无效")
		}
		amount, err := experienceCents(experienceField(item, m.ItemAmount), m.MoneyUnit)
		if err != nil {
			return order, fmt.Errorf("菜品金额无效")
		}
		order.Items = append(order.Items, model.ExperienceOrderItem{Name: name, Quantity: qty, UnitPriceCents: price, AmountCents: amount})
	}
	order.Provider = m.Provider
	return order, nil
}
