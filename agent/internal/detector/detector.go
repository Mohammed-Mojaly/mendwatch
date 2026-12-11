// Package detector defines how services are discovered. A detector only
// describes services; shared code checks their health and runs their commands.
package detector

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/procfs"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/runner"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
)

// Service kinds shared by detectors and the default rules.
const (
	KindNginx      = "nginx"
	KindApache     = "apache"
	KindOLS        = "openlitespeed"
	KindMySQL      = "mysql"
	KindPostgreSQL = "postgresql"
	KindRedis      = "redis"
	KindPHPFPM     = "php-fpm"
	KindMemcached  = "memcached"
	KindMongoDB    = "mongod"
	KindDocker     = "docker"
	KindContainer  = "container"
	KindSwarm      = "swarm-service"
	KindSupervisor = "supervisor"
	KindCron       = "cron"
	KindSSH        = "ssh"
	KindFTP        = "pure-ftpd"
	KindPanel      = "aapanel"
	KindAgent      = "agent"
	KindCustom     = "custom"
)

// GenericName is the name of the systemd detector; every other detector is a panel.
const GenericName = "generic"

// MaxProbesPerService caps discovered probes so a busy service stays cheap to check.
const MaxProbesPerService = 4

// Env is what a detector may use: a filesystem root and a command runner.
type Env struct {
	Ctx         context.Context
	Root        string
	Runner      runner.Runner
	Log         *slog.Logger
	CustomUnits []string
}

// FS returns the filesystem view of the environment.
func (e Env) FS() procfs.FS { return procfs.FS{Root: e.Root} }

