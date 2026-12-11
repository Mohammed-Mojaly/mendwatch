// Package health checks services in two layers: is the process up (PID file
// or systemd state), and do its probes (TCP or unix sockets) accept
// connections and, for the kinds in answer.go, answer.
package health

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"path"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/detector"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/procfs"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/runner"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/systemd"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
)

// ProbeResult is the outcome of one probe.
type ProbeResult struct {
	Type    string `json:"type"`
	Address string `json:"address"`
	OK      bool   `json:"ok"`
	Error   string `json:"error,omitempty"`
	// Inconclusive is set when the probe was refused for lack of privilege
	// (check run as a normal user); it does not make the service degraded.
	Inconclusive bool `json:"inconclusive,omitempty"`
}

// Result is the health of one service.
type Result struct {
	ID     string        `json:"id"`
	State  string        `json:"state"`
	Reason string        `json:"reason,omitempty"`
	PID    int           `json:"pid,omitempty"`
	Probes []ProbeResult `json:"probes,omitempty"`
	// Restarts is systemd's NRestarts: restarts it made on its own since the
	// unit was last started by hand. -1 when unknown (no unit, systemd < 235).
	Restarts int `json:"restarts"`
	// Gone marks a container or swarm service removed, stopped by hand or
	// finished since the last scan: worth rescanning soon.
	Gone bool `json:"-"`
}

// Checker runs health checks. It never changes the system.
type Checker struct {
	Root         string
	Runner       runner.Runner
	Dial         func(ctx context.Context, network, addr string) (net.Conn, error)
	ProbeTimeout time.Duration
	Parallel     int
	Log          *slog.Logger
	// HTTPEvery spaces the questions to a web server that answers (default 1m).
	HTTPEvery time.Duration
	Now       func() time.Time

	mu       sync.Mutex
	webAsked map[string]time.Time // probe → when a web server last answered
}

const cmdTimeout = 15 * time.Second

// Check returns the health of every service, keyed by service ID.
func (c *Checker) Check(ctx context.Context, svcs []detector.Service) map[string]Result {
	units := c.unitStates(ctx, svcs)
	var (
		procsOnce sync.Once
		procs     map[int]procfs.Proc
	)
	loadProcs := func() map[int]procfs.Proc {
		procsOnce.Do(func() { procs, _ = c.fs().Processes() })
		return procs
	}

	var dockerOnce sync.Once
	var dock *dockerState
	loadDocker := func() *dockerState {
		dockerOnce.Do(func() { dock = c.newDockerState(ctx) })
		return dock
	}

	out := make(map[string]Result, len(svcs))
	var mu sync.Mutex
	var wg sync.WaitGroup
	parallel := c.Parallel
	if parallel <= 0 {
		parallel = 8
	}
	sem := make(chan struct{}, parallel)
	for _, s := range svcs {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			var r Result
			switch {
			case s.Container != "":
				r = loadDocker().container(ctx, s)
			case s.Swarm != "":
				r = loadDocker().swarmService(s)
			default:
				r = c.process(ctx, s, units, loadProcs)
			}
			if r.State == protocol.StateRunning && len(s.Probes) > 0 {
				c.probe(ctx, s, &r)
			}
			mu.Lock()
			out[s.ID] = r
			mu.Unlock()
		}()
	}
	wg.Wait()
	return out
}

func (c *Checker) fs() procfs.FS { return procfs.FS{Root: c.Root} }

