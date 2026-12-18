package service

import (
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
)

// Payment-mark rejection reason codes (preset, customer-visible in C3).
// The free-text note is optional and length-capped; it lives only on
// the append-only event row, never in audit detail or an order-level
// projection column.
var paymentMarkReasonCodes = map[string]bool{
	"not_received":    true,
	"amount_mismatch": true,
	"wrong_account":   true,
	"other":           true,
}

var errPaymentMarkChainMalformed = errors.New("付款标记记录异常，资金状态无法确认，请联系平台处理")

// unclearPaymentRecordStatuses are payment facts that make an order's
// money state unprovable for cancel/expiry/restricted-confirm purposes.
// A failed record moved no money and never blocks.
var unclearPaymentRecordStatuses = []string{
	"success", "processing", "unknown",
	model.PaymentStatusPaidReviewRequired, "duplicate_success",
}

func validPaymentMarkPreviousStatus(status string) bool {
	return status == "pending" || status == "submitted" || status == "preparing"
}

// loadCurrentPaymentMarkEvents returns the current cycle's events in
// insertion order. Order is proven by (cycle, id, event_type sequence),
// never by created_at.
func loadCurrentPaymentMarkEvents(tx *gorm.DB, order *model.Order) ([]model.OrderPaymentMarkEvent, error) {
	var events []model.OrderPaymentMarkEvent
	if order.PaymentMarkCycle == 0 {
		return events, nil
	}
	if err := tx.Where("order_id = ? AND cycle = ?", order.ID, order.PaymentMarkCycle).
		Order("id ASC").Find(&events).Error; err != nil {
		return nil, err
	}
	return events, nil
}

// validatePaymentMarkChain checks the structural shape of one cycle's
// event chain against the order row. It does not check the projection
// columns; callers compare those for their own state.
func validatePaymentMarkChain(order *model.Order, events []model.OrderPaymentMarkEvent) error {
	if order.MerchantID == nil || len(events) == 0 || len(events) > 3 {
		return errPaymentMarkChainMalformed
	}
	previous := events[0].PreviousStatus
	if !validPaymentMarkPreviousStatus(previous) {
		return errPaymentMarkChainMalformed
	}
	types := make([]string, len(events))
	for i, event := range events {
		types[i] = event.EventType
		if event.OrderID != order.ID || event.MerchantID != *order.MerchantID ||
			event.Cycle != order.PaymentMarkCycle || event.PreviousStatus != previous ||
			event.Result != "success" || event.AmountCents <= 0 {
			return errPaymentMarkChainMalformed
		}
		switch event.EventType {
		case "marked":
			if event.StatusBefore != previous || event.StatusAfter != "payment_confirming" ||
				event.ReasonCode != "" || event.ReasonNote != "" || event.PaymentDeadlineAt != nil {
				return errPaymentMarkChainMalformed
			}
		case "rejected":
			if event.StatusBefore != "payment_confirming" || event.StatusAfter != previous ||
				!paymentMarkReasonCodes[event.ReasonCode] || len([]rune(event.ReasonNote)) > 120 {
				return errPaymentMarkChainMalformed
			}
			if previous == "pending" && event.PaymentDeadlineAt == nil {
				return errPaymentMarkChainMalformed
			}
			if previous != "pending" && event.PaymentDeadlineAt != nil {
				return errPaymentMarkChainMalformed
			}
		case "confirmed":
			// The accepted-before form is deliberately narrow: only a
			// submitted-source cycle that was rejected, then accepted
			// as a deferred-settlement order, may confirm from
			// accepted (and stays accepted). It is not a general
			// relaxation for other source statuses.
			acceptedAfterReject := previous == "submitted" &&
				event.StatusBefore == "accepted" && event.StatusAfter == "accepted"
			if (!acceptedAfterReject &&
				event.StatusBefore != "payment_confirming" && event.StatusBefore != previous) ||
				(event.StatusAfter != "received" && event.StatusAfter != "accepted") ||
				event.ReasonCode != "" || event.ReasonNote != "" || event.PaymentDeadlineAt != nil {
				return errPaymentMarkChainMalformed
			}
		default:
			return errPaymentMarkChainMalformed
		}
	}
	sequence := strings.Join(types, ",")
	switch sequence {
	case "marked", "marked,rejected", "marked,confirmed", "marked,rejected,confirmed":
	default:
		return errPaymentMarkChainMalformed
	}
	// Confirming from accepted is only reachable through a rejected
	// submitted-source cycle; a direct marked->confirmed chain can
	// never legitimately record accepted as its before-status.
	if last := events[len(events)-1]; last.EventType == "confirmed" &&
		last.StatusBefore == "accepted" && sequence != "marked,rejected,confirmed" {
		return errPaymentMarkChainMalformed
	}
	return nil
}

