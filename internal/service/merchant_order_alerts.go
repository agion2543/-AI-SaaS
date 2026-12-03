package service

import (
	"errors"
	"time"

	"go-web-gin-health/internal/model"

	"gorm.io/gorm"
)

// Merchant pending-order alert categories. The classification follows the
// existing order lifecycle rather than payment wording alone:
//
//   - payment_confirming: the customer says they paid through the merchant QR
//     code, but the merchant has not verified receipt. This is not paid yet.
//   - received: payment has been confirmed and the merchant still has to
//     accept the order.
//   - submitted: submit-later or zero-payable orders already handed to the
//     merchant for acceptance. They are not waiting in the customer-payment
//     step, although a submit-later order may still settle later.
//   - accepted/preparing: fulfillment has started (manually or through
//     auto-accept) and the merchant still has to finish/serve it. This is a
//     separate fulfillment category, not "awaiting acceptance".
//
// pending/failed orders are still waiting for customer payment and are
// deliberately excluded so they are never reported as merchant work or as
// received money.
const (
	MerchantOrderAlertPaymentConfirmation = "payment_confirmation"
	MerchantOrderAlertAcceptance          = "acceptance"
	MerchantOrderAlertFulfillment         = "fulfillment"
)

var merchantOrderAlertStatuses = []string{
	"payment_confirming",
	"received",
	"submitted",
	"accepted",
	"preparing",
}

func merchantOrderAlertCategory(status string) string {
	switch status {
	case "payment_confirming":
		return MerchantOrderAlertPaymentConfirmation
	case "received", "submitted":
		return MerchantOrderAlertAcceptance
	case "accepted", "preparing":
		return MerchantOrderAlertFulfillment
	default:
		return ""
	}
}

// MerchantOrderAlertItem is intentionally minimal: enough to identify and
// open the order, without customer contact details or table-code secrets.
type MerchantOrderAlertItem struct {
	ID        uint      `json:"id"`
	OrderNo   string    `json:"order_no"`
	Status    string    `json:"status"`
	Category  string    `json:"category"`
	StoreID   *uint     `json:"store_id,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type MerchantOrderAlertSummary struct {
	Total               int64                    `json:"total"`
	PaymentConfirmation int64                    `json:"payment_confirmation"`
	Acceptance          int64                    `json:"acceptance"`
	Fulfillment         int64                    `json:"fulfillment"`
	Earliest            *MerchantOrderAlertItem  `json:"earliest,omitempty"`
	Latest              *MerchantOrderAlertItem  `json:"latest,omitempty"`
	Alerts              []MerchantOrderAlertItem `json:"alerts"`
	GeneratedAt         time.Time                `json:"generated_at"`
}

func merchantOrderAlertItem(order model.Order) MerchantOrderAlertItem {
	return MerchantOrderAlertItem{
		ID:        order.ID,
		OrderNo:   order.OrderNo,
		Status:    order.Status,
		Category:  merchantOrderAlertCategory(order.Status),
		StoreID:   order.StoreID,
		CreatedAt: order.CreatedAt,
		UpdatedAt: order.UpdatedAt,
	}
}

// MerchantOrderAlertSummary returns tenant-scoped counts plus a bounded list
// of the most recently changed actionable orders. The bounded list lets the
// client deduplicate sound by order ID + status without polling order pages.
func (s *OrderService) MerchantOrderAlertSummary(merchantID uint) (*MerchantOrderAlertSummary, error) {
	if merchantID == 0 {
		return nil, errors.New("merchant id is required")
	}

	base := func() *gorm.DB {
		return s.db.Model(&model.Order{}).
			Where("merchant_id = ? AND order_type = ? AND status IN ?", merchantID, "store_order", merchantOrderAlertStatuses)
	}

	type statusCount struct {
		Status string
		Count  int64
	}
	var counts []statusCount
	if err := base().
		Select("status, COUNT(*) AS count").
		Group("status").
		Scan(&counts).Error; err != nil {
		return nil, err
	}

	summary := &MerchantOrderAlertSummary{
		Alerts:      []MerchantOrderAlertItem{},
		GeneratedAt: time.Now(),
	}
	for _, row := range counts {
		summary.Total += row.Count
		switch merchantOrderAlertCategory(row.Status) {
		case MerchantOrderAlertPaymentConfirmation:
			summary.PaymentConfirmation += row.Count
		case MerchantOrderAlertAcceptance:
			summary.Acceptance += row.Count
		case MerchantOrderAlertFulfillment:
			summary.Fulfillment += row.Count
		}
	}
	if summary.Total == 0 {
		return summary, nil
	}

	var earliest model.Order
	if err := base().
		Select("id, order_no, status, store_id, created_at, updated_at").
		Order("updated_at ASC, id ASC").
		First(&earliest).Error; err != nil {
		return nil, err
	}
	earliestItem := merchantOrderAlertItem(earliest)
	summary.Earliest = &earliestItem

	var latestRows []model.Order
	if err := base().
		Select("id, order_no, status, store_id, created_at, updated_at").
		Order("updated_at DESC, id DESC").
		Limit(100).
		Find(&latestRows).Error; err != nil {
		return nil, err
	}
	for _, order := range latestRows {
		summary.Alerts = append(summary.Alerts, merchantOrderAlertItem(order))
	}
	if len(summary.Alerts) > 0 {
		latest := summary.Alerts[0]
		summary.Latest = &latest
	}
	return summary, nil
}
