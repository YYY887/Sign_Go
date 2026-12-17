// Package config loads and validates process configuration.
package config

import (
	"bufio"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"signweb/internal/domain/checkin"
)

// Config contains startup dependencies and paths.
type Config struct {
	Addr                   string
	AdminPassword          string
	DataKey                []byte
	DataFile               string
	DefaultAutoRenew       bool
	DefaultRenewBeforeDays int
	InitialSettings        checkin.Settings
	WebDist                string
	SchoolBaseURL          string
}

// Load reads environment variables and rejects missing credentials.
func Load() (Config, error) {
	return LoadFile(".env")
}

// LoadFile reads defaults from the specified file; exported environment variables win.
func LoadFile(path string) (Config, error) {
	return loadFile(path, true)
}

func loadFile(path string, requireAdmin bool) (Config, error) {
	if err := loadDotenv(path); err != nil {
		return Config{}, err
	}
	c := Config{
		Addr:          env("APP_ADDR", "127.0.0.1:8080"),
		AdminPassword: os.Getenv("APP_ADMIN_PASSWORD"),
		DataFile:      env("APP_DB_PATH", "data/signweb.db"),
		WebDist:       env("WEB_DIST", "web/dist"),
		SchoolBaseURL: env("SCHOOL_BASE_URL", "https://xhbcs.henau.edu.cn"),
	}
	if requireAdmin && (strings.TrimSpace(c.AdminPassword) == "" || c.AdminPassword == "请换成管理密码") {
		return c, errors.New("APP_ADMIN_PASSWORD 必须设置为管理密码")
	}
	key, err := base64.StdEncoding.DecodeString(os.Getenv("APP_DATA_KEY"))
	if err != nil || len(key) != 32 {
		return c, errors.New("APP_DATA_KEY 必须是 32 字节随机数的标准 Base64")
	}
	c.DataKey = key
	c.DefaultAutoRenew = env("AUTO_RENEW_ENABLED", "true") == "true"
	days, err := strconv.Atoi(env("AUTO_RENEW_DAYS", "3"))
	if err != nil || days < 0 || days > 365 {
		return c, errors.New("AUTO_RENEW_DAYS 必须在 0 到 365 之间")
	}
	c.DefaultRenewBeforeDays = days
	initial := checkin.DefaultState().Settings
	initial.AutoCheckin = env("AUTO_CHECKIN_ENABLED", "false") == "true"
	initial.CheckinTime = env("AUTO_CHECKIN_TIME", initial.CheckinTime)
	if _, err := time.Parse("15:04", initial.CheckinTime); err != nil {
		return c, errors.New("AUTO_CHECKIN_TIME 必须是 HH:MM")
	}
	initial.RenewTime = env("AUTO_RENEW_TIME", initial.RenewTime)
	if _, err := time.Parse("15:04", initial.RenewTime); err != nil {
		return c, errors.New("AUTO_RENEW_TIME 必须是 HH:MM")
	}
	initial.SMTP.Enabled = env("SMTP_ENABLED", "false") == "true"
	initial.SMTP.Host = os.Getenv("SMTP_HOST")
	initial.SMTP.Port, err = strconv.Atoi(env("SMTP_PORT", "465"))
	if err != nil || initial.SMTP.Port < 1 || initial.SMTP.Port > 65535 {
		return c, errors.New("SMTP_PORT 无效")
	}
	initial.SMTP.TLSMode = env("SMTP_TLS_MODE", "tls")
	if initial.SMTP.TLSMode != "tls" && initial.SMTP.TLSMode != "starttls" {
		return c, errors.New("SMTP_TLS_MODE 必须是 tls 或 starttls")
	}
	initial.SMTP.Username = os.Getenv("SMTP_USERNAME")
	initial.SMTP.Password = os.Getenv("SMTP_PASSWORD")
	initial.SMTP.From = os.Getenv("SMTP_FROM")
	initial.SMTP.To = os.Getenv("SMTP_TO")
	c.InitialSettings = initial
	if !strings.HasPrefix(c.SchoolBaseURL, "https://") {
		return c, fmt.Errorf("SCHOOL_BASE_URL 必须使用 https")
	}
	c.SchoolBaseURL = strings.TrimRight(c.SchoolBaseURL, "/")
	return c, nil
}

// loadDotenv reads local defaults without overriding an exported environment variable.
func loadDotenv(path string) error {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("读取 .env 失败: %w", err)
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if !ok || key == "" {
			return errors.New(".env 存在无效配置行")
		}
		value = strings.TrimSpace(value)
		if len(value) >= 2 && ((value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'')) {
			value = value[1 : len(value)-1]
		}
		if _, exists := os.LookupEnv(key); !exists {
			if err := os.Setenv(key, value); err != nil {
				return err
			}
		}
	}
	return scanner.Err()
}

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
