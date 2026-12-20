package healer

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/clock"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/detector"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/health"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/ids"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/runner"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/rules"
)

type sink struct {
	mu     sync.Mutex
	events []protocol.Event
	ids    []string
}

func (s *sink) Emit(id string, e protocol.Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ids = append(s.ids, id)
	s.events = append(s.events, e)
}

func (s *sink) kinds() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, e := range s.events {
		out = append(out, e.Kind)
	}
	return out
}

func (s *sink) last() protocol.Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.events[len(s.events)-1]
}

func (s *sink) count(kind string) int {
	n := 0
	for _, k := range s.kinds() {
		if k == kind {
			n++
		}
	}
	return n
}

var (
	restartNginx = []string{"systemctl", "restart", "nginx.service"}
	testNginx    = []string{"/usr/sbin/nginx", "-t"}
	t0           = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
)

func nginx() detector.Service {
	return detector.Service{
		ID: "generic:nginx", Name: "nginx", Kind: "nginx", Detector: "generic", Unit: "nginx.service",
		TestCmd: testNginx, RestartCmd: restartNginx, ReloadCmd: []string{"systemctl", "reload", "nginx.service"},
	}
}

func ssh() detector.Service {
	return detector.Service{ID: "generic:ssh", Kind: "ssh", Detector: "generic", RestartCmd: []string{"systemctl", "restart", "ssh.service"}, Protected: true}
}

func downRule(kind string) rules.Rule {
	for _, r := range rules.Defaults() {
		if r.ID == "default-down-"+kind {
			return r
		}
	}
	panic("no default rule for " + kind)
}

type fixture struct {
	clk  *clock.Fake
	run  *runner.Fake
	sink *sink
	h    *Healer
}

func newFixture(t *testing.T, p protocol.Policy, svcs ...detector.Service) *fixture {
	t.Helper()
	f := &fixture{clk: clock.NewFake(t0), run: runner.NewFake(), sink: &sink{}}
	f.run.Set(runner.Result{Output: "syntax is ok"}, testNginx...)
	f.run.Set(runner.Result{}, restartNginx...)
	f.h = New(f.clk, f.run, f.sink, nil, p)
	f.h.Settle = 5 * time.Second
	f.h.SetInventory(svcs)
	return f
}

func states(kv ...string) Observation {
	o := Observation{Health: map[string]health.Result{}}
	for i := 0; i+1 < len(kv); i += 2 {
		o.Health[kv[i]] = health.Result{ID: kv[i], State: kv[i+1]}
	}
	return o
}

var (
	down = states("generic:nginx", protocol.StateStopped, "generic:ssh", protocol.StateStopped)
	up   = states("generic:nginx", protocol.StateRunning, "generic:ssh", protocol.StateRunning)
)

// at advances the fake clock to t0+d and runs one step.
func (f *fixture) at(d time.Duration, obs Observation) {
	f.clk.Advance(t0.Add(d).Sub(f.clk.Now()))
	f.h.Step(context.Background(), obs)
}

func (f *fixture) restarts() int { return f.run.Count(restartNginx...) }

func eq(t *testing.T, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("events %v, want %v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("events %v, want %v", got, want)
		}
	}
}

func TestStoppedNginxIsRestartedAndRecovers(t *testing.T) {
	f := newFixture(t, protocol.Policy{Rules: []rules.Rule{downRule("nginx")}}, nginx())
	f.at(0, down)
	f.at(29*time.Second, down)
	if f.restarts() != 0 || len(f.sink.kinds()) != 0 {
		t.Fatal("acted before the rule's for duration")
	}
	if w := f.h.NextWake(); !w.Equal(t0.Add(30 * time.Second)) {
		t.Fatalf("next wake %v", w)
	}
	f.at(30*time.Second, down)
	if f.restarts() != 1 || f.run.Count(testNginx...) != 1 {
		t.Fatalf("calls %v", f.run.Calls())
	}
	calls := f.run.Calls()
	if calls[0][0] != "/usr/sbin/nginx" || calls[1][1] != "restart" {
		t.Fatalf("config test must run before restart: %v", calls)
	}
	eq(t, f.sink.kinds(), protocol.EventRuleFired, protocol.EventHealAttempt)
	if w := f.h.NextWake(); !w.Equal(t0.Add(35 * time.Second)) {
		t.Fatalf("verify wake %v", w)
	}
	f.at(35*time.Second, up)
	eq(t, f.sink.kinds(), protocol.EventRuleFired, protocol.EventHealAttempt, protocol.EventHealSucceeded)
	ev := f.sink.last()
	if !ev.OK || ev.RuleID != "default-down-nginx" || ev.ServiceID != "generic:nginx" || ev.Attempt != 1 || ev.Metric != rules.MetricServiceStatus {
		t.Fatalf("event %+v", ev)
	}
	for _, id := range f.sink.ids {
		if !ids.Valid(id) {
			t.Fatalf("event id %q is not a uuid", id)
		}
	}
	// Back to ok: a new outage goes through pending again.
	f.at(40*time.Second, down)
	if f.restarts() != 1 {
		t.Fatal("restarted without waiting for the for duration again")
	}
}

