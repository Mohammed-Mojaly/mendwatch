// Package agent runs the main loop: discover services, check health,
// collect metrics, evaluate rules and repair, and publish to the hub.
package agent

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/collector"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/detector"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/healer"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/health"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/procfs"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/runner"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/sysinfo"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
)

// Publisher receives what the agent reports. The transport client implements it.
type Publisher interface {
	PublishMetrics(s protocol.ServerSample)
	PublishState(s protocol.ServiceState)
	PublishInventory(svcs []protocol.Service)
	PublishComponents(targets []protocol.ComponentTarget)
}

// SoftwareScanner lists installed software for the hub's security checks.
type SoftwareScanner interface {
	// Scan returns every target, or changed=false when nothing did since the last call.
	Scan(ctx context.Context) (targets []protocol.ComponentTarget, changed bool)
}

// PolicySaver persists a policy changed locally (set_maintenance).
type PolicySaver interface {
	Save(p protocol.Policy) error
}

// Agent is the main loop. Hello, ApplyPolicy and Command may be called from
// other goroutines (the transport); everything else runs in Run.
type Agent struct {
	Root        string
	Runner      runner.Runner
	Detectors   []detector.Detector
	CustomUnits []string
	Healer      *healer.Healer
	Checker     *health.Checker
	Collector   *collector.Collector
	Publisher   Publisher
	Policies    PolicySaver
	Software    SoftwareScanner // nil: no software inventory
	Log         *slog.Logger
	Version     string

	CheckInterval  time.Duration
	SampleInterval time.Duration
	RescanInterval time.Duration
	// QuickRescan follows a service coming up (its sockets exist only now) or
	// turning degraded (its probes may be stale).
	QuickRescan time.Duration
	// SoftwareInterval is how often installed software is checked for changes.
	SoftwareInterval time.Duration

	mu        sync.Mutex
	services  []detector.Service
	detectors []string
	osInfo    protocol.OSInfo
	wire      []byte // last published inventory, for change detection
	policyVer atomic.Int64

	states    map[string]string
	lastSvc   map[string]protocol.ServiceSample
	lastSrv   *protocol.ServerSample
	policies  chan protocol.Policy
	commands  chan command
	setupOnce sync.Once
}

type command struct {
	id  string
	cmd protocol.Command
}

func (a *Agent) setup() {
	a.setupOnce.Do(func() {
		if a.Log == nil {
			a.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
		}
		if a.CheckInterval <= 0 {
			a.CheckInterval = 10 * time.Second
		}
		if a.SampleInterval <= 0 {
			a.SampleInterval = 10 * time.Second
		}
		if a.RescanInterval <= 0 {
			a.RescanInterval = 5 * time.Minute
		}
		if a.QuickRescan <= 0 {
			a.QuickRescan = 15 * time.Second
		}
		if a.SoftwareInterval <= 0 {
			a.SoftwareInterval = 5 * time.Minute
		}
		a.states = map[string]string{}
		a.policies = make(chan protocol.Policy, 1)
		a.commands = make(chan command, 64)
	})
}

// Hello builds the first message of a hub connection.
func (a *Agent) Hello() protocol.Hello {
	a.setup()
	a.mu.Lock()
	defer a.mu.Unlock()
	var svcs []protocol.Service // nil until the first scan: "not known yet", not "none"
	if a.wire != nil {
		svcs = detector.ToProtocol(a.services)
	}
	return protocol.Hello{
		AgentVersion:  a.Version,
		Hostname:      sysinfo.Hostname(),
		OS:            a.osInfo,
		Detectors:     slices.Clone(a.detectors),
		Services:      svcs,
		PolicyVersion: a.policyVer.Load(), // not Healer.Policy(): its lock is held during repairs
		BootTime:      sysinfo.BootTime(procfs.FS{Root: a.Root}),
	}
}

// ApplyPolicy hands a new policy to the loop; only the latest one is kept.
func (a *Agent) ApplyPolicy(p protocol.Policy) {
	a.setup()
	for {
		select {
		case a.policies <- p:
			return
		default:
			select {
			case <-a.policies:
			default:
			}
		}
	}
}

