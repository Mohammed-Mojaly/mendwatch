package transport

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/fsutil"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/ids"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
)

// DefaultQueueCap bounds the event queue; the oldest events are dropped beyond it.
const DefaultQueueCap = 10000

// Queue is a bounded on-disk FIFO of event envelopes. Each event is one file
// named <sequence>-<id>.json; it is deleted when the hub acknowledges it.
// It survives agent restarts. Safe for concurrent use.
type Queue struct {
	dir    string
	cap    int
	log    *slog.Logger
	mu     sync.Mutex
	seq    uint64
	items  []queued // in order
	byID   map[string]string
	notify chan struct{}
}

type queued struct{ id, name string }

// Entry is one queued event envelope.
type Entry struct {
	ID   string
	Data []byte
}

// OpenQueue opens (creating if needed) the queue in dir.
func OpenQueue(dir string, capacity int, log *slog.Logger) (*Queue, error) {
	if capacity <= 0 {
		capacity = DefaultQueueCap
	}
	if log == nil {
		log = slog.Default()
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	q := &Queue{dir: dir, cap: capacity, log: log, byID: map[string]string{}, notify: make(chan struct{}, 1)}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		seq, id, ok := parseName(e.Name())
		if !ok {
			if strings.HasPrefix(e.Name(), ".") { // leftover temporary file
				os.Remove(filepath.Join(dir, e.Name()))
			}
			continue
		}
		q.items = append(q.items, queued{id: id, name: e.Name()})
		q.byID[id] = e.Name()
		q.seq = max(q.seq, seq)
	}
	sort.Slice(q.items, func(i, j int) bool { return q.items[i].name < q.items[j].name })
	q.trim()
	return q, nil
}

func parseName(n string) (uint64, string, bool) {
	base, ok := strings.CutSuffix(n, ".json")
	if !ok {
		return 0, "", false
	}
	s, id, ok := strings.Cut(base, "-")
	if !ok || len(s) != 20 || !ids.Valid(id) {
		return 0, "", false
	}
	seq, err := strconv.ParseUint(s, 10, 64)
	return seq, id, err == nil
}

// Emit appends an event. It implements healer.Sink.
func (q *Queue) Emit(id string, e protocol.Event) {
	if err := q.Push(id, e); err != nil {
		q.log.Error("cannot queue event", "kind", e.Kind, "err", err)
	}
}

// Push appends an event and wakes the sender.
func (q *Queue) Push(id string, e protocol.Event) error {
	if !ids.Valid(id) {
		return fmt.Errorf("invalid event id %q", id)
	}
	env, err := protocol.NewEnvelope(protocol.TypeEvent, id, e.At, e)
	if err != nil {
		return err
	}
	data, err := json.Marshal(env)
	if err != nil {
		return err
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if _, dup := q.byID[id]; dup {
		return nil
	}
	q.seq++
	name := fmt.Sprintf("%020d-%s.json", q.seq, id)
	if err := fsutil.WriteFileAtomic(filepath.Join(q.dir, name), data, 0o600); err != nil {
		return err
	}
	q.items = append(q.items, queued{id: id, name: name})
	q.byID[id] = name
	q.trim()
	select {
	case q.notify <- struct{}{}:
	default:
	}
	return nil
}

// trim drops the oldest events beyond the capacity. Caller holds mu.
func (q *Queue) trim() {
	for len(q.items) > q.cap {
		old := q.items[0]
		q.items = q.items[1:]
		delete(q.byID, old.id)
		os.Remove(filepath.Join(q.dir, old.name))
		q.log.Warn("event queue full, dropped oldest event", "id", old.id)
	}
}

// Pending returns every queued event in order.
func (q *Queue) Pending() []Entry {
	q.mu.Lock()
	items := append([]queued(nil), q.items...)
	q.mu.Unlock()
	out := make([]Entry, 0, len(items))
	for _, it := range items {
		data, err := os.ReadFile(filepath.Join(q.dir, it.name))
		if err != nil {
			continue // acknowledged meanwhile
		}
		out = append(out, Entry{ID: it.id, Data: data})
	}
	return out
}

// Ack deletes acknowledged events.
func (q *Queue) Ack(ids []string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	drop := map[string]bool{}
	for _, id := range ids {
		name, ok := q.byID[id]
		if !ok {
			continue
		}
		os.Remove(filepath.Join(q.dir, name))
		delete(q.byID, id)
		drop[id] = true
	}
	if len(drop) == 0 {
		return
	}
	kept := q.items[:0]
	for _, it := range q.items {
		if !drop[it.id] {
			kept = append(kept, it)
		}
	}
	q.items = kept
}

// Len returns the number of queued events.
func (q *Queue) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.items)
}

// Notify is signalled when an event is pushed.
func (q *Queue) Notify() <-chan struct{} { return q.notify }
