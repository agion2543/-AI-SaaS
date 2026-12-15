package router

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go-web-gin-health/internal/config"
	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/utils"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestMerchantAuthorizationRevokeAuthMatrix(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&model.Merchant{}, &model.User{}, &model.Store{}, &model.StoreTable{}, &model.StoreTableConfig{}, &model.TableSession{}, &model.TableCartItem{}, &model.Order{}, &model.OrderItem{}, &model.ReferralCoupon{}, &model.MerchantGroupBuyLink{}, &model.GroupBuyManualRedemption{}, &model.AuditLog{}, &model.CustomerProfile{}, &model.MerchantPaymentConfig{}, &model.MerchantSettlement{}, &model.RefundRecord{}); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(24 * time.Hour)
	past := time.Now().Add(-24 * time.Hour)
	cfg := &config.Config{AppEnv: "development", JWTSecret: "test-only-secret", FrontendURL: "http://localhost:5173", RateLimitPerMinute: 1000}
	engine := gin.New()
	Register(engine, db, cfg)
	req := func(token, method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		res := httptest.NewRecorder()
		engine.ServeHTTP(res, r)
		return res
	}
	mk := func(name, status, sub string, exp *time.Time) (model.Merchant, string) {
		m := model.Merchant{Name: name, ContactPhone: "13900000001", Status: status, SubscriptionStatus: sub, SubscriptionExpireAt: exp}
		if err := db.Create(&m).Error; err != nil {
			t.Fatal(err)
		}
		hash, _ := utils.HashPassword("owner-password")
		u := model.User{UUID: uuid.NewString(), Email: name + "@example.invalid", Phone: "138" + strconv.Itoa(int(m.ID)+10000000), PasswordHash: hash, MerchantID: &m.ID, Role: "merchant_admin", Status: "active"}
		if err := db.Create(&u).Error; err != nil {
			t.Fatal(err)
		}
		db.Create(&model.MerchantGroupBuyLink{MerchantID: m.ID, StoreID: 1, Channel: "douyin", DestinationURL: "https://example.invalid/x", Code: "GB-" + name, Enabled: true, ReviewStatus: "approved"})
		token, _ := utils.GenerateUserToken(cfg.JWTSecret, u, 1)
		return m, token
	}
	states := []struct {
		name, status, sub string
		exp               *time.Time
	}{
		{"active", "active", "active", &future}, {"free", "active", "free", nil},
		{"expired", "active", "active", &past}, {"pending", "pending", "inactive", nil},
		{"paused", "active", "paused", &future}, {"suspended", "suspended", "active", &future},
	}
	var firstM model.Merchant
	var firstToken string
	for i, st := range states {
		m, token := mk(st.name, st.status, st.sub, st.exp)
		if i == 0 {
			firstM, firstToken = m, token
		}
		body := `{"channel":"douyin_group_buy","confirm_text":"撤销授权","merchant_id":999999}`
		if res := req(token, http.MethodPost, "/api/v1/merchant/authorizations/revoke", body); res.Code != http.StatusOK {
			t.Fatalf("%s revoke status=%d body=%s", st.name, res.Code, res.Body.String())
		}
		// repeat via legacy prefix: idempotent
		if res := req(token, http.MethodPost, "/api/merchant/authorizations/revoke", body); res.Code != http.StatusOK {
			t.Fatalf("%s legacy repeat status=%d body=%s", st.name, res.Code, res.Body.String())
		}
		var audits int64
		db.Model(&model.AuditLog{}).Where("merchant_id = ? AND action = ?", m.ID, "merchant_authorization_revoked").Count(&audits)
		if audits != 1 {
			t.Fatalf("%s audits=%d want 1 (injected merchant_id must be ignored)", st.name, audits)
		}
	}
	// unauthenticated
	if res := req("", http.MethodPost, "/api/v1/merchant/authorizations/revoke", `{"channel":"douyin_group_buy","confirm_text":"撤销授权"}`); res.Code != http.StatusUnauthorized {
		t.Fatalf("unauth status=%d", res.Code)
	}
	// staff: 403 both prefixes, GET and POST, no audit
	hash, _ := utils.HashPassword("staff-password")
	staff := model.User{UUID: uuid.NewString(), Email: "staff@example.invalid", Phone: "13899999999", PasswordHash: hash, MerchantID: &firstM.ID, Role: "merchant_staff", Status: "active"}
	db.Create(&staff)
	staffToken, _ := utils.GenerateUserToken(cfg.JWTSecret, staff, 1)
	for _, path := range []string{"/api/v1/merchant/authorizations", "/api/merchant/authorizations"} {
		if res := req(staffToken, http.MethodGet, path, ""); res.Code != http.StatusForbidden {
			t.Fatalf("staff GET %s status=%d", path, res.Code)
		}
		if res := req(staffToken, http.MethodPost, path+"/revoke", `{"channel":"meituan_group_buy","confirm_text":"撤销授权"}`); res.Code != http.StatusForbidden {
			t.Fatalf("staff POST %s status=%d", path, res.Code)
		}
	}
	_ = firstToken
	var audits int64
	db.Model(&model.AuditLog{}).Where("actor_id = ?", staff.ID).Count(&audits)
	if audits != 0 {
		t.Fatalf("staff audits=%d want 0", audits)
	}
}
