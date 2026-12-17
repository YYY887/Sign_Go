package desktop

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
)

// StartupControl is the current user's operating system startup setting.
type StartupControl interface {
	Enabled() (bool, error)
	SetEnabled(bool) error
}

// WithStartup adds a settings endpoint to the in-process desktop API.
func WithStartup(next http.Handler, startup StartupControl, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/desktop/startup" {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		writeError := func(status int, message string) {
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
		}
		var enabled bool
		var err error
		switch r.Method {
		case http.MethodGet:
			enabled, err = startup.Enabled()
		case http.MethodPut:
			var input struct {
				Enabled *bool `json:"enabled"`
			}
			decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
			decoder.DisallowUnknownFields()
			if decoder.Decode(&input) != nil || input.Enabled == nil || decoder.Decode(&struct{}{}) != io.EOF {
				writeError(http.StatusBadRequest, "开机自启设置无效")
				return
			}
			enabled = *input.Enabled
			err = startup.SetEnabled(enabled)
		default:
			w.Header().Set("Allow", "GET, PUT")
			writeError(http.StatusMethodNotAllowed, "不支持该请求方式")
			return
		}
		if err != nil {
			logger.Error("开机自启设置失败", "method", r.Method, "error", err)
			writeError(http.StatusInternalServerError, "无法读取或修改 Windows 开机自启设置")
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]bool{"enabled": enabled})
	})
}
