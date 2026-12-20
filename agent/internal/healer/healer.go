// Package healer evaluates rules against observations and repairs services.
//
// Each (rule, subject) pair moves through:
//
//	ok → pending (condition true, waiting "for") → firing → healing (attempt n)
//	   → recovered | failed → cooldown → ok
//
// A repair refused because the service's config test fails stays in healing:
// the config is re-tested every ConfigRecheck and the repair runs once it
// passes, so fixing the config brings the service back.
//
// The healer never sleeps: Step is called by the agent loop with a fresh
// observation, and NextWake says when the next deadline falls.
package healer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/clock"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/detector"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/fsutil"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/health"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/ids"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/runner"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/rules"
)

// Hard safety limits. They are not read from the policy and cannot be
// changed by the hub.
const (
	MaxActionsPerHour = 10
	rateWindow        = time.Hour
)

// Failure reasons carried by events.
const (
	ReasonConfigInvalid  = "config_invalid"
	ReasonStillFailing   = "still_failing"
	ReasonRateLimited    = "rate_limited"
	ReasonProtected      = "protected"
	ReasonMaintenance    = "maintenance"
	ReasonNotInInventory = "not_in_inventory"
	ReasonUnsupported    = "unsupported_action"
	ReasonDryRun         = "dry_run"
	ReasonObserveOnly    = "observe_only"
	ReasonActionFailed   = "action_failed"
)

// ConfigRecheck is how often a broken config is re-tested while the service
// it blocks stays down.
const ConfigRecheck = 30 * time.Second

const (
	testTimeout   = 60 * time.Second
	actionTimeout = 3 * time.Minute
	maxOutput     = 1024
	serverSubject = "server"
)

// Sink receives events. id is a UUID v4 used as the envelope ID.
type Sink interface {
	Emit(id string, e protocol.Event)
}

// Observation is the latest view of the server handed to Step.
type Observation struct {
	Health   map[string]health.Result
	Services map[string]protocol.ServiceSample
	Server   *protocol.ServerSample
}

// Healer evaluates rules and runs repairs. It is safe for concurrent use.
type Healer struct {
	Clock  clock.Clock
	Runner runner.Runner
	Sink   Sink
	Log    *slog.Logger
	DryRun bool
	// Settle is how long to wait after an action before re-checking health.
	Settle time.Duration
	// ObserveOnly refuses every repair and every manual command.
	ObserveOnly bool
	// ActionsFile, when set, persists the rate-limit history so the hourly
	// limit also holds across agent restarts.
	ActionsFile string

	mu       sync.Mutex
	policy   protocol.Policy
	services []detector.Service
	byID     map[string]detector.Service
	subjects map[string]*subject
	actions  map[string][]time.Time
	pids     map[string]int          // main PID of each service in the last observation
	states   map[string]string       // state of each service in the last observation
	top      []protocol.ProcessGroup // heaviest processes in the last server sample

	restartBase map[string]int         // last NRestarts seen per service
	restartLog  map[string][]time.Time // when systemd restarted it, last hour
}

// RestartWindow is the span of MetricServiceRestarts.
const RestartWindow = time.Hour

type phase int

const (
	phaseOK phase = iota
	phasePending
	phaseFiring
	phaseHealing
	phaseCooldown
)

type subject struct {
	phase    phase
	since    time.Time // pending start
	attempt  int
	verifyAt time.Time // after an action, when to re-check
	nextAt   time.Time // when the next attempt is due
	until    time.Time // end of cooldown
	// awaitingConfig: the repair was refused for a broken config, already
	// reported; the config is re-tested at nextAt.
	awaitingConfig bool
	// restartedPID is the main PID the last restart attempt found.
	restartedPID int
	// unresolved: a repair failed and nothing has said the problem cleared
	// since, so the hub's incident is still open.
	unresolved bool
}

// New returns a healer with the given policy.
func New(c clock.Clock, r runner.Runner, sink Sink, log *slog.Logger, p protocol.Policy) *Healer {
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &Healer{
		Clock: c, Runner: r, Sink: sink, Log: log, Settle: 5 * time.Second,
		policy: p, byID: map[string]detector.Service{}, subjects: map[string]*subject{}, actions: map[string][]time.Time{},
	}
}

// SetPolicy replaces the rule set and maintenance state.
func (h *Healer) SetPolicy(p protocol.Policy) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.policy = p
}

