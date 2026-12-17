package config

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func desktopEnvironment(t *testing.T) {
	t.Helper()
	for _, key := range []string{"APP_ADDR", "APP_ADMIN_PASSWORD", "APP_DATA_KEY", "APP_DB_PATH", "WEB_DIST", "SCHOOL_BASE_URL", "AUTO_CHECKIN_ENABLED", "AUTO_CHECKIN_TIME", "AUTO_RENEW_TIME", "AUTO_RENEW_ENABLED", "AUTO_RENEW_DAYS", "SMTP_ENABLED", "SMTP_HOST", "SMTP_PORT", "SMTP_TLS_MODE", "SMTP_USERNAME", "SMTP_PASSWORD", "SMTP_FROM", "SMTP_TO", "DESKTOP_BACKGROUND_TASKS"} {
		value, found := os.LookupEnv(key)
		os.Unsetenv(key)
		t.Cleanup(func() {
			if found {
				os.Setenv(key, value)
			} else {
				os.Unsetenv(key)
			}
		})
	}
}

func desktopFixture(t *testing.T, extra string) string {
	t.Helper()
	base := t.TempDir()
	if err := os.MkdirAll(filepath.Join(base, "data"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "data", "signweb.db"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	values := "APP_ADMIN_PASSWORD=fixture-password\nAPP_DATA_KEY=" + base64.StdEncoding.EncodeToString(make([]byte, 32)) + "\n" + extra
	if err := os.WriteFile(filepath.Join(base, ".env"), []byte(values), 0600); err != nil {
		t.Fatal(err)
	}
	return base
}

func TestDesktopPathsAreRelativeToPortableDirectory(t *testing.T) {
	desktopEnvironment(t)
	base := desktopFixture(t, "")
	cfg, err := LoadDesktop(base)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DataFile != filepath.Join(base, "data", "signweb.db") || !cfg.BackgroundTasks || cfg.WebDist != "" {
		t.Fatal("incorrect desktop paths or default task settings")
	}
}

func TestDesktopRejectsMissingSnapshotAndBadTaskFlag(t *testing.T) {
	for _, test := range []struct{ name, extra, want string }{
		{"missing-db", "APP_DB_PATH=missing.db\n", "SQLite"},
		{"bad-task-flag", "DESKTOP_BACKGROUND_TASKS=perhaps\n", "DESKTOP_BACKGROUND_TASKS"},
	} {
		t.Run(test.name, func(t *testing.T) {
			desktopEnvironment(t)
			base := desktopFixture(t, test.extra)
			if _, err := LoadDesktop(base); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("expected %s error, got %v", test.want, err)
			}
		})
	}
}

func TestDesktopEnvironmentOverrideCanSuspendTasks(t *testing.T) {
	desktopEnvironment(t)
	base := desktopFixture(t, "DESKTOP_BACKGROUND_TASKS=true\n")
	t.Setenv("DESKTOP_BACKGROUND_TASKS", "false")
	cfg, err := LoadDesktop(base)
	if err != nil || cfg.BackgroundTasks {
		t.Fatalf("explicit environment override was not honored: %v", err)
	}
}

func TestDesktopRequiresConfigurationFile(t *testing.T) {
	desktopEnvironment(t)
	if _, err := LoadDesktop(t.TempDir()); err == nil {
		t.Fatal("missing configuration was accepted")
	}
}

func TestExplicitInitializationNeverOverwritesDatabase(t *testing.T) {
	desktopEnvironment(t)
	base := desktopFixture(t, "")
	if _, err := LoadDesktopForInitialization(base); err == nil {
		t.Fatal("initialization accepted an existing database")
	}
	if err := os.Remove(filepath.Join(base, "data", "signweb.db")); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadDesktopForInitialization(base); err != nil {
		t.Fatalf("explicit empty database initialization rejected: %v", err)
	}
	if _, err := LoadDesktop(base); err == nil {
		t.Fatal("normal startup implicitly accepted a missing database")
	}
}

func TestDesktopDoesNotRequireAnAdminPassword(t *testing.T) {
	desktopEnvironment(t)
	base := desktopFixture(t, "")
	path := filepath.Join(base, ".env")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	content = []byte(strings.ReplaceAll(string(content), "APP_ADMIN_PASSWORD=fixture-password\n", ""))
	if err := os.WriteFile(path, content, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadDesktop(base); err != nil {
		t.Fatalf("desktop still needs an admin password: %v", err)
	}
	if _, err := LoadFile(path); err == nil {
		t.Fatal("server no longer requires a configured admin password")
	}
}

func TestInstalledDirectoryKeepsDataSeparateFromProgram(t *testing.T) {
	base := t.TempDir()
	t.Setenv("LOCALAPPDATA", filepath.Join(base, "user-data"))
	program := filepath.Join(base, "Programs", "SignHelpYou")
	directory, err := DesktopDirectory(program)
	if err != nil || directory != filepath.Join(base, "user-data", "SignHelpYou") {
		t.Fatalf("unexpected installed data path: %s, %v", directory, err)
	}
	portable := desktopFixture(t, "")
	directory, err = DesktopDirectory(portable)
	if err != nil || directory != portable {
		t.Fatal("portable data directory compatibility was lost")
	}
}
