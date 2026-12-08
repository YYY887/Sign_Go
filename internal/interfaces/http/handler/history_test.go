package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	domain "signweb/internal/domain/checkin"
)

func TestOverviewPreviewsAndExecutionPageUseSeparateLimits(t *testing.T) {
	state := domain.DefaultState()
	for i := 1; i <= 9; i++ {
		state.Events = append(state.Events, domain.Event{ID: fmt.Sprintf("event-%d", i)})
		state.Accounts = append(state.Accounts, domain.Account{ID: fmt.Sprintf("account-%d", i)})
	}
	handler := newAdminTestHandler(t, &testRepo{state: state}, t.TempDir())
	token, _, err := handler.issueJWT()
	if err != nil {
		t.Fatal(err)
	}
	mux := handler.Routes()

	preview := performRequest(mux, http.MethodGet, "/api/overview?accountLimit=6&activityLimit=7", "", token)
	var overview struct {
		AccountCount int
		Accounts     []accountView
		Events       []domain.Event
	}
	if err := json.Unmarshal(preview.Body.Bytes(), &overview); preview.Code != http.StatusOK || err != nil || overview.AccountCount != 9 ||
		len(overview.Accounts) != 6 || overview.Accounts[5].ID != "account-6" ||
		len(overview.Events) != 7 || overview.Events[6].ID != "event-7" {
		t.Fatalf("unexpected overview previews: %d %s", preview.Code, preview.Body.String())
	}
	history := performRequest(mux, http.MethodGet, "/api/events?page=2&pageSize=5", "", token)
	var page struct {
		pageMetadata
		Items []domain.Event
	}
	if err := json.Unmarshal(history.Body.Bytes(), &page); history.Code != http.StatusOK || err != nil || page.Page != 2 || page.PageSize != 5 || page.Total != 9 || len(page.Items) != 4 || page.Items[0].ID != "event-6" {
		t.Fatalf("unexpected execution page: %d %s", history.Code, history.Body.String())
	}
	for _, path := range []string{"/api/overview?accountLimit=101", "/api/overview?activityLimit=201", "/api/events?page=0", "/api/accounts?pageSize=101"} {
		if response := performRequest(mux, http.MethodGet, path, "", token); response.Code != http.StatusBadRequest {
			t.Fatalf("%s accepted invalid pagination: %d", path, response.Code)
		}
	}
}

func TestMailSearchAndPreviewRequireSeparateAuthenticatedRequests(t *testing.T) {
	state := domain.DefaultState()
	content := domain.MailContent{Subject: "归档主题", Text: "archived-body-marker", HTML: "<p>archived-body-marker</p>"}
	state.MailHistory = []domain.MailRecord{
		{ID: "new", Recipient: "new@example.com", Status: "sent"},
		{ID: "saved", Recipient: "historic@example.com", Status: "sent", Content: &content},
		{ID: "legacy", Recipient: "historic@example.com", Status: "sent"},
	}
	handler := newAdminTestHandler(t, &testRepo{state: state}, t.TempDir())
	token, _, err := handler.issueJWT()
	if err != nil {
		t.Fatal(err)
	}
	mux := handler.Routes()

	list := performRequest(mux, http.MethodGet, "/api/mail/history?page=1&pageSize=1&q=HISTORIC", "", token)
	var results struct {
		pageMetadata
		Items []mailSummary
	}
	if err := json.Unmarshal(list.Body.Bytes(), &results); list.Code != http.StatusOK || err != nil || results.Total != 2 || len(results.Items) != 1 || results.Items[0].ID != "saved" || !results.Items[0].HasContent || strings.Contains(list.Body.String(), content.Text) {
		t.Fatalf("mail list contained a body or did not filter before paging: %d %s", list.Code, list.Body.String())
	}
	path := "/api/mail/history/saved"
	if response := performRequest(mux, http.MethodGet, path, "", ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated preview was not denied: %d", response.Code)
	}
	detail := performRequest(mux, http.MethodGet, path, "", token)
	var record domain.MailRecord
	if err := json.Unmarshal(detail.Body.Bytes(), &record); detail.Code != http.StatusOK || err != nil || detail.Header().Get("Cache-Control") != "no-store" || record.Content == nil || *record.Content != content {
		t.Fatalf("unexpected mail detail: %d %s", detail.Code, detail.Body.String())
	}
	legacy := performRequest(mux, http.MethodGet, "/api/mail/history/legacy", "", token)
	if legacy.Code != http.StatusOK || strings.Contains(legacy.Body.String(), `"content"`) {
		t.Fatalf("legacy record reported a body: %d %s", legacy.Code, legacy.Body.String())
	}
}
