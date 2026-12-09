package health

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/detector"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/procfs"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/runner"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
)

const show = `Id=nginx.service
LoadState=loaded
ActiveState=active
SubState=running
MainPID=100
NRestarts=4

Id=mysql.service
LoadState=loaded
ActiveState=failed
SubState=failed
MainPID=0

Id=redis-server.service
LoadState=loaded
ActiveState=activating
SubState=auto-restart
MainPID=0

Id=pg.service
LoadState=loaded
ActiveState=activating
SubState=start
MainPID=0

Id=gone.service
LoadState=not-found
ActiveState=inactive
SubState=dead
MainPID=0
`

type pipeConn struct{ net.Conn }

func (pipeConn) Close() error { return nil }

func TestCheck(t *testing.T) {
	fx := procfs.Fixture{Root: t.TempDir()}
	for _, err := range []error{
		fx.AddProc(100, 1, "nginx", 0, 0, "/usr/sbin/nginx"),
		fx.AddProc(200, 1, "php-fpm", 0, 0, "/www/server/php/82/sbin/php-fpm"),
		fx.AddProc(300, 1, "nginx", 0, 0, "/www/server/nginx/sbin/nginx"),
		fx.WriteFile("/run/php82.pid", "200\n"),
		fx.WriteFile("/run/stale.pid", "999\n"),
		fx.WriteFile("/run/nginx-wrong.pid", "999\n"),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	f := runner.NewFake()
	f.Handler = func(argv []string) (runner.Result, bool) {
		if len(argv) > 1 && argv[0] == "systemctl" && argv[1] == "show" {
			return runner.Result{Output: show}, true
		}
		return runner.Result{}, false
	}
	f.Set(runner.Result{ExitCode: 0}, "/etc/init.d/redis", "status")
	f.Set(runner.Result{ExitCode: 3}, "/etc/init.d/memcached", "status")
	f.Set(runner.Result{ExitCode: 4}, "/etc/init.d/weird", "status")

	var mu sync.Mutex
	dialed := map[string]int{}
	c := &Checker{
		Root:   fx.Root,
		Runner: f,
		Dial: func(_ context.Context, network, addr string) (net.Conn, error) {
			mu.Lock()
			dialed[network+" "+addr]++
			mu.Unlock()
			if addr == "127.0.0.1:81" {
				return nil, errors.New("connection refused")
			}
			if addr == "/root-only.sock" {
				return nil, &net.OpError{Op: "dial", Net: "unix", Err: os.NewSyscallError("connect", syscall.EACCES)}
			}
			return pipeConn{}, nil
		},
		Parallel: 1,
	}
	svcs := []detector.Service{
		{ID: "u:nginx", Unit: "nginx.service", Probes: []detector.Probe{{Type: "tcp", Address: "127.0.0.1:80"}}},
		{ID: "u:nginx-deg", Unit: "nginx.service", Probes: []detector.Probe{{Type: "tcp", Address: "127.0.0.1:80"}, {Type: "tcp", Address: "127.0.0.1:81"}}},
		{ID: "u:nginx-eacces", Unit: "nginx.service", Probes: []detector.Probe{{Type: "unix", Address: "/root-only.sock"}}},
		{ID: "u:mysql", Unit: "mysql.service", Probes: []detector.Probe{{Type: "unix", Address: "/never/dialed.sock"}}},
		{ID: "u:redis", Unit: "redis-server.service"},
		{ID: "u:pg", Unit: "pg.service"},
		{ID: "u:gone", Unit: "gone.service"},
		{ID: "p:php82", PidFile: "/run/php82.pid", MainBinary: "/www/server/php/82/sbin/php-fpm"},
		{ID: "p:stale", PidFile: "/run/stale.pid", MainBinary: "/www/server/php/74/sbin/php-fpm"},
		{ID: "p:nginx", PidFile: "/run/nginx-wrong.pid", MainBinary: "/www/server/nginx/sbin/nginx"},
		{ID: "p:missing", PidFile: "/run/none.pid"},
		{ID: "b:nginx", MainBinary: "/www/server/nginx/sbin/nginx"},
		{ID: "b:pgsql", MainBinary: "/www/server/pgsql/bin/postgres"},
		{ID: "s:redis", StatusCmd: []string{"/etc/init.d/redis", "status"}},
		{ID: "s:memcached", StatusCmd: []string{"/etc/init.d/memcached", "status"}},
		{ID: "s:weird", StatusCmd: []string{"/etc/init.d/weird", "status"}},
		{ID: "none"},
	}
	got := c.Check(context.Background(), svcs)
	want := map[string]struct {
		state string
		pid   int
	}{
		"u:nginx":        {protocol.StateRunning, 100},
		"u:nginx-deg":    {protocol.StateDegraded, 100},
		"u:nginx-eacces": {protocol.StateRunning, 100},
		"u:mysql":        {protocol.StateStopped, 0},
		"u:redis":        {protocol.StateStopped, 0},
		"u:pg":           {protocol.StateUnknown, 0},
		"u:gone":         {protocol.StateUnknown, 0},
		"p:php82":        {protocol.StateRunning, 200},
		"p:stale":        {protocol.StateStopped, 0},
		"p:nginx":        {protocol.StateRunning, 300},
		"p:missing":      {protocol.StateStopped, 0},
		"b:nginx":        {protocol.StateRunning, 300},
		"b:pgsql":        {protocol.StateStopped, 0},
		"s:redis":        {protocol.StateRunning, 0},
		"s:memcached":    {protocol.StateStopped, 0},
		"s:weird":        {protocol.StateUnknown, 0},
		"none":           {protocol.StateUnknown, 0},
	}
	for id, w := range want {
		r := got[id]
		if r.State != w.state || r.PID != w.pid {
			t.Errorf("%s: got %s pid %d (%s), want %s pid %d", id, r.State, r.PID, r.Reason, w.state, w.pid)
		}
	}
	restarts := map[int]int{}
	for _, r := range got {
		restarts[r.Restarts]++
	}
	if restarts[4] == 0 || restarts[-1] == 0 {
		t.Errorf("NRestarts not read, or unknown not -1: %v", restarts)
	}
	if dialed["unix /never/dialed.sock"] != 0 {
		t.Error("a stopped service must not be probed")
	}
	if r := got["u:nginx-deg"]; len(r.Probes) != 2 || r.Probes[1].OK || r.Probes[1].Error == "" {
		t.Errorf("probe results %+v", r.Probes)
	}
	if n := f.Count("systemctl", "show", "--no-pager", "-p", "Id", "-p", "LoadState", "-p", "ActiveState", "-p", "SubState", "-p", "MainPID", "-p", "NRestarts", "--",
		"nginx.service", "nginx.service", "nginx.service", "mysql.service", "redis-server.service", "pg.service", "gone.service"); n != 1 {
		t.Errorf("expected one batched systemctl show, calls: %v", f.Calls())
	}
	for _, call := range f.Calls() {
		if !runner.IsReadOnly(call) {
			t.Fatalf("health check ran a mutating command %v", call)
		}
	}
}

// systemd keeps a unit generated from a SysV init script (HestiaCP's panel,
// many CentOS 7 services) "active (exited)" after its daemons die: only the
// processes left in the unit's cgroup tell whether anything still runs.
func TestInitScriptUnitWithNoProcessLeftIsStopped(t *testing.T) {
	fx := procfs.Fixture{Root: t.TempDir()}
	for _, err := range []error{
		fx.AddProc(100, 1, "hestia-nginx", 0, 0, "/usr/local/hestia/nginx/sbin/hestia-nginx"),
		fx.WriteFile("/proc/100/cgroup", "0::/system.slice/hestia.service\n"),
		fx.AddProc(200, 1, "sshd", 0, 0, "/usr/sbin/sshd"),
		fx.WriteFile("/proc/200/cgroup", "0::/system.slice/ssh.service\n"),
		fx.AddProc(300, 1, "bt", 0, 0, "/usr/bin/python3"),
		fx.WriteFile("/proc/300/cgroup", "11:pids:/system.slice/bt.service\n1:name=systemd:/system.slice/bt.service\n"),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	exited := func(units ...string) string {
		var b strings.Builder
		for _, u := range units {
			fmt.Fprintf(&b, "Id=%s\nLoadState=loaded\nActiveState=active\nSubState=exited\nMainPID=0\n\n", u)
		}
		return b.String()
	}
	f := runner.NewFake()
	f.Handler = func(argv []string) (runner.Result, bool) {
		if len(argv) > 1 && argv[0] == "systemctl" && argv[1] == "show" {
			return runner.Result{Output: exited("hestia.service", "dead.service", "oneshot.service", "bt.service")}, true
		}
		return runner.Result{}, false
	}
	c := &Checker{Root: fx.Root, Runner: f, Parallel: 1}
	got := c.Check(context.Background(), []detector.Service{
		{ID: "hestia", Unit: "hestia.service", InitScript: "/etc/init.d/hestia"},
		{ID: "dead", Unit: "dead.service", InitScript: "/etc/init.d/dead"},
		{ID: "oneshot", Unit: "oneshot.service"},
		{ID: "bt", Unit: "bt.service", InitScript: "/etc/rc.d/init.d/bt"},
	})
	for id, want := range map[string]string{"hestia": protocol.StateRunning, "dead": protocol.StateStopped,
		"oneshot": protocol.StateRunning, "bt": protocol.StateRunning} {
		if r := got[id]; r.State != want {
			t.Errorf("%s: got %s (%s), want %s", id, r.State, r.Reason, want)
		}
	}
	if r := got["dead"]; r.Reason == "" {
		t.Error("a stopped init-script unit needs a reason")
	}
}

func TestRealDial(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	fx := procfs.Fixture{Root: t.TempDir()}
	if err := fx.AddProc(10, 1, "x", 0, 0, ""); err != nil {
		t.Fatal(err)
	}
	if err := fx.WriteFile("/x.pid", "10"); err != nil {
		t.Fatal(err)
	}
	c := &Checker{Root: fx.Root, Runner: runner.NewFake()}
	svc := detector.Service{ID: "x", PidFile: "/x.pid", Probes: []detector.Probe{{Type: "tcp", Address: ln.Addr().String()}}}
	if r := c.Check(context.Background(), []detector.Service{svc})["x"]; r.State != protocol.StateRunning {
		t.Fatalf("got %+v", r)
	}
	svc.Probes = append(svc.Probes, detector.Probe{Type: "unix", Address: fx.Root + "/missing.sock"})
	if r := c.Check(context.Background(), []detector.Service{svc})["x"]; r.State != protocol.StateDegraded {
		t.Fatalf("got %+v", r)
	}
}
