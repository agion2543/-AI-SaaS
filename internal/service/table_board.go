package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-web-gin-health/internal/model"
)

const (
	tableSessionDining   = "dining"
	tableSessionCleaning = "cleaning"
)

const (
	TableBoardStatusAvailable                   = "available"
	TableBoardStatusOrdering                    = "ordering"
	TableBoardStatusAwaitingPayment             = "awaiting_payment"
	TableBoardStatusAwaitingPaymentConfirmation = "awaiting_payment_confirmation"
	TableBoardStatusAwaitingAcceptance          = "awaiting_acceptance"
	TableBoardStatusPreparing                   = "preparing"
	TableBoardStatusDining                      = "dining"
	TableBoardStatusCleaning                    = "cleaning"
	TableBoardStatusException                   = "exception"
)

const (
	TableBoardActionViewOrder      = "view_order"
	TableBoardActionConfirmPayment = "confirm_payment"
	TableBoardActionAcceptOrder    = "accept_order"
	TableBoardActionCompleteOrder  = "complete_order"
	TableBoardActionPrintReceipt   = "print_receipt"
	TableBoardActionMarkLeft       = "mark_left"
	TableBoardActionFinishCleaning = "finish_cleaning"
	TableBoardActionReleaseTable   = "release_table"
)

var (
	ErrTableBoardStoreNotFound       = errors.New("门店不存在或无权管理")
	ErrTableBoardTableNotFound       = errors.New("桌位不存在或已停用")
	ErrTableBoardInvalidTransition   = errors.New("当前桌位状态不允许执行该操作")
	ErrTableBoardInvalidAction       = errors.New("无效的桌台操作")
	ErrTableBoardSessionInconsistent = errors.New("桌位会话状态异常，请联系门店处理")
)

type TableBoardOrderSummary struct {
	ID                 uint       `json:"id"`
	OrderNo            string     `json:"order_no"`
	TotalAmount        int64      `json:"total_amount"`
	RefundedAmount     int64      `json:"refunded_amount"`
	ItemCount          int        `json:"item_count"`
	Status             string     `json:"status"`
	StatusLabel        string     `json:"status_label"`
	PaymentStatus      string     `json:"payment_status"`
	PaymentStatusLabel string     `json:"payment_status_label"`
	RefundStatus       string     `json:"refund_status"`
	CreatedAt          time.Time  `json:"created_at"`
	PaidAt             *time.Time `json:"paid_at,omitempty"`
}

type TableBoardTable struct {
	TableNo       int                     `json:"table_no"`
	TableLabel    string                  `json:"table_label"`
	Status        string                  `json:"status"`
	StatusLabel   string                  `json:"status_label"`
	Attention     bool                    `json:"attention"`
	OccupiedSince *time.Time              `json:"occupied_since,omitempty"`
	StatusSince   *time.Time              `json:"status_since,omitempty"`
	UpdatedAt     *time.Time              `json:"updated_at,omitempty"`
	CartItemCount int                     `json:"cart_item_count"`
	CartAmount    int64                   `json:"cart_amount"`
	ItemCount     int                     `json:"item_count"`
	TotalAmount   int64                   `json:"total_amount"`
	SessionStatus string                  `json:"session_status,omitempty"`
	Order         *TableBoardOrderSummary `json:"order,omitempty"`
	Actions       []string                `json:"actions"`
}

type TableBoardView struct {
	StoreID     uint              `json:"store_id"`
	StoreName   string            `json:"store_name"`
	GeneratedAt time.Time         `json:"generated_at"`
	TableCount  int               `json:"table_count"`
	Counts      map[string]int    `json:"counts"`
	Tables      []TableBoardTable `json:"tables"`
}

func tableBoardStatusLabel(status string) string {
	switch status {
	case TableBoardStatusAvailable:
		return "空闲"
	case TableBoardStatusOrdering:
		return "点单中"
	case TableBoardStatusAwaitingPayment:
		return "待付款"
	case TableBoardStatusAwaitingPaymentConfirmation:
		return "待核对收款"
	case TableBoardStatusAwaitingAcceptance:
		return "待接单"
	case TableBoardStatusPreparing:
		return "制作中/待出餐"
	case TableBoardStatusDining:
		return "就餐中"
	case TableBoardStatusCleaning:
		return "待清台"
	case TableBoardStatusException:
		return "异常"
	default:
		return "异常"
	}
}

