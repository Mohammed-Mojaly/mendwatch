// Package containers finds the Docker containers and swarm services Docker is
// meant to keep running. They are watched only: every one is protected, so
// the agent never starts, stops or restarts it.
package containers

import (
	"errors"
	"sort"
	"strings"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/detector"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/docker"
)

const name = "docker"

// MaxEach bounds the containers, and separately the swarm services, watched.
const MaxEach = 500

// Detector lists containers through Docker's API socket.
type Detector struct{}

func New() Detector { return Detector{} }

func (Detector) Name() string { return name }

// Detect matches when Docker's API socket exists.
func (Detector) Detect(env detector.Env) bool { return client(env).Socket() != "" }

func client(env detector.Env) docker.Client { return docker.Client{Root: env.Root} }

// Watched reports whether Docker itself means to keep the container running:
// it has a restart policy, is not a swarm task (its service is watched
// instead), was not stopped by hand, and is not an on-failure container that
// finished with 0.
func Watched(c docker.Container, stoppedByHand bool) bool {
	if c.Config.Labels["com.docker.swarm.task.id"] != "" {
		return false
	}
	switch c.HostConfig.RestartPolicy.Name {
	case "always", "unless-stopped":
	case "on-failure":
		if c.State.Status == "exited" && c.State.ExitCode == 0 {
			return false
		}
	default:
		return false
	}
	return c.State.Status == "running" || !stoppedByHand
}

func (Detector) Services(env detector.Env) ([]detector.Service, error) {
	c := client(env)
	ctx := env.Context()
	list, err := c.Containers(ctx)
	if err != nil {
		return nil, err
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name() < list[j].Name() })
	rootDir, err := c.RootDir(ctx)
	if err != nil {
		env.Logger().Debug("docker root dir unknown", "err", err)
	}
	var out []detector.Service
	n := 0
	for _, s := range list {
		if s.Labels["com.docker.swarm.task.id"] != "" || n >= MaxEach {
			continue
		}
		in, err := c.Inspect(ctx, s.ID)
		if err != nil {
			env.Logger().Debug("cannot inspect container", "id", s.ID, "err", err)
			continue
		}
		if !Watched(in, c.StoppedByHand(rootDir, in)) {
			continue
		}
		n++
		cname := strings.TrimPrefix(in.Name, "/")
		out = append(out, detector.Service{
			ID: "docker:" + cname, Name: cname, Kind: detector.KindContainer, Version: tag(in.Config.Image),
			Detector: name, Protected: true, Container: in.ID, MainPID: in.State.Pid,
		})
	}

	svcs, err := c.Services(ctx)
	if err != nil && !errors.Is(err, docker.ErrNotManager) {
		env.Logger().Warn("cannot list swarm services", "err", err)
	}
	sort.Slice(svcs, func(i, j int) bool { return svcs[i].Spec.Name < svcs[j].Spec.Name })
	n = 0
	for _, s := range svcs {
		if _, desired, ok := s.Tasks(); !ok || desired == 0 || n >= MaxEach {
			continue
		}
		n++
		out = append(out, detector.Service{
			ID: "swarm:" + s.Spec.Name, Name: s.Spec.Name, Kind: detector.KindSwarm,
			Detector: name, Protected: true, Swarm: s.ID,
		})
	}
	return out, nil
}

// tag returns an image reference's tag: "1.27-alpine" for "nginx:1.27-alpine",
// "" for an untagged or digest-pinned image.
func tag(image string) string {
	if strings.Contains(image, "@") {
		return ""
	}
	i := strings.LastIndexByte(image, ':')
	if i < 0 || strings.Contains(image[i:], "/") || len(image)-i > 129 {
		return ""
	}
	return image[i+1:]
}
