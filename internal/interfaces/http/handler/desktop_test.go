package handler

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	app "signweb/internal/application/checkin"
	domain "signweb/internal/domain/checkin"
)

func TestDesktopAPIWorksWithoutPasswordOrJWT(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	service, err := app.NewService(context.Background(), &testRepo{state: domain.DefaultState()}, testSchool{}, testNotifier{}, logger, true, 3)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	local, err := NewDesktop(service, logger)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/overview", "/api/accounts", "/api/events", "/api/automation", "/api/mail/settings", "/api/mail/history"} {
		w := httptest.NewRecorder()
		local.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusOK {
			t.Errorf("local API %s requires authentication: %d", path, w.Code)
		}
	}
	w := httptest.NewRecorder()
	local.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/api/automation", bytes.NewBufferString(`{"autoCheckin":false,"checkinTime":"21:35","renewTime":"08:30"}`)))
	if w.Code != http.StatusOK || service.Settings().CheckinTime != "21:35" {
		t.Fatal("local settings could not be saved without a password")
	}
	for _, path := range []string{"/api/login", "/api/login/challenge", "/api/admin"} {
		w = httptest.NewRecorder()
		local.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusNotFound {
			t.Errorf("desktop exposed web login/admin route %s", path)
		}
	}
}

func TestDesktopTrustCannotBeForgedWithRequestHeaders(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	service, err := app.NewService(context.Background(), &testRepo{state: domain.DefaultState()}, testSchool{}, testNotifier{}, logger, true, 3)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	h := &Handler{service: service, logger: logger, desktop: true}
	r := httptest.NewRequest(http.MethodGet, "/api/accounts?desktop=true", nil)
	r.Header.Set("X-Desktop", "true")
	r.Header.Set("Authorization", "Bearer local")
	w := httptest.NewRecorder()
	h.Routes().ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatal("an external request forged the private desktop context")
	}
	server, err := New(service, "server-only-password", "", logger, make([]byte, 32), newTestLoginProtector(t))
	if err != nil {
		t.Fatal(err)
	}
	w = httptest.NewRecorder()
	server.Routes().ServeHTTP(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Fatal("desktop mode weakened server authentication")
	}
}
