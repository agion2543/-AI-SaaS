package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-web-gin-health/internal/config"
	"go-web-gin-health/internal/model"
)

type fakeSMSProvider struct {
	sendErr   error
	verifyOK  bool
	sentTo    []string
	verified  []string
	verifyErr error
}

func (f *fakeSMSProvider) Send(_ context.Context, phone string) error {
	f.sentTo = append(f.sentTo, phone)
	return f.sendErr
}

func (f *fakeSMSProvider) Verify(_ context.Context, phone, code string) (bool, error) {
	f.verified = append(f.verified, phone+":"+code)
	return f.verifyOK, f.verifyErr
}

func TestHostedSMSIssueAndConsumeBindsScene(t *testing.T) {
	db := newSMSTestDB(t)
	provider := &fakeSMSProvider{verifyOK: true}
	rt := smsRuntime{secret: testOTPSecret, provider: provider}
	phone := "13800138031"
	if err := issueSMSVerificationCodeWithRuntime(db, rt, phone, "merchant_login", nil); err != nil {
		t.Fatal(err)
	}
	if len(provider.sentTo) != 1 {
		t.Fatalf("provider sends=%d want 1", len(provider.sentTo))
	}
	var record model.VerificationCode
	if err := db.Where("phone = ?", phone).First(&record).Error; err != nil {
		t.Fatal(err)
	}
	if record.Code != legacyOTPRedacted || strings.Contains(record.CodeHash, "123456") {
		t.Fatal("hosted record must not store a plaintext code")
	}
	// Wrong scene cannot consume even though provider would pass.
	if err := consumeSMSVerificationCodeWithRuntime(db, rt, phone, "merchant_register", "654321", nil); !errors.Is(err, errSMSInvalidCode) {
		t.Fatalf("cross-scene consume should fail, got %v", err)
	}
	if len(provider.verified) != 0 {
		t.Fatal("provider must not be consulted for a mismatched scene")
	}
	if err := consumeSMSVerificationCodeWithRuntime(db, rt, phone, "merchant_login", "654321", nil); err != nil {
		t.Fatal(err)
	}
	if err := consumeSMSVerificationCodeWithRuntime(db, rt, phone, "merchant_login", "654321", nil); !errors.Is(err, errSMSInvalidCode) {
		t.Fatalf("hosted code must be single use, got %v", err)
	}
}

func TestHostedSMSSendFailureInvalidatesReservation(t *testing.T) {
	db := newSMSTestDB(t)
	provider := &fakeSMSProvider{sendErr: errSMSSendFailed}
	rt := smsRuntime{secret: testOTPSecret, provider: provider}
	phone := "13800138032"
	if err := issueSMSVerificationCodeWithRuntime(db, rt, phone, "merchant_login", nil); !errors.Is(err, errSMSSendFailed) {
		t.Fatalf("send failure must surface, got %v", err)
	}
	var record model.VerificationCode
	if err := db.Where("phone = ?", phone).First(&record).Error; err != nil {
		t.Fatal(err)
	}
	if record.ConsumedAt == nil {
		t.Fatal("failed send must invalidate the reservation")
	}
	// Cooldown still applies after a failed send (anti-abuse).
	if err := issueSMSVerificationCodeWithRuntime(db, rt, phone, "merchant_login", nil); !errors.Is(err, errSMSSendRateLimited) {
		t.Fatalf("cooldown after failed send expected, got %v", err)
	}
}

func TestHostedSMSNewSendInvalidatesOtherScenes(t *testing.T) {
	db := newSMSTestDB(t)
	provider := &fakeSMSProvider{verifyOK: true}
	rt := smsRuntime{secret: testOTPSecret, provider: provider}
	phone := "13800138033"
	if err := issueSMSVerificationCodeWithRuntime(db, rt, phone, "merchant_login", nil); err != nil {
		t.Fatal(err)
	}
	// Age the first record past cooldown, then send for another scene.
	if err := db.Model(&model.VerificationCode{}).Where("phone = ?", phone).
		Update("created_at", time.Now().Add(-2*time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	if err := issueSMSVerificationCodeWithRuntime(db, rt, phone, "merchant_register", nil); err != nil {
		t.Fatal(err)
	}
	if err := consumeSMSVerificationCodeWithRuntime(db, rt, phone, "merchant_login", "654321", nil); !errors.Is(err, errSMSInvalidCode) {
		t.Fatalf("older scene must be invalidated by newer send, got %v", err)
	}
}

func TestAliyunPNVSProviderSignsAndParses(t *testing.T) {
	var actions []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		form := r.PostForm
		actions = append(actions, form.Get("Action"))
		if form.Get("Signature") == "" || form.Get("AccessKeyId") != "test-id" {
			t.Errorf("missing signature/access key: %v", form)
		}
		// Recompute signature without the Signature field itself.
		params := map[string]string{}
		for k := range form {
			if k != "Signature" {
				params[k] = form.Get(k)
			}
		}
		if want := signAliyunRPC("test-secret", params); want != form.Get("Signature") {
			t.Errorf("signature mismatch")
		}
		w.Header().Set("Content-Type", "application/json")
		if form.Get("Action") == "SendSmsVerifyCode" {
			if form.Get("TemplateParam") != `{"code":"##code##","min":"10"}` || form.Get("CodeLength") != "6" {
				t.Errorf("unexpected send params: %v", form)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"Code": "OK", "Success": true})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Code": "OK", "Success": true,
			"Model": map[string]any{"VerifyResult": "PASS"},
		})
	}))
	defer server.Close()

	provider := &aliyunPNVSProvider{
		accessKeyID: "test-id", accessKeySecret: "test-secret",
		signName: "preset-sign", templateCode: "100001",
		baseURL: server.URL, client: server.Client(),
	}
	if err := provider.Send(context.Background(), "13800138034"); err != nil {
		t.Fatal(err)
	}
	pass, err := provider.Verify(context.Background(), "13800138034", "654321")
	if err != nil || !pass {
		t.Fatalf("verify pass=%v err=%v", pass, err)
	}
	if len(actions) != 2 {
		t.Fatalf("actions=%v", actions)
	}
}

func TestAliyunPNVSProviderFailsClosedWhenUnconfigured(t *testing.T) {
	provider := &aliyunPNVSProvider{}
	if err := provider.Send(context.Background(), "13800138035"); !errors.Is(err, errSMSProviderNotConfigured) {
		t.Fatalf("unconfigured send should fail closed, got %v", err)
	}
	if _, err := provider.Verify(context.Background(), "13800138035", "123456"); !errors.Is(err, errSMSProviderNotConfigured) {
		t.Fatalf("unconfigured verify should fail closed, got %v", err)
	}
}

func TestSMSDeliveryMode(t *testing.T) {
	if got := SMSDeliveryMode(&config.Config{SMSProvider: "aliyun_pnvs"}); got != "sms" {
		t.Fatalf("pnvs mode=%q", got)
	}
	if got := SMSDeliveryMode(&config.Config{DevPasswordResetEnabled: true}); got != "dev_fixed" {
		t.Fatalf("dev mode=%q", got)
	}
	if got := SMSDeliveryMode(&config.Config{}); got != "unavailable" {
		t.Fatalf("empty mode=%q", got)
	}
}
