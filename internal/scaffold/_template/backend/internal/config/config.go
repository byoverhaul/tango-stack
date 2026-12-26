package config

import (
	"errors"
	"fmt"
	"net"
	stdmail "net/mail"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"github.com/spf13/viper"

	"__TANGO_MODULE__/internal/user"
)

const (
	QueueDriverDatabase = "database"
	QueueDriverRedis    = "redis"

	MailEncryptionNone     = "none"
	MailEncryptionStartTLS = "starttls"
	MailEncryptionTLS      = "tls"

	defaultDatabaseMaxOpenConns    = 20
	defaultDatabaseMaxIdleConns    = 20
	defaultDatabaseConnMaxLifetime = 5 * time.Minute
	defaultDatabaseConnMaxIdleTime = 1 * time.Minute

	defaultFrontendURL = "http://localhost:3000"

	defaultLoggingMaxSizeMB  = 50
	defaultLoggingMaxBackups = 5
	defaultLoggingMaxAgeDays = 7
)

type AppConfig struct {
	Port               string         `mapstructure:"port"`
	Environment        string         `mapstructure:"environment"`
	TrustedProxyRanges string         `mapstructure:"trusted_proxy_ranges"`
	TrustedProxies     []netip.Prefix `mapstructure:"-"`
}

type DatabaseConfig struct {
	Host            string        `mapstructure:"host"`
	Port            int           `mapstructure:"port"`
	User            string        `mapstructure:"user"`
	Password        string        `mapstructure:"password"`
	Name            string        `mapstructure:"name"`
	MaxOpenConns    int           `mapstructure:"max_open_conns"`
	MaxIdleConns    int           `mapstructure:"max_idle_conns"`
	ConnMaxLifetime time.Duration `mapstructure:"conn_max_lifetime"`
	ConnMaxIdleTime time.Duration `mapstructure:"conn_max_idle_time"`
	DSN             string        `mapstructure:"-"`
}

type AuthConfig struct {
	JWTAccessSecret      string `mapstructure:"jwt_access_secret"`
	JWTRefreshSecret     string `mapstructure:"jwt_refresh_secret"`
	AccessTTLMinutes     int    `mapstructure:"access_ttl_minutes"`
	RefreshTTLHours      int    `mapstructure:"refresh_ttl_hours"`
	Issuer               string `mapstructure:"issuer"`
	Audience             string `mapstructure:"audience"`
	VerificationTTLHours int    `mapstructure:"verification_ttl_hours"`
	BootstrapAdminEmail  string `mapstructure:"bootstrap_admin_email"`
	FrontendURL          string `mapstructure:"frontend_url"`
	CookieSecure         bool   `mapstructure:"cookie_secure"`
}

type RedisConfig struct {
	Address  string `mapstructure:"address"`
	Password string `mapstructure:"password"`
	DB       int    `mapstructure:"db"`
}

type QueueConfig struct {
	Driver          string              `mapstructure:"driver"`
	Concurrency     int                 `mapstructure:"concurrency"`
	ShutdownSeconds int                 `mapstructure:"shutdown_seconds"`
	Queues          map[string]int      `mapstructure:"queues"`
	Database        DatabaseQueueConfig `mapstructure:"database"`
}

type DatabaseQueueConfig struct {
	PollIntervalMilliseconds int `mapstructure:"poll_interval_milliseconds"`
	ReservationSeconds       int `mapstructure:"reservation_seconds"`
}

type SchedulerConfig struct {
	Timezone string `mapstructure:"timezone"`
}

type MailConfig struct {
	Host        string `mapstructure:"host"`
	Port        int    `mapstructure:"port"`
	Username    string `mapstructure:"username"`
	Password    string `mapstructure:"password"`
	Encryption  string `mapstructure:"encryption"`
	FromAddress string `mapstructure:"from_address"`
	FromName    string `mapstructure:"from_name"`
}

type LoggingConfig struct {
	Level      string `mapstructure:"level"`
	File       string `mapstructure:"file"`
	MaxSizeMB  int    `mapstructure:"max_size_mb"`
	MaxBackups int    `mapstructure:"max_backups"`
	MaxAgeDays int    `mapstructure:"max_age_days"`
}

