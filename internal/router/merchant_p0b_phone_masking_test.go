package router

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"go-web-gin-health/internal/config"
	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/utils"
)

// P0-B: owner keeps full customer phones; staff only ever receive masked
// values and cannot probe full numbers through search fragments.
func TestMerchantP0BPhoneMaskingOwnerVsStaff(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(
		&model.Merchant{}, &model.User{}, &model.Store{}, &model.Order{},
		&model.ShareCampaign{}, &model.ReferralCoupon{}, &model.AuditLog{},
		&model.CustomerProfile{}, &model.MerchantSettlement{}, &model.RefundRecord{},
	); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(24 * time.Hour)
	merchant := model.Merchant{Name: "合成P0B商家", Status: "active", SubscriptionPlan: "month", SubscriptionStatus: "active", SubscriptionExpireAt: &future}
	other := model.Merchant{Name: "合成P0B其他商家", Status: "active", SubscriptionStatus: "active", SubscriptionExpireAt: &future}
	for _, m := range []*model.Merchant{&merchant, &other} {
		if err := db.Create(m).Error; err != nil {
			t.Fatal(err)
		}
	}
	owner := model.User{UUID: uuid.NewString(), Email: "p0b-owner@example.invalid", Phone: "13800138001", MerchantID: &merchant.ID, Role: "merchant_admin", Status: "active"}
	staff := model.User{UUID: uuid.NewString(), Email: "p0b-staff@example.invalid", Phone: "13800138002", MerchantID: &merchant.ID, Role: "merchant_staff", Status: "active"}
	for _, u := range []*model.User{&owner, &staff} {
		if err := db.Create(u).Error; err != nil {
			t.Fatal(err)
		}
	}
	store := model.Store{MerchantID: merchant.ID, Name: "合成P0B门店", Status: "active", IsOpen: true}
	if err := db.Create(&store).Error; err != nil {
		t.Fatal(err)
	}

	const customerPhone = "13912345678"
	const ownerPhone = "13798765432"
	const campaignPhone = "13655554444"
	order := model.Order{
		OrderNo: "P0B-ORDER-001", OrderType: "store_order", MerchantID: &merchant.ID, StoreID: &store.ID,
		CustomerPhone: customerPhone, Amount: 1200, TotalAmount: 1200, Status: "received", PaidAt: &future,
		Items: `[{"product_id":1,"name":"合成面条","price":1200,"quantity":1,"line_amount":1200}]`,
	}
	if err := db.Create(&order).Error; err != nil {
		t.Fatal(err)
	}
	otherOrder := model.Order{OrderNo: "P0B-OTHER-001", OrderType: "store_order", MerchantID: &other.ID, CustomerPhone: "13511112222", TotalAmount: 100, Status: "received", Items: "[]"}
	if err := db.Create(&otherOrder).Error; err != nil {
		t.Fatal(err)
	}
	campaign := model.ShareCampaign{MerchantID: merchant.ID, StoreID: store.ID, OrderID: &order.ID, ShareCode: "P0B-SHARE", CustomerPhone: campaignPhone, Status: "active"}
	if err := db.Create(&campaign).Error; err != nil {
		t.Fatal(err)
	}
	validTo := future
	coupon := model.ReferralCoupon{
		MerchantID: merchant.ID, StoreID: store.ID, ShareCampaignID: &campaign.ID, OrderID: &order.ID,
		CouponNo: "P0B-COUPON-001", OwnerPhone: ownerPhone, OwnerType: "referrer",
		Title: "合成券", Status: "unused", ValidTo: &validTo,
	}
	otherCoupon := model.ReferralCoupon{MerchantID: other.ID, StoreID: store.ID, CouponNo: "P0B-OTHER-COUPON", OwnerPhone: "13511112222", Title: "其他商家券", Status: "unused", ValidTo: &validTo}
	for _, c := range []*model.ReferralCoupon{&coupon, &otherCoupon} {
		if err := db.Create(c).Error; err != nil {
			t.Fatal(err)
		}
	}

	cfg := &config.Config{AppEnv: "development", JWTSecret: "test-only-secret", FrontendURL: "http://localhost:5173", RateLimitPerMinute: 1000}
	engine := gin.New()
	Register(engine, db, cfg)
	ownerToken, _ := utils.GenerateUserToken(cfg.JWTSecret, owner, 1)
	staffToken, _ := utils.GenerateUserToken(cfg.JWTSecret, staff, 1)
	request := func(token, method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewBufferString(""))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res := httptest.NewRecorder()
		engine.ServeHTTP(res, req)
		return res
	}
	orderID := strconv.FormatUint(uint64(order.ID), 10)

	for _, prefix := range []string{"/api/merchant", "/api/v1/merchant"} {
		// Owner: full phone in detail and all three coupon fields.
		if res := request(ownerToken, http.MethodGet, prefix+"/orders/"+orderID); res.Code != http.StatusOK || !strings.Contains(res.Body.String(), customerPhone) {
			t.Errorf("%s owner detail must keep full phone status=%d body=%s", prefix, res.Code, res.Body.String())
		}
		res := request(ownerToken, http.MethodGet, prefix+"/coupons")
		if res.Code != http.StatusOK {
			t.Fatalf("%s owner coupons status=%d body=%s", prefix, res.Code, res.Body.String())
		}
		for _, full := range []string{ownerPhone, customerPhone, campaignPhone} {
			if !strings.Contains(res.Body.String(), full) {
				t.Errorf("%s owner coupons must keep full phone %s body=%s", prefix, full, res.Body.String())
			}
		}
		if strings.Contains(res.Body.String(), "P0B-OTHER-COUPON") || strings.Contains(res.Body.String(), "13511112222") {
			t.Errorf("%s owner coupons leaked other merchant body=%s", prefix, res.Body.String())
		}

		// Staff: masked everywhere, full numbers nowhere in the response.
		res = request(staffToken, http.MethodGet, prefix+"/orders/"+orderID)
		if res.Code != http.StatusOK || strings.Contains(res.Body.String(), customerPhone) || !strings.Contains(res.Body.String(), "139****5678") {
			t.Errorf("%s staff detail must be masked status=%d body=%s", prefix, res.Code, res.Body.String())
		}
		res = request(staffToken, http.MethodGet, prefix+"/coupons?page=1&page_size=100")
		if res.Code != http.StatusOK {
			t.Fatalf("%s staff coupons status=%d body=%s", prefix, res.Code, res.Body.String())
		}
		for _, full := range []string{ownerPhone, customerPhone, campaignPhone} {
			if strings.Contains(res.Body.String(), full) {
				t.Errorf("%s staff coupons leaked full phone %s body=%s", prefix, full, res.Body.String())
			}
		}
		for _, masked := range []string{"137****5432", "139****5678", "136****4444"} {
			if !strings.Contains(res.Body.String(), masked) {
				t.Errorf("%s staff coupons missing masked phone %s body=%s", prefix, masked, res.Body.String())
			}
		}

		// Search probes: owner fragment search still works; staff cannot
		// confirm phone fragments, but order-no / product search still works.
		fragment := url.QueryEscape("1234567") // middle fragment of customerPhone
		if res := request(ownerToken, http.MethodGet, prefix+"/orders?keyword="+fragment); res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "P0B-ORDER-001") {
			t.Errorf("%s owner phone fragment search broken status=%d body=%s", prefix, res.Code, res.Body.String())
		}
		if res := request(staffToken, http.MethodGet, prefix+"/orders?keyword="+fragment); res.Code != http.StatusOK || strings.Contains(res.Body.String(), "P0B-ORDER-001") {
			t.Errorf("%s staff phone fragment probe must find nothing status=%d body=%s", prefix, res.Code, res.Body.String())
		}
		for _, kw := range []string{"P0B-ORDER-001", "合成面条"} {
			if res := request(staffToken, http.MethodGet, prefix+"/orders?keyword="+url.QueryEscape(kw)); res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "P0B-ORDER-001") {
				t.Errorf("%s staff non-phone search %q broken status=%d body=%s", prefix, kw, res.Code, res.Body.String())
			}
		}
		// Coupon phone: owner filter works; staff phone param is ignored
		// (other filters still apply, no error, no narrowing by phone).
		if res := request(ownerToken, http.MethodGet, prefix+"/coupons?phone=9876543"); res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "P0B-COUPON-001") {
			t.Errorf("%s owner coupon phone search broken status=%d body=%s", prefix, res.Code, res.Body.String())
		}
		if res := request(ownerToken, http.MethodGet, prefix+"/coupons?phone=0000000"); res.Code != http.StatusOK || strings.Contains(res.Body.String(), "P0B-COUPON-001") {
			t.Errorf("%s owner coupon phone filter must narrow status=%d body=%s", prefix, res.Code, res.Body.String())
		}
		res = request(staffToken, http.MethodGet, prefix+"/coupons?phone=0000000&status=unused")
		if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "P0B-COUPON-001") || strings.Contains(res.Body.String(), ownerPhone) {
			t.Errorf("%s staff coupon phone param must be ignored with status filter applied status=%d body=%s", prefix, res.Code, res.Body.String())
		}
		if res := request(staffToken, http.MethodGet, prefix+"/coupons?phone=0000000&status=used"); res.Code != http.StatusOK || strings.Contains(res.Body.String(), "P0B-COUPON-001") {
			t.Errorf("%s staff coupon status filter must still narrow status=%d body=%s", prefix, res.Code, res.Body.String())
		}
		if res := request(staffToken, http.MethodGet, prefix+"/coupons?keyword=P0B-COUPON-001"); res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "P0B-COUPON-001") {
			t.Errorf("%s staff coupon keyword search broken status=%d body=%s", prefix, res.Code, res.Body.String())
		}

		// Unauthenticated and cross-tenant boundaries unchanged.
		if res := request("", http.MethodGet, prefix+"/orders/"+orderID); res.Code != http.StatusUnauthorized {
			t.Errorf("%s unauthenticated detail status=%d want 401", prefix, res.Code)
		}
		if res := request("", http.MethodGet, prefix+"/coupons"); res.Code != http.StatusUnauthorized {
			t.Errorf("%s unauthenticated coupons status=%d want 401", prefix, res.Code)
		}
		otherID := strconv.FormatUint(uint64(otherOrder.ID), 10)
		if res := request(staffToken, http.MethodGet, prefix+"/orders/"+otherID); res.Code == http.StatusOK || strings.Contains(res.Body.String(), "13511112222") {
			t.Errorf("%s staff cross-tenant detail leaked status=%d body=%s", prefix, res.Code, res.Body.String())
		}
		// /customers exists only on v1 (legacy has no such route -> 404);
		// either way staff must not reach it.
		wantCustomers := http.StatusForbidden
		if prefix == "/api/merchant" {
			wantCustomers = http.StatusNotFound
		}
		if res := request(staffToken, http.MethodGet, prefix+"/customers"); res.Code != wantCustomers {
			t.Errorf("%s staff whitelist-external customers status=%d want %d", prefix, res.Code, wantCustomers)
		}
	}

	// Staff fulfilment flow still works on masked data (accept own order).
	if res := request(staffToken, http.MethodPut, "/api/v1/merchant/orders/"+orderID+"/accept"); res.Code != http.StatusOK {
		t.Errorf("staff accept order status=%d body=%s", res.Code, res.Body.String())
	}
	// Masking must not mutate stored data: owner still sees full phone after
	// staff reads, and DB values are untouched.
	if res := request(ownerToken, http.MethodGet, "/api/v1/merchant/coupons"); !strings.Contains(res.Body.String(), ownerPhone) {
		t.Errorf("owner coupons after staff read lost full phone body=%s", res.Body.String())
	}
	var savedCoupon model.ReferralCoupon
	if err := db.First(&savedCoupon, coupon.ID).Error; err != nil || savedCoupon.OwnerPhone != ownerPhone {
		t.Errorf("stored coupon phone mutated: %+v err=%v", savedCoupon, err)
	}
	var savedCampaign model.ShareCampaign
	if err := db.First(&savedCampaign, campaign.ID).Error; err != nil || savedCampaign.CustomerPhone != campaignPhone {
		t.Errorf("stored campaign phone mutated: %+v err=%v", savedCampaign, err)
	}
}
