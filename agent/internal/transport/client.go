package transport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/config"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/ids"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
)

// Handler receives what the hub sends. Its methods must not block: they are
// called from the connection's read loop.
type Handler interface {
	// Hello builds the first message of each connection.
	Hello() protocol.Hello
	// ApplyPolicy is called with a validated policy that was already persisted.
	ApplyPolicy(p protocol.Policy)
	// Command is called with a validated command and its envelope ID.
	Command(id string, c protocol.Command)
}

// PolicyStore persists policies received from the hub.
type PolicyStore interface {
	Save(p protocol.Policy) error
}

// Client keeps one WebSocket session to the hub alive and buffers what the
// agent publishes while it is offline.
type Client struct {
	Config     config.Config
	Queue      *Queue
	Handler    Handler
	Policies   PolicyStore
	Log        *slog.Logger
	HTTPClient *http.Client

	MinBackoff      time.Duration
	MaxBackoff      time.Duration
	MetricsInterval time.Duration
	PingInterval    time.Duration
	WriteTimeout    time.Duration
	RingSize        int

	mu        sync.Mutex
	ring      []protocol.ServerSample
	dropped   uint64 // samples trimmed from the front of ring, ever
	states    []protocol.ServiceState
	inventory []protocol.Service
	invDirty  bool
	compKeys  []string                            // every component target
	comps     map[string]protocol.ComponentTarget // by key; resent in full on each connection
	compDirty map[string]bool                     // targets the hub has not seen on this connection
	compGone  bool                                // the key list changed
	wake      chan struct{}
	once      sync.Once
}

const maxPendingStates = 1000

func (c *Client) init() {
	c.once.Do(func() {
		c.wake = make(chan struct{}, 1)
		if c.Log == nil {
			c.Log = slog.Default()
		}
		if c.MinBackoff <= 0 {
			c.MinBackoff = time.Second
		}
		if c.MaxBackoff <= 0 {
			c.MaxBackoff = 60 * time.Second
		}
		if c.MetricsInterval <= 0 {
			c.MetricsInterval = 10 * time.Second
		}
		if c.PingInterval <= 0 {
			c.PingInterval = 20 * time.Second
		}
		if c.WriteTimeout <= 0 {
			c.WriteTimeout = 15 * time.Second
		}
		if c.RingSize <= 0 {
			c.RingSize = 360 // one hour of 10 s samples
		}
	})
}

func (c *Client) poke() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// PublishMetrics buffers a sample; the oldest is dropped when the ring is full.
func (c *Client) PublishMetrics(s protocol.ServerSample) {
	c.init()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ring = append(c.ring, s)
	if over := len(c.ring) - c.RingSize; over > 0 {
		c.ring = append(c.ring[:0], c.ring[over:]...)
		c.dropped += uint64(over)
	}
}

// PublishState queues a service state change.
func (c *Client) PublishState(s protocol.ServiceState) {
	c.init()
	c.mu.Lock()
	c.states = append(c.states, s)
	if over := len(c.states) - maxPendingStates; over > 0 {
		c.states = append(c.states[:0], c.states[over:]...)
	}
	c.mu.Unlock()
	c.poke()
}

// PublishInventory sends the new service list on the current or next connection.
func (c *Client) PublishInventory(svcs []protocol.Service) {
	c.init()
	c.mu.Lock()
	c.inventory, c.invDirty = svcs, true
	c.mu.Unlock()
	c.poke()
}

// componentBytes bounds one components message, well below MaxMessageBytes.
const componentBytes = 500 << 10

// PublishComponents replaces the software report. Only changed targets are sent.
func (c *Client) PublishComponents(targets []protocol.ComponentTarget) {
	c.init()
	c.mu.Lock()
	next := make(map[string]protocol.ComponentTarget, len(targets))
	keys := make([]string, 0, len(targets))
	if c.compDirty == nil {
		c.compDirty = map[string]bool{}
	}
	for _, t := range targets {
		keys = append(keys, t.Key)
		next[t.Key] = t
		if old, ok := c.comps[t.Key]; !ok || !sameTarget(old, t) {
			c.compDirty[t.Key] = true
		}
	}
	for k := range c.compDirty {
		if _, ok := next[k]; !ok {
			delete(c.compDirty, k)
		}
	}
	c.compGone = c.compGone || !slices.Equal(keys, c.compKeys)
	c.compKeys, c.comps = keys, next
	c.mu.Unlock()
	c.poke()
}

func sameTarget(a, b protocol.ComponentTarget) bool {
	return a.Kind == b.Kind && a.Name == b.Name && a.Path == b.Path && slices.Equal(a.Components, b.Components)
}

