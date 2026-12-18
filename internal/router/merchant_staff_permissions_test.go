package router

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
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

func TestMerchantStaffLeastPrivilegeAndLifecycle(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(
		&model.Merchant{}, &model.User{}, &model.Store{}, &model.StoreTable{}, &model.StoreTableConfig{}, &model.TableSession{}, &model.TableCartItem{}, &model.Order{},
		&model.OrderItem{}, &model.ReferralCoupon{}, &model.MerchantGroupBuyLink{},
		&model.GroupBuyManualRedemption{}, &model.AuditLog{}, &model.CustomerProfile{},
		&model.MerchantPaymentConfig{}, &model.MerchantSettlement{}, &model.RefundRecord{},
		&model.PaymentRecord{}, &model.OrderPaymentMarkEvent{},
	); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(24 * time.Hour)
	merchant := model.Merchant{Name: "合成店员权限商家", ContactPhone: "13900009999", Status: "active", SubscriptionPlan: "month", SubscriptionStatus: "active", SubscriptionExpireAt: &future, SubscriptionNote: "synthetic-owner-note", SubscriptionPauseReason: "synthetic-pause-reason"}
	if err := db.Create(&merchant).Error; err != nil {
		t.Fatal(err)
	}
	other := model.Merchant{Name: "合成其他商家", Status: "active", SubscriptionStatus: "active", SubscriptionExpireAt: &future}
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	ownerHash, _ := utils.HashPassword("owner-password")
	owner := model.User{UUID: uuid.NewString(), Email: "owner@example.invalid", Phone: "13800138001", PasswordHash: ownerHash, MerchantID: &merchant.ID, Role: "merchant_admin", Status: "active", DisplayName: "老板"}
	if err := db.Create(&owner).Error; err != nil {
		t.Fatal(err)
	}
	store := model.Store{MerchantID: merchant.ID, Name: "合成门店", Status: "active", IsOpen: true}
	if err := db.Create(&store).Error; err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{AppEnv: "development", JWTSecret: "test-only-secret", FrontendURL: "http://localhost:5173", RateLimitPerMinute: 1000}
	engine := gin.New()
	Register(engine, db, cfg)
	ownerToken, _ := utils.GenerateUserToken(cfg.JWTSecret, owner, 1)
	request := func(token, method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res := httptest.NewRecorder()
		engine.ServeHTTP(res, req)
		return res
	}

	create := request(ownerToken, http.MethodPost, "/api/v1/merchant/staff", `{"display_name":"店员甲","phone":"13800138002","password":"staff-password"}`)
	if create.Code != http.StatusOK {
		t.Fatalf("owner create staff status=%d body=%s", create.Code, create.Body.String())
	}
	var staff model.User
	if err := db.Where("phone = ?", "13800138002").First(&staff).Error; err != nil {
		t.Fatal(err)
	}
	if staff.Role != "merchant_staff" || staff.MerchantID == nil || *staff.MerchantID != merchant.ID {
		t.Fatalf("staff tenant/role wrong: %+v", staff)
	}
	if list := request(ownerToken, http.MethodGet, "/api/v1/merchant/staff", ""); list.Code != http.StatusOK || strings.Contains(list.Body.String(), "13800138002") {
		t.Fatalf("owner list must mask phone status=%d body=%s", list.Code, list.Body.String())
	}

	login := request("", http.MethodPost, "/api/v1/merchant/login", `{"phone":"13800138002","password":"staff-password"}`)
	if login.Code != http.StatusOK {
		t.Fatalf("staff password login status=%d body=%s", login.Code, login.Body.String())
	}
	var loginPayload struct {
		Data struct {
			Token string `json:"token"`
			User  struct {
				Role string `json:"role"`
			} `json:"user"`
		} `json:"data"`
	}
	if err := json.Unmarshal(login.Body.Bytes(), &loginPayload); err != nil || loginPayload.Data.Token == "" || loginPayload.Data.User.Role != "merchant_staff" {
		t.Fatalf("staff login payload err=%v body=%s", err, login.Body.String())
	}
	for _, field := range []string{`"subscription_status":"active"`, `"subscription_plan":"month"`, `"subscription_expire_at":`} {
		if !strings.Contains(login.Body.String(), field) {
			t.Fatalf("staff login must expose read-only subscription field %s body=%s", field, login.Body.String())
		}
	}
	for _, field := range []string{"contact_phone", "13900009999", "subscription_note", "synthetic-owner-note", "subscription_pause_reason", "synthetic-pause-reason", "subscription_plan_id", "merchant_plan", "price_cents"} {
		if strings.Contains(login.Body.String(), field) {
			t.Fatalf("staff login must not expose owner billing/contact field %s body=%s", field, login.Body.String())
		}
	}
	staffToken := loginPayload.Data.Token
	if codeLogin := request("", http.MethodPost, "/api/v1/merchant/login", `{"phone":"13800138002","code":"123456"}`); codeLogin.Code == http.StatusOK {
		t.Fatalf("staff code login must fail body=%s", codeLogin.Body.String())
	}

	info := request(staffToken, http.MethodGet, "/api/v1/merchant/info", "")
	if info.Code != http.StatusOK {
		t.Fatalf("staff info status=%d body=%s", info.Code, info.Body.String())
	}
	for _, field := range []string{`"subscription_status":"active"`, `"subscription_plan":"month"`, `"subscription_expire_at":`} {
		if !strings.Contains(info.Body.String(), field) {
			t.Fatalf("staff info must expose read-only subscription field %s body=%s", field, info.Body.String())
		}
	}
	for _, field := range []string{"contact_phone", "13900009999", "subscription_note", "synthetic-owner-note", "subscription_pause_reason", "synthetic-pause-reason", "subscription_plan_id", "merchant_plan", "price_cents"} {
		if strings.Contains(info.Body.String(), field) {
			t.Fatalf("staff info must not expose owner billing/contact field %s body=%s", field, info.Body.String())
		}
	}
	for _, path := range []string{
		"/api/v1/merchant/orders",
		"/api/v1/merchant/order-alerts/summary",
		"/api/v1/merchant/store-tables/" + strconv.FormatUint(uint64(store.ID), 10) + "/board",
		"/api/v1/merchant/coupons",
		"/api/v1/merchant/group-buy-manual-redemptions",
	} {
		if res := request(staffToken, http.MethodGet, path, ""); res.Code != http.StatusOK {
			t.Errorf("staff allowed %s status=%d body=%s", path, res.Code, res.Body.String())
		}
	}
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/v1/merchant/turnover", ""},
		{http.MethodGet, "/api/v1/merchant/customers", ""},
		{http.MethodGet, "/api/v1/merchant/ops-dashboard/daily", ""},
		{http.MethodGet, "/api/v1/merchant/check-subscription", ""},
		{http.MethodGet, "/api/v1/merchant/subscription", ""},
		{http.MethodPost, "/api/v1/merchant/subscription/orders", `{"plan_id":1,"payment_channel":"platform_qr"}`},
		{http.MethodPost, "/api/v1/merchant/subscription/orders/SYNTHETIC/paid", ""},
		{http.MethodPost, "/api/v1/merchant/subscription/cards/redeem", `{"code":"SYNTHETIC"}`},
		{http.MethodGet, "/api/v1/merchant/payment-config", ""},
		{http.MethodGet, "/api/v1/merchant/staff", ""},
		{http.MethodPost, "/api/v1/merchant/staff", `{"display_name":"越权","phone":"13800138003","password":"staff-password"}`},
		{http.MethodGet, "/api/v1/merchant/finance/reconciliation", ""},
		{http.MethodPost, "/api/v1/merchant/stores", `{"name":"越权门店"}`},
		{http.MethodPut, "/api/v1/merchant/info", `{"name":"越权改名"}`},
	} {
		if res := request(staffToken, tc.method, tc.path, tc.body); res.Code != http.StatusForbidden {
			t.Errorf("staff blocked %s %s status=%d want 403 body=%s", tc.method, tc.path, res.Code, res.Body.String())
		}
	}

	// Cross-tenant owner cannot disable this staff.
	otherOwner := model.User{UUID: uuid.NewString(), Email: "other@example.invalid", Phone: "13800138004", PasswordHash: ownerHash, MerchantID: &other.ID, Role: "merchant_admin", Status: "active"}
	if err := db.Create(&otherOwner).Error; err != nil {
		t.Fatal(err)
	}
	otherToken, _ := utils.GenerateUserToken(cfg.JWTSecret, otherOwner, 1)
	staffPath := "/api/v1/merchant/staff/" + strconv.FormatUint(uint64(staff.ID), 10)
	if res := request(otherToken, http.MethodPut, staffPath+"/status", `{"status":"disabled"}`); res.Code == http.StatusOK {
		t.Fatalf("cross-tenant staff disable succeeded body=%s", res.Body.String())
	}

	// Staff cannot act on another tenant's order even on allowed routes.
	otherOrder := model.Order{OrderNo: "SYNTHETIC-STAFF-XTENANT", OrderType: "store_order", MerchantID: &other.ID, TotalAmount: 1200, Status: "submitted", Items: "[]"}
	if err := db.Create(&otherOrder).Error; err != nil {
		t.Fatal(err)
	}
	otherOrderPath := "/api/v1/merchant/orders/" + strconv.FormatUint(uint64(otherOrder.ID), 10)
	for _, suffix := range []string{"/accept", "/confirm-payment", "/complete", "/close"} {
		if res := request(staffToken, http.MethodPut, otherOrderPath+suffix, ""); res.Code == http.StatusOK {
			t.Fatalf("staff cross-tenant order %s succeeded body=%s", suffix, res.Body.String())
		}
	}
	if res := request(staffToken, http.MethodPut, otherOrderPath+"/reject-payment-mark", `{"reason_code":"not_received"}`); res.Code == http.StatusOK {
		t.Fatalf("staff cross-tenant reject-payment-mark succeeded body=%s", res.Body.String())
	}

	// Staff may reject a payment mark on their own merchant's order
	// (same tier as confirm-payment), restoring the pre-mark status.
	markedOrder := model.Order{OrderNo: "SYNTHETIC-STAFF-REJECT-MARK", OrderType: "store_order", MerchantID: &merchant.ID, StoreID: &store.ID,
		TotalAmount: 1200, Status: "payment_confirming", PaymentChannel: "merchant_qr", Items: "[]",
		PaymentMarkPreviousStatus: "submitted", PaymentMarkCycle: 1}
	if err := db.Create(&markedOrder).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.OrderPaymentMarkEvent{
		OrderID: markedOrder.ID, MerchantID: merchant.ID, Cycle: 1, EventType: "marked",
		PreviousStatus: "submitted", StatusBefore: "submitted", StatusAfter: "payment_confirming",
		AmountCents: 1200, ActorRole: "customer", Result: "success",
	}).Error; err != nil {
		t.Fatal(err)
	}
	markedPath := "/api/v1/merchant/orders/" + strconv.FormatUint(uint64(markedOrder.ID), 10) + "/reject-payment-mark"
	if res := request(staffToken, http.MethodPut, markedPath, `{"reason_code":"not_received"}`); res.Code != http.StatusOK {
		t.Fatalf("staff reject-payment-mark status=%d body=%s", res.Code, res.Body.String())
	}
	var savedMarked model.Order
	if err := db.First(&savedMarked, markedOrder.ID).Error; err != nil {
		t.Fatal(err)
	}
	if savedMarked.Status != "submitted" || savedMarked.PaidAt != nil {
		t.Fatalf("staff reject did not restore order: status=%q paidAt=%v", savedMarked.Status, savedMarked.PaidAt)
	}
	var savedOther model.Order
	if err := db.First(&savedOther, otherOrder.ID).Error; err != nil {
		t.Fatal(err)
	}
	if savedOther.Status != "submitted" || savedOther.PaidAt != nil {
		t.Fatalf("staff cross-tenant actions mutated order: status=%q paidAt=%v", savedOther.Status, savedOther.PaidAt)
	}

	// Basic-free staff cannot use growth coupon routes.
	if err := db.Model(&model.Merchant{}).Where("id = ?", merchant.ID).Updates(map[string]interface{}{"subscription_status": "free", "subscription_expire_at": nil}).Error; err != nil {
		t.Fatal(err)
	}
	if res := request(staffToken, http.MethodGet, "/api/v1/merchant/coupons", ""); res.Code != http.StatusForbidden {
		t.Fatalf("basic-free staff coupon status=%d want 403 body=%s", res.Code, res.Body.String())
	}
	if res := request(staffToken, http.MethodGet, "/api/v1/merchant/orders", ""); res.Code != http.StatusOK {
		t.Fatalf("basic-free staff orders status=%d body=%s", res.Code, res.Body.String())
	}

	if res := request(ownerToken, http.MethodPut, staffPath+"/password", `{"password":"new-staff-password"}`); res.Code != http.StatusOK {
		t.Fatalf("owner reset staff password status=%d body=%s", res.Code, res.Body.String())
	}
	if res := request(ownerToken, http.MethodPut, staffPath+"/status", `{"status":"disabled"}`); res.Code != http.StatusOK {
		t.Fatalf("owner disable staff status=%d body=%s", res.Code, res.Body.String())
	}
	if res := request(staffToken, http.MethodGet, "/api/v1/merchant/orders", ""); res.Code != http.StatusForbidden {
		t.Fatalf("disabled staff existing token status=%d want 403 body=%s", res.Code, res.Body.String())
	}
	if res := request("", http.MethodPost, "/api/v1/merchant/login", `{"phone":"13800138002","password":"new-staff-password"}`); res.Code == http.StatusOK {
		t.Fatalf("disabled staff login succeeded body=%s", res.Body.String())
	}
	if res := request(ownerToken, http.MethodPut, staffPath+"/status", `{"status":"active"}`); res.Code != http.StatusOK {
		t.Fatalf("owner enable staff status=%d body=%s", res.Code, res.Body.String())
	}
	if res := request("", http.MethodPost, "/api/v1/merchant/login", `{"phone":"13800138002","password":"new-staff-password"}`); res.Code != http.StatusOK {
		t.Fatalf("re-enabled staff login status=%d body=%s", res.Code, res.Body.String())
	}

	var audits []model.AuditLog
	if err := db.Where("action LIKE ?", "merchant_staff_%").Find(&audits).Error; err != nil {
		t.Fatal(err)
	}
	if len(audits) < 4 {
		t.Fatalf("staff audit count=%d want >=4", len(audits))
	}
	for _, audit := range audits {
		if strings.Contains(audit.Detail, "13800138002") || strings.Contains(audit.Detail, "staff-password") {
			t.Fatalf("audit leaked sensitive value: %s", audit.Detail)
		}
	}
}
