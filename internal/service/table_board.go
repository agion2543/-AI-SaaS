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
	Round              int        `json:"round"`
	OrderNo            string     `json:"order_no"`
	TotalAmount        int64      `json:"total_amount"`
	ReceivedAmount     int64      `json:"received_amount"`
	PendingAmount      int64      `json:"pending_amount"`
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
	TableNo        int                      `json:"table_no"`
	TableLabel     string                   `json:"table_label"`
	Status         string                   `json:"status"`
	StatusLabel    string                   `json:"status_label"`
	Attention      bool                     `json:"attention"`
	OccupiedSince  *time.Time               `json:"occupied_since,omitempty"`
	StatusSince    *time.Time               `json:"status_since,omitempty"`
	UpdatedAt      *time.Time               `json:"updated_at,omitempty"`
	CartItemCount  int                      `json:"cart_item_count"`
	CartAmount     int64                    `json:"cart_amount"`
	OrderCount     int                      `json:"order_count"`
	ItemCount      int                      `json:"item_count"`
	TotalAmount    int64                    `json:"total_amount"`
	ReceivedAmount int64                    `json:"received_amount"`
	PendingAmount  int64                    `json:"pending_amount"`
	RefundedAmount int64                    `json:"refunded_amount"`
	SessionStatus  string                   `json:"session_status,omitempty"`
	Order          *TableBoardOrderSummary  `json:"order,omitempty"`
	Orders         []TableBoardOrderSummary `json:"orders"`
	Actions        []string                 `json:"actions"`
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
		ReceivedAmount:     tableOrderReceivedAmount(order, time.Now()),
		PendingAmount:      tableOrderPendingAmount(order, time.Now()),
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

// effectiveTableCycle treats a zero cycle as the first occupancy. Managed
// v20 backfills existing sessions to 1; the guard also keeps synthetic and
// legacy in-memory sessions deterministic.
func effectiveTableCycle(session *model.TableSession) uint64 {
	if session == nil || session.CycleNo == 0 {
		return 1
	}
	return session.CycleNo
}

func tableOrderIsValidForBoard(order model.Order, now time.Time) bool {
	if isUnpaidCheckoutExpired(order, now) {
		return false
	}
	switch order.Status {
	case "pending", "failed", "payment_confirming", "submitted", "received", "paid", "accepted", "preparing", "completed":
		return true
	default:
		return false
	}
}

// tableOrderReceivedAmount is the only amount that may be presented as
// collected for a table. Customer "I paid" declarations do not set PaidAt;
// only merchant confirmation or a real payment callback does. Refunds are
// subtracted once, and closed/cancelled orders never contribute.
func tableOrderReceivedAmount(order model.Order, now time.Time) int64 {
	if !tableOrderIsValidForBoard(order, now) || order.PaidAt == nil || order.TotalAmount <= 0 {
		return 0
	}
	received := order.TotalAmount - order.RefundedAmount
	if received < 0 {
		return 0
	}
	return received
}

// tableOrderPendingAmount is deliberately separate from received money. It
// covers valid unpaid rounds still awaiting payment or merchant receipt
// confirmation; expired, closed and cancelled rounds contribute zero.
func tableOrderPendingAmount(order model.Order, now time.Time) int64 {
	if !tableOrderIsValidForBoard(order, now) || order.PaidAt != nil || order.TotalAmount <= 0 {
		return 0
	}
	pending := order.TotalAmount - order.RefundedAmount
	if pending < 0 {
		return 0
	}
	return pending
}

// Item totals cover every valid round in the current occupancy, including a
// pending add-dishes round. Money is stricter: received and pending amounts
// remain separate above, and cancelled/closed/expired rounds are invalid.
func tableOrderCountsTowardItemTotal(order model.Order, now time.Time) bool {
	return tableOrderIsValidForBoard(order, now)
}

type tableBoardAggregate struct {
	OrderCount     int
	ItemCount      int
	ReceivedAmount int64
	PendingAmount  int64
	RefundedAmount int64
}

