package service

import (
	"errors"
	"strings"
	"testing"
	"time"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
)

func checkoutTableRound(t *testing.T, fixture tableOrderingFixture, quantity int, keyChar string) *model.Order {
	t.Helper()
	if _, err := fixture.service.UpdateCartItem(fixture.sessionID, fixture.tableCode, dto.UpdateTableCartItemRequest{
		ProductID: fixture.product.ID, Action: "add", Quantity: quantity,
	}); err != nil {
		t.Fatalf("add table round cart item: %v", err)
	}
	order, created, err := fixture.service.Checkout(
		fixture.sessionID, fixture.tableCode,
		tableCheckoutRequest(strings.Repeat(keyChar, 64), strings.Repeat("9", 64)),
	)
	if err != nil || !created {
		t.Fatalf("checkout table round: order=%+v created=%v err=%v", order, created, err)
	}
	snapshot, err := fixture.service.SessionSnapshot(fixture.sessionID, fixture.tableCode)
	if err != nil || !snapshot.Locked || len(snapshot.Items) != 0 {
		t.Fatalf("checkout must clear the submitted cart: snapshot=%+v err=%v", snapshot, err)
	}
	return order
}

func completeTableRound(t *testing.T, fixture tableOrderingFixture, order *model.Order) {
	t.Helper()
	if _, err := fixture.service.orders.MarkCustomerStoreOrderPaid(order.OrderNo, strings.Repeat("9", 64)); err != nil {
		t.Fatalf("customer marks table round paid: %v", err)
	}
	board, err := fixture.service.MerchantTableBoard(fixture.merchant.ID, fixture.store.ID)
	if err != nil || board.Tables[0].Status != TableBoardStatusAwaitingPaymentConfirmation {
		t.Fatalf("board awaiting payment confirmation=%+v err=%v", board, err)
	}
	if _, err := fixture.service.orders.ConfirmMerchantOrderPayment(fixture.merchant.ID, order.ID); err != nil {
		t.Fatalf("merchant confirms table round payment: %v", err)
	}
	board, err = fixture.service.MerchantTableBoard(fixture.merchant.ID, fixture.store.ID)
	if err != nil || board.Tables[0].Status != TableBoardStatusAwaitingAcceptance {
		t.Fatalf("board awaiting acceptance=%+v err=%v", board, err)
	}
	if err := fixture.service.orders.AcceptMerchantOrder(fixture.merchant.ID, order.ID); err != nil {
		t.Fatalf("merchant accepts table round: %v", err)
	}
	board, err = fixture.service.MerchantTableBoard(fixture.merchant.ID, fixture.store.ID)
	if err != nil || board.Tables[0].Status != TableBoardStatusPreparing {
		t.Fatalf("board preparing=%+v err=%v", board, err)
	}
	if err := fixture.service.orders.CompleteMerchantOrder(fixture.merchant.ID, order.ID); err != nil {
		t.Fatalf("merchant completes table round: %v", err)
	}
}

