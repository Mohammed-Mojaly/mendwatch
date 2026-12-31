package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
)

type agentConn struct {
	g        *Gateway
	ws       *websocket.Conn
	serverID int64
	out      chan []byte
	done     chan struct{}
	once     sync.Once

	policyVersion atomic.Int64
	lastSeen      atomic.Int64
}

func (c *agentConn) run(ctx context.Context) {
	log := c.g.opts.Logger.With("server_id", c.serverID)
	defer c.close(websocket.StatusNormalClosure, "")

	hello, version, err := c.readHello(ctx)
	if err != nil {
		log.Warn("agent hello failed", "err", err)
		c.close(websocket.StatusPolicyViolation, "hello required")
		return
	}
	if err := c.g.backend.Connected(ctx, c.serverID, version, hello); err != nil {
		log.Error("record agent connection", "err", err)
		c.close(websocket.StatusInternalError, "hub error")
		return
	}
	c.lastSeen.Store(time.Now().UnixNano())
	c.g.register(c)
	defer func() {
		if c.g.unregister(c) {
			// Use a fresh context: the request context may already be cancelled.
			dctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			if err := c.g.backend.Disconnected(dctx, c.serverID); err != nil {
				log.Error("record agent disconnect", "err", err)
			}
		}
	}()
	log.Info("agent connected", "agent_version", hello.AgentVersion, "protocol", version, "services", len(hello.Services))

	connCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go c.writer(connCtx)
	go c.pinger(connCtx)

	c.policyVersion.Store(hello.PolicyVersion)
	if p, err := c.g.backend.Policy(ctx, c.serverID); err == nil {
		if p.Version != hello.PolicyVersion {
			_ = c.sendPolicy(p)
		}
	} else {
		log.Error("load policy", "err", err)
	}

	for {
		_, frame, err := c.ws.Read(connCtx)
		if err != nil {
			if websocket.CloseStatus(err) == -1 && !errors.Is(err, context.Canceled) {
				log.Info("agent connection closed", "err", err)
			}
			return
		}
		if err := c.handle(connCtx, frame); err != nil {
			log.Warn("rejected agent message", "err", err)
			if errors.Is(err, errFatal) {
				c.close(websocket.StatusPolicyViolation, "invalid message")
				return
			}
		}
		c.touch(connCtx, false)
	}
}

var errFatal = errors.New("fatal protocol error")

func (c *agentConn) readHello(ctx context.Context) (protocol.Hello, int, error) {
	hctx, cancel := context.WithTimeout(ctx, c.g.opts.HelloTimeout)
	defer cancel()
	_, frame, err := c.ws.Read(hctx)
	if err != nil {
		return protocol.Hello{}, 0, err
	}
	env, err := protocol.Decode(frame)
	if err != nil {
		return protocol.Hello{}, 0, err
	}
	if env.Type != protocol.TypeHello {
		return protocol.Hello{}, 0, errorf("first message is %q, not hello", env.Type)
	}
	var hello protocol.Hello
	if err := protocol.Unpack(env, &hello); err != nil {
		return protocol.Hello{}, 0, err
	}
	return hello, env.V, nil
}

func (c *agentConn) handle(ctx context.Context, frame []byte) error {
	env, err := protocol.Decode(frame)
	if err != nil {
		return errors.Join(errFatal, err)
	}
	b := c.g.backend
	switch env.Type {
	case protocol.TypeMetrics:
		var m protocol.Metrics
		if err := protocol.Unpack(env, &m); err != nil {
			return err
		}
		return b.Metrics(ctx, c.serverID, m)
	case protocol.TypeServiceState:
		var s protocol.ServiceState
		if err := protocol.Unpack(env, &s); err != nil {
			return err
		}
		return b.ServiceState(ctx, c.serverID, s)
	case protocol.TypeEvent:
		var ev protocol.Event
		if err := protocol.Unpack(env, &ev); err != nil {
			// Ack anyway: a malformed event will never become valid, and keeping it
			// would block the agent's queue forever.
			_ = c.send(protocol.TypeAck, protocol.Ack{IDs: []string{env.ID}})
			return err
		}
		if err := b.Event(ctx, c.serverID, env.ID, ev); err != nil {
			return err
		}
		return c.send(protocol.TypeAck, protocol.Ack{IDs: []string{env.ID}})
	case protocol.TypeInventory:
		var inv protocol.Inventory
		if err := protocol.Unpack(env, &inv); err != nil {
			return err
		}
		return b.Inventory(ctx, c.serverID, inv)
	case protocol.TypeComponents:
		var comps protocol.Components
		if err := protocol.Unpack(env, &comps); err != nil {
			return err
		}
		return b.Components(ctx, c.serverID, comps)
	case protocol.TypeHello:
		return errorf("duplicate hello")
	default:
		return errorf("unknown message type %q", env.Type)
	}
}

func (c *agentConn) touch(ctx context.Context, force bool) {
	last := time.Unix(0, c.lastSeen.Load())
	if !force && time.Since(last) < c.g.opts.SeenInterval {
		return
	}
	c.lastSeen.Store(time.Now().UnixNano())
	if err := c.g.backend.Seen(ctx, c.serverID); err != nil {
		c.g.opts.Logger.Error("record agent seen", "server_id", c.serverID, "err", err)
	}
}

func (c *agentConn) sendPolicy(p protocol.Policy) error {
	if err := c.send(protocol.TypePolicy, p); err != nil {
		return err
	}
	c.policyVersion.Store(p.Version)
	return nil
}

func (c *agentConn) send(typ string, payload any) error {
	_, err := c.sendID(typ, payload)
	return err
}

func (c *agentConn) sendID(typ string, payload any) (string, error) {
	env, err := protocol.NewEnvelope(typ, NewID(), time.Now(), payload)
	if err != nil {
		return "", err
	}
	frame, err := json.Marshal(env)
	if err != nil {
		return "", err
	}
	if len(frame) > protocol.MaxMessageBytes {
		return "", errorf("%s message too large", typ)
	}
	if typ == protocol.TypePolicy {
		var p protocol.Policy
		if json.Unmarshal(env.Payload, &p) == nil {
			c.policyVersion.Store(p.Version)
		}
	}
	select {
	case c.out <- frame:
		return env.ID, nil
	case <-c.done:
		return "", ErrNotConnected
	default:
		return "", errorf("send queue full")
	}
}

func (c *agentConn) writer(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case frame := <-c.out:
			wctx, cancel := context.WithTimeout(ctx, c.g.opts.WriteTimeout)
			err := c.ws.Write(wctx, websocket.MessageText, frame)
			cancel()
			if err != nil {
				c.close(websocket.StatusGoingAway, "write failed")
				return
			}
		}
	}
}

func (c *agentConn) pinger(ctx context.Context) {
	t := time.NewTicker(c.g.opts.PingInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			pctx, cancel := context.WithTimeout(ctx, c.g.opts.PingInterval)
			err := c.ws.Ping(pctx)
			cancel()
			if err != nil {
				c.close(websocket.StatusGoingAway, "ping timeout")
				return
			}
			c.touch(ctx, true)
		}
	}
}

func (c *agentConn) close(code websocket.StatusCode, reason string) {
	c.once.Do(func() {
		close(c.done)
		_ = c.ws.Close(code, reason)
	})
}