func aggregateTableBoardOrders(orders []model.Order, now time.Time) tableBoardAggregate {
	var aggregate tableBoardAggregate
	for _, order := range orders {
		if !tableOrderIsValidForBoard(order, now) {
			continue
		}
		aggregate.OrderCount++
		if tableOrderCountsTowardItemTotal(order, now) {
			aggregate.ItemCount += tableBoardOrderItemCount(order)
		}
		aggregate.ReceivedAmount += tableOrderReceivedAmount(order, now)
		aggregate.PendingAmount += tableOrderPendingAmount(order, now)
		if order.PaidAt != nil && order.RefundedAmount > 0 {
			refunded := order.RefundedAmount
			if refunded > order.TotalAmount {
				refunded = order.TotalAmount
			}
			if refunded > 0 {
				aggregate.RefundedAmount += refunded
			}
		}
	}
	return aggregate
}

func latestCompletedTableOrder(orders []model.Order, excludeOrderID uint) *model.Order {
	var latest *model.Order
	for i := range orders {
		order := &orders[i]
		if (excludeOrderID != 0 && order.ID == excludeOrderID) || order.Status != "completed" {
			continue
		}
		if latest == nil || order.CreatedAt.After(latest.CreatedAt) ||
			(order.CreatedAt.Equal(latest.CreatedAt) && order.ID > latest.ID) {
			latest = order
		}
	}
	return latest
}

func tableCycleHasCompletedOrder(orders []model.Order, excludeOrderID uint) bool {
	return latestCompletedTableOrder(orders, excludeOrderID) != nil
}

func tableOrderIsActionable(order model.Order, now time.Time) bool {
	if !tableOrderIsValidForBoard(order, now) {
		return false
	}
	switch order.Status {
	case "pending", "failed", "payment_confirming", "submitted", "received", "paid", "accepted", "preparing":
		return true
	default:
		return false
	}
}

func latestActionableTableOrder(orders []model.Order, now time.Time) *model.Order {
	var latest *model.Order
	for i := range orders {
		order := &orders[i]
		if !tableOrderIsActionable(*order, now) {
			continue
		}
		if latest == nil || order.CreatedAt.After(latest.CreatedAt) ||
			(order.CreatedAt.Equal(latest.CreatedAt) && order.ID > latest.ID) {
			latest = order
		}
	}
	return latest
}