func TestBrokenConfigNeverRestarts(t *testing.T) {
	f := newFixture(t, protocol.Policy{Rules: []rules.Rule{downRule("nginx")}}, nginx())
	f.run.Set(runner.Result{Output: "nginx: [emerg] unknown directive \"foo\"", ExitCode: 1}, testNginx...)
	f.at(0, down)
	f.at(30*time.Second, down)
	if f.restarts() != 0 {
		t.Fatal("restarted nginx with a broken config")
	}
	eq(t, f.sink.kinds(), protocol.EventRuleFired, protocol.EventHealFailed)
	ev := f.sink.last()
	if ev.Reason != ReasonConfigInvalid || ev.Severity != rules.SeverityCritical || ev.Message == "" {
		t.Fatalf("event %+v", ev)
	}
	// While the config stays broken it is re-tested every ConfigRecheck,
	// quietly: no restart and no new event.
	for d := 31 * time.Second; d <= 5*time.Minute; d += 10 * time.Second {
		f.at(d, down)
	}
	if f.restarts() != 0 || len(f.sink.kinds()) != 2 || f.run.Count(testNginx...) != 9 { // 30s, then 61s, 91s … 271s
		t.Fatalf("while broken: restarts %d, events %v, tests %d", f.restarts(), f.sink.kinds(), f.run.Count(testNginx...))
	}

	// The admin fixes the config: the next re-test passes and nginx is
	// restarted as the first real attempt.
	f.run.Set(runner.Result{Output: "syntax is ok"}, testNginx...)
	f.at(5*time.Minute+30*time.Second, down)
	if f.restarts() != 1 {
		t.Fatalf("restarts %d after the config was fixed", f.restarts())
	}
	f.at(5*time.Minute+35*time.Second, up)
	eq(t, f.sink.kinds(), protocol.EventRuleFired, protocol.EventHealFailed, protocol.EventHealAttempt, protocol.EventHealSucceeded)
	if ev := f.sink.last(); ev.Attempt != 1 {
		t.Fatalf("attempt %d", ev.Attempt)
	}
}

func TestStartedByHandWhileTheConfigIsBroken(t *testing.T) {
	f := newFixture(t, protocol.Policy{Rules: []rules.Rule{downRule("nginx")}}, nginx())
	f.run.Set(runner.Result{Output: "emerg", ExitCode: 1}, testNginx...)
	f.at(0, down)
	f.at(30*time.Second, down)
	f.at(40*time.Second, up)
	eq(t, f.sink.kinds(), protocol.EventRuleFired, protocol.EventHealFailed, protocol.EventRuleRecovered)
	if f.restarts() != 0 {
		t.Fatal("restarted")
	}
	f.at(50*time.Second, down)
	if f.restarts() != 0 || len(f.sink.kinds()) != 3 {
		t.Fatal("a new outage must wait for the rule's for duration again")
	}
}

