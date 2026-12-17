package config

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Desktop contains the portable application's configuration and writable paths.
type Desktop struct {
	Config
	Directory       string
	BackgroundTasks bool
}

// LoadDesktop resolves configuration and database paths relative to the data directory,
// never relative to the shell's current directory. It requires an existing database
// so a missing server snapshot cannot silently produce an empty application.
func LoadDesktop(directory string) (Desktop, error) {
	return loadDesktop(directory, false)
}

// LoadDesktopForInitialization permits creating a new database only when the
// caller explicitly requested initialization and supplied a valid .env.
func LoadDesktopForInitialization(directory string) (Desktop, error) {
	return loadDesktop(directory, true)
}

func loadDesktop(directory string, initialize bool) (Desktop, error) {
	base, err := filepath.Abs(directory)
	if err != nil {
		return Desktop{}, fmt.Errorf("解析桌面数据目录: %w", err)
	}
	path := filepath.Join(base, ".env")
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		return Desktop{}, errors.New("桌面数据目录缺少 .env，请将配套配置和 data 目录放在 EXE 旁边")
	}
	cfg, err := loadFile(path, false)
	if err != nil {
		return Desktop{}, err
	}
	if !filepath.IsAbs(cfg.DataFile) {
		cfg.DataFile = filepath.Join(base, cfg.DataFile)
	}
	info, statErr := os.Stat(cfg.DataFile)
	if initialize {
		if !errors.Is(statErr, os.ErrNotExist) {
			return Desktop{}, errors.New("数据库已经存在或路径不可用，初始化不会覆盖已有数据")
		}
	} else if statErr != nil || info.IsDir() {
		return Desktop{}, errors.New("找不到 SQLite 数据库，请复制配套 data 目录；新用户可使用 --init 初始化")
	}
	background, err := strconv.ParseBool(env("DESKTOP_BACKGROUND_TASKS", "true"))
	if err != nil {
		return Desktop{}, errors.New("DESKTOP_BACKGROUND_TASKS 必须是 true 或 false")
	}
	// The embedded Wails asset server supplies the frontend; no HTTP port is opened.
	cfg.WebDist = ""
	return Desktop{Config: cfg, Directory: base, BackgroundTasks: background}, nil
}

// DesktopDirectory preserves portable installations, otherwise selecting the
// current user's application data directory independently of the install path.
func DesktopDirectory(executableDirectory string) (string, error) {
	for _, name := range []string{".env", filepath.Join("data", "signweb.db")} {
		if _, err := os.Stat(filepath.Join(executableDirectory, name)); err == nil {
			return executableDirectory, nil
		}
	}
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		var err error
		base, err = os.UserConfigDir()
		if err != nil {
			return "", fmt.Errorf("读取用户数据目录: %w", err)
		}
	}
	return filepath.Join(base, "SignHelpYou"), nil
}

// CreateDesktopConfig creates a fresh local key without requiring a login
// password. Existing configurations and orphaned databases are never replaced.
func CreateDesktopConfig(directory string) (bool, error) {
	path := filepath.Join(directory, ".env")
	if info, err := os.Stat(path); err == nil {
		if info.IsDir() {
			return false, errors.New(".env 必须是配置文件")
		}
		return false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	dataPath := env("APP_DB_PATH", "data/signweb.db")
	if strings.ContainsAny(dataPath, "\r\n") {
		return false, errors.New("APP_DB_PATH 包含无效字符")
	}
	resolved := dataPath
	if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(directory, resolved)
	}
	if _, err := os.Stat(resolved); err == nil || !errors.Is(err, os.ErrNotExist) {
		return false, errors.New("数据库已存在但缺少配套密钥，请恢复原来的 .env")
	}
	key := os.Getenv("APP_DATA_KEY")
	if key == "" {
		raw := make([]byte, 32)
		if _, err := rand.Read(raw); err != nil {
			return false, err
		}
		key = base64.StdEncoding.EncodeToString(raw)
	}
	if raw, err := base64.StdEncoding.DecodeString(key); err != nil || len(raw) != 32 {
		return false, errors.New("APP_DATA_KEY 必须是 32 字节随机数的标准 Base64")
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		return false, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return false, fmt.Errorf("创建桌面配置: %w", err)
	}
	_, writeErr := fmt.Fprintf(file, "APP_DATA_KEY=%s\nAPP_DB_PATH=%s\nDESKTOP_BACKGROUND_TASKS=true\n", key, dataPath)
	closeErr := file.Close()
	return true, errors.Join(writeErr, closeErr)
}