// loadTableCycleOrders returns only the current occupancy cycle, in round
// order. The checkout order is included as a legacy fallback when its detail
// row predates cycle tracking; historical details from earlier cycles are
// never included.
func loadTableCycleOrders(tx *gorm.DB, session *model.TableSession) ([]model.Order, error) {
	if session == nil {
		return nil, nil
	}
	var details []model.TableOrderDetail
	if tx.Migrator().HasTable(&model.TableOrderDetail{}) {
		if err := tx.Where("session_id = ? AND cycle_no = ?", session.ID, effectiveTableCycle(session)).
			Order("created_at ASC, id ASC").Find(&details).Error; err != nil {
			return nil, err
		}
	}
	orderIDs := make([]uint, 0, len(details)+1)
	seen := map[uint]bool{}
	for _, detail := range details {
		if !seen[detail.OrderID] {
			seen[detail.OrderID] = true
			orderIDs = append(orderIDs, detail.OrderID)
		}
	}
	if session.CheckoutOrderID != nil && !seen[*session.CheckoutOrderID] {
		orderIDs = append(orderIDs, *session.CheckoutOrderID)
	}
	if len(orderIDs) == 0 {
		return []model.Order{}, nil
	}
	var rows []model.Order
	if err := tx.Where("id IN ?", orderIDs).Find(&rows).Error; err != nil {
		return nil, err
	}
	byID := make(map[uint]model.Order, len(rows))
	for _, row := range rows {
		byID[row.ID] = row
	}
	orders := make([]model.Order, 0, len(orderIDs))
	for _, orderID := range orderIDs {
		if order, ok := byID[orderID]; ok {
			orders = append(orders, order)
		}
	}
	sort.SliceStable(orders, func(i, j int) bool {
		if orders[i].CreatedAt.Equal(orders[j].CreatedAt) {
			return orders[i].ID < orders[j].ID
		}
		return orders[i].CreatedAt.Before(orders[j].CreatedAt)
	})
	return orders, nil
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

func tableBoardClearableException(session *model.TableSession, order *model.Order, now time.Time, hasCompletedOrder bool) bool {
	if session == nil || session.Status != tableSessionLocked || order == nil || hasCompletedOrder {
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
	Session               *model.TableSession
	CartItemCount         int
	Order                 *model.Order
	Orders                []model.Order
	OrderMismatch         bool
	RefundStatusesByOrder map[uint][]string
	Now                   time.Time
}

func deriveTableBoardState(input tableBoardDerivationInput) (string, bool, []string) {
	session := input.Session
	order := input.Order
	orders := input.Orders
	if len(orders) == 0 && order != nil {
		orders = []model.Order{*order}
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}
	refundAttention := false
	manualPaymentReview := false
	for i := range orders {
		candidate := &orders[i]
		if tableBoardRefundAttention(candidate, input.RefundStatusesByOrder[candidate.ID]) {
			refundAttention = true
		}
		if orderRequiresManualPaymentReview(candidate) {
			manualPaymentReview = true
		}
	}
	if order != nil {
		if tableBoardRefundAttention(order, input.RefundStatusesByOrder[order.ID]) {
			refundAttention = true
		}
		if orderRequiresManualPaymentReview(order) {
			manualPaymentReview = true
		}
	}
	completed := latestCompletedTableOrder(orders, 0)
	hasCompleted := completed != nil
	priorCompleted := false
	if order != nil {
		priorCompleted = tableCycleHasCompletedOrder(orders, order.ID)
	} else {
		priorCompleted = hasCompleted
	}
	actionable := latestActionableTableOrder(orders, now)
	// The checkout pointer is the current round. If it is actionable it wins
	// over any older round; otherwise the latest actionable round is shown.
	current := order
	if current == nil || !tableOrderIsActionable(*current, now) {
		if actionable != nil {
			current = actionable
		}
	}
	if current == nil && len(orders) > 0 {
		current = &orders[len(orders)-1]
	}

	if session == nil {
		if input.CartItemCount > 0 || order != nil || len(orders) > 0 {
			return TableBoardStatusException, true, tableBoardActionsForOrder(current, false)
		}
		return TableBoardStatusAvailable, false, []string{}
	}

	switch session.Status {
	case tableSessionOpen:
		if session.CheckoutOrderID != nil || order != nil || len(orders) > 0 || input.OrderMismatch {
			return TableBoardStatusException, true, tableBoardActionsForOrder(current, false)
		}
		if input.CartItemCount > 0 {
			return TableBoardStatusOrdering, false, []string{TableBoardActionReleaseTable}
		}
		return TableBoardStatusAvailable, false, []string{}
	case tableSessionDining:
		if input.OrderMismatch || !hasCompleted {
			return TableBoardStatusException, true, tableBoardActionsForOrder(current, false)
		}
		if manualPaymentReview {
			return TableBoardStatusException, true, tableBoardActionsForOrder(current, false)
		}
		if actionable != nil {
			return deriveTableBoardActionableState(actionable, refundAttention, now)
		}
		if input.CartItemCount > 0 {
			return TableBoardStatusOrdering, refundAttention, []string{
				TableBoardActionReleaseTable, TableBoardActionViewOrder, TableBoardActionPrintReceipt,
			}
		}
		return TableBoardStatusDining, refundAttention, []string{
			TableBoardActionMarkLeft, TableBoardActionViewOrder, TableBoardActionPrintReceipt,
		}
	case tableSessionCleaning:
		if input.OrderMismatch || actionable != nil {
			return TableBoardStatusException, true, tableBoardActionsForOrder(current, false)
		}
		for _, candidate := range orders {
			if candidate.Status != "completed" && candidate.Status != "closed" && candidate.Status != "cancelled" && !isUnpaidCheckoutExpired(candidate, now) {
				return TableBoardStatusException, true, tableBoardActionsForOrder(current, false)
			}
		}
		actions := []string{TableBoardActionFinishCleaning}
		if current != nil {
			actions = append(actions, TableBoardActionViewOrder, TableBoardActionPrintReceipt)
		}
		return TableBoardStatusCleaning, true, actions
	case tableSessionLocked:
		if input.OrderMismatch || order == nil || session.CheckoutOrderID == nil {
			return TableBoardStatusException, true, []string{}
		}
		if manualPaymentReview {
			return TableBoardStatusException, true, tableBoardActionsForOrder(order, tableBoardClearableException(session, order, now, priorCompleted))
		}
		if order.RefundStatus == "full" && order.Status != "completed" {
			if priorCompleted {
				return TableBoardStatusDining, true, []string{
					TableBoardActionMarkLeft, TableBoardActionViewOrder, TableBoardActionPrintReceipt,
				}
			}
			return TableBoardStatusException, true, tableBoardActionsForOrder(order, true)
		}
		switch order.Status {
		case "pending", "failed":
			if isUnpaidCheckoutExpired(*order, now) {
				if priorCompleted {
					if input.CartItemCount > 0 {
						return TableBoardStatusOrdering, false, []string{
							TableBoardActionReleaseTable, TableBoardActionViewOrder, TableBoardActionPrintReceipt,
						}
					}
					return TableBoardStatusDining, false, []string{
						TableBoardActionMarkLeft, TableBoardActionViewOrder, TableBoardActionPrintReceipt,
					}
				}
				return TableBoardStatusException, true, tableBoardActionsForOrder(order, true)
			}
			return TableBoardStatusAwaitingPayment, true, []string{TableBoardActionViewOrder, TableBoardActionPrintReceipt}
		case "payment_confirming", "submitted", "received", "accepted", "preparing", "paid":
			return deriveTableBoardActionableState(order, refundAttention, now)
		case "completed":
			if input.CartItemCount > 0 {
				return TableBoardStatusOrdering, refundAttention, []string{
					TableBoardActionReleaseTable, TableBoardActionViewOrder, TableBoardActionPrintReceipt,
				}
			}
			return TableBoardStatusDining, refundAttention, []string{
				TableBoardActionMarkLeft, TableBoardActionViewOrder, TableBoardActionPrintReceipt,
			}
		case "closed", "cancelled":
			if priorCompleted {
				if input.CartItemCount > 0 {
					return TableBoardStatusOrdering, false, []string{
						TableBoardActionReleaseTable, TableBoardActionViewOrder, TableBoardActionPrintReceipt,
					}
				}
				return TableBoardStatusDining, false, []string{
					TableBoardActionMarkLeft, TableBoardActionViewOrder, TableBoardActionPrintReceipt,
				}
			}
			return TableBoardStatusException, true, tableBoardActionsForOrder(order, true)
		default:
			return TableBoardStatusException, true, tableBoardActionsForOrder(order, tableBoardClearableException(session, order, now, priorCompleted))
		}
	default:
		return TableBoardStatusException, true, tableBoardActionsForOrder(current, false)
	}
}

func deriveTableBoardActionableState(order *model.Order, refundAttention bool, now time.Time) (string, bool, []string) {
	switch order.Status {
	case "pending", "failed":
		if isUnpaidCheckoutExpired(*order, now) {
			return TableBoardStatusException, true, tableBoardActionsForOrder(order, false)
		}
		return TableBoardStatusAwaitingPayment, true, []string{TableBoardActionViewOrder, TableBoardActionPrintReceipt}
	case "payment_confirming":
		return TableBoardStatusAwaitingPaymentConfirmation, true, []string{
			TableBoardActionConfirmPayment, TableBoardActionViewOrder, TableBoardActionPrintReceipt,
		}
	case "submitted", "received", "paid":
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
		for i := range sessions {
			session := &sessions[i]
			sessionByNo[session.TableNo] = session
			sessionIDs = append(sessionIDs, session.ID)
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

		// Load every round in each session's current occupancy cycle. The
		// checkout pointer remains a legacy fallback for a detail row that
		// predates cycle tracking.
		detailsBySession := map[uint][]model.TableOrderDetail{}
		orderIDs := []uint{}
		seenOrderIDs := map[uint]bool{}
		if len(sessions) > 0 && tx.Migrator().HasTable(&model.TableOrderDetail{}) {
			conditions := make([]string, 0, len(sessions))
			args := make([]interface{}, 0, len(sessions)*2)
			for i := range sessions {
				conditions = append(conditions, "(session_id = ? AND cycle_no = ?)")
				args = append(args, sessions[i].ID, effectiveTableCycle(&sessions[i]))
			}
			var details []model.TableOrderDetail
			if err := tx.Where(strings.Join(conditions, " OR "), args...).
				Order("created_at ASC, id ASC").Find(&details).Error; err != nil {
				return err
			}
			for _, detail := range details {
				detailsBySession[detail.SessionID] = append(detailsBySession[detail.SessionID], detail)
				if !seenOrderIDs[detail.OrderID] {
					seenOrderIDs[detail.OrderID] = true
					orderIDs = append(orderIDs, detail.OrderID)
				}
			}
		}
		for i := range sessions {
			if sessions[i].CheckoutOrderID != nil && !seenOrderIDs[*sessions[i].CheckoutOrderID] {
				seenOrderIDs[*sessions[i].CheckoutOrderID] = true
				orderIDs = append(orderIDs, *sessions[i].CheckoutOrderID)
			}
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
			cycleOrders := []model.Order{}
			if session != nil {
				seenCycleOrders := map[uint]bool{}
				for _, detail := range detailsBySession[session.ID] {
					candidate := orderByID[detail.OrderID]
					if candidate == nil || candidate.MerchantID == nil || *candidate.MerchantID != merchantID ||
						candidate.StoreID == nil || *candidate.StoreID != storeID || candidate.OrderType != "store_order" {
						orderMismatch = true
						continue
					}
					if !seenCycleOrders[candidate.ID] {
						seenCycleOrders[candidate.ID] = true
						cycleOrders = append(cycleOrders, *candidate)
					}
				}
				if session.CheckoutOrderID != nil {
					candidate := orderByID[*session.CheckoutOrderID]
					if candidate == nil || candidate.MerchantID == nil || *candidate.MerchantID != merchantID ||
						candidate.StoreID == nil || *candidate.StoreID != storeID || candidate.OrderType != "store_order" {
						orderMismatch = true
					} else {
						order = candidate
						if !seenCycleOrders[candidate.ID] {
							cycleOrders = append(cycleOrders, *candidate)
						}
					}
				}
				sort.SliceStable(cycleOrders, func(i, j int) bool {
					if cycleOrders[i].CreatedAt.Equal(cycleOrders[j].CreatedAt) {
						return cycleOrders[i].ID < cycleOrders[j].ID
					}
					return cycleOrders[i].CreatedAt.Before(cycleOrders[j].CreatedAt)
				})
			}
			status, attention, actions := deriveTableBoardState(tableBoardDerivationInput{
				Session:               session,
				CartItemCount:         cartCount,
				Order:                 order,
				Orders:                cycleOrders,
				OrderMismatch:         orderMismatch,
				RefundStatusesByOrder: refundStatusesByOrder,
				Now:                   now,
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

			aggregate := aggregateTableBoardOrders(cycleOrders, now)
			statusLabel := tableBoardStatusLabel(status)
			if status == TableBoardStatusOrdering && aggregate.OrderCount > 0 {
				statusLabel = "加菜中"
			}
			row := TableBoardTable{
				TableNo:        tableNo,
				TableLabel:     label,
				Status:         status,
				StatusLabel:    statusLabel,
				Attention:      attention,
				CartItemCount:  cartCount,
				CartAmount:     cartAmount,
				OrderCount:     aggregate.OrderCount,
				ItemCount:      aggregate.ItemCount,
				ReceivedAmount: aggregate.ReceivedAmount,
				PendingAmount:  aggregate.PendingAmount,
				RefundedAmount: aggregate.RefundedAmount,
				Orders:         []TableBoardOrderSummary{},
				Actions:        actions,
			}
			if len(cycleOrders) > 0 {
				row.TotalAmount = aggregate.ReceivedAmount
			} else if status == TableBoardStatusOrdering || (status == TableBoardStatusException && cartCount > 0) {
				row.ItemCount = cartCount
				row.TotalAmount = cartAmount
			}
			for i := range cycleOrders {
				summary := tableBoardOrderSummary(cycleOrders[i])
				summary.Round = i + 1
				summary.ReceivedAmount = tableOrderReceivedAmount(cycleOrders[i], now)
				summary.PendingAmount = tableOrderPendingAmount(cycleOrders[i], now)
				row.Orders = append(row.Orders, *summary)
			}
			if session != nil {
				row.SessionStatus = session.Status
				updatedAt := session.UpdatedAt
				row.UpdatedAt = &updatedAt
				statusSince := session.UpdatedAt
				row.StatusSince = &statusSince
			}
			// Priority order for card actions: actionable checkout round,
			// then any actionable round, then the latest completed round.
			priorityOrder := order
			if priorityOrder == nil || !tableOrderIsActionable(*priorityOrder, now) {
				if actionable := latestActionableTableOrder(cycleOrders, now); actionable != nil {
					priorityOrder = actionable
				} else if completed := latestCompletedTableOrder(cycleOrders, 0); completed != nil && (priorityOrder == nil || session == nil || session.Status == tableSessionDining || session.Status == tableSessionCleaning) {
					priorityOrder = completed
				} else if priorityOrder == nil && len(cycleOrders) > 0 {
					priorityOrder = &cycleOrders[len(cycleOrders)-1]
				}
			}
			if priorityOrder != nil {
				row.Order = tableBoardOrderSummary(*priorityOrder)
				for i := range cycleOrders {
					if cycleOrders[i].ID == priorityOrder.ID {
						row.Order.Round = i + 1
						break
					}
				}
				row.Order.ReceivedAmount = tableOrderReceivedAmount(*priorityOrder, now)
				row.Order.PendingAmount = tableOrderPendingAmount(*priorityOrder, now)
				if status != TableBoardStatusDining && status != TableBoardStatusCleaning && status != TableBoardStatusOrdering {
					statusSince := priorityOrder.UpdatedAt
					row.StatusSince = &statusSince
				}
			}
			for i := range cycleOrders {
				if !tableOrderIsValidForBoard(cycleOrders[i], now) {
					continue
				}
				occupiedSince := cycleOrders[i].CreatedAt
				row.OccupiedSince = &occupiedSince
				break
			}
			if row.OccupiedSince == nil && cartCount > 0 {
				row.OccupiedSince = cartSince
			}
			if status == TableBoardStatusOrdering && cartSince != nil {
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

		cycleOrders, err := loadTableCycleOrders(tx, &session)
		if err != nil {
			return err
		}
		for _, candidate := range cycleOrders {
			if candidate.MerchantID == nil || *candidate.MerchantID != merchantID ||
				candidate.StoreID == nil || *candidate.StoreID != storeID || candidate.OrderType != "store_order" {
				return ErrTableBoardSessionInconsistent
			}
		}
		var cartCount int64
		if err := tx.Model(&model.TableCartItem{}).Where("session_id = ?", session.ID).Count(&cartCount).Error; err != nil {
			return err
		}
		priorCompleted := false
		if order != nil {
			priorCompleted = tableCycleHasCompletedOrder(cycleOrders, order.ID)
		} else {
			priorCompleted = tableCycleHasCompletedOrder(cycleOrders, 0)
		}

		switch action {
		case TableBoardActionMarkLeft:
			derived, _, _ := deriveTableBoardState(tableBoardDerivationInput{
				Session: &session, CartItemCount: int(cartCount), Order: order, Orders: cycleOrders, Now: now,
			})
			if derived != TableBoardStatusDining {
				return ErrTableBoardInvalidTransition
			}
			if err := tx.Where("session_id = ?", session.ID).Delete(&model.TableCartItem{}).Error; err != nil {
				return err
			}
			query := tx.Model(&model.TableSession{}).
				Where("id = ? AND status IN ?", session.ID, []string{tableSessionDining, tableSessionLocked})
			if session.CheckoutOrderID == nil {
				query = query.Where("checkout_order_id IS NULL")
			} else {
				query = query.Where("checkout_order_id = ?", *session.CheckoutOrderID)
			}
			result := query.Updates(map[string]interface{}{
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
		case TableBoardActionReleaseTable:
			// Releasing an ordering/add-dishes cart never frees a dining
			// table. It only discards the unsubmitted cart.
			if session.Status == tableSessionOpen && session.CheckoutOrderID == nil && order == nil && len(cycleOrders) == 0 {
				if err := tx.Where("session_id = ?", session.ID).Delete(&model.TableCartItem{}).Error; err != nil {
					return err
				}
				result := tx.Model(&model.TableSession{}).
					Where("id = ? AND status = ? AND checkout_order_id IS NULL", session.ID, tableSessionOpen).
					Updates(map[string]interface{}{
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
			}
			derived, _, _ := deriveTableBoardState(tableBoardDerivationInput{
				Session: &session, CartItemCount: int(cartCount), Order: order, Orders: cycleOrders, Now: now,
			})
			if derived != TableBoardStatusOrdering || cartCount == 0 || !tableCycleHasCompletedOrder(cycleOrders, 0) {
				return ErrTableBoardInvalidTransition
			}
			if err := tx.Where("session_id = ?", session.ID).Delete(&model.TableCartItem{}).Error; err != nil {
				return err
			}
			completed := latestCompletedTableOrder(cycleOrders, 0)
			result := tx.Model(&model.TableSession{}).
				Where("id = ? AND status IN ?", session.ID, []string{tableSessionDining, tableSessionLocked}).
				Updates(map[string]interface{}{
					"status":            tableSessionDining,
					"checkout_order_id": completed.ID,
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
		case TableBoardActionFinishCleaning:
			clearable := false
			if session.Status == tableSessionCleaning {
				clearable = latestActionableTableOrder(cycleOrders, now) == nil
				for _, candidate := range cycleOrders {
					if candidate.Status != "completed" && candidate.Status != "closed" && candidate.Status != "cancelled" && !isUnpaidCheckoutExpired(candidate, now) {
						clearable = false
					}
				}
			} else {
				clearable = tableBoardClearableException(&session, order, now, priorCompleted)
			}
			if !clearable {
				return ErrTableBoardInvalidTransition
			}
			if order != nil && isUnpaidCheckoutExpired(*order, now) {
				if err := assertOrderUnpaidMoneyClearTx(tx, order); err != nil {
					return ErrTableBoardInvalidTransition
				}
				order.Status = "closed"
				clearPaymentMarkProjection(order)
				order.OperationLogs = s.orders.appendOrderLog(order.OperationLogs, "checkout_expired", "未付款订单超过10分钟有效期，系统已关闭")
				result := tx.Model(&model.Order{}).
					Where("id = ? AND paid_at IS NULL AND status IN ?", order.ID, []string{"pending", "failed"}).
					Updates(map[string]interface{}{"status": order.Status, "operation_logs": order.OperationLogs, "updated_at": now, "payment_mark_previous_status": "", "payment_mark_deadline_at": nil})
				if result.Error != nil {
					return result.Error
				}
				if result.RowsAffected != 1 {
					return ErrTableBoardInvalidTransition
				}
				if err := NewShareService(tx).ReleaseCouponForOrder(order); err != nil {
					return err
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
				"cycle_no":          effectiveTableCycle(&session) + 1,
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
	if tx.Migrator().HasTable(&model.TableCartItem{}) {
		if err := tx.Where("session_id = ?", detail.SessionID).Delete(&model.TableCartItem{}).Error; err != nil {
			return err
		}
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

// normalizeTableSessionAfterOrderClosedTx returns a table to dining when an
// add-dishes round is cancelled/closed but an earlier round in the same
// occupancy already completed. Without a completed round the locked session
// remains an exception for explicit staff release.
func normalizeTableSessionAfterOrderClosedTx(tx *gorm.DB, order model.Order) error {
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
	var session model.TableSession
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&session, detail.SessionID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}
	if session.Status != tableSessionLocked || session.CheckoutOrderID == nil || *session.CheckoutOrderID != order.ID {
		return nil
	}
	cycleOrders, err := loadTableCycleOrders(tx, &session)
	if err != nil {
		return err
	}
	completed := latestCompletedTableOrder(cycleOrders, order.ID)
	if completed == nil {
		return nil
	}
	if tx.Migrator().HasTable(&model.TableCartItem{}) {
		if err := tx.Where("session_id = ?", session.ID).Delete(&model.TableCartItem{}).Error; err != nil {
			return err
		}
	}
	result := tx.Model(&model.TableSession{}).
		Where("id = ? AND status = ? AND checkout_order_id = ?", session.ID, tableSessionLocked, order.ID).
		Updates(map[string]interface{}{
			"status":            tableSessionDining,
			"checkout_order_id": completed.ID,
			"cart_version":      gorm.Expr("cart_version + 1"),
			"updated_at":        time.Now(),
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected > 1 {
		return fmt.Errorf("table session dining normalization affected %d rows", result.RowsAffected)
	}
	return nil
}
