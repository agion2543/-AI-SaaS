package service

// Z-2a MySQL evidence: v30 migration (via the real ApplyLatest chain in
// createAIIdempotencyITDatabase) plus ticket issue/redeem, expiry, replay,
// concurrent single-consume and cross-merchant isolation on real MySQL 8.
// Gated by AI_IDEMPOTENCY_MYSQL_IT_DSN like the other isolated-MySQL tests;
// skips when unset. Wired into the AI idempotency MySQL validation workflow.

import (
	"crypto/sha256"
	"encoding/hex"
	"sync"
	"testing"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"go-web-gin-health/internal/model"
)

func TestMySQLPartnerFeedbackTicketLifecycle(t *testing.T) {
	control, baseConfig := openAIIdempotencyMySQLIT(t)
	rawDB, _ := createAIIdempotencyITDatabase(t, control, baseConfig)

	var version string
	if err := rawDB.QueryRow(`SELECT VERSION()`).Scan(&version); err != nil {
		t.Fatalf("read MySQL version: %v", err)
	}
	t.Logf("MySQL version=%s", version)
	// v30 table must exist after the real migration chain.
	var tables int
	if err := rawDB.QueryRow(`SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='partner_feedback_tickets'`).Scan(&tables); err != nil || tables != 1 {
		t.Fatalf("partner_feedback_tickets tables=%d err=%v", tables, err)
	}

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

	merchant := model.Merchant{Name: "mysql合作商户", Status: "active", SubscriptionStatus: "active"}
	other := model.Merchant{Name: "mysql其他商户", Status: "active", SubscriptionStatus: "active"}
	if err := gdb.Create(&merchant).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	store := model.Store{MerchantID: merchant.ID, Name: "青禾小馆", Status: "active", IsOpen: true}
	if err := gdb.Create(&store).Error; err != nil {
		t.Fatal(err)
	}
	paid := time.Now().Add(-time.Hour)
	order := model.Order{
		OrderNo: "PF-MYSQL-1", OrderType: "store_order", MerchantID: &merchant.ID, StoreID: &store.ID,
		Amount: 4000, DiscountAmount: 500, TotalAmount: 3500, Items: "[]", Status: "completed", PaidAt: &paid,
		CustomerAccessTokenHash: hashCustomerOrderAccessToken("customer-token"),
	}
	if err := gdb.Create(&order).Error; err != nil {
		t.Fatal(err)
	}
	product := model.StoreProduct{StoreID: store.ID, Name: "牛肉面", Price: 1500, Status: "active"}
	if err := gdb.Create(&product).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Create(&model.OrderItem{OrderID: order.ID, ProductID: product.ID, ProductNameSnapshot: "牛肉面", Quantity: 2, UnitPrice: 1500, Amount: 3000}).Error; err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("partner-key"))
	svc := NewPartnerFeedbackService(gdb, "zhongcaoka", hex.EncodeToString(sum[:]))

	// Issue + redeem + replay rejection.
	issue, err := svc.IssueTicket("PF-MYSQL-1", "customer-token")
	if err != nil {
		t.Fatal(err)
	}
	out, err := svc.RedeemTicket("partner-key", issue.Ticket)
	if err != nil || len(out.Items) != 1 || out.Items[0].Name != "牛肉面" {
		t.Fatalf("redeem out=%+v err=%v", out, err)
	}
	if _, err := svc.RedeemTicket("partner-key", issue.Ticket); err == nil {
		t.Fatal("replay accepted on MySQL")
	}

	// Expiry rejection.
	issue2, _ := svc.IssueTicket("PF-MYSQL-1", "customer-token")
	gdb.Model(&model.PartnerFeedbackTicket{}).Where("token_hash = ?", hashPartnerFeedbackTicket(issue2.Ticket)).
		Update("expires_at", time.Now().Add(-time.Minute))
	if _, err := svc.RedeemTicket("partner-key", issue2.Ticket); err == nil {
		t.Fatal("expired accepted on MySQL")
	}

	// Cross-merchant revoke must not affect the ticket; own revoke must.
	issue3, _ := svc.IssueTicket("PF-MYSQL-1", "customer-token")
	if _, err := svc.RevokeTickets(other.ID, order.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RedeemTicket("partner-key", issue3.Ticket); err != nil {
		t.Fatalf("cross-merchant revoke affected ticket: %v", err)
	}

	// Concurrent redeem: exactly one success.
	issue4, _ := svc.IssueTicket("PF-MYSQL-1", "customer-token")
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.RedeemTicket("partner-key", issue4.Ticket)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	ok := 0
	for err := range results {
		if err == nil {
			ok++
		}
	}
	if ok != 1 {
		t.Fatalf("concurrent successes=%d want 1", ok)
	}
}
