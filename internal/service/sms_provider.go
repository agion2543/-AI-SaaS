package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"go-web-gin-health/internal/config"
)

// smsVerificationProvider is the pluggable hosted-verification boundary.
// Implementations generate, deliver and check the code themselves; the
// platform never sees or stores the plaintext code.
type smsVerificationProvider interface {
	Send(ctx context.Context, phone string) error
	Verify(ctx context.Context, phone, code string) (bool, error)
}

var errSMSSendFailed = errors.New("短信发送失败，请稍后再试")

// smsRuntime bundles everything issue/consume need: whether the explicit
// development fixed code is allowed, the HMAC secret, and the hosted
// provider (nil when none is configured).
type smsRuntime struct {
	allowMock bool
	secret    string
	provider  smsVerificationProvider
}

func smsRuntimeFromConfig(cfg *config.Config) smsRuntime {
	rt := smsRuntime{}
	if cfg == nil {
		return rt
	}
	rt.allowMock = cfg.DevPasswordResetEnabled
	rt.secret = cfg.JWTSecret
	if strings.EqualFold(strings.TrimSpace(cfg.SMSProvider), "aliyun_pnvs") {
		timeout := cfg.SMSTimeoutSeconds
		if timeout < 1 || timeout > 60 {
			timeout = 10
		}
		endpoint := strings.TrimSpace(cfg.AliyunPNVSEndpoint)
		if endpoint == "" {
			endpoint = "dypnsapi.aliyuncs.com"
		}
		rt.provider = &aliyunPNVSProvider{
			accessKeyID:     strings.TrimSpace(cfg.AliyunPNVSAccessKeyID),
			accessKeySecret: strings.TrimSpace(cfg.AliyunPNVSAccessKeySecret),
			signName:        strings.TrimSpace(cfg.AliyunPNVSSignName),
			templateCode:    strings.TrimSpace(cfg.AliyunPNVSTemplateCode),
			schemeName:      strings.TrimSpace(cfg.AliyunPNVSSchemeName),
			endpoint:        endpoint,
			client:          &http.Client{Timeout: time.Duration(timeout) * time.Second},
		}
	}
	return rt
}

// aliyunPNVSProvider talks to Aliyun PNVS (号码认证服务) SendSmsVerifyCode /
// CheckSmsVerifyCode with the platform preset signature and template, so no
// custom signature material is needed. Signing is the classic Aliyun RPC
// HMAC-SHA1 scheme; no SDK dependency.
type aliyunPNVSProvider struct {
	accessKeyID     string
	accessKeySecret string
	signName        string
	templateCode    string
	schemeName      string
	endpoint        string
	client          *http.Client
	// baseURL overrides https://endpoint in tests.
	baseURL string
}

type pnvsResponse struct {
	Code    string `json:"Code"`
	Message string `json:"Message"`
	Success bool   `json:"Success"`
	Model   *struct {
		VerifyResult string `json:"VerifyResult"`
	} `json:"Model"`
}

func (p *aliyunPNVSProvider) configured() bool {
	return p.accessKeyID != "" && p.accessKeySecret != "" && p.signName != "" && p.templateCode != ""
}

func (p *aliyunPNVSProvider) Send(ctx context.Context, phone string) error {
	if !p.configured() {
		return errSMSProviderNotConfigured
	}
	params := map[string]string{
		"PhoneNumber":     phone,
		"SignName":        p.signName,
		"TemplateCode":    p.templateCode,
		"TemplateParam":   `{"code":"##code##","min":"10"}`,
		"CodeType":        "1",
		"CodeLength":      "6",
		"ValidTime":       "600",
		"Interval":        "60",
		"DuplicatePolicy": "1",
		"CountryCode":     "86",
	}
	if p.schemeName != "" {
		params["SchemeName"] = p.schemeName
	}
	resp, err := p.call(ctx, "SendSmsVerifyCode", params)
	if err != nil {
		return err
	}
	if !resp.Success || resp.Code != "OK" {
		return fmt.Errorf("%w（%s）", errSMSSendFailed, pnvsErrorCode(resp))
	}
	return nil
}