func tableBoardOrderStatusLabel(status string) string {
	switch status {
	case "pending":
		return "待付款"
	case "failed":
		return "支付未完成"
	case "payment_confirming":
		return "待核对收款"
	case "submitted":
		return "已提交"
	case "received":
		return "待接单"
	case "paid":
		return "已付款"
	case "accepted":
		return "已接单"
	case "preparing":
		return "制作中"
	case "completed":
		return "已出餐"
	case "closed":
		return "已关闭"
	case "cancelled":
		return "已取消"
	default:
		return "状态异常"
	}
}

func orderRequiresManualPaymentReview(order *model.Order) bool {
	if order == nil {
		return false
	}
	return orderHasAction(order.OperationLogs, "late_payment_exception") ||
		orderHasAction(order.OperationLogs, "duplicate_payment_exception")
}

func tableBoardPaymentStatus(order model.Order) (string, string) {
	if orderRequiresManualPaymentReview(&order) {
		return model.PaymentStatusPaidReviewRequired, "已付款待人工核对"
	}
	if order.TotalAmount <= 0 {
		return "no_payment_required", "无需付款"
	}
	if order.PaidAt != nil {
		return "paid", "已确认收款"
	}
	if order.Status == "payment_confirming" {
		return "confirming", "顾客已标记付款，待商家核对"
	}
	return "unpaid", "未确认收款"
}

func tableBoardOrderItemCount(order model.Order) int {
	var snapshots []StoreOrderItemSnapshot
	if err := json.Unmarshal([]byte(order.Items), &snapshots); err != nil {
		return 0
	}
	count := 0
	for _, snapshot := range snapshots {
		if snapshot.Quantity > 0 {
			count += snapshot.Quantity
		}
	}
	return count
}

func tableBoardOrderSummary(order model.Order) *TableBoardOrderSummary {
	paymentStatus, paymentLabel := tableBoardPaymentStatus(order)
	refundStatus := strings.TrimSpace(order.RefundStatus)
	if refundStatus == "" {
		refundStatus = "none"
	}
	return &TableBoardOrderSummary{
		ID:                 order.ID,
		OrderNo:            order.OrderNo,
		TotalAmount:        order.TotalAmount,
		RefundedAmount:     order.RefundedAmount,
		ItemCount:          tableBoardOrderItemCount(order),
		Status:             order.Status,
		StatusLabel:        tableBoardOrderStatusLabel(order.Status),
		PaymentStatus:      paymentStatus,
		PaymentStatusLabel: paymentLabel,
		RefundStatus:       refundStatus,
		CreatedAt:          order.CreatedAt,
		PaidAt:             order.PaidAt,
	}
}

func tableBoardRefundAttention(order *model.Order, refundStatuses []string) bool {
	if order == nil {
		return false
	}
	if order.RefundedAmount > 0 || order.RefundStatus == "partial" || order.RefundStatus == "full" || order.RefundStatus == "processing" {
		return true
	}
	for _, status := range refundStatuses {
		switch status {
		case "pending_review", "review_rejected", "failed", "processing", "unknown":
			return true
		}
	}
	return false
}

func tableBoardClearableException(session *model.TableSession, order *model.Order, now time.Time) bool {
	if session == nil || session.Status != tableSessionLocked || order == nil {
		return false
	}
	if order.Status == "closed" || order.Status == "cancelled" {
		return true
	}
	if isUnpaidCheckoutExpired(*order, now) {
		return true
	}
	return order.RefundStatus == "full" && order.Status != "completed"
}

type tableBoardDerivationInput struct {
	Session        *model.TableSession
	CartItemCount  int
	Order          *model.Order
	OrderMismatch  bool
	RefundStatuses []string
	Now            time.Time
}