// Policy returns the current policy.
func (h *Healer) Policy() protocol.Policy {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.policy
}

// SetInventory replaces the services the healer may act on.
func (h *Healer) SetInventory(svcs []detector.Service) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.services = slices.Clone(svcs)
	h.byID = detector.ByID(svcs)
}

// Step evaluates every rule once against obs.
func (h *Healer) Step(ctx context.Context, obs Observation) {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.Clock.Now()
	h.pids, h.states = map[string]int{}, map[string]string{}
	h.top = nil
	if obs.Server != nil {
		h.top = obs.Server.Top
	}
	for id, r := range obs.Health {
		h.pids[id], h.states[id] = r.PID, r.State
	}
	restarts := h.countRestarts(now, obs)
	seen := map[string]bool{}
	for _, svc := range h.services {
		subj := rules.Subject{ID: svc.ID, Kind: svc.Kind, Protected: svc.Protected}
		for _, r := range rules.ForService(h.policy.Rules, subj) {
			key := r.ID + "|" + svc.ID
			seen[key] = true
			holds, observed, known := evalService(r.When, svc.ID, obs, restarts)
			h.advance(ctx, now, r, key, svc.ID, holds, observed, known)
		}
	}
	for _, r := range rules.ForServer(h.policy.Rules) {
		key := r.ID + "|" + serverSubject
		seen[key] = true
		holds, observed, known := evalServer(r.When, obs.Server)
		h.advance(ctx, now, r, key, "", holds, observed, known)
	}
	for k := range h.subjects {
		if !seen[k] {
			delete(h.subjects, k)
		}
	}
}

// NextWake returns the earliest pending deadline, or the zero time.
func (h *Healer) NextWake() time.Time {
	h.mu.Lock()
	defer h.mu.Unlock()
	var next time.Time
	consider := func(t time.Time) {
		if !t.IsZero() && (next.IsZero() || t.Before(next)) {
			next = t
		}
	}
	byID := map[string]rules.Rule{}
	for _, r := range h.policy.Rules {
		byID[r.ID] = r
	}
	for k, s := range h.subjects {
		switch s.phase {
		case phasePending:
			ruleID, _, _ := strings.Cut(k, "|")
			if r, ok := byID[ruleID]; ok {
				consider(s.since.Add(r.For.D()))
			}
		case phaseHealing:
			consider(s.verifyAt)
			consider(s.nextAt)
		case phaseCooldown:
			consider(s.until)
		}
	}
	return next
}

func (h *Healer) advance(ctx context.Context, now time.Time, r rules.Rule, key, svcID string, holds bool, observed string, known bool) {
	st, ok := h.subjects[key]
	if !ok {
		st = &subject{}
		h.subjects[key] = st
	}
	if r.SkipDuringMaintenance && h.inMaintenance(svcID) {
		*st = subject{}
		return
	}
	if st.unresolved && known && !holds {
		// Fixed by hand or by itself after a failed repair, possibly during
		// the cooldown: close the incident instead of leaving it open.
		h.emit(protocol.Event{Kind: protocol.EventRuleRecovered, Severity: r.Severity, Observed: observed}, r, svcID)
		st.unresolved = false
	}
	for range 3 { // a step may pass through cooldown → ok → pending
		switch st.phase {
		case phaseCooldown:
			if now.Before(st.until) {
				return
			}
			*st = subject{unresolved: st.unresolved}
		case phaseOK:
			if !known || !holds {
				return
			}
			st.phase, st.since = phasePending, now
		case phasePending:
			if !known {
				return
			}
			if !holds {
				*st = subject{}
				return
			}
			if now.Sub(st.since) < r.For.D() {
				return
			}
			h.fire(ctx, now, r, st, svcID, observed)
			return
		case phaseFiring:
			if known && !holds {
				h.emit(protocol.Event{Kind: protocol.EventRuleRecovered, Severity: r.Severity, Observed: observed}, r, svcID)
				h.cooldown(now, r, st)
			}
			return
		case phaseHealing:
			if known {
				h.continueHealing(ctx, now, r, st, svcID, holds, observed)
			}
			return
		}
	}
}

