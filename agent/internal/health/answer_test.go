package health

import (
	"context"
	"io"
	"net"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/detector"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/procfs"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/runner"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
)

// listen serves a unix socket in dir. reply is called for every connection;
// nil never accepts, like a frozen process whose connections wait in the
// kernel's backlog.
func listen(t *testing.T, dir, name string, reply func(net.Conn)) string {
	t.Helper()
	addr := filepath.Join(dir, name)
	ln, err := net.Listen("unix", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	if reply != nil {
		go func() {
			for {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				go func() { defer c.Close(); reply(c) }()
			}
		}()
	}
	return addr
}

func TestProbesWaitForAnAnswer(t *testing.T) {
	dir := t.TempDir()
	got := make(chan string, 1)
	pong := listen(t, dir, "redis.sock", func(c net.Conn) {
		b := make([]byte, 6)
		io.ReadFull(c, b)
		c.Write([]byte("+PONG\r\n"))
	})
	frozen := listen(t, dir, "frozen.sock", nil)
	hangup := listen(t, dir, "hangup.sock", func(net.Conn) {})
	fpm := listen(t, dir, "php-fpm.sock", func(c net.Conn) {
		b := make([]byte, len(fcgiGetValues))
		io.ReadFull(c, b)
		got <- string(b)
		c.Write([]byte{1, 10, 0, 0, 0, 0, 0, 0})
	})
	greeting := listen(t, dir, "mysqld.sock", func(c net.Conn) { c.Write([]byte{0x4a, 0, 0, 0, 10}) })
	mysqlx := listen(t, dir, "mysqlx.sock", func(c net.Conn) { time.Sleep(time.Second) })

	fx := procfs.Fixture{Root: t.TempDir()}
	if err := fx.AddProc(10, 1, "x", 0, 0, ""); err != nil {
		t.Fatal(err)
	}
	if err := fx.WriteFile("/x.pid", "10"); err != nil {
		t.Fatal(err)
	}
	svc := func(kind, addr string) detector.Service {
		return detector.Service{ID: kind + " " + filepath.Base(addr), Kind: kind, PidFile: "/x.pid", Probes: []detector.Probe{{Type: "unix", Address: addr}}}
	}
	c := &Checker{Root: fx.Root, Runner: runner.NewFake(), ProbeTimeout: 200 * time.Millisecond}
	cases := []struct {
		svc  detector.Service
		want string
	}{
		{svc("redis", pong), protocol.StateRunning},
		{svc("redis", frozen), protocol.StateDegraded},
		{svc("redis", hangup), protocol.StateRunning}, // closing is an answer
		{svc("php-fpm", fpm), protocol.StateRunning},
		{svc("php-fpm", frozen), protocol.StateDegraded},
		{svc("mysql", greeting), protocol.StateRunning},
		{svc("mysql", frozen), protocol.StateDegraded},
		{svc("mysql", mysqlx), protocol.StateRunning}, // the X protocol waits for the client
		{svc("nginx", frozen), protocol.StateRunning}, // HTTP is not asked
	}
	for _, tc := range cases {
		r := c.Check(context.Background(), []detector.Service{tc.svc})[tc.svc.ID]
		if r.State != tc.want {
			t.Errorf("%s: got %s (%s %+v), want %s", tc.svc.ID, r.State, r.Reason, r.Probes, tc.want)
		}
		if tc.want == protocol.StateDegraded && r.Probes[0].Error != errNoAnswer.Error() {
			t.Errorf("%s: error %q", tc.svc.ID, r.Probes[0].Error)
		}
	}
	if q := <-got; q != fcgiGetValues {
		t.Errorf("php-fpm got %q", q)
	}
}

func TestQuestionsOnlyGoToTheProtocolsPort(t *testing.T) {
	tcp := func(a string) detector.Probe { return detector.Probe{Type: "tcp", Address: a} }
	for _, tc := range []struct {
		kind string
		p    detector.Probe
		ask  bool
	}{
		{"redis", tcp("127.0.0.1:6379"), true},
		{"redis", tcp("127.0.0.1:16379"), false}, // cluster bus
		{"mysql", tcp("127.0.0.1:3306"), true},
		{"mysql", tcp("127.0.0.1:33060"), false},
		{"memcached", tcp("[::1]:11211"), true},
		{"php-fpm", tcp("127.0.0.1:9000"), true},
		{"ssh", tcp("127.0.0.1:22"), false},
		{"nginx", tcp("127.0.0.1:443"), true},
		{"openlitespeed", tcp("127.0.0.1:80"), true},
		{"apache", detector.Probe{Type: "unix", Address: "/run/apache.sock"}, false},
		{"docker", detector.Probe{Type: "unix", Address: "/run/docker.sock"}, true},
		{"docker", detector.Probe{Type: "unix", Address: "/var/run/docker/metrics.sock"}, false},
	} {
		if _, ask := question(tc.kind, tc.p); ask != tc.ask {
			t.Errorf("%s %s: ask %v", tc.kind, tc.p.Address, ask)
		}
	}
}

// Web servers are asked a server-level request on TCP, at most once per
// HTTPEvery while they answer, and on every check once they stop.
func TestWebServersAreAskedAtMostOncePerInterval(t *testing.T) {
	serve := func(answer bool) (string, *atomic.Int32) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ln.Close() })
		var asked atomic.Int32
		go func() {
			for {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				go func() {
					defer c.Close()
					b := make([]byte, len(httpOptions))
					if _, err := io.ReadFull(c, b); err != nil {
						return // connect-only check
					}
					if string(b) != httpOptions {
						t.Errorf("asked %q", b)
					}
					asked.Add(1)
					if answer {
						c.Write([]byte("HTTP/1.0 400 Bad Request\r\n\r\n"))
					} else {
						time.Sleep(time.Second)
					}
				}()
			}
		}()
		return ln.Addr().String(), &asked
	}
	fx := procfs.Fixture{Root: t.TempDir()}
	if err := fx.AddProc(10, 1, "x", 0, 0, ""); err != nil {
		t.Fatal(err)
	}
	if err := fx.WriteFile("/x.pid", "10"); err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1000, 0)
	c := &Checker{Root: fx.Root, Runner: runner.NewFake(), ProbeTimeout: 200 * time.Millisecond, Now: func() time.Time { return now }}
	check := func(kind, addr string) string {
		s := detector.Service{ID: kind + addr, Kind: kind, PidFile: "/x.pid", Probes: []detector.Probe{{Type: "tcp", Address: addr}}}
		return c.Check(context.Background(), []detector.Service{s})[s.ID].State
	}

	live, liveAsked := serve(true)
	for i := 0; i < 3; i++ {
		if st := check("nginx", live); st != protocol.StateRunning {
			t.Fatalf("answering nginx is %s", st)
		}
		now = now.Add(10 * time.Second)
	}
	if n := liveAsked.Load(); n != 1 {
		t.Fatalf("asked %d times in 30s, want 1", n)
	}
	now = now.Add(time.Minute)
	check("nginx", live)
	if n := liveAsked.Load(); n != 2 {
		t.Fatalf("asked %d times after a minute, want 2", n)
	}

	stuck, stuckAsked := serve(false)
	for _, kind := range []string{"apache", "openlitespeed"} {
		for i := 0; i < 2; i++ {
			if st := check(kind, stuck); st != protocol.StateDegraded {
				t.Fatalf("silent %s is %s", kind, st)
			}
			now = now.Add(10 * time.Second)
		}
	}
	if n := stuckAsked.Load(); n != 4 {
		t.Fatalf("silent server asked %d times, want every check (4)", n)
	}
}
