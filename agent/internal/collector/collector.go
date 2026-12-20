// Package collector samples server metrics (CPU, load, memory, swap, disks,
// network, uptime) and per-service CPU and memory from /proc below a root.
package collector

import (
	"bufio"
	"cmp"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/procfs"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
)

// userHZ is the unit of CPU times in /proc; it is 100 on every Linux ABI the agent targets.
const userHZ = 100

const maxDisks, maxIfaces = 64, 64

// Usage is the space and inode usage of one filesystem.
type Usage struct {
	Total, Used, Avail uint64
	Inodes, InodesFree uint64
}

// ServiceProc names the main PID of a service; its process tree is measured.
type ServiceProc struct {
	ID  string
	PID int
}

// Collector keeps the previous counters needed to compute rates.
type Collector struct {
	FS       procfs.FS
	Statfs   func(path string) (Usage, error)
	PageSize uint64

	prevAt   time.Time
	prevCPU  cpuTimes
	prevDisk map[string]ioCounters
	prevNet  map[string]ioCounters
	prevSvc  map[string]svcCounter
	prevProc map[int]procCounter
}

type procCounter struct {
	comm  string
	ticks uint64
}

// topEach is how many groups are kept by memory and how many more by CPU.
const topEach = protocol.MaxTopProcesses / 2

type cpuTimes struct{ total, idle uint64 }

type ioCounters struct{ a, b uint64 }

type svcCounter struct {
	pid   int
	ticks uint64
}

// New returns a collector for the filesystem at root ("/" for the real system).
func New(root string) *Collector {
	return &Collector{FS: procfs.FS{Root: root}, Statfs: statfs, PageSize: uint64(os.Getpagesize())}
}

func statfs(p string) (Usage, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(p, &st); err != nil {
		return Usage{}, err
	}
	bs := uint64(st.Bsize)
	return Usage{
		Total:      st.Blocks * bs,
		Used:       (st.Blocks - st.Bfree) * bs,
		Avail:      st.Bavail * bs,
		Inodes:     st.Files,
		InodesFree: st.Ffree,
	}, nil
}

// Sample takes one measurement. Rates are computed against the previous
// call, so the first sample reports zero I/O and CPU since boot.
func (c *Collector) Sample(now time.Time, svcs []ServiceProc) protocol.ServerSample {
	s := protocol.ServerSample{TS: now.UTC()}
	dt := now.Sub(c.prevAt).Seconds()
	first := c.prevAt.IsZero() || dt <= 0

	if cpu, err := c.cpu(); err == nil {
		dTotal, dIdle := cpu.total-c.prevCPU.total, cpu.idle-c.prevCPU.idle
		if cpu.total < c.prevCPU.total || cpu.idle < c.prevCPU.idle {
			dTotal, dIdle = cpu.total, cpu.idle
		}
		if dTotal > 0 {
			s.CPUPercent = round(float64(dTotal-dIdle) / float64(dTotal) * 100)
		}
		c.prevCPU = cpu
	}
	c.load(&s)
	c.memory(&s)
	if b, err := c.FS.ReadFile("/proc/uptime"); err == nil {
		if f := strings.Fields(string(b)); len(f) > 0 {
			up, _ := strconv.ParseFloat(f[0], 64)
			s.UptimeSeconds = uint64(up)
		}
	}

	diskIO := c.diskstats()
	s.Disks = c.disks(diskIO, first, dt)
	c.prevDisk = diskIO

	netIO := c.netdev()
	for name, cur := range netIO {
		n := protocol.NetSample{Iface: name}
		if prev, ok := c.prevNet[name]; ok && !first {
			n.RxBps, n.TxBps = rate(cur.a, prev.a, dt), rate(cur.b, prev.b, dt)
		}
		s.Net = append(s.Net, n)
	}
	sort.Slice(s.Net, func(i, j int) bool { return s.Net[i].Iface < s.Net[j].Iface })
	if len(s.Net) > maxIfaces {
		s.Net = s.Net[:maxIfaces]
	}
	c.prevNet = netIO

	procs, _ := c.FS.Processes()
	s.Services = c.services(procs, svcs, first, dt)
	s.Top = c.top(procs, svcs, first, dt)
	c.prevAt = now
	return s
}

