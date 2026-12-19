package checkin

import (
	"strings"
	"time"
)

// RuleWindow is a school check-in rule's daily Beijing-time window.
type RuleWindow struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Start string `json:"start"`
	End   string `json:"end"`
}

// ActiveAt reports whether a Beijing-time instant falls within the rule window.
func (r RuleWindow) ActiveAt(now time.Time) bool {
	start, okStart := ruleMinute(r.Start)
	end, okEnd := ruleMinute(r.End)
	if !okStart || !okEnd {
		return false
	}
	local := now.In(time.FixedZone("北京时间", 8*3600))
	minute := local.Hour()*60 + local.Minute()
	if end < start {
		return minute >= start || minute <= end
	}
	return minute >= start && minute <= end
}

// SameWindow reports whether both instants belong to one occurrence of the rule.
func (r RuleWindow) SameWindow(first, second time.Time) bool {
	return r.ActiveAt(first) && r.ActiveAt(second) && r.WindowDate(first) == r.WindowDate(second)
}

// WindowDate returns the date on which a cross-midnight rule window began.
func (r RuleWindow) WindowDate(now time.Time) string {
	local := now.In(time.FixedZone("北京时间", 8*3600))
	start, okStart := ruleMinute(r.Start)
	end, okEnd := ruleMinute(r.End)
	if okStart && okEnd && end < start && local.Hour()*60+local.Minute() <= end {
		local = local.AddDate(0, 0, -1)
	}
	return local.Format("2006-01-02")
}

func ruleMinute(raw string) (int, bool) {
	value := strings.TrimSpace(raw)
	if len(value) < 5 {
		return 0, false
	}
	parsed, err := time.Parse("15:04", value[:5])
	if err != nil {
		return 0, false
	}
	return parsed.Hour()*60 + parsed.Minute(), true
}
