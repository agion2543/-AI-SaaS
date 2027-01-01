package config

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestValidateAllowsDevelopmentDefaults(t *testing.T) {
	cfg := &Config{
		AppEnv:                         "development",
		DevPasswordResetEnabled:        true,
		JWTSecret:                      "replace-with-a-very-strong-secret",
		AESSecret:                      "0123456789abcdef0123456789abcdef",
		MySQLDSN:                       "root:123456@tcp(127.0.0.1:3306)/saas_billing",
		OTPSendRateLimitPerIPPerMinute: DefaultOTPSendRateLimitPerIPPerMinute,
	}

	if err := cfg.Validate(); err != nil {
		t.Fatalf("development defaults should remain available: %v", err)
	}
}

func TestValidateRequiresExactly32AESSecretBytesInEveryEnvironment(t *testing.T) {
	for _, size := range []int{0, 31, 32, 33, 64} {
		t.Run(strconv.Itoa(size), func(t *testing.T) {
			cfg := &Config{
				AppEnv:                         "development",
				DevPasswordResetEnabled:        true,
				AESSecret:                      strings.Repeat("a", size),
				OTPSendRateLimitPerIPPerMinute: DefaultOTPSendRateLimitPerIPPerMinute,
			}
			err := cfg.Validate()
			if size == 32 && err != nil {
				t.Fatalf("exactly 32 AES bytes should be accepted in development: %v", err)
			}
			if size != 32 && err == nil {
				t.Fatalf("%d AES bytes should be rejected", size)
			}
		})
	}
}

func TestLoadDoesNotSupplyAnInitialAdminPassword(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("INITIAL_ADMIN_PASSWORD", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load without an initial admin password: %v", err)
	}
	if cfg.InitialAdminPass != "" {
		t.Fatal("Load supplied an initial admin password when none was configured")
	}
	if !cfg.DevPasswordResetEnabled {
		t.Fatal("explicit APP_ENV=development should enable the development-only reset route")
	}
}

func TestLoadAllowsOmittedInitialAdminPasswordInDevelopment(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	previous, wasSet := os.LookupEnv("INITIAL_ADMIN_PASSWORD")
	if err := os.Unsetenv("INITIAL_ADMIN_PASSWORD"); err != nil {
		t.Fatalf("unset INITIAL_ADMIN_PASSWORD: %v", err)
	}
	t.Cleanup(func() {
		if wasSet {
			if err := os.Setenv("INITIAL_ADMIN_PASSWORD", previous); err != nil {
				t.Errorf("restore INITIAL_ADMIN_PASSWORD: %v", err)
			}
		} else if err := os.Unsetenv("INITIAL_ADMIN_PASSWORD"); err != nil {
			t.Errorf("restore absent INITIAL_ADMIN_PASSWORD: %v", err)
		}
	})

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load without INITIAL_ADMIN_PASSWORD in development: %v", err)
	}
	if cfg.InitialAdminPass != "" {
		t.Fatal("Load supplied an initial admin password when the variable was omitted")
	}
}

func TestLoadFailsClosedWhenAppEnvOmittedWithDefaultSecrets(t *testing.T) {
	t.Setenv("APP_ENV", "")
	t.Setenv("AES_SECRET", "0123456789abcdef0123456789abcdef")
	t.Setenv("TRUSTED_PROXIES", "")
	t.Setenv("OTP_SEND_RATE_LIMIT_PER_IP_PER_MINUTE", "10")
	t.Setenv("INITIAL_ADMIN_PASSWORD", "")

	if _, err := Load(); err == nil {
		t.Fatal("omitted APP_ENV with default secrets must fail closed")
	}
}

