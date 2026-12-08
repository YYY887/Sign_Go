package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	app "signweb/internal/application/checkin"
	domain "signweb/internal/domain/checkin"
)

type testRepo struct{ state domain.State }

func (r *testRepo) Load(context.Context) (domain.State, error)       { return r.state, nil }
func (r *testRepo) Save(_ context.Context, state domain.State) error { r.state = state; return nil }

type testSchool struct{}

func (testSchool) CheckIn(context.Context, string, string) (string, error) { return "成功", nil }
func (testSchool) Refresh(context.Context, string) (string, error)         { return "new-token", nil }
func (testSchool) Profile(context.Context, string) (domain.Profile, error) {
	return domain.Profile{Nickname: "学校昵称", AvatarURL: "https://example.com/avatar.png"}, nil
}
func (testSchool) ListRules(context.Context, string) ([]domain.RuleWindow, error) { return nil, nil }
func (testSchool) CanCheckIn(context.Context, string, string) (bool, error)       { return false, nil }

type testNotifier struct{}

func (testNotifier) Send(context.Context, domain.SMTPSettings, domain.Event) (*domain.MailContent, error) {
	return nil, nil
}

func TestAccountReadsNeverExposeFullToken(t *testing.T) {
	repo := &testRepo{state: domain.DefaultState()}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	service, err := app.NewService(context.Background(), repo, testSchool{}, testNotifier{}, logger, true, 3)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := New(service, "admin-password", t.TempDir(), logger, make([]byte, 32), newTestLoginProtector(t))
	if err != nil {
		t.Fatal(err)
	}
	mux := handler.Routes()
	response := submitEncryptedLogin(t, mux, `{"password":"wrong"}`)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password status %d", response.Code)
	}
	response = submitEncryptedLogin(t, mux, `{"password":"admin-password"}`)
	if response.Code != http.StatusOK {
		t.Fatalf("login status %d: %s", response.Code, response.Body.String())
	}
	var login struct {
		Session string `json:"session"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &login); err != nil || login.Session == "" {
		t.Fatalf("login response: %v", err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/accounts", bytes.NewBufferString(`{"name":"测试","token":"Bearer private-full-token","emailTo":"owner@example.com","enabled":true,"autoRenew":true,"renewBeforeDays":3}`))
	request.Header.Set("Authorization", "Bearer "+login.Session)
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("save status %d: %s", response.Code, response.Body.String())
	}
	var saved struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &saved); err != nil || saved.ID == "" {
		t.Fatalf("missing account ID: %v", err)
	}
	request = httptest.NewRequest(http.MethodPost, "/api/accounts/"+saved.ID+"/profile", nil)
	request.Header.Set("Authorization", "Bearer "+login.Session)
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("profile status %d: %s", response.Code, response.Body.String())
	}
	request = httptest.NewRequest(http.MethodGet, "/api/accounts", nil)
	request.Header.Set("Authorization", "Bearer "+login.Session)
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || bytes.Contains(response.Body.Bytes(), []byte("private-full-token")) {
		t.Fatalf("accounts leaked token: status %d", response.Code)
	}
	var state struct {
		Accounts []struct {
			EmailTo   string `json:"emailTo"`
			Nickname  string `json:"nickname"`
			AvatarURL string `json:"avatarUrl"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if len(state.Accounts) != 1 || state.Accounts[0].EmailTo != "owner@example.com" || state.Accounts[0].Nickname != "学校昵称" || state.Accounts[0].AvatarURL != "https://example.com/avatar.png" {
		t.Fatalf("saved data not visible: %+v", state)
	}
	for _, path := range []string{"/api/events", "/api/mail/history", "/api/overview", "/api/automation", "/api/mail/settings", "/api/admin"} {
		request = httptest.NewRequest(http.MethodGet, path, nil)
		request.Header.Set("Authorization", "Bearer "+login.Session)
		response = httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		if response.Code != http.StatusOK || bytes.Contains(response.Body.Bytes(), []byte("private-full-token")) {
			t.Fatalf("read endpoint %s failed or leaked token: %d", path, response.Code)
		}
		if path == "/api/mail/history" {
			var records []domain.MailRecord
			if err := json.Unmarshal(response.Body.Bytes(), &records); err != nil || records == nil || len(records) != 0 {
				t.Fatalf("SMTP disabled must return an empty mail history: %v, %s", err, response.Body.String())
			}
		}
	}
	request = httptest.NewRequest(http.MethodPut, "/api/automation", bytes.NewBufferString(`{"autoCheckin":true,"checkinTime":"21:30","renewTime":"07:15"}`))
	request.Header.Set("Authorization", "Bearer "+login.Session)
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("automation update failed: %d %s", response.Code, response.Body.String())
	}
	request = httptest.NewRequest(http.MethodPut, "/api/mail/settings", bytes.NewBufferString(`{"enabled":false,"host":"smtp.example.com","port":587,"tlsMode":"starttls","username":"sender@example.com","password":"secret","from":"sender@example.com","to":"owner@example.com"}`))
	request.Header.Set("Authorization", "Bearer "+login.Session)
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("mail update failed: %d %s", response.Code, response.Body.String())
	}
	if !repo.state.Settings.AutoCheckin || repo.state.Settings.CheckinTime != "21:30" || repo.state.Settings.RenewTime != "07:15" || repo.state.Settings.SMTP.Host != "smtp.example.com" {
		t.Fatalf("one settings page overwrote another: %+v", repo.state.Settings)
	}
	request = httptest.NewRequest(http.MethodGet, "/api/accounts/"+saved.ID+"/tokens", nil)
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("token history must require admin session: %d", response.Code)
	}
	request = httptest.NewRequest(http.MethodGet, "/api/accounts/"+saved.ID+"/tokens", nil)
	request.Header.Set("Authorization", "Bearer "+login.Session)
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte("private-full-token")) || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("authenticated token history unavailable: status %d", response.Code)
	}
}

func TestAccountPreviewsHideShortTokens(t *testing.T) {
	state := domain.DefaultState()
	state.Accounts = []domain.Account{{ID: "short", Name: "短凭证", Token: "abcd", Enabled: true}}
	repo := &testRepo{state: state}
	mux := newAdminTestHandler(t, repo, t.TempDir()).Routes()
	token, _ := loginSession(t, mux, `{"password":"bootstrap-password"}`)
	for _, path := range []string{"/api/accounts", "/api/overview"} {
		response := performRequest(mux, http.MethodGet, path, "", token)
		var data struct {
			Accounts []accountView
		}
		if err := json.Unmarshal(response.Body.Bytes(), &data); response.Code != http.StatusOK || err != nil || len(data.Accounts) != 1 || data.Accounts[0].TokenSuffix != "" {
			t.Fatalf("%s did not hide the short token", path)
		}
	}
	response := performRequest(mux, http.MethodGet, "/api/accounts/short/tokens", "", token)
	if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte(`"token":"abcd"`)) {
		t.Fatal("explicit token history did not return the full credential")
	}
}