func TestBackoffMaxAttemptsAndCooldown(t *testing.T) {
	f := newFixture(t, protocol.Policy{Rules: []rules.Rule{downRule("nginx")}}, nginx())
	// Backoff 10s, 30s, 2m; settle 5s; 3 attempts; cooldown 10m.
	steps := []struct {
		at       time.Duration
		restarts int
	}{
		{0, 0},
		{30 * time.Second, 1}, // attempt 1
		{35 * time.Second, 1}, // verify fails → next attempt at 45s
		{44 * time.Second, 1},
		{45 * time.Second, 2}, // attempt 2
		{50 * time.Second, 2}, // verify fails → next at 80s
		{79 * time.Second, 2},
		{80 * time.Second, 3}, // attempt 3
		{85 * time.Second, 3}, // verify fails, max attempts → heal_failed + cooldown until 685s
	}
	for _, s := range steps {
		f.at(s.at, down)
		if got := f.restarts(); got != s.restarts {
			t.Fatalf("at %v: %d restarts, want %d", s.at, got, s.restarts)
		}
	}
	eq(t, f.sink.kinds(), protocol.EventRuleFired, protocol.EventHealAttempt, protocol.EventHealAttempt, protocol.EventHealAttempt, protocol.EventHealFailed)
	ev := f.sink.last()
	if ev.Reason != ReasonStillFailing || ev.Attempt != 3 || ev.Severity != rules.SeverityCritical {
		t.Fatalf("heal_failed %+v", ev)
	}
	if w := f.h.NextWake(); !w.Equal(t0.Add(685 * time.Second)) {
		t.Fatalf("cooldown wake %v", w)
	}
	f.at(684*time.Second, down)
	if f.restarts() != 3 {
		t.Fatal("acted during cooldown")
	}
	f.at(685*time.Second, down) // cooldown over → pending again
	f.at(714*time.Second, down)
	if f.restarts() != 3 {
		t.Fatal("skipped the for duration after cooldown")
	}
	f.at(715*time.Second, down)
	if f.restarts() != 4 || f.sink.count(protocol.EventRuleFired) != 2 {
		t.Fatalf("restarts %d, events %v", f.restarts(), f.sink.kinds())
	}
}

func TestRecoveryWhileWaitingForBackoff(t *testing.T) {
	f := newFixture(t, protocol.Policy{Rules: []rules.Rule{downRule("nginx")}}, nginx())
	f.at(0, down)
	f.at(30*time.Second, down)
	f.at(35*time.Second, down) // next attempt at 45s
	f.at(40*time.Second, up)
	eq(t, f.sink.kinds(), protocol.EventRuleFired, protocol.EventHealAttempt, protocol.EventHealSucceeded)
	if f.restarts() != 1 {
		t.Fatal("extra restart")
	}
}

func TestUnknownStateDoesNothing(t *testing.T) {
	f := newFixture(t, protocol.Policy{Rules: []rules.Rule{downRule("nginx")}}, nginx())
	unknown := states("generic:nginx", protocol.StateUnknown)
	for d := time.Duration(0); d < 5*time.Minute; d += 10 * time.Second {
		f.at(d, unknown)
	}
	if f.restarts() != 0 || len(f.sink.kinds()) != 0 {
		t.Fatal("acted on an unknown state")
	}
}

func TestRateLimit(t *testing.T) {
	r := downRule("nginx")
	r.MaxAttempts, r.Backoff, r.Cooldown, r.For = 10, []rules.Duration{0}, 0, 0
	f := newFixture(t, protocol.Policy{Rules: []rules.Rule{r}}, nginx())
	ctx := context.Background()

	for i := range 8 {
		f.clk.Advance(time.Minute)
		if ev := f.h.Command(ctx, "cmd-"+string(rune('a'+i)), protocol.Command{Action: protocol.CommandRestart, ServiceID: "generic:nginx"}); !ev.OK {
			t.Fatalf("manual restart %d refused: %+v", i, ev)
		}
	}
	start := f.clk.Now().Sub(t0)
	for i := 0; i < 6; i++ {
		f.at(start+time.Duration(i)*5*time.Second, down)
	}
	if f.restarts() != MaxActionsPerHour {
		t.Fatalf("%d restarts in an hour, limit is %d", f.restarts(), MaxActionsPerHour)
	}
	ev := f.sink.last()
	if ev.Kind != protocol.EventHealFailed || ev.Reason != ReasonRateLimited {
		t.Fatalf("last event %+v", ev)
	}
	if ev := f.h.Command(ctx, "cmd-x", protocol.Command{Action: protocol.CommandRestart, ServiceID: "generic:nginx"}); ev.OK || ev.Reason != ReasonRateLimited {
		t.Fatalf("manual restart over the limit: %+v", ev)
	}
	// An hour after the first actions, the window has room again.
	f.clk.Advance(time.Hour)
	f.h.Step(ctx, down)
	if f.restarts() != MaxActionsPerHour+1 {
		t.Fatalf("rate limit never resets: %d", f.restarts())
	}
}