// Command hands a hub command to the loop.
func (a *Agent) Command(id string, c protocol.Command) {
	a.setup()
	select {
	case a.commands <- command{id: id, cmd: c}:
	default:
		// Emit from another goroutine: the healer may be busy repairing and
		// this is called from the transport's read loop.
		go a.Healer.Emit(protocol.Event{Kind: protocol.EventCommandResult, CommandID: id, ServiceID: c.ServiceID,
			Action: c.Action, Reason: "busy", Message: "too many pending commands"})
	}
}

// Run loops until ctx is cancelled.
func (a *Agent) Run(ctx context.Context) error {
	a.setup()
	a.policyVer.Store(a.Healer.Policy().Version)
	a.mu.Lock()
	a.osInfo = sysinfo.OS(ctx, procfs.FS{Root: a.Root}, a.Runner)
	a.mu.Unlock()
	a.rescan(ctx)
	if a.Software != nil && a.Publisher != nil {
		go a.watchSoftware(ctx) // reads many files: never in the way of health checks
	}

	now := time.Now()
	nextCheck, nextRescan := now, now.Add(a.RescanInterval)
	var nextSample time.Time
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		wake := nextCheck
		if w := a.Healer.NextWake(); !w.IsZero() && w.Before(wake) {
			wake = w
		}
		if nextRescan.Before(wake) {
			wake = nextRescan
		}
		timer.Reset(max(time.Until(wake), 0))

		select {
		case <-ctx.Done():
			return nil
		case p := <-a.policies:
			a.applyPolicy(ctx, p)
			continue
		case c := <-a.commands:
			if a.command(ctx, c) {
				nextCheck = time.Now().Add(a.Healer.Settle)
			}
			continue
		case <-timer.C:
		}

		now = time.Now()
		if !now.Before(nextRescan) {
			a.rescan(ctx)
			nextRescan = now.Add(a.RescanInterval)
		}
		sample := !now.Before(nextSample)
		if sample {
			nextSample = now.Add(a.SampleInterval)
		}
		if a.cycle(ctx, now, sample) {
			if quick := now.Add(a.QuickRescan); quick.Before(nextRescan) {
				nextRescan = quick
			}
		}
		nextCheck = now.Add(a.CheckInterval)
	}
}

func (a *Agent) watchSoftware(ctx context.Context) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		if targets, changed := a.Software.Scan(ctx); changed && ctx.Err() == nil {
			a.Log.Info("software inventory", "targets", len(targets))
			a.Publisher.PublishComponents(targets)
		}
		timer.Reset(a.SoftwareInterval)
	}
}

// cycle checks every service, optionally samples metrics, and runs the healer.
// It reports whether a service's probes are worth rediscovering soon: one it
// had seen down came up (its sockets exist only now), or one turned degraded
// (it may have closed a port on purpose: a vhost removed, swarm left; a frozen
// service still holds its sockets and stays degraded), or a container was
// removed, stopped by hand or finished (a deploy may have replaced it).
func (a *Agent) cycle(ctx context.Context, now time.Time, sample bool) (rescan bool) {
	a.mu.Lock()
	svcs := slices.Clone(a.services)
	a.mu.Unlock()

	results := a.Checker.Check(ctx, svcs)
	if ctx.Err() != nil {
		// The agent is stopping: probes and systemctl calls were cut short, so
		// their failures say nothing about the services.
		return false
	}
	for _, s := range svcs {
		r := results[s.ID]
		prev, seen := a.states[s.ID]
		if seen && prev == r.State {
			continue
		}
		a.states[s.ID] = r.State
		if seen && (r.State == protocol.StateRunning || r.State == protocol.StateDegraded || r.Gone) {
			rescan = true
		}
		if seen {
			a.Log.Info("service state changed", "service", s.ID, "from", prev, "to", r.State, "reason", r.Reason)
		}
		if a.Publisher != nil {
			a.Publisher.PublishState(protocol.ServiceState{ServiceID: s.ID, From: prev, To: r.State, Reason: truncate(r.Reason), At: now.UTC()})
		}
	}

	if sample {
		procs := make([]collector.ServiceProc, 0, len(svcs))
		for _, s := range svcs {
			procs = append(procs, collector.ServiceProc{ID: s.ID, PID: results[s.ID].PID})
		}
		srv := a.Collector.Sample(now, procs)
		a.lastSvc = map[string]protocol.ServiceSample{}
		for i := range srv.Services {
			srv.Services[i].State = results[srv.Services[i].ID].State
			a.lastSvc[srv.Services[i].ID] = srv.Services[i]
		}
		a.lastSrv = &srv
		if a.Publisher != nil {
			a.Publisher.PublishMetrics(srv)
		}
	}

	a.Healer.Step(ctx, healer.Observation{Health: results, Services: a.lastSvc, Server: a.lastSrv})
	return rescan
}

