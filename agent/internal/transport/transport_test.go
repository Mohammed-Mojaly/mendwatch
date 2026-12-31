package transport

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/config"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/ids"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/policy"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/rules"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// fakeHub is a minimal hub: it accepts agents and exposes their messages.
type fakeHub struct {
	t     *testing.T
	srv   *httptest.Server
	msgs  chan protocol.Envelope
	conns chan *websocket.Conn
	auth  string
}

func newFakeHub(t *testing.T) *fakeHub {
	h := &fakeHub{t: t, msgs: make(chan protocol.Envelope, 100), conns: make(chan *websocket.Conn, 10), auth: "Bearer agent1.s3cret"}
	mux := http.NewServeMux()
	mux.HandleFunc(protocol.ConnectPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != h.auth {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		conn.SetReadLimit(protocol.MaxMessageBytes) // as the real hub does
		h.conns <- conn
		for {
			_, data, err := conn.Read(r.Context())
			if err != nil {
				return
			}
			env, err := protocol.Decode(data)
			if err != nil {
				t.Errorf("agent sent an invalid envelope: %v", err)
				return
			}
			h.msgs <- env
		}
	})
	mux.HandleFunc(protocol.EnrollPath, func(w http.ResponseWriter, r *http.Request) {
		var req protocol.EnrollRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Token != "tok" {
			http.Error(w, "bad token", http.StatusForbidden)
			return
		}
		json.NewEncoder(w).Encode(protocol.EnrollResponse{AgentID: "agent1", Secret: "s3cret", ServerID: 7})
	})
	h.srv = httptest.NewServer(mux)
	t.Cleanup(h.srv.Close)
	return h
}

func (h *fakeHub) next(typ string) protocol.Envelope {
	h.t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case env := <-h.msgs:
			if typ == "" || env.Type == typ {
				return env
			}
		case <-timeout:
			h.t.Fatalf("timed out waiting for %s", typ)
		}
	}
}

func (h *fakeHub) conn() *websocket.Conn {
	h.t.Helper()
	select {
	case c := <-h.conns:
		return c
	case <-time.After(5 * time.Second):
		h.t.Fatal("agent did not connect")
		return nil
	}
}

func (h *fakeHub) send(c *websocket.Conn, typ string, payload any) {
	h.t.Helper()
	env, err := protocol.NewEnvelope(typ, ids.New(), time.Now(), payload)
	if err != nil {
		h.t.Fatal(err)
	}
	data, _ := json.Marshal(env)
	if err := c.Write(context.Background(), websocket.MessageText, data); err != nil {
		h.t.Fatal(err)
	}
}

type recorder struct {
	mu       sync.Mutex
	policies []protocol.Policy
	commands []string
	hellos   int
}

func (r *recorder) Hello() protocol.Hello {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.hellos++
	return protocol.Hello{AgentVersion: "test", Hostname: "web1", Detectors: []string{"generic"},
		Services: []protocol.Service{{ID: "generic:nginx", Kind: "nginx", Detector: "generic"}}, PolicyVersion: 3}
}

func (r *recorder) ApplyPolicy(p protocol.Policy) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.policies = append(r.policies, p)
}

func (r *recorder) Command(id string, c protocol.Command) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.commands = append(r.commands, id+" "+c.Action+" "+c.ServiceID)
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

type agentFixture struct {
	hub    *fakeHub
	client *Client
	queue  *Queue
	rec    *recorder
	store  policy.Store
	cancel context.CancelFunc
	done   chan struct{}
}

