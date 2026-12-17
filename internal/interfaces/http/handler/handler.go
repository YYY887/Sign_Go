// Package handler maps authenticated HTTP requests to check-in use cases.
package handler

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"signweb/internal/application/auth"
	app "signweb/internal/application/checkin"
	domain "signweb/internal/domain/checkin"
)

// Handler owns admin sessions and routes.
type Handler struct {
	service      *app.Service
	passwordHash [32]byte
	sessionKey   []byte
	loginCrypto  *auth.LoginProtector
	webDist      string
	logger       *slog.Logger
	desktop      bool
}

// New constructs the HTTP handler with a configured admin password.
func New(service *app.Service, password, webDist string, logger *slog.Logger, dataKey []byte, loginCrypto *auth.LoginProtector) (*Handler, error) {
	if service == nil || password == "" || logger == nil || len(dataKey) != 32 || loginCrypto == nil {
		return nil, errors.New("missing HTTP dependency")
	}
	mac := hmac.New(sha256.New, dataKey)
	_, _ = mac.Write([]byte("signweb-admin-jwt-v1"))
	return &Handler{
		service: service, passwordHash: sha256.Sum256([]byte(password)), sessionKey: mac.Sum(nil),
		loginCrypto: loginCrypto, webDist: webDist, logger: logger,
	}, nil
}

// Routes creates the server mux and mounts the built Vue app when present.
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		write(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	if !h.desktop {
		mux.HandleFunc("POST /api/login", h.login)
		mux.HandleFunc("GET /api/login/challenge", h.loginChallenge)
		mux.Handle("GET /api/admin", h.authorize(http.HandlerFunc(h.readAdmin)))
		mux.Handle("PUT /api/admin", h.authorize(http.HandlerFunc(h.updateAdmin)))
	}
	mux.Handle("GET /api/overview", h.authorize(http.HandlerFunc(h.overview)))
	mux.Handle("GET /api/accounts", h.authorize(http.HandlerFunc(h.accounts)))
	mux.Handle("GET /api/events", h.authorize(http.HandlerFunc(h.events)))
	mux.Handle("GET /api/mail/history", h.authorize(http.HandlerFunc(h.mailHistory)))
	mux.Handle("GET /api/mail/history/{id}", h.authorize(http.HandlerFunc(h.mailHistoryDetail)))
	mux.Handle("GET /api/automation", h.authorize(http.HandlerFunc(h.readAutomation)))
	mux.Handle("PUT /api/automation", h.authorize(http.HandlerFunc(h.updateAutomation)))
	mux.Handle("GET /api/mail/settings", h.authorize(http.HandlerFunc(h.readMailSettings)))
	mux.Handle("PUT /api/mail/settings", h.authorize(http.HandlerFunc(h.updateMailSettings)))
	mux.Handle("POST /api/accounts", h.authorize(http.HandlerFunc(h.createAccount)))
	mux.Handle("PUT /api/accounts/{id}", h.authorize(http.HandlerFunc(h.updateAccount)))
	mux.Handle("PATCH /api/accounts/{id}/enabled", h.authorize(http.HandlerFunc(h.setAccountEnabled)))
	mux.Handle("DELETE /api/accounts/{id}", h.authorize(http.HandlerFunc(h.deleteAccount)))
	mux.Handle("GET /api/accounts/{id}/tokens", h.authorize(http.HandlerFunc(h.tokens)))
	mux.Handle("POST /api/accounts/{id}/checkin", h.authorize(http.HandlerFunc(h.checkin)))
	mux.Handle("POST /api/accounts/{id}/renew", h.authorize(http.HandlerFunc(h.renew)))
	mux.Handle("POST /api/accounts/{id}/profile", h.authorize(http.HandlerFunc(h.profile)))
	mux.Handle("POST /api/checkin-all", h.authorize(http.HandlerFunc(h.checkinAll)))
	mux.Handle("POST /api/mail/test", h.authorize(http.HandlerFunc(h.testMail)))
	h.mountWeb(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Robots-Tag", "noindex, nofollow, noarchive, nosnippet")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/mytx" || strings.HasPrefix(r.URL.Path, "/mytx/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		if r.URL.Path != "/robots.txt" && isCrawler(r.UserAgent()) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		started := time.Now()
		writer := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		mux.ServeHTTP(writer, r)
		if r.Method != http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/") {
			h.logger.Info("管理请求完成", "method", r.Method, "path", r.URL.Path, "status", writer.status, "duration_ms", time.Since(started).Milliseconds())
		}
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func write(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func fail(w http.ResponseWriter, status int, message string) {
	write(w, status, map[string]string{"error": message})
}

func decode(r *http.Request, value any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 32<<10))
	decoder.DisallowUnknownFields()
	return decoder.Decode(value)
}

func (h *Handler) authorize(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.desktop {
			if r.Context().Value(desktopSessionKey{}) != h {
				fail(w, http.StatusForbidden, "仅限桌面进程内部访问")
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !h.verifyJWT(token) {
			fail(w, 401, "管理登录已过期")
			return
		}
		next.ServeHTTP(w, r)
	})
}

type accountView struct {
	ID               string                     `json:"id"`
	Name             string                     `json:"name"`
	Nickname         string                     `json:"nickname"`
	Number           string                     `json:"number"`
	UserClass        string                     `json:"userClass"`
	AvatarURL        string                     `json:"avatarUrl"`
	Rules            []domain.RuleWindow        `json:"rules"`
	ProfileCheckedAt *time.Time                 `json:"profileCheckedAt"`
	EmailTo          string                     `json:"emailTo"`
	Enabled          bool                       `json:"enabled"`
	CheckinPeriod    domain.CheckinPeriodStatus `json:"checkinPeriod"`
	AutoRenew        bool                       `json:"autoRenew"`
	RenewBeforeDays  int                        `json:"renewBeforeDays"`
	TokenSuffix      string                     `json:"tokenSuffix"`
	ExpiresAt        *time.Time                 `json:"expiresAt"`
	LastResult       string                     `json:"lastResult"`
	LastSuccessAt    *time.Time                 `json:"lastSuccessAt"`
}

type accountInput struct {
	Name                 string `json:"name"`
	EmailTo              string `json:"emailTo"`
	Token                string `json:"token"`
	Enabled              bool   `json:"enabled"`
	AutoRenew            bool   `json:"autoRenew"`
	RenewBeforeDays      int    `json:"renewBeforeDays"`
	CheckinDays          *int   `json:"checkinDays"`
	RestartCheckinPeriod bool   `json:"restartCheckinPeriod"`
}

func (h *Handler) saveAccount(w http.ResponseWriter, r *http.Request, id string) {
	var input accountInput
	if decode(r, &input) != nil {
		fail(w, 400, "账号数据无效")
		return
	}
	account, err := h.service.UpsertAccount(r.Context(), id, app.AccountUpdate{
		Name: input.Name, Token: input.Token, EmailTo: input.EmailTo,
		Enabled: input.Enabled, AutoRenew: input.AutoRenew, RenewBeforeDays: input.RenewBeforeDays,
		CheckinDays: input.CheckinDays, RestartCheckinPeriod: input.RestartCheckinPeriod,
	})
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	write(w, 200, map[string]any{"ok": true, "id": account.ID})
}

func (h *Handler) createAccount(w http.ResponseWriter, r *http.Request) { h.saveAccount(w, r, "") }
func (h *Handler) updateAccount(w http.ResponseWriter, r *http.Request) {
	h.saveAccount(w, r, r.PathValue("id"))
}
func (h *Handler) setAccountEnabled(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Enabled *bool `json:"enabled"`
	}
	if decode(r, &input) != nil || input.Enabled == nil {
		fail(w, http.StatusBadRequest, "请选择账号的启用状态")
		return
	}
	if err := h.service.SetAccountEnabled(r.Context(), r.PathValue("id"), *input.Enabled); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	write(w, http.StatusOK, map[string]bool{"enabled": *input.Enabled})
}
func (h *Handler) deleteAccount(w http.ResponseWriter, r *http.Request) {
	if err := h.service.DeleteAccount(r.Context(), r.PathValue("id")); err != nil {
		fail(w, 400, err.Error())
		return
	}
	write(w, 200, map[string]bool{"ok": true})
}

