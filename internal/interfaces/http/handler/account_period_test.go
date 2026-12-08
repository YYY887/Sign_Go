package handler

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	domain "signweb/internal/domain/checkin"
)

func TestAccountPeriodAndQuickToggleAPI(t *testing.T) {
	start := time.Now().Add(-time.Hour).UTC()
	state := domain.DefaultState()
	state.Accounts = []domain.Account{{ID: "one", Name: "账号", Enabled: true, Token: "fixture-token", CheckinPeriod: domain.CheckinPeriod{Days: 3, StartsAt: start}}}
	repo := &testRepo{state: state}
	handler := newAdminTestHandler(t, repo, t.TempDir())
	token, _, err := handler.issueJWT()
	if err != nil {
		t.Fatal(err)
	}
	mux := handler.Routes()
	path := "/api/accounts/one/enabled"
	if response := performRequest(mux, http.MethodPatch, path, `{"enabled":false}`, ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated toggle returned HTTP %d", response.Code)
	}
	if response := performRequest(mux, http.MethodPatch, path, `{}`, token); response.Code != http.StatusBadRequest {
		t.Fatalf("missing enabled flag returned HTTP %d", response.Code)
	}
	if response := performRequest(mux, http.MethodPatch, path, `{"enabled":false}`, token); response.Code != http.StatusOK {
		t.Fatalf("account toggle failed: %d %s", response.Code, response.Body.String())
	}
	response := performRequest(mux, http.MethodGet, "/api/accounts?page=1&pageSize=10", "", token)
	var page struct {
		Accounts                   []accountView
		BatchCheckinAvailableCount int
	}
	if err := json.Unmarshal(response.Body.Bytes(), &page); response.Code != http.StatusOK || err != nil || len(page.Accounts) != 1 {
		t.Fatalf("account read failed: %d %v", response.Code, err)
	}
	account := page.Accounts[0]
	if account.Enabled || page.BatchCheckinAvailableCount != 0 || account.CheckinPeriod.RemainingDays != 3 || !account.CheckinPeriod.ExpiresAt.Equal(start.Add(72*time.Hour)) {
		t.Fatalf("incorrect account or deadline: %+v", account)
	}
}
