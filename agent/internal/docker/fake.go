package docker

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// TB is the part of testing.TB the fake needs; the agent binary does not
// link the testing package.
type TB interface {
	Helper()
	Fatal(args ...any)
	Cleanup(func())
}

// Fake is a Docker API for tests, served on <root>/run/docker.sock. It
// answers the GET requests Client sends and refuses anything else.
type Fake struct {
	mu         sync.Mutex
	containers map[string]Container
	services   []Service
	notManager bool
	rootDir    string
	root       string
	// Hang makes every request wait until the test ends (a frozen daemon).
	hang chan struct{}
}

// NewFake starts a fake daemon under root; it stops when the test ends.
func NewFake(t TB, root string) *Fake {
	t.Helper()
	f := &Fake{containers: map[string]Container{}, notManager: true, rootDir: "/var/lib/docker", root: root}
	sock := filepath.Join(root, "run", "docker.sock")
	if err := os.MkdirAll(filepath.Dir(sock), 0o755); err != nil {
		t.Fatal(err)
	}
	f.Restarted(time.Now().Add(-24 * time.Hour))
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(f.serve)}
	go srv.Serve(ln)
	t.Cleanup(func() {
		f.mu.Lock()
		if f.hang != nil {
			close(f.hang)
			f.hang = nil
		}
		f.mu.Unlock()
		srv.Close()
	})
	return f
}

// Put adds or replaces a container. stoppedByHand writes Docker's own flag
// into config.v2.json under the fake's data directory.
func (f *Fake) Put(c Container, stoppedByHand bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !strings.HasPrefix(c.Name, "/") {
		c.Name = "/" + c.Name
	}
	f.containers[c.ID] = c
	dir := filepath.Join(f.root, f.rootDir, "containers", c.ID)
	_ = os.MkdirAll(dir, 0o755)
	b, _ := json.Marshal(map[string]any{"HasBeenManuallyStopped": stoppedByHand})
	_ = os.WriteFile(filepath.Join(dir, "config.v2.json"), b, 0o644)
}

// Restarted sets when the daemon started (its PID file's time).
func (f *Fake) Restarted(at time.Time) {
	p := filepath.Join(f.root, "run", "docker.pid")
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	_ = os.WriteFile(p, []byte("1\n"), 0o644)
	_ = os.Chtimes(p, at, at)
}

// Remove deletes a container.
func (f *Fake) Remove(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.containers, id)
}

// SetServices makes the node a swarm manager with these services.
func (f *Fake) SetServices(s []Service) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.services, f.notManager = s, false
}

// Freeze makes every later request hang.
func (f *Fake) Freeze() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.hang == nil {
		f.hang = make(chan struct{})
	}
}

func (f *Fake) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	hang := f.hang
	f.mu.Unlock()
	if hang != nil {
		select {
		case <-hang:
		case <-r.Context().Done():
		}
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "read-only fake", http.StatusMethodNotAllowed)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	p := r.URL.Path
	switch {
	case p == "/info":
		writeJSON(w, map[string]string{"DockerRootDir": f.rootDir})
	case p == "/containers/json":
		out := []Summary{}
		for _, c := range f.containers {
			out = append(out, Summary{ID: c.ID, Names: []string{c.Name}, Image: c.Config.Image, State: c.State.Status, Labels: c.Config.Labels})
		}
		writeJSON(w, out)
	case strings.HasPrefix(p, "/containers/") && strings.HasSuffix(p, "/json"):
		id := strings.TrimSuffix(strings.TrimPrefix(p, "/containers/"), "/json")
		for _, c := range f.containers {
			if c.ID == id || c.Name == "/"+id {
				writeJSON(w, c)
				return
			}
		}
		http.Error(w, `{"message":"No such container"}`, http.StatusNotFound)
	case p == "/services":
		if f.notManager {
			http.Error(w, `{"message":"This node is not a swarm manager."}`, http.StatusServiceUnavailable)
			return
		}
		writeJSON(w, f.services)
	default:
		http.NotFound(w, r)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// NewContainer builds a container for tests.
func NewContainer(id, name, status, policy string) Container {
	var c Container
	c.ID, c.Name = id, name
	c.State.Status = status
	c.HostConfig.RestartPolicy.Name = policy
	if status == "running" {
		c.State.Pid = 4000
	}
	c.Config.Image = "nginx:1.27-alpine"
	if status == "exited" || status == "dead" {
		c.State.FinishedAt = time.Now().Add(-time.Hour)
	}
	return c
}

// WithHealth sets a container's health check status.
func WithHealth(c Container, status string) Container {
	c.State.Health = &struct {
		Status string `json:"Status"`
	}{Status: status}
	return c
}

// NewService builds a swarm service for tests.
func NewService(id, name string, running, desired uint64) Service {
	var s Service
	s.ID, s.Spec.Name = id, name
	s.ServiceStatus = &struct {
		RunningTasks uint64 `json:"RunningTasks"`
		DesiredTasks uint64 `json:"DesiredTasks"`
	}{running, desired}
	return s
}
