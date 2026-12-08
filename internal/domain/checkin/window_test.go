package checkin

import (
	"testing"
	"time"
)

func TestRuleWindowUsesBeijingTimeAndSupportsCrossMidnight(t *testing.T) {
	zone := time.FixedZone("北京时间", 8*3600)
	normal := RuleWindow{Start: "21:30:00", End: "23:00:00"}
	if normal.ActiveAt(time.Date(2026, 12, 1, 21, 29, 0, 0, zone)) || !normal.ActiveAt(time.Date(2026, 12, 1, 21, 30, 0, 0, zone)) || normal.ActiveAt(time.Date(2026, 12, 1, 23, 1, 0, 0, zone)) {
		t.Fatal("normal window boundary incorrect")
	}
	late := RuleWindow{Start: "23:30", End: "01:00"}
	before := time.Date(2026, 12, 1, 23, 45, 0, 0, zone)
	after := time.Date(2026, 12, 2, 0, 45, 0, 0, zone)
	if !late.ActiveAt(before) || !late.ActiveAt(after) || late.WindowDate(before) != "2026-12-01" || late.WindowDate(after) != "2026-12-01" {
		t.Fatal("cross-midnight window incorrect")
	}
	if (RuleWindow{Start: "bad", End: "01:00"}).ActiveAt(after) {
		t.Fatal("invalid rule window accepted")
	}
}
