package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"go-web-gin-health/internal/model"
)

func newPartnerFeedbackTest(t *testing.T) (*PartnerFeedbackService, *gorm.DB, string) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s?mode=memory&cache=shared", uuid.NewString())), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Merchant{}, &model.Store{}, &model.Order{}, &model.OrderItem{}, &model.PartnerFeedbackTicket{}); err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	merchant := model.Merchant{Name: "测试商家", ContactPhone: "13900000001", Status: "active"}
	db.Create(&merchant)
	store := model.Store{MerchantID: merchant.ID, Name: "青禾小馆", Status: "active", IsOpen: true}
	db.Create(&store)
	paid := time.Now().Add(-time.Hour)
	order := model.Order{
		OrderNo: "PF-ORDER-1", OrderType: "store_order", MerchantID: &merchant.ID, StoreID: &store.ID,
		CustomerPhone: "13800000002", Amount: 4000, DiscountAmount: 500, TotalAmount: 3500, Status: "completed", PaidAt: &paid,
		CustomerAccessTokenHash: hashCustomerOrderAccessToken("customer-token"),
		TransactionNo:           "TXN-SECRET",
	}
	db.Create(&order)
	db.Create(&model.OrderItem{OrderID: order.ID, ProductID: 1, ProductNameSnapshot: "牛肉面", Quantity: 2, UnitPrice: 1500, Amount: 3000})
	db.Create(&model.OrderItem{OrderID: order.ID, ProductID: 2, ProductNameSnapshot: "凉拌黄瓜", Quantity: 1, UnitPrice: 500, Amount: 500})
	sum := sha256.Sum256([]byte("partner-key"))
	svc := NewPartnerFeedbackService(db, "zhongcaoka", hex.EncodeToString(sum[:]))
	return svc, db, "customer-token"
}

func TestPartnerFeedbackIssueAndRedeemWhitelist(t *testing.T) {
	svc, db, token := newPartnerFeedbackTest(t)
	issue, err := svc.IssueTicket("PF-ORDER-1", token)
	if err != nil {
		t.Fatal(err)
	}
	if time.Until(issue.ExpiresAt) > PartnerFeedbackTicketTTL || time.Until(issue.ExpiresAt) <= 0 {
		t.Fatalf("ttl %v", issue.ExpiresAt)
	}
	var row model.PartnerFeedbackTicket
	db.First(&row)
	if row.TokenHash == issue.Ticket || row.Scope != PartnerFeedbackScope {
		t.Fatal("plaintext stored or scope wrong")
	}
	if _, err := svc.RedeemTicket("wrong-key", issue.Ticket); err == nil {
		t.Fatal("wrong api key accepted")
	}
	out, err := svc.RedeemTicket("partner-key", issue.Ticket)
	if err != nil {
		t.Fatal(err)
	}
	if out.StoreName != "青禾小馆" || out.Status != "completed" || out.OrderedAt.IsZero() || len(out.Items) != 2 ||
		out.Items[0].Name != "牛肉面" || out.Items[0].Quantity != 2 || out.Items[0].UnitPriceCents != 1500 || out.Items[0].SubtotalCents != 3000 ||
		out.Items[1].UnitPriceCents != 500 || out.Items[1].SubtotalCents != 500 ||
		out.AmountCents != 4000 || out.DiscountAmountCents != 500 || out.TotalAmountCents != 3500 || out.PaidAmountCents != 3500 ||
		out.Diners != nil || out.DinersAvailable || !out.FeedbackEligible {
		t.Fatalf("out %+v", out)
	}
	raw, _ := json.Marshal(out)
	for _, banned := range []string{"13800000002", "TXN-SECRET", "customer-token", "merchant_id", "store_id", "order_id", "product_id", "phone", "customer", "transaction"} {
		if strings.Contains(string(raw), banned) {
			t.Fatalf("whitelist leak %s in %s", banned, raw)
		}
	}
	if _, err := svc.RedeemTicket("partner-key", issue.Ticket); err == nil {
		t.Fatal("replay accepted")
	}
}

func TestPartnerFeedbackEligibilityAndRevokeExpiry(t *testing.T) {
	svc, db, token := newPartnerFeedbackTest(t)
	if _, err := svc.IssueTicket("PF-ORDER-1", "bad"); err == nil {
		t.Fatal("bad customer token accepted")
	}
	db.Model(&model.Order{}).Where("order_no = ?", "PF-ORDER-1").Update("status", "preparing")
	if _, err := svc.IssueTicket("PF-ORDER-1", token); err == nil {
		t.Fatal("non-completed accepted")
	}
	db.Model(&model.Order{}).Where("order_no = ?", "PF-ORDER-1").Updates(map[string]any{"status": "completed", "paid_at": nil})
	if _, err := svc.IssueTicket("PF-ORDER-1", token); err == nil {
		t.Fatal("unpaid accepted")
	}
	now := time.Now()
	db.Model(&model.Order{}).Where("order_no = ?", "PF-ORDER-1").Update("paid_at", &now)

	issue, _ := svc.IssueTicket("PF-ORDER-1", token)
	var row model.PartnerFeedbackTicket
	db.First(&row)
	if _, err := svc.RevokeTickets(row.MerchantID+99, row.OrderID); err != nil {
		t.Fatal(err)
	}
	// Cross-merchant revoke must not affect the ticket.
	if _, err := svc.RedeemTicket("partner-key", issue.Ticket); err != nil {
		t.Fatalf("cross-merchant revoke affected ticket: %v", err)
	}
	issue2, _ := svc.IssueTicket("PF-ORDER-1", token)
	db.Model(&model.PartnerFeedbackTicket{}).Where("token_hash = ?", hashPartnerFeedbackTicket(issue2.Ticket)).
		Update("expires_at", time.Now().Add(-time.Minute))
	if _, err := svc.RedeemTicket("partner-key", issue2.Ticket); err == nil {
		t.Fatal("expired accepted")
	}
	issue3, _ := svc.IssueTicket("PF-ORDER-1", token)
	var row3 model.PartnerFeedbackTicket
	db.Where("token_hash = ?", hashPartnerFeedbackTicket(issue3.Ticket)).First(&row3)
	if n, err := svc.RevokeTickets(row3.MerchantID, row3.OrderID); err != nil || n < 1 {
		t.Fatalf("revoke n=%d err=%v", n, err)
	}
	if _, err := svc.RedeemTicket("partner-key", issue3.Ticket); err == nil {
		t.Fatal("revoked accepted")
	}
}

func TestPartnerFeedbackConcurrentRedeemOnce(t *testing.T) {
	svc, _, token := newPartnerFeedbackTest(t)
	issue, err := svc.IssueTicket("PF-ORDER-1", token)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.RedeemTicket("partner-key", issue.Ticket)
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

func TestPartnerFeedbackDisabledWithoutAPIKey(t *testing.T) {
	svc, db, token := newPartnerFeedbackTest(t)
	issue, _ := svc.IssueTicket("PF-ORDER-1", token)
	disabled := NewPartnerFeedbackService(db, "zhongcaoka", "")
	if _, err := disabled.RedeemTicket("partner-key", issue.Ticket); err != ErrPartnerFeedbackDisabled {
		t.Fatalf("err=%v", err)
	}
}
