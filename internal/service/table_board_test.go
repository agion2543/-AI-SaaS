package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
)

func TestDeriveTableBoardStateCoversMerchantWorkflow(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.Local)
	paidAt := now.Add(-10 * time.Minute)
	orderID := uint(99)
	locked := &model.TableSession{Status: tableSessionLocked, CheckoutOrderID: &orderID}
	tests := []struct {
		name  string
		input tableBoardDerivationInput
		want  string
	}{
		{"available", tableBoardDerivationInput{Session: &model.TableSession{Status: tableSessionOpen}, Now: now}, TableBoardStatusAvailable},
		{"ordering", tableBoardDerivationInput{Session: &model.TableSession{Status: tableSessionOpen}, CartItemCount: 2, Now: now}, TableBoardStatusOrdering},
		{"pending", tableBoardDerivationInput{Session: locked, Order: &model.Order{Status: "pending", TotalAmount: 500, BaseModel: model.BaseModel{CreatedAt: now.Add(-time.Minute)}}, Now: now}, TableBoardStatusAwaitingPayment},
		{"failed", tableBoardDerivationInput{Session: locked, Order: &model.Order{Status: "failed", TotalAmount: 500, BaseModel: model.BaseModel{CreatedAt: now.Add(-time.Minute)}}, Now: now}, TableBoardStatusAwaitingPayment},
		{"confirming", tableBoardDerivationInput{Session: locked, Order: &model.Order{Status: "payment_confirming", TotalAmount: 500, BaseModel: model.BaseModel{CreatedAt: now}}, Now: now}, TableBoardStatusAwaitingPaymentConfirmation},
		{"submitted", tableBoardDerivationInput{Session: locked, Order: &model.Order{Status: "submitted", TotalAmount: 500, BaseModel: model.BaseModel{CreatedAt: now}}, Now: now}, TableBoardStatusAwaitingAcceptance},
		{"received", tableBoardDerivationInput{Session: locked, Order: &model.Order{Status: "received", TotalAmount: 500, PaidAt: &paidAt, BaseModel: model.BaseModel{CreatedAt: now}}, Now: now}, TableBoardStatusAwaitingAcceptance},
		{"accepted", tableBoardDerivationInput{Session: locked, Order: &model.Order{Status: "accepted", TotalAmount: 500, PaidAt: &paidAt, BaseModel: model.BaseModel{CreatedAt: now}}, Now: now}, TableBoardStatusPreparing},
		{"preparing", tableBoardDerivationInput{Session: locked, Order: &model.Order{Status: "preparing", TotalAmount: 500, PaidAt: &paidAt, BaseModel: model.BaseModel{CreatedAt: now}}, Now: now}, TableBoardStatusPreparing},
		{"completed legacy locked", tableBoardDerivationInput{Session: locked, Order: &model.Order{Status: "completed", TotalAmount: 500, PaidAt: &paidAt, BaseModel: model.BaseModel{CreatedAt: now}}, Now: now}, TableBoardStatusDining},
		{"dining", tableBoardDerivationInput{Session: &model.TableSession{Status: tableSessionDining, CheckoutOrderID: &orderID}, Order: &model.Order{Status: "completed", TotalAmount: 500, PaidAt: &paidAt, BaseModel: model.BaseModel{CreatedAt: now}}, Now: now}, TableBoardStatusDining},
		{"cleaning", tableBoardDerivationInput{Session: &model.TableSession{Status: tableSessionCleaning, CheckoutOrderID: &orderID}, Order: &model.Order{Status: "completed", TotalAmount: 500, PaidAt: &paidAt, BaseModel: model.BaseModel{CreatedAt: now}}, Now: now}, TableBoardStatusCleaning},
		{"closed exception", tableBoardDerivationInput{Session: locked, Order: &model.Order{Status: "closed", TotalAmount: 500, BaseModel: model.BaseModel{CreatedAt: now}}, Now: now}, TableBoardStatusException},
		{"cancelled exception", tableBoardDerivationInput{Session: locked, Order: &model.Order{Status: "cancelled", TotalAmount: 500, BaseModel: model.BaseModel{CreatedAt: now}}, Now: now}, TableBoardStatusException},
		{"expired exception", tableBoardDerivationInput{Session: locked, Order: &model.Order{Status: "pending", TotalAmount: 500, BaseModel: model.BaseModel{CreatedAt: now.Add(-31 * time.Minute)}}, Now: now}, TableBoardStatusException},
		{"full refund exception", tableBoardDerivationInput{Session: locked, Order: &model.Order{Status: "accepted", TotalAmount: 500, RefundedAmount: 500, RefundStatus: "full", PaidAt: &paidAt, BaseModel: model.BaseModel{CreatedAt: now}}, Now: now}, TableBoardStatusException},
		{"missing order exception", tableBoardDerivationInput{Session: locked, Now: now}, TableBoardStatusException},
		{"unknown session exception", tableBoardDerivationInput{Session: &model.TableSession{Status: "mystery"}, Now: now}, TableBoardStatusException},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, _, actions := deriveTableBoardState(test.input)
			if got != test.want {
				t.Fatalf("derived status=%q want %q actions=%v", got, test.want, actions)
			}
			if tableBoardStatusLabel(got) == "" {
				t.Fatalf("status %q has no label", got)
			}
		})
	}
}