func TestLoadOTPSendRateLimitDefaultsAndCanBeConfigured(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("OTP_SEND_RATE_LIMIT_PER_IP_PER_MINUTE", "")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load with default OTP send IP limit: %v", err)
	}
	if cfg.OTPSendRateLimitPerIPPerMinute != DefaultOTPSendRateLimitPerIPPerMinute {
		t.Fatalf("default OTP send IP limit=%d, want %d", cfg.OTPSendRateLimitPerIPPerMinute, DefaultOTPSendRateLimitPerIPPerMinute)
	}

	t.Setenv("OTP_SEND_RATE_LIMIT_PER_IP_PER_MINUTE", "7")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load with configured OTP send IP limit: %v", err)
	}
	if cfg.OTPSendRateLimitPerIPPerMinute != 7 {
		t.Fatalf("configured OTP send IP limit=%d, want 7", cfg.OTPSendRateLimitPerIPPerMinute)
	}
}

func TestValidateRejectsNonPositiveOTPSendRateLimit(t *testing.T) {
	for _, value := range []int{0, -1} {
		cfg := &Config{AppEnv: "development", DevPasswordResetEnabled: true, AESSecret: "0123456789abcdef0123456789abcdef", OTPSendRateLimitPerIPPerMinute: value}
		if err := cfg.Validate(); err == nil {
			t.Errorf("OTP send IP limit %d must be rejected", value)
		}
	}
}

func TestLoadTrustedProxiesDefaultsDisabledAndParsesList(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("TRUSTED_PROXIES", "")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load with no trusted proxies: %v", err)
	}
	if len(cfg.TrustedProxies) != 0 {
		t.Fatalf("trusted proxies must default to empty; got %v", cfg.TrustedProxies)
	}

	t.Setenv("TRUSTED_PROXIES", "10.24.0.0/16, 2001:db8::5, ,")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load with configured trusted proxies: %v", err)
	}
	want := []string{"10.24.0.0/16", "2001:db8::5"}
	if len(cfg.TrustedProxies) != len(want) || cfg.TrustedProxies[0] != want[0] || cfg.TrustedProxies[1] != want[1] {
		t.Fatalf("trusted proxies=%v, want %v", cfg.TrustedProxies, want)
	}
}

func TestValidateRejectsInvalidOrWildcardTrustedProxies(t *testing.T) {
	for _, proxy := range []string{"not-an-ip", "10.24.0.0/99", "0.0.0.0/0", "::/0"} {
		t.Run(proxy, func(t *testing.T) {
			cfg := &Config{
				AppEnv:                         "development",
				DevPasswordResetEnabled:        true,
				AESSecret:                      "0123456789abcdef0123456789abcdef",
				OTPSendRateLimitPerIPPerMinute: DefaultOTPSendRateLimitPerIPPerMinute,
				TrustedProxies:                 []string{proxy},
			}
			if err := cfg.Validate(); err == nil {
				t.Fatalf("invalid or wildcard trusted proxy %q must be rejected", proxy)
			}
		})
	}
}

func TestLoadDBAutoMigrateDefaultsDisabledAndCanBeEnabled(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("DB_AUTO_MIGRATE", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load with default DB_AUTO_MIGRATE: %v", err)
	}
	if cfg.DBAutoMigrate {
		t.Fatal("DB_AUTO_MIGRATE should default to false: the versioned schema migrator is the single schema path")
	}

	t.Setenv("DB_AUTO_MIGRATE", "true")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load with DB_AUTO_MIGRATE=true: %v", err)
	}
	if !cfg.DBAutoMigrate {
		t.Fatal("DB_AUTO_MIGRATE=true should enable app-side AutoMigrate")
	}
}

func TestLoadInitialDataSeedEnabledDefaultsTrueAndCanBeDisabled(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("INITIAL_DATA_SEED_ENABLED", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load with default INITIAL_DATA_SEED_ENABLED: %v", err)
	}
	if !cfg.InitialDataSeedEnabled {
		t.Fatal("INITIAL_DATA_SEED_ENABLED should default to true to preserve initial-install behavior")
	}

	t.Setenv("INITIAL_DATA_SEED_ENABLED", "false")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load with INITIAL_DATA_SEED_ENABLED=false: %v", err)
	}
	if cfg.InitialDataSeedEnabled {
		t.Fatal("INITIAL_DATA_SEED_ENABLED=false should disable startup seed writes")
	}
}

