// Package notify renders alert messages and sends them through channel types.
// Each channel type lives in its own sub-package; adding a type means adding a
// package and a config form. No framework imports.
package notify

import (
	"context"
	"fmt"
	"strings"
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

// Alert is what happened, independent of language.
type Alert struct {
	Event       string
	Severity    string
	Server      string
	Service     string
	Rule        string
	What        string // e.g. "nginx is down"
	Action      string // e.g. "restart attempt 2 of 3"
	Reason      string
	IncidentURL string
	At          time.Time
}

// Message is a rendered alert addressed to one recipient.
type Message struct {
	Recipient string
	Subject   string
	Text      string
}

// Render turns an alert into a subject and plain-text body in "en" or "ar".
func Render(a Alert, lang string) (subject, body string) {
	t := texts["en"]
	if lang == "ar" {
		t = texts["ar"]
	}

	head := t.events[a.Event]
	if head == "" {
		head = a.Event
	}
	sev := t.severity[a.Severity]
	if sev == "" {
		sev = a.Severity
	}

	subject = fmt.Sprintf("[%s] %s: %s", strings.ToUpper(sevOrInfo(a.Severity)), head, a.Server)
	if a.Service != "" {
		subject += " / " + a.Service
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n", head)
	line := func(label, value string) {
		if value != "" {
			fmt.Fprintf(&b, "%s: %s\n", label, value)
		}
	}
	line(t.server, a.Server)
	line(t.service, a.Service)
	line(t.severityLabel, sev)
	line(t.what, a.What)
	line(t.action, a.Action)
	line(t.reason, a.Reason)
	line(t.rule, a.Rule)
	if !a.At.IsZero() {
		line(t.time, a.At.UTC().Format("2006-01-02 15:04:05 UTC"))
	}
	if a.IncidentURL != "" {
		fmt.Fprintf(&b, "\n%s: %s\n", t.details, a.IncidentURL)
	}
	return subject, b.String()
}

func sevOrInfo(s string) string {
	if s == "" {
		return "info"
	}
	return s
}

type text struct {
	events                                                                    map[string]string
	severity                                                                  map[string]string
	server, service, severityLabel, what, action, reason, rule, time, details string
}

var texts = map[string]text{
	"en": {
		events: map[string]string{
			EventOpened:        "Problem detected",
			EventHealSucceeded: "Repaired automatically",
			EventHealFailed:    "Automatic repair failed",
			EventResolved:      "Resolved",
			EventTest:          "Test message from Mendwatch",
			EventChannelDown:   "Notification channel failing",
		},
		severity: map[string]string{"info": "info", "warning": "warning", "critical": "critical"},
		server:   "Server", service: "Service", severityLabel: "Severity", what: "What happened",
		action: "What was done", reason: "Reason", rule: "Rule", time: "Time", details: "Details",
	},
	"ar": {
		events: map[string]string{
			EventOpened:        "تم رصد مشكلة",
			EventHealSucceeded: "تم الإصلاح تلقائيًا",
			EventHealFailed:    "فشل الإصلاح التلقائي",
			EventResolved:      "تم حل المشكلة",
			EventTest:          "رسالة تجريبية من Mendwatch",
			EventChannelDown:   "قناة إشعارات تفشل في الإرسال",
		},
		severity: map[string]string{"info": "معلومة", "warning": "تحذير", "critical": "حرج"},
		server:   "السيرفر", service: "الخدمة", severityLabel: "الخطورة", what: "ماذا حدث",
		action: "ما الذي تم", reason: "السبب", rule: "القاعدة", time: "الوقت", details: "التفاصيل",
	},
}
