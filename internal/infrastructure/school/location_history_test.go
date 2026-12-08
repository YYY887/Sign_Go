package school

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLatestRecordedLocationChoosesNewestValidRecord(t *testing.T) {
	now := time.Date(2026, 12, 4, 22, 0, 0, 0, time.FixedZone("北京时间", 8*3600))
	for _, test := range []struct {
		name, records, latitude, address string
	}{
		{
			name: "missing yesterday and unordered records",
			records: `[
				{"checkinDate":"2026-11-29","latitude":30,"longitude":110},
				{"checkinDate":"2026-12-02","latitude":"34.1","longitude":"113.8","locationAddress":"前次签到"},
				{"checkinDate":"2026-12-01","latitude":31,"longitude":111}
			]`,
			latitude: "34.1", address: "前次签到",
		},
		{
			name: "invalid later records and mismatched rule",
			records: `[
				{"checkinDate":"2026-12-05","latitude":40,"longitude":120},
				{"checkinDate":"2026-12-04","checkinTime":"23:00:00","latitude":40,"longitude":120},
				{"checkinDate":"2026-12-04","latitude":null,"longitude":120},
				{"checkinDate":"2026-12-03","ruleId":8,"latitude":40,"longitude":120},
				{"checkinDate":"2026-12-03","latitude":"NaN","longitude":120},
				{"checkinDate":"2026-12-03","latitude":91,"longitude":120},
				{"checkinDate":"2026-12-02","latitude":34,"longitude":181},
				{"checkinDate":"not-a-date","latitude":40,"longitude":120},
				{"checkinDate":"2026-12-01","ruleId":"7","latitude":34,"longitude":113}
			]`,
			latitude: "34", address: "34, 113",
		},
		{
			name: "latest time on same day",
			records: `[
				{"checkinDate":"2026-12-02","checkinTime":"22:10:00","latitude":34,"longitude":113},
				{"checkinDate":"2026-12-02","checkinTime":"2026-12-02T14:20:00Z","latitude":35,"longitude":114},
				{"checkinDate":"2026-12-02","checkinTime":"2026-12-02 22:15:00","latitude":33,"longitude":112}
			]`,
			latitude: "35", address: "35, 114",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			requests := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests++
				query := r.URL.Query()
				if r.URL.Path != "/api/checkin/records" || query.Get("ruleId") != "7" ||
					query.Get("startDate") != "2026-11-04" || query.Get("endDate") != "2026-12-04" {
					t.Errorf("unexpected history request: %s", r.URL)
				}
				_, _ = w.Write([]byte(`{"code":200,"data":` + test.records + `}`))
			}))
			defer server.Close()
			client := NewClient(server.URL)
			client.now = func() time.Time { return now }
			position, err := client.latestRecordedLocation(context.Background(), "fixture-token", "7")
			if err != nil || requests != 1 || position.latitude != test.latitude || position.address != test.address {
				t.Fatalf("position=%+v requests=%d err=%v", position, requests, err)
			}
		})
	}
}

func TestLatestRecordedLocationFallsBackToEarlierHistory(t *testing.T) {
	now := time.Date(2026, 12, 4, 15, 0, 0, 0, time.FixedZone("北京时间", 8*3600))
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		query := r.URL.Query()
		switch requests {
		case 1:
			if query.Get("startDate") != "2026-11-04" || query.Get("endDate") != "2026-12-04" {
				t.Errorf("unexpected recent range: %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"code":200,"data":[{"checkinDate":"2026-12-03","latitude":null,"longitude":113}]}`))
		case 2:
			if query.Get("startDate") != "1970-01-01" || query.Get("endDate") != "2026-11-03" || query.Get("ruleId") != "7" {
				t.Errorf("unexpected older range: %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"code":200,"data":[{"checkinDate":"2026-09-01","latitude":30,"longitude":110},{"checkinDate":"2026-10-20","latitude":34,"longitude":113,"locationAddress":"最后一次有效地点"}]}`))
		default:
			t.Errorf("unexpected additional history request")
		}
	}))
	defer server.Close()
	client := NewClient(server.URL)
	client.now = func() time.Time { return now }
	position, err := client.latestRecordedLocation(context.Background(), "fixture-token", "7")
	if err != nil || requests != 2 || position.latitude != "34" || position.address != "最后一次有效地点" {
		t.Fatalf("position=%+v requests=%d err=%v", position, requests, err)
	}
}

func TestCheckInDoesNotPrepareOrSubmitWithoutValidHistoricalLocation(t *testing.T) {
	queries := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/checkin/available-rules":
			_, _ = w.Write([]byte(`{"code":200,"data":[{"ruleId":7}]}`))
		case "/api/checkin/records":
			queries++
			_, _ = w.Write([]byte(`{"code":200,"data":[]}`))
		default:
			t.Errorf("must not prepare or submit without a valid location: %s", r.URL.Path)
			http.Error(w, "unexpected request", http.StatusBadRequest)
		}
	}))
	defer server.Close()
	client := NewClient(server.URL)
	_, err := client.CheckIn(context.Background(), "fixture-token", "7")
	if err == nil || !strings.Contains(err.Error(), "历史签到记录中没有有效位置") || queries != 2 {
		t.Fatalf("queries=%d err=%v", queries, err)
	}
}
