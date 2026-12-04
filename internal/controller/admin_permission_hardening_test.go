package controller

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"go-web-gin-health/internal/config"
	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/service"
)

func newHardeningTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s?mode=memory&cache=shared", uuid.NewString())), &gorm.Config{})
	if err != nil {
		t.Fatalf("open synthetic db: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(
		&model.User{}, &model.Merchant{}, &model.Store{}, &model.MembershipPackage{},
		&model.MerchantPlan{}, &model.MerchantSettlement{}, &model.Promotion{},
		&model.Order{}, &model.AuditLog{}, &model.CardCode{},
		&model.MerchantPaymentConfig{}, &model.SystemConfig{},
	); err != nil {
		t.Fatalf("migrate synthetic db: %v", err)
	}
	return db
}

func hardeningEngine(role string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		c.Set("role", role)
		c.Set("user_id", uint(77))
		c.Next()
	})
	return engine
}

func TestCreateMerchantSettlementReturnsMaskedOrdersAndExportAudits(t *testing.T) {
	db := newHardeningTestDB(t)
	cfg := &config.Config{AESSecret: strings.Repeat("s", 32)}
	adminSvc := service.NewAdminService(cfg, db)
	ctl := NewAdminController(adminSvc, nil, service.NewAuditService(db))

	merchant := model.Merchant{Name: "合成结算商家", ContactPhone: "13200003333", Status: "active"}
	if err := db.Create(&merchant).Error; err != nil {
		t.Fatal(err)
	}
	paidAt := time.Now().UTC()
	order := model.Order{
		OrderNo: "SYNTHETIC-SETTLE-001", OrderType: "store_order",
		MerchantID: &merchant.ID, CustomerPhone: syntheticCustomerPhone,
		CustomerNote: "private note", Amount: 2500, TotalAmount: 2500,
		Status: "completed", PaymentChannel: "merchant_qr", PaidAt: &paidAt,
	}
	if err := db.Create(&order).Error; err != nil {
		t.Fatal(err)
	}

	engine := hardeningEngine("admin")
	engine.POST("/admin/merchants/:id/settlements", ctl.CreateMerchantSettlement)
	engine.GET("/admin/settlements/:id/export", ctl.ExportMerchantSettlement)

	create := httptest.NewRecorder()
	engine.ServeHTTP(create, httptest.NewRequest(http.MethodPost,
		fmt.Sprintf("/admin/merchants/%d/settlements", merchant.ID), strings.NewReader(`{"remark":"synthetic"}`)))
	if create.Code != http.StatusOK {
		t.Fatalf("create settlement status=%d body=%s", create.Code, create.Body.String())
	}
	if strings.Contains(create.Body.String(), syntheticCustomerPhone) || strings.Contains(create.Body.String(), "private note") {
		t.Fatalf("create settlement leaked raw order contact: %s", create.Body.String())
	}
	if !strings.Contains(create.Body.String(), "138****8000") {
		t.Fatalf("create settlement should carry masked phone: %s", create.Body.String())
	}

	var settlement model.MerchantSettlement
	if err := db.First(&settlement).Error; err != nil {
		t.Fatal(err)
	}
	export := httptest.NewRecorder()
	engine.ServeHTTP(export, httptest.NewRequest(http.MethodGet,
		fmt.Sprintf("/admin/settlements/%d/export", settlement.ID), nil))
	if export.Code != http.StatusOK {
		t.Fatalf("export settlement status=%d body=%s", export.Code, export.Body.String())
	}
	var audit model.AuditLog
	if err := db.Where("action = ? AND target_type = ? AND target_id = ?",
		"admin_customer_order_export", "merchant_settlement", settlement.ID).First(&audit).Error; err != nil {
		t.Fatalf("settlement export must write sensitive audit: %v", err)
	}
	if audit.MerchantID == nil || *audit.MerchantID != merchant.ID {
		t.Fatalf("settlement export audit merchant mismatch: %+v", audit)
	}

	// Audit failure fails closed: no spreadsheet.
	noAuditCtl := NewAdminController(adminSvc, nil, nil)
	engine2 := hardeningEngine("admin")
	engine2.GET("/admin/settlements/:id/export", noAuditCtl.ExportMerchantSettlement)
	failed := httptest.NewRecorder()
	engine2.ServeHTTP(failed, httptest.NewRequest(http.MethodGet,
		fmt.Sprintf("/admin/settlements/%d/export", settlement.ID), nil))
	if failed.Code != http.StatusInternalServerError || strings.Contains(failed.Header().Get("Content-Type"), "spreadsheet") {
		t.Fatalf("settlement export without audit must fail closed: status=%d", failed.Code)
	}
}