func TestTableAddDishesFullCycleAggregatesRoundsAndClearsForNextParty(t *testing.T) {
	fixture := newTableOrderingFixture(t)

	first := checkoutTableRound(t, fixture, 2, "a") // 2 x 250 = 500
	completeTableRound(t, fixture, first)
	board, err := fixture.service.MerchantTableBoard(fixture.merchant.ID, fixture.store.ID)
	if err != nil {
		t.Fatal(err)
	}
	table := board.Tables[0]
	if table.Status != TableBoardStatusDining || table.OrderCount != 1 || table.ItemCount != 2 ||
		table.ReceivedAmount != 500 || table.PendingAmount != 0 || len(table.Orders) != 1 || table.Orders[0].Round != 1 {
		t.Fatalf("dining after first round mismatch: %+v", table)
	}

	joined, err := fixture.service.JoinTableSession(dto.JoinTableSessionRequest{
		StoreID: fixture.store.ID, TableNo: fixture.tableNo, TableCode: fixture.tableCode,
	})
	if err != nil || !joined.AddDishes || joined.Locked || len(joined.Items) != 0 || joined.OrderCount != 1 {
		t.Fatalf("rescan while dining should open empty add-dishes cart: %+v err=%v", joined, err)
	}
	add := checkoutTableRound(t, fixture, 1, "b") // +250, still unpaid
	if add.ID == first.ID {
		t.Fatal("add-dishes checkout reused the first order")
	}
	board, err = fixture.service.MerchantTableBoard(fixture.merchant.ID, fixture.store.ID)
	if err != nil {
		t.Fatal(err)
	}
	table = board.Tables[0]
	if table.Status != TableBoardStatusAwaitingPayment || table.OrderCount != 2 || table.ItemCount != 3 ||
		table.ReceivedAmount != 500 || table.PendingAmount != 250 || table.TotalAmount != 500 ||
		len(table.Orders) != 2 || table.Order == nil || table.Order.ID != add.ID || table.Order.Round != 2 {
		t.Fatalf("pending add-dishes aggregation mismatch: %+v", table)
	}
	if _, _, err := fixture.service.Checkout(fixture.sessionID, fixture.tableCode,
		tableCheckoutRequest(strings.Repeat("c", 64), strings.Repeat("8", 64))); err == nil {
		t.Fatal("concurrent second add-dishes checkout was allowed while one round is pending")
	}

	completeTableRound(t, fixture, add)
	board, err = fixture.service.MerchantTableBoard(fixture.merchant.ID, fixture.store.ID)
	if err != nil {
		t.Fatal(err)
	}
	table = board.Tables[0]
	if table.Status != TableBoardStatusDining || table.OrderCount != 2 || table.ItemCount != 3 ||
		table.ReceivedAmount != 750 || table.PendingAmount != 0 || len(table.Orders) != 2 {
		t.Fatalf("dining after add-dishes mismatch: %+v", table)
	}

	board, err = fixture.service.TransitionMerchantTableBoardAction(fixture.merchant.ID, fixture.store.ID, 1, TableBoardActionMarkLeft)
	if err != nil || board.Tables[0].Status != TableBoardStatusCleaning {
		t.Fatalf("mark-left board=%+v err=%v", board, err)
	}
	if _, err := fixture.service.UpdateCartItem(fixture.sessionID, fixture.tableCode, dto.UpdateTableCartItemRequest{
		ProductID: fixture.product.ID, Action: "add", Quantity: 1,
	}); err == nil || !strings.Contains(err.Error(), "待清台") {
		t.Fatalf("cleaning table must forbid add-dishes, err=%v", err)
	}
	if _, _, err := fixture.service.Checkout(fixture.sessionID, fixture.tableCode,
		tableCheckoutRequest(strings.Repeat("d", 64), strings.Repeat("7", 64))); err == nil || !strings.Contains(err.Error(), "待清台") {
		t.Fatalf("cleaning table checkout must be forbidden, err=%v", err)
	}

	board, err = fixture.service.TransitionMerchantTableBoardAction(fixture.merchant.ID, fixture.store.ID, 1, TableBoardActionFinishCleaning)
	if err != nil {
		t.Fatal(err)
	}
	table = board.Tables[0]
	if table.Status != TableBoardStatusAvailable || table.OrderCount != 0 || table.ItemCount != 0 ||
		table.ReceivedAmount != 0 || table.PendingAmount != 0 || len(table.Orders) != 0 || table.Order != nil {
		t.Fatalf("cleaned table must not retain prior party totals: %+v", table)
	}
	var session model.TableSession
	if err := fixture.db.First(&session, fixture.sessionID).Error; err != nil {
		t.Fatal(err)
	}
	if session.CycleNo != 2 {
		t.Fatalf("cleaning should advance occupancy cycle to 2, got %d", session.CycleNo)
	}
	next := checkoutTableRound(t, fixture, 1, "e")
	board, err = fixture.service.MerchantTableBoard(fixture.merchant.ID, fixture.store.ID)
	if err != nil {
		t.Fatal(err)
	}
	table = board.Tables[0]
	if table.OrderCount != 1 || table.PendingAmount != 250 || table.ReceivedAmount != 0 ||
		len(table.Orders) != 1 || table.Orders[0].ID != next.ID || table.Orders[0].Round != 1 {
		t.Fatalf("next party aggregation leaked prior cycle: %+v", table)
	}
	if _, err := fixture.service.MerchantTableBoard(fixture.merchant.ID+999, fixture.store.ID); !errors.Is(err, ErrTableBoardStoreNotFound) {
		t.Fatalf("cross-tenant board error=%v", err)
	}
}

