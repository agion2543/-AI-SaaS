package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
)

// Manual-record refunds (方案 A): a merchant who already returned the
// money offline (their own收款码, PaymentChannel "merchant_qr") records the
// refund here afterwards. This path NEVER calls any payment gateway: the
// money moved outside the platform, there is no provider transaction to
// refund, and the order's TransactionNo ("manual-<orderNo>-<unix>") is a
// local marker that must never be sent to Alipay. The gateway path
// (processReservedRefund) and its alipay-only gate are untouched.
//
// The validation chain mirrors processReservedRefund: store_order only,
// reason default/length, idempotency key/fingerprint replay rules,
// unknown-reservation block, confirmed-paid check, order status, and
// remaining-refundable-amount computed from success + reserved
// (processing/unknown/pending_review) records. The only deliberate
// differences are the channel gate (merchant_qr only) and the outcome:
// at or below the cumulative M2 threshold the record is created directly
// as "success" in the same transaction; above it waits as
// "pending_review" for a super-admin decision in ReviewRefund, which
// finalizes manual records without touching the gateway either.
const manualRefundRawPayload = `{"mode":"manual_record"}`

// refundRecordIsManualRecord reports whether a RefundRecord was created by
// the offline manual-record path (RawPayload mode == "manual_record").
// The controller has its own copy for serialization; this one is the
// service-side gate used by ReviewRefund.
func refundRecordIsManualRecord(raw string) bool {
	var payload struct {
		Mode string `json:"mode"`
	}
	if strings.TrimSpace(raw) == "" || json.Unmarshal([]byte(raw), &payload) != nil {
		return false
	}
	return payload.Mode == "manual_record"
}

// recomputeOrderRefundStatusTx refreshes an order's RefundedAmount /
// RefundStatus from its refund records inside the caller's transaction.
// It must be called after the record that triggered the recompute has
// already been written with its final status, so the SUM over "success"
// includes it and the reserved count excludes it.
func recomputeOrderRefundStatusTx(tx *gorm.DB, order *model.Order) error {
	var successfulAmount int64
	if err := tx.Model(&model.RefundRecord{}).
		Where("order_id = ? AND status = ?", order.ID, "success").
		Select("COALESCE(SUM(amount), 0)").Scan(&successfulAmount).Error; err != nil {
		return err
	}
	if successfulAmount > order.RefundedAmount {
		order.RefundedAmount = successfulAmount
	}
	var reservedCount int64
	if err := tx.Model(&model.RefundRecord{}).
		Where("order_id = ? AND status IN ?", order.ID, []string{"processing", "unknown", "pending_review"}).
		Count(&reservedCount).Error; err != nil {
		return err
	}
	if reservedCount > 0 {
		order.RefundStatus = "processing"
	} else if order.RefundedAmount >= order.TotalAmount {
		order.RefundStatus = "full"
	} else if order.RefundedAmount > 0 {
		order.RefundStatus = "partial"
	} else {
		order.RefundStatus = "none"
	}
	return nil
}

// RecordManualRefundMerchantOrder records an offline refund for one of the
// merchant's own orders. It returns the order, the created (or replayed)
// refund record, and whether the record waits for super-admin review.
func (s *OrderService) RecordManualRefundMerchantOrder(merchantID, orderID uint, req dto.RefundOrderRequest, operatorID uint, operatorRole string, audit ...AuditEvent) (*model.Order, *model.RefundRecord, bool, error) {
	order, err := s.orders.FindByMerchantAndID(merchantID, orderID)
	if err != nil {
		return nil, nil, false, errors.New("order not found")
	}
	return s.RecordManualRefund(order, req, operatorID, operatorRole, audit...)
}

