package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"

	"go-web-gin-health/internal/utils"
)

const DefaultOTPSendRateLimitPerIPPerMinute = 10

type Config struct {
	AppName string
	AppEnv  string
	// DevPasswordResetEnabled is true only when APP_ENV explicitly selects
	// development. It is the single explicit-development signal for every
	// development-only capability (dev password reset, fixed mock OTP codes,
	// seed auto-activation): none of them may key off the defaulted AppEnv
	// value, or a deployment that forgets APP_ENV=production would keep
	// them enabled.
	DevPasswordResetEnabled        bool
	AppHost                        string
	AppPort                        string
	AppURL                         string
	JWTSecret                      string
	AESSecret                      string
	InitialAdminUser               string
	InitialAdminPass               string
	RateLimitPerMinute             int
	MySQLDSN                       string
	DBAutoMigrate                  bool // Defaults to false: the versioned schema migrator is the single schema path.
	InitialDataSeedEnabled         bool
	FrontendURL                    string
	AlipaySandbox                  bool
	AlipayAppID                    string
	AlipayPrivateKey               string
	AlipayPublicKey                string
	AlipayNotifyURL                string
	AlipayReturnURL                string
	AIEnabled                      bool
	AIProvider                     string
	AIBaseURL                      string
	AIAPIKey                       string
	AIModel                        string
	AITimeoutSeconds               int
	OTPSendRateLimitPerIPPerMinute int
	// SMS provider: "" / "none" keeps the explicit-development fixed code
	// for acceptance and fails closed elsewhere; "aliyun_pnvs" uses Aliyun
	// PNVS hosted verification (platform preset signature/template, no
	// custom signature material). Partial PNVS config is a startup error.
	SMSProvider               string
	AliyunPNVSAccessKeyID     string
	AliyunPNVSAccessKeySecret string
	AliyunPNVSSignName        string
	AliyunPNVSTemplateCode    string
	AliyunPNVSSchemeName      string
	AliyunPNVSEndpoint        string
	SMSTimeoutSeconds         int
	TrustedProxies            []string
	// Observability: slow-request log threshold and the operator status
	// files summarized by the admin runtime-status endpoint. Paths only
	// locate whitelisted status summaries; contents are never returned raw.
	SlowRequestThresholdMS int
	OpsBackupManifestPath  string
	OpsRestoreDrillPath    string
	OpsHealthStatePath     string
	OpsAlertActivePath     string
	OpsFailsafeStatusPath  string
	// Wechat mini-program skeleton: empty until the operating subject lands
	// and a real AppID/secret exist. Empty means login/JSAPI stay disabled.
	WechatMPAppID     string
	WechatMPAppSecret string
	// Partner feedback (Z-2a): partner API key is stored only as its
	// SHA-256 hex digest. Empty disables the partner redeem endpoint.
	PartnerFeedbackPartnerID    string
	PartnerFeedbackAPIKeySHA256 string
	// Experience reward claim-token keys: version->Base64(32-byte key)
	// mapping plus current version. Never reuse AES_SECRET.
	ExperienceRewardTokenKeys          string
	ExperienceRewardTokenKeyCurrentVer int
}