func TestValidateProductionRejectsUnsafeConfiguration(t *testing.T) {
	base := validProductionConfig()
	tests := []struct {
		name   string
		mutate func(*Config)
	}{
		{"default JWT secret", func(c *Config) { c.JWTSecret = "replace-with-a-very-strong-secret" }},
		{"short JWT secret", func(c *Config) { c.JWTSecret = "short-secret" }},
		{"deployment guide JWT placeholder", func(c *Config) { c.JWTSecret = "replace-with-a-long-random-jwt-secret" }},
		{"default AES secret", func(c *Config) { c.AESSecret = "0123456789abcdef0123456789abcdef" }},
		{"wrong length AES secret", func(c *Config) { c.AESSecret = "too-short" }},
		{"32-byte placeholder AES secret", func(c *Config) { c.AESSecret = "replace-with-placeholder-aes-key" }},
		{"deployment guide AES placeholder length", func(c *Config) { c.AESSecret = "replace-with-a-32-byte-random-key" }},
		{"weak admin password", func(c *Config) { c.InitialAdminPass = "short" }},
		{"example initial admin placeholder", func(c *Config) { c.InitialAdminPass = "replace-with-a-strong-initial-admin-password" }},
		{"default database credentials", func(c *Config) { c.MySQLDSN = "root:123456@tcp(mysql:3306)/saas_billing" }},
		{"deployment guide database password placeholder", func(c *Config) {
			c.MySQLDSN = "saas_user:replace-with-a-strong-db-password@tcp(mysql:3306)/saas_billing?charset=utf8mb4&parseTime=true&loc=Local"
		}},
		{"app-side AutoMigrate outside development", func(c *Config) { c.DBAutoMigrate = true }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := *base
			tc.mutate(&cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatal("expected unsafe production configuration to be rejected")
			}
		})
	}
}

func TestValidateRejectsAutoMigrateWhenAppEnvOnlyDefaultedToDevelopment(t *testing.T) {
	cfg := validProductionConfig()
	// Load defaults AppEnv to "development" when APP_ENV is omitted, but
	// DevPasswordResetEnabled stays false; production guards must key off
	// the explicit-development signal, not the defaulted string.
	cfg.AppEnv = "development"
	cfg.DevPasswordResetEnabled = false
	cfg.DBAutoMigrate = true
	if err := cfg.Validate(); err == nil {
		t.Fatal("DB_AUTO_MIGRATE must be rejected when APP_ENV was not explicitly development")
	}
}

func TestValidateProductionAcceptsConfiguredSecrets(t *testing.T) {
	if err := validProductionConfig().Validate(); err != nil {
		t.Fatalf("valid production configuration was rejected: %v", err)
	}
}

func TestValidateProductionSecretByteLengthBoundaries(t *testing.T) {
	tests := []struct {
		name     string
		jwtBytes int
		aesBytes int
		wantErr  bool
	}{
		{name: "minimum valid lengths", jwtBytes: 32, aesBytes: 32},
		{name: "JWT one byte short", jwtBytes: 31, aesBytes: 32, wantErr: true},
		{name: "AES one byte short", jwtBytes: 32, aesBytes: 31, wantErr: true},
		{name: "AES one byte long", jwtBytes: 32, aesBytes: 33, wantErr: true},
		{name: "AES 64-byte hex encoding", jwtBytes: 32, aesBytes: 64, wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := validProductionConfig()
			cfg.JWTSecret = strings.Repeat("j", tc.jwtBytes)
			cfg.AESSecret = strings.Repeat("a", tc.aesBytes)
			err := cfg.Validate()
			if tc.wantErr && err == nil {
				t.Fatal("expected production configuration to reject out-of-bound secret length")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("valid boundary secret lengths were rejected: %v", err)
			}
		})
	}
}

