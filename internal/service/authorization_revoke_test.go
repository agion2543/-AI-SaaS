package service

import (
	"errors"
	"sync"
	"testing"
	"time"

	"go-web-gin-health/internal/model"
)

func TestAuthorizationRevokeStatesIdempotencyAndIsolation(t *testing.T) {
	db := newSupportTicketTestDB(t)
	if err := db.AutoMigrate(&model.MerchantGroupBuyLink{}); err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1) // serialize SQLite writers; MySQL uses merchant row lock
	svc := NewMerchantService(nil, db)
	actor := AuditEvent{Actor: AuditActor{ID: 7, Type: "merchant_admin", IP: "127.0.0.1"}}
	past := time.Now().Add(-24 * time.Hour)
	future := time.Now().Add(24 * time.Hour)
	states := []struct {
		name string
		m    model.Merchant
	}{
		{"active", model.Merchant{Name: "active", Status: "active", SubscriptionStatus: "active", SubscriptionExpireAt: &future}},
		{"free", model.Merchant{Name: "free", Status: "active", SubscriptionStatus: "free"}},
		{"expired", model.Merchant{Name: "expired", Status: "active", SubscriptionStatus: "active", SubscriptionExpireAt: &past}},
		{"pending", model.Merchant{Name: "pending", Status: "pending", SubscriptionStatus: "inactive"}},
		{"paused", model.Merchant{Name: "paused", Status: "active", SubscriptionStatus: "paused"}},
		{"suspended", model.Merchant{Name: "suspended", Status: "suspended", SubscriptionStatus: "active", SubscriptionExpireAt: &future}},
	}
	var first model.Merchant
	for i, st := range states {
		m := st.m
		if err := db.Create(&m).Error; err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = m
		}
		link := model.MerchantGroupBuyLink{MerchantID: m.ID, StoreID: 1, Channel: GroupBuyChannelDouyin, DestinationURL: "https://example.invalid/x", Code: "GB-" + st.name, Enabled: true, ReviewStatus: "approved"}
		if err := db.Create(&link).Error; err != nil {
			t.Fatal(err)
		}
		row, err := svc.RevokeAuthorization(m.ID, "douyin_group_buy", AuthorizationRevokeConfirmText, actor)
		if err != nil || row.SyncStatus != "stopped" || row.EnabledLinks != 0 || row.RevokedAt == nil {
			t.Fatalf("%s revoke: %+v %v", st.name, row, err)
		}
		// Repeat: idempotent, same RevokedAt, no second audit.
		again, err := svc.RevokeAuthorization(m.ID, "douyin_group_buy", AuthorizationRevokeConfirmText, actor)
		if err != nil || again.RevokedAt == nil || !again.RevokedAt.Equal(*row.RevokedAt) {
			t.Fatalf("%s repeat not idempotent: %+v %v", st.name, again, err)
		}
		var audits int64
		db.Model(&model.AuditLog{}).Where("merchant_id = ? AND action = ?", m.ID, "merchant_authorization_revoked").Count(&audits)
		if audits != 1 {
			t.Fatalf("%s audits=%d want 1", st.name, audits)
		}
	}
	// Staff / unknown actor / zero merchant rejected at service layer too.
	staff := AuditEvent{Actor: AuditActor{ID: 8, Type: "merchant_staff"}}
	if _, err := svc.RevokeAuthorization(first.ID, "meituan_group_buy", AuthorizationRevokeConfirmText, staff); !errors.Is(err, ErrAuthorizationForbidden) {
		t.Fatalf("staff must be forbidden, got %v", err)
	}
	if _, err := svc.RevokeAuthorization(0, "meituan_group_buy", AuthorizationRevokeConfirmText, actor); !errors.Is(err, ErrAuthorizationForbidden) {
		t.Fatalf("zero merchant must be forbidden, got %v", err)
	}
	if _, err := svc.ListAuthorizations(999999); !errors.Is(err, ErrAuthorizationInvalid) {
		t.Fatalf("missing merchant list must be invalid, got %v", err)
	}
	// Re-enable after revoke = new authorization; revoking again writes new audit.
	if err := db.Model(&model.MerchantGroupBuyLink{}).Where("merchant_id = ?", first.ID).Update("enabled", true).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RevokeAuthorization(first.ID, "douyin_group_buy", AuthorizationRevokeConfirmText, actor); err != nil {
		t.Fatal(err)
	}
	var audits int64
	db.Model(&model.AuditLog{}).Where("merchant_id = ? AND action = ?", first.ID, "merchant_authorization_revoked").Count(&audits)
	if audits != 2 {
		t.Fatalf("re-enable then revoke audits=%d want 2", audits)
	}
	// Marketing channel repeat is a no-op too.
	for i := 0; i < 2; i++ {
		if _, err := svc.RevokeAuthorization(first.ID, "marketing_messages", AuthorizationRevokeConfirmText, actor); err != nil {
			t.Fatal(err)
		}
	}
	db.Model(&model.AuditLog{}).Where("merchant_id = ? AND action = ? AND detail LIKE ?", first.ID, "merchant_authorization_revoked", "%marketing_messages%").Count(&audits)
	if audits != 1 {
		t.Fatalf("marketing audits=%d want 1", audits)
	}
}

func TestAuthorizationRevokeConcurrentOnlyOnce(t *testing.T) {
	db := newSupportTicketTestDB(t)
	if err := db.AutoMigrate(&model.MerchantGroupBuyLink{}); err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	merchant := createSupportTicketTestMerchant(t, db, "并发商家")
	db.Create(&model.MerchantGroupBuyLink{MerchantID: merchant.ID, StoreID: 1, Channel: GroupBuyChannelMeituan, DestinationURL: "https://example.invalid/y", Code: "GB-C", Enabled: true, ReviewStatus: "approved"})
	svc := NewMerchantService(nil, db)
	actor := AuditEvent{Actor: AuditActor{ID: 7, Type: "merchant_admin"}}
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = svc.RevokeAuthorization(merchant.ID, "meituan_group_buy", AuthorizationRevokeConfirmText, actor)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("concurrent %d: %v", i, err)
		}
	}
	var audits int64
	db.Model(&model.AuditLog{}).Where("merchant_id = ? AND action = ?", merchant.ID, "merchant_authorization_revoked").Count(&audits)
	if audits != 1 {
		t.Fatalf("concurrent audits=%d want 1", audits)
	}
}