func Load() (*Config, error) {
	_ = godotenv.Load()

	// DB_AUTO_MIGRATE defaults to false: the versioned schema migrator
	// (cmd/schema-migrate, internal/schema v1->v10) is the single schema
	// path. AutoMigrate is an explicit opt-in only (DB_AUTO_MIGRATE=true)
	// for throwaway local experiments, never for a shared or deployed DB.
	cfg := &Config{
		AppName:                            getEnv("APP_NAME", "SaaS Billing Platform"),
		AppEnv:                             getEnv("APP_ENV", "development"),
		DevPasswordResetEnabled:            strings.EqualFold(strings.TrimSpace(os.Getenv("APP_ENV")), "development"),
		AppHost:                            getEnv("APP_HOST", "0.0.0.0"),
		AppPort:                            getEnv("APP_PORT", "8080"),
		AppURL:                             getEnv("APP_URL", "http://localhost:8080"),
		JWTSecret:                          getEnv("JWT_SECRET", "replace-with-a-very-strong-secret"),
		AESSecret:                          getEnv("AES_SECRET", "0123456789abcdef0123456789abcdef"),
		InitialAdminUser:                   getEnv("INITIAL_ADMIN_USERNAME", "admin"),
		InitialAdminPass:                   getEnv("INITIAL_ADMIN_PASSWORD", ""),
		RateLimitPerMinute:                 getEnvAsInt("RATE_LIMIT_PER_MINUTE", 120),
		OTPSendRateLimitPerIPPerMinute:     getEnvAsInt("OTP_SEND_RATE_LIMIT_PER_IP_PER_MINUTE", DefaultOTPSendRateLimitPerIPPerMinute),
		SMSProvider:                        strings.ToLower(strings.TrimSpace(getEnv("SMS_PROVIDER", ""))),
		AliyunPNVSAccessKeyID:              strings.TrimSpace(getEnv("ALIYUN_PNVS_ACCESS_KEY_ID", "")),
		AliyunPNVSAccessKeySecret:          strings.TrimSpace(getEnv("ALIYUN_PNVS_ACCESS_KEY_SECRET", "")),
		AliyunPNVSSignName:                 strings.TrimSpace(getEnv("ALIYUN_PNVS_SIGN_NAME", "")),
		AliyunPNVSTemplateCode:             strings.TrimSpace(getEnv("ALIYUN_PNVS_TEMPLATE_CODE", "")),
		AliyunPNVSSchemeName:               strings.TrimSpace(getEnv("ALIYUN_PNVS_SCHEME_NAME", "")),
		AliyunPNVSEndpoint:                 strings.TrimSpace(getEnv("ALIYUN_PNVS_ENDPOINT", "dypnsapi.aliyuncs.com")),
		SMSTimeoutSeconds:                  getEnvAsInt("SMS_TIMEOUT_SECONDS", 10),
		TrustedProxies:                     parseTrustedProxyList(getEnv("TRUSTED_PROXIES", "")),
		MySQLDSN:                           getEnv("MYSQL_DSN", "root:123456@tcp(127.0.0.1:3306)/saas_billing?charset=utf8mb4&parseTime=True&loc=Local"),
		DBAutoMigrate:                      getEnvAsBool("DB_AUTO_MIGRATE", false),
		InitialDataSeedEnabled:             getEnvAsBool("INITIAL_DATA_SEED_ENABLED", true),
		FrontendURL:                        getEnv("FRONTEND_URL", "http://localhost:5173"),
		AlipaySandbox:                      getEnvAsBool("ALIPAY_SANDBOX", true),
		AlipayAppID:                        getEnv("ALIPAY_APP_ID", ""),
		AlipayPrivateKey:                   normalizePEM(getEnv("ALIPAY_APP_PRIVATE_KEY", "")),
		AlipayPublicKey:                    normalizePEM(getEnv("ALIPAY_PUBLIC_KEY", "")),
		AlipayNotifyURL:                    getEnv("ALIPAY_NOTIFY_URL", "http://localhost:8080/api/v1/payments/callback/alipay"),
		AlipayReturnURL:                    getEnv("ALIPAY_RETURN_URL", "http://localhost:5173/payment/return"),
		AIEnabled:                          getEnvAsBool("AI_ENABLED", false),
		AIProvider:                         getEnv("AI_PROVIDER", ""),
		AIBaseURL:                          strings.TrimRight(getEnv("AI_BASE_URL", ""), "/"),
		AIAPIKey:                           getEnv("AI_API_KEY", ""),
		AIModel:                            getEnv("AI_MODEL", "deepseek-chat"),
		AITimeoutSeconds:                   getEnvAsInt("AI_TIMEOUT_SECONDS", 45),
		SlowRequestThresholdMS:             getEnvAsInt("SLOW_REQUEST_THRESHOLD_MS", 1000),
		OpsBackupManifestPath:              getEnv("OPS_BACKUP_MANIFEST_PATH", "/var/backups/shangqing/backup-manifest-latest.txt"),
		OpsRestoreDrillPath:                getEnv("OPS_RESTORE_DRILL_PATH", "/var/lib/shangqing-ops/restore-drill-latest.txt"),
		OpsHealthStatePath:                 getEnv("OPS_HEALTH_STATE_PATH", "/var/lib/shangqing-ops/health-state"),
		OpsAlertActivePath:                 getEnv("OPS_ALERT_ACTIVE_PATH", "/var/lib/shangqing-ops/ALERT"),
		OpsFailsafeStatusPath:              getEnv("OPS_FAILSAFE_STATUS_PATH", "/var/lib/shangqing-ops/backup-failsafe-status"),
		WechatMPAppID:                      getEnv("WECHAT_MP_APP_ID", ""),
		WechatMPAppSecret:                  getEnv("WECHAT_MP_APP_SECRET", ""),
		PartnerFeedbackPartnerID:           strings.TrimSpace(getEnv("PARTNER_FEEDBACK_PARTNER_ID", "")),
		PartnerFeedbackAPIKeySHA256:        strings.ToLower(strings.TrimSpace(getEnv("PARTNER_FEEDBACK_API_KEY_SHA256", ""))),
		ExperienceRewardTokenKeys:          os.Getenv("EXPERIENCE_REWARD_TOKEN_KEYS"),
		ExperienceRewardTokenKeyCurrentVer: getEnvAsInt("EXPERIENCE_REWARD_TOKEN_KEY_CURRENT_VERSION", 0),
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

// Validate rejects unsafe production defaults and weak explicitly configured
// initial admin passwords. An empty initial password is handled by bootstrap:
// it is allowed for an existing installation but cannot create a new admin.
func (c *Config) Validate() error {
	if len(c.AESSecret) != 32 {
		return errors.New("AES_SECRET must be exactly 32 bytes")
	}
	if c.RateLimitPerMinute < 0 {
		return errors.New("RATE_LIMIT_PER_MINUTE must be at least 1")
	}
	if c.OTPSendRateLimitPerIPPerMinute < 1 {
		return errors.New("OTP_SEND_RATE_LIMIT_PER_IP_PER_MINUTE must be at least 1")
	}
	if err := c.validateSMS(); err != nil {
		return err
	}
	if err := c.validateRewardTokenKeys(); err != nil {
		return err
	}
	frontendURL, err := url.Parse(strings.TrimSpace(c.FrontendURL))
	if strings.TrimSpace(c.FrontendURL) != "" && (err != nil || frontendURL.Host == "" || frontendURL.User != nil || frontendURL.RawQuery != "" || frontendURL.Fragment != "" || (frontendURL.Scheme != "http" && frontendURL.Scheme != "https")) {
		return errors.New("FRONTEND_URL must be an explicit http(s) origin without credentials, query or fragment")
	}
	for _, proxy := range c.TrustedProxies {
		proxy = strings.TrimSpace(proxy)
		if strings.Contains(proxy, "/") {
			_, network, err := net.ParseCIDR(proxy)
			if err != nil {
				return fmt.Errorf("TRUSTED_PROXIES contains invalid IP/CIDR %q", proxy)
			}
			prefix, _ := network.Mask.Size()
			if prefix == 0 {
				return fmt.Errorf("TRUSTED_PROXIES must not contain wildcard CIDR %q", proxy)
			}
		} else if net.ParseIP(proxy) == nil {
			return fmt.Errorf("TRUSTED_PROXIES contains invalid IP/CIDR %q", proxy)
		}
	}
	initialAdminPass := strings.TrimSpace(c.InitialAdminPass)
	if initialAdminPass != "" && (len(initialAdminPass) < 12 || isPlaceholderValue(initialAdminPass)) {
		return errors.New("INITIAL_ADMIN_PASSWORD must be a non-placeholder password of at least 12 characters when creating an initial admin account")
	}

	if c.DevPasswordResetEnabled {
		return nil
	}

	// Non-development (including an omitted APP_ENV, which defaults AppEnv
	// to "development" without enabling development capabilities) fails
	// closed: the versioned schema migrator is the only schema path, so
	// app-side AutoMigrate is a throwaway-local-database option only.
	if c.DBAutoMigrate {
		return errors.New("unsafe production configuration: DB_AUTO_MIGRATE must be false outside explicit development; use the versioned schema migrator")
	}
	if len(c.JWTSecret) < 32 || isPlaceholderValue(c.JWTSecret) || c.JWTSecret == "replace-with-a-very-strong-secret" {
		return errors.New("unsafe production configuration: JWT_SECRET must be a non-placeholder secret of at least 32 characters")
	}
	if isPlaceholderValue(c.AESSecret) || c.AESSecret == "0123456789abcdef0123456789abcdef" {
		return errors.New("unsafe production configuration: AES_SECRET must be a non-placeholder 32-byte secret")
	}
	dsn := strings.ToLower(c.MySQLDSN)
	if strings.TrimSpace(c.MySQLDSN) == "" || strings.Contains(dsn, "root:123456@") || isPlaceholderValue(c.MySQLDSN) {
		return errors.New("unsafe production configuration: MYSQL_DSN must be explicitly configured without the local default credentials")
	}

	return nil
}

// validateSMS fails closed on unknown providers and partial PNVS config so
// a half-configured deployment can never pretend a code was sent.
func (c *Config) validateSMS() error {
	switch strings.ToLower(strings.TrimSpace(c.SMSProvider)) {
	case "", "none", "mock":
		return nil
	case "aliyun_pnvs":
		missing := []string{}
		if strings.TrimSpace(c.AliyunPNVSAccessKeyID) == "" || isPlaceholderValue(c.AliyunPNVSAccessKeyID) {
			missing = append(missing, "ALIYUN_PNVS_ACCESS_KEY_ID")
		}
		if strings.TrimSpace(c.AliyunPNVSAccessKeySecret) == "" || isPlaceholderValue(c.AliyunPNVSAccessKeySecret) {
			missing = append(missing, "ALIYUN_PNVS_ACCESS_KEY_SECRET")
		}
		if strings.TrimSpace(c.AliyunPNVSSignName) == "" {
			missing = append(missing, "ALIYUN_PNVS_SIGN_NAME")
		}
		if strings.TrimSpace(c.AliyunPNVSTemplateCode) == "" {
			missing = append(missing, "ALIYUN_PNVS_TEMPLATE_CODE")
		}
		if len(missing) > 0 {
			return fmt.Errorf("SMS_PROVIDER=aliyun_pnvs but missing %s", strings.Join(missing, ", "))
		}
		if c.SMSTimeoutSeconds < 1 || c.SMSTimeoutSeconds > 60 {
			return errors.New("SMS_TIMEOUT_SECONDS must be between 1 and 60")
		}
		endpoint := strings.TrimSpace(c.AliyunPNVSEndpoint)
		if endpoint == "" || strings.Contains(endpoint, "://") || strings.Contains(endpoint, "/") {
			return errors.New("ALIYUN_PNVS_ENDPOINT must be a bare host name")
		}
		return nil
	default:
		return fmt.Errorf("unsupported SMS_PROVIDER %q (use none or aliyun_pnvs)", c.SMSProvider)
	}
}

func isPlaceholderValue(value string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	for _, marker := range []string{"replace-with", "your-", "change-me", "changeme", "placeholder"} {
		if strings.Contains(value, marker) {
			return true
		}
	}
	return false
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func getEnvAsInt(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}

	num, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}

	return num
}

func parseTrustedProxyList(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	var proxies []string
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			proxies = append(proxies, item)
		}
	}
	return proxies
}

func getEnvAsBool(key string, fallback bool) bool {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}

	switch value {
	case "1", "true", "TRUE", "True", "yes", "YES":
		return true
	case "0", "false", "FALSE", "False", "no", "NO":
		return false
	default:
		return fallback
	}
}

func normalizePEM(value string) string {
	return strings.ReplaceAll(value, "\\n", "\n")
}

// validateRewardTokenKeys checks only the configured mapping itself at
// startup. Historical ciphertext versions missing from the mapping are
// checked after DB connection and only disable credential recovery for
// that version. Outside explicit development the mapping is required.
func (c *Config) validateRewardTokenKeys() error {
	if strings.TrimSpace(c.ExperienceRewardTokenKeys) == "" && c.ExperienceRewardTokenKeyCurrentVer == 0 {
		if c.DevPasswordResetEnabled {
			return nil
		}
		return errors.New("unsafe production configuration: EXPERIENCE_REWARD_TOKEN_KEYS and EXPERIENCE_REWARD_TOKEN_KEY_CURRENT_VERSION are required")
	}
	_, err := utils.ParseRewardTokenKeys(c.ExperienceRewardTokenKeys, c.ExperienceRewardTokenKeyCurrentVer)
	return err
}
