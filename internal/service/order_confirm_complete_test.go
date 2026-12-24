package service

import (
	"errors"
	"sync"
	"testing"

	"gorm.io/gorm"

	"go-web-gin-health/internal/model"
)

func setupConfirmComplete(t *testing.T, orderNo, status, channel string, withDetail bool) (*gorm.DB, model.Merchant, model.Order) {
	t.Helper()
	db, merchant, order, _ := setupPaymentMarkOrder(t, orderNo, status)
	if err := db.Model(&model.Order{}).Where("id = ?", order.ID).Update("channel", channel).Error; err != nil {
		t.Fatal(err)
	}
	if withDetail {
		session := model.TableSession{StoreID: *order.StoreID, TableNo: 3, Status: "locked"}
		if err := db.Create(&session).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&model.TableOrderDetail{OrderID: order.ID, SessionID: session.ID, TableNo: 3}).Error; err != nil {
			t.Fatal(err)
		}
	}
	return db, merchant, reloadOrder(t, db, order.ID)
}

func TestConfirmCompleteDineInSuccessAndRepeat(t *testing.T) {
	db, merchant, order := setupConfirmComplete(t, "CC-TABLE-OK", "payment_confirming", "table", true)
	svc := NewOrderService(db)
	if err := svc.ConfirmPaymentAndCompleteMerchantOrder(merchant.ID, order.ID); err != nil {
		t.Fatal(err)
	}
	got := reloadOrder(t, db, order.ID)
	if got.Status != "completed" || got.PaidAt == nil {
		t.Fatalf("status=%s paid=%v", got.Status, got.PaidAt)
	}
	var records int64
	db.Model(&model.PaymentRecord{}).Where("order_id = ?", order.ID).Count(&records)
	if records != 1 {
		t.Fatalf("payment records=%d want 1", records)
	}
	// Repeat: rejected by whitelist, no duplicate record.
	if err := svc.ConfirmPaymentAndCompleteMerchantOrder(merchant.ID, order.ID); err == nil {
		t.Fatal("repeat should fail")
	}
	db.Model(&model.PaymentRecord{}).Where("order_id = ?", order.ID).Count(&records)
	if records != 1 {
		t.Fatalf("after repeat records=%d want 1", records)
	}
}

func TestConfirmCompleteRejectsNonDineIn(t *testing.T) {
	for _, tc := range []struct {
		no, channel string
		detail      bool
	}{
		{"CC-QR", "store_qr", false},
		{"CC-SHARE", "share", false},
		{"CC-TABLE-NODETAIL", "table", false}, // forged channel without detail
		{"CC-QR-DETAIL", "store_qr", true},    // detail alone insufficient
	} {
		db, merchant, order := setupConfirmComplete(t, tc.no, "payment_confirming", tc.channel, tc.detail)
		if err := NewOrderService(db).ConfirmPaymentAndCompleteMerchantOrder(merchant.ID, order.ID); err == nil {
			t.Fatalf("%s should be rejected", tc.no)
		}
		if got := reloadOrder(t, db, order.ID); got.PaidAt != nil || got.Status == "completed" {
			t.Fatalf("%s mutated: %+v", tc.no, got)
		}
	}
}

func TestConfirmCompleteRejectsStatesAndRefundAndCrossMerchant(t *testing.T) {
	for _, status := range []string{"pending", "completed", "closed", "received"} {
		db, merchant, order := setupConfirmComplete(t, "CC-ST-"+status, status, "table", true)
		if err := NewOrderService(db).ConfirmPaymentAndCompleteMerchantOrder(merchant.ID, order.ID); err == nil {
			t.Fatalf("status %s should be rejected", status)
		}
	}
	db, merchant, order := setupConfirmComplete(t, "CC-REFUND", "payment_confirming", "table", true)
	db.Model(&model.Order{}).Where("id = ?", order.ID).Updates(map[string]interface{}{"refunded_amount": 100, "refund_status": "partial"})
	if err := NewOrderService(db).ConfirmPaymentAndCompleteMerchantOrder(merchant.ID, order.ID); err == nil {
		t.Fatal("refunded should be rejected")
	}
	db2, merchant2, order2 := setupConfirmComplete(t, "CC-CROSS", "payment_confirming", "table", true)
	if err := NewOrderService(db2).ConfirmPaymentAndCompleteMerchantOrder(merchant2.ID+999, order2.ID); err == nil {
		t.Fatal("cross merchant should be rejected")
	}
}

