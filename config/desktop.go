package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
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
	cfg, err := LoadFile(path)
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
