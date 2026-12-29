package service

import (
	"context"
	"log"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-web-gin-health/internal/model"
)

const checkoutOrderExpiryDuration = 10 * time.Minute

// CheckoutOrderExpireTime derives the customer-facing payment deadline;
// non-checkout, paid, and zero-amount orders have none. A rejected
// pending-source payment mark carries its own re-payment deadline,
// which takes precedence over the creation-based window.
func CheckoutOrderExpireTime(order *model.Order) *time.Time {
	if order == nil || order.TotalAmount <= 0 || order.PaidAt != nil || order.CreatedAt.IsZero() {
		return nil
	}
	if order.Status != "pending" && order.Status != "failed" {
		return nil
	}
	// Batch L: a subscription order the merchant already marked paid
	// is awaiting platform reconciliation (the payment_confirming
	// equivalent for platform QR); the 10-minute window must not
	// close it while confirmation is pending.
	if order.OrderType == "merchant_subscription" &&
		orderHasAction(order.OperationLogs, "merchant_subscription_paid_marked") {
		return nil
	}
	if order.PaymentMarkDeadlineAt != nil {
		expiresAt := *order.PaymentMarkDeadlineAt
		return &expiresAt
	}
	expiresAt := order.CreatedAt.Add(checkoutOrderExpiryDuration)
	return &expiresAt
}

// checkoutExpiryDueWhere matches orders whose effective deadline has
// elapsed: the payment-mark deadline when set, otherwise creation+10m.
const checkoutExpiryDueWhere = "((payment_mark_deadline_at IS NOT NULL AND payment_mark_deadline_at <= ?) OR (payment_mark_deadline_at IS NULL AND created_at <= ?))"

func isUnpaidCheckoutExpired(order model.Order, now time.Time) bool {
	expiresAt := CheckoutOrderExpireTime(&order)
	return expiresAt != nil && !now.Before(*expiresAt)
}

func (s *OrderService) expireCheckoutOrderIfDue(orderID uint, now time.Time) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var order model.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&order, orderID).Error; err != nil {
			return err
		}
		if !isUnpaidCheckoutExpired(order, now) {
			return nil
		}
		if err := assertOrderUnpaidMoneyClearTx(tx, &order); err != nil {
			// Deadline elapsed but money state is unprovable: leave
			// the order untouched for manual handling.
			return nil
		}
		order.Status = "closed"
		clearPaymentMarkProjection(&order)
		order.OperationLogs = s.appendOrderLog(order.OperationLogs, "checkout_expired", "未付款订单超过10分钟有效期，系统已关闭")
		result := tx.Model(&model.Order{}).
			Where("id = ? AND total_amount > ? AND paid_at IS NULL AND status IN ? AND "+checkoutExpiryDueWhere,
				order.ID, 0, []string{"pending", "failed"}, now, now.Add(-checkoutOrderExpiryDuration)).
			Updates(map[string]interface{}{"status": order.Status, "operation_logs": order.OperationLogs, "payment_mark_previous_status": "", "payment_mark_deadline_at": nil})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 1 {
			return NewShareService(tx).ReleaseCouponForOrder(&order)
		}
		return nil
	})
}

// ExpireUnpaidCheckoutOrders closes unpaid checkout orders whose creation-based
// 10-minute payment window has elapsed. Expiration never records payment or
// grants benefits; static QR receipts remain manual-only.
func (s *OrderService) ExpireUnpaidCheckoutOrders(now time.Time) (int64, error) {
	cutoff := now.Add(-checkoutOrderExpiryDuration)
	var expired int64
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var orders []model.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("total_amount > ? AND paid_at IS NULL AND status IN ? AND "+checkoutExpiryDueWhere,
				0, []string{"pending", "failed"}, now, cutoff).
			Order("id ASC").
			Find(&orders).Error; err != nil {
			return err
		}
		for _, order := range orders {
			if !isUnpaidCheckoutExpired(order, now) {
				continue
			}
			if err := assertOrderUnpaidMoneyClearTx(tx, &order); err != nil {
				// One blocked order must not roll back the sweep.
				log.Printf("checkout expiry blocked for order %d: %v", order.ID, err)
				continue
			}
			order.Status = "closed"
			clearPaymentMarkProjection(&order)
			order.OperationLogs = s.appendOrderLog(order.OperationLogs, "checkout_expired", "未付款订单超过10分钟有效期，系统已关闭")
			result := tx.Model(&model.Order{}).
				Where("id = ? AND total_amount > ? AND paid_at IS NULL AND status IN ? AND "+checkoutExpiryDueWhere,
					order.ID, 0, []string{"pending", "failed"}, now, cutoff).
				Updates(map[string]interface{}{"status": order.Status, "operation_logs": order.OperationLogs, "payment_mark_previous_status": "", "payment_mark_deadline_at": nil})
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 1 {
				if err := NewShareService(tx).ReleaseCouponForOrder(&order); err != nil {
					return err
				}
			}
			expired += result.RowsAffected
		}
		return nil
	})
	return expired, err
}

// RunCheckoutOrderExpiryWorker performs an initial sweep and then periodically
// closes expired checkouts. Callback handling also checks the deadline inline,
// so correctness does not depend on the sweep interval.
func (s *OrderService) RunCheckoutOrderExpiryWorker(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = time.Minute
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	runSweep := func() {
		count, err := s.ExpireUnpaidCheckoutOrders(time.Now())
		if err != nil {
			log.Printf("checkout order expiry sweep failed: %v", err)
			return
		}
		if count > 0 {
			log.Printf("closed %d expired unpaid checkout orders", count)
		}
	}
	runSweep()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			runSweep()
		}
	}
}
