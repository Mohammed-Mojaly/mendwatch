package alerting

import (
	"reflect"
	"testing"
	"time"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
)

func TestHealLifecycle(t *testing.T) {
	d := Apply(nil, protocol.Event{Kind: protocol.EventRuleFired, Severity: "warning", RuleName: "down", ServiceID: "aapanel:nginx"})
	if !d.Create || d.Notify != NotifyOpened || d.HealState != HealFiring {
		t.Fatalf("fired: %+v", d)
	}
	open := &Open{Severity: d.Severity, HealState: d.HealState}

	d = Apply(open, protocol.Event{Kind: protocol.EventHealAttempt, Attempt: 2, Action: "restart"})
	if d.Create || d.Notify != "" || d.Attempts != 2 || d.HealState != HealHealing {
		t.Fatalf("attempt: %+v", d)
	}
	open.Attempts, open.HealState = d.Attempts, d.HealState

	d = Apply(open, protocol.Event{Kind: protocol.EventHealFailed, Severity: "critical", Attempt: 3, Reason: "config_invalid"})
	if d.Notify != NotifyHealFailed || d.Severity != "critical" || d.Resolve || d.Message != "repair failed: config_invalid" {
		t.Fatalf("failed: %+v", d)
	}
	open.Severity = d.Severity

	d = Apply(open, protocol.Event{Kind: protocol.EventRuleRecovered})
	if !d.Resolve || d.Notify != NotifyResolved || d.Severity != "critical" {
		t.Fatalf("recovered: %+v", d)
	}
}

func TestHealSucceededResolvesWithoutExtraResolvedNotice(t *testing.T) {
	d := Apply(&Open{Severity: "warning"}, protocol.Event{Kind: protocol.EventHealSucceeded, Action: "restart"})
	if !d.Resolve || d.Notify != NotifyHealSucceeded {
		t.Fatalf("%+v", d)
	}
	if !Apply(nil, protocol.Event{Kind: protocol.EventHealSucceeded}).Ignore {
		t.Fatal("success without incident should be ignored")
	}
	if !Apply(nil, protocol.Event{Kind: protocol.EventRuleRecovered}).Ignore {
		t.Fatal("recovery without incident should be ignored")
	}
}

func TestRepeatedFireDoesNotRenotify(t *testing.T) {
	d := Apply(&Open{Severity: "warning", HealState: HealFiring}, protocol.Event{Kind: protocol.EventRuleFired})
	if d.Create || d.Notify != "" {
		t.Fatalf("%+v", d)
	}
}

func TestOfflineWaitsAfterHubRestart(t *testing.T) {
	now := time.Now()
	old := now.Add(-5 * time.Minute)
	recent := now.Add(-10 * time.Second)
	servers := []Seen{
		{ID: 1, Status: StatusOnline, LastSeenAt: &old},
		{ID: 2, Status: StatusOnline, LastSeenAt: &recent},
		{ID: 3, Status: StatusOffline, LastSeenAt: &old},
		{ID: 4, Status: StatusPending},
	}
	if got := Offline(now, now.Add(-30*time.Second), time.Minute, servers); got != nil {
		t.Fatalf("hub just restarted, nothing should go offline: %v", got)
	}
	if got := Offline(now, now.Add(-2*time.Minute), time.Minute, servers); !reflect.DeepEqual(got, []int64{1}) {
		t.Fatalf("expected [1], got %v", got)
	}
}

func TestRouteFiltersAndExclusive(t *testing.T) {
	all := []string{NotifyOpened, NotifyHealSucceeded, NotifyHealFailed, NotifyResolved}
	bindings := []Binding{
		{ChannelID: 1, ScopeType: BindGlobal, MinSeverity: "critical", Events: all},
		{ChannelID: 2, ScopeType: BindGroup, ScopeID: "7", MinSeverity: "warning", Events: all},
		{ChannelID: 3, ScopeType: BindServer, ScopeID: "42", MinSeverity: "info", Events: []string{NotifyHealFailed}},
		{ChannelID: 4, ScopeType: BindRule, ScopeID: "r1", MinSeverity: "info", Events: all},
		{ChannelID: 5, ScopeType: BindServer, ScopeID: "43", MinSeverity: "info", Events: all},
	}
	target := Target{ServerID: 42, GroupIDs: []int64{7}, RuleUID: "r1"}

	if got := Route(bindings, target, NotifyOpened, "warning"); !reflect.DeepEqual(got, []int64{2, 4}) {
		t.Fatalf("warning opened: %v", got)
	}
	if got := Route(bindings, target, NotifyHealFailed, "critical"); !reflect.DeepEqual(got, []int64{1, 2, 3, 4}) {
		t.Fatalf("critical failed: %v", got)
	}
	target.Exclusive = true
	if got := Route(bindings, target, NotifyHealFailed, "critical"); !reflect.DeepEqual(got, []int64{3}) {
		t.Fatalf("exclusive: %v", got)
	}
}

func TestDedupeRecipients(t *testing.T) {
	got := Dedupe([]Recipient{
		{ChannelID: 2, Key: "email:a@x.io", Address: "a@x.io"},
		{ChannelID: 1, Key: "email:a@x.io", Address: "A@x.io"},
		{ChannelID: 1, Key: "telegram:5", Address: "5"},
		{ChannelID: 3, Key: "telegram:5", Address: "5"},
	})
	if len(got) != 2 || got[0].ChannelID != 1 || got[1].ChannelID != 1 {
		t.Fatalf("%+v", got)
	}
}
