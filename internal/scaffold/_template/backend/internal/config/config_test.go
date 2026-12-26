package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadDotEnvLoadsValues(t *testing.T) {
	const key = "CONFIG_TEST_DOTENV_VALUE"

	original, existed := os.LookupEnv(key)
	if err := os.Unsetenv(key); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if existed {
			_ = os.Setenv(key, original)
			return
		}

		_ = os.Unsetenv(key)
	})

	filename := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(filename, []byte(key+"=from-dotenv\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := loadDotEnv(filename); err != nil {
		t.Fatal(err)
	}

	if got := os.Getenv(key); got != "from-dotenv" {
		t.Fatalf("%s = %q, want %q", key, got, "from-dotenv")
	}
}

func TestLoadDotEnvDoesNotOverrideEnvironment(t *testing.T) {
	const key = "CONFIG_TEST_DOTENV_PRECEDENCE"
	t.Setenv(key, "from-environment")

	filename := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(filename, []byte(key+"=from-dotenv\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := loadDotEnv(filename); err != nil {
		t.Fatal(err)
	}

	if got := os.Getenv(key); got != "from-environment" {
		t.Fatalf("%s = %q, want %q", key, got, "from-environment")
	}
}

func TestLoadDotEnvAllowsMissingFile(t *testing.T) {
	if err := loadDotEnv(filepath.Join(t.TempDir(), "missing.env")); err != nil {
		t.Fatalf("load missing dotenv file: %v", err)
	}
}

func TestLoadUsesDotEnvAndEnvironmentPrecedence(t *testing.T) {
	const redisPasswordKey = "REDIS_PASSWORD"

	originalRedisPassword, existed := os.LookupEnv(redisPasswordKey)
	if err := os.Unsetenv(redisPasswordKey); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if existed {
			_ = os.Setenv(redisPasswordKey, originalRedisPassword)
			return
		}

		_ = os.Unsetenv(redisPasswordKey)
	})
	t.Setenv("DATABASE_PASSWORD", "from-environment")

	directory := t.TempDir()
	if err := os.Mkdir(filepath.Join(directory, "configs"), 0o755); err != nil {
		t.Fatal(err)
	}

	configFile := `
app:
  port: 8080
  environment: development
database:
  host: db
  port: 3306
  user: app
  password: from-yaml
  name: app
redis:
  address: redis:6379
queue:
  queues:
    default: 1
`
	if err := os.WriteFile(filepath.Join(directory, "configs", "config.yaml"), []byte(configFile), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(
		filepath.Join(directory, ".env"),
		[]byte("DATABASE_PASSWORD=from-dotenv\nREDIS_PASSWORD=redis-from-dotenv\n"),
		0o600,
	); err != nil {
		t.Fatal(err)
	}

	originalDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	if err := os.Chdir(directory); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.Chdir(originalDirectory) })

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Database.Password != "from-environment" {
		t.Fatalf("database password = %q, want environment value", cfg.Database.Password)
	}

	if cfg.Redis.Password != "redis-from-dotenv" {
		t.Fatalf("redis password = %q, want dotenv value", cfg.Redis.Password)
	}
}

func TestNormalizeQueueConfigDefaultsToDatabase(t *testing.T) {
	cfg := QueueConfig{}
	if err := normalizeQueueConfig(&cfg); err != nil {
		t.Fatal(err)
	}

	if cfg.Driver != QueueDriverDatabase {
		t.Fatalf("driver = %q, want %q", cfg.Driver, QueueDriverDatabase)
	}

	if cfg.Concurrency != 1 || cfg.ShutdownSeconds != 30 {
		t.Fatalf("unexpected worker defaults: %+v", cfg)
	}

	if cfg.Database.PollIntervalMilliseconds != 500 || cfg.Database.ReservationSeconds != 60 {
		t.Fatalf("unexpected database queue defaults: %+v", cfg.Database)
	}
}

