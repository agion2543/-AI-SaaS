package service

import (
	"encoding/json"
	"testing"

	"go-web-gin-health/internal/model"
)

func TestMapExperienceOrder(t *testing.T) {
	m := model.ExperienceOrderMapping{
		Provider: "POS", MoneyUnit: "yuan", OrderRef: "order.no", OrderedAt: "order.time",
		Total: "order.total", Items: "order.items", ItemName: "name",
		ItemQuantity: "qty", ItemPrice: "price", ItemAmount: "amount",
	}
	var payload map[string]interface{}
	err := json.Unmarshal([]byte(`{"order":{"no":"A1","time":"2026-12-29T12:30:00+08:00","total":38.5,"items":[{"name":"牛肉面","qty":2,"price":19.25,"amount":38.5}]}}`), &payload)
	if err != nil {
		t.Fatal(err)
	}
	order, err := MapExperienceOrder(m, payload)
	if err != nil {
		t.Fatal(err)
	}
	if order.ExternalRef != "A1" || order.TotalCents != 3850 || len(order.Items) != 1 ||
		order.Items[0].UnitPriceCents != 1925 || order.Items[0].Quantity != 2 || order.OrderedAt.IsZero() {
		t.Fatalf("unexpected snapshot: %+v", order)
	}
	m.MoneyUnit = "cents"
	if _, err := MapExperienceOrder(m, payload); err == nil {
		t.Fatal("decimal cents should be rejected")
	}
}

func TestExperienceMoney(t *testing.T) {
	for _, tc := range []struct {
		value interface{}
		unit  string
		want  int64
	}{
		{"0.01", "yuan", 1}, {"12.5", "yuan", 1250}, {int64(123), "cents", 123},
	} {
		got, err := experienceCents(tc.value, tc.unit)
		if err != nil || got != tc.want {
			t.Fatalf("%v %s: %d %v", tc.value, tc.unit, got, err)
		}
	}
	for _, value := range []interface{}{nil, "-1", "1.234", "not-money"} {
		if _, err := experienceCents(value, "yuan"); err == nil {
			t.Fatalf("accepted %v", value)
		}
	}
}
