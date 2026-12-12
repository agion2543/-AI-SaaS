package router

import (
	"bytes"
	"net/http"
	"net/http/httptest"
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

// Batch 1-1 B: pending merchants may fix name/phone/email via
// PUT /merchant/info (legacy + v1) and resubmit; suspended and staff
// stay rejected; active basic-free keeps working; extra fields in the
// payload must not be written.
func TestMerchantInfoUpdatePendingSuspendedStaffActive(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&model.Merchant{}, &model.User{}, &model.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	pending := model.Merchant{Name: "待审核商家", ContactPhone: "13900001001", Status: "pending", ReviewReason: "资料不完整", ReviewedAt: &now, ReviewedBy: 7}
	suspended := model.Merchant{Name: "已禁用商家", ContactPhone: "13900001002", Status: "suspended"}
	activeFree := model.Merchant{Name: "基础版商家", ContactPhone: "13900001003", Status: "active", SubscriptionStatus: model.MerchantSubscriptionStatusFree, SubscriptionPlan: model.MerchantBasicFreePlanName}
	past := now.Add(-time.Hour)
	expired := model.Merchant{Name: "已到期商家", ContactPhone: "13900001004", Status: "active", SubscriptionStatus: "active", SubscriptionExpireAt: &past}
	for _, m := range []*model.Merchant{&pending, &suspended, &activeFree, &expired} {
		if err := db.Create(m).Error; err != nil {
			t.Fatal(err)
		}
	}
	hash, _ := utils.HashPassword("owner-password")
	mkUser := func(phone string, merchantID uint, role string) model.User {
		u := model.User{UUID: uuid.NewString(), Email: phone + "@example.invalid", Phone: phone, PasswordHash: hash, MerchantID: &merchantID, Role: role, Status: "active"}
		if err := db.Create(&u).Error; err != nil {
			t.Fatal(err)
		}
		return u
	}
	cfg := &config.Config{AppEnv: "development", JWTSecret: "test-only-secret", FrontendURL: "http://localhost:5173", RateLimitPerMinute: 1000}
	engine := gin.New()
	Register(engine, db, cfg)
	token := func(u model.User) string {
		tok, err := utils.GenerateUserToken(cfg.JWTSecret, u, 1)
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	request := func(tok, method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+tok)
		res := httptest.NewRecorder()
		engine.ServeHTTP(res, req)
		return res
	}
	reload := func(id uint) model.Merchant {
		var m model.Merchant
		if err := db.First(&m, id).Error; err != nil {
			t.Fatal(err)
		}
		return m
	}

	pendingOwner := token(mkUser("13800139001", pending.ID, "merchant_admin"))
	// Legacy route, with extra fields that must be ignored, not written.
	res := request(pendingOwner, http.MethodPut, "/api/merchant/info",
		`{"name":"待审核商家改名","contact_phone":"13900001111","contact_email":"New@Example.com","status":"active","subscription_status":"active","review_reason":""}`)
	if res.Code != http.StatusOK {
		t.Fatalf("pending legacy PUT info status=%d body=%s", res.Code, res.Body.String())
	}
	got := reload(pending.ID)
	if got.Name != "待审核商家改名" || got.ContactPhone != "13900001111" || got.ContactEmail != "new@example.com" {
		t.Fatalf("pending update not saved: %+v", got)
	}
	if got.Status != "pending" || got.SubscriptionStatus == "active" || got.ReviewReason != "资料不完整" {
		t.Fatalf("extra fields leaked into merchant row: %+v", got)
	}
	// v1 route also works, then resubmit clears the rejection.
	res = request(pendingOwner, http.MethodPut, "/api/v1/merchant/info",
		`{"name":"待审核商家改名","contact_phone":"13900001111","contact_email":"new@example.com"}`)
	if res.Code != http.StatusOK {
		t.Fatalf("pending v1 PUT info status=%d body=%s", res.Code, res.Body.String())
	}
	res = request(pendingOwner, http.MethodPut, "/api/v1/merchant/onboarding/resubmit", "")
	if res.Code != http.StatusOK {
		t.Fatalf("pending resubmit status=%d body=%s", res.Code, res.Body.String())
	}
	if got = reload(pending.ID); got.Status != "pending" || got.ReviewReason != "" || got.ReviewedAt != nil {
		t.Fatalf("resubmit did not clear rejection: %+v", got)
	}

	suspendedOwner := token(mkUser("13800139002", suspended.ID, "merchant_admin"))
	for _, path := range []string{"/api/merchant/info", "/api/v1/merchant/info"} {
		if res := request(suspendedOwner, http.MethodPut, path, `{"name":"禁用改名","contact_phone":"13900001222"}`); res.Code == http.StatusOK {
			t.Fatalf("suspended PUT %s unexpectedly succeeded body=%s", path, res.Body.String())
		}
	}
	if got = reload(suspended.ID); got.Name != "已禁用商家" {
		t.Fatalf("suspended merchant mutated: %+v", got)
	}

	expiredOwner := token(mkUser("13800139004", expired.ID, "merchant_admin"))
	if res := request(expiredOwner, http.MethodPut, "/api/v1/merchant/info", `{"name":"到期改名","contact_phone":"13900001333"}`); res.Code == http.StatusOK {
		t.Fatalf("expired active PUT info must keep old read-only behaviour body=%s", res.Body.String())
	}

	activeOwner := token(mkUser("13800139003", activeFree.ID, "merchant_admin"))
	for _, path := range []string{"/api/merchant/info", "/api/v1/merchant/info"} {
		if res := request(activeOwner, http.MethodPut, path, `{"name":"基础版商家改名","contact_phone":"13900001444","contact_email":"free@example.com"}`); res.Code != http.StatusOK {
			t.Fatalf("active basic-free PUT %s status=%d body=%s", path, res.Code, res.Body.String())
		}
	}

	// Staff: 403 on both routes, whatever the merchant status.
	for _, tc := range []struct {
		phone      string
		merchantID uint
	}{
		{"13800139005", activeFree.ID},
		{"13800139006", pending.ID},
	} {
		staff := token(mkUser(tc.phone, tc.merchantID, "merchant_staff"))
		for _, path := range []string{"/api/merchant/info", "/api/v1/merchant/info"} {
			if res := request(staff, http.MethodPut, path, `{"name":"店员改名","contact_phone":"13900001555"}`); res.Code != http.StatusForbidden {
				t.Fatalf("staff PUT %s status=%d want 403 body=%s", path, res.Code, res.Body.String())
			}
		}
	}
}