func paymentMarkChainTypes(events []model.OrderPaymentMarkEvent) string {
	types := make([]string, len(events))
	for i, event := range events {
		types[i] = event.EventType
	}
	return strings.Join(types, ",")
}

// paymentMarkDeadlineProjectionConsistent reports whether the order's
// deadline projection matches the current cycle's rejected event:
// a pending-source rejection grants a re-payment window, so both
// must be non-nil and equal; submitted/preparing sources have no
// payment window, so both must be nil. Any mismatch is malformed
// evidence and callers must fail closed rather than guess.
func paymentMarkDeadlineProjectionConsistent(order *model.Order, rejected *model.OrderPaymentMarkEvent) bool {
	if rejected.PreviousStatus == "pending" {
		return order.PaymentMarkDeadlineAt != nil && rejected.PaymentDeadlineAt != nil &&
			order.PaymentMarkDeadlineAt.UnixMilli() == rejected.PaymentDeadlineAt.UnixMilli()
	}
	return order.PaymentMarkDeadlineAt == nil && rejected.PaymentDeadlineAt == nil
}

// assertOrderUnpaidMoneyClearTx is the shared funds guard for the two
// cancel paths and every expiry entry: the order must be provably
// unpaid (no PaidAt, no refund facts, no unclear payment record) and
// its payment-mark chain, when present, must be a consistent rejected
// cycle for a pending/failed order. It is deliberately stricter than
// the P0 close money gate, which also allows paid-and-fully-refunded
// closes; neither calls nor modifies that gate.
func assertOrderUnpaidMoneyClearTx(tx *gorm.DB, order *model.Order) error {
	if order.PaidAt != nil || order.RefundedAmount != 0 ||
		(order.RefundStatus != "" && order.RefundStatus != "none") {
		return errors.New("订单资金状态无法确认，不能取消或关闭，请联系商家核实")
	}
	var refundCount int64
	if err := tx.Model(&model.RefundRecord{}).Where("order_id = ?", order.ID).Count(&refundCount).Error; err != nil {
		return errors.New("退款记录查询失败，资金状态无法确认，已拒绝处理")
	}
	if refundCount > 0 {
		return errors.New("订单存在退款记录，资金状态无法确认，不能取消或关闭，请联系商家核实")
	}
	var paymentCount int64
	if err := tx.Model(&model.PaymentRecord{}).
		Where("order_id = ? AND status IN ?", order.ID, unclearPaymentRecordStatuses).
		Count(&paymentCount).Error; err != nil {
		return errors.New("支付记录查询失败，资金状态无法确认，已拒绝处理")
	}
	if paymentCount > 0 {
		return errors.New("订单存在未核实的支付记录，资金状态无法确认，不能取消或关闭，请联系商家核实")
	}
	if order.PaymentMarkCycle == 0 {
		if order.PaymentMarkPreviousStatus != "" || order.PaymentMarkDeadlineAt != nil {
			return errPaymentMarkChainMalformed
		}
		return nil
	}
	events, err := loadCurrentPaymentMarkEvents(tx, order)
	if err != nil {
		return err
	}
	if err := validatePaymentMarkChain(order, events); err != nil {
		return err
	}
	// A pending/failed order with a live cycle is only consistent as a
	// rejected pending-source cycle awaiting re-payment.
	if paymentMarkChainTypes(events) != "marked,rejected" ||
		events[0].PreviousStatus != "pending" ||
		order.PaymentMarkPreviousStatus != "pending" ||
		!paymentMarkDeadlineProjectionConsistent(order, &events[1]) {
		return errPaymentMarkChainMalformed
	}
	return nil
}

