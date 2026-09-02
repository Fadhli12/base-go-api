// Package config provides application configuration management.
// It supports loading configuration from environment variables, .env files,
// and YAML configuration files using Viper.
package config

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/joho/godotenv"
	"github.com/spf13/viper"
)

// DatabaseConfig holds PostgreSQL database connection settings.
type DatabaseConfig struct {
	Host     string `mapstructure:"host"`
	Port     int    `mapstructure:"port"`
	User     string `mapstructure:"user"`
	Password string `mapstructure:"password"`
	DBName   string `mapstructure:"dbname"`
	SSLMode  string `mapstructure:"sslmode"`
}

// DSN returns the PostgreSQL connection string.
func (d DatabaseConfig) DSN() string {
	return fmt.Sprintf(
		"host=%s user=%s password=%s dbname=%s port=%d sslmode=%s",
		d.Host, d.User, d.Password, d.DBName, d.Port, d.SSLMode,
	)
}

// RedisConfig holds Redis connection settings.
type RedisConfig struct {
	Host     string `mapstructure:"host"`
	Port     int    `mapstructure:"port"`
	DB       int    `mapstructure:"db"`
	Password string `mapstructure:"password"`
}

// Addr returns the Redis server address.
func (r RedisConfig) Addr() string {
	return fmt.Sprintf("%s:%d", r.Host, r.Port)
}

// JWTConfig holds JWT token configuration.
type JWTConfig struct {
	Secret        string        `mapstructure:"secret"`
	Issuer        string        `mapstructure:"issuer"`
	Audience      string        `mapstructure:"audience"`
	AccessExpiry  time.Duration `mapstructure:"access_expiry"`
	RefreshExpiry time.Duration `mapstructure:"refresh_expiry"`
}

// PasswordResetConfig holds password reset token configuration.
type PasswordResetConfig struct {
	TokenExpiry time.Duration `mapstructure:"token_expiry"`
}

// TwoFactorConfig holds two-factor authentication configuration.
type TwoFactorConfig struct {
	EncryptionKey string `mapstructure:"encryption_key"`
}

// ServerConfig holds HTTP server settings.
type ServerConfig struct {
	Port int `mapstructure:"port"`
}

// LogConfig holds logging configuration.
type LogConfig struct {
	Level         string `mapstructure:"level"`
	Format        string `mapstructure:"format"`
	Outputs       string `mapstructure:"outputs"`
	FilePath      string `mapstructure:"file_path"`
	MaxSize       int    `mapstructure:"max_size"`
	MaxBackups    int    `mapstructure:"max_backups"`
	MaxAge        int    `mapstructure:"max_age"`
	Compress      bool   `mapstructure:"compress"`
	SyslogNetwork string `mapstructure:"syslog_network"`
	SyslogAddress string `mapstructure:"syslog_address"`
	SyslogTag     string `mapstructure:"syslog_tag"`
	AddSource     bool   `mapstructure:"add_source"`
}

// CORSConfig holds CORS settings.
type CORSConfig struct {
	AllowedOrigins []string `mapstructure:"allowed_origins"`
}

// Config is the top-level application configuration.
// It aggregates all configuration sections for different components.
type Config struct {
	Database        DatabaseConfig        `mapstructure:"database"`
	Redis           RedisConfig           `mapstructure:"redis"`
	JWT             JWTConfig             `mapstructure:"jwt"`
	PasswordReset   PasswordResetConfig   `mapstructure:"password_reset"`
	Server          ServerConfig          `mapstructure:"server"`
	Log             LogConfig             `mapstructure:"log"`
	CORS            CORSConfig            `mapstructure:"cors"`
	Storage         StorageConfig         `mapstructure:"storage"`
	Image           ImageConfig           `mapstructure:"image"`
	Swagger         SwaggerConfig         `mapstructure:"swagger"`
	Cache           CacheConfig           `mapstructure:"cache"`
	Email           EmailConfig           `mapstructure:"email"`
	Webhook         WebhookConfig         `mapstructure:"webhook"`
	Job             JobConfig             `mapstructure:"job"`
	DataPortability DataPortabilityConfig `mapstructure:"data_portability"`
	Activity        ActivityConfig        `mapstructure:"activity"`
	WebSocket       WsConfig              `mapstructure:"websocket"`
	Analytics       AnalyticsConfig       `mapstructure:"analytics"`
	Idempotency     IdempotencyConfig     `mapstructure:"idempotency"`
	TwoFactor       TwoFactorConfig       `mapstructure:"two_factor"`
	SSRF            SSRFConfig            `mapstructure:"ssrf"`
	OAuth           OAuthConfig           `mapstructure:"oauth"`
	Session         SessionConfig         `mapstructure:"session"`
	Versioning      VersioningConfig      `mapstructure:"versioning"`
	RateLimitPlan   RateLimitPlanConfig   `mapstructure:"rate_limit_plan"`
	GDPRDataExport  GDPRDataExportConfig  `mapstructure:"gdpr_data_export"`
	CircuitBreaker  CircuitBreakerConfig  `mapstructure:"circuit_breaker"`
	OTel            OTelConfig            `mapstructure:"telemetry"`
	DetailedHealth  DetailedHealthConfig  `mapstructure:"detailed_health"`
	InboundWebhook  InboundWebhookConfig  `mapstructure:"inbound_webhook"`
	Scheduler       SchedulerConfig       `mapstructure:"scheduler"`
	Bulk            BulkConfig            `mapstructure:"bulk"`
}

var (
	instance *Config
	once     sync.Once
)

// Load returns the singleton Config instance.
// It loads configuration from .env file and environment variables,
// sets sensible defaults, and validates required fields.
// This function is thread-safe and will return the same instance on subsequent calls.
func Load() (*Config, error) {
	var loadErr error

	once.Do(func() {
		instance, loadErr = loadConfig()
	})

	if loadErr != nil {
		return nil, loadErr
	}

	return instance, nil
}

// loadConfig performs the actual configuration loading.
func loadConfig() (*Config, error) {
	v := viper.New()

	// Load .env file if it exists
	loadEnvFile()

	// Set up environment variable binding
	v.SetEnvPrefix("")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	// Set defaults
	setDefaults(v)

	// Try to load YAML config file (optional)
	loadYAMLConfig(v)

	// Parse environment variables into the config struct
	cfg := &Config{}
	if err := parseDatabaseConfig(v, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse database config: %w", err)
	}
	if err := parseRedisConfig(v, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse redis config: %w", err)
	}
	if err := parseJWTConfig(v, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse jwt config: %w", err)
	}
	if err := parseServerConfig(v, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse server config: %w", err)
	}
	if err := parseLogConfig(v, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse log config: %w", err)
	}
	if err := parseCORSConfig(v, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse cors config: %w", err)
	}
	if err := parseStorageConfig(v, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse storage config: %w", err)
	}
	if err := parseImageConfig(v, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse image config: %w", err)
	}
	if err := parseSwaggerConfig(v, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse swagger config: %w", err)
	}
	if err := parseCacheConfig(v, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse cache config: %w", err)
	}
	if err := parseEmailConfig(v, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse email config: %w", err)
	}
	if err := parseWebhookConfig(v, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse webhook config: %w", err)
	}
	if err := parseActivityConfig(v, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse activity config: %w", err)
	}
	if err := parsePasswordResetConfig(v, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse password reset config: %w", err)
	}

	if err := parseDataPortabilityConfig(v, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse data portability config: %w", err)
	}

	if err := parseWebsocketConfig(v, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse websocket config: %w", err)
	}

	if err := parseAnalyticsConfig(v, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse analytics config: %w", err)
	}

	if err := parseIdempotencyConfig(v, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse idempotency config: %w", err)
	}

	if err := parseTwoFactorConfig(v, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse two factor config: %w", err)
	}

	if err := parseSSRFConfig(v, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse ssrf config: %w", err)
	}

	if err := parseOAuthConfig(v, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse oauth config: %w", err)
	}

	if err := parseSessionConfig(v, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse session config: %w", err)
	}

	if err := parseVersioningConfig(v, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse versioning config: %w", err)
	}

	if err := parseRateLimitPlanConfig(v, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse rate limit plan config: %w", err)
	}

	if err := parseGDPRDataExportConfig(v, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse gdpr data export config: %w", err)
	}

	if err := parseCircuitBreakerConfig(v, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse circuit breaker config: %w", err)
	}

	if err := parseOTelConfig(v, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse telemetry config: %w", err)
	}

	if err := parseDetailedHealthConfig(v, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse detailed health config: %w", err)
	}

	if err := parseInboundWebhookConfig(v, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse inbound webhook config: %w", err)
	}

	if err := parseSchedulerConfig(v, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse scheduler config: %w", err)
	}

	// Validate required fields
	if err := validate(cfg); err != nil {
		return nil, err
	}

	return cfg, nil
}

