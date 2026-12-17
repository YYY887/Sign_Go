// Package desktopdata prepares a new desktop data directory without changing
// existing configuration, account records or encryption keys.
package desktopdata

import (
	"fmt"

	"signweb/config"
	"signweb/internal/infrastructure/persistence"
)

// Prepare creates a key and empty SQLite database only for a fresh installation.
func Prepare(directory string) (bool, error) {
	created, err := config.CreateDesktopConfig(directory)
	if err != nil || !created {
		return created, err
	}
	cfg, err := config.LoadDesktopForInitialization(directory)
	if err != nil {
		return true, err
	}
	store, err := persistence.NewStore(cfg.DataFile, cfg.DataKey, cfg.InitialSettings)
	if err != nil {
		return true, fmt.Errorf("初始化桌面数据库: %w", err)
	}
	return true, store.Close()
}
