package collector

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/procfs"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
)

const mounts = `sysfs /sys sysfs rw,nosuid 0 0
proc /proc proc rw 0 0
/dev/sda2 / ext4 rw,relatime 0 0
tmpfs /run tmpfs rw 0 0
/dev/sda1 /boot/efi vfat rw 0 0
/dev/mapper/vg-data /srv/my\040data xfs rw 0 0
/dev/sda2 /var/www ext4 rw,relatime 0 0
/dev/loop3 /snap/core/1 squashfs ro 0 0
overlay /var/lib/docker/overlay2/x/merged overlay rw 0 0
`

func write(t *testing.T, fx procfs.Fixture, files map[string]string) {
	t.Helper()
	for p, c := range files {
		if err := fx.WriteFile(p, c); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSample(t *testing.T) {
	fx := procfs.Fixture{Root: t.TempDir()}
	write(t, fx, map[string]string{
		"/proc/stat":      "cpu  100 0 100 700 100 0 0 0 0 0\ncpu0 1 2 3\nbtime 1700000000\n",
		"/proc/loadavg":   "0.50 0.40 0.30 1/200 1234\n",
		"/proc/meminfo":   "MemTotal:       1000 kB\nMemFree:         100 kB\nMemAvailable:    250 kB\nSwapTotal:       400 kB\nSwapFree:        300 kB\n",
		"/proc/uptime":    "12345.67 999.00\n",
		"/proc/mounts":    mounts,
		"/proc/diskstats": "   8       2 sda2 10 0 1000 0 20 0 2000 0 0 0 0\n 253       0 dm-0 1 0 100 0 2 0 200 0 0 0 0\n",
		"/proc/net/dev":   "Inter-|   Receive\n face |bytes\n    lo: 999 1 0 0 0 0 0 0 999 1 0 0 0 0 0 0\n  eth0: 1000 10 0 0 0 0 0 0 2000 20 0 0 0 0 0 0\nveth12: 5 1 0 0 0 0 0 0 5 1 0 0 0 0 0 0\ndocker0: 5 1 0 0 0 0 0 0 5 1 0 0 0 0 0 0\nbr-76eedd691a29: 5 1 0 0 0 0 0 0 5 1 0 0 0 0 0 0\ndocker_gwbridge: 5 1 0 0 0 0 0 0 5 1 0 0 0 0 0 0\n   br0: 7 1 0 0 0 0 0 0 7 1 0 0 0 0 0 0\n",
	})
	if err := os.MkdirAll(filepath.Join(fx.Root, "dev/mapper"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fx.Root, "dev/dm-0"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../dm-0", filepath.Join(fx.Root, "dev/mapper/vg-data")); err != nil {
		t.Fatal(err)
	}
	if err := fx.AddProc(100, 1, "nginx", 1000, 10, ""); err != nil {
		t.Fatal(err)
	}
	if err := fx.AddProc(101, 100, "nginx", 500, 20, ""); err != nil {
		t.Fatal(err)
	}
	if err := fx.AddProc(1, 0, "init", 0, 1, ""); err != nil {
		t.Fatal(err)
	}

	c := New(fx.Root)
	c.PageSize = 4096
	c.Statfs = func(p string) (Usage, error) {
		switch strings.TrimPrefix(p, fx.Root) {
		case "", "/":
			return Usage{Total: 100, Used: 60, Avail: 20, Inodes: 10, InodesFree: 5}, nil
		case "/boot/efi":
			return Usage{Total: 10, Used: 1, Avail: 9}, nil
		case "/srv/my data":
			return Usage{Total: 50, Used: 25, Avail: 25}, nil
		}
		return Usage{}, errors.New("unexpected statfs " + p)
	}
	svcs := []ServiceProc{{ID: "nginx", PID: 100}, {ID: "stopped"}}

	t0 := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	s := c.Sample(t0, svcs)
	if s.CPUPercent != 20 { // since boot: 200 busy of 1000 ticks
		t.Errorf("first cpu %v", s.CPUPercent)
	}
	if s.Load1 != 0.5 || s.Load15 != 0.3 || s.UptimeSeconds != 12345 {
		t.Errorf("load/uptime %+v", s)
	}
	if s.MemTotalBytes != 1024000 || s.MemUsedBytes != 750*1024 || s.MemPercent != 75 || s.SwapPercent != 25 {
		t.Errorf("memory %+v", s)
	}
	if len(s.Disks) != 3 {
		t.Fatalf("disks %+v", s.Disks)
	}
	root := s.Disks[0]
	if root.Mount != "/" || root.Device != "/dev/sda2" || root.Percent != 75 || root.InodesPct != 50 || root.ReadBps != 0 {
		t.Errorf("root disk %+v", root)
	}
	if s.Disks[2].Mount != "/srv/my data" {
		t.Errorf("escaped mount %+v", s.Disks[2])
	}
	// Docker's bridges carry container traffic that eth0 counts again; a
	// host bridge such as br0 is kept.
	if len(s.Net) != 2 || s.Net[0].Iface != "br0" || s.Net[1].Iface != "eth0" {
		t.Errorf("net %+v", s.Net)
	}
	if len(s.Services) != 2 || s.Services[0].MemoryBytes != 30*4096 || s.Services[0].CPUPercent != 0 || s.Services[1].MemoryBytes != 0 {
		t.Errorf("services %+v", s.Services)
	}

	write(t, fx, map[string]string{
		"/proc/stat":      "cpu  150 0 150 800 100 0 0 0 0 0\n",
		"/proc/diskstats": "   8       2 sda2 10 0 3000 0 20 0 6000 0 0 0 0\n 253       0 dm-0 1 0 100 0 2 0 1200 0 0 0 0\n",
		"/proc/net/dev":   "h\nh\n  eth0: 11000 10 0 0 0 0 0 0 2000 20 0 0 0 0 0 0\n",
	})
	if err := os.Remove(filepath.Join(fx.Root, "proc/101/stat")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(fx.Root, "proc/100")); err != nil {
		t.Fatal(err)
	}
	if err := fx.AddProc(100, 1, "nginx", 1100, 10, ""); err != nil {
		t.Fatal(err)
	}
	s = c.Sample(t0.Add(10*time.Second), svcs)
	if s.CPUPercent != 50 { // busy 100 of 200 ticks
		t.Errorf("cpu %v", s.CPUPercent)
	}
	if s.Disks[0].ReadBps != 2000*512/10 || s.Disks[0].WriteBps != 4000*512/10 {
		t.Errorf("root io %+v", s.Disks[0])
	}
	if s.Disks[2].WriteBps != 1000*512/10 {
		t.Errorf("dm io %+v", s.Disks[2])
	}
	if s.Net[0].RxBps != 1000 || s.Net[0].TxBps != 0 {
		t.Errorf("net %+v", s.Net)
	}
	// Tree ticks went from 1500 to 1100 (a child exited): no negative CPU.
	if s.Services[0].CPUPercent != 0 {
		t.Errorf("svc cpu %v", s.Services[0].CPUPercent)
	}
	c.Sample(t0.Add(20*time.Second), svcs)
	if err := os.RemoveAll(filepath.Join(fx.Root, "proc/100")); err != nil {
		t.Fatal(err)
	}
	if err := fx.AddProc(100, 1, "nginx", 1300, 10, ""); err != nil {
		t.Fatal(err)
	}
	s = c.Sample(t0.Add(30*time.Second), svcs)
	if s.Services[0].CPUPercent != 20 { // 200 ticks = 2 s CPU over 10 s
		t.Errorf("svc cpu %v", s.Services[0].CPUPercent)
	}
}

func TestRealSystem(t *testing.T) {
	c := New("/")
	c.Sample(time.Now(), nil)
	s := c.Sample(time.Now().Add(time.Second), []ServiceProc{{ID: "self", PID: os.Getpid()}})
	if s.MemTotalBytes == 0 || s.UptimeSeconds == 0 || len(s.Disks) == 0 {
		t.Fatalf("real sample looks empty: %+v", s)
	}
	if s.Services[0].MemoryBytes == 0 {
		t.Fatal("own RSS is zero")
	}
}

func TestTopGroupsProcessesByServiceAndCommand(t *testing.T) {
	fx := procfs.Fixture{Root: t.TempDir()}
	write(t, fx, map[string]string{"/proc/stat": "cpu  100 0 100 700 100 0 0 0 0 0\n", "/proc/meminfo": "MemTotal: 1000 kB\n"})
	procs := []struct {
		pid, ppid  int
		comm       string
		ticks, rss uint64
	}{
		{1, 0, "systemd", 10, 5},
		{100, 1, "php-fpm", 100, 10}, // the php service: master and two workers
		{101, 100, "php-fpm", 100, 300},
		{102, 100, "php-fpm", 100, 300},
		{200, 1, "java", 1000, 900}, // not a detected service
		{300, 1, "stress", 0, 1},
		{301, 1, "stress", 0, 1},
		{400, 2, "kworker/0:1", 5, 0},
		{401, 2, "kworker/1:2", 5, 0},
	}
	for _, p := range procs {
		if err := fx.AddProc(p.pid, p.ppid, p.comm, p.ticks, p.rss, ""); err != nil {
			t.Fatal(err)
		}
	}
	c := New(fx.Root)
	c.PageSize = 1000
	c.Statfs = func(string) (Usage, error) { return Usage{}, errors.New("none") }
	svcs := []ServiceProc{{ID: "php-fpm-8.3", PID: 100}}
	t0 := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

	s := c.Sample(t0, svcs)
	if len(s.Top) == 0 || s.Top[0].Name != "java" || s.Top[0].MemoryBytes != 900_000 || s.Top[0].CPUPercent != 0 {
		t.Fatalf("first top %+v", s.Top)
	}
	php := s.Top[1]
	if php.Name != "php-fpm-8.3" || php.ServiceID != "php-fpm-8.3" || php.Processes != 3 || php.MemoryBytes != 610_000 {
		t.Errorf("service group %+v", php)
	}

	// Ten seconds later the two stress processes used 15 s of CPU between them.
	for _, pid := range []int{300, 301} {
		if err := os.RemoveAll(filepath.Join(fx.Root, "proc", strconv.Itoa(pid))); err != nil {
			t.Fatal(err)
		}
		if err := fx.AddProc(pid, 1, "stress", 750, 1, ""); err != nil {
			t.Fatal(err)
		}
	}
	s = c.Sample(t0.Add(10*time.Second), svcs)
	var stress, kworker *protocol.ProcessGroup
	for i := range s.Top {
		switch s.Top[i].Name {
		case "stress":
			stress = &s.Top[i]
		case "kworker":
			kworker = &s.Top[i]
		}
	}
	if stress == nil || stress.Processes != 2 || stress.CPUPercent != 150 {
		t.Errorf("stress %+v in %+v", stress, s.Top)
	}
	if kworker == nil || kworker.Processes != 2 {
		t.Errorf("kernel threads not folded: %+v", s.Top)
	}
	if len(s.Top) > protocol.MaxTopProcesses {
		t.Errorf("too many groups: %d", len(s.Top))
	}
}