func (c *Collector) cpu() (cpuTimes, error) {
	b, err := c.FS.ReadFile("/proc/stat")
	if err != nil {
		return cpuTimes{}, err
	}
	line, _, _ := strings.Cut(string(b), "\n")
	f := strings.Fields(line)
	if len(f) < 5 || f[0] != "cpu" {
		return cpuTimes{}, os.ErrInvalid
	}
	var t cpuTimes
	// user nice system idle iowait irq softirq steal; guest time is already in user.
	for i := 1; i < len(f) && i <= 8; i++ {
		v, _ := strconv.ParseUint(f[i], 10, 64)
		t.total += v
		if i == 4 || i == 5 {
			t.idle += v
		}
	}
	return t, nil
}

func (c *Collector) load(s *protocol.ServerSample) {
	b, err := c.FS.ReadFile("/proc/loadavg")
	if err != nil {
		return
	}
	f := strings.Fields(string(b))
	if len(f) < 3 {
		return
	}
	s.Load1, _ = strconv.ParseFloat(f[0], 64)
	s.Load5, _ = strconv.ParseFloat(f[1], 64)
	s.Load15, _ = strconv.ParseFloat(f[2], 64)
}

func (c *Collector) memory(s *protocol.ServerSample) {
	b, err := c.FS.ReadFile("/proc/meminfo")
	if err != nil {
		return
	}
	m := map[string]uint64{}
	sc := bufio.NewScanner(strings.NewReader(string(b)))
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), ":")
		if !ok {
			continue
		}
		f := strings.Fields(v)
		if len(f) == 0 {
			continue
		}
		n, _ := strconv.ParseUint(f[0], 10, 64)
		m[k] = n * 1024
	}
	avail, ok := m["MemAvailable"]
	if !ok { // kernels before 3.14
		avail = m["MemFree"] + m["Buffers"] + m["Cached"]
	}
	s.MemTotalBytes = m["MemTotal"]
	if s.MemTotalBytes > avail {
		s.MemUsedBytes = s.MemTotalBytes - avail
	}
	s.MemPercent = pct(s.MemUsedBytes, s.MemTotalBytes)
	s.SwapTotal = m["SwapTotal"]
	if s.SwapTotal > m["SwapFree"] {
		s.SwapUsed = s.SwapTotal - m["SwapFree"]
	}
	s.SwapPercent = pct(s.SwapUsed, s.SwapTotal)
}

// realFS lists filesystem types backed by storage; everything else (tmpfs,
// overlay, proc, squashfs snaps, cgroups...) is skipped.
var realFS = map[string]bool{
	"ext2": true, "ext3": true, "ext4": true, "xfs": true, "btrfs": true, "zfs": true, "f2fs": true,
	"jfs": true, "reiserfs": true, "vfat": true, "exfat": true, "ntfs": true, "ntfs3": true,
	"fuseblk": true, "nfs": true, "nfs4": true, "cifs": true, "smb3": true,
}

type mount struct{ device, point, fstype string }

func (c *Collector) mounts() []mount {
	b, err := c.FS.ReadFile("/proc/mounts")
	if err != nil {
		return nil
	}
	var out []mount
	seen := map[string]bool{}
	sc := bufio.NewScanner(strings.NewReader(string(b)))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 3 || !realFS[f[2]] {
			continue
		}
		m := mount{device: unescape(f[0]), point: unescape(f[1]), fstype: f[2]}
		if strings.HasPrefix(m.point, "/snap/") || strings.HasPrefix(m.point, "/var/lib/docker/") {
			continue
		}
		// A bind-mounted file (/etc/hosts in a container) is not a disk.
		if info, err := os.Stat(c.FS.Path(m.point)); err == nil && !info.IsDir() {
			continue
		}
		out = append(out, m)
	}
	// Bind mounts and subvolumes repeat a device: keep its shortest mount point.
	sort.SliceStable(out, func(i, j int) bool { return len(out[i].point) < len(out[j].point) })
	var uniq []mount
	for _, m := range out {
		if seen[m.device] {
			continue
		}
		seen[m.device] = true
		uniq = append(uniq, m)
	}
	return uniq
}

