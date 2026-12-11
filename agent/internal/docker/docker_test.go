package docker

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestClient(t *testing.T) {
	root := t.TempDir()
	c := Client{Root: root}
	if c.Socket() != "" {
		t.Fatal("socket found before the daemon started")
	}
	f := NewFake(t, root)
	f.Put(WithHealth(NewContainer("aaa", "web", "running", "always"), "unhealthy"), false)
	f.Put(NewContainer("bbb", "worker", "exited", "unless-stopped"), true)
	ctx := context.Background()

	list, err := c.Containers(ctx)
	if err != nil || len(list) != 2 {
		t.Fatalf("containers %v %v", list, err)
	}
	web, err := c.Inspect(ctx, "aaa")
	if err != nil || web.Health() != "unhealthy" || web.State.Pid != 4000 || web.HostConfig.RestartPolicy.Name != "always" {
		t.Fatalf("inspect %+v %v", web, err)
	}
	if _, err := c.Inspect(ctx, "gone"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing container: %v", err)
	}
	if _, err := c.Services(ctx); !errors.Is(err, ErrNotManager) {
		t.Fatalf("services on a worker: %v", err)
	}
	f.SetServices([]Service{NewService("s1", "api", 1, 2)})
	svcs, err := c.Services(ctx)
	if r, d, ok := svcs[0].Tasks(); err != nil || !ok || r != 1 || d != 2 {
		t.Fatalf("services %+v %v", svcs, err)
	}

	dir, err := c.RootDir(ctx)
	if err != nil || dir != "/var/lib/docker" {
		t.Fatalf("root dir %q %v", dir, err)
	}
	worker, _ := c.Inspect(ctx, "bbb")
	if !c.StoppedByHand(dir, worker) || c.StoppedByHand(dir, web) {
		t.Fatal("stopped-by-hand flag")
	}
	bad := worker
	bad.ID = "../bbb"
	if c.StoppedByHand(dir, bad) {
		t.Fatal("a path in the id was followed")
	}

	// Docker 29 marks "unless-stopped" containers stopped by hand when it
	// stops them itself while recovering from a crash: a stop just around
	// the daemon's start is not the user's.
	f.Restarted(time.Now().Add(-10 * time.Second))
	worker.State.FinishedAt = time.Now().Add(-9 * time.Second)
	if c.StoppedByHand(dir, worker) {
		t.Fatal("a container stopped by the daemon's restart counted as stopped by hand")
	}
	worker.State.FinishedAt = time.Now().Add(-3 * time.Hour)
	if !c.StoppedByHand(dir, worker) {
		t.Fatal("a container stopped by hand long before the restart must stay so")
	}
	f.Restarted(time.Now().Add(-time.Hour))
	worker.State.FinishedAt = time.Now().Add(-5 * time.Minute)
	if !c.StoppedByHand(dir, worker) {
		t.Fatal("a container stopped by hand while the daemon ran must stay so")
	}

	f.Freeze()
	c.Timeout = 200 * time.Millisecond
	start := time.Now()
	if _, err := c.Containers(ctx); err == nil || time.Since(start) > 2*time.Second {
		t.Fatalf("a frozen daemon must time out: %v after %s", err, time.Since(start))
	}
}