// loadEnvFile attempts to load .env file from common locations.
func loadEnvFile() {
	// Try multiple locations for .env file
	locations := []string{
		".env",
		"config/.env",
		"../config/.env",
		"../../config/.env",
	}

	for _, loc := range locations {
		if err := godotenv.Load(loc); err == nil {
			slog.Debug("Loaded .env file", "path", loc)
			return
		}
	}

	// It's okay if no .env file exists - we'll use environment variables
	slog.Debug("No .env file found, using environment variables")
}

// setDefaults configures default values for optional configuration.
func setDefaults(v *viper.Viper) {
	// Database defaults
	v.SetDefault("database.host", "localhost")
	v.SetDefault("database.port", 5432)
	v.SetDefault("database.user", "postgres")
	v.SetDefault("database.dbname", "go_api_base")
	v.SetDefault("database.sslmode", "disable")

	// Redis defaults
	v.SetDefault("redis.host", "localhost")
	v.SetDefault("redis.port", 6379)
	v.SetDefault("redis.db", 0)

	// JWT defaults
	v.SetDefault("jwt.access_expiry", "15m")
	v.SetDefault("jwt.refresh_expiry", "720h")
	v.SetDefault("jwt.issuer", "go-api-base")
	v.SetDefault("jwt.audience", "api")

	// Password reset defaults
	v.SetDefault("password_reset.token_expiry", "1h")

	// Server defaults
	v.SetDefault("server.port", 8080)
	
	setBulkDefaults(v)

	// Log defaults
	v.SetDefault("log.level", "info")
	v.SetDefault("log.format", "json")
	v.SetDefault("log.outputs", "stdout")
	v.SetDefault("log.file_path", "/var/log/api.log")
	v.SetDefault("log.max_size", 100)
	v.SetDefault("log.max_backups", 10)
	v.SetDefault("log.max_age", 30)
	v.SetDefault("log.compress", true)
	v.SetDefault("log.syslog_network", "")
	v.SetDefault("log.syslog_address", "")
	v.SetDefault("log.syslog_tag", "go-api")
	v.SetDefault("log.add_source", false)

	// CORS defaults
	v.SetDefault("cors.allowed_origins", "http://localhost:3000")

	// Storage defaults
	v.SetDefault("storage.driver", "local")
	v.SetDefault("storage.local_path", "./storage/uploads")
	v.SetDefault("storage.base_url", "http://localhost:8080/storage")
	// Note: storage.signing_key has no default - must be set via STORAGE_SIGNING_KEY env var

	// Image defaults
	v.SetDefault("image.compression_enabled", true)
	v.SetDefault("image.thumbnail_quality", 85)
	v.SetDefault("image.thumbnail_width", 300)
	v.SetDefault("image.thumbnail_height", 300)
	v.SetDefault("image.preview_quality", 90)
	v.SetDefault("image.preview_width", 800)
	v.SetDefault("image.preview_height", 600)

	// Swagger defaults
	v.SetDefault("swagger.enabled", true)
	v.SetDefault("swagger.path", "/swagger")

	// Cache defaults
	v.SetDefault("cache.driver", "redis")
	v.SetDefault("cache.default_ttl", 300)
	v.SetDefault("cache.permission_ttl", 300)
	v.SetDefault("cache.rate_limit_ttl", 60)

	// Email defaults
	v.SetDefault("email.provider", "smtp")
	v.SetDefault("email.smtp_host", "localhost")
	v.SetDefault("email.smtp_port", 587)
	v.SetDefault("email.worker_concurrency", 10)
	v.SetDefault("email.retry_max", 5)
	v.SetDefault("email.rate_limit_per_hour", 100)

	// Webhook defaults
	v.SetDefault("webhook.worker_concurrency", 5)
	v.SetDefault("webhook.retry_max", 3)
	v.SetDefault("webhook.rate_limit", 100)
	v.SetDefault("webhook.allow_http", false)
	v.SetDefault("webhook.delivery_timeout", "10s")
	v.SetDefault("webhook.delivery_retention_days", 90)
	v.SetDefault("webhook.max_payload_size", 1048576)

	// Activity feed defaults
	v.SetDefault("activity.retention_days", 90)
	v.SetDefault("activity.default_page_size", 20)
	v.SetDefault("activity.max_page_size", 100)
	v.SetDefault("activity.reaper_interval", "60s")

	// WebSocket defaults
	v.SetDefault("websocket.enabled", true)
	v.SetDefault("websocket.heartbeat_interval", "30s")
	v.SetDefault("websocket.heartbeat_timeout", "60s")
	v.SetDefault("websocket.max_message_size", 65536)
	v.SetDefault("websocket.max_rooms_per_client", 50)
	v.SetDefault("websocket.write_timeout", "10s")
	v.SetDefault("websocket.read_timeout", "60s")
	v.SetDefault("websocket.typing_ttl", "5s")
	v.SetDefault("websocket.presence_ttl", "70s")
	v.SetDefault("websocket.send_channel_buffer", 256)

	// Analytics dashboard defaults
	v.SetDefault("analytics.retention_days", 90)
	v.SetDefault("analytics.aggregation_interval", "5m")
	v.SetDefault("analytics.reaper_interval", "60s")
	v.SetDefault("analytics.default_page_size", 20)
	v.SetDefault("analytics.max_page_size", 100)

	// Idempotency key defaults
	v.SetDefault("idempotency.enabled", true)
	v.SetDefault("idempotency.max_key_length", 128)
	v.SetDefault("idempotency.key_pattern", `^[a-zA-Z0-9_-]+$`)
	v.SetDefault("idempotency.default_ttl", "24h")
	v.SetDefault("idempotency.min_ttl", "1h")
	v.SetDefault("idempotency.max_ttl", "72h")
	v.SetDefault("idempotency.guard_ttl", "5m")
	v.SetDefault("idempotency.max_cached_response_size", 4096)
	v.SetDefault("idempotency.reaper_interval", "1h")
	v.SetDefault("idempotency.retention_days", 30)
	v.SetDefault("idempotency.default_page_size", 20)
	v.SetDefault("idempotency.max_page_size", 100)

	// Two-factor authentication defaults
	v.SetDefault("two_factor.encryption_key", "")

	// SSRF protection defaults
	v.SetDefault("ssrf.allow_private_ips", false)
	v.SetDefault("ssrf.allowed_schemes", "https")
	v.SetDefault("ssrf.blocked_hosts", "metadata.internal,metadata.google.internal,instance-data.ec2.internal")
	v.SetDefault("ssrf.timeout", "30s")

	// Session management defaults
	v.SetDefault("session.max_sessions", 10)
	v.SetDefault("session.reaper_interval", "60m")
	v.SetDefault("session.retention_days", 90)
	v.SetDefault("session.default_page_size", 20)
	v.SetDefault("session.max_page_size", 100)

	// Data portability defaults
	v.SetDefault("data_portability.export_worker_concurrency", 5)
	v.SetDefault("data_portability.export_rate_limit", 10)
	v.SetDefault("data_portability.import_worker_concurrency", 5)
	v.SetDefault("data_portability.import_rate_limit", 5)
	v.SetDefault("data_portability.import_rate_limit_records", 50000)

	// OAuth defaults
	v.SetDefault("oauth.allow_http", false)
	v.SetDefault("oauth.frontend_callback_url", "http://localhost:3000/auth/callback")
	v.SetDefault("oauth.state_ttl_seconds", 600)

	// Versioning defaults
	v.SetDefault("versioning.api_current_version", "v1")
	v.SetDefault("versioning.api_sunset_enforce", false)
	v.SetDefault("versioning.api_version_header", true)

	// Rate limit plan defaults
	v.SetDefault("rate_limit_plan.cache_ttl", 300)
	v.SetDefault("rate_limit_plan.default_plan_id", "a0000000-0000-0000-0000-000000000001")
	v.SetDefault("rate_limit_plan.global_authenticated_limit", 10000)
	v.SetDefault("rate_limit_plan.global_unauthenticated_limit", 100)
	v.SetDefault("rate_limit_plan.default_page_size", 20)
	v.SetDefault("rate_limit_plan.max_page_size", 100)

	// GDPR data export defaults
	v.SetDefault("gdpr_data_export.file_ttl", "168h")
	v.SetDefault("gdpr_data_export.max_file_size", 104857600)
	v.SetDefault("gdpr_data_export.stuck_timeout", "5m")
	v.SetDefault("gdpr_data_export.reaper_interval", "60s")
	v.SetDefault("gdpr_data_export.retention_days", 90)
	v.SetDefault("gdpr_data_export.default_page_size", 20)
	v.SetDefault("gdpr_data_export.max_page_size", 100)
	// Scheduler defaults
	v.SetDefault("scheduler.enabled", true)
	v.SetDefault("scheduler.engine_interval", "60s")
	v.SetDefault("scheduler.default_page_size", 20)
	v.SetDefault("scheduler.max_page_size", 100)
}

