// Package procfs reads the parts of /proc the agent needs, below a
// configurable root so tests can use fixture trees.
package procfs

import (
	"bufio"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// FS is a /proc and filesystem view rooted at Root ("" or "/" for the real system).
type FS struct{ Root string }

// Path joins p below the root.
func (fs FS) Path(p string) string {
	if fs.Root == "" || fs.Root == "/" {
		return p
	}
	return filepath.Join(fs.Root, p)
}

// Exists reports whether p exists below the root.
func (fs FS) Exists(p string) bool {
	_, err := os.Stat(fs.Path(p))
	return err == nil
}

// ReadFile reads p below the root.
func (fs FS) ReadFile(p string) ([]byte, error) { return os.ReadFile(fs.Path(p)) }

// Proc is one process as seen in /proc/<pid>/stat.
type Proc struct {
	PID      int
	PPID     int
	Comm     string
	State    byte
	CPUTicks uint64 // utime + stime
	RSSPages uint64
}

// Stat reads /proc/<pid>/stat.
func (fs FS) Stat(pid int) (Proc, error) {
	b, err := fs.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return Proc{}, err
	}
	return parseStat(pid, string(b))
}

func parseStat(pid int, s string) (Proc, error) {
	open, end := strings.IndexByte(s, '('), strings.LastIndexByte(s, ')')
	if open < 0 || end < open {
		return Proc{}, errors.New("malformed stat")
	}
	f := strings.Fields(s[end+1:])
	// Fields after comm: state(0) ppid(1) ... utime(11) stime(12) ... rss(21).
	if len(f) < 22 {
		return Proc{}, errors.New("short stat")
	}
	p := Proc{PID: pid, Comm: s[open+1 : end], State: f[0][0]}
	p.PPID, _ = strconv.Atoi(f[1])
	ut, _ := strconv.ParseUint(f[11], 10, 64)
	st, _ := strconv.ParseUint(f[12], 10, 64)
	p.CPUTicks = ut + st
	if rss, err := strconv.ParseInt(f[21], 10, 64); err == nil && rss > 0 {
		p.RSSPages = uint64(rss)
	}
	return p, nil
}

// Processes reads every process. Processes that vanish while reading are skipped.
func (fs FS) Processes() (map[int]Proc, error) {
	entries, err := os.ReadDir(fs.Path("/proc"))
	if err != nil {
		return nil, err
	}
	out := make(map[int]Proc, len(entries))
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		if p, err := fs.Stat(pid); err == nil {
			out[pid] = p
		}
	}
	return out, nil
}

// Alive reports whether pid exists and is not a zombie.
func (fs FS) Alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	p, err := fs.Stat(pid)
	return err == nil && p.State != 'Z' && p.State != 'X'
}

// Tree returns pid and all its descendants, pid first.
func Tree(procs map[int]Proc, pid int) []int {
	if _, ok := procs[pid]; !ok {
		return nil
	}
	children := map[int][]int{}
	for _, p := range procs {
		children[p.PPID] = append(children[p.PPID], p.PID)
	}
	out := []int{pid}
	for i := 0; i < len(out); i++ {
		kids := children[out[i]]
		sort.Ints(kids)
		out = append(out, kids...)
	}
	return out
}