func (h *Healer) fire(ctx context.Context, now time.Time, r rules.Rule, st *subject, svcID, observed string) {
	ev := protocol.Event{Kind: protocol.EventRuleFired, Severity: r.Severity, Observed: observed, Action: r.Then}
	if svcID == "" && explainedByProcesses(r.When.Metric) && len(h.top) > 0 {
		ev.Context = map[string]any{"top": slices.Clone(h.top)}
	}
	h.emit(ev, r, svcID)
	h.Log.Info("rule fired", "rule", r.Name, "service", svcID, "observed", observed)
	st.phase = phaseFiring
	st.unresolved = false // this cycle's own outcome resolves the incident
	if !r.Repairs() {
		return
	}
	st.phase, st.attempt = phaseHealing, 0
	h.attempt(ctx, now, r, st, svcID)
}

func (h *Healer) continueHealing(ctx context.Context, now time.Time, r rules.Rule, st *subject, svcID string, holds bool, observed string) {
	// A repaired service must be up: a restart that left an unresponsive
	// service stopped no longer matches "degraded", but it is not fixed.
	holds = holds || (svcID != "" && h.states[svcID] == protocol.StateStopped)
	if !st.verifyAt.IsZero() {
		if now.Before(st.verifyAt) {
			return
		}
		st.verifyAt = time.Time{}
		if !holds {
			h.succeeded(r, st, svcID, observed)
			return
		}
		if st.attempt >= r.MaxAttempts {
			h.emit(protocol.Event{Kind: protocol.EventHealFailed, Severity: r.FailSeverity(), Reason: ReasonStillFailing,
				Attempt: st.attempt, Action: r.Then, Observed: observed,
				Message: fmt.Sprintf("%s did not fix the problem after %d attempts", r.Then, st.attempt)}, r, svcID)
			h.Log.Warn("heal failed", "rule", r.Name, "service", svcID, "attempts", st.attempt)
			h.cooldown(now, r, st)
			st.unresolved = true
			return
		}
		st.nextAt = now.Add(r.BackoffAfter(st.attempt))
		return
	}
	if !holds {
		h.succeeded(r, st, svcID, observed)
		return
	}
	if now.Before(st.nextAt) {
		return
	}
	h.attempt(ctx, now, r, st, svcID)
}

func (h *Healer) succeeded(r rules.Rule, st *subject, svcID, observed string) {
	if st.awaitingConfig {
		// Started by someone else while the agent waited on the config.
		h.emit(protocol.Event{Kind: protocol.EventRuleRecovered, Severity: r.Severity, Observed: observed}, r, svcID)
		*st = subject{}
		return
	}
	h.emit(protocol.Event{Kind: protocol.EventHealSucceeded, Severity: r.Severity, Attempt: st.attempt,
		Action: r.Then, Observed: observed, OK: true}, r, svcID)
	h.Log.Info("heal succeeded", "rule", r.Name, "service", svcID, "attempt", st.attempt)
	*st = subject{}
}

func (h *Healer) cooldown(now time.Time, r rules.Rule, st *subject) {
	if r.Cooldown.D() <= 0 {
		*st = subject{}
		return
	}
	*st = subject{phase: phaseCooldown, until: now.Add(r.Cooldown.D())}
}