// loadYAMLConfig attempts to load configuration from YAML files.
func loadYAMLConfig(v *viper.Viper) {
	// Try multiple locations for config file
	locations := []string{
		"config.yaml",
		"config/config.yaml",
		"../config/config.yaml",
	}

	for _, loc := range locations {
		if _, err := os.Stat(loc); err == nil {
			v.SetConfigFile(loc)
			v.SetConfigType("yaml")
			if err := v.ReadInConfig(); err == nil {
				slog.Debug("Loaded config file", "path", loc)
				return
			}
		}
	}

	// It's okay if no config file exists - we'll use environment variables and defaults
	slog.Debug("No config.yaml file found, using defaults and environment variables")
}

// parseDatabaseConfig parses database configuration from environment.
func parseDatabaseConfig(v *viper.Viper, cfg *Config) error {
	// Check if DATABASE_URL is provided
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL != "" {
		// Parse connection string
		parsed, err := parsePostgresURL(databaseURL)
		if err != nil {
			return fmt.Errorf("parsing DATABASE_URL: %w", err)
		}
		cfg.Database = *parsed
		return nil
	}

	// Otherwise, parse individual environment variables
	cfg.Database.Host = getEnvOrDefault("DATABASE_HOST", v.GetString("database.host"))
	cfg.Database.Port = getEnvIntOrDefault("DATABASE_PORT", v.GetInt("database.port"))
	cfg.Database.User = getEnvOrDefault("DATABASE_USER", v.GetString("database.user"))
	cfg.Database.Password = getEnvOrDefault("DATABASE_PASSWORD", v.GetString("database.password"))
	cfg.Database.DBName = getEnvOrDefault("DATABASE_DBNAME", v.GetString("database.dbname"))
	cfg.Database.SSLMode = getEnvOrDefault("DATABASE_SSLMODE", v.GetString("database.sslmode"))

	return nil
}

// parsePostgresURL parses a PostgreSQL connection string.
func parsePostgresURL(url string) (*DatabaseConfig, error) {
	// Simple parser for postgres:// URLs
	// Format: postgres://user:password@host:port/dbname?sslmode=...
	if !strings.HasPrefix(url, "postgres://") {
		return nil, fmt.Errorf("invalid DATABASE_URL format")
	}

	url = strings.TrimPrefix(url, "postgres://")

	// Split user:password and the rest
	parts := strings.SplitN(url, "@", 2)
	if len(parts) != 2 {
		return nil, fmt.Errorf("invalid DATABASE_URL format: missing @")
	}

	credentials := strings.SplitN(parts[0], ":", 2)
	if len(credentials) != 2 {
		return nil, fmt.Errorf("invalid DATABASE_URL format: missing password")
	}

	user := credentials[0]
	password := credentials[1]

	// Parse host:port/dbname
	remaining := parts[1]
	hostPortDB := remaining
	sslmode := "disable"

	// Check for query parameters
	if idx := strings.Index(remaining, "?"); idx != -1 {
		hostPortDB = remaining[:idx]
		query := remaining[idx+1:]
		if strings.HasPrefix(query, "sslmode=") {
			sslmode = strings.TrimPrefix(query, "sslmode=")
		}
	}

	// Split host:port from dbname
	hostPortSlashDB := strings.SplitN(hostPortDB, "/", 2)
	hostPort := hostPortSlashDB[0]
	dbname := "go_api_base"
	if len(hostPortSlashDB) == 2 {
		dbname = hostPortSlashDB[1]
	}

	// Parse host:port
	host := hostPort
	port := 5432
	if idx := strings.LastIndex(hostPort, ":"); idx != -1 {
		host = hostPort[:idx]
		p, err := strconv.Atoi(hostPort[idx+1:])
		if err == nil {
			port = p
		}
	}

	return &DatabaseConfig{
		Host:     host,
		Port:     port,
		User:     user,
		Password: password,
		DBName:   dbname,
		SSLMode:  sslmode,
	}, nil
}

// parseRedisConfig parses Redis configuration from environment.
func parseRedisConfig(v *viper.Viper, cfg *Config) error {
	// Check if REDIS_URL is provided
	redisURL := os.Getenv("REDIS_URL")
	if redisURL != "" {
		// Parse connection string
		parsed, err := parseRedisURL(redisURL)
		if err != nil {
			return fmt.Errorf("parsing REDIS_URL: %w", err)
		}
		cfg.Redis = *parsed
		return nil
	}

	// Otherwise, parse individual environment variables
	cfg.Redis.Host = getEnvOrDefault("REDIS_HOST", v.GetString("redis.host"))
	cfg.Redis.Port = getEnvIntOrDefault("REDIS_PORT", v.GetInt("redis.port"))
	cfg.Redis.DB = getEnvIntOrDefault("REDIS_DB", v.GetInt("redis.db"))
	cfg.Redis.Password = getEnvOrDefault("REDIS_PASSWORD", v.GetString("redis.password"))

	return nil
}

// parseRedisURL parses a Redis connection string.
func parseRedisURL(url string) (*RedisConfig, error) {
	// Simple parser for redis:// URLs
	// Format: redis://[:password@]host:port/db
	if !strings.HasPrefix(url, "redis://") {
		return nil, fmt.Errorf("invalid REDIS_URL format")
	}

	url = strings.TrimPrefix(url, "redis://")

	host := "localhost"
	port := 6379
	db := 0
	password := ""

	// Check for password
	if idx := strings.Index(url, "@"); idx != -1 {
		passwordPart := url[:idx]
		if strings.HasPrefix(passwordPart, ":") {
			password = passwordPart[1:]
		} else {
			password = passwordPart
		}
		url = url[idx+1:]
	}

	// Parse host:port/db
	parts := strings.Split(url, "/")
	hostPort := parts[0]
	if len(parts) > 1 && parts[1] != "" {
		d, err := strconv.Atoi(parts[1])
		if err == nil {
			db = d
		}
	}

	// Split host:port
	if idx := strings.LastIndex(hostPort, ":"); idx != -1 {
		host = hostPort[:idx]
		p, err := strconv.Atoi(hostPort[idx+1:])
		if err == nil {
			port = p
		}
	} else {
		host = hostPort
	}

	return &RedisConfig{
		Host:     host,
		Port:     port,
		DB:       db,
		Password: password,
	}, nil
}

// parseJWTConfig parses JWT configuration from environment.
func parseJWTConfig(v *viper.Viper, cfg *Config) error {
	// JWT_SECRET is required - no default for security
	// Application will fail to start if not set
	cfg.JWT.Secret = os.Getenv("JWT_SECRET")

	// Issuer and audience for JWT claims (HIGH-003)
	cfg.JWT.Issuer = getEnvOrDefault("JWT_ISSUER", v.GetString("jwt.issuer"))
	cfg.JWT.Audience = getEnvOrDefault("JWT_AUDIENCE", v.GetString("jwt.audience"))

	accessExpiry := getEnvOrDefault("JWT_ACCESS_EXPIRY", v.GetString("jwt.access_expiry"))
	duration, err := time.ParseDuration(accessExpiry)
	if err != nil {
		return fmt.Errorf("invalid JWT_ACCESS_EXPIRY: %w", err)
	}
	cfg.JWT.AccessExpiry = duration

	refreshExpiry := getEnvOrDefault("JWT_REFRESH_EXPIRY", v.GetString("jwt.refresh_expiry"))
	duration, err = time.ParseDuration(refreshExpiry)
	if err != nil {
		return fmt.Errorf("invalid JWT_REFRESH_EXPIRY: %w", err)
	}
	cfg.JWT.RefreshExpiry = duration

	return nil
}

// parsePasswordResetConfig parses password reset token configuration from environment.
func parsePasswordResetConfig(v *viper.Viper, cfg *Config) error {
	tokenExpiry := getEnvOrDefault("PASSWORD_RESET_TOKEN_EXPIRY", v.GetString("password_reset.token_expiry"))
	duration, err := time.ParseDuration(tokenExpiry)
	if err != nil {
		return fmt.Errorf("invalid PASSWORD_RESET_TOKEN_EXPIRY: %w", err)
	}
	cfg.PasswordReset.TokenExpiry = duration
	return nil
}

