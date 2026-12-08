package checkin

import "time"

// MaxCheckinDays bounds a finite check-in period to ten years.
const MaxCheckinDays = 3650

// CheckinPeriod starts when saved. Zero days means permanent.
type CheckinPeriod struct {
	Days     int       `json:"days"`
	StartsAt time.Time `json:"startsAt,omitzero"`
}

// CheckinPeriodStatus describes a period at the current instant.
type CheckinPeriodStatus struct {
	State         string    `json:"state"`
	Days          int       `json:"days"`
	RemainingDays int       `json:"remainingDays"`
	StartsAt      time.Time `json:"startsAt,omitzero"`
	ExpiresAt     time.Time `json:"expiresAt,omitzero"`
}

// Active reports whether the period allows scheduled and batch check-ins.
func (p CheckinPeriodStatus) Active() bool {
	return p.State == "permanent" || p.State == "active"
}

// At reports the number of 24-hour days remaining, rounded up.
func (p CheckinPeriod) At(now time.Time) CheckinPeriodStatus {
	if p.Days == 0 {
		return CheckinPeriodStatus{State: "permanent"}
	}
	view := CheckinPeriodStatus{State: "expired", Days: p.Days, StartsAt: p.StartsAt}
	if p.StartsAt.IsZero() || p.Days < 1 || p.Days > MaxCheckinDays {
		return view
	}
	const day = 24 * time.Hour
	view.ExpiresAt = p.StartsAt.Add(time.Duration(p.Days) * day)
	switch {
	case now.Before(p.StartsAt):
		view.State = "pending"
		view.RemainingDays = p.Days
	case now.Before(view.ExpiresAt):
		view.State = "active"
		view.RemainingDays = int((view.ExpiresAt.Sub(now) + day - 1) / day)
	}
	return view
}

// BatchCheckinAvailable reports whether the account can be included in an automatic or batch check-in.
func (a Account) BatchCheckinAvailable(now time.Time) bool {
	return a.Enabled && a.CheckinPeriod.At(now).Active()
}