func (c *Checker) log() *slog.Logger {
	if c.Log == nil {
		return slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return c.Log
}

func (c *Checker) process(ctx context.Context, s detector.Service, units map[string]map[string]string, procs func() map[int]procfs.Proc) Result {
	r := Result{ID: s.ID, State: protocol.StateUnknown, Restarts: -1}
	fsys := c.fs()

	if s.PidFile != "" {
		pid, err := fsys.ReadPidFile(s.PidFile)
		if err == nil && fsys.Alive(pid) {
			r.State, r.PID = protocol.StateRunning, pid
			return r
		}
		permission := errors.Is(err, fs.ErrPermission)
		// The PID file may be stale or in an unexpected place: look for the binary.
		if s.MainBinary != "" && !permission {
			pids, conclusive := fsys.FindExe(procs(), s.MainBinary)
			if len(pids) > 0 {
				r.State, r.PID, r.Reason = protocol.StateRunning, pids[0], "pid file stale, process found by binary"
				return r
			}
			if conclusive {
				r.State, r.Reason = protocol.StateStopped, "no process (pid file "+pidFileState(err)+")"
				return r
			}
		}
		if len(s.StatusCmd) == 0 {
			if permission {
				r.Reason = "pid file not readable"
				return r
			}
			r.State, r.Reason = protocol.StateStopped, "pid file "+pidFileState(err)
			return r
		}
	}

	if s.Unit != "" {
		if p, ok := units[s.Unit]; ok {
			r = unitResult(r, p)
			if n, err := strconv.Atoi(p["NRestarts"]); err == nil && n >= 0 {
				r.Restarts = n
			}
			// A unit made from a SysV init script stays "active (exited)"
			// after its daemons die; a oneshot unit without one is left alone.
			if r.State == protocol.StateRunning && p["SubState"] == "exited" && s.InitScript != "" {
				if all := procs(); len(all) > 0 && !anyInUnit(fsys, all, s.Unit) {
					r.State, r.PID, r.Reason = protocol.StateStopped, 0, "init script ran, but none of its processes are left"
				}
			}
			return r
		}
	}

	if s.PidFile == "" && s.MainBinary != "" {
		pids, conclusive := fsys.FindExe(procs(), s.MainBinary)
		if len(pids) > 0 {
			r.State, r.PID = protocol.StateRunning, pids[0]
			return r
		}
		if conclusive && len(s.StatusCmd) == 0 {
			r.State, r.Reason = protocol.StateStopped, "no process"
			return r
		}
	}

	if len(s.StatusCmd) > 0 {
		res := c.Runner.Run(ctx, cmdTimeout, s.StatusCmd...)
		switch {
		case res.Err != nil:
			r.Reason = res.Err.Error()
		case res.ExitCode == 0:
			r.State = protocol.StateRunning
		case res.ExitCode >= 1 && res.ExitCode <= 3: // LSB: dead or not running
			r.State, r.Reason = protocol.StateStopped, fmt.Sprintf("status exit %d", res.ExitCode)
		default:
			r.Reason = fmt.Sprintf("status exit %d", res.ExitCode)
		}
		return r
	}
	r.Reason = "no way to check the process"
	return r
}

// anyInUnit reports whether a process lives in the unit's cgroup, read from
// the unified hierarchy (cgroup v2) or systemd's own one (v1, CentOS 7).
func anyInUnit(fsys procfs.FS, procs map[int]procfs.Proc, unit string) bool {
	for pid := range procs {
		for _, line := range strings.Split(fsys.Cgroup(pid), "\n") {
			parts := strings.SplitN(line, ":", 3)
			if len(parts) != 3 || (parts[1] != "" && parts[1] != "name=systemd") {
				continue
			}
			if p := parts[2]; path.Base(p) == unit || strings.Contains(p, "/"+unit+"/") {
				return true
			}
		}
	}
	return false
}

func pidFileState(err error) string {
	if err == nil {
		return "points to a dead process"
	}
	return "missing"
}

// unitResult maps systemd's ActiveState (what `systemctl is-active` prints) to a state.
func unitResult(r Result, p map[string]string) Result {
	r.PID, _ = strconv.Atoi(p["MainPID"])
	active, sub := p["ActiveState"], p["SubState"]
	switch {
	case p["LoadState"] == "not-found":
		r.Reason = "unit not found"
	case active == "active" || active == "reloading":
		r.State = protocol.StateRunning
	case active == "inactive" || active == "failed":
		r.State, r.Reason, r.PID = protocol.StateStopped, active, 0
	case active == "activating" && sub == "auto-restart":
		r.State, r.Reason, r.PID = protocol.StateStopped, "crashed, systemd is restarting it", 0
	default:
		r.Reason = active + "/" + sub
	}
	return r
}

// unitStates reads the state of every unit in one systemctl call. --value is
// avoided because systemd before 230 (CentOS 7) does not have it.
func (c *Checker) unitStates(ctx context.Context, svcs []detector.Service) map[string]map[string]string {
	argv := []string{"systemctl", "show", "--no-pager", "-p", "Id", "-p", "LoadState", "-p", "ActiveState", "-p", "SubState", "-p", "MainPID", "-p", "NRestarts", "--"}
	n := len(argv)
	for _, s := range svcs {
		if s.Unit != "" {
			argv = append(argv, s.Unit)
		}
	}
	out := map[string]map[string]string{}
	if len(argv) == n {
		return out
	}
	res := c.Runner.Run(ctx, cmdTimeout, argv...)
	if res.Err != nil {
		c.log().Warn("systemctl show failed", "err", res.Err)
		return out
	}
	for _, b := range systemd.ParseShow(res.Output) {
		if id := b["Id"]; id != "" {
			out[id] = b
		}
	}
	return out
}

// mayAsk spaces the questions to a web server that keeps answering.
func (c *Checker) mayAsk(s detector.Service, p detector.Probe) bool {
	if !webKinds[s.Kind] {
		return true
	}
	every := c.HTTPEvery
	if every <= 0 {
		every = time.Minute
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	last, ok := c.webAsked[s.ID+"|"+p.Address]
	return !ok || c.now().Sub(last) >= every
}

// asked records when a web server answered; silence clears it, so the next
// check asks again.
func (c *Checker) asked(s detector.Service, p detector.Probe, ok bool) {
	if !webKinds[s.Kind] {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.webAsked == nil {
		c.webAsked = map[string]time.Time{}
	}
	if ok {
		c.webAsked[s.ID+"|"+p.Address] = c.now()
	} else {
		delete(c.webAsked, s.ID+"|"+p.Address)
	}
}

func (c *Checker) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func (c *Checker) probe(ctx context.Context, s detector.Service, r *Result) {
	timeout := c.ProbeTimeout
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	dial := c.Dial
	if dial == nil {
		d := &net.Dialer{}
		dial = d.DialContext
	}
	failed := 0
	for _, p := range s.Probes {
		pctx, cancel := context.WithTimeout(ctx, timeout)
		conn, err := dial(pctx, p.Type, p.Address)
		cancel()
		if err == nil {
			if q, ask := question(s.Kind, p); ask && c.mayAsk(s, p) {
				err = awaitAnswer(conn, q, timeout)
				c.asked(s, p, err == nil)
			}
			conn.Close()
		}
		pr := ProbeResult{Type: p.Type, Address: p.Address, OK: err == nil}
		switch {
		case err == nil:
		case errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.EPERM):
			pr.Error, pr.Inconclusive = err.Error(), true
		default:
			pr.Error = err.Error()
			failed++
		}
		r.Probes = append(r.Probes, pr)
	}
	if failed > 0 {
		r.State = protocol.StateDegraded
		r.Reason = fmt.Sprintf("%d of %d probes failing", failed, len(s.Probes))
	}
}