func createTableBoardOrder(t *testing.T, fixture tableOrderingFixture, tableNo int, status string, paid bool) (model.TableSession, model.Order) {
	t.Helper()
	now := time.Now()
	var paidAt *time.Time
	if paid {
		value := now.Add(-5 * time.Minute)
		paidAt = &value
	}
	order := model.Order{
		OrderNo:        fmt.Sprintf("TABLE-BOARD-%d-%d", tableNo, now.UnixNano()),
		OrderType:      "store_order",
		MerchantID:     &fixture.merchant.ID,
		StoreID:        &fixture.store.ID,
		CustomerPhone:  "13800138000",
		Amount:         500,
		TotalAmount:    500,
		Items:          `[{"product_id":1,"name":"合成商品","price":250,"quantity":2,"line_amount":500}]`,
		Status:         status,
		PaymentChannel: "merchant_qr",
		Channel:        model.OrderChannelTable,
		PaidAt:         paidAt,
	}
	if err := fixture.db.Create(&order).Error; err != nil {
		t.Fatalf("create table board order: %v", err)
	}
	var session model.TableSession
	err := fixture.db.Where("store_id = ? AND table_no = ?", fixture.store.ID, tableNo).First(&session).Error
	if err != nil {
		session = model.TableSession{
			StoreID: fixture.store.ID, TableNo: tableNo, Status: tableSessionLocked, CheckoutOrderID: &order.ID, LockedAt: &now,
		}
		if err := fixture.db.Create(&session).Error; err != nil {
			t.Fatalf("create table board session: %v", err)
		}
	} else if err := fixture.db.Model(&session).Updates(map[string]interface{}{
		"status": tableSessionLocked, "checkout_order_id": order.ID, "locked_at": now,
	}).Error; err != nil {
		t.Fatalf("lock existing table board session: %v", err)
	} else {
		session.Status = tableSessionLocked
		session.CheckoutOrderID = &order.ID
		session.LockedAt = &now
	}
	label := fmt.Sprintf("%d号桌", tableNo)
	if err := fixture.db.Create(&model.TableOrderDetail{
		OrderID: order.ID, SessionID: session.ID, TableNo: tableNo, TableLabelSnapshot: &label, CycleNo: effectiveTableCycle(&session),
	}).Error; err != nil {
		t.Fatalf("create table order detail: %v", err)
	}
	if err := fixture.db.Create(&model.TableCartItem{SessionID: session.ID, ProductID: fixture.product.ID, Quantity: 2}).Error; err != nil {
		t.Fatalf("create retained table cart item: %v", err)
	}
	return session, order
}