// parseServerConfig parses server configuration from environment.
func parseServerConfig(v *viper.Viper, cfg *Config) error {
	cfg.Server.Port = getEnvIntOrDefault("SERVER_PORT", v.GetInt("server.port"))
	return nil
}

// parseLogConfig parses logging configuration from environment.
func parseLogConfig(v *viper.Viper, cfg *Config) error {
	cfg.Log.Level = getEnvOrDefault("LOG_LEVEL", v.GetString("log.level"))
	cfg.Log.Format = getEnvOrDefault("LOG_FORMAT", v.GetString("log.format"))
	cfg.Log.Outputs = getEnvOrDefault("LOG_OUTPUTS", v.GetString("log.outputs"))
	cfg.Log.FilePath = getEnvOrDefault("LOG_FILE_PATH", v.GetString("log.file_path"))
	cfg.Log.SyslogNetwork = getEnvOrDefault("LOG_SYSLOG_NETWORK", v.GetString("log.syslog_network"))
	cfg.Log.SyslogAddress = getEnvOrDefault("LOG_SYSLOG_ADDRESS", v.GetString("log.syslog_address"))
	cfg.Log.SyslogTag = getEnvOrDefault("LOG_SYSLOG_TAG", v.GetString("log.syslog_tag"))

	cfg.Log.MaxSize = getEnvIntOrDefault("LOG_FILE_MAX_SIZE", v.GetInt("log.max_size"))
	cfg.Log.MaxBackups = getEnvIntOrDefault("LOG_FILE_MAX_BACKUPS", v.GetInt("log.max_backups"))
	cfg.Log.MaxAge = getEnvIntOrDefault("LOG_FILE_MAX_AGE", v.GetInt("log.max_age"))

	cfg.Log.Compress = getEnvBoolOrDefault("LOG_FILE_COMPRESS", v.GetBool("log.compress"))
	cfg.Log.AddSource = getEnvBoolOrDefault("LOG_ADD_SOURCE", v.GetBool("log.add_source"))

	return nil
}

// parseCORSConfig parses CORS configuration from environment.
func parseCORSConfig(v *viper.Viper, cfg *Config) error {
	origins := getEnvOrDefault("CORS_ALLOWED_ORIGINS", v.GetString("cors.allowed_origins"))
	cfg.CORS.AllowedOrigins = strings.Split(origins, ",")
	for i := range cfg.CORS.AllowedOrigins {
		cfg.CORS.AllowedOrigins[i] = strings.TrimSpace(cfg.CORS.AllowedOrigins[i])
	}
	return nil
}

// validate checks that all required configuration fields are set.
// It returns an error if any required fields are missing, and logs warnings
// for security concerns that don't block startup.
func validate(cfg *Config) error {
	var missing []string
	var weak []string

	if cfg.Database.Host == "" {
		missing = append(missing, "DATABASE_HOST")
	}
	if cfg.Database.User == "" {
		missing = append(missing, "DATABASE_USER")
	}
	if cfg.Database.DBName == "" {
		missing = append(missing, "DATABASE_DBNAME")
	}
	if cfg.Redis.Host == "" {
		missing = append(missing, "REDIS_HOST")
	}

	// JWT_SECRET is required for security - no default allowed
	if cfg.JWT.Secret == "" {
		missing = append(missing, "JWT_SECRET (set a secure random string of at least 32 characters)")
	} else if len(cfg.JWT.Secret) < 32 {
		// HS256 requires a minimum secret length for security
		weak = append(weak, "JWT_SECRET must be at least 32 characters for security (current: "+fmt.Sprintf("%d", len(cfg.JWT.Secret))+")")
	}

	if len(missing) > 0 {
		return fmt.Errorf("missing required configuration: %v", missing)
	}

	if len(weak) > 0 {
		slog.Warn("Security warnings", "issues", weak)
	}

	return nil
}

// getEnvOrDefault returns the value of an environment variable or a default.
func getEnvOrDefault(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// getEnvIntOrDefault returns the integer value of an environment variable or a default.
func getEnvIntOrDefault(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if intValue, err := strconv.Atoi(value); err == nil {
			return intValue
		}
	}
	return defaultValue
}

// getEnvBoolOrDefault returns the boolean value of an environment variable or a default.
func getEnvBoolOrDefault(key string, defaultValue bool) bool {
	if value := os.Getenv(key); value != "" {
		return strings.ToLower(value) == "true" || value == "1"
	}
	return defaultValue
}

// parseStorageConfig parses storage configuration from environment.
func parseStorageConfig(v *viper.Viper, cfg *Config) error {
	cfg.Storage.Driver = getEnvOrDefault("STORAGE_DRIVER", v.GetString("storage.driver"))
	cfg.Storage.LocalPath = getEnvOrDefault("STORAGE_LOCAL_PATH", v.GetString("storage.local_path"))
	cfg.Storage.BaseURL = getEnvOrDefault("STORAGE_BASE_URL", v.GetString("storage.base_url"))
	cfg.Storage.SigningKey = getEnvOrDefault("STORAGE_SIGNING_KEY", v.GetString("storage.signing_key"))
	// S3/MinIO fields
	cfg.Storage.S3Endpoint = getEnvOrDefault("STORAGE_S3_ENDPOINT", v.GetString("storage.s3_endpoint"))
	cfg.Storage.S3Region = getEnvOrDefault("STORAGE_S3_REGION", v.GetString("storage.s3_region"))
	cfg.Storage.S3Bucket = getEnvOrDefault("STORAGE_S3_BUCKET", v.GetString("storage.s3_bucket"))
	cfg.Storage.S3AccessKey = getEnvOrDefault("STORAGE_S3_ACCESS_KEY", v.GetString("storage.s3_access_key"))
	cfg.Storage.S3SecretKey = getEnvOrDefault("STORAGE_S3_SECRET_KEY", v.GetString("storage.s3_secret_key"))
	cfg.Storage.S3UseSSL = getEnvBoolOrDefault("STORAGE_S3_USE_SSL", v.GetBool("storage.s3_use_ssl"))
	cfg.Storage.S3PathStyle = getEnvBoolOrDefault("STORAGE_S3_PATH_STYLE", v.GetBool("storage.s3_path_style"))
	return nil
}

// parseImageConfig parses image configuration from environment.
func parseImageConfig(v *viper.Viper, cfg *Config) error {
	cfg.Image.CompressionEnabled = getEnvBoolOrDefault("IMAGE_COMPRESSION_ENABLED", v.GetBool("image.compression_enabled"))
	cfg.Image.ThumbnailQuality = getEnvIntOrDefault("IMAGE_COMPRESSION_THUMBNAIL_QUALITY", v.GetInt("image.thumbnail_quality"))
	cfg.Image.ThumbnailWidth = getEnvIntOrDefault("IMAGE_COMPRESSION_THUMBNAIL_WIDTH", v.GetInt("image.thumbnail_width"))
	cfg.Image.ThumbnailHeight = getEnvIntOrDefault("IMAGE_COMPRESSION_THUMBNAIL_HEIGHT", v.GetInt("image.thumbnail_height"))
	cfg.Image.PreviewQuality = getEnvIntOrDefault("IMAGE_COMPRESSION_PREVIEW_QUALITY", v.GetInt("image.preview_quality"))
	cfg.Image.PreviewWidth = getEnvIntOrDefault("IMAGE_COMPRESSION_PREVIEW_WIDTH", v.GetInt("image.preview_width"))
	cfg.Image.PreviewHeight = getEnvIntOrDefault("IMAGE_COMPRESSION_PREVIEW_HEIGHT", v.GetInt("image.preview_height"))
	return nil
}

// parseSwaggerConfig parses swagger configuration from environment.
func parseSwaggerConfig(v *viper.Viper, cfg *Config) error {
	cfg.Swagger.Enabled = getEnvBoolOrDefault("SWAGGER_ENABLED", v.GetBool("swagger.enabled"))
	cfg.Swagger.Path = getEnvOrDefault("SWAGGER_PATH", v.GetString("swagger.path"))
	return nil
}

