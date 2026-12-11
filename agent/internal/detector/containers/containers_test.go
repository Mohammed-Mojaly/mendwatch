package containers

import (
	"slices"
	"testing"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/detector"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/docker"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/runner"
)

func TestServices(t *testing.T) {
	root := t.TempDir()
	env := detector.Env{Root: root, Runner: runner.NewFake()}
	if New().Detect(env) {
		t.Fatal("detected without a docker socket")
	}
	f := docker.NewFake(t, root)
	if !New().Detect(env) {
		t.Fatal("docker socket not detected")
	}
	put := func(c docker.Container, byHand bool) { f.Put(c, byHand) }
	put(docker.NewContainer("c1", "coolify", "running", "always"), false)
	put(docker.NewContainer("c2", "web", "exited", "unless-stopped"), false)          // died: watched
	put(docker.NewContainer("c3", "stopped-by-me", "exited", "unless-stopped"), true) // docker stop
	put(docker.NewContainer("c4", "one-off", "exited", "no"), false)
	put(docker.NewContainer("c5", "helper", "running", ""), false)
	job := docker.NewContainer("c6", "job", "exited", "on-failure")
	put(job, false) // finished with 0
	failed := docker.NewContainer("c7", "failed-job", "exited", "on-failure")
	failed.State.ExitCode = 2
	put(failed, false)
	task := docker.NewContainer("c8", "dokploy.1.abc", "exited", "always")
	task.Config.Labels = map[string]string{"com.docker.swarm.task.id": "abc"}
	put(task, false)
	byHandRunning := docker.NewContainer("c9", "restarted-by-me", "running", "always")
	put(byHandRunning, true)

	svcs, err := New().Services(env)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, s := range svcs {
		ids = append(ids, s.ID)
		if !s.Protected || s.Detector != "docker" || len(s.RestartCmd) != 0 {
			t.Errorf("%s must be protected, detector docker, no commands: %+v", s.ID, s)
		}
	}
	want := []string{"docker:coolify", "docker:failed-job", "docker:restarted-by-me", "docker:web"}
	if !slices.Equal(ids, want) {
		t.Fatalf("watched %v want %v", ids, want)
	}
	if svcs[0].Kind != detector.KindContainer || svcs[0].Container != "c1" || svcs[0].MainPID != 4000 || svcs[0].Version != "1.27-alpine" {
		t.Fatalf("container service %+v", svcs[0])
	}

	f.SetServices([]docker.Service{docker.NewService("s1", "dokploy", 1, 1), docker.NewService("s2", "scaled-down", 0, 0)})
	svcs, _ = New().Services(env)
	last := svcs[len(svcs)-1]
	if len(svcs) != 5 || last.ID != "swarm:dokploy" || last.Kind != detector.KindSwarm || last.Swarm != "s1" || !last.Protected {
		t.Fatalf("swarm services %+v", svcs)
	}
}

func TestTag(t *testing.T) {
	for in, want := range map[string]string{
		"nginx:1.27-alpine":                 "1.27-alpine",
		"ghcr.io/coollabsio/coolify:4.7.10": "4.7.10",
		"localhost:5000/app":                "",
		"redis":                             "",
		"postgres@sha256:0123":              "",
		"localhost:5000/app:v2":             "v2",
	} {
		if got := tag(in); got != want {
			t.Errorf("tag(%q) = %q want %q", in, got, want)
		}
	}
}
