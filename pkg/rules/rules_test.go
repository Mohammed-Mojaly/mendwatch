package rules

import (
	"encoding/json"
	"testing"
	"time"
)

func TestDefaultsAreValid(t *testing.T) {
	seen := map[string]bool{}
	for _, r := range Defaults() {
		if err := r.Validate(); err != nil {
			t.Errorf("default rule %s invalid: %v", r.ID, err)
		}
		if seen[r.ID] {
			t.Errorf("duplicate default id %s", r.ID)
		}
		seen[r.ID] = true
	}
}

func TestRuleJSONRoundTrip(t *testing.T) {
	in := `{"id":"x","name":"Restart PHP-FPM when down","enabled":true,
	"target":{"type":"kind","value":"php-fpm"},
	"when":{"metric":"service.status","op":"==","value":"down"},
	"for":"30s","then":"restart","max_attempts":3,"backoff":["10s","30s","2m"],
	"cooldown":"10m","severity":"warning","on_fail_severity":"critical","skip_during_maintenance":true}`
	var r Rule
	if err := json.Unmarshal([]byte(in), &r); err != nil {
		t.Fatal(err)
	}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	if r.For.D() != 30*time.Second || r.BackoffAfter(3) != 2*time.Minute || r.BackoffAfter(9) != 2*time.Minute {
		t.Fatalf("durations not parsed: %+v", r)
	}
	out, _ := json.Marshal(r)
	var back Rule
	if err := json.Unmarshal(out, &back); err != nil || back.When.Value.Str != "down" || back.Cooldown.D() != 10*time.Minute {
		t.Fatalf("round trip failed: %s %v", out, err)
	}
}

