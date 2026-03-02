package config

import (
	"fmt"
	"os"
	"time"

	"github.com/spf13/viper"
)

// Config holds all application configuration
type Config struct {
	App      AppConfig      `mapstructure:"app"`
	Telegram TelegramConfig `mapstructure:"telegram"`
	Database DatabaseConfig `mapstructure:"database"`
	Monitor  MonitorConfig  `mapstructure:"monitor"`
	Alert    AlertConfig    `mapstructure:"alert"`
	Chain    ChainConfig    `mapstructure:"chain"`
	Logging  LoggingConfig  `mapstructure:"logging"`
	Health   HealthConfig   `mapstructure:"health"`
}

// AppConfig holds application-level configuration
type AppConfig struct {
	Name        string `mapstructure:"name"`
	Version     string `mapstructure:"version"`
	Environment string `mapstructure:"environment"`
}

// TelegramConfig holds Telegram bot configuration
type TelegramConfig struct {
	BotToken          string        `mapstructure:"bot_token"`
	APITimeout        time.Duration `mapstructure:"api_timeout"`
	MaxConcurrentSends int           `mapstructure:"max_concurrent_sends"`
}

// DatabaseConfig holds database configuration
type DatabaseConfig struct {
	Path           string `mapstructure:"path"`
	MaxConnections int    `mapstructure:"max_connections"`
	BusyTimeout    int    `mapstructure:"busy_timeout"`
	EnableWAL      bool   `mapstructure:"enable_wal"`
}

// MonitorConfig holds monitoring configuration
type MonitorConfig struct {
	MaxMonitorsPerUser    int `mapstructure:"max_monitors_per_user"`
	DefaultCheckInterval  int `mapstructure:"default_check_interval"`
	MinCheckInterval      int `mapstructure:"min_check_interval"`
	MaxCheckInterval      int `mapstructure:"max_check_interval"`
	MaxConcurrentMonitors int `mapstructure:"max_concurrent_monitors"`
	WorkerPoolSize        int `mapstructure:"worker_pool_size"`
}

// AlertConfig holds alert system configuration
type AlertConfig struct {
	QueueSize                  int           `mapstructure:"queue_size"`
	DedupWindow                int           `mapstructure:"dedup_window"`
	MaxAlertsPerUserPerMinute  int           `mapstructure:"max_alerts_per_user_per_minute"`
	RetryAttempts              int           `mapstructure:"retry_attempts"`
	RetryDelay                 time.Duration `mapstructure:"retry_delay"`
}

// ChainConfig holds blockchain client configuration
type ChainConfig struct {
	ConnectionTimeout time.Duration `mapstructure:"connection_timeout"`
	RequestTimeout    time.Duration `mapstructure:"request_timeout"`
	MaxRetries        int           `mapstructure:"max_retries"`
	RetryBackoff      time.Duration `mapstructure:"retry_backoff"`
	RateLimit         RateLimitConfig `mapstructure:"rate_limit"`
}

// RateLimitConfig holds rate limiting configuration
type RateLimitConfig struct {
	RequestsPerSecond int `mapstructure:"requests_per_second"`
	Burst             int `mapstructure:"burst"`
}

// LoggingConfig holds logging configuration
type LoggingConfig struct {
	Level      string `mapstructure:"level"`
	Format     string `mapstructure:"format"`
	Output     string `mapstructure:"output"`
	FilePath   string `mapstructure:"file_path"`
	MaxSize    int    `mapstructure:"max_size"`
	MaxBackups int    `mapstructure:"max_backups"`
	MaxAge     int    `mapstructure:"max_age"`
}

// HealthConfig holds health check configuration
type HealthConfig struct {
	CheckInterval time.Duration `mapstructure:"check_interval"`
	Endpoints     []string      `mapstructure:"endpoints"`
}

// Load loads configuration from file and environment variables
func Load() (*Config, error) {
	v := viper.New()

	// Set config file paths
	v.SetConfigName("config")
	v.SetConfigType("yaml")
	v.AddConfigPath("./configs")
	v.AddConfigPath(".")

	// Set default values
	setDefaults(v)

	// Allow environment variable override
	v.AutomaticEnv()

	// Read config file
	if err := v.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			return nil, fmt.Errorf("failed to read config file: %w", err)
		}
		// Config file not found, use defaults and env vars
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	// Override with environment variables
	if token := os.Getenv("TELEGRAM_BOT_TOKEN"); token != "" {
		cfg.Telegram.BotToken = token
	}

	// Validate configuration
	if err := validate(&cfg); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	return &cfg, nil
}

// setDefaults sets default configuration values
func setDefaults(v *viper.Viper) {
	// App defaults
	v.SetDefault("app.name", "TeleAlert")
	v.SetDefault("app.version", "1.0.0")
	v.SetDefault("app.environment", "development")

	// Telegram defaults
	v.SetDefault("telegram.api_timeout", "30s")
	v.SetDefault("telegram.max_concurrent_sends", 10)

	// Database defaults
	v.SetDefault("database.path", "./data/telealert.db")
	v.SetDefault("database.max_connections", 25)
	v.SetDefault("database.busy_timeout", 5000)
	v.SetDefault("database.enable_wal", true)

	// Monitor defaults
	v.SetDefault("monitor.max_monitors_per_user", 50)
	v.SetDefault("monitor.default_check_interval", 60)
	v.SetDefault("monitor.min_check_interval", 30)
	v.SetDefault("monitor.max_check_interval", 3600)
	v.SetDefault("monitor.max_concurrent_monitors", 100)
	v.SetDefault("monitor.worker_pool_size", 20)

	// Alert defaults
	v.SetDefault("alert.queue_size", 10000)
	v.SetDefault("alert.dedup_window", 300)
	v.SetDefault("alert.max_alerts_per_user_per_minute", 30)
	v.SetDefault("alert.retry_attempts", 3)
	v.SetDefault("alert.retry_delay", "5s")

	// Chain defaults
	v.SetDefault("chain.connection_timeout", "30s")
	v.SetDefault("chain.request_timeout", "15s")
	v.SetDefault("chain.max_retries", 3)
	v.SetDefault("chain.retry_backoff", "2s")
	v.SetDefault("chain.rate_limit.requests_per_second", 10)
	v.SetDefault("chain.rate_limit.burst", 20)

	// Logging defaults
	v.SetDefault("logging.level", "info")
	v.SetDefault("logging.format", "json")
	v.SetDefault("logging.output", "stdout")
	v.SetDefault("logging.file_path", "./logs/telealert.log")
	v.SetDefault("logging.max_size", 100)
	v.SetDefault("logging.max_backups", 3)
	v.SetDefault("logging.max_age", 28)

	// Health defaults
	v.SetDefault("health.check_interval", "60s")
	v.SetDefault("health.endpoints", []string{"/health", "/metrics"})
}

// validate validates the configuration
func validate(cfg *Config) error {
	if cfg.Telegram.BotToken == "" {
		return fmt.Errorf("telegram bot token is required")
	}

	if cfg.Monitor.MinCheckInterval > cfg.Monitor.MaxCheckInterval {
		return fmt.Errorf("min_check_interval cannot be greater than max_check_interval")
	}

	return nil
}
