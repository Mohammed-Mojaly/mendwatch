// Package alerting holds the hub's alert logic as pure functions: how agent
// events change incidents, when servers go offline, and which channels and
// recipients receive a notification. Persistence lives in the application.
package alerting

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"time"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/rules"
)

// Incident timeline kinds.
const (
	TimelineFired     = "fired"
	TimelineAttempt   = "attempt"
	TimelineSucceeded = "succeeded"
	TimelineFailed    = "failed"
	TimelineResolved  = "resolved"
	TimelineNotified  = "notified"
	TimelineNote      = "note"
)

// Notification events (match notify.Event*).
const (
	NotifyOpened        = "opened"
	NotifyHealSucceeded = "heal_succeeded"
	NotifyHealFailed    = "heal_failed"
	NotifyResolved      = "resolved"
)

// Heal states shown on an incident.
const (
	HealFiring    = "firing"
	HealHealing   = "healing"
	HealRecovered = "recovered"
	HealFailed    = "failed"
)

// Open is the state of the currently open incident for a server, service and rule.
type Open struct {
	Severity  string
	HealState string
	Attempts  int
}

// Decision says what to do with an incident after an event.
type Decision struct {
	Ignore    bool   // nothing to record
	Create    bool   // open a new incident
	Resolve   bool   // close the incident
	Severity  string // severity after the event
	HealState string
	Attempts  int
	Timeline  string
	Message   string
	Notify    string // notification event, empty for none
}

// Apply decides how an agent event changes the open incident (nil when none is open).
// A successful repair resolves the incident; its heal_succeeded notification is the
// resolution message, so no separate "resolved" notification is sent for it.
func Apply(open *Open, ev protocol.Event) Decision {
	d := Decision{Severity: ev.Severity, Message: describe(ev)}
	if open != nil {
		d.Severity = open.Severity
		d.HealState = open.HealState
		d.Attempts = open.Attempts
	}
	if d.Severity == "" {
		d.Severity = rules.SeverityWarning
	}

	switch ev.Kind {
	case protocol.EventRuleFired:
		d.Timeline = TimelineFired
		d.HealState = HealFiring
		if open == nil {
			d.Create = true
			d.Notify = NotifyOpened
		}
	case protocol.EventHealAttempt:
		d.Timeline = TimelineAttempt
		d.HealState = HealHealing
		d.Attempts = max(d.Attempts, ev.Attempt)
		if open == nil {
			d.Create = true
			d.Notify = NotifyOpened
		}
	case protocol.EventHealSucceeded:
		if open == nil {
			return Decision{Ignore: true}
		}
		d.Timeline = TimelineSucceeded
		d.HealState = HealRecovered
		d.Resolve = true
		d.Notify = NotifyHealSucceeded
	case protocol.EventHealFailed:
		d.Timeline = TimelineFailed
		d.HealState = HealFailed
		if ev.Severity != "" {
			d.Severity = ev.Severity
		}
		d.Attempts = max(d.Attempts, ev.Attempt)
		d.Create = open == nil
		d.Notify = NotifyHealFailed
	case protocol.EventRuleRecovered:
		if open == nil {
			return Decision{Ignore: true}
		}
		d.Timeline = TimelineResolved
		d.Resolve = true
		d.Notify = NotifyResolved
	case protocol.EventCheckError:
		if open == nil {
			return Decision{Ignore: true}
		}
		d.Timeline = TimelineNote
	default:
		return Decision{Ignore: true}
	}
	return d
}

// Title is a short incident title for an event.
func Title(ev protocol.Event) string {
	name := ev.RuleName
	if name == "" {
		name = ev.RuleID
	}
	if ev.ServiceID != "" {
		return ev.ServiceID + ": " + name
	}
	return name
}

func describe(ev protocol.Event) string {
	switch ev.Kind {
	case protocol.EventRuleFired:
		if ev.Observed != "" {
			return fmt.Sprintf("%s is %s", ev.Metric, ev.Observed)
		}
		return "condition met"
	case protocol.EventHealAttempt:
		return fmt.Sprintf("%s attempt %d", ev.Action, ev.Attempt)
	case protocol.EventHealSucceeded:
		return fmt.Sprintf("%s succeeded", ev.Action)
	case protocol.EventHealFailed:
		if ev.Reason != "" {
			return fmt.Sprintf("repair failed: %s", ev.Reason)
		}
		return "repair failed"
	case protocol.EventRuleRecovered:
		return "condition cleared"
	}
	if ev.Message != "" {
		return ev.Message
	}
	return ev.Kind
}