func TestMerchantTableBoardAggregationTenantIsolationAndPrivacy(t *testing.T) {
	fixture := newTableOrderingFixture(t)
	if _, err := fixture.service.ConfigureStoreTables(fixture.merchant.ID, fixture.store.ID, 4, nil, func(_ int, code string) string { return code }); err != nil {
		t.Fatalf("configure four tables: %v", err)
	}
	if _, err := fixture.service.UpdateCartItem(fixture.sessionID, fixture.tableCode, dto.UpdateTableCartItemRequest{
		ProductID: fixture.product.ID, Action: "add", Quantity: 2,
	}); err != nil {
		t.Fatalf("add ordering cart item: %v", err)
	}
	createTableBoardOrder(t, fixture, 2, "payment_confirming", false)
	createTableBoardOrder(t, fixture, 3, "accepted", true)

	board, err := fixture.service.MerchantTableBoard(fixture.merchant.ID, fixture.store.ID)
	if err != nil {
		t.Fatalf("load merchant table board: %v", err)
	}
	if board.TableCount != 4 || len(board.Tables) != 4 {
		t.Fatalf("unexpected board size: %+v", board)
	}
	if board.Tables[0].Status != TableBoardStatusOrdering || board.Tables[0].CartItemCount != 2 || board.Tables[0].CartAmount != 500 {
		t.Fatalf("ordering table mismatch: %+v", board.Tables[0])
	}
	if board.Tables[1].Status != TableBoardStatusAwaitingPaymentConfirmation || board.Tables[1].Order == nil || board.Tables[1].Order.ItemCount != 2 ||
		board.Tables[1].ReceivedAmount != 0 || board.Tables[1].PendingAmount != 500 || board.Tables[1].TotalAmount != 0 {
		t.Fatalf("payment confirmation table mismatch: %+v", board.Tables[1])
	}
	if board.Tables[2].Status != TableBoardStatusPreparing || board.Tables[2].TotalAmount != 500 || board.Tables[2].ReceivedAmount != 500 || board.Tables[2].PendingAmount != 0 {
		t.Fatalf("preparing table mismatch: %+v", board.Tables[2])
	}
	if board.Tables[3].Status != TableBoardStatusAvailable {
		t.Fatalf("empty table mismatch: %+v", board.Tables[3])
	}
	if board.Counts[TableBoardStatusOrdering] != 1 || board.Counts["attention"] != 1 {
		t.Fatalf("board counts mismatch: %+v", board.Counts)
	}
	encoded, err := json.Marshal(board)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), fixture.tableCode) || strings.Contains(string(encoded), "13800138000") {
		t.Fatalf("board leaked table secret or full customer phone: %s", encoded)
	}
	if _, err := fixture.service.MerchantTableBoard(fixture.merchant.ID+999, fixture.store.ID); !errors.Is(err, ErrTableBoardStoreNotFound) {
		t.Fatalf("cross-tenant board error=%v want store not found", err)
	}
	if _, err := fixture.service.TransitionMerchantTableBoardAction(fixture.merchant.ID+999, fixture.store.ID, 2, TableBoardActionFinishCleaning); !errors.Is(err, ErrTableBoardStoreNotFound) {
		t.Fatalf("cross-tenant action error=%v want store not found", err)
	}
	if _, err := fixture.service.TransitionMerchantTableBoardAction(fixture.merchant.ID, fixture.store.ID, 2, TableBoardActionReleaseTable); !errors.Is(err, ErrTableBoardInvalidTransition) {
		t.Fatalf("locked order table release error=%v", err)
	}
	board, err = fixture.service.TransitionMerchantTableBoardAction(fixture.merchant.ID, fixture.store.ID, 1, TableBoardActionReleaseTable)
	if err != nil || board.Tables[0].Status != TableBoardStatusAvailable || board.Tables[0].CartItemCount != 0 {
		t.Fatalf("release ordering table board=%+v err=%v", board, err)
	}
}

func TestCompletedTableOrderStaysDiningUntilStaffClears(t *testing.T) {
	fixture := newTableOrderingFixture(t)
	session, order := createTableBoardOrder(t, fixture, 1, "accepted", true)
	if session.ID != fixture.sessionID {
		t.Fatalf("helper session=%d fixture session=%d", session.ID, fixture.sessionID)
	}

	if err := fixture.service.orders.CompleteMerchantOrder(fixture.merchant.ID, order.ID); err != nil {
		t.Fatalf("complete table order: %v", err)
	}
	var storedSession model.TableSession
	if err := fixture.db.First(&storedSession, fixture.sessionID).Error; err != nil {
		t.Fatal(err)
	}
	if storedSession.Status != tableSessionDining || storedSession.CheckoutOrderID == nil || *storedSession.CheckoutOrderID != order.ID {
		t.Fatalf("completed order did not keep table dining: %+v", storedSession)
	}
	board, err := fixture.service.MerchantTableBoard(fixture.merchant.ID, fixture.store.ID)
	if err != nil || board.Tables[0].Status != TableBoardStatusDining {
		t.Fatalf("board after completion=%+v err=%v", board, err)
	}
	snapshot, err := fixture.service.UpdateCartItem(fixture.sessionID, fixture.tableCode, dto.UpdateTableCartItemRequest{
		ProductID: fixture.product.ID, Action: "add", Quantity: 1,
	})
	if err != nil || !snapshot.AddDishes || snapshot.Locked || len(snapshot.Items) != 1 {
		t.Fatalf("dining table should open an add-dishes cart: snapshot=%+v err=%v", snapshot, err)
	}
	board, err = fixture.service.MerchantTableBoard(fixture.merchant.ID, fixture.store.ID)
	if err != nil || board.Tables[0].Status != TableBoardStatusOrdering || board.Tables[0].StatusLabel != "加菜中" {
		t.Fatalf("add-dishes cart board=%+v err=%v", board, err)
	}
	board, err = fixture.service.TransitionMerchantTableBoardAction(fixture.merchant.ID, fixture.store.ID, 1, TableBoardActionReleaseTable)
	if err != nil || board.Tables[0].Status != TableBoardStatusDining || board.Tables[0].CartItemCount != 0 {
		t.Fatalf("releasing add-dishes cart must keep dining: board=%+v err=%v", board, err)
	}
	if _, err := fixture.service.TransitionMerchantTableBoardAction(fixture.merchant.ID, fixture.store.ID, 1, TableBoardActionFinishCleaning); !errors.Is(err, ErrTableBoardInvalidTransition) {
		t.Fatalf("finish cleaning before mark-left error=%v", err)
	}
	board, err = fixture.service.TransitionMerchantTableBoardAction(fixture.merchant.ID, fixture.store.ID, 1, TableBoardActionMarkLeft)
	if err != nil || board.Tables[0].Status != TableBoardStatusCleaning {
		t.Fatalf("mark-left board=%+v err=%v", board, err)
	}
	board, err = fixture.service.TransitionMerchantTableBoardAction(fixture.merchant.ID, fixture.store.ID, 1, TableBoardActionFinishCleaning)
	if err != nil || board.Tables[0].Status != TableBoardStatusAvailable || board.Tables[0].Order != nil {
		t.Fatalf("finish-cleaning board=%+v err=%v", board, err)
	}
	storedSession = model.TableSession{}
	if err := fixture.db.First(&storedSession, fixture.sessionID).Error; err != nil {
		t.Fatal(err)
	}
	if storedSession.Status != tableSessionOpen || storedSession.CheckoutOrderID != nil || storedSession.LockedAt != nil {
		t.Fatalf("cleared session retained old order occupancy: %+v", storedSession)
	}
	var cartCount int64
	if err := fixture.db.Model(&model.TableCartItem{}).Where("session_id = ?", fixture.sessionID).Count(&cartCount).Error; err != nil || cartCount != 0 {
		t.Fatalf("cleared cart count=%d err=%v", cartCount, err)
	}
	if _, err := fixture.service.UpdateCartItem(fixture.sessionID, fixture.tableCode, dto.UpdateTableCartItemRequest{
		ProductID: fixture.product.ID, Action: "add", Quantity: 1,
	}); err != nil {
		t.Fatalf("cleared table should accept a new customer cart: %v", err)
	}
}