// clearPaymentMarkProjection ends the current cycle's projection while
// keeping the cycle watermark monotonic; history stays in the event
// table.
func clearPaymentMarkProjection(order *model.Order) {
	order.PaymentMarkPreviousStatus = ""
	order.PaymentMarkDeadlineAt = nil
}

func insertPaymentMarkEventTx(tx *gorm.DB, event *model.OrderPaymentMarkEvent) error {
	if event.CreatedAt.IsZero() {
		event.CreatedAt = time.Now()
	}
	event.Result = "success"
	return tx.Create(event).Error
}

// CurrentPaymentMarkRejection derives the customer-visible rejection
// for the order's current cycle only. A newer cycle, a confirmed
// cycle, or any malformed chain yields nil rather than a guessed or
// stale reason. C3 renders this; C1 adds no client-visible field.
func (s *OrderService) CurrentPaymentMarkRejection(order *model.Order) (*model.OrderPaymentMarkEvent, error) {
	if order == nil || order.PaymentMarkCycle == 0 {
		return nil, nil
	}
	events, err := loadCurrentPaymentMarkEvents(s.db, order)
	if err != nil {
		return nil, err
	}
	if err := validatePaymentMarkChain(order, events); err != nil {
		return nil, nil
	}
	if paymentMarkChainTypes(events) != "marked,rejected" ||
		order.Status != events[0].PreviousStatus ||
		order.PaymentMarkPreviousStatus != events[0].PreviousStatus {
		return nil, nil
	}
	// The deadline projection must agree with the rejected event
	// before its reason may be shown as current; a missing or wrong
	// projection is malformed evidence, never a reason to guess.
	if !paymentMarkDeadlineProjectionConsistent(order, &events[1]) {
		return nil, errPaymentMarkChainMalformed
	}
	rejected := events[1]
	return &rejected, nil
}