func startAgent(t *testing.T, hub *fakeHub, before func(*agentFixture)) *agentFixture {
	t.Helper()
	dir := t.TempDir()
	q, err := OpenQueue(dir+"/events", 100, quiet)
	if err != nil {
		t.Fatal(err)
	}
	a := &agentFixture{hub: hub, queue: q, rec: &recorder{}, store: policy.NewStore(dir), done: make(chan struct{})}
	a.client = &Client{
		Config:          config.Config{HubURL: hub.srv.URL, AgentID: "agent1", Secret: "s3cret", Insecure: true},
		Queue:           q,
		Handler:         a.rec,
		Policies:        a.store,
		Log:             quiet,
		MinBackoff:      10 * time.Millisecond,
		MaxBackoff:      50 * time.Millisecond,
		MetricsInterval: 20 * time.Millisecond,
		PingInterval:    50 * time.Millisecond,
	}
	if before != nil {
		before(a)
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	go func() {
		defer close(a.done)
		if err := a.client.Run(ctx); err != nil {
			t.Errorf("run: %v", err)
		}
	}()
	t.Cleanup(func() {
		cancel()
		<-a.done
	})
	return a
}

func event(kind string) protocol.Event {
	return protocol.Event{Kind: kind, ServiceID: "generic:nginx", At: time.Now().UTC()}
}

func TestHelloEventsAck(t *testing.T) {
	hub := newFakeHub(t)
	var queued []string
	a := startAgent(t, hub, func(a *agentFixture) {
		for _, k := range []string{protocol.EventRuleFired, protocol.EventHealAttempt} {
			id := ids.New()
			queued = append(queued, id)
			if err := a.queue.Push(id, event(k)); err != nil {
				t.Fatal(err)
			}
		}
	})
	conn := hub.conn()

	hello := hub.next("")
	if hello.Type != protocol.TypeHello {
		t.Fatalf("first message is %s, want hello", hello.Type)
	}
	var h protocol.Hello
	if err := protocol.Unpack(hello, &h); err != nil || h.PolicyVersion != 3 || len(h.Services) != 1 {
		t.Fatalf("hello %+v %v", h, err)
	}

	e1, e2 := hub.next(protocol.TypeEvent), hub.next(protocol.TypeEvent)
	if e1.ID != queued[0] || e2.ID != queued[1] {
		t.Fatalf("events out of order: %s %s, want %v", e1.ID, e2.ID, queued)
	}
	var ev protocol.Event
	if err := protocol.Unpack(e1, &ev); err != nil || ev.Kind != protocol.EventRuleFired {
		t.Fatalf("event %+v %v", ev, err)
	}

	hub.send(conn, protocol.TypeAck, protocol.Ack{IDs: []string{queued[0]}})
	waitFor(t, "ack to delete the event", func() bool { return a.queue.Len() == 1 })
	entries, _ := os.ReadDir(a.queue.dir)
	if len(entries) != 1 || !strings.Contains(entries[0].Name(), queued[1]) {
		t.Fatalf("files after ack: %v", entries)
	}

	// Live events are sent as they are queued.
	id := ids.New()
	a.queue.Emit(id, event(protocol.EventHealSucceeded))
	if got := hub.next(protocol.TypeEvent); got.ID != id {
		t.Fatalf("live event %s want %s", got.ID, id)
	}

	a.client.PublishMetrics(protocol.ServerSample{TS: time.Now(), CPUPercent: 12})
	m := hub.next(protocol.TypeMetrics)
	var metrics protocol.Metrics
	if err := protocol.Unpack(m, &metrics); err != nil || metrics.Samples[0].CPUPercent != 12 {
		t.Fatalf("metrics %+v %v", metrics, err)
	}

	a.client.PublishState(protocol.ServiceState{ServiceID: "generic:nginx", From: "running", To: "stopped", At: time.Now()})
	var st protocol.ServiceState
	if err := protocol.Unpack(hub.next(protocol.TypeServiceState), &st); err != nil || st.To != "stopped" {
		t.Fatalf("state %+v %v", st, err)
	}

	a.client.PublishInventory([]protocol.Service{{ID: "generic:redis", Kind: "redis", Detector: "generic"}})
	var inv protocol.Inventory
	if err := protocol.Unpack(hub.next(protocol.TypeInventory), &inv); err != nil || inv.Services[0].ID != "generic:redis" {
		t.Fatalf("inventory %+v %v", inv, err)
	}
}

func TestReconnectResendsUnackedEvents(t *testing.T) {
	hub := newFakeHub(t)
	id := ids.New()
	a := startAgent(t, hub, func(a *agentFixture) {
		a.queue.Emit(id, event(protocol.EventHealFailed))
	})
	conn := hub.conn()
	hub.next(protocol.TypeHello)
	if got := hub.next(protocol.TypeEvent); got.ID != id {
		t.Fatal("first event")
	}
	// Metrics published while the hub is unreachable are buffered.
	conn.CloseNow()
	a.client.PublishMetrics(protocol.ServerSample{TS: time.Now(), CPUPercent: 42})

	conn = hub.conn()
	hub.next(protocol.TypeHello)
	if got := hub.next(protocol.TypeEvent); got.ID != id {
		t.Fatal("unacknowledged event was not resent after reconnect")
	}
	hub.send(conn, protocol.TypeAck, protocol.Ack{IDs: []string{id}})
	waitFor(t, "ack", func() bool { return a.queue.Len() == 0 })
	var m protocol.Metrics
	for {
		if err := protocol.Unpack(hub.next(protocol.TypeMetrics), &m); err != nil {
			t.Fatal(err)
		}
		if m.Samples[0].CPUPercent == 42 {
			break
		}
	}
	a.rec.mu.Lock()
	defer a.rec.mu.Unlock()
	if a.rec.hellos != 2 {
		t.Fatalf("hellos %d", a.rec.hellos)
	}
}

func TestPolicyAndCommands(t *testing.T) {
	hub := newFakeHub(t)
	a := startAgent(t, hub, nil)
	conn := hub.conn()
	hub.next(protocol.TypeHello)

	// An invalid policy is ignored and not persisted.
	hub.send(conn, protocol.TypePolicy, protocol.Policy{Version: 9, CustomUnits: make([]string, protocol.MaxCustomUnits+1)})
	// A rule this agent does not understand (from a newer hub) is dropped;
	// the rest of the policy applies.
	newer := rules.Defaults()[0]
	newer.Name, newer.Target = "from a newer hub", rules.Target{Type: "galaxy"}
	p := protocol.Policy{Version: 10, Rules: []rules.Rule{rules.Defaults()[0], newer}, MaintenanceServices: []string{"generic:nginx"}}
	hub.send(conn, protocol.TypePolicy, p)
	waitFor(t, "policy", func() bool {
		a.rec.mu.Lock()
		defer a.rec.mu.Unlock()
		return len(a.rec.policies) == 1
	})
	saved, err := a.store.Load()
	if err != nil || saved.Version != 10 || saved.MaintenanceServices[0] != "generic:nginx" ||
		len(saved.Rules) != 1 || saved.Rules[0].ID != rules.Defaults()[0].ID {
		t.Fatalf("persisted %+v %v", saved, err)
	}
	info, _ := os.Stat(a.store.Path)
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("policy mode %v", info.Mode())
	}

	hub.send(conn, protocol.TypeCommand, protocol.Command{Action: "rm -rf /"})
	hub.send(conn, protocol.TypeCommand, protocol.Command{Action: protocol.CommandRestart, ServiceID: "generic:nginx"})
	waitFor(t, "command", func() bool {
		a.rec.mu.Lock()
		defer a.rec.mu.Unlock()
		return len(a.rec.commands) == 1
	})
	if c := a.rec.commands[0]; !strings.HasSuffix(c, " restart generic:nginx") {
		t.Fatalf("command %q", c)
	}

	// Oversized frames close the connection instead of being buffered.
	big := strings.Repeat("x", protocol.MaxMessageBytes+10)
	_ = conn.Write(context.Background(), websocket.MessageText, []byte(big))
	hub.conn() // the agent reconnects
}

