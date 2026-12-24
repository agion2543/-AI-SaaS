package service

// Real Go + MySQL 8 evidence for dine-in confirm-payment-and-complete:
// 4-way concurrency, repeat after success, and partial-success retry.
// Reuses isolated-MySQL harness; skips without AI_IDEMPOTENCY_MYSQL_IT_DSN.

import (
	"errors"
	"sync"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"go-web-gin-health/internal/model"
)

func TestMySQLConfirmCompleteConcurrentAndPartialRetry(t *testing.T) {
	control, baseConfig := openAIIdempotencyMySQLIT(t)
	rawDB, _ := createAIIdempotencyITDatabase(t, control, baseConfig)
	var version string
	if err := rawDB.QueryRow(`SELECT VERSION()`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	t.Logf("MySQL version=%s", version)
	cfg := baseConfig.Clone()
	if err := rawDB.QueryRow(`SELECT DATABASE()`).Scan(&cfg.DBName); err != nil {
		t.Fatal(err)
	}
	gdb, err := gorm.Open(mysql.Open(cfg.FormatDSN()), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := gdb.DB()
	sqlDB.SetMaxOpenConns(20)
	t.Cleanup(func() { _ = sqlDB.Close() })

	merchant := model.Merchant{Name: "mysql堂食商户", Status: "active", SubscriptionStatus: "active"}
	if err := gdb.Create(&merchant).Error; err != nil {
		t.Fatal(err)
	}
	store := model.Store{MerchantID: merchant.ID, Name: "堂食店", Status: "active", IsOpen: true}
	if err := gdb.Create(&store).Error; err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{3, 4} {
		if err := gdb.Create(&model.StoreTable{StoreID: store.ID, TableNo: n, TableCode: "cc-mysql-table-" + itoa(uint(n))}).Error; err != nil {
			t.Fatal(err)
		}
	}
	seed := func(no string, tableNo int) model.Order {
		order := model.Order{OrderNo: no, OrderType: "store_order", MerchantID: &merchant.ID, StoreID: &store.ID,
			Status: "payment_confirming", Channel: "table", Amount: 3500, TotalAmount: 3500, Items: "[]"}
		if err := gdb.Create(&order).Error; err != nil {
			t.Fatal(err)
		}
		session := model.TableSession{StoreID: store.ID, TableNo: tableNo, Status: "checkout_locked", CheckoutOrderID: &order.ID}
		if err := gdb.Create(&session).Error; err != nil {
			t.Fatal(err)
		}
		if err := gdb.Create(&model.TableOrderDetail{OrderID: order.ID, SessionID: session.ID, TableNo: tableNo}).Error; err != nil {
			t.Fatal(err)
		}
		return order
	}
	records := func(orderID uint) int64 {
		var n int64
		gdb.Model(&model.PaymentRecord{}).Where("order_id = ?", orderID).Count(&n)
		return n
	}
	svc := NewOrderService(gdb)

	// 4-way concurrency: exactly one success, one PaymentRecord.
	order := seed("CC-MYSQL-CONC", 3)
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
	ok := 0
	for _, e := range errs {
		if e == nil {
			ok++
		}
	}
	got := reloadOrder(t, gdb, order.ID)
	if ok != 1 || got.Status != "completed" || got.PaidAt == nil || records(order.ID) != 1 {
		t.Fatalf("concurrent ok=%d status=%s paid=%v records=%d errs=%v", ok, got.Status, got.PaidAt, records(order.ID), errs)
	}
	// Repeat after success: rejected, still one record.
	if err := svc.ConfirmPaymentAndCompleteMerchantOrder(merchant.ID, order.ID); err == nil {
		t.Fatal("repeat after success accepted")
	}
	if records(order.ID) != 1 {
		t.Fatalf("records after repeat=%d", records(order.ID))
	}

	// Partial success: completion blocked by trigger after payment commits.
	partial := seed("CC-MYSQL-PARTIAL", 4)
	if err := gdb.Exec("CREATE TRIGGER cc_mysql_block_complete BEFORE UPDATE ON orders FOR EACH ROW BEGIN IF NEW.status='completed' AND OLD.id=" + itoa(partial.ID) + " THEN SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='blocked'; END IF; END").Error; err != nil {
		t.Fatal(err)
	}
	err = svc.ConfirmPaymentAndCompleteMerchantOrder(merchant.ID, partial.ID)
	if !errors.Is(err, ErrConfirmCompletePartial) {
		t.Fatalf("partial err=%v", err)
	}
	got = reloadOrder(t, gdb, partial.ID)
	if got.PaidAt == nil || got.Status == "completed" || records(partial.ID) != 1 {
		t.Fatalf("partial state status=%s paid=%v records=%d", got.Status, got.PaidAt, records(partial.ID))
	}
	// Retry while still blocked: partial semantics, no second record.
	err = svc.ConfirmPaymentAndCompleteMerchantOrder(merchant.ID, partial.ID)
	if !errors.Is(err, ErrConfirmCompletePartial) || records(partial.ID) != 1 {
		t.Fatalf("partial retry err=%v records=%d", err, records(partial.ID))
	}
	// Unblock and retry: completes without re-confirming payment.
	if err := gdb.Exec("DROP TRIGGER cc_mysql_block_complete").Error; err != nil {
		t.Fatal(err)
	}
	if err := svc.ConfirmPaymentAndCompleteMerchantOrder(merchant.ID, partial.ID); err != nil {
		t.Fatalf("resume after unblock: %v", err)
	}
	got = reloadOrder(t, gdb, partial.ID)
	if got.Status != "completed" || got.PaidAt == nil || records(partial.ID) != 1 {
		t.Fatalf("resumed status=%s paid=%v records=%d", got.Status, got.PaidAt, records(partial.ID))
	}
}

func itoa(v uint) string {
	if v == 0 {
		return "0"
	}
	b := []byte{}
	for v > 0 {
		b = append([]byte{byte('0' + v%10)}, b...)
		v /= 10
	}
	return string(b)
}