func (a *Agent) rescan(ctx context.Context) {
	custom := slices.Clone(a.CustomUnits)
	custom = append(custom, a.Healer.Policy().CustomUnits...)
	slices.Sort(custom)
	custom = slices.Compact(custom)
	env := detector.Env{Ctx: ctx, Root: a.Root, Runner: a.Runner, Log: a.Log, CustomUnits: custom}
	res := detector.Discover(env, a.Detectors)
	if len(res.Services) > protocol.MaxServices {
		res.Services = res.Services[:protocol.MaxServices]
	}
	wire := detector.ToProtocol(res.Services)
	b, _ := json.Marshal(wire)

	a.mu.Lock()
	changed := string(b) != string(a.wire)
	a.services, a.detectors, a.wire = res.Services, res.Detectors, b
	a.mu.Unlock()

	a.Healer.SetInventory(res.Services)
	known := map[string]bool{}
	for _, s := range res.Services {
		known[s.ID] = true
	}
	for id := range a.states {
		if !known[id] {
			delete(a.states, id)
		}
	}
	if changed {
		a.Log.Info("inventory", "detectors", res.Detectors, "services", len(res.Services))
		// Published even on the first scan: a hello sent before it carried no services.
		if a.Publisher != nil {
			a.Publisher.PublishInventory(wire)
		}
	}
}

func (a *Agent) applyPolicy(ctx context.Context, p protocol.Policy) {
	old := a.Healer.Policy()
	a.Healer.SetPolicy(p)
	a.policyVer.Store(p.Version)
	a.Log.Info("policy applied", "version", p.Version, "rules", len(p.Rules), "maintenance", p.Maintenance)
	if !slices.Equal(old.CustomUnits, p.CustomUnits) {
		a.rescan(ctx)
	}
}

// command runs a hub command and reports whether a service was acted on.
func (a *Agent) command(ctx context.Context, c command) bool {
	result := func(ok bool, reason string) {
		a.Healer.Emit(protocol.Event{Kind: protocol.EventCommandResult, CommandID: c.id, Action: c.cmd.Action, OK: ok, Reason: reason})
	}
	switch c.cmd.Action {
	case protocol.CommandRestart, protocol.CommandReload:
		ev := a.Healer.Command(ctx, c.id, c.cmd)
		return ev.OK
	case protocol.CommandRescan:
		a.rescan(ctx)
		result(true, "")
	case protocol.CommandSetMaintenance:
		p := a.Healer.Policy()
		p.Maintenance = *c.cmd.Maintenance
		a.Healer.SetPolicy(p)
		if a.Policies != nil {
			if err := a.Policies.Save(p); err != nil {
				a.Log.Error("cannot persist maintenance", "err", err)
			}
		}
		a.Log.Info("maintenance", "on", p.Maintenance)
		result(true, "")
	default:
		result(false, healer.ReasonUnsupported)
	}
	return false
}

func truncate(s string) string {
	if len(s) > protocol.MaxString {
		return s[:protocol.MaxString]
	}
	return s
}