func TestNormalizeQueueConfigKeepsDatabaseDriver(t *testing.T) {
	cfg := QueueConfig{Driver: QueueDriverDatabase}
	if err := normalizeQueueConfig(&cfg); err != nil {
		t.Fatal(err)
	}

	if cfg.Driver != QueueDriverDatabase {
		t.Fatalf("driver = %q, want %q", cfg.Driver, QueueDriverDatabase)
	}
}

func TestNormalizeQueueConfigRejectsUnknownDriver(t *testing.T) {
	cfg := QueueConfig{Driver: "sqs"}
	if err := normalizeQueueConfig(&cfg); err == nil {
		t.Fatal("expected unsupported driver error")
	}
}

func TestNormalizeMailConfigDefaults(t *testing.T) {
	cfg := MailConfig{}
	if err := normalizeMailConfig(&cfg); err != nil {
		t.Fatal(err)
	}

	if cfg.Host != "localhost" || cfg.Port != 1025 || cfg.Encryption != MailEncryptionNone {
		t.Fatalf("unexpected SMTP defaults: %+v", cfg)
	}

	if cfg.FromAddress != "hello@example.com" || cfg.FromName == "" {
		t.Fatalf("unexpected sender defaults: %+v", cfg)
	}
}

func TestNormalizeMailConfigRejectsInvalidValues(t *testing.T) {
	if err := normalizeMailConfig(&MailConfig{Encryption: "ssl"}); err == nil {
		t.Fatal("expected unsupported encryption error")
	}

	if err := normalizeMailConfig(&MailConfig{FromAddress: "not-an-email"}); err == nil {
		t.Fatal("expected invalid from address error")
	}
}

func TestNormalizeLoggingConfigDefaults(t *testing.T) {
	cfg := LoggingConfig{}
	if err := normalizeLoggingConfig(&cfg); err != nil {
		t.Fatal(err)
	}

	if cfg.Level != "info" || cfg.File != "" || cfg.MaxSizeMB != 50 || cfg.MaxBackups != 5 || cfg.MaxAgeDays != 7 {
		t.Fatalf("unexpected logging defaults: %+v", cfg)
	}

	invalid := []struct {
		name string
		cfg  LoggingConfig
	}{
		{name: "unknown level", cfg: LoggingConfig{Level: "trace"}},
		{name: "negative max size", cfg: LoggingConfig{MaxSizeMB: -1}},
		{name: "negative max backups", cfg: LoggingConfig{MaxBackups: -1}},
		{name: "negative max age", cfg: LoggingConfig{MaxAgeDays: -1}},
	}

	for _, test := range invalid {
		t.Run(test.name, func(t *testing.T) {
			cfg := test.cfg
			if err := normalizeLoggingConfig(&cfg); err == nil {
				t.Fatalf("expected validation error for %+v", cfg)
			}
		})
	}
}

func TestNormalizeAuthConfigRejectsUnsafeProductionSecrets(t *testing.T) {
	tests := []AuthConfig{
		{JWTAccessSecret: "short", JWTRefreshSecret: "also-short"},
		{JWTAccessSecret: "same-secret-that-is-at-least-32-bytes", JWTRefreshSecret: "same-secret-that-is-at-least-32-bytes"},
		{JWTAccessSecret: "super-secret-access-key-change-me", JWTRefreshSecret: "different-secret-that-is-at-least-32"},
		{JWTAccessSecret: "local-access-secret-change-me", JWTRefreshSecret: "local-refresh-secret-change-me-too"},
	}

	if err := normalizeAuthConfig("staging", &AuthConfig{}); err == nil {
		t.Fatal("expected non-development environment to reject unsafe secrets")
	}

	for _, auth := range tests {
		auth.FrontendURL = "https://app.example.com"

		if err := normalizeAuthConfig("production", &auth); err == nil {
			t.Fatalf("expected rejection for %+v", auth)
		}
	}
}

