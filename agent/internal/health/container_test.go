package health

import (
	"context"
	"testing"
	"time"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/detector"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/docker"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/runner"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
)

func TestContainers(t *testing.T) {
	root := t.TempDir()
	f := docker.NewFake(t, root)
	restarted := docker.NewContainer("c1", "app", "running", "always")
	restarted.RestartCount = 4
	f.Put(restarted, false)
	f.Put(docker.WithHealth(docker.NewContainer("c2", "db", "running", "always"), "unhealthy"), false)
	f.Put(docker.WithHealth(docker.NewContainer("c3", "cache", "running", "always"), "starting"), false)
	looping := docker.NewContainer("c4", "worker", "restarting", "always")
	looping.State.ExitCode = 1
	f.Put(looping, false)
	f.Put(docker.NewContainer("c5", "web", "exited", "unless-stopped"), false)
	f.Put(docker.NewContainer("c6", "admin", "exited", "unless-stopped"), true)
	f.Put(docker.NewContainer("c7", "job", "exited", "on-failure"), false)
	f.Put(docker.NewContainer("c8", "paused", "paused", "always"), false)
	f.SetServices([]docker.Service{
		docker.NewService("s1", "api", 2, 2), docker.NewService("s2", "half", 1, 2),
		docker.NewService("s3", "none", 0, 1), docker.NewService("s4", "zero", 0, 0),
	})

	svcs := []detector.Service{
		{ID: "docker:app", Container: "c1"}, {ID: "docker:db", Container: "c2"}, {ID: "docker:cache", Container: "c3"},
		{ID: "docker:worker", Container: "c4"}, {ID: "docker:web", Container: "c5"}, {ID: "docker:admin", Container: "c6"},
		{ID: "docker:job", Container: "c7"}, {ID: "docker:paused", Container: "c8"}, {ID: "docker:gone", Container: "c9"},
		{ID: "swarm:api", Swarm: "s1"}, {ID: "swarm:half", Swarm: "s2"}, {ID: "swarm:none", Swarm: "s3"},
		{ID: "swarm:zero", Swarm: "s4"}, {ID: "swarm:gone", Swarm: "s5"},
	}
	for i := range svcs {
		svcs[i].Protected = true
	}
	c := &Checker{Root: root, Runner: runner.NewFake()}
	got := c.Check(context.Background(), svcs)
	want := map[string]struct {
		state, reason string
		gone          bool
	}{
		"docker:app":    {protocol.StateRunning, "", false},
		"docker:db":     {protocol.StateDegraded, "unhealthy", false},
		"docker:cache":  {protocol.StateRunning, "", false},
		"docker:worker": {protocol.StateStopped, "restarting (exit code 1)", false},
		"docker:web":    {protocol.StateStopped, "exited (exit code 0)", false},
		"docker:admin":  {protocol.StateUnknown, ReasonStoppedByHand, true},
		"docker:job":    {protocol.StateUnknown, ReasonFinished, true},
		"docker:paused": {protocol.StateUnknown, "paused", false},
		"docker:gone":   {protocol.StateUnknown, ReasonRemoved, true},
		"swarm:api":     {protocol.StateRunning, "", false},
		"swarm:half":    {protocol.StateDegraded, "1 of 2 tasks running", false},
		"swarm:none":    {protocol.StateStopped, "0 of 1 tasks running", false},
		"swarm:zero":    {protocol.StateUnknown, ReasonScaledToZero, true},
		"swarm:gone":    {protocol.StateUnknown, ReasonRemoved, true},
	}
	for id, w := range want {
		r := got[id]
		if r.State != w.state || r.Reason != w.reason || r.Gone != w.gone {
			t.Errorf("%s: %s %q gone=%v, want %s %q gone=%v", id, r.State, r.Reason, r.Gone, w.state, w.reason, w.gone)
		}
	}
	if r := got["docker:app"]; r.PID != 4000 || r.Restarts != 4 {
		t.Errorf("app pid %d restarts %d", r.PID, r.Restarts)
	}
	if r := got["swarm:api"]; r.Restarts != -1 {
		t.Errorf("swarm restarts %d, want unknown", r.Restarts)
	}

	// A frozen or stopped daemon leaves containers unknown: the daemon's own
	// checks report it, not one alert per container.
	f.Freeze()
	c.Root = root
	dockerTimeoutForTest(t)
	got = c.Check(context.Background(), svcs[:1])
	if r := got["docker:app"]; r.State != protocol.StateUnknown || r.Gone {
		t.Errorf("frozen daemon: %+v", r)
	}
}

func dockerTimeoutForTest(t *testing.T) {
	old := dockerTimeout
	dockerTimeout = 200 * time.Millisecond
	t.Cleanup(func() { dockerTimeout = old })
}