type Config struct {
	App       AppConfig       `mapstructure:"app"`
	Database  DatabaseConfig  `mapstructure:"database"`
	Auth      AuthConfig      `mapstructure:"auth"`
	Redis     RedisConfig     `mapstructure:"redis"`
	Queue     QueueConfig     `mapstructure:"queue"`
	Scheduler SchedulerConfig `mapstructure:"scheduler"`
	Mail      MailConfig      `mapstructure:"mail"`
	Logging   LoggingConfig   `mapstructure:"logging"`
}

func Load() (*Config, error) {
	if err := loadDotEnv(".env"); err != nil {
		return nil, err
	}

	instance := viper.New()
	instance.SetConfigName("config")
	instance.SetConfigType("yaml")
	instance.AddConfigPath("./configs")
	instance.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	instance.AutomaticEnv()

	for _, key := range configKeys {
		if err := instance.BindEnv(key); err != nil {
			return nil, fmt.Errorf("bind environment key %s: %w", key, err)
		}
	}

	if err := instance.ReadInConfig(); err != nil {
		var notFound viper.ConfigFileNotFoundError
		if !errors.As(err, &notFound) {
			return nil, err
		}
	}

	var config Config
	if err := instance.Unmarshal(&config); err != nil {
		return nil, err
	}

	if err := normalizeAppConfig(&config.App); err != nil {
		return nil, err
	}

	if err := normalizeDatabaseConfig(&config.Database); err != nil {
		return nil, err
	}

	if err := normalizeQueueConfig(&config.Queue); err != nil {
		return nil, err
	}

	if err := normalizeMailConfig(&config.Mail); err != nil {
		return nil, err
	}

	if err := normalizeAuthConfig(config.App.Environment, &config.Auth); err != nil {
		return nil, err
	}

	if err := normalizeLoggingConfig(&config.Logging); err != nil {
		return nil, err
	}

	if err := validateConfig(&config); err != nil {
		return nil, err
	}

	return &config, nil
}

func loadDotEnv(filename string) error {
	if err := godotenv.Load(filename); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("load dotenv file: %w", err)
	}

	return nil
}

var configKeys = []string{
	"app.port", "app.environment", "app.trusted_proxy_ranges",
	"database.host", "database.port", "database.user", "database.password", "database.name",
	"database.max_open_conns", "database.max_idle_conns", "database.conn_max_lifetime", "database.conn_max_idle_time",
	"auth.jwt_access_secret", "auth.jwt_refresh_secret", "auth.access_ttl_minutes", "auth.refresh_ttl_hours",
	"auth.issuer", "auth.audience", "auth.verification_ttl_hours", "auth.bootstrap_admin_email",
	"auth.frontend_url", "auth.cookie_secure",
	"redis.address", "redis.password", "redis.db",
	"queue.driver", "queue.concurrency", "queue.shutdown_seconds", "queue.queues",
	"queue.database.poll_interval_milliseconds", "queue.database.reservation_seconds",
	"scheduler.timezone", "mail.host", "mail.port", "mail.username", "mail.password", "mail.encryption",
	"mail.from_address", "mail.from_name",
	"logging.level", "logging.file", "logging.max_size_mb", "logging.max_backups", "logging.max_age_days",
}

func validateConfig(config *Config) error {
	port, err := strconv.Atoi(config.App.Port)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("app port must be between 1 and 65535")
	}

	if strings.TrimSpace(config.Database.Host) == "" || config.Database.Port < 1 || config.Database.Port > 65535 ||
		strings.TrimSpace(config.Database.User) == "" || strings.TrimSpace(config.Database.Name) == "" {
		return fmt.Errorf("database host, port, user, and name must be valid")
	}

	if isProduction(config.App.Environment) && strings.TrimSpace(config.Database.Password) == "" {
		return fmt.Errorf("DATABASE_PASSWORD is required in production")
	}

	if config.Queue.Driver == QueueDriverRedis {
		if _, _, err := net.SplitHostPort(config.Redis.Address); err != nil {
			return fmt.Errorf("redis address must be host:port")
		}
	}

	if len(config.Queue.Queues) == 0 {
		return fmt.Errorf("at least one queue must be configured")
	}

	for name, weight := range config.Queue.Queues {
		if strings.TrimSpace(name) == "" || weight <= 0 {
			return fmt.Errorf("queue names must be non-empty and weights must be positive")
		}
	}

	return nil
}

