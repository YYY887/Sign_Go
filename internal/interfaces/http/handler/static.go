package handler

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func (h *Handler) mountWeb(mux *http.ServeMux) {
	mux.HandleFunc("GET /robots.txt", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("User-agent: *\nDisallow: /\n"))
	})
	if info, err := os.Stat(h.webDist); err == nil && info.IsDir() {
		files := http.FileServer(http.Dir(h.webDist))
		serveApp := func(w http.ResponseWriter, r *http.Request) {
			http.ServeFile(w, r, filepath.Join(h.webDist, "index.html"))
		}
		mux.HandleFunc("GET /mytx", serveApp)
		mux.HandleFunc("GET /mytx/{page}", func(w http.ResponseWriter, r *http.Request) {
			switch r.PathValue("page") {
			case "overview", "accounts", "automation", "mail", "mail-history", "activity", "admin":
				serveApp(w, r)
			default:
				http.NotFound(w, r)
			}
		})
		mux.Handle("GET /assets/", files)
		mux.Handle("GET /signflow-cat.png", files)
		mux.Handle("GET /watermark.svg", files)
	} else {
		mux.HandleFunc("GET /mytx", func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "请先构建 web 前端：cd web && npm run build", http.StatusServiceUnavailable)
		})
		mux.HandleFunc("GET /mytx/{page}", func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "请先构建 web 前端：cd web && npm run build", http.StatusServiceUnavailable)
		})
	}
	mux.HandleFunc("/", http.NotFound)
}

func isCrawler(userAgent string) bool {
	lower := strings.ToLower(userAgent)
	for _, marker := range []string{"bot", "spider", "crawler", "slurp", "sogou", "baidu"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}