// unescape decodes the octal escapes /proc/mounts uses for spaces and tabs.
func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func (c *Collector) disks(io map[string]ioCounters, first bool, dt float64) []protocol.DiskSample {
	var out []protocol.DiskSample
	for _, m := range c.mounts() {
		u, err := c.Statfs(c.FS.Path(m.point))
		if err != nil || u.Total == 0 {
			continue
		}
		d := protocol.DiskSample{Mount: m.point, Device: m.device, TotalBytes: u.Total, UsedBytes: u.Used}
		// Like df: used / (used + available to unprivileged users).
		d.Percent = pct(u.Used, u.Used+u.Avail)
		if u.Inodes > 0 {
			d.InodesPct = pct(u.Inodes-u.InodesFree, u.Inodes)
		}
		if dev := c.blockName(m.device); dev != "" && !first {
			if cur, ok := io[dev]; ok {
				if prev, ok := c.prevDisk[dev]; ok {
					d.ReadBps, d.WriteBps = rate(cur.a, prev.a, dt), rate(cur.b, prev.b, dt)
				}
			}
		}
		out = append(out, d)
		if len(out) == maxDisks {
			break
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Mount < out[j].Mount })
	return out
}

// blockName maps /dev/sda1 or /dev/mapper/vg-root to its /proc/diskstats name.
func (c *Collector) blockName(device string) string {
	if !strings.HasPrefix(device, "/dev/") {
		return ""
	}
	p := c.FS.Path(device)
	if real, err := filepath.EvalSymlinks(p); err == nil {
		p = real
	}
	return path.Base(p)
}

// diskstats returns bytes read and written per block device.
func (c *Collector) diskstats() map[string]ioCounters {
	out := map[string]ioCounters{}
	b, err := c.FS.ReadFile("/proc/diskstats")
	if err != nil {
		return out
	}
	sc := bufio.NewScanner(strings.NewReader(string(b)))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 10 {
			continue
		}
		r, _ := strconv.ParseUint(f[5], 10, 64)
		w, _ := strconv.ParseUint(f[9], 10, 64)
		out[f[2]] = ioCounters{a: r * 512, b: w * 512}
	}
	return out
}

// netdev returns bytes received and sent per interface, skipping loopback,
// container veths and Docker's bridges: their traffic is container traffic,
// counted again on the host's own interface, and Coolify or Dokploy add a
// bridge per network.
func (c *Collector) netdev() map[string]ioCounters {
	out := map[string]ioCounters{}
	b, err := c.FS.ReadFile("/proc/net/dev")
	if err != nil {
		return out
	}
	sc := bufio.NewScanner(strings.NewReader(string(b)))
	for sc.Scan() {
		name, rest, ok := strings.Cut(sc.Text(), ":")
		if !ok {
			continue
		}
		name = strings.TrimSpace(name)
		if name == "lo" || strings.HasPrefix(name, "veth") || dockerBridge(name) {
			continue
		}
		f := strings.Fields(rest)
		if len(f) < 9 {
			continue
		}
		rx, _ := strconv.ParseUint(f[0], 10, 64)
		tx, _ := strconv.ParseUint(f[8], 10, 64)
		out[name] = ioCounters{a: rx, b: tx}
	}
	return out
}

// dockerBridge reports Docker's own bridges: docker0, docker_gwbridge (swarm)
// and br-<network id prefix>.
func dockerBridge(name string) bool {
	if name == "docker0" || name == "docker_gwbridge" {
		return true
	}
	id, ok := strings.CutPrefix(name, "br-")
	if !ok || len(id) != 12 {
		return false
	}
	for _, r := range id {
		if !strings.ContainsRune("0123456789abcdef", r) {
			return false
		}
	}
	return true
}

