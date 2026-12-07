package health

import (
	"context"
	"io"
	"net"
	"path/filepath"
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
	} {
		if _, ask := question(tc.kind, tc.p); ask != tc.ask {
			t.Errorf("%s %s: ask %v", tc.kind, tc.p.Address, ask)
		}
	}
}