// parseCacheConfig parses cache configuration from environment.
func parseCacheConfig(v *viper.Viper, cfg *Config) error {
	cfg.Cache.Driver = getEnvOrDefault("CACHE_DRIVER", v.GetString("cache.driver"))
	cfg.Cache.DefaultTTL = getEnvIntOrDefault("CACHE_DEFAULT_TTL", v.GetInt("cache.default_ttl"))
	cfg.Cache.PermissionTTL = getEnvIntOrDefault("CACHE_PERMISSION_TTL", v.GetInt("cache.permission_ttl"))
	cfg.Cache.RateLimitTTL = getEnvIntOrDefault("CACHE_RATE_LIMIT_TTL", v.GetInt("cache.rate_limit_ttl"))
	return nil
}

// parseEmailConfig parses email configuration from environment.
func parseEmailConfig(v *viper.Viper, cfg *Config) error {
	cfg.Email.Provider = getEnvOrDefault("EMAIL_PROVIDER", v.GetString("email.provider"))
	cfg.Email.SMTPHost = getEnvOrDefault("EMAIL_SMTP_HOST", v.GetString("email.smtp_host"))
	cfg.Email.SMTPPort = getEnvIntOrDefault("EMAIL_SMTP_PORT", v.GetInt("email.smtp_port"))
	cfg.Email.SMTPUser = getEnvOrDefault("EMAIL_SMTP_USER", v.GetString("email.smtp_user"))
	cfg.Email.SMTPPassword = getEnvOrDefault("EMAIL_SMTP_PASSWORD", v.GetString("email.smtp_password"))
	cfg.Email.SMTPFromAddress = getEnvOrDefault("EMAIL_SMTP_FROM_ADDRESS", v.GetString("email.smtp_from_address"))
	cfg.Email.SMTPFromName = getEnvOrDefault("EMAIL_SMTP_FROM_NAME", v.GetString("email.smtp_from_name"))
	cfg.Email.WorkerConcurrency = getEnvIntOrDefault("EMAIL_WORKER_CONCURRENCY", v.GetInt("email.worker_concurrency"))
	cfg.Email.RetryMax = getEnvIntOrDefault("EMAIL_RETRY_MAX", v.GetInt("email.retry_max"))
	cfg.Email.RateLimitPerHour = getEnvIntOrDefault("EMAIL_RATE_LIMIT_PER_HOUR", v.GetInt("email.rate_limit_per_hour"))
	return nil
}

// parseWebhookConfig parses webhook configuration from environment.
func parseWebhookConfig(v *viper.Viper, cfg *Config) error {
	cfg.Webhook.WorkerConcurrency = getEnvIntOrDefault("WEBHOOK_WORKER_CONCURRENCY", v.GetInt("webhook.worker_concurrency"))
	cfg.Webhook.RetryMax = getEnvIntOrDefault("WEBHOOK_RETRY_MAX", v.GetInt("webhook.retry_max"))
	cfg.Webhook.RateLimit = getEnvIntOrDefault("WEBHOOK_RATE_LIMIT", v.GetInt("webhook.rate_limit"))
	cfg.Webhook.AllowHTTP = getEnvBoolOrDefault("WEBHOOK_ALLOW_HTTP", v.GetBool("webhook.allow_http"))
	cfg.Webhook.DeliveryRetentionDays = getEnvIntOrDefault("WEBHOOK_DELIVERY_RETENTION_DAYS", v.GetInt("webhook.delivery_retention_days"))
	cfg.Webhook.MaxPayloadSize = getEnvIntOrDefault("WEBHOOK_MAX_PAYLOAD_SIZE", v.GetInt("webhook.max_payload_size"))

	deliveryTimeout := getEnvOrDefault("WEBHOOK_DELIVERY_TIMEOUT", v.GetString("webhook.delivery_timeout"))
	duration, err := time.ParseDuration(deliveryTimeout)
	if err != nil {
		return fmt.Errorf("invalid WEBHOOK_DELIVERY_TIMEOUT: %w", err)
	}
	cfg.Webhook.DeliveryTimeout = duration

	return nil
}

func parseActivityConfig(v *viper.Viper, cfg *Config) error {
	cfg.Activity.RetentionDays = getEnvIntOrDefault("ACTIVITY_RETENTION_DAYS", v.GetInt("activity.retention_days"))
	cfg.Activity.DefaultPageSize = getEnvIntOrDefault("ACTIVITY_DEFAULT_PAGE_SIZE", v.GetInt("activity.default_page_size"))
	cfg.Activity.MaxPageSize = getEnvIntOrDefault("ACTIVITY_MAX_PAGE_SIZE", v.GetInt("activity.max_page_size"))

	reaperInterval := getEnvOrDefault("ACTIVITY_REAPER_INTERVAL", v.GetString("activity.reaper_interval"))
	duration, err := time.ParseDuration(reaperInterval)
	if err != nil {
		return fmt.Errorf("invalid ACTIVITY_REAPER_INTERVAL: %w", err)
	}
	cfg.Activity.ReaperInterval = duration

	return nil
}

func parseDataPortabilityConfig(v *viper.Viper, cfg *Config) error {
	cfg.DataPortability.ExportWorkerConcurrency = getEnvIntOrDefault("DATA_PORTABILITY_EXPORT_WORKER_CONCURRENCY", v.GetInt("data_portability.export_worker_concurrency"))
	cfg.DataPortability.ExportRateLimit = getEnvIntOrDefault("DATA_PORTABILITY_EXPORT_RATE_LIMIT", v.GetInt("data_portability.export_rate_limit"))
	cfg.DataPortability.ImportWorkerConcurrency = getEnvIntOrDefault("DATA_PORTABILITY_IMPORT_WORKER_CONCURRENCY", v.GetInt("data_portability.import_worker_concurrency"))
	cfg.DataPortability.ImportRateLimit = getEnvIntOrDefault("DATA_PORTABILITY_IMPORT_RATE_LIMIT", v.GetInt("data_portability.import_rate_limit"))
	cfg.DataPortability.ImportRateLimitRecords = getEnvIntOrDefault("DATA_PORTABILITY_IMPORT_RATE_LIMIT_RECORDS", v.GetInt("data_portability.import_rate_limit_records"))
	return nil
}

func parseWebsocketConfig(v *viper.Viper, cfg *Config) error {
	cfg.WebSocket.Enabled = getEnvBoolOrDefault("WS_ENABLED", v.GetBool("websocket.enabled"))
	cfg.WebSocket.HeartbeatInterval = getEnvDurationOrDefault("WS_HEARTBEAT_INTERVAL", v.GetString("websocket.heartbeat_interval"))
	cfg.WebSocket.HeartbeatTimeout = getEnvDurationOrDefault("WS_HEARTBEAT_TIMEOUT", v.GetString("websocket.heartbeat_timeout"))
	cfg.WebSocket.MaxMessageSize = int64(getEnvIntOrDefault("WS_MAX_MESSAGE_SIZE", v.GetInt("websocket.max_message_size")))
	cfg.WebSocket.MaxRoomsPerClient = getEnvIntOrDefault("WS_MAX_ROOMS_PER_CLIENT", v.GetInt("websocket.max_rooms_per_client"))
	cfg.WebSocket.WriteTimeout = getEnvDurationOrDefault("WS_WRITE_TIMEOUT", v.GetString("websocket.write_timeout"))
	cfg.WebSocket.ReadTimeout = getEnvDurationOrDefault("WS_READ_TIMEOUT", v.GetString("websocket.read_timeout"))
	cfg.WebSocket.TypingTTL = getEnvDurationOrDefault("WS_TYPING_TTL", v.GetString("websocket.typing_ttl"))
	cfg.WebSocket.PresenceTTL = getEnvDurationOrDefault("WS_PRESENCE_TTL", v.GetString("websocket.presence_ttl"))
	cfg.WebSocket.SendChannelBuffer = getEnvIntOrDefault("WS_SEND_CHANNEL_BUFFER", v.GetInt("websocket.send_channel_buffer"))

	allowedOrigins := getEnvOrDefault("WS_ALLOWED_ORIGINS", v.GetString("websocket.allowed_origins"))
	if allowedOrigins != "" {
		cfg.WebSocket.AllowedOrigins = strings.Split(allowedOrigins, ",")
	} else {
		cfg.WebSocket.AllowedOrigins = []string{"*"}
	}

	return nil
}