func TestProtectedNeverActedOn(t *testing.T) {
	r := downRule("nginx")
	r.ID, r.Target = "restart-ssh", rules.Target{Type: rules.TargetKind, Value: "ssh"}
	f := newFixture(t, protocol.Policy{Rules: append(rules.Defaults(), r)}, ssh())
	for d := time.Duration(0); d <= 10*time.Minute; d += 10 * time.Second {
		f.at(d, down)
	}
	if n := f.run.Count("systemctl", "restart", "ssh.service"); n != 0 {
		t.Fatalf("protected service restarted %d times", n)
	}
	if f.sink.count(protocol.EventRuleFired) != 2 || f.sink.count(protocol.EventHealAttempt) != 0 {
		t.Fatalf("events %v (want the notify rule and the blocked repair rule to fire, nothing else)", f.sink.kinds())
	}
	f.at(11*time.Minute, up)
	if f.sink.count(protocol.EventRuleRecovered) != 2 {
		t.Fatalf("events %v", f.sink.kinds())
	}
	ev := f.h.Command(context.Background(), "c1", protocol.Command{Action: protocol.CommandRestart, ServiceID: "generic:ssh"})
	if ev.OK || ev.Reason != ReasonProtected || ev.CommandID != "c1" || f.sink.last().Kind != protocol.EventCommandResult {
		t.Fatalf("manual restart of ssh: %+v", ev)
	}
	if len(f.run.Calls()) != 0 {
		t.Fatalf("commands ran: %v", f.run.Calls())
	}
}

func TestMaintenance(t *testing.T) {
	skip := downRule("nginx") // skip_during_maintenance: true
	noSkip := downRule("nginx")
	noSkip.ID, noSkip.SkipDuringMaintenance = "nginx-no-skip", false
	noSkip.Target = rules.Target{Type: rules.TargetService, Value: "generic:nginx"}
	noSkip.Severity = rules.SeverityCritical // distinct key, so both rules apply

	cases := map[string]protocol.Policy{
		"server":    {Maintenance: true},
		"service":   {MaintenanceServices: []string{"generic:nginx"}},
		"auto-heal": {AutoHealDisabled: []string{"generic:nginx"}},
	}
	for name, p := range cases {
		t.Run(name, func(t *testing.T) {
			p.Rules = []rules.Rule{skip, noSkip}
			f := newFixture(t, p, nginx())
			for d := time.Duration(0); d <= 5*time.Minute; d += 10 * time.Second {
				f.at(d, down)
			}
			if f.restarts() != 0 || f.run.Count(testNginx...) != 0 {
				t.Fatalf("acted during maintenance: %v", f.run.Calls())
			}
			fired := f.sink.count(protocol.EventRuleFired)
			want := 1 // the no-skip rule still reports
			if name == "auto-heal" {
				want = 2 // not in maintenance: both rules report, neither repairs
			}
			if fired != want {
				t.Fatalf("rule_fired %d want %d: %v", fired, want, f.sink.kinds())
			}
			// Manual commands still work: maintenance only stops automatic actions.
			if ev := f.h.Command(context.Background(), "c", protocol.Command{Action: protocol.CommandRestart, ServiceID: "generic:nginx"}); !ev.OK {
				t.Fatalf("manual restart refused: %+v", ev)
			}
		})
	}

	// Leaving maintenance resumes healing.
	f := newFixture(t, protocol.Policy{Rules: []rules.Rule{skip}, Maintenance: true}, nginx())
	f.at(0, down)
	f.at(time.Minute, down)
	f.h.SetPolicy(protocol.Policy{Rules: []rules.Rule{skip}})
	f.at(2*time.Minute, down)
	f.at(2*time.Minute+30*time.Second, down)
	if f.restarts() != 1 {
		t.Fatalf("did not heal after maintenance: %d", f.restarts())
	}
}

func TestDryRunNeverRuns(t *testing.T) {
	f := newFixture(t, protocol.Policy{Rules: rules.Defaults()}, nginx())
	f.h.DryRun = true
	for d := time.Duration(0); d <= 15*time.Minute; d += 5 * time.Second {
		f.at(d, down)
	}
	if n := len(f.run.Calls()); n != 0 {
		t.Fatalf("dry-run ran %d commands: %v", n, f.run.Calls())
	}
	if f.sink.count(protocol.EventHealAttempt) == 0 {
		t.Fatal("dry-run should still report what it would do")
	}
	for _, e := range f.sink.events {
		if e.Kind == protocol.EventHealAttempt && e.Context["dry_run"] != true {
			t.Fatalf("attempt without dry_run marker: %+v", e)
		}
	}
	if ev := f.h.Command(context.Background(), "c", protocol.Command{Action: protocol.CommandRestart, ServiceID: "generic:nginx"}); !ev.OK || ev.Reason != ReasonDryRun {
		t.Fatalf("manual in dry-run: %+v", ev)
	}
	if len(f.run.Calls()) != 0 {
		t.Fatal("dry-run manual command ran")
	}
}