func normalizeAppConfig(app *AppConfig) error {
	app.Environment = strings.ToLower(strings.TrimSpace(app.Environment))
	if app.Environment == "" {
		app.Environment = "development"
	}

	app.TrustedProxies = nil

	for value := range strings.SplitSeq(app.TrustedProxyRanges, ",") {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}

		prefix, err := netip.ParsePrefix(value)
		if err != nil {
			return fmt.Errorf("parse app trusted_proxy_ranges: %w", err)
		}

		app.TrustedProxies = append(app.TrustedProxies, prefix.Masked())
	}

	return nil
}

func normalizeFrontendURL(environment, value string) (string, error) {
	value = strings.TrimRight(strings.TrimSpace(value), "/")
	if value == "" {
		if isProduction(environment) {
			return "", fmt.Errorf("AUTH_FRONTEND_URL is required in production")
		}

		return defaultFrontendURL, nil
	}

	parsed, err := url.Parse(value)
	if err != nil {
		return "", fmt.Errorf("parse auth frontend_url: %w", err)
	}

	if (parsed.Scheme != "http" && parsed.Scheme != "https") || value != parsed.Scheme+"://"+parsed.Host || parsed.Hostname() == "" {
		return "", fmt.Errorf("auth frontend_url must be an http or https origin without a path, query, or credentials")
	}

	if isProduction(environment) && parsed.Scheme != "https" && parsed.Hostname() != "localhost" {
		return "", fmt.Errorf("AUTH_FRONTEND_URL must use https in production")
	}

	return value, nil
}

func normalizeAuthConfig(environment string, auth *AuthConfig) error {
	auth.Issuer = strings.TrimSpace(auth.Issuer)
	if auth.Issuer == "" {
		auth.Issuer = "__TANGO_NAME__"
	}

	auth.Audience = strings.TrimSpace(auth.Audience)
	if auth.Audience == "" {
		auth.Audience = "__TANGO_NAME__-api"
	}

	if auth.VerificationTTLHours <= 0 {
		auth.VerificationTTLHours = 24
	}

	if auth.AccessTTLMinutes <= 0 {
		auth.AccessTTLMinutes = 15
	}

	if auth.RefreshTTLHours <= 0 {
		auth.RefreshTTLHours = 168
	}

	frontendURL, err := normalizeFrontendURL(environment, auth.FrontendURL)
	if err != nil {
		return err
	}

	auth.FrontendURL = frontendURL
	auth.CookieSecure = auth.CookieSecure || isProduction(environment)

	auth.BootstrapAdminEmail = user.NormalizeEmail(auth.BootstrapAdminEmail)
	if auth.BootstrapAdminEmail != "" {
		address, err := stdmail.ParseAddress(auth.BootstrapAdminEmail)
		if err != nil {
			return fmt.Errorf("invalid bootstrap admin email: %w", err)
		}

		if address.Address != auth.BootstrapAdminEmail {
			return fmt.Errorf("invalid bootstrap admin email %q", auth.BootstrapAdminEmail)
		}
	}

	if isProduction(environment) {
		if strings.TrimSpace(auth.JWTAccessSecret) == "" {
			return fmt.Errorf("AUTH_JWT_ACCESS_SECRET is required in production")
		}

		if strings.TrimSpace(auth.JWTRefreshSecret) == "" {
			return fmt.Errorf("AUTH_JWT_REFRESH_SECRET is required in production")
		}

		if len(auth.JWTAccessSecret) < 32 || len(auth.JWTRefreshSecret) < 32 ||
			auth.JWTAccessSecret == auth.JWTRefreshSecret ||
			isPlaceholderSecret(auth.JWTAccessSecret) || isPlaceholderSecret(auth.JWTRefreshSecret) {
			return fmt.Errorf("production JWT secrets must be distinct, non-placeholder values of at least 32 bytes")
		}
	}

	return nil
}

func isProduction(environment string) bool {
	return environment != "development" && environment != "test"
}

func isPlaceholderSecret(secret string) bool {
	normalized := strings.ToLower(secret)
	return strings.Contains(normalized, "change") || strings.Contains(normalized, "placeholder")
}