// attempt runs one repair attempt on every target of the rule.
func (h *Healer) attempt(ctx context.Context, now time.Time, r rules.Rule, st *subject, svcID string) {
	st.attempt++
	st.nextAt = time.Time{}
	// A restart that left the same process running did not stop it: init
	// scripts only ask nicely, and a frozen process never answers. Like
	// systemd after TimeoutStopSec, kill it before the next attempt.
	// The restart may also have left the unit without a main PID while the
	// old process lives on (KillMode=none, as OpenLiteSpeed's unit has).
	stuck := 0
	if r.Then == rules.ActionRestart && svcID != "" {
		pid := h.pids[svcID]
		if st.attempt > 1 && st.restartedPID > 0 &&
			(pid == st.restartedPID || (pid == 0 && h.alive(ctx, st.restartedPID))) {
			stuck = st.restartedPID
		}
		if pid > 0 {
			st.restartedPID = pid
		}
	}
	var acted, configInvalid, rateLimited int
	for _, target := range h.targets(r, svcID) {
		svc, reason := h.guard(target, true, now)
		if reason != "" {
			if reason == ReasonRateLimited {
				rateLimited++
			}
			h.Log.Warn("repair blocked", "rule", r.Name, "service", target, "reason", reason)
			continue
		}
		argv := actionCmd(svc, r.Then)
		if len(argv) == 0 {
			h.Log.Warn("service does not support action", "service", target, "action", r.Then)
			continue
		}
		if ok, out := h.configTest(ctx, svc); !ok {
			configInvalid++
			if !st.awaitingConfig {
				h.emit(protocol.Event{Kind: protocol.EventHealFailed, ServiceID: target, Severity: r.FailSeverity(),
					Reason: ReasonConfigInvalid, Attempt: st.attempt, Action: r.Then, Message: out}, r, target)
				h.Log.Warn("config test failed, not restarting", "service", target, "output", out)
			}
			continue
		}
		acted++
		h.record(target, now)
		ev := protocol.Event{Kind: protocol.EventHealAttempt, ServiceID: target, Severity: r.Severity, Attempt: st.attempt, Action: r.Then}
		if h.DryRun {
			h.Log.Info("dry-run: would run", "service", target, "cmd", strings.Join(argv, " "), "attempt", st.attempt)
			ev.Context = map[string]any{"dry_run": true, "command": strings.Join(argv, " ")}
		} else {
			if stuck > 0 && target == svcID {
				h.killStuck(ctx, svc, stuck)
				ev.Context = map[string]any{"killed_pid": stuck}
			}
			h.Log.Info("repairing", "service", target, "cmd", strings.Join(argv, " "), "attempt", st.attempt)
			res := h.Runner.Run(ctx, actionTimeout, argv...)
			ev.OK = res.OK()
			ev.Message = trim(res.Output)
			if ev.Context == nil {
				ev.Context = map[string]any{}
			}
			ev.Context["exit_code"] = res.ExitCode
			if res.Err != nil {
				ev.Reason, ev.Context["error"] = ReasonActionFailed, res.Err.Error()
			}
		}
		h.emit(ev, r, target)
	}

	switch {
	case acted > 0:
		st.verifyAt = now.Add(h.Settle)
		st.awaitingConfig = false
	case configInvalid > 0:
		st.attempt-- // nothing ran
		st.awaitingConfig = true
		st.nextAt = now.Add(ConfigRecheck)
	case rateLimited > 0:
		h.emit(protocol.Event{Kind: protocol.EventHealFailed, Severity: r.FailSeverity(), Reason: ReasonRateLimited,
			Attempt: st.attempt, Action: r.Then,
			Message: fmt.Sprintf("more than %d actions in an hour", MaxActionsPerHour)}, r, svcID)
		h.cooldown(now, r, st)
		st.unresolved = true
	default:
		// Nothing may be repaired (protected, maintenance, no such service):
		// behave like a notify rule until the condition clears.
		*st = subject{phase: phaseFiring}
	}
}

// killStuck SIGKILLs a service's main process and its direct children
// (php-fpm workers would otherwise be orphaned and keep the socket). A
// systemd unit is killed whole, whatever its KillMode says.
func (h *Healer) killStuck(ctx context.Context, svc detector.Service, pid int) {
	h.Log.Warn("restart left the same process running, killing it", "service", svc.ID, "pid", pid)
	if svc.Unit != "" {
		h.Runner.Run(ctx, 10*time.Second, "systemctl", "kill", "--signal=KILL", "--", svc.Unit)
	}
	p := strconv.Itoa(pid)
	h.Runner.Run(ctx, 10*time.Second, "pkill", "-KILL", "-P", p)
	h.Runner.Run(ctx, 10*time.Second, "kill", "-KILL", p)
}

// alive reports whether a process still exists.
func (h *Healer) alive(ctx context.Context, pid int) bool {
	return h.Runner.Run(ctx, 5*time.Second, "kill", "-0", strconv.Itoa(pid)).OK()
}

// targets lists the services a repair rule acts on: its own service, or for
// a server rule every inventoried service of action_kind.
func (h *Healer) targets(r rules.Rule, svcID string) []string {
	if svcID != "" {
		return []string{svcID}
	}
	var out []string
	for _, s := range h.services {
		if s.Kind == r.ActionKind {
			out = append(out, s.ID)
		}
	}
	return out
}

