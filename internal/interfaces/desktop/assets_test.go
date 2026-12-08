package desktop

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"signweb/internal/application/auth"
	app "signweb/internal/application/checkin"
	domain "signweb/internal/domain/checkin"
	"signweb/internal/infrastructure/mailer"
	"signweb/internal/infrastructure/persistence"
	"signweb/internal/infrastructure/school"
	"signweb/internal/interfaces/http/handler"
)

func testAssets() fstest.MapFS {
	return fstest.MapFS{
		"index.html":       {Data: []byte("<!doctype html><html><body>desktop test</body></html>")},
		"assets/test.js":   {Data: []byte("console.log('fixture')")},
		"signflow-cat.png": {Data: []byte("image")},
	}
}

func TestDesktopServesSPAAndDoesNotExposePrivateFiles(t *testing.T) {
	h, err := NewHandler(context.Background(), http.NotFoundHandler(), testAssets())
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/", "/mytx", "/mytx/accounts", "/mytx/mail-history", "/mytx/admin"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != 200 || !strings.Contains(w.Body.String(), "desktop test") {
			t.Errorf("SPA route %s failed: %d", path, w.Code)
		}
	}
	for _, path := range []string{"/.env", "/data/signweb.db", "/mytx/unknown", "/assets/../index.html"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != 404 {
			t.Errorf("private or invalid path %s returned %d", path, w.Code)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatal("static endpoint accepted a mutation")
	}
}

func TestDesktopKeepsExistingAPIAuthentication(t *testing.T) {
	key := make([]byte, 32)
	store, err := persistence.NewStore(filepath.Join(t.TempDir(), "fixture.db"), key, domain.DefaultState().Settings)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	service, err := app.NewService(context.Background(), store, school.NewClient("https://unused.invalid"), mailer.Sender{}, logger, true, 3)
	if err != nil {
		t.Fatal(err)
	}
	protector, err := auth.NewLoginProtector()
	if err != nil {
		t.Fatal(err)
	}
	api, err := handler.New(service, "fixture-password", "", logger, key, protector)
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewHandler(context.Background(), api.Routes(), testAssets())
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/accounts", "/api/accounts/anything/tokens", "/api/mail/history", "/api/admin"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusUnauthorized {
			t.Errorf("%s bypassed authentication: %d", path, w.Code)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"password":"fixture-password"}`)))
	if w.Code != http.StatusBadRequest {
		t.Fatal("desktop accepted an unencrypted login")
	}
}

func TestDesktopShutdownCancelsRequests(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	started := make(chan struct{})
	done := make(chan struct{})
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	h, err := NewHandler(ctx, api, testAssets())
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		defer close(done)
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/fixture", nil))
	}()
	<-started
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("shutdown did not cancel the API request")
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/fixture", nil))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatal("a request started after shutdown")
	}
}