func TestNormalizeAuthConfigDefaults(t *testing.T) {
	app := AppConfig{}
	if err := normalizeAppConfig(&app); err != nil {
		t.Fatal(err)
	}

	auth := AuthConfig{}
	if err := normalizeAuthConfig(app.Environment, &auth); err != nil {
		t.Fatal(err)
	}

	if app.Environment != "development" || auth.Issuer == "" || auth.Audience == "" ||
		auth.FrontendURL != defaultFrontendURL || auth.CookieSecure ||
		auth.VerificationTTLHours != 24 || auth.AccessTTLMinutes != 15 || auth.RefreshTTLHours != 168 {
		t.Fatalf("unexpected defaults: app=%+v auth=%+v", app, auth)
	}
}

func TestNormalizeAuthConfigPreservesBootstrapEmailKey(t *testing.T) {
	auth := AuthConfig{BootstrapAdminEmail: " \u1C89@EXAMPLE.COM "}

	if err := normalizeAuthConfig("development", &auth); err != nil {
		t.Fatal(err)
	}

	if auth.BootstrapAdminEmail != "\u1C89@example.com" {
		t.Fatalf("bootstrap admin email = %q", auth.BootstrapAdminEmail)
	}
}

func TestNormalizeAuthConfigForcesSecureCookiesInProduction(t *testing.T) {
	auth := AuthConfig{
		FrontendURL:      "https://app.example.com/",
		JWTAccessSecret:  "access-secret-that-is-at-least-32-bytes",
		JWTRefreshSecret: "refresh-secret-that-is-at-least-32-bytes",
	}
	if err := normalizeAuthConfig("production", &auth); err != nil {
		t.Fatal(err)
	}

	if !auth.CookieSecure || auth.FrontendURL != "https://app.example.com" {
		t.Fatalf("unexpected production session settings: %+v", auth)
	}
}

func TestNormalizeFrontendURLRejectsUnsafeValues(t *testing.T) {
	tests := []struct {
		name        string
		environment string
		value       string
		wantErr     bool
	}{
		{"production requires a value", "production", "", true},
		{"production requires https", "production", "http://app.example.com", true},
		{"production allows a local smoke test", "production", "http://localhost:8088", false},
		{"development allows http", "development", "http://192.168.1.10:3000", false},
		{"relative URL", "development", "app.example.com", true},
		{"unsupported scheme", "development", "javascript:alert(1)", true},
		{"path", "development", "https://app.example.com/app", true},
		{"credentials", "development", "https://user:pass@app.example.com", true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := normalizeFrontendURL(test.environment, test.value); (err != nil) != test.wantErr {
				t.Fatalf("error = %v, want error %t", err, test.wantErr)
			}
		})
	}
}

func TestNormalizeAppConfigParsesTrustedProxyRanges(t *testing.T) {
	app := AppConfig{TrustedProxyRanges: " 10.0.0.0/8, ,172.16.5.0/12"}
	if err := normalizeAppConfig(&app); err != nil {
		t.Fatal(err)
	}

	if len(app.TrustedProxies) != 2 || app.TrustedProxies[1].String() != "172.16.0.0/12" {
		t.Fatalf("trusted proxies = %v", app.TrustedProxies)
	}

	invalid := AppConfig{TrustedProxyRanges: "10.0.0.1"}
	if err := normalizeAppConfig(&invalid); err == nil {
		t.Fatal("expected an address without a prefix length to be rejected")
	}
}

func TestValidateConfigRequiresProductionDatabasePassword(t *testing.T) {
	cfg := Config{
		App:      AppConfig{Port: "8080", Environment: "production"},
		Database: DatabaseConfig{Host: "db", Port: 3306, User: "app", Name: "app"},
		Redis:    RedisConfig{Address: "redis:6379"},
		Queue:    QueueConfig{Queues: map[string]int{"default": 1}},
	}

	err := validateConfig(&cfg)
	if err == nil || !strings.Contains(err.Error(), "DATABASE_PASSWORD") {
		t.Fatalf("error = %v, want missing DATABASE_PASSWORD error", err)
	}
}

