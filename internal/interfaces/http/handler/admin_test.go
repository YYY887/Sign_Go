package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	app "signweb/internal/application/checkin"
	domain "signweb/internal/domain/checkin"
)

func newAdminTestHandler(t *testing.T, repo *testRepo, dist string) *Handler {
	t.Helper()
	service, err := app.NewService(context.Background(), repo, testSchool{}, testNotifier{}, slog.New(slog.NewTextHandler(io.Discard, nil)), true, 3)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := New(service, "bootstrap-password", dist, slog.New(slog.NewTextHandler(io.Discard, nil)), bytes.Repeat([]byte{7}, 32), newTestLoginProtector(t))
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

func performRequest(handler http.Handler, method, path, body, session string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if session != "" {
		request.Header.Set("Authorization", "Bearer "+session)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func loginSession(t *testing.T, handler http.Handler, body string) (string, time.Time) {
	t.Helper()
	response := submitEncryptedLogin(t, handler, body)
	if response.Code != http.StatusOK {
		t.Fatalf("login status %d: %s", response.Code, response.Body.String())
	}
	var result struct {
		Session   string    `json:"session"`
		ExpiresAt time.Time `json:"expiresAt"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || len(strings.Split(result.Session, ".")) != 3 {
		t.Fatalf("invalid JWT response: %v", err)
	}
	return result.Session, result.ExpiresAt
}

func TestMailTestRequiresAdminAndSavedSMTP(t *testing.T) {
	handler := newAdminTestHandler(t, &testRepo{state: domain.DefaultState()}, t.TempDir()).Routes()
	if response := performRequest(handler, http.MethodPost, "/api/mail/test", `{"to":"test@example.com"}`, ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("mail test accepted without admin session: %d", response.Code)
	}
	token, _ := loginSession(t, handler, `{"password":"bootstrap-password"}`)
	if response := performRequest(handler, http.MethodPost, "/api/mail/test", `{"to":"test@example.com"}`, token); response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "SMTP") {
		t.Fatalf("mail test did not explain disabled SMTP: %d %s", response.Code, response.Body.String())
	}
}

func TestAdminJWTpersistsAcrossRestartAndRotates(t *testing.T) {
	repo := &testRepo{state: domain.DefaultState()}
	handler := newAdminTestHandler(t, repo, t.TempDir()).Routes()
	oldToken, expiry := loginSession(t, handler, `{"password":"bootstrap-password"}`)
	if remaining := time.Until(expiry); remaining < 29*24*time.Hour || remaining > 31*24*time.Hour {
		t.Fatalf("unexpected session lifetime: %s", remaining)
	}
	restarted := newAdminTestHandler(t, repo, t.TempDir()).Routes()
	if response := performRequest(restarted, http.MethodGet, "/api/admin", "", oldToken); response.Code != http.StatusOK {
		t.Fatalf("JWT did not survive restart: %d", response.Code)
	}
	response := performRequest(restarted, http.MethodPut, "/api/admin", `{"email":"admin@example.com","currentPassword":"wrong","newPassword":"new-long-password"}`, oldToken)
	if response.Code != http.StatusForbidden {
		t.Fatalf("accepted wrong current password: %d", response.Code)
	}
	response = performRequest(restarted, http.MethodPut, "/api/admin", `{"email":"admin@example.com","currentPassword":"bootstrap-password","newPassword":"new-long-password"}`, oldToken)
	if response.Code != http.StatusOK {
		t.Fatalf("admin update failed: %d %s", response.Code, response.Body.String())
	}
	if repo.state.Settings.AdminPasswordHash == "" || strings.Contains(repo.state.Settings.AdminPasswordHash, "new-long-password") || repo.state.Settings.AdminSessionVersion == "" {
		t.Fatal("password or token generation was not stored safely")
	}
	if response := performRequest(restarted, http.MethodGet, "/api/admin", "", oldToken); response.Code != http.StatusUnauthorized {
		t.Fatalf("old JWT remained valid: %d", response.Code)
	}
	if response := submitEncryptedLogin(t, restarted, `{"email":"admin@example.com","password":"bootstrap-password"}`); response.Code != http.StatusUnauthorized {
		t.Fatalf("bootstrap password remained valid: %d", response.Code)
	}
	if response := submitEncryptedLogin(t, restarted, `{"password":"new-long-password"}`); response.Code != http.StatusUnauthorized {
		t.Fatalf("configured email was not required: %d", response.Code)
	}
	newToken, _ := loginSession(t, restarted, `{"email":"admin@example.com","password":"new-long-password"}`)
	response = performRequest(restarted, http.MethodGet, "/api/admin", "", newToken)
	if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte(`"email":"admin@example.com"`)) || bytes.Contains(response.Body.Bytes(), []byte("adminPasswordHash")) || bytes.Contains(response.Body.Bytes(), []byte("adminSessionVersion")) {
		t.Fatalf("admin state leaked credentials or email missing: %d %s", response.Code, response.Body.String())
	}
	restartedAgain := newAdminTestHandler(t, repo, t.TempDir()).Routes()
	if response := performRequest(restartedAgain, http.MethodGet, "/api/admin", "", newToken); response.Code != http.StatusOK {
		t.Fatalf("new JWT did not survive restart: %d", response.Code)
	}
	replacement := "x"
	if newToken[len(newToken)-1] == 'x' {
		replacement = "y"
	}
	tampered := newToken[:len(newToken)-1] + replacement
	if response := performRequest(restartedAgain, http.MethodGet, "/api/admin", "", tampered); response.Code != http.StatusUnauthorized {
		t.Fatalf("tampered JWT accepted: %d", response.Code)
	}
}

func TestAdminRoutesReturn404AndDenyIndexing(t *testing.T) {
	dist := t.TempDir()
	if err := os.WriteFile(filepath.Join(dist, "index.html"), []byte("<html>admin-app</html>"), 0600); err != nil {
		t.Fatal(err)
	}
	handler := newAdminTestHandler(t, &testRepo{state: domain.DefaultState()}, dist).Routes()
	for _, path := range []string{"/", "/unknown", "/mytx/not-real"} {
		response := performRequest(handler, http.MethodGet, path, "", "")
		if response.Code != http.StatusNotFound || bytes.Contains(response.Body.Bytes(), []byte("admin-app")) {
			t.Fatalf("%s should be 404: %d", path, response.Code)
		}
	}
	for _, path := range []string{"/mytx", "/mytx/overview", "/mytx/admin"} {
		response := performRequest(handler, http.MethodGet, path, "", "")
		if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte("admin-app")) || !strings.Contains(response.Header().Get("X-Robots-Tag"), "noindex") {
			t.Fatalf("%s should serve unindexed SPA: %d", path, response.Code)
		}
	}
	robots := performRequest(handler, http.MethodGet, "/robots.txt", "", "")
	if robots.Code != http.StatusOK || !strings.Contains(robots.Body.String(), "Disallow: /") {
		t.Fatalf("robots.txt invalid: %d", robots.Code)
	}
	request := httptest.NewRequest(http.MethodGet, "/mytx", nil)
	request.Header.Set("User-Agent", "Baiduspider/2.0")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("crawler was not blocked: %d", response.Code)
	}
}
