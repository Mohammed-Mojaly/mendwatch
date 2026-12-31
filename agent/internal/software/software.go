// Package software lists what is installed on a server so the hub can compare
// it with published vulnerabilities: the distribution's packages, programs
// installed outside it (aaPanel, vendor repositories) and the libraries of the
// projects it hosts. It only reads files, plus "rpm -qa" on RPM systems, and
// leaves out packages that do not come from a public registry.
package software

import (
	"context"
	"io"
	"log/slog"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/procfs"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/runner"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/sysinfo"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
)

// Scanner reads installed software. Not safe for concurrent use.
type Scanner struct {
	Root   string
	Runner runner.Runner
	Log    *slog.Logger
	// WalkInterval is how often project directories are searched for new
	// projects; known projects are checked on every Scan.
	WalkInterval time.Duration
	// Now is replaced in tests.
	Now func() time.Time

	projects []project
	walked   time.Time
	stamps   map[string]stamp
	last     []protocol.ComponentTarget
}

// stamp tells whether a file changed without reading it again.
type stamp struct {
	mod  int64
	size int64
}

const defaultWalk = time.Hour

// Scan returns every target; changed is false when no source file changed.
func (s *Scanner) Scan(ctx context.Context) ([]protocol.ComponentTarget, bool) {
	if s.Log == nil {
		s.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if s.WalkInterval <= 0 {
		s.WalkInterval = defaultWalk
	}
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	fs := procfs.FS{Root: s.Root}
	if s.walked.IsZero() || now().Sub(s.walked) >= s.WalkInterval {
		s.projects, s.walked = findProjects(ctx, fs), now()
	}

	stamps := map[string]stamp{}
	for _, p := range s.sources(fs) {
		if fi, err := os.Stat(fs.Path(p)); err == nil {
			stamps[p] = stamp{fi.ModTime().UnixNano(), fi.Size()}
		}
	}
	if s.last != nil && equalStamps(stamps, s.stamps) {
		return s.last, false
	}

	rel, _ := fs.ReadFile("/etc/os-release")
	if len(rel) == 0 {
		rel, _ = fs.ReadFile("/usr/lib/os-release")
	}
	osr := sysinfo.ParseOSRelease(string(rel))
	system, programs := systemPackages(ctx, fs, s.Runner, osr)
	targets := []protocol.ComponentTarget{}
	if len(system.Components) > 0 {
		targets = append(targets, system)
	}
	targets = append(targets, programs...)
	targets = append(targets, panelPrograms(fs)...)
	for _, p := range s.projects {
		if t, ok := p.read(fs); ok {
			targets = append(targets, t)
		}
	}
	if ctx.Err() != nil {
		return nil, false
	}
	targets = tidy(targets)
	if len(targets) > protocol.MaxTargets {
		s.Log.Warn("too many software targets, reporting the first ones", "found", len(targets), "limit", protocol.MaxTargets)
		targets = targets[:protocol.MaxTargets]
	}
	s.stamps, s.last = stamps, targets
	return targets, true
}

// sources lists the files whose change means the software may have changed.
func (s *Scanner) sources(fs procfs.FS) []string {
	out := []string{
		"/etc/os-release", "/var/lib/dpkg/status", "/proc/sys/kernel/osrelease",
		"/var/lib/rpm/rpmdb.sqlite", "/var/lib/rpm/Packages", "/usr/lib/sysimage/rpm/rpmdb.sqlite",
	}
	out = append(out, panelVersionFiles(fs)...)
	for _, p := range s.projects {
		out = append(out, p.files()...)
	}
	return out
}

func equalStamps(a, b map[string]stamp) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}

// tidy sorts components, drops duplicates and unusable entries, and keeps the
// first target of each key.
func tidy(targets []protocol.ComponentTarget) []protocol.ComponentTarget {
	seen := map[string]bool{}
	out := targets[:0]
	for _, t := range targets {
		t.Key, t.Name, t.Path = clip(t.Key), clip(t.Name), clip(t.Path)
		if seen[t.Key] {
			continue
		}
		seen[t.Key] = true
		kept := t.Components[:0]
		for _, c := range t.Components {
			if c.Name != "" && c.Version != "" && len(c.Name) <= protocol.MaxString && len(c.Version) <= protocol.MaxString {
				kept = append(kept, c)
			}
		}
		slices.SortFunc(kept, func(a, b protocol.Component) int {
			if c := strings.Compare(a.Ecosystem, b.Ecosystem); c != 0 {
				return c
			}
			if c := strings.Compare(a.Name, b.Name); c != 0 {
				return c
			}
			return strings.Compare(a.Version, b.Version)
		})
		kept = slices.Compact(kept)
		t.Components = kept[:min(len(kept), protocol.MaxComponents)]
		if len(t.Components) > 0 {
			out = append(out, t)
		}
	}
	return out
}

func clip(s string) string {
	s = strings.ToValidUTF8(s, "")
	if len(s) > protocol.MaxString {
		return strings.ToValidUTF8(s[:protocol.MaxString], "")
	}
	return s
}
