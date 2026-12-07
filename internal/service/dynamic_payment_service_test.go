package service

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"go-web-gin-health/internal/config"
	"go-web-gin-health/internal/model"
)

func newDynamicPaymentTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&model.Order{}, &model.MerchantPaymentChannel{}, &model.PaymentIntent{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func TestDynamicPaymentDisabledWithoutRealChannel(t *testing.T) {
	db := newDynamicPaymentTestDB(t)
	svc := NewDynamicPaymentService(&config.Config{AESSecret: "0123456789abcdef0123456789abcdef"}, db)
	merchantID := uint(7)
	order := model.Order{OrderNo: "SYN-DYN-1", OrderType: "store_order", MerchantID: &merchantID, TotalAmount: 5700, Status: "pending"}
	if err := db.Create(&order).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateIntent(merchantID, order.OrderNo, model.PaymentChannelWechat, "idem-1"); !errors.Is(err, ErrDynamicPaymentDisabled) {
		t.Fatalf("create intent err=%v, want disabled", err)
	}
	if err := svc.HandleCallback(model.PaymentChannelWechat, []byte("{}")); !errors.Is(err, ErrDynamicPaymentDisabled) {
		t.Fatalf("callback err=%v, want disabled", err)
	}
	var count int64
	db.Model(&model.PaymentIntent{}).Count(&count)
	if count != 0 {
		t.Fatalf("disabled create wrote %d intents", count)
	}
}

func TestPaymentChannelSecretsEncryptedAndMasked(t *testing.T) {
	db := newDynamicPaymentTestDB(t)
	svc := NewDynamicPaymentService(&config.Config{AESSecret: "0123456789abcdef0123456789abcdef"}, db)
	merchantID := uint(7)
	view, err := svc.SaveChannel(model.PaymentOwnerMerchant, &merchantID, model.PaymentChannelWechat, PaymentChannelInput{
		MchID: "1900000109", AppID: "wx-test", APIKey: "plain-api-key", PrivateKey: "plain-private",
		NotifyURL: "https://example.invalid/callback", AuthStatus: model.PaymentAuthAuthorized, Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if view.Ready {
		t.Fatal("skeleton channel must never report ready")
	}
	if !view.HasAPIKey || !view.HasPrivateKey || view.MchIDMasked != "****0109" {
		t.Fatalf("unexpected view %+v", view)
	}
	var stored model.MerchantPaymentChannel
	if err := db.First(&stored).Error; err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored.APIKeyEncrypted, "plain-api-key") || strings.Contains(stored.PrivateKeyEncrypted, "plain-private") {
		t.Fatal("secrets stored in plaintext")
	}
}

func TestPaymentIntentStateMachineIdempotencyAndAmount(t *testing.T) {
	db := newDynamicPaymentTestDB(t)
	svc := NewDynamicPaymentService(&config.Config{AESSecret: "0123456789abcdef0123456789abcdef"}, db)
	merchantID := uint(7)
	intent := model.PaymentIntent{
		PaymentNo: "PAY-TEST-1", OrderID: 1, OrderNo: "SYN-1", OrderType: "store_order",
		OwnerType: model.PaymentOwnerMerchant, MerchantID: &merchantID, Channel: model.PaymentChannelWechat,
		AmountCents: 5700, Status: model.PaymentIntentCreated, IdempotencyKey: "idem-state",
	}
	if err := db.Create(&intent).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.TransitionIntent(intent.PaymentNo, model.PaymentIntentSucceeded, 5700, "T1"); err == nil {
		t.Fatal("created -> succeeded must be rejected")
	}
	if _, err := svc.TransitionIntent(intent.PaymentNo, model.PaymentIntentProcessing, 5600, ""); !errors.Is(err, ErrPaymentAmountMismatch) {
		t.Fatalf("amount mismatch err=%v", err)
	}
	got, err := svc.TransitionIntent(intent.PaymentNo, model.PaymentIntentProcessing, 5700, "")
	if err != nil || got.Status != model.PaymentIntentProcessing {
		t.Fatalf("processing: %+v err=%v", got, err)
	}
	got, err = svc.TransitionIntent(intent.PaymentNo, model.PaymentIntentSucceeded, 5700, "T1")
	if err != nil || got.PaidAt == nil {
		t.Fatalf("succeeded: %+v err=%v", got, err)
	}
	again, err := svc.TransitionIntent(intent.PaymentNo, model.PaymentIntentSucceeded, 5700, "T1")
	if err != nil || again.Status != model.PaymentIntentSucceeded {
		t.Fatalf("idempotent redelivery: %+v err=%v", again, err)
	}
	if _, err := svc.TransitionIntent(intent.PaymentNo, model.PaymentIntentFailed, 5700, ""); err == nil {
		t.Fatal("terminal state must not transition")
	}
	if err := svc.RefundIntent(merchantID, intent.PaymentNo, 5701); !errors.Is(err, ErrPaymentAmountMismatch) {
		t.Fatalf("refund amount err=%v", err)
	}
	if err := svc.RefundIntent(merchantID, intent.PaymentNo, 100); !errors.Is(err, ErrDynamicPaymentDisabled) {
		t.Fatalf("refund err=%v, want disabled", err)
	}
}