func (h *Handler) tokens(w http.ResponseWriter, r *http.Request) {
	request, ok := readPage(w, r)
	if !ok {
		return
	}
	history, err := h.service.Tokens(r.PathValue("id"))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	history, page := takePage(history, request)
	type tokenView struct {
		Token     string     `json:"token"`
		At        *time.Time `json:"at"`
		Action    string     `json:"action"`
		ExpiresAt *time.Time `json:"expiresAt"`
	}
	result := make([]tokenView, 0, len(history))
	for _, item := range history {
		result = append(result, tokenView{Token: item.Token, At: item.At, Action: item.Action, ExpiresAt: domain.TokenExpiry(item.Token)})
	}
	writeList(w, result, page)
}
func (h *Handler) checkin(w http.ResponseWriter, r *http.Request) {
	event, err := h.service.CheckIn(r.Context(), r.PathValue("id"), false)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	write(w, 200, event)
}
func (h *Handler) renew(w http.ResponseWriter, r *http.Request) {
	event, err := h.service.Renew(r.Context(), r.PathValue("id"), false)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	write(w, 200, event)
}
func (h *Handler) profile(w http.ResponseWriter, r *http.Request) {
	event, err := h.service.SyncProfile(r.Context(), r.PathValue("id"))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	write(w, 200, event)
}
func (h *Handler) checkinAll(w http.ResponseWriter, r *http.Request) {
	write(w, 200, h.service.CheckInAll(r.Context()))
}
func (h *Handler) testMail(w http.ResponseWriter, r *http.Request) {
	var input struct {
		To string `json:"to"`
	}
	if decode(r, &input) != nil {
		fail(w, http.StatusBadRequest, "测试邮箱数据无效")
		return
	}
	record, err := h.service.SendTestMail(r.Context(), input.To)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	write(w, http.StatusOK, summarizeMail(record))
}
