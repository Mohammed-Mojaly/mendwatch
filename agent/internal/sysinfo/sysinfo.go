// Package sysinfo describes the host: OS, kernel, systemd version, machine ID.
package sysinfo

import (
	"bufio"
	"context"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/procfs"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/runner"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/systemd"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
)

// OS reads /etc/os-release, the kernel release and the systemd version.
func OS(ctx context.Context, fs procfs.FS, r runner.Runner) protocol.OSInfo {
	info := protocol.OSInfo{Arch: runtime.GOARCH}
	b, err := fs.ReadFile("/etc/os-release")
	if err != nil {
		b, _ = fs.ReadFile("/usr/lib/os-release")
	}
	rel := ParseOSRelease(string(b))
	info.ID, info.Name, info.Version, info.PrettyName = rel["ID"], rel["NAME"], rel["VERSION_ID"], rel["PRETTY_NAME"]
	if k, err := fs.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
		info.Kernel = strings.TrimSpace(string(k))
	}
	if r != nil {
		if res := r.Run(ctx, 5*time.Second, "systemctl", "--version"); res.OK() {
			info.SystemdVersion = systemd.ParseVersion(res.Output)
		}
	}
	return info
}

// ParseOSRelease parses KEY=value lines, unquoting values.
func ParseOSRelease(s string) map[string]string {
	out := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(s))
	for sc.Scan() {
		k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), "=")
		if !ok || strings.HasPrefix(k, "#") {
			continue
		}
		if u, err := strconv.Unquote(v); err == nil {
			v = u
		} else {
			v = strings.Trim(v, `'"`)
		}
		out[k] = v
	}
	return out
}

// MachineID returns /etc/machine-id (or the dbus copy).
func MachineID(fs procfs.FS) string {
	for _, p := range []string{"/etc/machine-id", "/var/lib/dbus/machine-id"} {
		if b, err := fs.ReadFile(p); err == nil {
			if id := strings.TrimSpace(string(b)); id != "" {
				return id
			}
		}
	}
	return ""
}

// Hostname returns the host name.
func Hostname() string {
	h, err := os.Hostname()
	if err != nil || h == "" {
		return "unknown"
	}
	return h
}

// BootTime reads btime from /proc/stat.
func BootTime(fs procfs.FS) time.Time {
	b, err := fs.ReadFile("/proc/stat")
	if err != nil {
		return time.Time{}
	}
	sc := bufio.NewScanner(strings.NewReader(string(b)))
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), "btime "); ok {
			if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil {
				return time.Unix(n, 0).UTC()
			}
		}
	}
	return time.Time{}
}