func TestNotInInventory(t *testing.T) {
	f := newFixture(t, protocol.Policy{Rules: rules.Defaults()}, nginx())
	ev := f.h.Command(context.Background(), "c", protocol.Command{Action: protocol.CommandRestart, ServiceID: "generic:sshd; rm -rf /"})
	if ev.OK || ev.Reason != ReasonNotInInventory {
		t.Fatalf("%+v", ev)
	}
	ev = f.h.Command(context.Background(), "c", protocol.Command{Action: protocol.CommandRescan})
	if ev.OK || ev.Reason != ReasonUnsupported {
		t.Fatalf("%+v", ev)
	}
	// Reload uses the detector's reload command, and runs the config test first.
	f.run.Set(runner.Result{}, "systemctl", "reload", "nginx.service")
	if ev := f.h.Command(context.Background(), "c", protocol.Command{Action: protocol.CommandReload, ServiceID: "generic:nginx"}); !ev.OK {
		t.Fatalf("%+v", ev)
	}
	if f.run.Count(testNginx...) != 1 || f.run.Count("systemctl", "reload", "nginx.service") != 1 {
		t.Fatalf("calls %v", f.run.Calls())
	}
	// A service that leaves the inventory can no longer be acted on.
	f.h.SetInventory(nil)
	if ev := f.h.Command(context.Background(), "c", protocol.Command{Action: protocol.CommandRestart, ServiceID: "generic:nginx"}); ev.Reason != ReasonNotInInventory {
		t.Fatalf("%+v", ev)
	}
}

func TestNotifyRuleFiresAndRecovers(t *testing.T) {
	r := rules.Rule{ID: "cpu", Name: "cpu", Enabled: true, Target: rules.Target{Type: rules.TargetServer},
		When: rules.Condition{Metric: rules.MetricServerCPU, Op: ">", Value: rules.Num(90)},
		For:  rules.Duration(time.Minute), Then: rules.ActionNotify, Cooldown: rules.Duration(10 * time.Minute), Severity: rules.SeverityWarning}
	f := newFixture(t, protocol.Policy{Rules: []rules.Rule{r}})
	hot := Observation{Server: &protocol.ServerSample{CPUPercent: 95}}
	cool := Observation{Server: &protocol.ServerSample{CPUPercent: 20}}
	f.at(0, hot)
	f.at(59*time.Second, hot)
	if len(f.sink.kinds()) != 0 {
		t.Fatal("fired early")
	}
	f.at(time.Minute, hot)
	f.at(2*time.Minute, hot)
	eq(t, f.sink.kinds(), protocol.EventRuleFired)
	if ev := f.sink.last(); ev.Observed != "95" || ev.ServiceID != "" || ev.Severity != rules.SeverityWarning {
		t.Fatalf("%+v", ev)
	}
	f.at(3*time.Minute, cool)
	eq(t, f.sink.kinds(), protocol.EventRuleFired, protocol.EventRuleRecovered)
	// Cooldown suppresses flapping.
	f.at(4*time.Minute, hot)
	f.at(6*time.Minute, hot)
	if f.sink.count(protocol.EventRuleFired) != 1 {
		t.Fatal("fired during cooldown")
	}
	f.at(13*time.Minute, hot)
	f.at(14*time.Minute, hot)
	if f.sink.count(protocol.EventRuleFired) != 2 {
		t.Fatalf("events %v", f.sink.kinds())
	}
}

