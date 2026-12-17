package desktop

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type startupSetting struct {
	enabled bool
}

func (s *startupSetting) Enabled() (bool, error) { return s.enabled, nil }

func (s *startupSetting) SetEnabled(enabled bool) error {
	s.enabled = enabled
	return nil
}

func TestStartupSetting(t *testing.T) {
	setting := &startupSetting{}
	handler := WithStartup(http.NotFoundHandler(), setting, slog.Default())
	for _, tc := range []struct {
		method, body string
		status       int
		enabled      bool
	}{
		{http.MethodGet, "", http.StatusOK, false},
		{http.MethodPut, "{\"enabled\":true}", http.StatusOK, true},
		{http.MethodGet, "", http.StatusOK, true},
		{http.MethodPut, "{}", http.StatusBadRequest, true},
		{http.MethodPut, "{\"enabled\":false}{}", http.StatusBadRequest, true},
		{http.MethodPut, "{\"enabled\":false}", http.StatusOK, false},
	} {
		req := httptest.NewRequest(tc.method, "/api/desktop/startup", strings.NewReader(tc.body))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != tc.status || setting.enabled != tc.enabled {
			t.Fatalf("%s %s: status=%d, setting=%v, response=%s",
				tc.method, tc.body, rec.Code, setting.enabled, rec.Body.String())
		}
	}
}