func deriveTableBoardState(input tableBoardDerivationInput) (string, bool, []string) {
	session := input.Session
	order := input.Order
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}
	refundAttention := tableBoardRefundAttention(order, input.RefundStatuses)
	manualPaymentReview := order != nil && orderRequiresManualPaymentReview(order)

	if session == nil {
		if input.CartItemCount > 0 || order != nil {
			return TableBoardStatusException, true, tableBoardActionsForOrder(order, false)
		}
		return TableBoardStatusAvailable, false, []string{}
	}

	switch session.Status {
	case tableSessionOpen:
		if session.CheckoutOrderID != nil || order != nil || input.OrderMismatch {
			return TableBoardStatusException, true, tableBoardActionsForOrder(order, false)
		}
		if input.CartItemCount > 0 {
			return TableBoardStatusOrdering, false, []string{TableBoardActionReleaseTable}
		}
		return TableBoardStatusAvailable, false, []string{}
	case tableSessionDining:
		if input.OrderMismatch || order == nil || order.Status != "completed" {
			return TableBoardStatusException, true, tableBoardActionsForOrder(order, false)
		}
		return TableBoardStatusDining, refundAttention || manualPaymentReview, []string{
			TableBoardActionMarkLeft, TableBoardActionViewOrder, TableBoardActionPrintReceipt,
		}
	case tableSessionCleaning:
		if input.OrderMismatch || (order != nil && order.Status != "completed" && order.Status != "closed" && order.Status != "cancelled") {
			return TableBoardStatusException, true, tableBoardActionsForOrder(order, false)
		}
		actions := []string{TableBoardActionFinishCleaning}
		if order != nil {
			actions = append(actions, TableBoardActionViewOrder, TableBoardActionPrintReceipt)
		}
		return TableBoardStatusCleaning, true, actions
	case tableSessionLocked:
		if input.OrderMismatch || order == nil || session.CheckoutOrderID == nil {
			return TableBoardStatusException, true, []string{}
		}
		if manualPaymentReview {
			return TableBoardStatusException, true, tableBoardActionsForOrder(order, tableBoardClearableException(session, order, now))
		}
		if order.RefundStatus == "full" && order.Status != "completed" {
			return TableBoardStatusException, true, tableBoardActionsForOrder(order, true)
		}
		switch order.Status {
		case "pending", "failed":
			if isUnpaidCheckoutExpired(*order, now) {
				return TableBoardStatusException, true, tableBoardActionsForOrder(order, true)
			}
			return TableBoardStatusAwaitingPayment, true, []string{TableBoardActionViewOrder, TableBoardActionPrintReceipt}
		case "payment_confirming":
			return TableBoardStatusAwaitingPaymentConfirmation, true, []string{
				TableBoardActionConfirmPayment, TableBoardActionViewOrder, TableBoardActionPrintReceipt,
			}
		case "submitted", "received":
			actions := []string{TableBoardActionAcceptOrder}
			if order.TotalAmount > 0 && order.PaidAt == nil && order.Status == "submitted" {
				actions = append(actions, TableBoardActionConfirmPayment)
			}
			actions = append(actions, TableBoardActionViewOrder, TableBoardActionPrintReceipt)
			return TableBoardStatusAwaitingAcceptance, true, actions
		case "accepted", "preparing":
			actions := []string{}
			if orderPaymentSatisfied(*order) {
				actions = append(actions, TableBoardActionCompleteOrder)
			} else {
				actions = append(actions, TableBoardActionConfirmPayment)
			}
			actions = append(actions, TableBoardActionViewOrder, TableBoardActionPrintReceipt)
			return TableBoardStatusPreparing, refundAttention, actions
		case "completed":
			// Legacy sessions locked before dining existed, and sessions whose
			// completion hook has not run yet, are dining rather than free.
			return TableBoardStatusDining, refundAttention, []string{
				TableBoardActionMarkLeft, TableBoardActionViewOrder, TableBoardActionPrintReceipt,
			}
		case "closed", "cancelled":
			return TableBoardStatusException, true, tableBoardActionsForOrder(order, true)
		default:
			return TableBoardStatusException, true, tableBoardActionsForOrder(order, tableBoardClearableException(session, order, now))
		}
	default:
		return TableBoardStatusException, true, tableBoardActionsForOrder(order, false)
	}
}

func tableBoardActionsForOrder(order *model.Order, clearable bool) []string {
	actions := []string{}
	if clearable {
		actions = append(actions, TableBoardActionFinishCleaning)
	}
	if order != nil {
		actions = append(actions, TableBoardActionViewOrder, TableBoardActionPrintReceipt)
	}
	return actions
}

