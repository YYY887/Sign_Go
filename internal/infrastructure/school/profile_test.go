package school

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProfileUsesSchoolUserFields(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/auth/user" || r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("unexpected request %s", r.URL.Path)
		}
		w.Write([]byte(`{"code":200,"data":{"userName":"校园昵称","userNumber":20260001,"userClass":"计算机一班","userAvatarUrl":"https://example.com/photo.jpg"}}`))
	}))
	defer server.Close()
	profile, err := NewClient(server.URL).Profile(context.Background(), "test-token")
	if err != nil {
		t.Fatal(err)
	}
	if profile.Nickname != "校园昵称" || profile.Number != "20260001" || profile.UserClass != "计算机一班" || profile.AvatarURL != "https://example.com/photo.jpg" {
		t.Fatalf("wrong profile: %+v", profile)
	}
}

func TestProfileRejectsUnsafeAvatarURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"code":200,"data":{"nickName":"学生","avatar":"javascript:alert(1)"}}`))
	}))
	defer server.Close()
	profile, err := NewClient(server.URL).Profile(context.Background(), "test-token")
	if err != nil {
		t.Fatal(err)
	}
	if profile.AvatarURL != "" {
		t.Fatalf("unsafe URL accepted: %q", profile.AvatarURL)
	}
}