func TestValidateRejectsBadRules(t *testing.T) {
	base := func() Rule {
		return Rule{Name: "n", Enabled: true, Target: Target{Type: TargetServer},
			When: Condition{Metric: MetricServerCPU, Op: ">", Value: Num(90)}, Then: ActionNotify, Severity: SeverityWarning}
	}
	cases := map[string]func(*Rule){
		"unknown metric":        func(r *Rule) { r.When.Metric = "server.magic" },
		"bad op":                func(r *Rule) { r.When.Op = "==" },
		"string for number":     func(r *Rule) { r.When.Value = Str("high") },
		"service metric server": func(r *Rule) { r.When = Condition{Metric: MetricServiceStatus, Op: "==", Value: Str("down")} },
		"repair without kind":   func(r *Rule) { r.Then = ActionRestart; r.MaxAttempts = 1 },
		"offline repair": func(r *Rule) {
			r.When = Condition{Metric: MetricServerOffline, Op: "==", Value: Str("true")}
			r.Then = ActionRestart
			r.ActionKind = "nginx"
			r.MaxAttempts = 1
		},
		"no severity":       func(r *Rule) { r.Severity = "" },
		"bad action":        func(r *Rule) { r.Then = "rm -rf" },
		"mount on cpu":      func(r *Rule) { r.When.Mount = "/" },
		"too many attempts": func(r *Rule) { r.Then = ActionRestart; r.ActionKind = "nginx"; r.MaxAttempts = 99 },
		"repair ssh":        func(r *Rule) { r.Then = ActionRestart; r.ActionKind = "ssh"; r.MaxAttempts = 1 },
		"silent notify":     func(r *Rule) { r.Notify = NotifyNever },
		"on failure only":   func(r *Rule) { r.Notify = NotifyOnFailure },
		"bad notify": func(r *Rule) {
			r.Then = ActionRestart
			r.ActionKind = "nginx"
			r.MaxAttempts = 1
			r.Notify = "sometimes"
		},
	}
	for name, mutate := range cases {
		r := base()
		mutate(&r)
		if err := r.Validate(); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	r := base()
	if err := r.Validate(); err != nil {
		t.Fatalf("base rule should be valid: %v", err)
	}
	r.Then, r.ActionKind, r.MaxAttempts, r.Notify = ActionRestart, "php-fpm", 2, NotifyOnFailure
	if err := r.Validate(); err != nil {
		t.Fatalf("restart php-fpm, notify on failure should be valid: %v", err)
	}
}

func TestConditionEvaluation(t *testing.T) {
	c := Condition{Metric: MetricServerCPU, Op: ">=", Value: Num(90)}
	if !c.HoldsNum(90) || c.HoldsNum(89.9) {
		t.Fatal(">= wrong")
	}
	s := Condition{Metric: MetricServiceStatus, Op: "==", Value: Str("down")}
	if !s.HoldsStr("down") || s.HoldsStr("degraded") || s.HoldsNum(1) {
		t.Fatal("string condition wrong")
	}
}

func scoped(id, scope, scopeID string, enabled bool, threshold float64, at int) Scoped {
	return Scoped{
		Rule: Rule{ID: id, Name: id, Enabled: enabled, Target: Target{Type: TargetServer},
			When: Condition{Metric: MetricServerCPU, Op: ">", Value: Num(threshold)}, Then: ActionNotify, Severity: SeverityWarning},
		ScopeType: scope, ScopeID: scopeID, UpdatedAt: time.Unix(int64(at), 0),
	}
}

func TestResolveMostSpecificWins(t *testing.T) {
	all := []Scoped{
		scoped("g", ScopeGlobal, "", true, 90, 1),
		scoped("grp", ScopeGroup, "7", true, 80, 1),
		scoped("srv", ScopeServer, "42", true, 70, 1),
		scoped("other", ScopeServer, "43", true, 10, 1),
	}

	got := Resolve(all, ServerContext{ServerID: "42", GroupIDs: []string{"7"}})
	if len(got) != 1 || got[0].ID != "srv" {
		t.Fatalf("server rule should win, got %+v", got)
	}
	got = Resolve(all, ServerContext{ServerID: "1", GroupIDs: []string{"7"}})
	if len(got) != 1 || got[0].ID != "grp" {
		t.Fatalf("group rule should win, got %+v", got)
	}
	got = Resolve(all, ServerContext{ServerID: "1"})
	if len(got) != 1 || got[0].ID != "g" {
		t.Fatalf("global rule should apply, got %+v", got)
	}
}

func TestResolveDisabledOverrideSwitchesOff(t *testing.T) {
	all := []Scoped{scoped("g", ScopeGlobal, "", true, 90, 1), scoped("off", ScopeServer, "42", false, 90, 1)}
	if got := Resolve(all, ServerContext{ServerID: "42"}); len(got) != 0 {
		t.Fatalf("disabled server rule should switch off the global one, got %+v", got)
	}
}

func TestResolveTieBreaksOnUpdatedAt(t *testing.T) {
	all := []Scoped{scoped("a", ScopeGroup, "1", true, 90, 1), scoped("b", ScopeGroup, "2", true, 80, 5)}
	got := Resolve(all, ServerContext{ServerID: "9", GroupIDs: []string{"1", "2"}})
	if len(got) != 1 || got[0].ID != "b" {
		t.Fatalf("newest group rule should win, got %+v", got)
	}
}

func TestResolveKeepsSeverityTiers(t *testing.T) {
	var all []Scoped
	for _, r := range Defaults() {
		all = append(all, Scoped{Rule: r, ScopeType: ScopeGlobal})
	}
	got := Resolve(all, ServerContext{ServerID: "1"})
	if len(got) != len(Defaults()) {
		t.Fatalf("all defaults should survive, got %d of %d", len(got), len(Defaults()))
	}
}

func TestForServicePrefersSpecificTarget(t *testing.T) {
	rs := Defaults()
	special := rs[0]
	special.ID = "zz-special"
	special.Target = Target{Type: TargetService, Value: "aapanel:nginx"}
	special.MaxAttempts = 1
	rs = append(rs, special)

	got := ForService(rs, Subject{ID: "aapanel:nginx", Kind: "nginx"})
	if len(got) != 3 || got[0].ID != "default-service-restarting" || got[1].ID != "default-unresponsive-nginx" || got[2].ID != "zz-special" {
		t.Fatalf("service-targeted down rule should replace the kind's down rule only, got %+v", got)
	}
	got = ForService(rs, Subject{ID: "generic:sshd", Kind: "ssh", Protected: true})
	if len(got) != 3 || got[0].ID != "default-protected-down" || got[1].ID != "default-protected-unresponsive" || got[2].ID != "default-service-restarting" {
		t.Fatalf("protected rules expected, got %+v", got)
	}
	if n := len(ForServer(Defaults())); n != 4 {
		t.Fatalf("expected 4 agent-side server rules, got %d", n)
	}
}

// An empty field from the form must be refused, not read as 0.
func TestEmptyNumbersAreRefused(t *testing.T) {
	for _, in := range []string{
		`{"name":"n","enabled":true,"target":{"type":"server"},"when":{"metric":"server.cpu_percent","op":">","value":""},"then":"notify","severity":"warning"}`,
		`{"name":"n","enabled":true,"target":{"type":"kind","value":"nginx"},"when":{"metric":"service.status","op":"==","value":"down"},"then":"restart","action_kind":"nginx","max_attempts":"","severity":"warning"}`,
	} {
		var r Rule
		if err := json.Unmarshal([]byte(in), &r); err == nil {
			if err := r.Validate(); err == nil {
				t.Errorf("accepted %s as %+v", in, r)
			}
		}
	}
}

// Rules for every service only notify; the crash rule reaches custom units too.
func TestAllServicesTarget(t *testing.T) {
	r := CrashLoop()
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	if !r.Target.Matches(Subject{ID: "generic:myapp", Kind: "custom"}) {
		t.Fatal("the crash rule must watch custom units")
	}
	r.Then, r.ActionKind, r.MaxAttempts = ActionRestart, "nginx", 1
	if r.Validate() == nil {
		t.Fatal("a rule for all services must not repair")
	}
}