// parseAnalyticsConfig parses analytics dashboard configuration from environment.
func parseAnalyticsConfig(v *viper.Viper, cfg *Config) error {
	cfg.Analytics.RetentionDays = getEnvIntOrDefault("ANALYTICS_RETENTION_DAYS", v.GetInt("analytics.retention_days"))
	cfg.Analytics.DefaultPageSize = getEnvIntOrDefault("ANALYTICS_DEFAULT_PAGE_SIZE", v.GetInt("analytics.default_page_size"))
	cfg.Analytics.MaxPageSize = getEnvIntOrDefault("ANALYTICS_MAX_PAGE_SIZE", v.GetInt("analytics.max_page_size"))

	aggregationInterval := getEnvOrDefault("ANALYTICS_AGGREGATION_INTERVAL", v.GetString("analytics.aggregation_interval"))
	aggDuration, err := time.ParseDuration(aggregationInterval)
	if err != nil {
		return fmt.Errorf("invalid ANALYTICS_AGGREGATION_INTERVAL: %w", err)
	}
	cfg.Analytics.AggregationInterval = aggDuration

	reaperInterval := getEnvOrDefault("ANALYTICS_REAPER_INTERVAL", v.GetString("analytics.reaper_interval"))
	reaperDuration, err := time.ParseDuration(reaperInterval)
	if err != nil {
		return fmt.Errorf("invalid ANALYTICS_REAPER_INTERVAL: %w", err)
	}
	cfg.Analytics.ReaperInterval = reaperDuration

	return nil
}

// parseIdempotencyConfig parses idempotency key configuration from environment.
func parseIdempotencyConfig(v *viper.Viper, cfg *Config) error {
	cfg.Idempotency.Enabled = getEnvBoolOrDefault("IDEMPOTENCY_ENABLED", v.GetBool("idempotency.enabled"))
	cfg.Idempotency.MaxKeyLength = getEnvIntOrDefault("IDEMPOTENCY_MAX_KEY_LENGTH", v.GetInt("idempotency.max_key_length"))
	cfg.Idempotency.KeyPattern = getEnvOrDefault("IDEMPOTENCY_KEY_PATTERN", v.GetString("idempotency.key_pattern"))
	cfg.Idempotency.MaxCachedResponseSize = getEnvIntOrDefault("IDEMPOTENCY_MAX_CACHED_RESPONSE_SIZE", v.GetInt("idempotency.max_cached_response_size"))
	cfg.Idempotency.RetentionDays = getEnvIntOrDefault("IDEMPOTENCY_RETENTION_DAYS", v.GetInt("idempotency.retention_days"))
	cfg.Idempotency.DefaultPageSize = getEnvIntOrDefault("IDEMPOTENCY_DEFAULT_PAGE_SIZE", v.GetInt("idempotency.default_page_size"))
	cfg.Idempotency.MaxPageSize = getEnvIntOrDefault("IDEMPOTENCY_MAX_PAGE_SIZE", v.GetInt("idempotency.max_page_size"))

	defaultTTL := getEnvOrDefault("IDEMPOTENCY_DEFAULT_TTL", v.GetString("idempotency.default_ttl"))
	defaultTTLDuration, err := time.ParseDuration(defaultTTL)
	if err != nil {
		return fmt.Errorf("invalid IDEMPOTENCY_DEFAULT_TTL: %w", err)
	}
	cfg.Idempotency.DefaultTTL = defaultTTLDuration

	minTTL := getEnvOrDefault("IDEMPOTENCY_MIN_TTL", v.GetString("idempotency.min_ttl"))
	minTTLDuration, err := time.ParseDuration(minTTL)
	if err != nil {
		return fmt.Errorf("invalid IDEMPOTENCY_MIN_TTL: %w", err)
	}
	cfg.Idempotency.MinTTL = minTTLDuration

	maxTTL := getEnvOrDefault("IDEMPOTENCY_MAX_TTL", v.GetString("idempotency.max_ttl"))
	maxTTLDuration, err := time.ParseDuration(maxTTL)
	if err != nil {
		return fmt.Errorf("invalid IDEMPOTENCY_MAX_TTL: %w", err)
	}
	cfg.Idempotency.MaxTTL = maxTTLDuration

	guardTTL := getEnvOrDefault("IDEMPOTENCY_GUARD_TTL", v.GetString("idempotency.guard_ttl"))
	guardTTLDuration, err := time.ParseDuration(guardTTL)
	if err != nil {
		return fmt.Errorf("invalid IDEMPOTENCY_GUARD_TTL: %w", err)
	}
	cfg.Idempotency.GuardTTL = guardTTLDuration

	reaperInterval := getEnvOrDefault("IDEMPOTENCY_REAPER_INTERVAL", v.GetString("idempotency.reaper_interval"))
	reaperDuration, err := time.ParseDuration(reaperInterval)
	if err != nil {
		return fmt.Errorf("invalid IDEMPOTENCY_REAPER_INTERVAL: %w", err)
	}
	cfg.Idempotency.ReaperInterval = reaperDuration

	return nil
}

// parseSessionConfig parses session management configuration from environment.
func parseSessionConfig(v *viper.Viper, cfg *Config) error {
	cfg.Session.MaxSessions = getEnvIntOrDefault("SESSION_MAX_SESSIONS", v.GetInt("session.max_sessions"))
	cfg.Session.RetentionDays = getEnvIntOrDefault("SESSION_RETENTION_DAYS", v.GetInt("session.retention_days"))
	cfg.Session.DefaultPageSize = getEnvIntOrDefault("SESSION_DEFAULT_PAGE_SIZE", v.GetInt("session.default_page_size"))
	cfg.Session.MaxPageSize = getEnvIntOrDefault("SESSION_MAX_PAGE_SIZE", v.GetInt("session.max_page_size"))

	reaperInterval := getEnvOrDefault("SESSION_REAPER_INTERVAL", v.GetString("session.reaper_interval"))
	reaperDuration, err := time.ParseDuration(reaperInterval)
	if err != nil {
		return fmt.Errorf("invalid SESSION_REAPER_INTERVAL: %w", err)
	}
	cfg.Session.ReaperInterval = reaperDuration

	return nil
}

// parseVersioningConfig parses API versioning configuration from environment.
func parseVersioningConfig(v *viper.Viper, cfg *Config) error {
	cfg.Versioning = DefaultVersioningConfig()

	cfg.Versioning.CurrentVersion = getEnvOrDefault("API_CURRENT_VERSION", v.GetString("versioning.api_current_version"))
	cfg.Versioning.SunsetEnforce = getEnvBoolOrDefault("API_SUNSET_ENFORCE", v.GetBool("versioning.api_sunset_enforce"))
	cfg.Versioning.EnableVersionHeader = getEnvBoolOrDefault("API_VERSION_HEADER", v.GetBool("versioning.api_version_header"))
	cfg.Versioning.MigrationURL = getEnvOrDefault("API_MIGRATION_URL", v.GetString("versioning.api_migration_url"))

	// Parse deprecated versions (comma-separated: "v1,v1beta")
	deprecatedStr := getEnvOrDefault("API_DEPRECATED_VERSIONS", v.GetString("versioning.api_deprecated_versions"))
	if deprecatedStr != "" {
		cfg.Versioning.DeprecatedVersions = strings.Split(deprecatedStr, ",")
		for i := range cfg.Versioning.DeprecatedVersions {
			cfg.Versioning.DeprecatedVersions[i] = strings.TrimSpace(cfg.Versioning.DeprecatedVersions[i])
		}
	}

	// Parse sunset date (RFC3339 format: 2026-12-31T23:59:59Z)
	sunsetDateStr := getEnvOrDefault("API_SUNSET_DATE", v.GetString("versioning.api_sunset_date"))
	if sunsetDateStr != "" {
		parsed, err := time.Parse(time.RFC3339, sunsetDateStr)
		if err != nil {
			return fmt.Errorf("invalid API_SUNSET_DATE (expected RFC3339 format like 2026-12-31T23:59:59Z): %w", err)
		}
		cfg.Versioning.SunsetDate = parsed
	}

	return nil
}

func getEnvDurationOrDefault(envKey, value string) time.Duration {
	d, err := time.ParseDuration(value)
	if err != nil {
		return 0
	}
	return d
}

// parseTwoFactorConfig parses two-factor authentication configuration from environment.
func parseTwoFactorConfig(v *viper.Viper, cfg *Config) error {
	cfg.TwoFactor.EncryptionKey = os.Getenv("TWO_FACTOR_ENCRYPTION_KEY")
	if cfg.TwoFactor.EncryptionKey == "" {
		cfg.TwoFactor.EncryptionKey = v.GetString("two_factor.encryption_key")
	}
	return nil
}