func TestServerRules(t *testing.T) {
	disk := rules.Rule{ID: "disk", Name: "disk /var", Enabled: true, Target: rules.Target{Type: rules.TargetServer},
		When: rules.Condition{Metric: rules.MetricServerDisk, Op: ">", Value: rules.Num(85), Mount: "/var"},
		Then: rules.ActionNotify, Severity: rules.SeverityWarning}
	anyDisk := disk
	anyDisk.ID, anyDisk.When.Mount, anyDisk.Severity = "disk-any", "", rules.SeverityCritical
	mem := rules.Rule{ID: "mem", Name: "restart php when memory is high", Enabled: true, Target: rules.Target{Type: rules.TargetServer},
		When: rules.Condition{Metric: rules.MetricServerMemory, Op: ">", Value: rules.Num(95)},
		Then: rules.ActionRestart, ActionKind: "php-fpm", MaxAttempts: 1, Severity: rules.SeverityWarning}
	php := func(id string) detector.Service {
		return detector.Service{ID: id, Kind: "php-fpm", RestartCmd: []string{"restart", id}}
	}
	f := newFixture(t, protocol.Policy{Rules: []rules.Rule{disk, anyDisk, mem}}, php("a:php-fpm-82"), php("a:php-fpm-74"), nginx())
	f.run.Set(runner.Result{}, "restart", "a:php-fpm-82")
	f.run.Set(runner.Result{}, "restart", "a:php-fpm-74")

	top := []protocol.ProcessGroup{{Name: "a:php-fpm-82", ServiceID: "a:php-fpm-82", Processes: 40, MemoryBytes: 3 << 30}}
	obs := Observation{Server: &protocol.ServerSample{MemPercent: 97, Disks: []protocol.DiskSample{{Mount: "/", Percent: 90}, {Mount: "/var", Percent: 50}}, Top: top}}
	f.at(0, obs)
	if f.run.Count("restart", "a:php-fpm-82") != 1 || f.run.Count("restart", "a:php-fpm-74") != 1 || f.restarts() != 0 {
		t.Fatalf("calls %v", f.run.Calls())
	}
	var diskEvents []protocol.Event
	for _, e := range f.sink.events {
		if e.Kind == protocol.EventRuleFired && e.Metric == rules.MetricServerDisk {
			diskEvents = append(diskEvents, e)
		}
	}
	if len(diskEvents) != 1 || diskEvents[0].RuleID != "disk-any" || diskEvents[0].Observed != "/ 90%" {
		t.Fatalf("disk events %+v", diskEvents)
	}
	if diskEvents[0].Context != nil {
		t.Errorf("disk alert carries processes: %+v", diskEvents[0].Context)
	}
	// The memory alert says which processes were using the memory.
	for _, e := range f.sink.events {
		if e.Kind == protocol.EventRuleFired && e.RuleID == "mem" {
			got, _ := e.Context["top"].([]protocol.ProcessGroup)
			if len(got) != 1 || got[0].Name != "a:php-fpm-82" {
				t.Errorf("memory alert context %+v", e.Context)
			}
		}
	}
	obs.Server.MemPercent = 60
	f.at(5*time.Second, obs)
	if f.sink.count(protocol.EventHealSucceeded) != 1 {
		t.Fatalf("events %v", f.sink.kinds())
	}
}

func TestServiceMetricRule(t *testing.T) {
	r := rules.Rule{ID: "php-mem", Name: "php memory", Enabled: true, Target: rules.Target{Type: rules.TargetKind, Value: "nginx"},
		When: rules.Condition{Metric: rules.MetricServiceMemory, Op: ">", Value: rules.Num(1 << 30)},
		Then: rules.ActionReload, MaxAttempts: 1, Severity: rules.SeverityWarning}
	f := newFixture(t, protocol.Policy{Rules: []rules.Rule{r}}, nginx())
	f.run.Set(runner.Result{}, "systemctl", "reload", "nginx.service")
	f.at(0, Observation{Services: map[string]protocol.ServiceSample{"generic:nginx": {MemoryBytes: 2 << 30}}})
	if f.run.Count("systemctl", "reload", "nginx.service") != 1 || f.restarts() != 0 {
		t.Fatalf("calls %v", f.run.Calls())
	}
}

func TestPolicyChangeDropsState(t *testing.T) {
	f := newFixture(t, protocol.Policy{Rules: []rules.Rule{downRule("nginx")}}, nginx())
	f.at(0, down)
	f.h.SetPolicy(protocol.Policy{})
	f.at(time.Minute, down)
	if f.restarts() != 0 || !f.h.NextWake().IsZero() {
		t.Fatal("removed rule still acts")
	}
}

func TestRateLimitSurvivesRestart(t *testing.T) {
	file := t.TempDir() + "/actions.json"
	f := newFixture(t, protocol.Policy{}, nginx())
	f.h.ActionsFile = file
	for range MaxActionsPerHour {
		f.clk.Advance(time.Minute)
		if ev := f.h.Command(context.Background(), "c", protocol.Command{Action: protocol.CommandRestart, ServiceID: "generic:nginx"}); !ev.OK {
			t.Fatalf("%+v", ev)
		}
	}
	// A new healer (agent restart) loads the history and still refuses.
	g := newFixture(t, protocol.Policy{}, nginx())
	g.clk.Advance(f.clk.Now().Sub(t0))
	g.h.ActionsFile = file
	if err := g.h.LoadActions(); err != nil {
		t.Fatal(err)
	}
	if ev := g.h.Command(context.Background(), "c", protocol.Command{Action: protocol.CommandRestart, ServiceID: "generic:nginx"}); ev.Reason != ReasonRateLimited {
		t.Fatalf("limit reset by a restart: %+v", ev)
	}
	g.clk.Advance(time.Hour)
	if ev := g.h.Command(context.Background(), "c", protocol.Command{Action: protocol.CommandRestart, ServiceID: "generic:nginx"}); !ev.OK {
		t.Fatalf("%+v", ev)
	}
}

