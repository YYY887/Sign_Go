package checkin

import (
	"testing"
	"time"
)

func TestCheckinPeriodRunsForExactDaysFromSave(t *testing.T) {
	start := time.Date(2026, 12, 2, 15, 30, 0, 0, time.FixedZone("北京时间", 8*3600))
	period := CheckinPeriod{Days: 2, StartsAt: start}
	for _, test := range []struct {
		after     time.Duration
		state     string
		remaining int
	}{
		{-time.Second, "pending", 2},
		{0, "active", 2},
		{24*time.Hour - time.Second, "active", 2},
		{24 * time.Hour, "active", 1},
		{48*time.Hour - time.Second, "active", 1},
		{48 * time.Hour, "expired", 0},
	} {
		t.Run(test.after.String(), func(t *testing.T) {
			status := period.At(start.Add(test.after).UTC())
			if status.State != test.state || status.RemainingDays != test.remaining || !status.ExpiresAt.Equal(start.Add(48*time.Hour)) {
				t.Fatalf("unexpected period state: %+v", status)
			}
		})
	}
	if status := (CheckinPeriod{}).At(start); status.State != "permanent" || !status.Active() || !status.ExpiresAt.IsZero() {
		t.Fatalf("default period must remain permanent: %+v", status)
	}
}