// parseOAuthConfig parses OAuth configuration from environment variables via Viper.
func parseOAuthConfig(v *viper.Viper, cfg *Config) error {
	cfg.OAuth = DefaultOAuthConfig()

	cfg.OAuth.EncryptionKey = os.Getenv("OAUTH_ENCRYPTION_KEY")
	if cfg.OAuth.EncryptionKey == "" {
		cfg.OAuth.EncryptionKey = v.GetString("oauth.encryption_key")
	}

	cfg.OAuth.AllowHTTP = getEnvBoolOrDefault("OAUTH_ALLOW_HTTP", v.GetBool("oauth.allow_http"))
	cfg.OAuth.FrontendCallbackURL = getEnvOrDefault("OAUTH_FRONTEND_CALLBACK_URL", v.GetString("oauth.frontend_callback_url"))
	cfg.OAuth.StateTTLSeconds = getEnvIntOrDefault("OAUTH_STATE_TTL", v.GetInt("oauth.state_ttl_seconds"))
	cfg.OAuth.StateTTL = time.Duration(cfg.OAuth.StateTTLSeconds) * time.Second

	return nil
}

// parseRateLimitPlanConfig parses rate limit plan configuration from environment.
func parseRateLimitPlanConfig(v *viper.Viper, cfg *Config) error {
	cfg.RateLimitPlan.CacheTTL = getEnvIntOrDefault("RATE_LIMIT_PLAN_CACHE_TTL", v.GetInt("rate_limit_plan.cache_ttl"))
	cfg.RateLimitPlan.DefaultPlanID = getEnvOrDefault("RATE_LIMIT_DEFAULT_PLAN_ID", v.GetString("rate_limit_plan.default_plan_id"))
	cfg.RateLimitPlan.GlobalAuthenticatedLimit = getEnvIntOrDefault("RATE_LIMIT_GLOBAL_AUTHENTICATED_LIMIT", v.GetInt("rate_limit_plan.global_authenticated_limit"))
	cfg.RateLimitPlan.GlobalUnauthenticatedLimit = getEnvIntOrDefault("RATE_LIMIT_GLOBAL_UNAUTHENTICATED_LIMIT", v.GetInt("rate_limit_plan.global_unauthenticated_limit"))
	cfg.RateLimitPlan.DefaultPageSize = getEnvIntOrDefault("RATE_LIMIT_PLAN_DEFAULT_PAGE_SIZE", v.GetInt("rate_limit_plan.default_page_size"))
	cfg.RateLimitPlan.MaxPageSize = getEnvIntOrDefault("RATE_LIMIT_PLAN_MAX_PAGE_SIZE", v.GetInt("rate_limit_plan.max_page_size"))
	return nil
}

// parseGDPRDataExportConfig parses GDPR data export configuration from environment.
func parseGDPRDataExportConfig(v *viper.Viper, cfg *Config) error {
	cfg.GDPRDataExport = DefaultGDPRDataExportConfig()

	cfg.GDPRDataExport.MaxFileSize = int64(getEnvIntOrDefault("GDPR_DATA_EXPORT_MAX_FILE_SIZE", v.GetInt("gdpr_data_export.max_file_size")))
	cfg.GDPRDataExport.RetentionDays = getEnvIntOrDefault("GDPR_DATA_EXPORT_RETENTION_DAYS", v.GetInt("gdpr_data_export.retention_days"))
	cfg.GDPRDataExport.DefaultPageSize = getEnvIntOrDefault("GDPR_DATA_EXPORT_DEFAULT_PAGE_SIZE", v.GetInt("gdpr_data_export.default_page_size"))
	cfg.GDPRDataExport.MaxPageSize = getEnvIntOrDefault("GDPR_DATA_EXPORT_MAX_PAGE_SIZE", v.GetInt("gdpr_data_export.max_page_size"))

	fileTTL := getEnvOrDefault("GDPR_DATA_EXPORT_FILE_TTL", v.GetString("gdpr_data_export.file_ttl"))
	fileTTLDuration, err := time.ParseDuration(fileTTL)
	if err != nil {
		return fmt.Errorf("invalid GDPR_DATA_EXPORT_FILE_TTL: %w", err)
	}
	cfg.GDPRDataExport.FileTTL = fileTTLDuration

	stuckTimeout := getEnvOrDefault("GDPR_DATA_EXPORT_STUCK_TIMEOUT", v.GetString("gdpr_data_export.stuck_timeout"))
	stuckTimeoutDuration, err := time.ParseDuration(stuckTimeout)
	if err != nil {
		return fmt.Errorf("invalid GDPR_DATA_EXPORT_STUCK_TIMEOUT: %w", err)
	}
	cfg.GDPRDataExport.StuckTimeout = stuckTimeoutDuration

	reaperInterval := getEnvOrDefault("GDPR_DATA_EXPORT_REAPER_INTERVAL", v.GetString("gdpr_data_export.reaper_interval"))
	reaperDuration, err := time.ParseDuration(reaperInterval)
	if err != nil {
		return fmt.Errorf("invalid GDPR_DATA_EXPORT_REAPER_INTERVAL: %w", err)
	}
	cfg.GDPRDataExport.ReaperInterval = reaperDuration

	return nil
}

// parseCircuitBreakerConfig parses circuit breaker configuration from environment.
func parseCircuitBreakerConfig(v *viper.Viper, cfg *Config) error {
	cfg.CircuitBreaker = DefaultCircuitBreakerConfig()

	cfg.CircuitBreaker.Enabled = getEnvBoolOrDefault("CIRCUIT_BREAKER_ENABLED", v.GetBool("circuit_breaker.enabled"))
	cfg.CircuitBreaker.MaxFailures = int64(getEnvIntOrDefault("CIRCUIT_BREAKER_MAX_FAILURES", v.GetInt("circuit_breaker.max_failures")))
	cfg.CircuitBreaker.HalfOpenMax = int64(getEnvIntOrDefault("CIRCUIT_BREAKER_HALF_OPEN_MAX", v.GetInt("circuit_breaker.half_open_max")))
	cfg.CircuitBreaker.SuccessThreshold = int64(getEnvIntOrDefault("CIRCUIT_BREAKER_SUCCESS_THRESHOLD", v.GetInt("circuit_breaker.success_threshold")))
	cfg.CircuitBreaker.StateTTLSec = getEnvIntOrDefault("CIRCUIT_BREAKER_STATE_TTL_SEC", v.GetInt("circuit_breaker.state_ttl_sec"))
	cfg.CircuitBreaker.DefaultPageSize = getEnvIntOrDefault("CIRCUIT_BREAKER_DEFAULT_PAGE_SIZE", v.GetInt("circuit_breaker.default_page_size"))
	cfg.CircuitBreaker.MaxPageSize = getEnvIntOrDefault("CIRCUIT_BREAKER_MAX_PAGE_SIZE", v.GetInt("circuit_breaker.max_page_size"))

	// Parse duration configs
	timeoutStr := getEnvOrDefault("CIRCUIT_BREAKER_TIMEOUT", v.GetString("circuit_breaker.timeout"))
	if timeoutStr != "" {
		timeout, err := time.ParseDuration(timeoutStr)
		if err != nil {
			return fmt.Errorf("invalid CIRCUIT_BREAKER_TIMEOUT: %w", err)
		}
		cfg.CircuitBreaker.Timeout = timeout
	}

	httpTimeoutStr := getEnvOrDefault("CIRCUIT_BREAKER_HTTP_TIMEOUT", v.GetString("circuit_breaker.http_timeout"))
	if httpTimeoutStr != "" {
		httpTimeout, err := time.ParseDuration(httpTimeoutStr)
		if err != nil {
			return fmt.Errorf("invalid CIRCUIT_BREAKER_HTTP_TIMEOUT: %w", err)
		}
		cfg.CircuitBreaker.HTTPTimeout = httpTimeout
	}

	// Parse names (comma-separated list)
	namesStr := getEnvOrDefault("CIRCUIT_BREAKER_NAMES", v.GetString("circuit_breaker.names"))
	if namesStr != "" {
		cfg.CircuitBreaker.Names = strings.Split(namesStr, ",")
		for i, name := range cfg.CircuitBreaker.Names {
			cfg.CircuitBreaker.Names[i] = strings.TrimSpace(name)
		}
	}

	return nil
}

