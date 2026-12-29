package service

import (
	"strings"
	"testing"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
)

func TestMerchantPaymentConfigModeMA2(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	if err := db.AutoMigrate(&model.MerchantPaymentConfig{}, &model.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	merchant := model.Merchant{Name: "合成收款模式商家", Status: "active", ContactPhone: "13800000002"}
	if err := db.Create(&merchant).Error; err != nil {
		t.Fatal(err)
	}
	svc := NewMerchantService(nil, db)
	audit := AuditEvent{Actor: AuditActor{ID: merchant.ID, Type: "merchant_admin"}, Input: AuditRecordInput{Action: "merchant_payment_config_save"}}
	base := dto.SaveMerchantPaymentConfigRequest{Channel: "alipay", AccountType: "merchant", AccountName: "合成门店", AccountNo: "synthetic-account", AlipayQRCode: "https://example.invalid/qr", ContactPhone: "13800000002"}

	direct := base
	direct.Mode = "direct"
	saved, err := svc.SavePaymentConfig(merchant.ID, direct, audit)
	if err != nil || saved.Mode != "direct" {
		t.Fatalf("direct save: config=%+v err=%v", saved, err)
	}
	for _, mode := range []string{"platform", "service_provider"} {
		req := base
		req.Mode = mode
		req.AccountName = "不应覆盖"
		if _, err := svc.SavePaymentConfig(merchant.ID, req, audit); err == nil || !strings.Contains(err.Error(), "尚未开放") {
			t.Fatalf("%s save err=%v, want not-open error", mode, err)
		}
	}
	invalid := base
	invalid.Mode = "bogus"
	if _, err := svc.SavePaymentConfig(merchant.ID, invalid, audit); err == nil || !strings.Contains(err.Error(), "无效") {
		t.Fatalf("invalid mode err=%v", err)
	}
	// 存量非 direct：可读、再保存被拒且原配置不被覆盖
	if err := db.Model(&model.MerchantPaymentConfig{}).Where("merchant_id = ?", merchant.ID).
		Updates(map[string]interface{}{"mode": "platform", "account_name": "存量配置"}).Error; err != nil {
		t.Fatal(err)
	}
	loaded, err := svc.PaymentConfig(merchant.ID)
	if err != nil || loaded.Mode != "platform" || loaded.AccountName != "存量配置" {
		t.Fatalf("legacy read: config=%+v err=%v", loaded, err)
	}
	legacy := base
	legacy.Mode = "platform"
	legacy.AccountName = "试图覆盖"
	if _, err := svc.SavePaymentConfig(merchant.ID, legacy, audit); err == nil {
		t.Fatal("legacy non-direct re-save unexpectedly succeeded")
	}
	after, err := svc.PaymentConfig(merchant.ID)
	if err != nil || after.Mode != "platform" || after.AccountName != "存量配置" {
		t.Fatalf("legacy config overwritten: %+v err=%v", after, err)
	}
	// 存量商家改回 direct 可保存
	back := base
	back.Mode = "direct"
	if _, err := svc.SavePaymentConfig(merchant.ID, back, audit); err != nil {
		t.Fatalf("switch back to direct: %v", err)
	}
}