func TestTableBoardExceptionRequiresExplicitRelease(t *testing.T) {
	fixture := newTableOrderingFixture(t)
	if _, err := fixture.service.ConfigureStoreTables(fixture.merchant.ID, fixture.store.ID, 3, nil, func(_ int, code string) string { return code }); err != nil {
		t.Fatal(err)
	}
	_, closedOrder := createTableBoardOrder(t, fixture, 2, "closed", false)
	_, expiredOrder := createTableBoardOrder(t, fixture, 3, "pending", false)
	if err := fixture.db.Model(&model.Order{}).Where("id = ?", expiredOrder.ID).
		UpdateColumn("created_at", time.Now().Add(-31*time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	board, err := fixture.service.MerchantTableBoard(fixture.merchant.ID, fixture.store.ID)
	if err != nil {
		t.Fatal(err)
	}
	if board.Tables[1].Status != TableBoardStatusException || board.Tables[2].Status != TableBoardStatusException {
		t.Fatalf("closed/expired tables must remain exceptions: %+v", board.Tables)
	}
	board, err = fixture.service.TransitionMerchantTableBoardAction(fixture.merchant.ID, fixture.store.ID, 2, TableBoardActionFinishCleaning)
	if err != nil || board.Tables[1].Status != TableBoardStatusAvailable {
		t.Fatalf("release closed table board=%+v err=%v", board, err)
	}
	board, err = fixture.service.TransitionMerchantTableBoardAction(fixture.merchant.ID, fixture.store.ID, 3, TableBoardActionFinishCleaning)
	if err != nil || board.Tables[2].Status != TableBoardStatusAvailable {
		t.Fatalf("release expired table board=%+v err=%v", board, err)
	}
	var storedExpired model.Order
	if err := fixture.db.First(&storedExpired, expiredOrder.ID).Error; err != nil {
		t.Fatal(err)
	}
	if storedExpired.Status != "closed" || storedExpired.PaidAt != nil {
		t.Fatalf("expired order release must close without payment: %+v", storedExpired)
	}
	var storedClosed model.Order
	if err := fixture.db.First(&storedClosed, closedOrder.ID).Error; err != nil || storedClosed.Status != "closed" {
		t.Fatalf("closed order changed during release: %+v err=%v", storedClosed, err)
	}
	if _, err := fixture.service.TransitionMerchantTableBoardAction(fixture.merchant.ID, fixture.store.ID, 1, TableBoardActionMarkLeft); !errors.Is(err, ErrTableBoardInvalidTransition) {
		t.Fatalf("available table mark-left error=%v", err)
	}
}