func TestObserveOnlyNeverActs(t *testing.T) {
	f := newFixture(t, protocol.Policy{Rules: []rules.Rule{downRule("nginx")}}, nginx())
	f.h.ObserveOnly = true
	for d := time.Duration(0); d <= 10*time.Minute; d += 10 * time.Second {
		f.at(d, down)
	}
	if len(f.run.Calls()) != 0 {
		t.Fatalf("observe-only agent ran commands: %v", f.run.Calls())
	}
	if f.sink.count(protocol.EventRuleFired) != 1 || f.sink.count(protocol.EventHealAttempt) != 0 {
		t.Fatalf("events %v (want the rule to fire and no repair)", f.sink.kinds())
	}
	ev := f.h.Command(context.Background(), "c1", protocol.Command{Action: protocol.CommandRestart, ServiceID: nginx().ID})
	if ev.OK || ev.Reason != ReasonObserveOnly || len(f.run.Calls()) != 0 {
		t.Fatalf("manual restart in observe-only mode: %+v", ev)
	}
}

func unresponsive(pid int) Observation {
	return Observation{Health: map[string]health.Result{"generic:nginx": {ID: "generic:nginx", State: protocol.StateDegraded, PID: pid}}}
}

// A frozen process ignores the restart's polite stop. When the next attempt
// finds the same process, it is killed first, as systemd does after
// TimeoutStopSec; a restart that did replace the process is not followed by a kill.
func TestStuckProcessIsKilledBeforeTheSecondRestart(t *testing.T) {
	r := rules.Unresponsive()[0]
	for _, u := range rules.Unresponsive() {
		if u.ID == "default-unresponsive-nginx" {
			r = u
		}
	}
	f := newFixture(t, protocol.Policy{Rules: []rules.Rule{r}}, nginx())
	f.at(0, unresponsive(4242))
	f.at(time.Minute, unresponsive(4242)) // attempt 1
	if f.restarts() != 1 || f.run.Count("kill", "-KILL", "4242") != 0 {
		t.Fatalf("attempt 1: %v", f.run.Calls())
	}
	f.at(time.Minute+5*time.Second, unresponsive(4242))   // verify: still failing
	f.at(2*time.Minute+5*time.Second, unresponsive(4242)) // attempt 2: same process
	calls := f.run.Calls()
	n := len(calls)
	if f.restarts() != 2 || n < 4 || strings.Join(calls[n-4], " ") != "systemctl kill --signal=KILL -- nginx.service" ||
		strings.Join(calls[n-3], " ") != "pkill -KILL -P 4242" || strings.Join(calls[n-2], " ") != "kill -KILL 4242" ||
		calls[n-1][1] != "restart" {
		t.Fatalf("attempt 2 must kill the stuck process, then restart: %v", calls)
	}
	if ev := f.sink.last(); ev.Kind != protocol.EventHealAttempt || ev.Context["killed_pid"] != 4242 {
		t.Fatalf("event %+v", ev)
	}

	g := newFixture(t, protocol.Policy{Rules: []rules.Rule{r}}, nginx())
	g.at(0, unresponsive(4242))
	g.at(time.Minute, unresponsive(4242))
	g.at(time.Minute+5*time.Second, unresponsive(5353)) // restarted, still failing
	g.at(2*time.Minute+5*time.Second, unresponsive(5353))
	if g.restarts() != 2 || g.run.Count("kill", "-KILL", "5353") != 0 || g.run.Count("kill", "-KILL", "4242") != 0 {
		t.Fatalf("a replaced process must not be killed: %v", g.run.Calls())
	}
}

