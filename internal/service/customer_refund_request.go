package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
)

// CustomerRefundRequest is a request for the merchant to handle a refund.
// It is deliberately not a RefundRecord: submitting it moves no money and
// changes neither order status nor refunded amount. The merchant still
// executes/records any actual refund through the existing refund paths.
type CustomerRefundRequest struct {
	Status      string `json:"status"` // none|pending|processing|recorded|rejected
	AmountCents int64  `json:"amount_cents,omitempty"`
	Reason      string `json:"reason,omitempty"`
	RequestedAt string `json:"requested_at,omitempty"`
	HandledAt   string `json:"handled_at,omitempty"`
	HandleNote  string `json:"handle_note,omitempty"`
	CanRequest  bool   `json:"can_request"`
}

func parseOrderOperationLogs(raw string) []OrderOperationLog {
	var logs []OrderOperationLog
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &logs)
	}
	return logs
}

func customerRefundRequestState(order *model.Order) CustomerRefundRequest {
	state := CustomerRefundRequest{Status: "none"}
	if order == nil {
		return state
	}
	remaining := order.TotalAmount - order.RefundedAmount
	state.CanRequest = order.OrderType == "store_order" && order.PaidAt != nil && remaining > 0 &&
		order.RefundStatus != "processing" &&
		order.Status != "closed" && order.Status != "cancelled" && order.Status != "payment_confirming"
	logs := parseOrderOperationLogs(order.OperationLogs)
	requestIdx := -1
	for i, log := range logs {
		if log.Action == "customer_refund_requested" {
			requestIdx = i
		}
	}
	if requestIdx < 0 {
		return state
	}
	req := logs[requestIdx]
	state.Status = "pending"
	state.AmountCents = req.AmountCents
	state.Reason = req.Reason
	state.RequestedAt = req.Time
	for _, log := range logs[requestIdx+1:] {
		switch log.Action {
		case "customer_refund_request_rejected":
			state.Status = "rejected"
			state.HandledAt = log.Time
			state.HandleNote = log.Reason
		case "refund_processing", "refund_pending_review", "refund_manual_record_pending_review", "refund_unknown":
			if state.Status != "recorded" {
				state.Status = "processing"
				state.HandledAt = log.Time
			}
		case "refund", "refund_manual_record", "refund_review_approved":
			state.Status = "recorded"
			state.HandledAt = log.Time
		}
	}
	if state.Status == "pending" || state.Status == "processing" {
		state.CanRequest = false
	}
	return state
}

// CustomerRefundRequestState exposes the derived request state for serializers.
func CustomerRefundRequestState(order *model.Order) CustomerRefundRequest {
	return customerRefundRequestState(order)
}

func appendStructuredOrderLog(raw string, entry OrderOperationLog) string {
	logs := parseOrderOperationLogs(raw)
	if entry.Time == "" {
		entry.Time = time.Now().Format(time.RFC3339)
	}
	logs = append(logs, entry)
	b, err := json.Marshal(logs)
	if err != nil {
		return raw
	}
	return string(b)
}

func (s *OrderService) RequestCustomerRefund(orderNo, accessToken string, req dto.CustomerRefundRequest) (*model.Order, CustomerRefundRequest, error) {
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		return nil, CustomerRefundRequest{}, errors.New("请填写退款申请原因")
	}
	if len([]rune(reason)) > 255 {
		return nil, CustomerRefundRequest{}, errors.New("退款申请原因不能超过255字")
	}
	if req.AmountCents < 0 {
		return nil, CustomerRefundRequest{}, errors.New("申请金额不能为负数")
	}
	order, err := s.PublicOrderDetail(orderNo, accessToken)
	if err != nil {
		return nil, CustomerRefundRequest{}, err
	}
	var updated model.Order
	err = s.db.Transaction(func(tx *gorm.DB) error {
		var locked model.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&locked, order.ID).Error; err != nil {
			return errors.New("order not found")
		}
		if locked.OrderType != "store_order" || !customerOrderAccessTokenMatches(&locked, accessToken) {
			return errors.New("order not found")
		}
		state := customerRefundRequestState(&locked)
		if state.Status == "pending" || state.Status == "processing" {
			updated = locked // idempotent: one open request at a time
			return nil
		}
		if !state.CanRequest {
			switch {
			case locked.PaidAt == nil:
				return errors.New("商家尚未确认收款，不能申请退款；未付款可取消订单或联系门店")
			case locked.TotalAmount-locked.RefundedAmount <= 0:
				return errors.New("该订单已无可申请退款金额")
			case locked.RefundStatus == "processing":
				return errors.New("已有退款正在处理中，请勿重复申请")
			default:
				return errors.New("当前订单状态不能申请退款，请联系门店")
			}
		}
		amount := req.AmountCents
		remaining := locked.TotalAmount - locked.RefundedAmount
		if amount == 0 {
			amount = remaining
		}
		if amount > remaining {
			return errors.New("申请金额不能超过剩余可退金额")
		}
		locked.OperationLogs = appendStructuredOrderLog(locked.OperationLogs, OrderOperationLog{
			Action:      "customer_refund_requested",
			Text:        fmt.Sprintf("顾客申请退款 %s 元，原因：%s（仅申请，未执行退款）", formatFen(amount), reason),
			AmountCents: amount,
			Reason:      reason,
		})
		if err := tx.Model(&model.Order{}).Where("id = ?", locked.ID).Update("operation_logs", locked.OperationLogs).Error; err != nil {
			return err
		}
		updated = locked
		return nil
	})
	if err != nil {
		return nil, CustomerRefundRequest{}, err
	}
	if err := NewTableOrderingService(s.db, s).AttachTableNumber(&updated); err != nil {
		return nil, CustomerRefundRequest{}, err
	}
	return &updated, customerRefundRequestState(&updated), nil
}

// RejectCustomerRefundRequest records the merchant declining the request.
// It does not close the order or alter any payment/refund fact.
func (s *OrderService) RejectCustomerRefundRequest(merchantID, orderID uint, reason string) (*model.Order, CustomerRefundRequest, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, CustomerRefundRequest{}, errors.New("请填写拒绝退款申请的原因")
	}
	if len([]rune(reason)) > 255 {
		return nil, CustomerRefundRequest{}, errors.New("拒绝原因不能超过255字")
	}
	var updated model.Order
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var locked model.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND merchant_id = ? AND order_type = ?", orderID, merchantID, "store_order").
			First(&locked).Error; err != nil {
			return errors.New("order not found")
		}
		state := customerRefundRequestState(&locked)
		if state.Status != "pending" {
			return errors.New("当前没有待处理的顾客退款申请")
		}
		locked.OperationLogs = appendStructuredOrderLog(locked.OperationLogs, OrderOperationLog{
			Action: "customer_refund_request_rejected",
			Text:   fmt.Sprintf("商家拒绝顾客退款申请，原因：%s（订单与支付状态不变）", reason),
			Reason: reason,
		})
		if err := tx.Model(&model.Order{}).Where("id = ?", locked.ID).Update("operation_logs", locked.OperationLogs).Error; err != nil {
			return err
		}
		updated = locked
		return nil
	})
	if err != nil {
		return nil, CustomerRefundRequest{}, err
	}
	return &updated, customerRefundRequestState(&updated), nil
}
