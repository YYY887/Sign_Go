// Package desktop adapts the existing authenticated HTTP API and embedded Vue
// assets to Wails. It does not create a TCP listener or change authentication.
package desktop

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"net/http"
	"strings"
	"time"
)

// NewHandler builds the in-process desktop asset server. The lifetime context
// cancels API calls when the native application shuts down.
func NewHandler(ctx context.Context, api http.Handler, assets fs.FS) (http.Handler, error) {
	if ctx == nil || api == nil || assets == nil {
		return nil, errors.New("missing desktop asset server dependency")
	}
	index, err := fs.ReadFile(assets, "index.html")
	if err != nil || len(index) == 0 {
		return nil, errors.New("桌面前端未构建，请运行 scripts/build-desktop.ps1")
	}
	files := http.FileServer(http.FS(assets))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ctx.Err() != nil {
			http.Error(w, "应用正在关闭", http.StatusServiceUnavailable)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			requestCtx, cancel := context.WithCancel(r.Context())
			stop := context.AfterFunc(ctx, cancel)
			defer stop()
			defer cancel()
			r = r.Clone(requestCtx)
			r.RemoteAddr = "127.0.0.1:0"
			r.Header.Del("X-Real-IP")
			r.Header.Del("X-Forwarded-For")
			api.ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		switch r.URL.Path {
		case "/", "/index.html", "/mytx", "/mytx/overview", "/mytx/accounts", "/mytx/automation", "/mytx/mail", "/mytx/mail-history", "/mytx/activity", "/mytx/admin":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(index))
		default:
			name := strings.TrimPrefix(r.URL.Path, "/")
			if !fs.ValidPath(name) || !(strings.HasPrefix(name, "assets/") || name == "signflow-cat.png" || name == "watermark.svg" || name == "robots.txt") {
				http.NotFound(w, r)
				return
			}
			files.ServeHTTP(w, r)
		}
	}), nil
}
