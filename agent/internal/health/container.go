package health

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/detector"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/docker"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
)

// Reasons for a container or swarm service that is no longer worth
// watching: the next scan drops it, and the agent brings that scan forward.
const (
	ReasonRemoved       = "removed"
	ReasonStoppedByHand = "stopped by hand"
	ReasonFinished      = "finished"
	ReasonScaledToZero  = "scaled to zero"
)

// dockerState is what one check learns from Docker once, for all containers.
type dockerState struct {
	client  docker.Client
	rootDir func() string
	swarm   func() (map[string]docker.Service, error)
}

// dockerTimeout bounds each request to Docker; tests shorten it.
var dockerTimeout = 5 * time.Second

func (c *Checker) newDockerState(ctx context.Context) *dockerState {
	d := &dockerState{client: docker.Client{Root: c.Root, Timeout: dockerTimeout}}
	d.rootDir = sync.OnceValue(func() string {
		dir, _ := d.client.RootDir(ctx)
		return dir
	})
	d.swarm = sync.OnceValues(func() (map[string]docker.Service, error) {
		list, err := d.client.Services(ctx)
		if err != nil {
			return nil, err
		}
		out := make(map[string]docker.Service, len(list))
		for _, s := range list {
			out[s.ID] = s
		}
		return out, nil
	})
	return d
}

// container reports a watched container from Docker's inspect. Docker's own
// restart policy and the user decide its life: the agent only reports.
func (d *dockerState) container(ctx context.Context, s detector.Service) Result {
	r := Result{ID: s.ID, State: protocol.StateUnknown, Restarts: -1}
	in, err := d.client.Inspect(ctx, s.Container)
	switch {
	case errors.Is(err, docker.ErrNotFound):
		r.Reason, r.Gone = ReasonRemoved, true
		return r
	case err != nil:
		r.Reason = "docker not answering: " + err.Error()
		return r
	}
	r.Restarts = in.RestartCount
	st := in.State
	switch st.Status {
	case "running":
		r.PID = st.Pid
		if in.Health() == "unhealthy" {
			r.State, r.Reason = protocol.StateDegraded, "unhealthy"
		} else {
			r.State = protocol.StateRunning
		}
	case "restarting":
		r.State, r.Reason = protocol.StateStopped, fmt.Sprintf("restarting (exit code %d)", st.ExitCode)
	case "exited", "dead":
		switch {
		case d.client.StoppedByHand(d.rootDir(), in):
			r.Reason, r.Gone = ReasonStoppedByHand, true
		case in.HostConfig.RestartPolicy.Name == "on-failure" && st.ExitCode == 0:
			r.Reason, r.Gone = ReasonFinished, true
		default:
			r.State, r.Reason = protocol.StateStopped, fmt.Sprintf("%s (exit code %d)", st.Status, st.ExitCode)
		}
	default: // paused, created, removing
		r.Reason = st.Status
	}
	return r
}

// swarmService reports a swarm service from its running and desired tasks.
func (d *dockerState) swarmService(s detector.Service) Result {
	r := Result{ID: s.ID, State: protocol.StateUnknown, Restarts: -1}
	all, err := d.swarm()
	if err != nil {
		r.Reason = "docker not answering: " + err.Error()
		return r
	}
	svc, ok := all[s.Swarm]
	if !ok {
		r.Reason, r.Gone = ReasonRemoved, true
		return r
	}
	running, desired, ok := svc.Tasks()
	switch {
	case !ok:
		r.Reason = "task counts not reported"
	case desired == 0:
		r.Reason, r.Gone = ReasonScaledToZero, true
	case running >= desired:
		r.State = protocol.StateRunning
	case running == 0:
		r.State, r.Reason = protocol.StateStopped, fmt.Sprintf("0 of %d tasks running", desired)
	default:
		r.State, r.Reason = protocol.StateDegraded, fmt.Sprintf("%d of %d tasks running", running, desired)
	}
	return r
}