func TestConfirmCompleteConcurrent(t *testing.T) {
	db, merchant, order := setupConfirmComplete(t, "CC-CONC", "payment_confirming", "table", true)
	// SQLite has no row locks; a single connection serialises the
	// underlying writers the way InnoDB row locks would, while the four
	// goroutines still enter the service concurrently. Real MySQL
	// concurrency is covered by order_confirm_complete_mysql_test.go.
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	svc := NewOrderService(db)
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = svc.ConfirmPaymentAndCompleteMerchantOrder(merchant.ID, order.ID)
		}(i)
	}
	wg.Wait()
	success := 0
	for _, e := range errs {
		if e == nil {
			success++
		}
	}
	if success != 1 {
		t.Fatalf("success=%d errs=%v", success, errs)
	}
	var records int64
	db.Model(&model.PaymentRecord{}).Where("order_id = ?", order.ID).Count(&records)
	if records != 1 {
		t.Fatalf("records=%d want 1", records)
	}
}

func TestConfirmCompletePartialSuccess(t *testing.T) {
	db, merchant, order := setupConfirmComplete(t, "CC-PARTIAL", "payment_confirming", "table", true)
	// Fault injection: completing the order aborts, payment confirm commits.
	if err := db.Exec("CREATE TRIGGER cc_block_complete BEFORE UPDATE OF status ON orders WHEN NEW.status='completed' BEGIN SELECT RAISE(ABORT,'blocked'); END").Error; err != nil {
		t.Fatal(err)
	}
	err := NewOrderService(db).ConfirmPaymentAndCompleteMerchantOrder(merchant.ID, order.ID)
	if !errors.Is(err, ErrConfirmCompletePartial) {
		t.Fatalf("err=%v want partial", err)
	}
	got := reloadOrder(t, db, order.ID)
	if got.PaidAt == nil || got.Status == "completed" {
		t.Fatalf("partial state status=%s paid=%v", got.Status, got.PaidAt)
	}
	var records int64
	db.Model(&model.PaymentRecord{}).Where("order_id = ?", order.ID).Count(&records)
	if records != 1 {
		t.Fatalf("records=%d want 1", records)
	}
}

func TestConfirmCompleteDetailMustBindCurrentOrder(t *testing.T) {
	assertRejectedUnchanged := func(t *testing.T, db *gorm.DB, merchantID, orderID uint) {
		t.Helper()
		before := reloadOrder(t, db, orderID)
		if err := NewOrderService(db).ConfirmPaymentAndCompleteMerchantOrder(merchantID, orderID); err == nil {
			t.Fatal("incomplete table association should be rejected")
		}
		after := reloadOrder(t, db, orderID)
		var records int64
		db.Model(&model.PaymentRecord{}).Where("order_id = ?", orderID).Count(&records)
		if after.Status != before.Status || after.PaidAt != nil || records != 0 {
			t.Fatalf("rejected order mutated status=%s paid=%v records=%d", after.Status, after.PaidAt, records)
		}
	}

	// Another order in the same store has a detail; current order has none.
	db, merchant, order := setupConfirmComplete(t, "CC-OTHER-DETAIL", "payment_confirming", "table", false)
	other := model.Order{OrderNo: "CC-OTHER-DETAIL-2", OrderType: "store_order", MerchantID: &merchant.ID, StoreID: order.StoreID, Status: "payment_confirming", Amount: 1200, TotalAmount: 1200, Items: "[]", Channel: "table"}
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	session := model.TableSession{StoreID: *order.StoreID, TableNo: 3, Status: "locked"}
	if err := db.Create(&session).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.TableOrderDetail{OrderID: other.ID, SessionID: session.ID, TableNo: 3}).Error; err != nil {
		t.Fatal(err)
	}
	assertRejectedUnchanged(t, db, merchant.ID, order.ID)

	// Current order detail points to another store's session.
	db, merchant, order = setupConfirmComplete(t, "CC-OTHER-STORE", "payment_confirming", "table", false)
	otherStore := model.Store{MerchantID: merchant.ID, Name: "other", Status: "active", IsOpen: true}
	if err := db.Create(&otherStore).Error; err != nil {
		t.Fatal(err)
	}
	session = model.TableSession{StoreID: otherStore.ID, TableNo: 3, Status: "locked"}
	if err := db.Create(&session).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.TableOrderDetail{OrderID: order.ID, SessionID: session.ID, TableNo: 3}).Error; err != nil {
		t.Fatal(err)
	}
	assertRejectedUnchanged(t, db, merchant.ID, order.ID)

	// Detail/session table numbers disagree: forged/incomplete association.
	db, merchant, order = setupConfirmComplete(t, "CC-TABLE-MISMATCH", "payment_confirming", "table", false)
	session = model.TableSession{StoreID: *order.StoreID, TableNo: 4, Status: "locked"}
	if err := db.Create(&session).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.TableOrderDetail{OrderID: order.ID, SessionID: session.ID, TableNo: 3}).Error; err != nil {
		t.Fatal(err)
	}
	assertRejectedUnchanged(t, db, merchant.ID, order.ID)
}