// parseOTelConfig parses OpenTelemetry configuration from environment variables.
// Uses TELEMETRY_ prefix to avoid conflicts with OTEL_ reserved vars.
// Defaults are set first via DefaultOTelConfig(), then only overridden when
// env vars or config values are explicitly set (non-empty).
func parseOTelConfig(v *viper.Viper, cfg *Config) error {
	cfg.OTel = DefaultOTelConfig()

	cfg.OTel.TracesEnabled = getEnvBoolOrDefault("TELEMETRY_TRACES_ENABLED", v.GetBool("telemetry.traces_enabled"))
	cfg.OTel.MetricsEnabled = getEnvBoolOrDefault("TELEMETRY_METRICS_ENABLED", v.GetBool("telemetry.metrics_enabled"))

	if val := getEnvOrDefault("TELEMETRY_OTLP_ENDPOINT", v.GetString("telemetry.otlp_endpoint")); val != "" {
		cfg.OTel.OTLPEndpoint = val
	}
	if val := getEnvOrDefault("TELEMETRY_SERVICE_NAME", v.GetString("telemetry.service_name")); val != "" {
		cfg.OTel.ServiceName = val
	}
	if val := getEnvOrDefault("TELEMETRY_SERVICE_VERSION", v.GetString("telemetry.service_version")); val != "" {
		cfg.OTel.ServiceVersion = val
	}
	if val := getEnvOrDefault("TELEMETRY_SERVICE_NAMESPACE", v.GetString("telemetry.service_namespace")); val != "" {
		cfg.OTel.ServiceNamespace = val
	}
	if val := getEnvOrDefault("TELEMETRY_DEPLOYMENT_ENV", v.GetString("telemetry.deployment_env")); val != "" {
		cfg.OTel.DeploymentEnv = val
	}
	if val := getEnvOrDefault("TELEMETRY_METRICS_PATH", v.GetString("telemetry.metrics_path")); val != "" {
		cfg.OTel.MetricsPath = val
	}

	shutdownTimeoutStr := getEnvOrDefault("TELEMETRY_SHUTDOWN_TIMEOUT", v.GetString("telemetry.shutdown_timeout"))
	if shutdownTimeoutStr != "" {
		d, err := time.ParseDuration(shutdownTimeoutStr)
		if err != nil {
			return fmt.Errorf("invalid TELEMETRY_SHUTDOWN_TIMEOUT: %w", err)
		}
		cfg.OTel.ShutdownTimeout = d
	}

	httpClientTimeoutStr := getEnvOrDefault("TELEMETRY_HTTP_CLIENT_TIMEOUT", v.GetString("telemetry.http_client_timeout"))
	if httpClientTimeoutStr != "" {
		d, err := time.ParseDuration(httpClientTimeoutStr)
		if err != nil {
			return fmt.Errorf("invalid TELEMETRY_HTTP_CLIENT_TIMEOUT: %w", err)
		}
		cfg.OTel.HTTPClientTimeout = d
	}

	return nil
}

// parseDetailedHealthConfig parses detailed health configuration from environment
// variables with the DETAILED_HEALTH_ prefix. Defaults are set first via
// DefaultDetailedHealthConfig(), then only overridden when env vars or config
// values are explicitly set (non-empty).
func parseDetailedHealthConfig(v *viper.Viper, cfg *Config) error {
	cfg.DetailedHealth = DefaultDetailedHealthConfig()

	cfg.DetailedHealth.Enabled = getEnvBoolOrDefault("DETAILED_HEALTH_ENABLED", v.GetBool("detailed_health.enabled"))

	durationFields := []struct {
		envKey    string
		configKey string
		field     *time.Duration
		errLabel  string
	}{
		{"DETAILED_HEALTH_OVERALL_TIMEOUT", "detailed_health.overall_timeout", &cfg.DetailedHealth.OverallTimeout, "DETAILED_HEALTH_OVERALL_TIMEOUT"},
		{"DETAILED_HEALTH_COMPONENT_TIMEOUT", "detailed_health.component_timeout", &cfg.DetailedHealth.ComponentTimeout, "DETAILED_HEALTH_COMPONENT_TIMEOUT"},
		{"DETAILED_HEALTH_DB_DEGRADED_THRESHOLD", "detailed_health.db_degraded_threshold", &cfg.DetailedHealth.DBDegradedThreshold, "DETAILED_HEALTH_DB_DEGRADED_THRESHOLD"},
		{"DETAILED_HEALTH_CACHE_DEGRADED_THRESHOLD", "detailed_health.cache_degraded_threshold", &cfg.DetailedHealth.CacheDegradedThreshold, "DETAILED_HEALTH_CACHE_DEGRADED_THRESHOLD"},
		{"DETAILED_HEALTH_STORAGE_DEGRADED_THRESHOLD", "detailed_health.storage_degraded_threshold", &cfg.DetailedHealth.StorageDegradedThreshold, "DETAILED_HEALTH_STORAGE_DEGRADED_THRESHOLD"},
		{"DETAILED_HEALTH_EMAIL_DEGRADED_THRESHOLD", "detailed_health.email_degraded_threshold", &cfg.DetailedHealth.EmailDegradedThreshold, "DETAILED_HEALTH_EMAIL_DEGRADED_THRESHOLD"},
		{"DETAILED_HEALTH_WORKER_STALE_THRESHOLD", "detailed_health.worker_stale_threshold", &cfg.DetailedHealth.WorkerStaleThreshold, "DETAILED_HEALTH_WORKER_STALE_THRESHOLD"},
	}

	for _, d := range durationFields {
		val := getEnvOrDefault(d.envKey, v.GetString(d.configKey))
		if val == "" {
			continue
		}
		parsed, err := time.ParseDuration(val)
		if err != nil {
			return fmt.Errorf("invalid %s: %w", d.errLabel, err)
		}
		*d.field = parsed
	}

	return nil
}

// parseInboundWebhookConfig parses inbound webhook configuration from environment
func parseInboundWebhookConfig(v *viper.Viper, cfg *Config) error {
	cfg.InboundWebhook = *DefaultInboundWebhookConfig()

	// Only override defaults when the key is actually set (viper returns zero for unset keys)
	if v.IsSet("inbound_webhook.max_payload_size") {
		cfg.InboundWebhook.MaxPayloadSize = v.GetInt("inbound_webhook.max_payload_size")
	}
	if v.IsSet("inbound_webhook.retry_max") {
		cfg.InboundWebhook.RetryMax = v.GetInt("inbound_webhook.retry_max")
	}
	if v.IsSet("inbound_webhook.rate_limit") {
		cfg.InboundWebhook.RateLimit = v.GetInt("inbound_webhook.rate_limit")
	}
	if v.IsSet("inbound_webhook.rate_limit_window") {
		cfg.InboundWebhook.RateLimitWindow = time.Duration(v.GetInt("inbound_webhook.rate_limit_window")) * time.Second
	}
	if v.IsSet("inbound_webhook.retention_days") {
		cfg.InboundWebhook.RetentionDays = v.GetInt("inbound_webhook.retention_days")
	}
	if v.IsSet("inbound_webhook.stuck_timeout") {
		cfg.InboundWebhook.StuckTimeout = time.Duration(v.GetInt("inbound_webhook.stuck_timeout")) * time.Second
	}
	if v.IsSet("inbound_webhook.replay_tolerance") {
		cfg.InboundWebhook.ReplayTolerance = time.Duration(v.GetInt("inbound_webhook.replay_tolerance")) * time.Second
	}
	if v.IsSet("inbound_webhook.grace_period") {
		cfg.InboundWebhook.GracePeriod = time.Duration(v.GetInt("inbound_webhook.grace_period")) * time.Hour
	}
	if v.IsSet("inbound_webhook.worker_concurrency") {
		cfg.InboundWebhook.WorkerConcurrency = v.GetInt("inbound_webhook.worker_concurrency")
	}
	if v.IsSet("inbound_webhook.enabled") {
		cfg.InboundWebhook.Enabled = v.GetBool("inbound_webhook.enabled")
	}

	return nil
}

// parseSchedulerConfig parses scheduler configuration from environment
func parseSchedulerConfig(v *viper.Viper, cfg *Config) error {
	cfg.Scheduler = DefaultSchedulerConfig()

	if v.IsSet("scheduler.enabled") {
		cfg.Scheduler.Enabled = v.GetBool("scheduler.enabled")
	}
	if v.IsSet("scheduler.default_page_size") {
		cfg.Scheduler.DefaultPageSize = v.GetInt("scheduler.default_page_size")
	}
	if v.IsSet("scheduler.max_page_size") {
		cfg.Scheduler.MaxPageSize = v.GetInt("scheduler.max_page_size")
	}

	engineInterval := getEnvOrDefault("SCHEDULER_ENGINE_INTERVAL", v.GetString("scheduler.engine_interval"))
	if engineInterval != "" {
		duration, err := time.ParseDuration(engineInterval)
		if err != nil {
			return fmt.Errorf("invalid SCHEDULER_ENGINE_INTERVAL: %w", err)
		}
		cfg.Scheduler.EngineInterval = duration
	}

	return nil
}

// GetProjectRoot returns the project root directory.
func GetProjectRoot() string {
	// Try to find project root by looking for go.mod
	dir, _ := os.Getwd()
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return ""
}
