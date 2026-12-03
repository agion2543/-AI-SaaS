package service

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"go-web-gin-health/internal/model"
)

func TestMerchantOrderAlertSummaryCountsCategoriesAndTenantIsolation(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	merchant, store, _, _ := createSyntheticStoreOrder(t, db, "ALERT-BASE", "completed", 1000, nil)
	otherMerchant, otherStore, _, _ := createSyntheticStoreOrder(t, db, "ALERT-OTHER-BASE", "completed", 1000, nil)

	baseTime := time.Date(2026, time.December, 3, 12, 0, 0, 0, time.UTC)
	create := func(orderNo, status string, merchantID, storeID uint, offset time.Duration) model.Order {
		t.Helper()
		order := model.Order{
			OrderNo:       orderNo,
			OrderType:     "store_order",
			MerchantID:    &merchantID,
			StoreID:       &storeID,
			CustomerPhone: "13800138000",
			Amount:        1200,
			TotalAmount:   1200,
			Items:         "[]",
			Status:        status,
		}
		if err := db.Create(&order).Error; err != nil {
			t.Fatalf("create %s order: %v", status, err)
		}
		when := baseTime.Add(offset)
		if err := db.Model(&model.Order{}).Where("id = ?", order.ID).Updates(map[string]interface{}{
			"created_at": when,
			"updated_at": when,
		}).Error; err != nil {
			t.Fatalf("set %s order times: %v", status, err)
		}
		order.CreatedAt = when
		order.UpdatedAt = when
		return order
	}

	earliest := create("ALERT-PAYMENT-CONFIRMING", "payment_confirming", merchant.ID, store.ID, time.Minute)
	create("ALERT-RECEIVED", "received", merchant.ID, store.ID, 2*time.Minute)
	create("ALERT-SUBMITTED", "submitted", merchant.ID, store.ID, 3*time.Minute)
	create("ALERT-ACCEPTED", "accepted", merchant.ID, store.ID, 4*time.Minute)
	latest := create("ALERT-PREPARING", "preparing", merchant.ID, store.ID, 5*time.Minute)

	// Waiting-for-customer-payment and terminal orders are not merchant work.
	create("ALERT-PENDING", "pending", merchant.ID, store.ID, 6*time.Minute)
	create("ALERT-FAILED", "failed", merchant.ID, store.ID, 7*time.Minute)
	create("ALERT-CLOSED", "closed", merchant.ID, store.ID, 8*time.Minute)
	// Another tenant and a non-store order must never leak into the summary.
	create("ALERT-OTHER-TENANT", "payment_confirming", otherMerchant.ID, otherStore.ID, 9*time.Minute)
	subscription := create("ALERT-SUBSCRIPTION", "received", merchant.ID, store.ID, 10*time.Minute)
	if err := db.Model(&model.Order{}).Where("id = ?", subscription.ID).Update("order_type", "merchant_subscription").Error; err != nil {
		t.Fatal(err)
	}

	summary, err := NewOrderService(db).MerchantOrderAlertSummary(merchant.ID)
	if err != nil {
		t.Fatalf("merchant order alert summary: %v", err)
	}
	if summary.Total != 5 || summary.PaymentConfirmation != 1 || summary.Acceptance != 2 || summary.Fulfillment != 2 {
		t.Fatalf("unexpected summary counts: %+v", summary)
	}
	if summary.Earliest == nil || summary.Earliest.ID != earliest.ID || summary.Earliest.Category != MerchantOrderAlertPaymentConfirmation {
		t.Fatalf("unexpected earliest alert: %+v", summary.Earliest)
	}
	if summary.Latest == nil || summary.Latest.ID != latest.ID || summary.Latest.Category != MerchantOrderAlertFulfillment {
		t.Fatalf("unexpected latest alert: %+v", summary.Latest)
	}
	if len(summary.Alerts) != 5 || summary.Alerts[0].ID != latest.ID {
		t.Fatalf("unexpected bounded alert list: %+v", summary.Alerts)
	}

	encoded, err := json.Marshal(summary)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"13800138000", "customer_phone", "table_code", "customer_access_token"} {
		if strings.Contains(string(encoded), forbidden) {
			t.Fatalf("alert summary leaked %q: %s", forbidden, encoded)
		}
	}
}

func TestMerchantOrderAlertSummaryEmptyTenant(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	merchant, _, _, _ := createSyntheticStoreOrder(t, db, "ALERT-EMPTY-BASE", "completed", 1000, nil)
	summary, err := NewOrderService(db).MerchantOrderAlertSummary(merchant.ID)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Total != 0 || summary.Earliest != nil || summary.Latest != nil || len(summary.Alerts) != 0 {
		t.Fatalf("empty summary should stay empty: %+v", summary)
	}
}