// guard applies the hard safety limits. automatic actions are also blocked
// by maintenance; manual commands from the hub are not.
func (h *Healer) guard(id string, automatic bool, now time.Time) (detector.Service, string) {
	svc, ok := h.byID[id]
	if !ok {
		return svc, ReasonNotInInventory
	}
	if h.ObserveOnly {
		return svc, ReasonObserveOnly
	}
	if svc.Protected {
		return svc, ReasonProtected
	}
	if automatic && (h.inMaintenance(id) || slices.Contains(h.policy.AutoHealDisabled, id)) {
		return svc, ReasonMaintenance
	}
	if !h.allowed(id, now) {
		return svc, ReasonRateLimited
	}
	return svc, ""
}

func (h *Healer) inMaintenance(id string) bool {
	return h.policy.Maintenance || (id != "" && slices.Contains(h.policy.MaintenanceServices, id))
}

func (h *Healer) allowed(id string, now time.Time) bool {
	recent := h.actions[id][:0]
	for _, t := range h.actions[id] {
		if now.Sub(t) < rateWindow {
			recent = append(recent, t)
		}
	}
	h.actions[id] = recent
	return len(recent) < MaxActionsPerHour
}

func (h *Healer) record(id string, now time.Time) {
	h.actions[id] = append(h.actions[id], now)
	if h.ActionsFile == "" {
		return
	}
	b, err := json.Marshal(h.actions)
	if err == nil {
		err = fsutil.WriteFileAtomic(h.ActionsFile, b, 0o600)
	}
	if err != nil {
		h.Log.Error("cannot persist action history", "err", err)
	}
}

// LoadActions restores the rate-limit history from ActionsFile.
func (h *Healer) LoadActions() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	b, err := os.ReadFile(h.ActionsFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var actions map[string][]time.Time
	if err := json.Unmarshal(b, &actions); err != nil {
		return err
	}
	now := h.Clock.Now()
	for id, ts := range actions {
		for _, t := range ts {
			if now.Sub(t) < rateWindow {
				h.actions[id] = append(h.actions[id], t)
			}
		}
	}
	return nil
}

func (h *Healer) configTest(ctx context.Context, svc detector.Service) (bool, string) {
	if len(svc.TestCmd) == 0 {
		return true, ""
	}
	if h.DryRun {
		h.Log.Info("dry-run: would test config", "service", svc.ID, "cmd", strings.Join(svc.TestCmd, " "))
		return true, ""
	}
	res := h.Runner.Run(ctx, testTimeout, svc.TestCmd...)
	return res.OK(), trim(res.Output)
}

func actionCmd(svc detector.Service, action string) []string {
	switch action {
	case rules.ActionRestart: // same string as protocol.CommandRestart
		return svc.RestartCmd
	case rules.ActionReload:
		return svc.ReloadCmd
	}
	return nil
}

// Command runs a manual restart or reload sent by the hub, under the same
// inventory, protection and rate limits as automatic repairs, and emits a
// command_result event.
func (h *Healer) Command(ctx context.Context, commandID string, c protocol.Command) protocol.Event {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.Clock.Now()
	ev := protocol.Event{Kind: protocol.EventCommandResult, CommandID: commandID, ServiceID: c.ServiceID, Action: c.Action}
	done := func(ok bool, reason, msg string) protocol.Event {
		ev.OK, ev.Reason, ev.Message = ok, reason, msg
		h.Log.Info("command", "action", c.Action, "service", c.ServiceID, "ok", ok, "reason", reason)
		h.emitRaw(&ev)
		return ev
	}
	if c.Action != protocol.CommandRestart && c.Action != protocol.CommandReload {
		return done(false, ReasonUnsupported, "")
	}
	svc, reason := h.guard(c.ServiceID, false, now)
	if reason != "" {
		return done(false, reason, "")
	}
	argv := actionCmd(svc, c.Action)
	if len(argv) == 0 {
		return done(false, ReasonUnsupported, "")
	}
	if ok, out := h.configTest(ctx, svc); !ok {
		return done(false, ReasonConfigInvalid, out)
	}
	h.record(svc.ID, now)
	if h.DryRun {
		h.Log.Info("dry-run: would run", "service", svc.ID, "cmd", strings.Join(argv, " "))
		return done(true, ReasonDryRun, "")
	}
	res := h.Runner.Run(ctx, actionTimeout, argv...)
	if !res.OK() {
		msg := trim(res.Output)
		if res.Err != nil {
			msg = res.Err.Error() + ": " + msg
		}
		return done(false, ReasonActionFailed, msg)
	}
	return done(true, "", trim(res.Output))
}