func normalizeLoggingConfig(logging *LoggingConfig) error {
	logging.Level = strings.ToLower(strings.TrimSpace(logging.Level))
	if logging.Level == "" {
		logging.Level = "info"
	}

	switch logging.Level {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("unsupported logging level %q", logging.Level)
	}

	logging.File = strings.TrimSpace(logging.File)

	if logging.MaxSizeMB < 0 {
		return fmt.Errorf("logging max_size_mb must not be negative")
	}

	if logging.MaxSizeMB == 0 {
		logging.MaxSizeMB = defaultLoggingMaxSizeMB
	}

	if logging.MaxBackups < 0 {
		return fmt.Errorf("logging max_backups must not be negative")
	}

	if logging.MaxBackups == 0 {
		logging.MaxBackups = defaultLoggingMaxBackups
	}

	if logging.MaxAgeDays < 0 {
		return fmt.Errorf("logging max_age_days must not be negative")
	}

	if logging.MaxAgeDays == 0 {
		logging.MaxAgeDays = defaultLoggingMaxAgeDays
	}

	return nil
}

func normalizeMailConfig(mail *MailConfig) error {
	mail.Host = strings.TrimSpace(mail.Host)
	if mail.Host == "" {
		mail.Host = "localhost"
	}

	if mail.Port <= 0 {
		mail.Port = 1025
	}

	mail.Encryption = strings.ToLower(strings.TrimSpace(mail.Encryption))
	if mail.Encryption == "" {
		mail.Encryption = MailEncryptionNone
	}

	switch mail.Encryption {
	case MailEncryptionNone, MailEncryptionStartTLS, MailEncryptionTLS:
	default:
		return fmt.Errorf("unsupported mail encryption %q", mail.Encryption)
	}

	mail.FromAddress = strings.TrimSpace(mail.FromAddress)
	if mail.FromAddress == "" {
		mail.FromAddress = "hello@example.com"
	}

	if _, err := stdmail.ParseAddress(mail.FromAddress); err != nil {
		return fmt.Errorf("invalid mail from address: %w", err)
	}

	if strings.TrimSpace(mail.FromName) == "" {
		mail.FromName = "__TANGO_TITLE__"
	}

	return nil
}

func normalizeDatabaseConfig(database *DatabaseConfig) error {
	if database.MaxOpenConns < 0 {
		return fmt.Errorf("database max_open_conns must not be negative")
	}

	if database.MaxOpenConns == 0 {
		database.MaxOpenConns = defaultDatabaseMaxOpenConns
	}

	if database.MaxIdleConns < 0 {
		return fmt.Errorf("database max_idle_conns must not be negative")
	}

	if database.MaxIdleConns == 0 {
		database.MaxIdleConns = min(defaultDatabaseMaxIdleConns, database.MaxOpenConns)
	}

	if database.MaxIdleConns > database.MaxOpenConns {
		return fmt.Errorf("database max_idle_conns must not exceed max_open_conns")
	}

	if database.ConnMaxLifetime < 0 {
		return fmt.Errorf("database conn_max_lifetime must not be negative")
	}

	if database.ConnMaxLifetime == 0 {
		database.ConnMaxLifetime = defaultDatabaseConnMaxLifetime
	}

	if database.ConnMaxIdleTime < 0 {
		return fmt.Errorf("database conn_max_idle_time must not be negative")
	}

	if database.ConnMaxIdleTime == 0 {
		database.ConnMaxIdleTime = min(defaultDatabaseConnMaxIdleTime, database.ConnMaxLifetime)
	}

	if database.ConnMaxIdleTime > database.ConnMaxLifetime {
		return fmt.Errorf("database conn_max_idle_time must not exceed conn_max_lifetime")
	}

	return nil
}

func normalizeQueueConfig(queue *QueueConfig) error {
	queue.Driver = strings.ToLower(strings.TrimSpace(queue.Driver))
	if queue.Driver == "" {
		queue.Driver = QueueDriverDatabase
	}

	if queue.Driver != QueueDriverDatabase && queue.Driver != QueueDriverRedis {
		return fmt.Errorf("unsupported queue driver %q", queue.Driver)
	}

	if queue.Concurrency <= 0 {
		queue.Concurrency = 1
	}

	if queue.ShutdownSeconds <= 0 {
		queue.ShutdownSeconds = 30
	}

	if queue.Database.PollIntervalMilliseconds <= 0 {
		queue.Database.PollIntervalMilliseconds = 500
	}

	if queue.Database.ReservationSeconds <= 0 {
		queue.Database.ReservationSeconds = 60
	}

	return nil
}