// Cgroup returns the contents of /proc/<pid>/cgroup, or "" when unreadable.
func (fs FS) Cgroup(pid int) string {
	b, err := fs.ReadFile(fmt.Sprintf("/proc/%d/cgroup", pid))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// ReadPidFile returns the PID stored in a PID file.
func (fs FS) ReadPidFile(p string) (int, error) {
	b, err := fs.ReadFile(p)
	if err != nil {
		return 0, err
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 0 {
		return 0, fmt.Errorf("invalid pid file %s", p)
	}
	return pid, nil
}

// Exe returns the executable path of pid.
func (fs FS) Exe(pid int) (string, error) {
	l, err := os.Readlink(fs.Path(fmt.Sprintf("/proc/%d/exe", pid)))
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(l, " (deleted)"), nil
}

// FindExe returns the PIDs whose executable is path. ok is false when some
// executables could not be read (not root), so absence is not conclusive.
func (fs FS) FindExe(procs map[int]Proc, path string) (pids []int, ok bool) {
	ok = true
	for pid, p := range procs {
		if p.PPID == 2 || pid == 2 { // kernel threads
			continue
		}
		exe, err := fs.Exe(pid)
		if err != nil {
			if errors.Is(err, os.ErrPermission) {
				ok = false
			}
			continue
		}
		if exe == path {
			pids = append(pids, pid)
		}
	}
	sort.Ints(pids)
	return pids, ok
}

// SocketInodes returns the socket inodes held open by pid.
func (fs FS) SocketInodes(pid int) ([]uint64, error) {
	dir := fs.Path(fmt.Sprintf("/proc/%d/fd", pid))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []uint64
	for _, e := range entries {
		l, err := os.Readlink(filepath.Join(dir, e.Name()))
		if err != nil || !strings.HasPrefix(l, "socket:[") {
			continue
		}
		if n, err := strconv.ParseUint(strings.TrimSuffix(l[len("socket:["):], "]"), 10, 64); err == nil {
			out = append(out, n)
		}
	}
	return out, nil
}

// Listener is a listening socket.
type Listener struct {
	Network string // "tcp" or "unix"
	Address string // "ip:port" for tcp, a path for unix
}

// Listeners maps socket inode to every listening TCP and named unix socket.
func (fs FS) Listeners() map[uint64]Listener {
	out := map[uint64]Listener{}
	for _, f := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		b, err := fs.ReadFile(f)
		if err != nil {
			continue
		}
		parseTCP(string(b), out)
	}
	if b, err := fs.ReadFile("/proc/net/unix"); err == nil {
		parseUnix(string(b), out)
	}
	return out
}

func parseTCP(s string, out map[uint64]Listener) {
	sc := bufio.NewScanner(strings.NewReader(s))
	sc.Scan() // header
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 10 || f[3] != "0A" { // 0A = LISTEN
			continue
		}
		addr, err := decodeAddr(f[1])
		if err != nil {
			continue
		}
		inode, err := strconv.ParseUint(f[9], 10, 64)
		if err != nil || inode == 0 {
			continue
		}
		out[inode] = Listener{Network: "tcp", Address: addr}
	}
}

func decodeAddr(s string) (string, error) {
	host, port, ok := strings.Cut(s, ":")
	if !ok {
		return "", errors.New("bad address")
	}
	raw, err := hex.DecodeString(host)
	if err != nil || (len(raw) != 4 && len(raw) != 16) {
		return "", errors.New("bad address")
	}
	// The kernel prints each 32-bit word in host (little-endian) order.
	for i := 0; i < len(raw); i += 4 {
		raw[i], raw[i+1], raw[i+2], raw[i+3] = raw[i+3], raw[i+2], raw[i+1], raw[i]
	}
	p, err := strconv.ParseUint(port, 16, 16)
	if err != nil {
		return "", err
	}
	ip := net.IP(raw)
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
	return net.JoinHostPort(ip.String(), strconv.FormatUint(p, 10)), nil
}

func parseUnix(s string, out map[uint64]Listener) {
	sc := bufio.NewScanner(strings.NewReader(s))
	sc.Scan()
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		// Num RefCount Protocol Flags Type St Inode Path
		if len(f) < 8 || f[3] != "00010000" { // __SO_ACCEPTCON: listening
			continue
		}
		path := f[7]
		if !strings.HasPrefix(path, "/") { // abstract sockets start with @
			continue
		}
		inode, err := strconv.ParseUint(f[6], 10, 64)
		if err != nil {
			continue
		}
		out[inode] = Listener{Network: "unix", Address: path}
	}
}