// Emit sends an event that does not come from a rule (e.g. a command result
// for rescan or set_maintenance).
func (h *Healer) Emit(e protocol.Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.emitRaw(&e)
}

func (h *Healer) emit(e protocol.Event, r rules.Rule, svcID string) {
	e.RuleID, e.RuleName, e.Metric = r.ID, r.Name, r.When.Metric
	if e.ServiceID == "" {
		e.ServiceID = svcID
	}
	h.emitRaw(&e)
}

func (h *Healer) emitRaw(e *protocol.Event) {
	if e.At.IsZero() {
		e.At = h.Clock.Now().UTC()
	}
	if h.Sink != nil {
		h.Sink.Emit(ids.New(), *e)
	}
}

// countRestarts turns systemd's NRestarts counters into restarts within
// RestartWindow. The first value seen is a baseline: when those restarts
// happened is unknown. A counter that went down was reset by a manual start.
func (h *Healer) countRestarts(now time.Time, obs Observation) map[string]int {
	if h.restartBase == nil {
		h.restartBase, h.restartLog = map[string]int{}, map[string][]time.Time{}
	}
	out := map[string]int{}
	for id, r := range obs.Health {
		if r.Restarts < 0 {
			continue
		}
		if prev, ok := h.restartBase[id]; ok && r.Restarts > prev {
			for i := 0; i < min(r.Restarts-prev, 100); i++ {
				h.restartLog[id] = append(h.restartLog[id], now)
			}
		}
		h.restartBase[id] = r.Restarts
		log := h.restartLog[id]
		for len(log) > 0 && now.Sub(log[0]) >= RestartWindow {
			log = log[1:]
		}
		h.restartLog[id] = log
		out[id] = len(log)
	}
	for id := range h.restartBase {
		if _, ok := obs.Health[id]; !ok {
			delete(h.restartBase, id)
			delete(h.restartLog, id)
		}
	}
	return out
}

func evalService(c rules.Condition, id string, obs Observation, restarts map[string]int) (holds bool, observed string, known bool) {
	switch c.Metric {
	case rules.MetricServiceRestarts:
		n, ok := restarts[id]
		if !ok {
			return false, "", false
		}
		return c.HoldsNum(float64(n)), strconv.Itoa(n), true
	case rules.MetricServiceStatus:
		r, ok := obs.Health[id]
		if !ok || r.State == protocol.StateUnknown || r.State == "" {
			return false, "", false
		}
		status := "up"
		switch r.State {
		case protocol.StateStopped:
			status = rules.StatusDown
		case protocol.StateDegraded:
			status = rules.StatusDegraded
		}
		return c.HoldsStr(status), r.State, true
	case rules.MetricServiceCPU, rules.MetricServiceMemory:
		s, ok := obs.Services[id]
		if !ok {
			return false, "", false
		}
		v := s.CPUPercent
		if c.Metric == rules.MetricServiceMemory {
			v = float64(s.MemoryBytes)
		}
		return c.HoldsNum(v), num(v), true
	}
	return false, "", false
}

func evalServer(c rules.Condition, s *protocol.ServerSample) (holds bool, observed string, known bool) {
	if s == nil {
		return false, "", false
	}
	var v float64
	switch c.Metric {
	case rules.MetricServerCPU:
		v = s.CPUPercent
	case rules.MetricServerMemory:
		v = s.MemPercent
	case rules.MetricServerSwap:
		v = s.SwapPercent
	case rules.MetricServerLoad1:
		v = s.Load1
	case rules.MetricServerDisk:
		var over []string
		for _, d := range s.Disks {
			if c.Mount != "" && d.Mount != c.Mount {
				continue
			}
			known = true
			if c.HoldsNum(d.Percent) {
				over = append(over, d.Mount+" "+num(d.Percent)+"%")
			}
		}
		return len(over) > 0, strings.Join(over, ", "), known
	default:
		return false, "", false
	}
	return c.HoldsNum(v), num(v), true
}

// explainedByProcesses reports whether the processes running at the time
// answer "what caused this" for a server metric.
func explainedByProcesses(metric string) bool {
	switch metric {
	case rules.MetricServerCPU, rules.MetricServerMemory, rules.MetricServerSwap, rules.MetricServerLoad1:
		return true
	}
	return false
}

func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func trim(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > maxOutput {
		s = s[:maxOutput] + "…"
	}
	return s
}
