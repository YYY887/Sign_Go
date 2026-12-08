package school

import (
	"context"
	"crypto/aes"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func testObfuscate(value string) string {
	var result strings.Builder
	input := []rune(value)
	source := 0
	for index := 0; source < len(input); index++ {
		if index == 1 || index == 4 || index == 7 {
			result.WriteRune('x')
		} else {
			result.WriteRune(input[source])
			source++
		}
	}
	return result.String()
}

func TestCheckInEncryptsSignedFieldsAndSubmits(t *testing.T) {
	key := []byte("0123456789abcdef")
	signingKey := "test-signing-key"
	yesterday := time.Date(2026, 12, 1, 0, 0, 0, 0, time.FixedZone("CST", 8*3600))
	now := yesterday.Add(24*time.Hour + 22*time.Hour)
	submitted := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("missing bearer token")
		}
		switch r.URL.Path {
		case "/api/checkin/available-rules":
			w.Write([]byte(`{"code":200,"data":[{"ruleId":7,"ruleName":"测试规则"}]}`))
		case "/api/checkin/records":
			if r.URL.Query().Get("ruleId") != "7" {
				t.Errorf("wrong rule query")
			}
			// Yesterday is missing. The nearest earlier location must still be submitted.
			w.Write([]byte(`{"code":200,"data":[{"checkinDate":"2026-11-28","latitude":30,"longitude":110},{"checkinDate":"2026-11-30","latitude":34.1,"longitude":113.8,"locationAddress":"测试地点"}]}`))
		case "/api/checkin/prepare":
			json.NewEncoder(w).Encode(map[string]any{"code": 200, "data": map[string]string{"a": testObfuscate(signingKey), "b": testObfuscate(base64.StdEncoding.EncodeToString(key)), "nonce": "nonce-1"}})
		case "/api/checkin":
			submitted = true
			var body struct {
				Param string `json:"param"`
				Nonce string `json:"nonce"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body.Nonce != "nonce-1" {
				t.Errorf("wrong nonce: %s", body.Nonce)
			}
			encrypted, err := base64.StdEncoding.DecodeString(body.Param)
			if err != nil {
				t.Fatal(err)
			}
			block, _ := aes.NewCipher(key)
			plain := make([]byte, len(encrypted))
			for i := 0; i < len(encrypted); i += aes.BlockSize {
				block.Decrypt(plain[i:i+aes.BlockSize], encrypted[i:i+aes.BlockSize])
			}
			plain = plain[:len(plain)-int(plain[len(plain)-1])]
			var fields map[string]string
			if err := json.Unmarshal(plain, &fields); err != nil {
				t.Fatal(err)
			}
			if fields["ruleId"] != "7" || fields["latitude"] != "34.1" || fields["longitude"] != "113.8" || fields["timeMillis"] != "1796220000000" {
				t.Errorf("unexpected fields: %#v", fields)
			}
			canonical := "deviceModel=iPhone&deviceSystem=iOS&latitude=34.1&locationAddress=测试地点&longitude=113.8&ruleId=7&timeMillis=1796220000000&key=" + signingKey
			hash := md5.Sum([]byte(canonical))
			if fields["sign"] != strings.ToUpper(hex.EncodeToString(hash[:])) {
				t.Error("signature mismatch")
			}
			w.Write([]byte(`{"code":200,"message":"已签到"}`))
		default:
			t.Errorf("unexpected request: %s", r.URL.Path)
		}
	}))
	defer server.Close()
	client := NewClient(server.URL)
	client.now = func() time.Time { return now }
	message, err := client.CheckIn(context.Background(), "test-token", "")
	if err != nil || message != "测试规则：已签到" || !submitted {
		t.Fatalf("message=%q submitted=%v err=%v", message, submitted, err)
	}
}

func TestListRulesAndCanCheckInUseSchoolWindow(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/checkin/available-rules":
			w.Write([]byte(`{"code":200,"data":[{"ruleId":7,"ruleName":"晚归","startTime":"21:30:00","endTime":"23:00:00"}]}`))
		case "/api/checkin/status":
			if r.URL.Query().Get("ruleId") != "7" {
				t.Errorf("wrong rule ID: %s", r.URL.RawQuery)
			}
			w.Write([]byte(`{"code":200,"data":{"canCheckin":true}}`))
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()
	client := NewClient(server.URL)
	rules, err := client.ListRules(context.Background(), "test-token")
	if err != nil || len(rules) != 1 || rules[0].ID != "7" || rules[0].Start != "21:30:00" || rules[0].End != "23:00:00" {
		t.Fatalf("rules: %+v %v", rules, err)
	}
	ready, err := client.CanCheckIn(context.Background(), "test-token", rules[0].ID)
	if err != nil || !ready {
		t.Fatalf("status: %v %v", ready, err)
	}
}