func TestProductionSecretErrorsDoNotExposeValues(t *testing.T) {
	const secret = "placeholder-secret-value-that-must-not-leak"

	auth := AuthConfig{
		FrontendURL:      "https://app.example.com",
		JWTAccessSecret:  secret,
		JWTRefreshSecret: "valid-refresh-secret-that-is-long-enough",
	}

	err := normalizeAuthConfig("production", &auth)
	if err == nil {
		t.Fatal("expected unsafe production secret error")
	}

	if strings.Contains(err.Error(), secret) {
		t.Fatal("validation error exposed a secret value")
	}
}

func TestNormalizeDatabaseConfigDefaultsAndValidation(t *testing.T) {
	cfg := DatabaseConfig{}
	if err := normalizeDatabaseConfig(&cfg); err != nil {
		t.Fatal(err)
	}

	if cfg.MaxOpenConns != 20 || cfg.MaxIdleConns != 20 || cfg.ConnMaxLifetime != 5*time.Minute || cfg.ConnMaxIdleTime != time.Minute {
		t.Fatalf("unexpected database pool defaults: %+v", cfg)
	}

	capped := DatabaseConfig{MaxOpenConns: 10, ConnMaxLifetime: 30 * time.Second}
	if err := normalizeDatabaseConfig(&capped); err != nil {
		t.Fatal(err)
	}

	if capped.MaxIdleConns != 10 || capped.ConnMaxIdleTime != 30*time.Second {
		t.Fatalf("expected idle defaults capped to max limits: %+v", capped)
	}

	invalid := []struct {
		name string
		cfg  DatabaseConfig
	}{
		{name: "negative max open", cfg: DatabaseConfig{MaxOpenConns: -1}},
		{name: "negative max idle", cfg: DatabaseConfig{MaxIdleConns: -1}},
		{name: "idle exceeds open", cfg: DatabaseConfig{MaxOpenConns: 10, MaxIdleConns: 11}},
		{name: "negative lifetime", cfg: DatabaseConfig{ConnMaxLifetime: -time.Second}},
		{name: "negative idle time", cfg: DatabaseConfig{ConnMaxIdleTime: -time.Second}},
		{name: "idle time exceeds lifetime", cfg: DatabaseConfig{ConnMaxLifetime: time.Minute, ConnMaxIdleTime: 2 * time.Minute}},
	}

	for _, test := range invalid {
		t.Run(test.name, func(t *testing.T) {
			cfg := test.cfg
			if err := normalizeDatabaseConfig(&cfg); err == nil {
				t.Fatalf("expected validation error for %+v", cfg)
			}
		})
	}
}

func TestLoadOverridesDatabasePoolFromEnvironment(t *testing.T) {
	t.Setenv("DATABASE_MAX_OPEN_CONNS", "32")
	t.Setenv("DATABASE_MAX_IDLE_CONNS", "16")
	t.Setenv("DATABASE_CONN_MAX_LIFETIME", "10m")
	t.Setenv("DATABASE_CONN_MAX_IDLE_TIME", "2m")

	directory := t.TempDir()
	if err := os.Mkdir(filepath.Join(directory, "configs"), 0o755); err != nil {
		t.Fatal(err)
	}

	configFile := `
app:
  port: 8080
  environment: development
database:
  host: db
  port: 3306
  user: app
  password: secret
  name: app
queue:
  queues:
    default: 1
`
	if err := os.WriteFile(filepath.Join(directory, "configs", "config.yaml"), []byte(configFile), 0o600); err != nil {
		t.Fatal(err)
	}

	originalDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	if err := os.Chdir(directory); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.Chdir(originalDirectory) })

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Database.MaxOpenConns != 32 || cfg.Database.MaxIdleConns != 16 ||
		cfg.Database.ConnMaxLifetime != 10*time.Minute || cfg.Database.ConnMaxIdleTime != 2*time.Minute {
		t.Fatalf("unexpected database pool config: %+v", cfg.Database)
	}
}