func TestValidateProductionAllowsMissingInitialPasswordUntilBootstrap(t *testing.T) {
	cfg := validProductionConfig()
	cfg.InitialAdminPass = ""
	if err := cfg.Validate(); err != nil {
		t.Fatalf("production config without an initial password should reach bootstrap: %v", err)
	}
}

func validProductionConfig() *Config {
	return &Config{
		AppEnv:                             "production",
		JWTSecret:                          "generated-jwt-secret-with-at-least-32-characters-2026",
		AESSecret:                          "1234567890abcdef0123456789abcdef",
		InitialAdminPass:                   "distinct-Strong-Admin-Password-2026!",
		MySQLDSN:                           "saas_user:randomized-database-password@tcp(mysql:3306)/saas_billing?charset=utf8mb4",
		OTPSendRateLimitPerIPPerMinute:     DefaultOTPSendRateLimitPerIPPerMinute,
		ExperienceRewardTokenKeys:          "1:AQIDBAUGBwgJCgsMDQ4PEBESExQVFhcYGRobHB0eHyA=",
		ExperienceRewardTokenKeyCurrentVer: 1,
	}
}

func TestPlaceholderDetectionIsCaseInsensitiveAndTrimsWhitespace(t *testing.T) {
	if !isPlaceholderValue("  Replace-With-a-random-secret  ") {
		t.Fatal("expected placeholder marker to be detected")
	}
	if isPlaceholderValue(strings.Repeat("a", 40)) {
		t.Fatal("unexpectedly detected an ordinary secret as a placeholder")
	}
}

func TestValidateSMSProviderConfig(t *testing.T) {
	base := func() *Config {
		return &Config{
			AppEnv: "development", DevPasswordResetEnabled: true,
			AESSecret:                      strings.Repeat("a", 32),
			OTPSendRateLimitPerIPPerMinute: DefaultOTPSendRateLimitPerIPPerMinute,
		}
	}
	if err := base().Validate(); err != nil {
		t.Fatalf("no SMS provider should stay valid (dev fixed code): %v", err)
	}
	partial := base()
	partial.SMSProvider = "aliyun_pnvs"
	partial.AliyunPNVSAccessKeyID = "test-id"
	if err := partial.Validate(); err == nil || !strings.Contains(err.Error(), "ALIYUN_PNVS_ACCESS_KEY_SECRET") {
		t.Fatalf("partial PNVS config must fail explicitly, got %v", err)
	}
	full := base()
	full.SMSProvider = "aliyun_pnvs"
	full.AliyunPNVSAccessKeyID = "test-id"
	full.AliyunPNVSAccessKeySecret = "test-secret"
	full.AliyunPNVSSignName = "preset-sign"
	full.AliyunPNVSTemplateCode = "100001"
	full.AliyunPNVSEndpoint = "dypnsapi.aliyuncs.com"
	full.SMSTimeoutSeconds = 10
	if err := full.Validate(); err != nil {
		t.Fatalf("full PNVS config should validate: %v", err)
	}
	unknown := base()
	unknown.SMSProvider = "carrier-pigeon"
	if err := unknown.Validate(); err == nil {
		t.Fatal("unknown SMS provider must be rejected")
	}
}

func TestValidateRewardTokenKeysRequiredInProduction(t *testing.T) {
	cfg := validProductionConfig()
	cfg.ExperienceRewardTokenKeys = ""
	cfg.ExperienceRewardTokenKeyCurrentVer = 0
	if err := cfg.Validate(); err == nil {
		t.Fatal("production without reward token keys accepted")
	}
	cfg = validProductionConfig()
	cfg.ExperienceRewardTokenKeys = "1:not-base64!!"
	if err := cfg.Validate(); err == nil {
		t.Fatal("malformed reward token keys accepted")
	}
}
