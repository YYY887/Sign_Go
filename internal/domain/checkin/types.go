// Package checkin defines persisted account, scheduling and result data.
package checkin

import "time"

// Account is one school's token and its automation state.
type Account struct {
	ID                   string        `json:"id"`
	Name                 string        `json:"name"`
	Token                string        `json:"token"`
	TokenHistory         []TokenRecord `json:"tokenHistory,omitempty"`
	EmailTo              string        `json:"emailTo"`
	Nickname             string        `json:"nickname,omitempty"`
	Number               string        `json:"number,omitempty"`
	UserClass            string        `json:"userClass,omitempty"`
	AvatarURL            string        `json:"avatarUrl,omitempty"`
	Rules                []RuleWindow  `json:"rules,omitempty"`
	ProfileCheckedAt     *time.Time    `json:"profileCheckedAt,omitempty"`
	Enabled              bool          `json:"enabled"`
	CheckinPeriod        CheckinPeriod `json:"checkinPeriod,omitzero"`
	AutoRenew            bool          `json:"autoRenew"`
	RenewBeforeDays      int           `json:"renewBeforeDays"`
	LastCheckinDate      string        `json:"lastCheckinDate,omitempty"`
	LastRenewDate        string        `json:"lastRenewDate,omitempty"`
	LastExpiryNoticeDate string        `json:"lastExpiryNoticeDate,omitempty"`
	LastExpiryNoticeKind string        `json:"lastExpiryNoticeKind,omitempty"`
	LastResult           string        `json:"lastResult,omitempty"`
	LastSuccessAt        *time.Time    `json:"lastSuccessAt,omitempty"`
}

// TokenRecord stores one credential version inside the encrypted account data.
type TokenRecord struct {
	Token  string     `json:"token"`
	At     *time.Time `json:"at,omitempty"`
	Action string     `json:"action"`
}

// Profile contains the public-facing identity fields returned by the school.
type Profile struct {
	Nickname  string
	Number    string
	UserClass string
	AvatarURL string
}

// SMTPSettings configures account event notification delivery.
type SMTPSettings struct {
	Enabled  bool   `json:"enabled"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	TLSMode  string `json:"tlsMode"`
	Username string `json:"username"`
	Password string `json:"password"`
	From     string `json:"from"`
	To       string `json:"to"`
}

// Settings controls daily scheduling and email.
type Settings struct {
	AutoCheckin         bool         `json:"autoCheckin"`
	CheckinTime         string       `json:"checkinTime"`
	RenewTime           string       `json:"renewTime"`
	SMTP                SMTPSettings `json:"smtp"`
	AdminEmail          string       `json:"adminEmail,omitempty"`
	AdminPasswordHash   string       `json:"adminPasswordHash,omitempty"`
	AdminSessionVersion string       `json:"adminSessionVersion,omitempty"`
}

// Event is a credential-free operation history entry.
type Event struct {
	ID          string    `json:"id"`
	At          time.Time `json:"at"`
	AccountID   string    `json:"accountId"`
	AccountName string    `json:"accountName"`
	Action      string    `json:"action"`
	Success     bool      `json:"success"`
	Message     string    `json:"message"`
}

// MailRecord stores one notification delivery independently from operation events.
type MailRecord struct {
	ID          string       `json:"id"`
	At          time.Time    `json:"at"`
	AccountName string       `json:"accountName"`
	Recipient   string       `json:"recipient"`
	Action      string       `json:"action"`
	Status      string       `json:"status"`
	Message     string       `json:"message"`
	Content     *MailContent `json:"content,omitempty"`
}

// MailContent is the subject and body supplied to SMTP for a sent notification.
type MailContent struct {
	From    string `json:"from"`
	Subject string `json:"subject"`
	Text    string `json:"text"`
	HTML    string `json:"html"`
}

// State is persisted as one encrypted document.
type State struct {
	Accounts    []Account    `json:"accounts"`
	Settings    Settings     `json:"settings"`
	Events      []Event      `json:"events"`
	MailHistory []MailRecord `json:"mailHistory"`
}

// DefaultState returns safe initial settings with automation disabled.
func DefaultState() State {
	return State{Accounts: []Account{}, Events: []Event{}, MailHistory: []MailRecord{}, Settings: Settings{CheckinTime: "22:00", RenewTime: "08:00", SMTP: SMTPSettings{Port: 465, TLSMode: "tls"}}}
}