// RejectMerchantOrderPaymentMark records that the merchant could not
// verify the customer's reported payment and restores the order to its
// pre-mark status. It writes no PaidAt, payment or refund record and
// releases no coupon or table; a pending-source order gets a fresh
// 10-minute re-payment window. Repeating the rejection is idempotent.
func (s *OrderService) RejectMerchantOrderPaymentMark(merchantID, orderID uint, req dto.RejectPaymentMarkRequest, audit ...AuditEvent) (*model.Order, error) {
	reasonCode := strings.TrimSpace(req.ReasonCode)
	reasonNote := strings.TrimSpace(req.ReasonNote)
	if !paymentMarkReasonCodes[reasonCode] {
		return nil, errors.New("请选择驳回原因")
	}
	if len([]rune(reasonNote)) > 120 {
		return nil, errors.New("补充说明不能超过120个字符")
	}
	var result model.Order
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var order model.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Preload("Store").
			Where("merchant_id = ? AND id = ?", merchantID, orderID).First(&order).Error; err != nil {
			return errors.New("order not found")
		}
		if order.OrderType != "store_order" {
			return errors.New("order not found")
		}
		if order.PaymentMarkCycle > 0 && order.PaidAt == nil &&
			order.Status == order.PaymentMarkPreviousStatus &&
			validPaymentMarkPreviousStatus(order.Status) {
			events, err := loadCurrentPaymentMarkEvents(tx, &order)
			if err != nil {
				return err
			}
			if validatePaymentMarkChain(&order, events) == nil &&
				paymentMarkChainTypes(events) == "marked,rejected" &&
				events[0].PreviousStatus == order.Status {
				// Idempotent replay is only a success when the
				// deadline projection still matches the rejected
				// event; otherwise the evidence is malformed and
				// the repeat must fail closed, not report success.
				if !paymentMarkDeadlineProjectionConsistent(&order, &events[1]) {
					return errPaymentMarkChainMalformed
				}
				result = order
				return nil
			}
		}
		if order.Status != "payment_confirming" {
			switch order.Status {
			case "closed":
				return errors.New("订单已取消，不能驳回付款标记")
			case "completed":
				return errors.New("订单已完成，不能驳回付款标记")
			default:
				return errors.New("当前订单状态不能驳回付款标记，请刷新后重试")
			}
		}
		if order.PaidAt != nil {
			return errors.New("订单已确认收款，不能驳回付款标记")
		}
		if order.TotalAmount <= 0 {
			return errors.New("该订单无需付款，不能驳回付款标记")
		}
		if order.PaymentMarkCycle == 0 {
			return errors.New("该订单付款标记记录不完整，不能驳回；请核实实际到账后确认收款，或联系平台处理")
		}
		events, err := loadCurrentPaymentMarkEvents(tx, &order)
		if err != nil {
			return err
		}
		if err := validatePaymentMarkChain(&order, events); err != nil {
			return err
		}
		if paymentMarkChainTypes(events) != "marked" ||
			order.PaymentMarkPreviousStatus != events[0].PreviousStatus ||
			order.PaymentMarkDeadlineAt != nil {
			return errPaymentMarkChainMalformed
		}
		if err := assertNoUnclearMoneyFactsTx(tx, &order); err != nil {
			return err
		}
		previous := events[0].PreviousStatus
		var deadline *time.Time
		if previous == "pending" {
			value := time.Now().Add(checkoutOrderExpiryDuration)
			deadline = &value
		}
		actorID, actorRole := uint(0), ""
		if len(audit) > 0 {
			actorID = audit[0].Actor.ID
			actorRole = audit[0].Actor.Type
		}
		event := &model.OrderPaymentMarkEvent{
			OrderID: order.ID, MerchantID: merchantID, Cycle: order.PaymentMarkCycle,
			EventType: "rejected", PreviousStatus: previous,
			StatusBefore: "payment_confirming", StatusAfter: previous,
			AmountCents: order.TotalAmount, ReasonCode: reasonCode, ReasonNote: reasonNote,
			PaymentDeadlineAt: deadline, ActorID: actorID, ActorRole: actorRole,
		}
		if err := insertPaymentMarkEventTx(tx, event); err != nil {
			return err
		}
		order.Status = previous
		order.PaymentMarkDeadlineAt = deadline
		order.OperationLogs = s.appendOrderLog(order.OperationLogs, "payment_mark_rejected", "商家暂未核实到这笔付款，已退回等待顾客核对")
		if err := tx.Save(&order).Error; err != nil {
			return err
		}
		if len(audit) > 0 {
			auditEvent := audit[0]
			auditEvent.Input.Action = "merchant_order_payment_mark_reject"
			auditEvent.Input.TargetType = "order"
			auditEvent.Input.TargetID = order.ID
			auditEvent.Input.TargetName = order.OrderNo
			auditEvent.Input.MerchantID = &merchantID
			auditEvent.Input.Detail = map[string]interface{}{
				"status_before":         "payment_confirming",
				"status_after":          previous,
				"amount_cents":          order.TotalAmount,
				"result":                "rejected",
				"payment_mark_cycle":    order.PaymentMarkCycle,
				"payment_mark_event_id": event.ID,
			}
			if err := appendOptionalAuditTx(tx, []AuditEvent{auditEvent}); err != nil {
				return err
			}
		}
		result = order
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// assertNoUnclearMoneyFactsTx rejects when refund or unclear payment
// facts exist, without the pending-cycle shape checks of the
// cancel/expiry guard.
func assertNoUnclearMoneyFactsTx(tx *gorm.DB, order *model.Order) error {
	if order.RefundedAmount != 0 || (order.RefundStatus != "" && order.RefundStatus != "none") {
		return errors.New("订单存在退款事实，资金状态无法确认，已拒绝处理")
	}
	var refundCount int64
	if err := tx.Model(&model.RefundRecord{}).Where("order_id = ?", order.ID).Count(&refundCount).Error; err != nil {
		return errors.New("退款记录查询失败，资金状态无法确认，已拒绝处理")
	}
	if refundCount > 0 {
		return errors.New("订单存在退款记录，资金状态无法确认，已拒绝处理")
	}
	var paymentCount int64
	if err := tx.Model(&model.PaymentRecord{}).
		Where("order_id = ? AND status IN ?", order.ID, unclearPaymentRecordStatuses).
		Count(&paymentCount).Error; err != nil {
		return errors.New("支付记录查询失败，资金状态无法确认，已拒绝处理")
	}
	if paymentCount > 0 {
		return errors.New("订单存在未核实的支付记录，资金状态无法确认，已拒绝处理")
	}
	return nil
}

// paymentMarkConfirmPlan decides, inside the confirm transaction,
// whether a confirmed event must be written and whether the pending
// restricted-confirm path applies. A zero cycle (never marked or a
// legacy order) keeps the original confirm behaviour and writes no
// event; a malformed live chain fails closed.
type paymentMarkConfirmPlan struct {
	writeConfirmed  bool
	restricted      bool
	rejectedEventID uint
	previousStatus  string
}

func planPaymentMarkConfirmTx(tx *gorm.DB, order *model.Order, merchantID uint) (paymentMarkConfirmPlan, error) {
	var plan paymentMarkConfirmPlan
	if order.PaymentMarkCycle == 0 {
		if order.PaymentMarkPreviousStatus != "" || order.PaymentMarkDeadlineAt != nil {
			return plan, errPaymentMarkChainMalformed
		}
		if order.Status == "pending" {
			return plan, errors.New("顾客尚未标记付款，不能确认收款")
		}
		return plan, nil
	}
	events, err := loadCurrentPaymentMarkEvents(tx, order)
	if err != nil {
		return plan, err
	}
	if err := validatePaymentMarkChain(order, events); err != nil {
		return plan, err
	}
	previous := events[0].PreviousStatus
	plan.previousStatus = previous
	if order.PaymentMarkPreviousStatus != previous {
		return plan, errPaymentMarkChainMalformed
	}
	switch order.Status {
	case "payment_confirming":
		if paymentMarkChainTypes(events) != "marked" || order.PaymentMarkDeadlineAt != nil {
			return plan, errPaymentMarkChainMalformed
		}
		plan.writeConfirmed = true
		return plan, nil
	case "pending":
		// Restricted confirm: only a complete current-cycle
		// [marked, rejected] chain for a pending-source merchant-QR
		// order, with matching amounts and no unclear money facts,
		// may confirm. The projection alone never suffices.
		if previous != "pending" || paymentMarkChainTypes(events) != "marked,rejected" ||
			order.PaymentChannel != "merchant_qr" ||
			events[0].AmountCents != order.TotalAmount ||
			events[1].AmountCents != order.TotalAmount ||
			!paymentMarkDeadlineProjectionConsistent(order, &events[1]) {
			return plan, errors.New("顾客尚未标记付款，不能确认收款")
		}
		if err := assertNoUnclearMoneyFactsTx(tx, order); err != nil {
			return plan, err
		}
		plan.writeConfirmed = true
		plan.restricted = true
		plan.rejectedEventID = events[1].ID
		return plan, nil
	case "submitted", "preparing":
		if previous != order.Status || paymentMarkChainTypes(events) != "marked,rejected" ||
			!paymentMarkDeadlineProjectionConsistent(order, &events[1]) {
			return plan, errPaymentMarkChainMalformed
		}
		plan.writeConfirmed = true
		plan.rejectedEventID = events[1].ID
		return plan, nil
	case "accepted":
		// Deferred-settlement path: submitted -> payment_confirming
		// -> rejected back to submitted -> merchant accepts ->
		// merchant verifies arrival and confirms. Only that exact
		// shape may confirm with a live cycle: submitted source,
		// complete current-cycle [marked, rejected] chain, merchant
		// and amount evidence matching the order, no deadline
		// projection, and no unclear money facts. Other sources
		// (pending/preparing) can never legally reach accepted with
		// an unclosed cycle and fail closed. Orders with no mark
		// cycle never reach here and keep the original confirm path.
		if previous != "submitted" || paymentMarkChainTypes(events) != "marked,rejected" ||
			order.MerchantID == nil || *order.MerchantID != merchantID ||
			events[0].AmountCents != order.TotalAmount ||
			events[1].AmountCents != order.TotalAmount ||
			!paymentMarkDeadlineProjectionConsistent(order, &events[1]) {
			return plan, errPaymentMarkChainMalformed
		}
		if err := assertNoUnclearMoneyFactsTx(tx, order); err != nil {
			return plan, err
		}
		plan.writeConfirmed = true
		plan.rejectedEventID = events[1].ID
		return plan, nil
	default:
		// completed/closed with an unclosed live cycle cannot arise
		// from the legal transitions; fail closed. Callers map the
		// ordinary status errors before reaching here where the
		// status itself is the problem.
		return plan, errPaymentMarkChainMalformed
	}
}
