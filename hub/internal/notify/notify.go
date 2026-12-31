// Package notify renders alert messages and sends them through channel types.
// Each channel type lives in its own sub-package; adding a type means adding a
// package and a config form. No framework imports.
package notify

import (
	"context"
	"time"
)

// Notifier sends one rendered message to one recipient of a channel.
type Notifier interface {
	Send(ctx context.Context, msg Message) error
}

// Events that can be notified.
const (
	EventOpened        = "opened"
	EventHealSucceeded = "heal_succeeded"
	EventHealFailed    = "heal_failed"
	EventResolved      = "resolved"
	EventTest          = "test"
	EventChannelDown   = "channel_unhealthy"
)

// Events lists the incident events a binding can subscribe to.
var Events = []string{EventOpened, EventHealSucceeded, EventHealFailed, EventResolved}

// Alert is what happened; templates turn it into words.
type Alert struct {
	Event       string
	Severity    string
	Server      string
	Service     string
	Rule        string
	What        string // e.g. "nginx is down"
	Action      string // e.g. "restart attempt 2 of 3"
	Reason      string
	Top         string // the heaviest processes, one per line
	Findings    string // vulnerable packages, one per line
	IncidentURL string
	At          time.Time
}

// Message is a rendered alert addressed to one recipient.
type Message struct {
	Recipient string
	Subject   string
	Text      string
	// HTML is the rich body: email HTML, or Telegram's HTML subset. Empty sends Text.
	HTML string
}
