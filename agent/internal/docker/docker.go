// Package docker is a read-only client for the Docker Engine API on its unix
// socket. It only sends GET requests: the agent watches containers, it never
// starts, stops or removes one.
package docker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/brand"
)

// Sockets are where Docker's API socket lives, most common first.
var Sockets = []string{"/run/docker.sock", "/var/run/docker.sock"}

// ErrNotFound is a container or service Docker does not know (removed).
var ErrNotFound = errors.New("not found")

// ErrNotManager is a swarm request on a node that is not a swarm manager.
var ErrNotManager = errors.New("not a swarm manager")

// maxBody bounds any answer read from the daemon.
const maxBody = 16 << 20

// Client talks to one Docker daemon.
type Client struct {
	// Root prefixes every path (tests use a temporary directory).
	Root    string
	Timeout time.Duration
}

// Socket returns the first API socket found, or "".
func (c Client) Socket() string {
	for _, p := range Sockets {
		full := filepath.Join(c.root(), p)
		if fi, err := os.Stat(full); err == nil && fi.Mode()&os.ModeSocket != 0 {
			return full
		}
	}
	return ""
}

func (c Client) root() string {
	if c.Root == "" {
		return "/"
	}
	return c.Root
}

// Summary is one entry of the container list.
type Summary struct {
	ID     string            `json:"Id"`
	Names  []string          `json:"Names"`
	Image  string            `json:"Image"`
	State  string            `json:"State"`
	Labels map[string]string `json:"Labels"`
}

// Name is the container's name without Docker's leading slash.
func (s Summary) Name() string {
	if len(s.Names) == 0 {
		return ""
	}
	return strings.TrimPrefix(s.Names[0], "/")
}

// Container is the part of a container inspect the agent uses.
type Container struct {
	ID           string `json:"Id"`
	Name         string `json:"Name"`
	RestartCount int    `json:"RestartCount"`
	State        struct {
		Status     string    `json:"Status"` // created, running, paused, restarting, removing, exited, dead
		Pid        int       `json:"Pid"`
		ExitCode   int       `json:"ExitCode"`
		FinishedAt time.Time `json:"FinishedAt"`
		Health     *struct {
			Status string `json:"Status"` // starting, healthy, unhealthy
		} `json:"Health"`
	} `json:"State"`
	Config struct {
		Image  string            `json:"Image"`
		Labels map[string]string `json:"Labels"`
	} `json:"Config"`
	HostConfig struct {
		RestartPolicy struct {
			Name string `json:"Name"` // "", no, always, unless-stopped, on-failure
		} `json:"RestartPolicy"`
	} `json:"HostConfig"`
}

// Health is the container's health check status, "" when it has none.
func (c Container) Health() string {
	if c.State.Health == nil {
		return ""
	}
	return c.State.Health.Status
}

// Service is a swarm service with its task counts.
type Service struct {
	ID   string `json:"ID"`
	Spec struct {
		Name   string            `json:"Name"`
		Labels map[string]string `json:"Labels"`
	} `json:"Spec"`
	ServiceStatus *struct {
		RunningTasks uint64 `json:"RunningTasks"`
		DesiredTasks uint64 `json:"DesiredTasks"`
	} `json:"ServiceStatus"`
}

// Tasks returns running and desired tasks; ok is false when Docker did not
// report them (API before 1.41).
func (s Service) Tasks() (running, desired uint64, ok bool) {
	if s.ServiceStatus == nil {
		return 0, 0, false
	}
	return s.ServiceStatus.RunningTasks, s.ServiceStatus.DesiredTasks, true
}

// Containers lists every container, stopped ones included.
func (c Client) Containers(ctx context.Context) ([]Summary, error) {
	var out []Summary
	return out, c.get(ctx, "/containers/json?all=1", &out)
}

// Inspect returns one container by ID or name.
func (c Client) Inspect(ctx context.Context, id string) (Container, error) {
	var out Container
	return out, c.get(ctx, "/containers/"+url.PathEscape(id)+"/json", &out)
}

// Services lists swarm services with their task counts. It returns
// ErrNotManager on a node that is not a swarm manager.
func (c Client) Services(ctx context.Context) ([]Service, error) {
	var out []Service
	return out, c.get(ctx, "/services?status=true", &out)
}

// RootDir returns Docker's data directory.
func (c Client) RootDir(ctx context.Context) (string, error) {
	var info struct {
		DockerRootDir string `json:"DockerRootDir"`
	}
	if err := c.get(ctx, "/info", &info); err != nil {
		return "", err
	}
	return info.DockerRootDir, nil
}

// PidFiles are where dockerd writes its PID when it starts.
var PidFiles = []string{"/run/docker.pid", "/var/run/docker.pid"}

// RestartWindow is how long around the daemon's start a container stop is
// taken as the daemon's own (crash recovery) rather than a user's.
var RestartWindow = struct{ Before, After time.Duration }{2 * time.Minute, time.Minute}

// DaemonStarted returns when the running daemon started: the time of the PID
// file it writes at start. Zero when unknown.
func (c Client) DaemonStarted() time.Time {
	for _, p := range PidFiles {
		if fi, err := os.Stat(filepath.Join(c.root(), p)); err == nil {
			return fi.ModTime()
		}
	}
	return time.Time{}
}

// StoppedByHand reports whether a user stopped the container (docker stop,
// compose stop), so Docker does not restart it whatever its policy. It reads
// Docker's own record, which the API does not expose, from the container's
// config.v2.json; false when that cannot be read.
//
// Docker 29 also sets that record on "unless-stopped" containers it stops
// itself while recovering from a crash, and then leaves them stopped. A stop
// recorded around the current daemon's start is therefore not taken as the
// user's.
func (c Client) StoppedByHand(rootDir string, in Container) bool {
	if rootDir == "" || in.ID == "" || strings.ContainsAny(in.ID, "/.") {
		return false
	}
	f, err := os.Open(filepath.Join(c.root(), rootDir, "containers", in.ID, "config.v2.json"))
	if err != nil {
		return false
	}
	defer f.Close()
	var cfg struct {
		HasBeenManuallyStopped bool `json:"HasBeenManuallyStopped"`
	}
	if json.NewDecoder(io.LimitReader(f, maxBody)).Decode(&cfg) != nil || !cfg.HasBeenManuallyStopped {
		return false
	}
	start, end := c.DaemonStarted(), in.State.FinishedAt
	if start.IsZero() || end.IsZero() {
		return true
	}
	return end.Before(start.Add(-RestartWindow.Before)) || end.After(start.Add(RestartWindow.After))
}

func (c Client) get(ctx context.Context, path string, into any) error {
	sock := c.Socket()
	if sock == "" {
		return errors.New("docker socket not found")
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", sock)
		},
		DisableKeepAlives: true,
	}
	defer tr.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://docker"+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", brand.Name+"-agent")
	resp, err := (&http.Client{Transport: tr}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body := io.LimitReader(resp.Body, maxBody)
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return ErrNotFound
	case resp.StatusCode == http.StatusServiceUnavailable && strings.HasPrefix(path, "/services"):
		return ErrNotManager
	case resp.StatusCode != http.StatusOK:
		msg, _ := io.ReadAll(io.LimitReader(body, 512))
		return fmt.Errorf("docker %s: %s: %s", path, resp.Status, strings.TrimSpace(string(msg)))
	}
	return json.NewDecoder(body).Decode(into)
}