// Seen is what offline detection needs to know about a server.
type Seen struct {
	ID          int64
	Status      string
	LastSeenAt  *time.Time
	Maintenance bool
}

// Server statuses.
const (
	StatusPending = "pending"
	StatusOnline  = "online"
	StatusOffline = "offline"
)

// Offline returns the servers to mark offline. After a hub restart nothing is
// declared offline until one full threshold has passed, so the restart itself
// does not alert for every server.
func Offline(now, hubStarted time.Time, threshold time.Duration, servers []Seen) []int64 {
	if now.Sub(hubStarted) < threshold {
		return nil
	}
	var out []int64
	for _, s := range servers {
		if s.Status != StatusOnline || s.LastSeenAt == nil {
			continue
		}
		if now.Sub(*s.LastSeenAt) >= threshold {
			out = append(out, s.ID)
		}
	}
	return out
}

// Binding links a channel to a scope.
type Binding struct {
	ChannelID   int64
	ScopeType   string // global, group, server, rule
	ScopeID     string
	MinSeverity string
	Events      []string
}

// Binding scopes.
const (
	BindGlobal = "global"
	BindGroup  = "group"
	BindServer = "server"
	BindRule   = "rule"
)

// Target describes the incident being notified.
type Target struct {
	ServerID  int64
	GroupIDs  []int64
	RuleUID   string
	Exclusive bool // the server receives only its own server-scope bindings
}

// Route returns the channels that should receive event at severity, sorted.
// Bindings are additive down the hierarchy unless the server is exclusive.
func Route(bindings []Binding, t Target, event, severity string) []int64 {
	set := map[int64]bool{}
	server := strconv.FormatInt(t.ServerID, 10)
	for _, b := range bindings {
		if !applies(b, t, server) {
			continue
		}
		if rules.SeverityRank(severity) < rules.SeverityRank(b.MinSeverity) {
			continue
		}
		if len(b.Events) > 0 && !slices.Contains(b.Events, event) {
			continue
		}
		set[b.ChannelID] = true
	}
	out := make([]int64, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	slices.Sort(out)
	return out
}

func applies(b Binding, t Target, server string) bool {
	if t.Exclusive {
		return b.ScopeType == BindServer && b.ScopeID == server
	}
	switch b.ScopeType {
	case BindGlobal:
		return true
	case BindServer:
		return b.ScopeID == server
	case BindRule:
		return t.RuleUID != "" && b.ScopeID == t.RuleUID
	case BindGroup:
		for _, g := range t.GroupIDs {
			if strconv.FormatInt(g, 10) == b.ScopeID {
				return true
			}
		}
	}
	return false
}

// Recipient is one address or chat of one channel.
type Recipient struct {
	ChannelID int64
	Key       string // dedupe key, e.g. "email:a@b.c" or "telegram:-100123"
	Address   string // what the channel sends to
}

// Dedupe keeps the first recipient for each key so one address or chat receives
// one message per event, even when several channels name it.
func Dedupe(rs []Recipient) []Recipient {
	sort.SliceStable(rs, func(i, j int) bool { return rs[i].ChannelID < rs[j].ChannelID })
	seen := map[string]bool{}
	var out []Recipient
	for _, r := range rs {
		if seen[r.Key] {
			continue
		}
		seen[r.Key] = true
		out = append(out, r)
	}
	return out
}

// ChannelHealth decides whether a channel is unhealthy after consecutive failures.
func ChannelHealth(consecutiveFailures int) bool { return consecutiveFailures < UnhealthyAfter }

// UnhealthyAfter is the number of consecutive failed deliveries that marks a channel unhealthy.
const UnhealthyAfter = 3

// RuleAllows applies a rule's notify setting to one incident event. told says
// whether the incident's people were already notified (so they hear it resolve).
func RuleAllows(mode, event string, told bool) bool {
	switch mode {
	case rules.NotifyNever:
		return false
	case rules.NotifyOnFailure:
		return event == NotifyHealFailed || (event == NotifyResolved && told)
	}
	return true
}