func (p *aliyunPNVSProvider) Verify(ctx context.Context, phone, code string) (bool, error) {
	if !p.configured() {
		return false, errSMSProviderNotConfigured
	}
	params := map[string]string{
		"PhoneNumber":    phone,
		"VerifyCode":     strings.TrimSpace(code),
		"CountryCode":    "86",
		"CaseAuthPolicy": "2",
	}
	if p.schemeName != "" {
		params["SchemeName"] = p.schemeName
	}
	resp, err := p.call(ctx, "CheckSmsVerifyCode", params)
	if err != nil {
		return false, err
	}
	if !resp.Success || resp.Code != "OK" || resp.Model == nil {
		return false, fmt.Errorf("%w（%s）", errSMSSendFailed, pnvsErrorCode(resp))
	}
	return resp.Model.VerifyResult == "PASS", nil
}

// pnvsErrorCode surfaces only the provider status code, never credentials,
// phone numbers or the verification code itself.
func pnvsErrorCode(resp *pnvsResponse) string {
	if resp == nil || strings.TrimSpace(resp.Code) == "" {
		return "unknown"
	}
	return strings.TrimSpace(resp.Code)
}

func (p *aliyunPNVSProvider) call(ctx context.Context, action string, params map[string]string) (*pnvsResponse, error) {
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return nil, errSMSSendFailed
	}
	all := map[string]string{
		"Action":           action,
		"Version":          "2017-05-25",
		"Format":           "JSON",
		"AccessKeyId":      p.accessKeyID,
		"SignatureMethod":  "HMAC-SHA1",
		"SignatureVersion": "1.0",
		"SignatureNonce":   hex.EncodeToString(nonce),
		"Timestamp":        time.Now().UTC().Format("2006-01-02T15:04:05Z"),
	}
	for k, v := range params {
		all[k] = v
	}
	all["Signature"] = signAliyunRPC(p.accessKeySecret, all)

	form := url.Values{}
	for k, v := range all {
		form.Set(k, v)
	}
	base := p.baseURL
	if base == "" {
		base = "https://" + p.endpoint
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, errSMSSendFailed
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	client := p.client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	httpResp, err := client.Do(req)
	if err != nil {
		return nil, errSMSSendFailed
	}
	defer httpResp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(httpResp.Body, 64<<10))
	if err != nil {
		return nil, errSMSSendFailed
	}
	var resp pnvsResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, errSMSSendFailed
	}
	return &resp, nil
}

// signAliyunRPC implements Aliyun RPC signature v1: percent-encode sorted
// parameters, HMAC-SHA1 with key secret+"&", base64 the digest.
func signAliyunRPC(secret string, params map[string]string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, percentEncode(k)+"="+percentEncode(params[k]))
	}
	canonical := strings.Join(parts, "&")
	stringToSign := "POST&" + percentEncode("/") + "&" + percentEncode(canonical)
	mac := hmac.New(sha1.New, []byte(secret+"&"))
	_, _ = mac.Write([]byte(stringToSign))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func percentEncode(s string) string {
	encoded := url.QueryEscape(s)
	encoded = strings.ReplaceAll(encoded, "+", "%20")
	encoded = strings.ReplaceAll(encoded, "*", "%2A")
	encoded = strings.ReplaceAll(encoded, "%7E", "~")
	return encoded
}

// SMSDeliveryMode reports how codes are delivered, for honest UI copy:
// "sms" (hosted provider), "dev_fixed" (explicit-development fixed code),
// or "unavailable" (sending will fail closed).
func SMSDeliveryMode(cfg *config.Config) string {
	if cfg == nil {
		return "unavailable"
	}
	if strings.EqualFold(strings.TrimSpace(cfg.SMSProvider), "aliyun_pnvs") {
		return "sms"
	}
	if cfg.DevPasswordResetEnabled {
		return "dev_fixed"
	}
	return "unavailable"
}