// flushComponents sends the changed targets, split so that no message gets too big.
func (c *Client) flushComponents(ctx context.Context, conn *websocket.Conn) error {
	for {
		c.mu.Lock()
		if c.comps == nil || (len(c.compDirty) == 0 && !c.compGone) {
			c.mu.Unlock()
			return nil
		}
		msg := protocol.Components{Keys: c.compKeys, Targets: []protocol.ComponentTarget{}}
		size := 0
		for _, k := range c.compKeys {
			if !c.compDirty[k] {
				continue
			}
			t := c.comps[k]
			n := targetBytes(t)
			if size > 0 && size+n > componentBytes {
				break
			}
			size += n
			msg.Targets = append(msg.Targets, t)
			delete(c.compDirty, k)
		}
		c.compGone = false
		c.mu.Unlock()
		// A failed write ends the connection, and the next one resends everything.
		if err := c.send(ctx, conn, protocol.TypeComponents, ids.New(), &msg); err != nil {
			return err
		}
	}
}

func targetBytes(t protocol.ComponentTarget) int {
	n := len(t.Key) + len(t.Name) + len(t.Path) + 64
	for _, p := range t.Components {
		n += len(p.Ecosystem) + len(p.Name) + len(p.Version) + 24
	}
	return n
}

// Run connects and reconnects until ctx is cancelled.
func (c *Client) Run(ctx context.Context) error {
	c.init()
	if err := c.Config.Validate(); err != nil {
		return err
	}
	attempt := 0
	for {
		established, err := c.session(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if established {
			attempt = 0
		}
		d := backoff(c.MinBackoff, c.MaxBackoff, attempt)
		attempt++
		c.Log.Warn("hub connection lost, reconnecting", "err", err, "in", d.Round(time.Millisecond))
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(d):
		}
	}
}

// backoff is exponential with jitter: a random duration in [d/2, d] where d
// doubles from min up to max.
func backoff(minD, maxD time.Duration, attempt int) time.Duration {
	d := minD
	for i := 0; i < attempt && d < maxD; i++ {
		d *= 2
	}
	d = min(d, maxD)
	half := d / 2
	return half + time.Duration(rand.Int64N(int64(half)+1))
}

// session runs one connection. established reports whether hello was sent.
func (c *Client) session(ctx context.Context) (established bool, err error) {
	u, err := ConnectURL(c.Config.HubURL)
	if err != nil {
		return false, err
	}
	dctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	conn, resp, err := websocket.Dial(dctx, u, &websocket.DialOptions{
		HTTPClient: c.HTTPClient,
		HTTPHeader: http.Header{"Authorization": {"Bearer " + c.Config.AgentID + "." + c.Config.Secret}},
	})
	cancel()
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusUnauthorized {
			return false, errors.New("hub rejected the agent credentials (401)")
		}
		return false, err
	}
	defer conn.CloseNow()
	conn.SetReadLimit(protocol.MaxMessageBytes)

	sctx, stop := context.WithCancel(ctx)
	defer stop()

	hello := c.Handler.Hello()
	c.mu.Lock()
	c.invDirty = false // hello carries the full inventory
	c.compDirty = make(map[string]bool, len(c.compKeys))
	for _, k := range c.compKeys {
		c.compDirty[k] = true
	}
	c.compGone = c.comps != nil
	c.mu.Unlock()
	if err := c.send(sctx, conn, protocol.TypeHello, ids.New(), &hello); err != nil {
		return false, fmt.Errorf("send hello: %w", err)
	}
	c.Log.Info("connected to hub", "url", u)

	readErr := make(chan error, 1)
	go func() {
		readErr <- c.readLoop(sctx, conn)
		stop()
	}()

	metrics := time.NewTicker(c.MetricsInterval)
	defer metrics.Stop()
	ping := time.NewTicker(c.PingInterval)
	defer ping.Stop()

	sent := map[string]bool{}
	if err := c.flushEvents(sctx, conn, sent); err != nil {
		return true, err
	}
	if err := c.flushQueued(sctx, conn); err != nil {
		return true, err
	}
	for {
		select {
		case <-sctx.Done():
			conn.Close(websocket.StatusNormalClosure, "")
			select {
			case err := <-readErr:
				return true, err
			default:
				return true, ctx.Err()
			}
		case <-c.Queue.Notify():
			err = c.flushEvents(sctx, conn, sent)
		case <-c.wake:
			err = c.flushQueued(sctx, conn)
		case <-metrics.C:
			err = c.flushMetrics(sctx, conn)
		case <-ping.C:
			pctx, cancel := context.WithTimeout(sctx, c.WriteTimeout)
			err = conn.Ping(pctx)
			cancel()
		}
		if err != nil {
			return true, err
		}
	}
}