func (c *Collector) services(procs map[int]procfs.Proc, svcs []ServiceProc, first bool, dt float64) []protocol.ServiceSample {
	next := map[string]svcCounter{}
	defer func() { c.prevSvc = next }()
	if len(svcs) == 0 {
		return nil
	}
	out := make([]protocol.ServiceSample, 0, len(svcs))
	for _, s := range svcs {
		ss := protocol.ServiceSample{ID: s.ID}
		if s.PID > 0 {
			var ticks, pages uint64
			for _, pid := range procfs.Tree(procs, s.PID) {
				ticks += procs[pid].CPUTicks
				pages += procs[pid].RSSPages
			}
			ss.MemoryBytes = pages * c.PageSize
			if prev, ok := c.prevSvc[s.ID]; ok && prev.pid == s.PID && !first && ticks >= prev.ticks {
				ss.CPUPercent = round(float64(ticks-prev.ticks) / userHZ / dt * 100)
			}
			next[s.ID] = svcCounter{pid: s.PID, ticks: ticks}
		}
		out = append(out, ss)
	}
	return out
}

// top groups every process by the service whose tree it belongs to, or else
// by command name, and keeps the groups using the most memory and the most CPU.
func (c *Collector) top(procs map[int]procfs.Proc, svcs []ServiceProc, first bool, dt float64) []protocol.ProcessGroup {
	next := make(map[int]procCounter, len(procs))
	defer func() { c.prevProc = next }()
	owner := map[int]string{}
	for _, s := range svcs {
		if s.PID > 0 {
			for _, pid := range procfs.Tree(procs, s.PID) {
				if _, taken := owner[pid]; !taken {
					owner[pid] = s.ID
				}
			}
		}
	}
	groups := map[string]*protocol.ProcessGroup{}
	for pid, p := range procs {
		next[pid] = procCounter{comm: p.Comm, ticks: p.CPUTicks}
		name, svc := commandName(p.Comm), owner[pid]
		key := "c:" + name
		if svc != "" {
			name, key = svc, "s:"+svc
		}
		g := groups[key]
		if g == nil {
			g = &protocol.ProcessGroup{Name: name, ServiceID: svc}
			groups[key] = g
		}
		g.Processes++
		g.MemoryBytes += p.RSSPages * c.PageSize
		if prev, ok := c.prevProc[pid]; ok && !first && prev.comm == p.Comm && p.CPUTicks >= prev.ticks {
			g.CPUPercent += float64(p.CPUTicks-prev.ticks) / userHZ / dt * 100
		}
	}
	all := make([]protocol.ProcessGroup, 0, len(groups))
	for _, g := range groups {
		g.CPUPercent = round(g.CPUPercent)
		all = append(all, *g)
	}
	byMem := func(a, b protocol.ProcessGroup) int {
		if a.MemoryBytes != b.MemoryBytes {
			return cmp.Compare(b.MemoryBytes, a.MemoryBytes)
		}
		return strings.Compare(a.Name, b.Name)
	}
	slices.SortFunc(all, byMem)
	n := min(topEach, len(all))
	out, rest := slices.Clone(all[:n]), slices.Clone(all[n:])
	slices.SortFunc(rest, func(a, b protocol.ProcessGroup) int { return cmp.Compare(b.CPUPercent, a.CPUPercent) })
	for _, g := range rest {
		if len(out) >= protocol.MaxTopProcesses || g.CPUPercent <= 0 {
			break
		}
		out = append(out, g)
	}
	slices.SortFunc(out, byMem)
	return out
}

// commandName folds kernel threads such as "kworker/3:1" into one name.
func commandName(comm string) string {
	if name, _, ok := strings.Cut(comm, "/"); ok && name != "" {
		return name
	}
	return comm
}

func rate(cur, prev uint64, dt float64) float64 {
	if cur < prev || dt <= 0 {
		return 0
	}
	return round(float64(cur-prev) / dt)
}

func pct(part, whole uint64) float64 {
	if whole == 0 {
		return 0
	}
	return round(float64(part) / float64(whole) * 100)
}

func round(v float64) float64 {
	return float64(int64(v*100+0.5)) / 100
}
