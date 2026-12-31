package models

import (
	"time"

	"go.laravel.com/db"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/rules"
)

// Rule is a rule attached to a scope. Definition holds the full rule JSON.
type Rule struct {
	ID         int64               `json:"id"`
	UID        string              `json:"uid" db:"uid"`
	ScopeType  string              `json:"scope_type"`
	ScopeID    string              `json:"scope_id" db:",default"`
	Name       string              `json:"name"`
	Enabled    bool                `json:"enabled"`
	Definition db.JSON[rules.Rule] `json:"definition"`
	IsDefault  bool                `json:"is_default" db:",default"`
	CreatedAt  time.Time           `json:"created_at"`
	UpdatedAt  time.Time           `json:"updated_at"`
}

// Incident is one problem on a server, service and rule.
type Incident struct {
	ID          int64      `json:"id"`
	ServerID    int64      `json:"server_id"`
	ServiceID   *int64     `json:"service_id"`
	ServiceKey  string     `json:"service_key" db:",default"`
	RuleUID     string     `json:"rule_uid" db:"rule_uid,default"`
	RuleName    string     `json:"rule_name" db:",default"`
	Kind        string     `json:"kind" db:",default"`
	Severity    string     `json:"severity"`
	Status      string     `json:"status" db:",default"`
	HealState   string     `json:"heal_state" db:",default"`
	Attempts    int64      `json:"attempts" db:",default"`
	Title       string     `json:"title"`
	Summary     string     `json:"summary" db:",default"`
	OpenedAt    time.Time  `json:"opened_at"`
	LastEventAt time.Time  `json:"last_event_at"`
	ResolvedAt  *time.Time `json:"resolved_at"`
	// IgnoredAt is set while people silenced an open incident.
	IgnoredAt *time.Time `json:"ignored_at"`
	// ClosedByUser is set when a person marked it as fixed.
	ClosedByUser bool      `json:"closed_by_user" db:",default"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`

	Server *Server         `json:"server,omitzero" model:"belongs_to"`
	Events []IncidentEvent `json:"events,omitzero" model:"has_many"`
}

// IncidentEvent is one line of an incident's timeline.
type IncidentEvent struct {
	ID         int64                   `json:"id"`
	IncidentID int64                   `json:"incident_id"`
	Kind       string                  `json:"kind"`
	Message    string                  `json:"message" db:",default"`
	Data       db.JSON[map[string]any] `json:"data" db:",default"`
	At         time.Time               `json:"at"`
	CreatedAt  time.Time               `json:"created_at"`
}

// NotificationChannel is an SMTP account or a Telegram chat. Config is encrypted.
type NotificationChannel struct {
	ID                  int64      `json:"id"`
	Type                string     `json:"type"`
	Name                string     `json:"name"`
	Config              string     `json:"-"`
	Enabled             bool       `json:"enabled"`
	VerifiedAt          *time.Time `json:"verified_at"`
	Healthy             bool       `json:"healthy" db:",default"`
	ConsecutiveFailures int64      `json:"consecutive_failures" db:",default"`
	LastError           string     `json:"last_error" db:",default"`
	LastSuccessAt       *time.Time `json:"last_success_at"`
	LastFailureAt       *time.Time `json:"last_failure_at"`
	RatePerMinute       int64      `json:"rate_per_minute" db:",default"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`

	Bindings []ChannelBinding `json:"bindings,omitzero" model:"has_many"`
}

// ChannelBinding routes alerts of a scope to a channel.
type ChannelBinding struct {
	ID                    int64             `json:"id"`
	NotificationChannelID int64             `json:"notification_channel_id"`
	ScopeType             string            `json:"scope_type"`
	ScopeID               string            `json:"scope_id" db:",default"`
	MinSeverity           string            `json:"min_severity"`
	Events                db.JSON[[]string] `json:"events"`
	CreatedAt             time.Time         `json:"created_at"`
	UpdatedAt             time.Time         `json:"updated_at"`
}

// NotificationDelivery is one message to one recipient.
type NotificationDelivery struct {
	ID                    int64      `json:"id"`
	NotificationChannelID int64      `json:"notification_channel_id"`
	IncidentID            *int64     `json:"incident_id"`
	IncidentEventID       *int64     `json:"incident_event_id"`
	Event                 string     `json:"event"`
	Recipient             string     `json:"recipient"`
	DedupeKey             string     `json:"-"`
	Status                string     `json:"status" db:",default"`
	Attempts              int64      `json:"attempts" db:",default"`
	Error                 string     `json:"error" db:",default"`
	Subject               string     `json:"subject" db:",default"`
	Body                  string     `json:"-" db:",default"`
	HTML                  string     `json:"-" db:"html,default"`
	SentAt                *time.Time `json:"sent_at"`
	CreatedAt             time.Time  `json:"created_at"`
	UpdatedAt             time.Time  `json:"updated_at"`
}

// AuditLog records who did what.
type AuditLog struct {
	ID          int64                   `json:"id"`
	UserID      *int64                  `json:"user_id"`
	Action      string                  `json:"action"`
	SubjectType string                  `json:"subject_type" db:",default"`
	SubjectID   string                  `json:"subject_id" db:",default"`
	Details     db.JSON[map[string]any] `json:"details" db:",default"`
	IP          string                  `json:"ip" db:"ip,default"`
	CreatedAt   time.Time               `json:"created_at"`

	User *User `json:"user,omitzero" model:"belongs_to"`
}

func (AuditLog) TableName() string { return "audit_log" }
