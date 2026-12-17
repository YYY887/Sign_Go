package desktopdata

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"signweb/config"
	"signweb/internal/infrastructure/persistence"
)

func cleanEnvironment(t *testing.T) {
	t.Helper()
	keys := []string{"APP_DATA_KEY", "APP_DB_PATH", "APP_ADMIN_PASSWORD", "DESKTOP_BACKGROUND_TASKS"}
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(key, "APP_") || strings.HasPrefix(key, "SMTP_") || strings.HasPrefix(key, "AUTO_") {
			keys = append(keys, key)
		}
	}
	seen := map[string]bool{}
	for _, key := range keys {
		if seen[key] {
			continue
		}
		seen[key] = true
		value, exists := os.LookupEnv(key)
		os.Unsetenv(key)
		t.Cleanup(func() {
			if exists {
				os.Setenv(key, value)
			} else {
				os.Unsetenv(key)
			}
		})
	}
}

func TestFreshInstallCreatesUsableEncryptedDatabaseWithoutPassword(t *testing.T) {
	cleanEnvironment(t)
	base := t.TempDir()
	created, err := Prepare(base)
	if err != nil || !created {
		t.Fatalf("fresh setup failed: %v", err)
	}
	cfg, err := config.LoadDesktop(base)
	if err != nil || cfg.AdminPassword != "" || len(cfg.DataKey) != 32 {
		t.Fatal("fresh desktop config needs a password or has no valid key")
	}
	store, err := persistence.NewStore(cfg.DataFile, cfg.DataKey, cfg.InitialSettings)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	state, err := store.Load(context.Background())
	if err != nil || len(state.Accounts) != 0 || state.Settings.AutoCheckin {
		t.Fatal("new local database is not usable")
	}
	before, _ := os.ReadFile(filepath.Join(base, ".env"))
	created, err = Prepare(base)
	after, _ := os.ReadFile(filepath.Join(base, ".env"))
	if err != nil || created || string(before) != string(after) {
		t.Fatal("startup overwrote existing configuration")
	}
}

func TestMissingKeyNeverReplacesExistingDatabase(t *testing.T) {
	cleanEnvironment(t)
	base := t.TempDir()
	path := filepath.Join(base, "data", "signweb.db")
	os.MkdirAll(filepath.Dir(path), 0700)
	os.WriteFile(path, []byte("existing-data-marker"), 0600)
	if _, err := Prepare(base); err == nil {
		t.Fatal("existing database was accepted without its key")
	}
	raw, _ := os.ReadFile(path)
	if string(raw) != "existing-data-marker" {
		t.Fatal("existing database was overwritten")
	}
}
