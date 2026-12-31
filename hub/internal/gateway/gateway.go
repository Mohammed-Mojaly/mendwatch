// Package gateway is the hub's agent endpoint: enrollment over HTTPS and one
// long-lived WebSocket per agent. It validates every message against
// pkg/protocol and hands it to a Backend. No framework imports.
package gateway

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
)

// Errors returned by a Backend.
var (
	ErrUnauthorized = errors.New("unauthorized")
	ErrNotConnected = errors.New("agent not connected")
)

// Backend persists what agents report. Every method must be safe for concurrent use.
type Backend interface {
	Enroll(ctx context.Context, req protocol.EnrollRequest, ip string) (protocol.EnrollResponse, error)
	Authenticate(ctx context.Context, agentID, secret string) (serverID int64, err error)
	Connected(ctx context.Context, serverID int64, protocolVersion int, hello protocol.Hello) error
	Disconnected(ctx context.Context, serverID int64) error
	Seen(ctx context.Context, serverID int64) error
	Metrics(ctx context.Context, serverID int64, m protocol.Metrics) error
	ServiceState(ctx context.Context, serverID int64, s protocol.ServiceState) error
	Event(ctx context.Context, serverID int64, eventID string, ev protocol.Event) error
	Inventory(ctx context.Context, serverID int64, inv protocol.Inventory) error
	Components(ctx context.Context, serverID int64, c protocol.Components) error
	Policy(ctx context.Context, serverID int64) (protocol.Policy, error)
}

// Options tune the gateway; zero values take defaults.
type Options struct {
	PingInterval    time.Duration
	HelloTimeout    time.Duration
	WriteTimeout    time.Duration
	SeenInterval    time.Duration
	EnrollPerMinute int
	AuthFailures    int // failed authentications per IP per window before blocking
	ClientIP        func(r *http.Request) string
	Logger          *slog.Logger
	// Context derives the context used for backend calls of a connection from its request.
	Context func(r *http.Request) context.Context
}

// Gateway serves agents.
type Gateway struct {
	backend Backend
	opts    Options
	enroll  *limiter
	auth    *limiter

	mu    sync.Mutex
	conns map[int64]*agentConn
}

// New returns a gateway over backend.
func New(backend Backend, opts Options) *Gateway {
	if opts.PingInterval == 0 {
		opts.PingInterval = 20 * time.Second
	}
	if opts.HelloTimeout == 0 {
		opts.HelloTimeout = 30 * time.Second
	}
	if opts.WriteTimeout == 0 {
		opts.WriteTimeout = 10 * time.Second
	}
	if opts.SeenInterval == 0 {
		opts.SeenInterval = 5 * time.Second
	}
	if opts.EnrollPerMinute == 0 {
		opts.EnrollPerMinute = 10
	}
	if opts.AuthFailures == 0 {
		opts.AuthFailures = 20
	}
	if opts.ClientIP == nil {
		opts.ClientIP = remoteIP
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.Context == nil {
		opts.Context = func(r *http.Request) context.Context { return r.Context() }
	}
	return &Gateway{
		backend: backend,
		opts:    opts,
		enroll:  newLimiter(opts.EnrollPerMinute, time.Minute),
		auth:    newLimiter(opts.AuthFailures, 10*time.Minute),
		conns:   map[int64]*agentConn{},
	}
}

// Enroll handles POST /agent/v1/enroll.
func (g *Gateway) Enroll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	ip := g.opts.ClientIP(r)
	if !g.enroll.allow(ip) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too many enrollment attempts"})
		return
	}
	var req protocol.EnrollRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if err := req.Validate(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	resp, err := g.backend.Enroll(g.opts.Context(r), req, ip)
	if errors.Is(err, ErrUnauthorized) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid or expired token"})
		return
	}
	if err != nil {
		g.opts.Logger.Error("enroll failed", "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "enrollment failed"})
		return
	}
	writeJSON(w, http.StatusCreated, resp)
}

// Connect handles GET /agent/v1/connect (WebSocket upgrade).
func (g *Gateway) Connect(w http.ResponseWriter, r *http.Request) {
	ip := g.opts.ClientIP(r)
	if g.auth.blocked(ip) {
		http.Error(w, "too many failed authentications", http.StatusTooManyRequests)
		return
	}
	agentID, secret, ok := parseBearer(r.Header.Get("Authorization"))
	ctx := g.opts.Context(r)
	if !ok {
		g.auth.allow(ip)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	serverID, err := g.backend.Authenticate(ctx, agentID, secret)
	if err != nil {
		if !errors.Is(err, ErrUnauthorized) {
			g.opts.Logger.Error("agent authentication error", "err", err)
		}
		g.auth.allow(ip)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		return
	}
	ws.SetReadLimit(protocol.MaxMessageBytes)
	c := &agentConn{g: g, ws: ws, serverID: serverID, out: make(chan []byte, 64), done: make(chan struct{})}
	c.run(ctx)
}

// Send queues a message to a connected agent and returns the message ID.
func (g *Gateway) Send(serverID int64, typ string, payload any) (string, error) {
	g.mu.Lock()
	c := g.conns[serverID]
	g.mu.Unlock()
	if c == nil {
		return "", ErrNotConnected
	}
	return c.sendID(typ, payload)
}

// PushPolicy sends the server's current policy if its agent is connected.
func (g *Gateway) PushPolicy(ctx context.Context, serverID int64) error {
	if !g.IsConnected(serverID) {
		return ErrNotConnected
	}
	p, err := g.backend.Policy(ctx, serverID)
	if err != nil {
		return err
	}
	_, err = g.Send(serverID, protocol.TypePolicy, p)
	return err
}

// IsConnected reports whether the server's agent has a live connection.
func (g *Gateway) IsConnected(serverID int64) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.conns[serverID] != nil
}

// Connected lists servers with a live connection and the policy version each last received.
func (g *Gateway) Connected() map[int64]int64 {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make(map[int64]int64, len(g.conns))
	for id, c := range g.conns {
		out[id] = c.policyVersion.Load()
	}
	return out
}

func (g *Gateway) register(c *agentConn) {
	g.mu.Lock()
	old := g.conns[c.serverID]
	g.conns[c.serverID] = c
	g.mu.Unlock()
	if old != nil {
		old.close(websocket.StatusPolicyViolation, "replaced by a newer connection")
	}
}

func (g *Gateway) unregister(c *agentConn) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.conns[c.serverID] == c {
		delete(g.conns, c.serverID)
		return true
	}
	return false
}

// NewID returns a random message ID.
func NewID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func parseBearer(h string) (agentID, secret string, ok bool) {
	token, found := strings.CutPrefix(h, "Bearer ")
	if !found {
		return "", "", false
	}
	agentID, secret, ok = strings.Cut(strings.TrimSpace(token), ".")
	if !ok || agentID == "" || secret == "" || len(agentID) > 64 || len(secret) > 128 {
		return "", "", false
	}
	return agentID, secret, true
}

func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func errorf(format string, args ...any) error { return fmt.Errorf("gateway: "+format, args...) }
