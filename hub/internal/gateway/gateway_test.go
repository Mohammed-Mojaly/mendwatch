package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/rules"
)

type fakeBackend struct {
	mu        sync.Mutex
	events    map[string]protocol.Event
	metrics   int
	connected int
	gone      chan int64
	policy    protocol.Policy
}

func newFake() *fakeBackend {
	return &fakeBackend{events: map[string]protocol.Event{}, gone: make(chan int64, 4),
		policy: protocol.Policy{Version: 7, Rules: rules.Defaults()}}
}

func (f *fakeBackend) Enroll(_ context.Context, req protocol.EnrollRequest, _ string) (protocol.EnrollResponse, error) {
	if req.Token != "good" {
		return protocol.EnrollResponse{}, ErrUnauthorized
	}
	return protocol.EnrollResponse{AgentID: "a1", Secret: "s1", ServerID: 9}, nil
}
func (f *fakeBackend) Authenticate(_ context.Context, id, secret string) (int64, error) {
	if id == "a1" && secret == "s1" {
		return 9, nil
	}
	return 0, ErrUnauthorized
}
func (f *fakeBackend) Connected(context.Context, int64, int, protocol.Hello) error {
	f.mu.Lock()
	f.connected++
	f.mu.Unlock()
	return nil
}
func (f *fakeBackend) Disconnected(_ context.Context, id int64) error { f.gone <- id; return nil }
func (f *fakeBackend) Seen(context.Context, int64) error              { return nil }
func (f *fakeBackend) Metrics(context.Context, int64, protocol.Metrics) error {
	f.mu.Lock()
	f.metrics++
	f.mu.Unlock()
	return nil
}
func (f *fakeBackend) ServiceState(context.Context, int64, protocol.ServiceState) error { return nil }
func (f *fakeBackend) Event(_ context.Context, _ int64, id string, ev protocol.Event) error {
	f.mu.Lock()
	f.events[id] = ev
	f.mu.Unlock()
	return nil
}
func (f *fakeBackend) Components(context.Context, int64, protocol.Components) error { return nil }
func (f *fakeBackend) Inventory(context.Context, int64, protocol.Inventory) error   { return nil }
func (f *fakeBackend) Policy(context.Context, int64) (protocol.Policy, error)       { return f.policy, nil }

func server(t *testing.T, b Backend) (*Gateway, *httptest.Server) {
	g := New(b, Options{PingInterval: time.Second, EnrollPerMinute: 3, AuthFailures: 3})
	mux := http.NewServeMux()
	mux.HandleFunc(protocol.EnrollPath, g.Enroll)
	mux.HandleFunc(protocol.ConnectPath, g.Connect)
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return g, ts
}

func send(t *testing.T, ctx context.Context, c *websocket.Conn, typ, id string, payload any) {
	env, err := protocol.NewEnvelope(typ, id, time.Now(), payload)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(env)
	if err := c.Write(ctx, websocket.MessageText, b); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, ctx context.Context, c *websocket.Conn) protocol.Envelope {
	_, frame, err := c.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	env, err := protocol.Decode(frame)
	if err != nil {
		t.Fatal(err)
	}
	return env
}

func dial(ctx context.Context, ts *httptest.Server, auth string) (*websocket.Conn, *http.Response, error) {
	url := "ws" + strings.TrimPrefix(ts.URL, "http") + protocol.ConnectPath
	return websocket.Dial(ctx, url, &websocket.DialOptions{HTTPHeader: http.Header{"Authorization": {auth}}})
}

func TestEnrollAndRateLimit(t *testing.T) {
	_, ts := server(t, newFake())
	post := func(token string) int {
		body, _ := json.Marshal(protocol.EnrollRequest{Token: token, Hostname: "web-1"})
		resp, err := http.Post(ts.URL+protocol.EnrollPath, "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := post("good"); code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", code)
	}
	if code := post("bad"); code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", code)
	}
	post("bad")
	if code := post("good"); code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after the limit, got %d", code)
	}
}

func TestConnectFlow(t *testing.T) {
	b := newFake()
	g, ts := server(t, b)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if _, resp, err := dial(ctx, ts, "Bearer a1.wrong"); err == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for a wrong secret, got %v", err)
	}

	c, _, err := dial(ctx, ts, "Bearer a1.s1")
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()

	send(t, ctx, c, protocol.TypeHello, "h1", protocol.Hello{AgentVersion: "1.0", PolicyVersion: 3})
	if env := read(t, ctx, c); env.Type != protocol.TypePolicy {
		t.Fatalf("stale policy should be pushed after hello, got %s", env.Type)
	}

	send(t, ctx, c, protocol.TypeEvent, "ev-1", protocol.Event{Kind: protocol.EventRuleFired, At: time.Now()})
	env := read(t, ctx, c)
	var ack protocol.Ack
	if env.Type != protocol.TypeAck || protocol.Unpack(env, &ack) != nil || ack.IDs[0] != "ev-1" {
		t.Fatalf("expected ack for ev-1, got %s", env.Type)
	}

	send(t, ctx, c, protocol.TypeMetrics, "m1", protocol.Metrics{Samples: []protocol.ServerSample{{TS: time.Now()}}})
	send(t, ctx, c, protocol.TypeInventory, "i1", protocol.Inventory{})

	deadline := time.Now().Add(2 * time.Second)
	for !g.IsConnected(9) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := g.Send(9, protocol.TypeCommand, protocol.Command{Action: protocol.CommandRescan}); err != nil {
		t.Fatal(err)
	}
	if env := read(t, ctx, c); env.Type != protocol.TypeCommand {
		t.Fatalf("expected command, got %s", env.Type)
	}

	// A second connection for the same server replaces the first.
	c2, _, err := dial(ctx, ts, "Bearer a1.s1")
	if err != nil {
		t.Fatal(err)
	}
	defer c2.CloseNow()
	send(t, ctx, c2, protocol.TypeHello, "h2", protocol.Hello{PolicyVersion: 7})
	if _, _, err := c.Read(ctx); err == nil {
		t.Fatal("old connection should be closed")
	}

	c2.Close(websocket.StatusNormalClosure, "")
	select {
	case id := <-b.gone:
		if id != 9 {
			t.Fatalf("unexpected disconnect %d", id)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("disconnect not recorded")
	}

	b.mu.Lock()
	defer b.mu.Unlock()
	if b.metrics != 1 || len(b.events) != 1 || b.connected != 2 {
		t.Fatalf("backend saw metrics=%d events=%d connected=%d", b.metrics, len(b.events), b.connected)
	}
}

func TestFirstMessageMustBeHello(t *testing.T) {
	_, ts := server(t, newFake())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, _, err := dial(ctx, ts, "Bearer a1.s1")
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	send(t, ctx, c, protocol.TypeMetrics, "m1", protocol.Metrics{Samples: []protocol.ServerSample{{TS: time.Now()}}})
	if _, _, err := c.Read(ctx); websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Fatalf("expected policy violation close, got %v", err)
	}
}

func TestAuthFailuresBlockIP(t *testing.T) {
	_, ts := server(t, newFake())
	ctx := context.Background()
	for range 3 {
		_, _, _ = dial(ctx, ts, "Bearer x.y")
	}
	if _, resp, _ := dial(ctx, ts, "Bearer a1.s1"); resp == nil || resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after repeated failures")
	}
}

func TestSecrets(t *testing.T) {
	s := NewSecret()
	if len(s) < 40 || !SecretMatches(s, HashSecret(s)) || SecretMatches(s+"x", HashSecret(s)) {
		t.Fatal("secret helpers wrong")
	}
}