// RecordManualRefund records an offline (merchant_qr) refund. No payment
// gateway is consulted at any point: below the review threshold the record
// is final ("success") in the same transaction; above it the record is
// "pending_review" and the order stays "processing" until ReviewRefund
// approves it (also without any gateway call).
func (s *OrderService) RecordManualRefund(order *model.Order, req dto.RefundOrderRequest, operatorID uint, operatorRole string, audit ...AuditEvent) (*model.Order, *model.RefundRecord, bool, error) {
	if order == nil || order.OrderType != "store_order" {
		return nil, nil, false, errors.New("only store orders can be refunded here")
	}
	if req.Amount < 0 {
		return nil, nil, false, errors.New("refund amount must not be negative")
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		reason = "售后退款"
	}
	if len([]rune(reason)) > 255 {
		return nil, nil, false, errors.New("refund reason cannot exceed 255 characters")
	}
	idempotencyKey := strings.TrimSpace(req.IdempotencyKey)
	if len(idempotencyKey) > 120 {
		return nil, nil, false, errors.New("refund idempotency key cannot exceed 120 characters")
	}
	fingerprint, err := refundRequestFingerprint(req, reason, operatorID, operatorRole)
	if err != nil {
		return nil, nil, false, err
	}

	var current model.Order
	var record model.RefundRecord
	replayed := false
	pendingReview := false
	err = s.db.Transaction(func(tx *gorm.DB) error {
		var locked model.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Preload("Store").Preload("Merchant").First(&locked, order.ID).Error; err != nil {
			return err
		}
		if locked.OrderType != "store_order" {
			return errors.New("only store orders can be refunded here")
		}

		if idempotencyKey != "" {
			var existing model.RefundRecord
			lookupErr := tx.Where("order_id = ? AND idempotency_key = ?", locked.ID, idempotencyKey).First(&existing).Error
			if lookupErr == nil {
				if existing.RequestFingerprint != fingerprint {
					return errors.New("refund idempotency key was already used with a different request")
				}
				current = locked
				record = existing
				switch existing.Status {
				case "success":
					replayed = true
					return nil
				case "processing", "unknown":
					return fmt.Errorf("refund request %s is %s and must be reconciled; it will not be dispatched again", existing.RefundNo, existing.Status)
				case "pending_review":
					return fmt.Errorf("refund request %s is pending super-admin review and must be reviewed before it can be dispatched", existing.RefundNo)
				case "review_rejected":
					return fmt.Errorf("refund request %s was rejected during review; use a new idempotency key to retry", existing.RefundNo)
				case "failed":
					return fmt.Errorf("refund request %s was definitively rejected; use a new idempotency key to retry", existing.RefundNo)
				default:
					return fmt.Errorf("refund request %s has unsupported status %q", existing.RefundNo, existing.Status)
				}
			}
			if !errors.Is(lookupErr, gorm.ErrRecordNotFound) {
				return lookupErr
			}
		}

		var unknownCount int64
		if err := tx.Model(&model.RefundRecord{}).Where("order_id = ? AND status = ?", locked.ID, "unknown").Count(&unknownCount).Error; err != nil {
			return err
		}
		if unknownCount > 0 {
			return errors.New("unknown refund reservation must be reconciled before any further refund")
		}

		if !orderHasConfirmedPaidAmount(locked) {
			return errors.New("only confirmed paid orders can be refunded")
		}
		if locked.Status != "received" && locked.Status != "accepted" && locked.Status != "completed" && locked.Status != "closed" {
			return errors.New("order status does not allow refund")
		}
		var totals refundReservationTotals
		if err := tx.Model(&model.RefundRecord{}).
			Where("order_id = ?", locked.ID).
			Select("COALESCE(SUM(CASE WHEN status = 'success' THEN amount ELSE 0 END), 0) AS successful_amount, COALESCE(SUM(CASE WHEN status IN ('processing', 'unknown', 'pending_review') THEN amount ELSE 0 END), 0) AS reserved_amount").
			Scan(&totals).Error; err != nil {
			return err
		}
		committed := locked.RefundedAmount
		if totals.SuccessfulAmount > committed {
			committed = totals.SuccessfulAmount
		}
		remaining := locked.TotalAmount - committed - totals.ReservedAmount
		amount, err := resolveRefundAmountAgainstRemaining(locked, req, remaining)
		if err != nil {
			return err
		}
		// Channel gate (deliberately different from the gateway path):
		// only orders paid through the merchant's own QR code can be
		// recorded offline. Alipay orders have a real provider
		// transaction and must go through the gateway refund entry; any
		// other channel is not an offline merchant_qr payment either.
		if locked.PaymentChannel == "alipay" {
			return errors.New("支付宝渠道订单请走网关退款入口，本入口仅登记商家收款码线下退款")
		}
		if locked.PaymentChannel != "merchant_qr" {
			return errors.New("only merchant_qr orders can be recorded as offline refunds")
		}

		// Cumulative threshold, same anti-splitting rule as the gateway
		// path: successful + reserved + this amount.
		threshold := refundReviewThresholdCentsTx(tx)
		cumulative := committed + totals.ReservedAmount + amount
		needsReview := cumulative > threshold
		recordStatus := "success"
		if needsReview {
			recordStatus = "pending_review"
		}
		refundNo, err := newStableRefundNo()
		if err != nil {
			return err
		}

		record = model.RefundRecord{
			OrderID:            locked.ID,
			MerchantID:         locked.MerchantID,
			StoreID:            locked.StoreID,
			RefundNo:           refundNo,
			TransactionNo:      locked.TransactionNo,
			Amount:             amount,
			Reason:             reason,
			OperatorRole:       operatorRole,
			OperatorID:         operatorID,
			Status:             recordStatus,
			RawPayload:         manualRefundRawPayload,
			RequestFingerprint: fingerprint,
		}
		if idempotencyKey != "" {
			record.IdempotencyKey = &idempotencyKey
		}
		if err := tx.Create(&record).Error; err != nil {
			return err
		}
		if needsReview {
			pendingReview = true
			locked.RefundStatus = "processing"
			locked.OperationLogs = s.appendOrderLog(locked.OperationLogs, "refund_manual_record_pending_review", fmt.Sprintf("线下退款登记已提交，等待超管复核（金额 %s 元，累计退款 %s 元，超过复核阈值 %s 元），退款请求号：%s", formatFen(amount), formatFen(cumulative), formatFen(threshold), refundNo))
		} else {
			locked.RefundedAmount += amount
			if err := recomputeOrderRefundStatusTx(tx, &locked); err != nil {
				return err
			}
			// Wording matters: the money was returned offline by the
			// merchant; never describe this as a channel refund success.
			locked.OperationLogs = s.appendOrderLog(locked.OperationLogs, "refund_manual_record", fmt.Sprintf("线下退款已登记：%s 元，原因：%s，退款请求号：%s（商家线下已退给顾客，平台未经过支付渠道）", formatFen(amount), reason, refundNo))
		}
		if err := tx.Save(&locked).Error; err != nil {
			return err
		}
		if len(audit) > 0 {
			event := audit[0]
			event.Input.TargetType = "order"
			event.Input.TargetID = locked.ID
			event.Input.TargetName = locked.OrderNo
			event.Input.MerchantID = locked.MerchantID
			if event.Input.Detail == nil {
				event.Input.Detail = map[string]interface{}{}
			}
			event.Input.Detail["amount"] = amount
			event.Input.Detail["full_refund"] = req.Full
			event.Input.Detail["reason"] = reason
			event.Input.Detail["refund_no"] = refundNo
			event.Input.Detail["status"] = recordStatus
			event.Input.Detail["threshold_cents"] = threshold
			event.Input.Detail["cumulative_amount"] = cumulative
			event.Input.Detail["manual_record"] = true
			if needsReview {
				event.Input.Detail["phase"] = "review_pending"
			} else {
				event.Input.Detail["phase"] = "manual_record"
			}
			if err := appendOptionalAuditTx(tx, []AuditEvent{event}); err != nil {
				return fmt.Errorf("persist manual refund audit: %w", err)
			}
		}
		current = locked
		return nil
	})
	if err != nil {
		return nil, nil, false, err
	}
	if replayed {
		return &current, &record, false, nil
	}
	return &current, &record, pendingReview, nil
}