func TestCancelledAndTimedOutAddDishesRoundsKeepTableDining(t *testing.T) {
	fixture := newTableOrderingFixture(t)
	first := checkoutTableRound(t, fixture, 2, "f")
	completeTableRound(t, fixture, first)

	cancelled := checkoutTableRound(t, fixture, 1, "1")
	// Money gate: a claimed/paid round cannot be closed directly; the
	// merchant confirms payment, registers the full offline refund, and
	// only then closes.
	if _, err := fixture.service.orders.MarkCustomerStoreOrderPaid(cancelled.OrderNo, strings.Repeat("9", 64)); err != nil {
		t.Fatal(err)
	}
	if err := fixture.service.orders.CloseMerchantOrder(fixture.merchant.ID, cancelled.ID, dto.CloseMerchantOrderRequest{}); err == nil {
		t.Fatal("payment_confirming round must not close directly")
	}
	if _, err := fixture.service.orders.ConfirmMerchantOrderPayment(fixture.merchant.ID, cancelled.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := fixture.service.orders.RecordManualRefundMerchantOrder(fixture.merchant.ID, cancelled.ID, dto.RefundOrderRequest{Full: true, Reason: "取消本轮线下退回"}, 1, "merchant_admin"); err != nil {
		t.Fatal(err)
	}
	if err := fixture.service.orders.CloseMerchantOrder(fixture.merchant.ID, cancelled.ID, dto.CloseMerchantOrderRequest{}); err != nil {
		t.Fatalf("close add-dishes round: %v", err)
	}
	board, err := fixture.service.MerchantTableBoard(fixture.merchant.ID, fixture.store.ID)
	if err != nil {
		t.Fatal(err)
	}
	table := board.Tables[0]
	if table.Status != TableBoardStatusDining || table.OrderCount != 1 || table.ItemCount != 2 ||
		table.ReceivedAmount != 500 || table.PendingAmount != 0 || len(table.Orders) != 2 {
		t.Fatalf("cancelled add-dishes round released or double-counted table: %+v", table)
	}
	if _, err := fixture.service.TransitionMerchantTableBoardAction(fixture.merchant.ID, fixture.store.ID, 1, TableBoardActionFinishCleaning); !errors.Is(err, ErrTableBoardInvalidTransition) {
		t.Fatalf("finish cleaning while dining error=%v", err)
	}

	timedOut := checkoutTableRound(t, fixture, 3, "2")
	if err := fixture.db.Model(&model.Order{}).Where("id = ?", timedOut.ID).
		UpdateColumn("created_at", time.Now().Add(-31*time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	snapshot, err := fixture.service.SessionSnapshot(fixture.sessionID, fixture.tableCode)
	if err != nil || snapshot.Status != tableSessionDining || !snapshot.AddDishes || snapshot.Locked {
		t.Fatalf("timed-out add-dishes round should return to dining: %+v err=%v", snapshot, err)
	}
	var stored model.Order
	if err := fixture.db.First(&stored, timedOut.ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.Status != "closed" || stored.PaidAt != nil {
		t.Fatalf("timed-out add-dishes order mismatch: %+v", stored)
	}
	board, err = fixture.service.MerchantTableBoard(fixture.merchant.ID, fixture.store.ID)
	if err != nil {
		t.Fatal(err)
	}
	table = board.Tables[0]
	if table.Status != TableBoardStatusDining || table.OrderCount != 1 || table.ItemCount != 2 ||
		table.ReceivedAmount != 500 || table.PendingAmount != 0 || len(table.Orders) != 3 {
		t.Fatalf("timed-out add-dishes aggregation mismatch: %+v", table)
	}
}

func TestTableAddDishesSubscriptionAndMaintenanceBlocks(t *testing.T) {
	fixture := newTableOrderingFixture(t)
	first := checkoutTableRound(t, fixture, 1, "3")
	completeTableRound(t, fixture, first)
	if _, err := fixture.service.UpdateCartItem(fixture.sessionID, fixture.tableCode, dto.UpdateTableCartItemRequest{
		ProductID: fixture.product.ID, Action: "add", Quantity: 1,
	}); err != nil {
		t.Fatal(err)
	}

	expiredAt := time.Now().Add(-time.Hour)
	if err := fixture.db.Model(&model.Merchant{}).Where("id = ?", fixture.merchant.ID).
		Updates(map[string]interface{}{"subscription_status": "expired", "subscription_expire_at": expiredAt}).Error; err != nil {
		t.Fatal(err)
	}
	if _, _, err := fixture.service.Checkout(fixture.sessionID, fixture.tableCode,
		tableCheckoutRequest(strings.Repeat("4", 64), strings.Repeat("9", 64))); !errors.Is(err, errMerchantSubscriptionBlocksNewOrders) {
		t.Fatalf("expired subscription add-dishes checkout error=%v", err)
	}
	snapshot, err := fixture.service.SessionSnapshot(fixture.sessionID, fixture.tableCode)
	if err != nil || len(snapshot.Items) != 1 || snapshot.Status != tableSessionDining {
		t.Fatalf("blocked checkout should retain add-dishes cart: %+v err=%v", snapshot, err)
	}

	future := time.Now().Add(time.Hour)
	if err := fixture.db.Model(&model.Merchant{}).Where("id = ?", fixture.merchant.ID).
		Updates(map[string]interface{}{"subscription_status": "active", "subscription_expire_at": future}).Error; err != nil {
		t.Fatal(err)
	}
	plan := model.MaintenancePlan{
		Title: "合成维护", WindowStart: time.Now().Add(-time.Hour), WindowEnd: time.Now().Add(time.Hour),
		AffectedModules: "ordering", Status: model.MaintenanceStatusActive, CreatedBy: 1,
	}
	if err := fixture.db.Create(&plan).Error; err != nil {
		t.Fatal(err)
	}
	if _, _, err := fixture.service.Checkout(fixture.sessionID, fixture.tableCode,
		tableCheckoutRequest(strings.Repeat("5", 64), strings.Repeat("9", 64))); err == nil || !strings.Contains(err.Error(), "维护") {
		t.Fatalf("maintenance add-dishes checkout error=%v", err)
	}
	var orderCount int64
	if err := fixture.db.Model(&model.Order{}).Count(&orderCount).Error; err != nil || orderCount != 1 {
		t.Fatalf("blocked add-dishes checkout created orders: count=%d err=%v", orderCount, err)
	}
}

func TestTableBoardAggregateRefundAndPendingBasis(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.Local)
	paidAt := now.Add(-time.Hour)
	orders := []model.Order{
		{Status: "completed", TotalAmount: 1000, RefundedAmount: 300, RefundStatus: "partial", PaidAt: &paidAt, Items: `[{"quantity":2}]`},
		{Status: "payment_confirming", TotalAmount: 500, Items: `[{"quantity":1}]`},
		{Status: "closed", TotalAmount: 700, PaidAt: &paidAt, Items: `[{"quantity":7}]`},
		{Status: "pending", TotalAmount: 900, Items: `[{"quantity":9}]`, BaseModel: model.BaseModel{CreatedAt: now.Add(-31 * time.Minute)}},
		{Status: "submitted", TotalAmount: 400, Items: `[{"quantity":4}]`},
	}
	aggregate := aggregateTableBoardOrders(orders, now)
	if aggregate.OrderCount != 3 || aggregate.ItemCount != 7 || aggregate.ReceivedAmount != 700 ||
		aggregate.PendingAmount != 900 || aggregate.RefundedAmount != 300 {
		t.Fatalf("aggregate basis mismatch: %+v", aggregate)
	}
}