// After a failed repair the incident stays open; when the problem clears,
// even during the cooldown (fixed by hand), the healer says so once.
func TestRecoveryAfterAFailedRepairIsReported(t *testing.T) {
	f := newFixture(t, protocol.Policy{Rules: []rules.Rule{downRule("nginx")}}, nginx())
	for _, d := range []time.Duration{0, 30, 35, 45, 50, 80, 85} { // three attempts, heal_failed at 85 s
		f.at(d*time.Second, down)
	}
	eq(t, f.sink.kinds(), protocol.EventRuleFired, protocol.EventHealAttempt, protocol.EventHealAttempt,
		protocol.EventHealAttempt, protocol.EventHealFailed)
	f.at(2*time.Minute, up) // fixed by hand, inside the 10 min cooldown
	f.at(3*time.Minute, up)
	eq(t, f.sink.kinds(), protocol.EventRuleFired, protocol.EventHealAttempt, protocol.EventHealAttempt,
		protocol.EventHealAttempt, protocol.EventHealFailed, protocol.EventRuleRecovered)
	if f.restarts() != 3 {
		t.Fatalf("restarts %d", f.restarts())
	}
}

// OpenLiteSpeed's unit has KillMode=none: restarting it while frozen leaves
// the unit stopped, without a main PID, and the frozen processes alive. That
// is not a successful repair; the next attempt kills the whole unit.
func TestRestartThatLeavesTheServiceStoppedIsNotASuccess(t *testing.T) {
	r := rules.Unresponsive()[0]
	f := newFixture(t, protocol.Policy{Rules: []rules.Rule{r}}, nginx())
	stopped := Observation{Health: map[string]health.Result{"generic:nginx": {ID: "generic:nginx", State: protocol.StateStopped}}}
	f.run.Set(runner.Result{}, "kill", "-0", "4242") // the frozen process is still there
	f.at(0, unresponsive(4242))
	f.at(time.Minute, unresponsive(4242)) // attempt 1
	f.at(time.Minute+5*time.Second, stopped)
	if n := f.sink.count(protocol.EventHealSucceeded); n != 0 {
		t.Fatalf("a stopped service was reported healed: %v", f.sink.kinds())
	}
	f.at(2*time.Minute+5*time.Second, stopped) // attempt 2: old process still alive
	if f.restarts() != 2 || f.run.Count("systemctl", "kill", "--signal=KILL", "--", "nginx.service") != 1 {
		t.Fatalf("attempt 2 must kill the unit, then restart: %v", f.run.Calls())
	}
	f.at(2*time.Minute+10*time.Second, up)
	if n := f.sink.count(protocol.EventHealSucceeded); n != 1 {
		t.Fatalf("events %v", f.sink.kinds())
	}
}

// systemd brings a crashing service back within seconds, so only its restart
// counter shows the crashes. Three within an hour raise the alert; it clears
// once they age out. Restarts before the agent started are not counted.
func TestServiceThatKeepsCrashingIsReported(t *testing.T) {
	f := newFixture(t, protocol.Policy{Rules: []rules.Rule{rules.CrashLoop()}}, nginx())
	restarts := func(n int) Observation {
		return Observation{Health: map[string]health.Result{"generic:nginx": {ID: "generic:nginx", State: protocol.StateRunning, Restarts: n}}}
	}
	f.at(0, restarts(7)) // baseline
	f.at(time.Minute, restarts(8))
	f.at(10*time.Minute, restarts(9))
	if n := f.sink.count(protocol.EventRuleFired); n != 0 {
		t.Fatalf("fired after 2 restarts: %v", f.sink.kinds())
	}
	f.at(20*time.Minute, restarts(10))
	if ev := f.sink.last(); ev.Kind != protocol.EventRuleFired || ev.Observed != "3" {
		t.Fatalf("third restart within the hour: %+v", ev)
	}
	if f.restarts() != 0 {
		t.Fatal("the crash rule must only notify")
	}
	f.at(time.Hour+time.Minute, restarts(10)) // the first restart aged out
	if ev := f.sink.last(); ev.Kind != protocol.EventRuleRecovered {
		t.Fatalf("expected recovery, got %v", f.sink.kinds())
	}

	g := newFixture(t, protocol.Policy{Rules: []rules.Rule{rules.CrashLoop()}}, nginx())
	g.at(0, restarts(5))
	g.at(time.Minute, restarts(0)) // started by hand: counter reset
	g.at(2*time.Minute, restarts(1))
	g.at(3*time.Minute, restarts(2))
	if n := g.sink.count(protocol.EventRuleFired); n != 0 {
		t.Fatalf("a counter reset counted as restarts: %v", g.sink.kinds())
	}
	h := newFixture(t, protocol.Policy{Rules: []rules.Rule{rules.CrashLoop()}}, nginx())
	h.at(0, restarts(-1))
	h.at(time.Minute, restarts(-1))
	if n := len(h.sink.kinds()); n != 0 {
		t.Fatalf("unknown counter: %v", h.sink.kinds())
	}
}