func TestAdminCardsListMasksCodes(t *testing.T) {
	db := newHardeningTestDB(t)
	cfg := &config.Config{AESSecret: strings.Repeat("s", 32)}
	ctl := NewAdminController(service.NewAdminService(cfg, db), nil, service.NewAuditService(db))
	pkg := model.MembershipPackage{Name: "合成套餐"}
	if err := db.Create(&pkg).Error; err != nil {
		t.Fatal(err)
	}
	const code = "CARD-0123456789abcdef"
	if err := db.Create(&model.CardCode{BatchNo: "BATCH1", Code: code, PackageID: pkg.ID, Status: "unused"}).Error; err != nil {
		t.Fatal(err)
	}
	engine := hardeningEngine("admin")
	engine.GET("/admin/cards", ctl.Cards)
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/admin/cards", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("cards status=%d body=%s", response.Code, response.Body.String())
	}
	if strings.Contains(response.Body.String(), code) {
		t.Fatalf("card list leaked full code: %s", response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "****cdef") || !strings.Contains(response.Body.String(), "合成套餐") {
		t.Fatalf("card list should keep masked code and package: %s", response.Body.String())
	}
}

func TestAdminMerchantPaymentConfigMaskedAndAudited(t *testing.T) {
	db := newHardeningTestDB(t)
	cfg := &config.Config{AESSecret: strings.Repeat("s", 32)}
	merchantSvc := service.NewMerchantService(cfg, db)
	ctl := NewMerchantController(merchantSvc, service.NewAdminService(cfg, db), nil, service.NewAuditService(db))
	merchant := model.Merchant{Name: "合成收款商家", ContactPhone: "13200003333", ContactEmail: "merchant-private@example.invalid", Status: "active"}
	if err := db.Create(&merchant).Error; err != nil {
		t.Fatal(err)
	}
	payment := model.MerchantPaymentConfig{
		MerchantID: merchant.ID, Channel: "bank", Mode: "direct",
		AccountName: "合成账户", AccountNo: "6222021234567890",
		AppID: "wx1234567890abcdef", ContactPhone: syntheticCustomerPhone,
		Status: "disabled", AuditStatus: "pending",
	}
	if err := db.Create(&payment).Error; err != nil {
		t.Fatal(err)
	}
	engine := hardeningEngine("admin")
	engine.GET("/admin/merchants/:id/payment-config", ctl.AdminPaymentConfig)
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet,
		fmt.Sprintf("/admin/merchants/%d/payment-config", merchant.ID), nil))
	if response.Code != http.StatusOK {
		t.Fatalf("payment config status=%d body=%s", response.Code, response.Body.String())
	}
	for _, secret := range []string{"6222021234567890", syntheticCustomerPhone, "13200003333", "merchant-private@example.invalid", "wx1234567890abcdef"} {
		if strings.Contains(response.Body.String(), secret) {
			t.Fatalf("admin payment config leaked %q: %s", secret, response.Body.String())
		}
	}
	if !strings.Contains(response.Body.String(), "****7890") || !strings.Contains(response.Body.String(), "138****8000") {
		t.Fatalf("admin payment config should be masked: %s", response.Body.String())
	}
	assertSyntheticAuditCount(t, db, "admin_merchant_payment_config_view", 1)
}

