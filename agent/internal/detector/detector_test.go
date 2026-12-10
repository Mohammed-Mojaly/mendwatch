package detector

import (
	"slices"
	"testing"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/procfs"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/runner"
)

type stub struct {
	name  string
	match bool
	svcs  []Service
}

func (s stub) Name() string                    { return s.name }
func (s stub) Detect(Env) bool                 { return s.match }
func (s stub) Services(Env) ([]Service, error) { return s.svcs, nil }
func (s stub) Sites(Env) ([]Site, error)       { return nil, nil }
func (s stub) Jobs(Env) ([]Job, error)         { return nil, nil }

func idsOf(v []Service) (out []string) {
	for _, s := range v {
		out = append(out, s.ID)
	}
	return out
}

const tcp4 = `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 00000000:0050 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 1001 1 0000000000000000 100 0 0 10 0
   1: 00000000:01BB 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 1002 1 0000000000000000 100 0 0 10 0
   2: 0100007F:18EB 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 1003 1 0000000000000000 100 0 0 10 0
`
const tcp6 = `  sl  local_address                         remote_address                        st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 00000000000000000000000000000000:0050 00000000000000000000000000000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 1004 1 0000000000000000 100 0 0 10 0
`
const unixSockets = `Num       RefCount Protocol Flags    Type St Inode Path
0000000000000000: 00000002 00000000 00010000 0001 01 2001 /tmp/php-cgi-82.sock
`

func TestDiscover(t *testing.T) {
	fx := procfs.Fixture{Root: t.TempDir()}
	for _, err := range []error{
		fx.WriteFile("/proc/net/tcp", tcp4),
		fx.WriteFile("/proc/net/tcp6", tcp6),
		fx.WriteFile("/proc/net/unix", unixSockets),
		fx.AddProc(1, 0, "systemd", 0, 0, ""),
		fx.AddProc(100, 1, "nginx", 0, 0, "", 1001),
		fx.AddProc(101, 100, "nginx", 0, 0, "", 1001, 1002, 1004),
		fx.AddProc(200, 1, "php-fpm", 0, 0, "", 2001),
		fx.AddProc(300, 1, "redis-server", 0, 0, "", 1003),
		fx.WriteFile("/www/server/nginx/logs/nginx.pid", "100\n"),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	panel := stub{name: "aapanel", match: true, svcs: []Service{
		{ID: "aapanel:nginx", Kind: "nginx", Detector: "aapanel", InitScript: "/etc/init.d/nginx", MainBinary: "/www/server/nginx/sbin/nginx", PidFile: "/www/server/nginx/logs/nginx.pid"},
		{ID: "aapanel:php-fpm-82", Kind: "php-fpm", Detector: "aapanel", MainPID: 200},
	}}
	generic := stub{name: GenericName, match: true, svcs: []Service{
		{ID: "generic:nginx", Kind: "nginx", Detector: "generic", MainBinary: "/etc/init.d/nginx"},
		{ID: "generic:redis-server", Kind: "redis", Detector: "generic", MainPID: 300, Probes: []Probe{{Type: "unix", Address: "/old.sock"}}},
		{ID: "generic:cron", Kind: "cron", Detector: "generic", MainPID: 999, Probes: []Probe{{Type: "unix", Address: "/kept.sock"}}},
	}}
	other := stub{name: "cyberpanel"}

	env := Env{Root: fx.Root, Runner: runner.NewFake()}
	res := Discover(env, []Detector{panel, generic, other})
	if !slices.Equal(res.Detectors, []string{"aapanel", "generic"}) {
		t.Fatalf("detectors %v", res.Detectors)
	}
	want := []string{"aapanel:nginx", "aapanel:php-fpm-82", "generic:cron", "generic:redis-server"}
	if got := idsOf(res.Services); !slices.Equal(got, want) {
		t.Fatalf("services %v want %v", got, want)
	}
	by := ByID(res.Services)
	wantNginx := []Probe{{Type: "tcp", Address: "127.0.0.1:443"}, {Type: "tcp", Address: "127.0.0.1:80"}}
	if !slices.Equal(by["aapanel:nginx"].Probes, wantNginx) {
		t.Fatalf("nginx probes %v", by["aapanel:nginx"].Probes)
	}
	if p := by["aapanel:php-fpm-82"].Probes; len(p) != 1 || p[0] != (Probe{Type: "unix", Address: "/tmp/php-cgi-82.sock"}) {
		t.Fatalf("php probes %v", p)
	}
	if p := by["generic:redis-server"].Probes; len(p) != 1 || p[0].Address != "127.0.0.1:6379" {
		t.Fatalf("redis probes %v", p)
	}
	if p := by["generic:cron"].Probes; len(p) != 1 || p[0].Address != "/kept.sock" {
		t.Fatalf("fallback probes must be kept when the process is gone: %v", p)
	}

	wire := ToProtocol(res.Services)
	if len(wire) != 4 || wire[0].ID != "aapanel:nginx" {
		t.Fatalf("wire %v", wire)
	}
}

func TestDiscoverProbesSkipsChildrenInAnotherCgroup(t *testing.T) {
	fx := procfs.Fixture{Root: t.TempDir()}
	for _, err := range []error{
		fx.WriteFile("/proc/net/tcp", tcp4),
		fx.AddProc(1, 0, "systemd", 0, 0, ""),
		fx.AddProc(100, 1, "sshd", 0, 0, "", 1001),
		fx.WriteFile("/proc/100/cgroup", "0::/system.slice/ssh.service\n"),
		fx.AddProc(101, 100, "sshd-session", 0, 0, "", 1003),
		fx.WriteFile("/proc/101/cgroup", "0::/user.slice/user-0.slice/session-11.scope\n"),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	svcs := []Service{{ID: "generic:ssh", Kind: "ssh", MainPID: 100}}
	DiscoverProbes(Env{Root: fx.Root, Runner: runner.NewFake()}, svcs)
	if p := svcs[0].Probes; len(p) != 1 || p[0].Address != "127.0.0.1:80" {
		t.Fatalf("ssh probes %v", p)
	}
}

// Published container ports are held by docker-proxy, a child of dockerd in
// docker.service's cgroup; they come and go with containers and say nothing
// about the daemon.
func TestDiscoverProbesSkipsDockerProxy(t *testing.T) {
	fx := procfs.Fixture{Root: t.TempDir()}
	for _, err := range []error{
		fx.WriteFile("/proc/net/tcp", tcp4),
		fx.WriteFile("/proc/net/unix", "Num       RefCount Protocol Flags    Type St Inode Path\n0000000000000000: 00000002 00000000 00010000 0001 01 2002 /run/docker.sock\n"),
		fx.AddProc(1, 0, "systemd", 0, 0, ""),
		fx.AddProc(100, 1, "dockerd", 0, 0, "", 2002),
		fx.WriteFile("/proc/100/cgroup", "0::/system.slice/docker.service\n"),
		fx.AddProc(101, 100, "docker-proxy", 0, 0, "", 1001),
		fx.WriteFile("/proc/101/cgroup", "0::/system.slice/docker.service\n"),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	svcs := []Service{{ID: "generic:docker", Kind: "docker", MainPID: 100}}
	DiscoverProbes(Env{Root: fx.Root, Runner: runner.NewFake()}, svcs)
	if p := svcs[0].Probes; len(p) != 1 || p[0] != (Probe{Type: "unix", Address: "/run/docker.sock"}) {
		t.Fatalf("docker probes %v", p)
	}
}

var _ PanelData = stub{}
