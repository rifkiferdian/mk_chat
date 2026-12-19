package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	CORSOrigins       string
	App               App
	Database          Database
	Session           Session
	Auth              Auth
	Storage           Storage
	Push              Push
	Bootstrap         Bootstrap
	ChatEncryptionKey string
	LogLevel          slog.Level
}

type App struct{ Name, Environment, Address, BaseURL string }
type Push struct {
	Enabled                    bool
	CredentialsFile, ProjectID string
}
type Database struct {
	Host, Port, Name, User, Password string
	MaxOpenConns, MaxIdleConns       int
	ConnMaxLifetime, QueryTimeout    time.Duration
}
type Session struct {
	Secret string
	TTL    time.Duration
}
type Auth struct {
	LoginAttempts, LoginIPAttempts int
	LoginWindow                    time.Duration
}
type Storage struct {
	Path           string
	MaxUploadBytes int64
}
type Bootstrap struct{ Email, EmployeeCode, Name, Password string }

func Load() (Config, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return Config{}, fmt.Errorf("load .env: %w", err)
	}
	c := Config{
		CORSOrigins: get("CORS_ALLOWED_ORIGINS", "http://localhost:5173"),
		Push:        Push{Enabled: strings.EqualFold(get("PUSH_ENABLED", "false"), "true"), CredentialsFile: get("FIREBASE_CREDENTIALS_FILE", ""), ProjectID: get("FIREBASE_PROJECT_ID", "")},
		App:         App{get("APP_NAME", "Company Chat"), get("APP_ENV", "development"), get("APP_ADDR", ":8080"), get("APP_BASE_URL", "http://localhost:8080")},
		Database: Database{
			Host: get("DB_HOST", "127.0.0.1"), Port: get("DB_PORT", "3306"), Name: get("DB_NAME", "company_chat"), User: get("DB_USER", "root"), Password: os.Getenv("DB_PASSWORD"),
			MaxOpenConns: getInt("DB_MAX_OPEN_CONNS", 25), MaxIdleConns: getInt("DB_MAX_IDLE_CONNS", 10),
			ConnMaxLifetime: time.Duration(getInt("DB_CONN_MAX_LIFETIME_MINUTES", 5)) * time.Minute,
			QueryTimeout:    time.Duration(getInt("DB_QUERY_TIMEOUT_SECONDS", 5)) * time.Second,
		},
		Session:           Session{Secret: os.Getenv("SESSION_SECRET"), TTL: time.Duration(getInt("SESSION_TTL_HOURS", 24)) * time.Hour},
		Auth:              Auth{LoginAttempts: getInt("LOGIN_RATE_LIMIT", 5), LoginIPAttempts: getInt("LOGIN_IP_RATE_LIMIT", 30), LoginWindow: time.Duration(getInt("LOGIN_RATE_WINDOW_MINUTES", 15)) * time.Minute},
		Storage:           Storage{Path: get("STORAGE_PATH", "./storage"), MaxUploadBytes: int64(getInt("MAX_UPLOAD_MB", 20)) * 1024 * 1024},
		Bootstrap:         Bootstrap{Email: strings.TrimSpace(os.Getenv("BOOTSTRAP_ADMIN_EMAIL")), EmployeeCode: strings.TrimSpace(os.Getenv("BOOTSTRAP_ADMIN_EMPLOYEE_CODE")), Name: strings.TrimSpace(os.Getenv("BOOTSTRAP_ADMIN_NAME")), Password: os.Getenv("BOOTSTRAP_ADMIN_PASSWORD")},
		ChatEncryptionKey: os.Getenv("CHAT_ENCRYPTION_KEY"),
		LogLevel:          parseLogLevel(get("LOG_LEVEL", "info")),
	}
	if err := c.Validate(); err != nil {
		return Config{}, err
	}
	return c, nil
}

func (c Config) Validate() error {
	if c.Push.Enabled && (c.Push.CredentialsFile == "" || c.Push.ProjectID == "") {
		return errors.New("FIREBASE_CREDENTIALS_FILE and FIREBASE_PROJECT_ID are required when PUSH_ENABLED=true")
	}
	if c.App.Name == "" || c.App.Address == "" {
		return errors.New("APP_NAME and APP_ADDR are required")
	}
	if c.Database.Host == "" || c.Database.Name == "" || c.Database.User == "" {
		return errors.New("DB_HOST, DB_NAME, and DB_USER are required")
	}
	if c.Database.QueryTimeout <= 0 {
		return errors.New("DB_QUERY_TIMEOUT_SECONDS must be positive")
	}
	if len(c.Session.Secret) < 32 {
		return errors.New("SESSION_SECRET must contain at least 32 characters")
	}
	b := c.Bootstrap
	any := b.Email != "" || b.EmployeeCode != "" || b.Name != "" || b.Password != ""
	all := b.Email != "" && b.EmployeeCode != "" && b.Name != "" && b.Password != ""
	if any && !all {
		return errors.New("all BOOTSTRAP_ADMIN_* variables are required when bootstrap is enabled")
	}
	if all && len(b.Password) < 12 {
		return errors.New("BOOTSTRAP_ADMIN_PASSWORD must contain at least 12 characters")
	}
	return nil
}

func get(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
func getInt(key string, fallback int) int {
	v, err := strconv.Atoi(os.Getenv(key))
	if err != nil || v <= 0 {
		return fallback
	}
	return v
}
func parseLogLevel(v string) slog.Level {
	var level slog.Level
	if err := level.UnmarshalText([]byte(v)); err != nil {
		return slog.LevelInfo
	}
	return level
}
