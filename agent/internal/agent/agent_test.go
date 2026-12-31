package agent

import (
	"context"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/clock"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/collector"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/detector"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/docker"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/healer"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/health"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/procfs"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/runner"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/rules"
)

type oneService struct{ svc detector.Service }

func (oneService) Name() string             { return detector.GenericName }
func (oneService) Detect(detector.Env) bool { return true }
func (o oneService) Services(detector.Env) ([]detector.Service, error) {
	return []detector.Service{o.svc}, nil
}

type pub struct {
	mu        sync.Mutex
	states    []string
	metrics   int
	inventory int
}

func (p *pub) PublishMetrics(protocol.ServerSample) { p.mu.Lock(); p.metrics++; p.mu.Unlock() }
func (p *pub) PublishState(s protocol.ServiceState) {
	p.mu.Lock()
	p.states = append(p.states, s.To)
	p.mu.Unlock()
}
func (p *pub) PublishInventory([]protocol.Service)          { p.mu.Lock(); p.inventory++; p.mu.Unlock() }
func (p *pub) PublishComponents([]protocol.ComponentTarget) {}

type events struct {
	mu sync.Mutex
	ev []protocol.Event
}

func (e *events) Emit(_ string, ev protocol.Event) {
	e.mu.Lock()
	e.ev = append(e.ev, ev)
	e.mu.Unlock()
}
func (e *events) has(kind, reason string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, ev := range e.ev {
		if ev.Kind == kind && ev.Reason == reason {
			return true
		}
	}
	return false
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// TestLoopHealsStoppedService runs the real loop with a fake systemd: nginx
// is failed until the agent restarts it.
func TestLoopHealsStoppedService(t *testing.T) {
	fx := procfs.Fixture{Root: t.TempDir()}
	if err := fx.WriteFile("/proc/stat", "cpu 1 1 1 1 0 0 0 0\n"); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	active := "failed"
	run := runner.NewFake()
	run.Handler = func(argv []string) (runner.Result, bool) {
		cmd := strings.Join(argv, " ")
		mu.Lock()
		defer mu.Unlock()
		switch {
		case strings.HasPrefix(cmd, "systemctl show"):
			return runner.Result{Output: "Id=nginx.service\nLoadState=loaded\nActiveState=" + active + "\nSubState=x\nMainPID=0\n"}, true
		case cmd == "systemctl restart nginx.service":
			active = "active"
			return runner.Result{}, true
		case cmd == "/usr/sbin/nginx -t":
			return runner.Result{}, true
		}
		return runner.Result{}, false
	}

	rule := rules.Defaults()[0]
	for _, r := range rules.Defaults() {
		if r.ID == "default-down-nginx" {
			rule = r
		}
	}
	rule.For = 0
	ev := &events{}
	h := healer.New(clock.Real{}, run, ev, nil, protocol.Policy{Rules: []rules.Rule{rule}})
	h.Settle = 20 * time.Millisecond
	p := &pub{}
	a := &Agent{
		Root:   fx.Root,
		Runner: run,
		Detectors: []detector.Detector{oneService{detector.Service{
			ID: "generic:nginx", Kind: "nginx", Detector: "generic", Unit: "nginx.service",
			TestCmd: []string{"/usr/sbin/nginx", "-t"}, RestartCmd: []string{"systemctl", "restart", "nginx.service"},
		}}},
		Healer:         h,
		Checker:        &health.Checker{Root: fx.Root, Runner: run},
		Collector:      collector.New(fx.Root),
		Publisher:      p,
		CheckInterval:  10 * time.Millisecond,
		SampleInterval: 10 * time.Millisecond,
	}
	// Before the first scan the hello has no list at all, which the hub must
	// not read as "every service was removed".
	if hello := a.Hello(); hello.Services != nil {
		t.Fatalf("hello before the first scan = %+v", hello.Services)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { a.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()

	waitFor(t, "heal_succeeded", func() bool { return ev.has(protocol.EventHealSucceeded, "") })
	if n := run.Count("systemctl", "restart", "nginx.service"); n != 1 {
		t.Fatalf("restarts %d", n)
	}
	p.mu.Lock()
	if strings.Join(p.states, ",") != "stopped,running" || p.metrics == 0 || p.inventory != 1 {
		t.Fatalf("published states %v metrics %d inventory %d", p.states, p.metrics, p.inventory)
	}
	p.mu.Unlock()

	hello := a.Hello()
	if len(hello.Services) != 1 || hello.Detectors[0] != "generic" {
		t.Fatalf("hello %+v", hello)
	}

	// Hub commands: maintenance, then a manual restart of an unknown service.
	on := true
	a.Command("c1", protocol.Command{Action: protocol.CommandSetMaintenance, Maintenance: &on})
	waitFor(t, "maintenance", func() bool { return h.Policy().Maintenance })
	a.Command("c2", protocol.Command{Action: protocol.CommandRestart, ServiceID: "generic:ghost"})
	waitFor(t, "command result", func() bool { return ev.has(protocol.EventCommandResult, healer.ReasonNotInInventory) })

	a.ApplyPolicy(protocol.Policy{Version: 42})
	waitFor(t, "policy", func() bool { return h.Policy().Version == 42 })
}

// A check cut short by shutdown must not be reported as the services failing.
func TestCycleIgnoresChecksInterruptedByShutdown(t *testing.T) {
	fx := procfs.Fixture{Root: t.TempDir()}
	run := runner.NewFake()
	run.Handler = func([]string) (runner.Result, bool) {
		return runner.Result{ExitCode: -1, Err: context.Canceled}, true
	}
	ev := &events{}
	p := &pub{}
	a := &Agent{
		Root:      fx.Root,
		Runner:    run,
		Healer:    healer.New(clock.Real{}, run, ev, nil, protocol.Policy{}),
		Checker:   &health.Checker{Root: fx.Root, Runner: run},
		Collector: collector.New(fx.Root),
		Publisher: p,
		services:  []detector.Service{{ID: "generic:nginx", Kind: "nginx", Detector: "generic", Unit: "nginx.service"}},
		states:    map[string]string{"generic:nginx": protocol.StateRunning},
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	a.cycle(ctx, time.Now(), true)

	if len(p.states) != 0 || p.metrics != 0 || a.states["generic:nginx"] != protocol.StateRunning {
		t.Fatalf("published states %v metrics %d, state %s", p.states, p.metrics, a.states["generic:nginx"])
	}
}

// A service seen coming up asks for an early rescan, so its probes do not
// wait for the next periodic one (MariaDB at boot had none for 5 minutes).
func TestServiceThatStartsAsksForAnEarlyRescan(t *testing.T) {
	fx := procfs.Fixture{Root: t.TempDir()}
	if err := fx.AddProc(100, 1, "mariadbd", 0, 0, "/usr/sbin/mariadbd"); err != nil {
		t.Fatal(err)
	}
	run := runner.NewFake()
	active := false
	run.Handler = func(args []string) (runner.Result, bool) {
		if !active {
			return runner.Result{Output: "Id=mariadb.service\nLoadState=loaded\nActiveState=inactive\nSubState=dead\nMainPID=0\n"}, true
		}
		return runner.Result{Output: "Id=mariadb.service\nLoadState=loaded\nActiveState=active\nSubState=running\nMainPID=100\n"}, true
	}
	a := &Agent{
		Root:      fx.Root,
		Runner:    run,
		Healer:    healer.New(clock.Real{}, run, &events{}, nil, protocol.Policy{}),
		Checker:   &health.Checker{Root: fx.Root, Runner: run},
		Collector: collector.New(fx.Root),
		services:  []detector.Service{{ID: "generic:mariadb", Kind: "mariadb", Detector: "generic", Unit: "mariadb.service"}},
	}
	a.setup()
	ctx := context.Background()
	if a.cycle(ctx, time.Now(), false) {
		t.Fatal("first look at a stopped service asked for a rescan")
	}
	if a.cycle(ctx, time.Now(), false) {
		t.Fatal("a service that stayed stopped asked for a rescan")
	}
	active = true
	if !a.cycle(ctx, time.Now(), false) {
		t.Fatalf("a service that came up did not ask for a rescan (state %s)", a.states["generic:mariadb"])
	}
	if a.cycle(ctx, time.Now(), false) {
		t.Fatal("a service that stayed up asked for a rescan again")
	}
}

// A port the service closed on purpose (a vhost removed, swarm left) fails
// its probe until the next scan. Probes are rediscovered soon after a service
// turns degraded, before an unresponsive rule acts on a stale list; a frozen
// service still holds its sockets and stays degraded.
func TestServiceThatTurnsDegradedAsksForAnEarlyRescan(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	fx := procfs.Fixture{Root: t.TempDir()}
	if err := fx.AddProc(100, 1, "dockerd", 0, 0, "/usr/bin/dockerd"); err != nil {
		t.Fatal(err)
	}
	run := runner.NewFake()
	run.Handler = func(args []string) (runner.Result, bool) {
		return runner.Result{Output: "Id=docker.service\nLoadState=loaded\nActiveState=active\nSubState=running\nMainPID=100\n"}, true
	}
	a := &Agent{
		Root:      fx.Root,
		Runner:    run,
		Healer:    healer.New(clock.Real{}, run, &events{}, nil, protocol.Policy{}),
		Checker:   &health.Checker{Root: fx.Root, Runner: run},
		Collector: collector.New(fx.Root),
		services: []detector.Service{{ID: "generic:docker", Kind: "docker", Detector: "generic", Unit: "docker.service",
			Probes: []detector.Probe{{Type: "tcp", Address: addr}}}},
	}
	a.setup()
	ctx := context.Background()
	if a.cycle(ctx, time.Now(), false) {
		t.Fatal("first look at a running service asked for a rescan")
	}
	ln.Close()
	if !a.cycle(ctx, time.Now(), false) {
		t.Fatalf("a service that turned degraded did not ask for a rescan (state %s)", a.states["generic:docker"])
	}
	if a.cycle(ctx, time.Now(), false) {
		t.Fatal("a service that stayed degraded asked for a rescan again")
	}
}

// A deploy replaces a container: the old one is removed, and the new one is
// found by a scan brought forward rather than up to 5 minutes later.
func TestRemovedContainerAsksForAnEarlyRescan(t *testing.T) {
	root := t.TempDir()
	f := docker.NewFake(t, root)
	f.Put(docker.NewContainer("c1", "app", "running", "always"), false)
	run := runner.NewFake()
	a := &Agent{
		Root:      root,
		Runner:    run,
		Healer:    healer.New(clock.Real{}, run, &events{}, nil, protocol.Policy{}),
		Checker:   &health.Checker{Root: root, Runner: run},
		Collector: collector.New(root),
		services:  []detector.Service{{ID: "docker:app", Kind: "container", Detector: "docker", Container: "c1", Protected: true}},
	}
	a.setup()
	ctx := context.Background()
	if a.cycle(ctx, time.Now(), false) {
		t.Fatal("first look at a running container asked for a rescan")
	}
	f.Remove("c1")
	if !a.cycle(ctx, time.Now(), false) {
		t.Fatalf("a removed container did not ask for a rescan (state %s)", a.states["docker:app"])
	}
	if a.cycle(ctx, time.Now(), false) {
		t.Fatal("a container still gone asked for a rescan again")
	}
}