func TestSystemAdminConfigsHideAndPreservePlatformPayment(t *testing.T) {
	db := newHardeningTestDB(t)
	cfg := &config.Config{AESSecret: strings.Repeat("s", 32)}
	adminSvc := service.NewAdminService(cfg, db)
	actor := service.AuditActor{ID: 1, Type: "super_admin"}
	if err := adminSvc.SaveSystemConfig(dto.SaveSystemConfigRequest{
		SiteName: "原站点", PaymentGateway: "gateway-secret-synthetic",
		PlatformAlipayQRCode:     "https://example.invalid/alipay-qr",
		PlatformWechatQRCode:     "https://example.invalid/wechat-qr",
		PlatformSubscriptionNote: "订阅说明原文", FilingInfo: "备案原文", Notice: "公告原文",
	}, actor); err != nil {
		t.Fatalf("seed system config: %v", err)
	}
	ctl := NewAdminController(adminSvc, nil, service.NewAuditService(db))

	// system_admin read: ordinary keys only, no payment values.
	engine := hardeningEngine("admin")
	engine.GET("/admin/configs", ctl.Configs)
	engine.POST("/admin/configs", ctl.SaveConfigs)
	read := httptest.NewRecorder()
	engine.ServeHTTP(read, httptest.NewRequest(http.MethodGet, "/admin/configs", nil))
	if read.Code != http.StatusOK {
		t.Fatalf("configs read status=%d body=%s", read.Code, read.Body.String())
	}
	for _, secret := range []string{"gateway-secret-synthetic", "payment_gateway", "platform_alipay_qr_code", "alipay-qr", "订阅说明原文"} {
		if strings.Contains(read.Body.String(), secret) {
			t.Fatalf("system_admin config read leaked %q: %s", secret, read.Body.String())
		}
	}
	if !strings.Contains(read.Body.String(), "原站点") {
		t.Fatalf("system_admin should still read ordinary site config: %s", read.Body.String())
	}

	// system_admin save: ordinary fields update, payment fields ignored.
	save := httptest.NewRecorder()
	body := `{"site_name":"新站点","payment_gateway":"attacker-gateway","platform_alipay_qr_code":"https://example.invalid/evil","platform_subscription_note":"evil","filing_info":"新备案","notice":"新公告"}`
	request := httptest.NewRequest(http.MethodPost, "/admin/configs", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	engine.ServeHTTP(save, request)
	if save.Code != http.StatusOK {
		t.Fatalf("ordinary config save status=%d body=%s", save.Code, save.Body.String())
	}
	configs, err := adminSvc.ListSystemConfigs()
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]string{}
	for _, item := range configs {
		values[item.ConfigKey] = item.ConfigValue
	}
	if values["site_name"] != "新站点" || values["filing_info"] != "新备案" || values["notice"] != "新公告" {
		t.Fatalf("ordinary config not saved: %v", values)
	}
	if values["payment_gateway"] != "gateway-secret-synthetic" ||
		values["platform_alipay_qr_code"] != "https://example.invalid/alipay-qr" ||
		values["platform_subscription_note"] != "订阅说明原文" {
		t.Fatalf("system_admin changed platform payment config: %v", values)
	}

	// Staged QR upload ids are rejected for non-super.
	uploadSave := httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodPost, "/admin/configs",
		strings.NewReader(`{"site_name":"x","platform_alipay_qr_upload_id":"synthetic-upload"}`))
	request.Header.Set("Content-Type", "application/json")
	engine.ServeHTTP(uploadSave, request)
	if uploadSave.Code != http.StatusForbidden {
		t.Fatalf("system_admin QR upload save status=%d, want 403; body=%s", uploadSave.Code, uploadSave.Body.String())
	}

	// Super-admin still reads the full config.
	superEngine := hardeningEngine("super_admin")
	superEngine.GET("/admin/configs", ctl.Configs)
	superRead := httptest.NewRecorder()
	superEngine.ServeHTTP(superRead, httptest.NewRequest(http.MethodGet, "/admin/configs", nil))
	if !strings.Contains(superRead.Body.String(), "gateway-secret-synthetic") {
		t.Fatalf("super_admin should read payment_gateway: %s", superRead.Body.String())
	}
}

func TestAdminOrderExportKeywordPhoneOracle(t *testing.T) {
	userID := uint(9)
	order := model.Order{
		OrderNo: "SYNTHETIC-EXPORT-001", OrderType: "store_order",
		CustomerPhone: syntheticCustomerPhone,
		UserID:        &userID,
		User:          &model.User{BaseModel: model.BaseModel{ID: userID}, Phone: syntheticUserPhone},
		Merchant:      &model.Merchant{BaseModel: model.BaseModel{ID: 3}, Name: "合成商家"},
	}
	// Phone substring (masked middle) must not match without contact view.
	if adminOrderMatchesExportFilters(order, adminOrderExportFilters{Keyword: "00138"}) {
		t.Fatal("order export keyword matched customer phone without contact view")
	}
	if adminOrderMatchesExportFilters(order, adminOrderExportFilters{Keyword: "00136"}) {
		t.Fatal("order export keyword matched user phone without contact view")
	}
	if !adminOrderMatchesExportFilters(order, adminOrderExportFilters{Keyword: "00138", IncludeContact: true}) {
		t.Fatal("order export keyword should match phone with contact view")
	}
	// Non-phone keyword still works.
	if !adminOrderMatchesExportFilters(order, adminOrderExportFilters{Keyword: "synthetic-export"}) {
		t.Fatal("order export keyword should still match order number")
	}
}