// Logger never returns nil.
func (e Env) Logger() *slog.Logger {
	if e.Log == nil {
		return slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return e.Log
}

// Context never returns nil.
func (e Env) Context() context.Context {
	if e.Ctx == nil {
		return context.Background()
	}
	return e.Ctx
}

// Probe is a liveness probe: a TCP address or a unix socket path.
type Probe = protocol.Probe

// Service is a discovered service with the commands that control it.
type Service struct {
	ID         string   `json:"id"`   // "<detector>:<name>"
	Name       string   `json:"name"` // "php-fpm-82"
	Kind       string   `json:"kind"` // "php-fpm"
	Version    string   `json:"version,omitempty"`
	Detector   string   `json:"detector"`
	Unit       string   `json:"unit,omitempty"`
	InitScript string   `json:"init_script,omitempty"`
	MainBinary string   `json:"main_binary,omitempty"`
	PidFile    string   `json:"pid_file,omitempty"`
	Probes     []Probe  `json:"probes,omitempty"`
	StatusCmd  []string `json:"status_cmd,omitempty"`
	TestCmd    []string `json:"test_cmd,omitempty"`
	RestartCmd []string `json:"restart_cmd"`
	ReloadCmd  []string `json:"reload_cmd,omitempty"`
	Protected  bool     `json:"protected"`
	// Container is the Docker container ID of a watched container; Swarm the
	// ID of a watched swarm service. Both are only ever read.
	Container string `json:"container,omitempty"`
	Swarm     string `json:"swarm,omitempty"`

	// MainPID is the PID seen at detection time; health checks look it up again.
	MainPID int `json:"-"`
}

// Detector discovers the services of one panel or init system.
type Detector interface {
	Name() string
	Detect(env Env) bool
	Services(env Env) ([]Service, error)
}

// PanelData is the hook for panel-level data (SPEC §14: sites, SSL expiry,
// cron jobs, backups). No detector implements it yet.
type PanelData interface {
	Sites(env Env) ([]Site, error)
	Jobs(env Env) ([]Job, error)
}

// Site is a website managed by a panel.
type Site struct {
	Name    string
	Domains []string
}

// Job is a scheduled task managed by a panel.
type Job struct {
	Name     string
	Schedule string
}

// Result is the outcome of a discovery run.
type Result struct {
	Detectors []string  `json:"detectors"`
	Services  []Service `json:"services"`
}

// Discover runs every matching detector, merges their services (panel
// services win over generic ones) and fills in probes from listening sockets.
func Discover(env Env, detectors []Detector) Result {
	log := env.Logger()
	var res Result
	var panel, generic []Service
	for _, d := range detectors {
		if !d.Detect(env) {
			log.Debug("detector does not match", "detector", d.Name())
			continue
		}
		res.Detectors = append(res.Detectors, d.Name())
		svcs, err := d.Services(env)
		if err != nil {
			log.Warn("detector failed", "detector", d.Name(), "err", err)
		}
		log.Debug("detector found services", "detector", d.Name(), "count", len(svcs))
		if d.Name() == GenericName {
			generic = append(generic, svcs...)
		} else {
			panel = append(panel, svcs...)
		}
	}
	res.Services = Merge(env, panel, generic)
	DiscoverProbes(env, res.Services)
	return res
}

// Merge keeps every panel service and the generic services that do not
// duplicate one: same kind and the same main binary or init script.
func Merge(env Env, panel, generic []Service) []Service {
	fs := env.FS()
	out := make([]Service, 0, len(panel)+len(generic))
	seenID := map[string]bool{}
	owned := map[string]bool{} // kind|path of panel services
	for _, s := range panel {
		if seenID[s.ID] {
			continue
		}
		seenID[s.ID] = true
		out = append(out, s)
		for _, p := range identity(fs, s) {
			owned[s.Kind+"|"+p] = true
		}
	}
	for _, s := range generic {
		if seenID[s.ID] {
			continue
		}
		dup := false
		for _, p := range identity(fs, s) {
			if owned[s.Kind+"|"+p] {
				dup = true
			}
		}
		if dup {
			env.Logger().Debug("generic service duplicates a panel service", "id", s.ID)
			continue
		}
		seenID[s.ID] = true
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func identity(fs procfs.FS, s Service) []string {
	var out []string
	for _, p := range []string{s.MainBinary, s.InitScript} {
		if p == "" {
			continue
		}
		p = filepath.Clean(p)
		out = append(out, p)
		if fs.Root == "" || fs.Root == "/" {
			if real, err := filepath.EvalSymlinks(p); err == nil && real != p {
				out = append(out, real)
			}
		}
	}
	return out
}

// DiscoverProbes replaces each service's probes with the TCP and unix
// sockets its process tree listens on. When the tree cannot be read (not
// root, service stopped) the detector's own probes are kept.
func DiscoverProbes(env Env, svcs []Service) {
	fs := env.FS()
	procs, err := fs.Processes()
	if err != nil {
		env.Logger().Debug("cannot list processes", "err", err)
		return
	}
	listeners := fs.Listeners()
	for i := range svcs {
		s := &svcs[i]
		pid := s.MainPID
		if pid <= 0 && s.PidFile != "" {
			pid, _ = fs.ReadPidFile(s.PidFile)
		}
		if pid <= 0 {
			continue
		}
		var found []Probe
		seen := map[string]bool{}
		// Children moved to another cgroup are not the service: sshd's
		// per-login sessions live in the user's session scope and listen on
		// forwarded ports that vanish when the login ends.
		// docker-proxy children hold published container ports: they come
		// and go with containers and say nothing about the daemon.
		group := fs.Cgroup(pid)
		for _, p := range procfs.Tree(procs, pid) {
			if p != pid && procs[p].Comm == "docker-proxy" {
				continue
			}
			if p != pid && group != "" {
				if g := fs.Cgroup(p); g != "" && g != group {
					continue
				}
			}
			inodes, err := fs.SocketInodes(p)
			if err != nil {
				env.Logger().Debug("cannot read sockets", "id", s.ID, "pid", p, "err", err)
				break
			}
			for _, ino := range inodes {
				l, ok := listeners[ino]
				if !ok {
					continue
				}
				pr := toProbe(l)
				key := pr.Type + "|" + probeKey(pr)
				if !seen[key] {
					seen[key] = true
					found = append(found, pr)
				}
			}
		}
		if len(found) == 0 {
			continue
		}
		sort.SliceStable(found, func(i, j int) bool {
			if found[i].Type != found[j].Type {
				return found[i].Type == "tcp"
			}
			return found[i].Address < found[j].Address
		})
		if len(found) > MaxProbesPerService {
			found = found[:MaxProbesPerService]
		}
		s.Probes = found
	}
}

// toProbe turns a listening address into a connectable one: wildcard
// addresses are probed on loopback.
func toProbe(l procfs.Listener) Probe {
	if l.Network == "unix" {
		return Probe{Type: "unix", Address: l.Address}
	}
	addr := l.Address
	switch {
	case strings.HasPrefix(addr, "0.0.0.0:"):
		addr = "127.0.0.1:" + strings.TrimPrefix(addr, "0.0.0.0:")
	case strings.HasPrefix(addr, "[::]:"):
		addr = "[::1]:" + strings.TrimPrefix(addr, "[::]:")
	}
	return Probe{Type: "tcp", Address: addr}
}

// probeKey dedupes TCP probes by port so 0.0.0.0:80 and [::]:80 count once.
func probeKey(p Probe) string {
	if p.Type == "tcp" {
		if i := strings.LastIndexByte(p.Address, ':'); i >= 0 {
			return p.Address[i+1:]
		}
	}
	return p.Address
}

// ToProtocol converts services to their wire form, without commands.
func ToProtocol(svcs []Service) []protocol.Service {
	out := make([]protocol.Service, 0, len(svcs))
	for _, s := range svcs {
		out = append(out, protocol.Service{
			ID:        s.ID,
			Name:      s.Name,
			Kind:      s.Kind,
			Version:   s.Version,
			Detector:  s.Detector,
			Unit:      s.Unit,
			Probes:    append([]Probe(nil), s.Probes...),
			CanReload: len(s.ReloadCmd) > 0,
			HasTest:   len(s.TestCmd) > 0,
			Protected: s.Protected,
		})
	}
	return out
}

// ByID indexes services by ID.
func ByID(svcs []Service) map[string]Service {
	out := make(map[string]Service, len(svcs))
	for _, s := range svcs {
		out[s.ID] = s
	}
	return out
}