func (s *TableOrderingService) MerchantTableBoard(merchantID, storeID uint) (*TableBoardView, error) {
	now := time.Now()
	var view *TableBoardView
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var store model.Store
		if err := tx.Where("id = ? AND merchant_id = ?", storeID, merchantID).First(&store).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrTableBoardStoreNotFound
			}
			return err
		}
		var config model.StoreTableConfig
		tableCount := 0
		if err := tx.Where("store_id = ?", storeID).First(&config).Error; err == nil {
			tableCount = config.TableCount
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if tableCount < 0 {
			tableCount = 0
		}
		if tableCount > maxConfiguredTables {
			tableCount = maxConfiguredTables
		}

		tables := make([]model.StoreTable, 0, tableCount)
		if tableCount > 0 {
			if err := tx.Select("id", "store_id", "table_no", "table_label", "created_at", "updated_at").
				Where("store_id = ? AND table_no <= ?", storeID, tableCount).
				Order("table_no ASC").Find(&tables).Error; err != nil {
				return err
			}
		}
		tableByNo := make(map[int]model.StoreTable, len(tables))
		for _, table := range tables {
			tableByNo[table.TableNo] = table
		}

		sessions := []model.TableSession{}
		if tableCount > 0 {
			if err := tx.Where("store_id = ? AND table_no <= ?", storeID, tableCount).Find(&sessions).Error; err != nil {
				return err
			}
		}
		sessionByNo := make(map[int]*model.TableSession, len(sessions))
		sessionIDs := make([]uint, 0, len(sessions))
		orderIDs := make([]uint, 0, len(sessions))
		for i := range sessions {
			session := &sessions[i]
			sessionByNo[session.TableNo] = session
			sessionIDs = append(sessionIDs, session.ID)
			if session.CheckoutOrderID != nil {
				orderIDs = append(orderIDs, *session.CheckoutOrderID)
			}
		}

		cartItems := []model.TableCartItem{}
		if len(sessionIDs) > 0 {
			if err := tx.Where("session_id IN ?", sessionIDs).Order("created_at ASC, id ASC").Find(&cartItems).Error; err != nil {
				return err
			}
		}
		productIDs := make([]uint, 0, len(cartItems))
		seenProducts := map[uint]bool{}
		for _, item := range cartItems {
			if !seenProducts[item.ProductID] {
				seenProducts[item.ProductID] = true
				productIDs = append(productIDs, item.ProductID)
			}
		}
		products := []model.StoreProduct{}
		if len(productIDs) > 0 {
			if err := tx.Where("store_id = ? AND id IN ?", storeID, productIDs).Find(&products).Error; err != nil {
				return err
			}
		}
		productByID := make(map[uint]model.StoreProduct, len(products))
		for _, product := range products {
			productByID[product.ID] = product
		}
		type cartAggregate struct {
			count       int
			amount      int64
			earliest    *time.Time
			unavailable bool
		}
		cartBySession := map[uint]*cartAggregate{}
		for _, item := range cartItems {
			aggregate := cartBySession[item.SessionID]
			if aggregate == nil {
				aggregate = &cartAggregate{}
				cartBySession[item.SessionID] = aggregate
			}
			aggregate.count += item.Quantity
			if aggregate.earliest == nil || item.CreatedAt.Before(*aggregate.earliest) {
				createdAt := item.CreatedAt
				aggregate.earliest = &createdAt
			}
			product, ok := productByID[item.ProductID]
			if !ok || product.Status != "active" {
				aggregate.unavailable = true
				continue
			}
			_, lineAmount, err := buildStoreOrderItemSnapshot(product, item.Quantity)
			if err != nil {
				lineAmount = product.Price * int64(item.Quantity)
			}
			aggregate.amount += lineAmount
		}

		orders := []model.Order{}
		if len(orderIDs) > 0 {
			if err := tx.Where("id IN ?", orderIDs).Find(&orders).Error; err != nil {
				return err
			}
		}
		orderByID := make(map[uint]*model.Order, len(orders))
		validOrderIDs := make([]uint, 0, len(orders))
		for i := range orders {
			order := &orders[i]
			orderByID[order.ID] = order
			if order.MerchantID != nil && *order.MerchantID == merchantID && order.StoreID != nil && *order.StoreID == storeID && order.OrderType == "store_order" {
				validOrderIDs = append(validOrderIDs, order.ID)
			}
		}
		refundStatusesByOrder := map[uint][]string{}
		if len(validOrderIDs) > 0 && tx.Migrator().HasTable(&model.RefundRecord{}) {
			var refunds []model.RefundRecord
			if err := tx.Select("order_id", "status").Where("order_id IN ?", validOrderIDs).Find(&refunds).Error; err != nil {
				return err
			}
			for _, refund := range refunds {
				refundStatusesByOrder[refund.OrderID] = append(refundStatusesByOrder[refund.OrderID], refund.Status)
			}
		}

		counts := map[string]int{
			TableBoardStatusAvailable:                   0,
			TableBoardStatusOrdering:                    0,
			TableBoardStatusAwaitingPayment:             0,
			TableBoardStatusAwaitingPaymentConfirmation: 0,
			TableBoardStatusAwaitingAcceptance:          0,
			TableBoardStatusPreparing:                   0,
			TableBoardStatusDining:                      0,
			TableBoardStatusCleaning:                    0,
			TableBoardStatusException:                   0,
			"attention":                                 0,
		}
		boardTables := make([]TableBoardTable, 0, tableCount)
		for tableNo := 1; tableNo <= tableCount; tableNo++ {
			table := tableByNo[tableNo]
			label := effectiveTableLabel(tableNo, table.TableLabel)
			session := sessionByNo[tableNo]
			var cart *cartAggregate
			if session != nil {
				cart = cartBySession[session.ID]
			}
			cartCount := 0
			var cartAmount int64
			var cartSince *time.Time
			cartUnavailable := false
			if cart != nil {
				cartCount = cart.count
				cartAmount = cart.amount
				cartSince = cart.earliest
				cartUnavailable = cart.unavailable
			}

			var order *model.Order
			orderMismatch := false
			if session != nil && session.CheckoutOrderID != nil {
				candidate := orderByID[*session.CheckoutOrderID]
				if candidate == nil || candidate.MerchantID == nil || *candidate.MerchantID != merchantID ||
					candidate.StoreID == nil || *candidate.StoreID != storeID || candidate.OrderType != "store_order" {
					orderMismatch = true
				} else {
					order = candidate
				}
			}
			status, attention, actions := deriveTableBoardState(tableBoardDerivationInput{
				Session:       session,
				CartItemCount: cartCount,
				Order:         order,
				OrderMismatch: orderMismatch,
				RefundStatuses: refundStatusesByOrder[func() uint {
					if order == nil {
						return 0
					}
					return order.ID
				}()],
				Now: now,
			})
			if cartUnavailable && status == TableBoardStatusOrdering {
				status = TableBoardStatusException
				attention = true
				actions = []string{TableBoardActionReleaseTable}
			}
			if actions == nil {
				actions = []string{}
			}
			counts[status]++
			if attention {
				counts["attention"]++
			}

			row := TableBoardTable{
				TableNo:       tableNo,
				TableLabel:    label,
				Status:        status,
				StatusLabel:   tableBoardStatusLabel(status),
				Attention:     attention,
				CartItemCount: cartCount,
				CartAmount:    cartAmount,
				Actions:       actions,
			}
			if session != nil {
				row.SessionStatus = session.Status
				updatedAt := session.UpdatedAt
				row.UpdatedAt = &updatedAt
				statusSince := session.UpdatedAt
				row.StatusSince = &statusSince
			}
			if order != nil {
				row.Order = tableBoardOrderSummary(*order)
				row.ItemCount = row.Order.ItemCount
				row.TotalAmount = order.TotalAmount
				occupiedSince := order.CreatedAt
				row.OccupiedSince = &occupiedSince
				if status != TableBoardStatusDining && status != TableBoardStatusCleaning {
					statusSince := order.UpdatedAt
					row.StatusSince = &statusSince
				}
			} else if status == TableBoardStatusOrdering || (status == TableBoardStatusException && cartCount > 0) {
				row.ItemCount = cartCount
				row.TotalAmount = cartAmount
				row.OccupiedSince = cartSince
				row.StatusSince = cartSince
			}
			boardTables = append(boardTables, row)
		}
		sort.Slice(boardTables, func(i, j int) bool { return boardTables[i].TableNo < boardTables[j].TableNo })
		view = &TableBoardView{
			StoreID:     store.ID,
			StoreName:   store.Name,
			GeneratedAt: now,
			TableCount:  tableCount,
			Counts:      counts,
			Tables:      boardTables,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return view, nil
}

func (s *TableOrderingService) TransitionMerchantTableBoardAction(merchantID, storeID uint, tableNo int, action string) (*TableBoardView, error) {
	action = strings.TrimSpace(action)
	if action != TableBoardActionMarkLeft && action != TableBoardActionFinishCleaning && action != TableBoardActionReleaseTable {
		return nil, ErrTableBoardInvalidAction
	}
	now := time.Now()
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var store model.Store
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND merchant_id = ?", storeID, merchantID).First(&store).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrTableBoardStoreNotFound
			}
			return err
		}
		var config model.StoreTableConfig
		if err := tx.Where("store_id = ?", storeID).First(&config).Error; err != nil || tableNo < 1 || tableNo > config.TableCount {
			if err == nil || errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrTableBoardTableNotFound
			}
			return err
		}
		var session model.TableSession
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("store_id = ? AND table_no = ?", storeID, tableNo).First(&session).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrTableBoardInvalidTransition
			}
			return err
		}
		var order *model.Order
		if session.CheckoutOrderID != nil {
			var candidate model.Order
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&candidate, *session.CheckoutOrderID).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return ErrTableBoardSessionInconsistent
				}
				return err
			}
			if candidate.MerchantID == nil || *candidate.MerchantID != merchantID ||
				candidate.StoreID == nil || *candidate.StoreID != storeID || candidate.OrderType != "store_order" {
				return ErrTableBoardSessionInconsistent
			}
			order = &candidate
		}

		switch action {
		case TableBoardActionMarkLeft:
			derived, _, _ := deriveTableBoardState(tableBoardDerivationInput{
				Session: &session, Order: order, Now: now,
			})
			if derived != TableBoardStatusDining {
				return ErrTableBoardInvalidTransition
			}
			result := tx.Model(&model.TableSession{}).
				Where("id = ? AND status IN ? AND checkout_order_id = ?", session.ID,
					[]string{tableSessionDining, tableSessionLocked}, session.CheckoutOrderID).
				Updates(map[string]interface{}{
					"status":       tableSessionCleaning,
					"cart_version": gorm.Expr("cart_version + 1"),
					"updated_at":   now,
				})
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return ErrTableBoardInvalidTransition
			}
			return nil
		case TableBoardActionFinishCleaning, TableBoardActionReleaseTable:
			clearable := false
			if action == TableBoardActionReleaseTable {
				clearable = session.Status == tableSessionOpen && session.CheckoutOrderID == nil && order == nil
			} else if session.Status == tableSessionCleaning {
				clearable = order == nil || order.Status == "completed" || order.Status == "closed" || order.Status == "cancelled"
			} else {
				clearable = tableBoardClearableException(&session, order, now)
			}
			if !clearable {
				return ErrTableBoardInvalidTransition
			}
			if order != nil && isUnpaidCheckoutExpired(*order, now) {
				order.Status = "closed"
				order.OperationLogs = s.orders.appendOrderLog(order.OperationLogs, "checkout_expired", "未付款订单超过30分钟有效期，系统已关闭")
				result := tx.Model(&model.Order{}).
					Where("id = ? AND paid_at IS NULL AND status IN ?", order.ID, []string{"pending", "failed"}).
					Updates(map[string]interface{}{"status": order.Status, "operation_logs": order.OperationLogs, "updated_at": now})
				if result.Error != nil {
					return result.Error
				}
				if result.RowsAffected != 1 {
					return ErrTableBoardInvalidTransition
				}
			}
			if err := tx.Where("session_id = ?", session.ID).Delete(&model.TableCartItem{}).Error; err != nil {
				return err
			}
			query := tx.Model(&model.TableSession{}).Where("id = ? AND status = ?", session.ID, session.Status)
			if session.CheckoutOrderID == nil {
				query = query.Where("checkout_order_id IS NULL")
			} else {
				query = query.Where("checkout_order_id = ?", *session.CheckoutOrderID)
			}
			result := query.Updates(map[string]interface{}{
				"status":            tableSessionOpen,
				"checkout_order_id": gorm.Expr("NULL"),
				"locked_at":         gorm.Expr("NULL"),
				"cart_version":      gorm.Expr("cart_version + 1"),
				"updated_at":        now,
			})
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return ErrTableBoardInvalidTransition
			}
			return nil
		default:
			return ErrTableBoardInvalidAction
		}
	})
	if err != nil {
		return nil, err
	}
	return s.MerchantTableBoard(merchantID, storeID)
}

func markTableSessionDiningForCompletedOrderTx(tx *gorm.DB, order model.Order) error {
	if !tx.Migrator().HasTable(&model.TableSession{}) || !tx.Migrator().HasTable(&model.TableOrderDetail{}) {
		return nil
	}
	var detail model.TableOrderDetail
	if err := tx.Where("order_id = ?", order.ID).First(&detail).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}
	result := tx.Model(&model.TableSession{}).
		Where("id = ? AND store_id = ? AND table_no = ? AND checkout_order_id = ? AND status = ?",
			detail.SessionID, order.StoreID, detail.TableNo, order.ID, tableSessionLocked).
		Updates(map[string]interface{}{
			"status":       tableSessionDining,
			"cart_version": gorm.Expr("cart_version + 1"),
			"updated_at":   time.Now(),
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected > 1 {
		return fmt.Errorf("table session dining transition affected %d rows", result.RowsAffected)
	}
	return nil
}