func (c *Client) send(ctx context.Context, conn *websocket.Conn, typ, id string, payload any) error {
	env, err := protocol.NewEnvelope(typ, id, time.Now(), payload)
	if err != nil {
		return err
	}
	data, err := json.Marshal(env)
	if err != nil {
		return err
	}
	return c.write(ctx, conn, data)
}

func (c *Client) write(ctx context.Context, conn *websocket.Conn, data []byte) error {
	if len(data) > protocol.MaxMessageBytes {
		c.Log.Error("dropping oversized message", "bytes", len(data))
		return nil
	}
	wctx, cancel := context.WithTimeout(ctx, c.WriteTimeout)
	defer cancel()
	return conn.Write(wctx, websocket.MessageText, data)
}

// flushEvents sends queued events not yet sent on this connection, in order.
// They stay on disk until the hub acknowledges them.
func (c *Client) flushEvents(ctx context.Context, conn *websocket.Conn, sent map[string]bool) error {
	for _, e := range c.Queue.Pending() {
		if sent[e.ID] {
			continue
		}
		if err := c.write(ctx, conn, e.Data); err != nil {
			return err
		}
		sent[e.ID] = true
	}
	return nil
}

func (c *Client) flushQueued(ctx context.Context, conn *websocket.Conn) error {
	c.mu.Lock()
	states := c.states
	c.states = nil
	var inv *protocol.Inventory
	if c.invDirty {
		inv = &protocol.Inventory{Services: c.inventory}
		c.invDirty = false
	}
	c.mu.Unlock()

	if inv != nil {
		if err := c.send(ctx, conn, protocol.TypeInventory, ids.New(), inv); err != nil {
			c.mu.Lock()
			c.invDirty = true // c.inventory is this one or a newer one
			c.mu.Unlock()
			return err
		}
	}
	for i, s := range states {
		if err := c.send(ctx, conn, protocol.TypeServiceState, ids.New(), &s); err != nil {
			c.mu.Lock()
			c.states = append(states[i:], c.states...)
			c.mu.Unlock()
			return err
		}
	}
	return c.flushComponents(ctx, conn)
}

func (c *Client) flushMetrics(ctx context.Context, conn *websocket.Conn) error {
	for {
		c.mu.Lock()
		n := min(len(c.ring), protocol.MaxSamples)
		batch := append([]protocol.ServerSample(nil), c.ring[:n]...)
		dropped := c.dropped
		c.mu.Unlock()
		if n == 0 {
			return nil
		}
		if err := c.send(ctx, conn, protocol.TypeMetrics, ids.New(), &protocol.Metrics{Samples: batch}); err != nil {
			return err
		}
		c.mu.Lock()
		// New samples go to the back; if the ring overflowed meanwhile, part
		// of the batch was already trimmed from the front.
		sentLeft := n - int(min(uint64(n), c.dropped-dropped))
		c.ring = append(c.ring[:0], c.ring[sentLeft:]...)
		c.mu.Unlock()
	}
}

func (c *Client) readLoop(ctx context.Context, conn *websocket.Conn) error {
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return err
		}
		env, err := protocol.Decode(data)
		if err != nil {
			c.Log.Warn("ignoring invalid message from hub", "err", err)
			continue
		}
		c.handle(env)
	}
}

func (c *Client) handle(env protocol.Envelope) {
	switch env.Type {
	case protocol.TypePolicy:
		var p protocol.Policy
		if err := json.Unmarshal(env.Payload, &p); err != nil {
			c.Log.Warn("ignoring invalid policy", "err", err)
			return
		}
		for _, d := range p.DropInvalidRules() {
			c.Log.Warn("ignoring a rule this agent does not understand (update the agent)", "rule", d)
		}
		if err := p.Validate(); err != nil {
			c.Log.Warn("ignoring invalid policy", "err", err)
			return
		}
		if c.Policies != nil {
			if err := c.Policies.Save(p); err != nil {
				c.Log.Error("cannot persist policy", "err", err)
			}
		}
		c.Log.Info("policy received", "version", p.Version, "rules", len(p.Rules))
		c.Handler.ApplyPolicy(p)
	case protocol.TypeCommand:
		var cmd protocol.Command
		if err := protocol.Unpack(env, &cmd); err != nil {
			c.Log.Warn("ignoring invalid command", "err", err)
			return
		}
		c.Handler.Command(env.ID, cmd)
	case protocol.TypeAck:
		var a protocol.Ack
		if err := protocol.Unpack(env, &a); err != nil {
			c.Log.Warn("ignoring invalid ack", "err", err)
			return
		}
		c.Queue.Ack(a.IDs)
	default:
		c.Log.Debug("ignoring message", "type", env.Type)
	}
}