func TestBadCredentialsRetry(t *testing.T) {
	hub := newFakeHub(t)
	hub.auth = "Bearer someone.else"
	a := startAgent(t, hub, nil)
	time.Sleep(100 * time.Millisecond)
	a.rec.mu.Lock()
	defer a.rec.mu.Unlock()
	if a.rec.hellos != 0 {
		t.Fatal("connected with bad credentials")
	}
}

func TestRunRefusesPlainHTTP(t *testing.T) {
	c := &Client{Config: config.Config{HubURL: "http://hub", AgentID: "a", Secret: "s"}, Log: quiet}
	if err := c.Run(context.Background()); err == nil {
		t.Fatal("plain http accepted without insecure")
	}
}

func TestEnroll(t *testing.T) {
	hub := newFakeHub(t)
	req := protocol.EnrollRequest{Token: "tok", Hostname: "web1", MachineID: "m1", AgentVersion: "test"}
	if _, err := Enroll(context.Background(), nil, hub.srv.URL, false, req); err == nil {
		t.Fatal("http:// enroll without insecure must fail")
	}
	resp, err := Enroll(context.Background(), nil, hub.srv.URL+"/", true, req)
	if err != nil || resp.AgentID != "agent1" || resp.Secret != "s3cret" {
		t.Fatalf("%+v %v", resp, err)
	}
	req.Token = "wrong"
	if _, err := Enroll(context.Background(), nil, hub.srv.URL, true, req); err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("bad token: %v", err)
	}
}

func TestConnectURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://hub.example.com":       "wss://hub.example.com/agent/v1/connect",
		"https://hub.example.com/base/": "wss://hub.example.com/base/agent/v1/connect",
		"http://127.0.0.1:8080":         "ws://127.0.0.1:8080/agent/v1/connect",
	} {
		if got, err := ConnectURL(in); err != nil || got != want {
			t.Errorf("%s → %s %v", in, got, err)
		}
	}
}

func TestBackoff(t *testing.T) {
	for attempt := range 20 {
		d := backoff(time.Second, 60*time.Second, attempt)
		ceiling := min(time.Second<<attempt, 60*time.Second)
		if d < ceiling/2 || d > ceiling {
			t.Fatalf("attempt %d: %v outside [%v, %v]", attempt, d, ceiling/2, ceiling)
		}
	}
}

func TestQueue(t *testing.T) {
	dir := t.TempDir()
	q, err := OpenQueue(dir, 3, quiet)
	if err != nil {
		t.Fatal(err)
	}
	var all []string
	for range 5 {
		id := ids.New()
		all = append(all, id)
		q.Emit(id, event(protocol.EventCheckError))
	}
	if err := q.Push("../../evil", event(protocol.EventCheckError)); err == nil {
		t.Fatal("unsafe id accepted")
	}
	pending := q.Pending()
	if len(pending) != 3 || pending[0].ID != all[2] || pending[2].ID != all[4] {
		t.Fatalf("cap must drop the oldest: %v", pending)
	}

	// Reopen: order and sequence survive a restart.
	q2, err := OpenQueue(dir, 3, quiet)
	if err != nil {
		t.Fatal(err)
	}
	id := ids.New()
	q2.Emit(id, event(protocol.EventCheckError))
	pending = q2.Pending()
	if len(pending) != 3 || pending[0].ID != all[3] || pending[2].ID != id {
		t.Fatalf("after reopen: %v", pending)
	}
	q2.Ack([]string{all[3], "unknown"})
	if q2.Len() != 2 {
		t.Fatalf("len %d", q2.Len())
	}
	env, err := protocol.Decode(q2.Pending()[0].Data)
	if err != nil || env.Type != protocol.TypeEvent || env.ID != all[4] {
		t.Fatalf("stored envelope %+v %v", env, err)
	}
}
