package procfs

import (
	"slices"
	"testing"
)

const tcp4 = `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 00000000:0050 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 1001 1 0000000000000000 100 0 0 10 0
   1: 0100007F:18EB 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 1002 1 0000000000000000 100 0 0 10 0
   2: 0100007F:18EB 0100007F:9C40 01 00000000:00000000 00:00000000 00000000     0        0 1003 1 0000000000000000 100 0 0 10 0
`

const tcp6 = `  sl  local_address                         remote_address                        st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 00000000000000000000000000000000:0050 00000000000000000000000000000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 1004 1 0000000000000000 100 0 0 10 0
   1: 00000000000000000000000001000000:0277 00000000000000000000000000000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 1005 1 0000000000000000 100 0 0 10 0
`

const unix = `Num       RefCount Protocol Flags    Type St Inode Path
0000000000000000: 00000002 00000000 00010000 0001 01 2001 /run/php/php8.4-fpm.sock
0000000000000000: 00000002 00000000 00010000 0001 01 2002 @/tmp/.X11-unix/X0
0000000000000000: 00000003 00000000 00000000 0001 03 2003 /run/systemd/journal/stdout
0000000000000000: 00000002 00000000 00010000 0001 01 2004
`

func fixture(t *testing.T) FS {
	t.Helper()
	f := Fixture{Root: t.TempDir()}
	must(t, f.WriteFile("/proc/net/tcp", tcp4))
	must(t, f.WriteFile("/proc/net/tcp6", tcp6))
	must(t, f.WriteFile("/proc/net/unix", unix))
	must(t, f.AddProc(1, 0, "systemd", 10, 100, "/usr/lib/systemd/systemd"))
	must(t, f.AddProc(100, 1, "nginx", 50, 200, "/usr/sbin/nginx", 1001, 1004))
	must(t, f.AddProc(101, 100, "nginx", 20, 300, "/usr/sbin/nginx"))
	must(t, f.AddProc(102, 100, "nginx", 30, 300, "/usr/sbin/nginx (deleted)"))
	must(t, f.AddProc(200, 1, "php-fpm: master (x)", 5, 50, "/usr/sbin/php-fpm8.4", 2001))
	must(t, f.WriteFile("/run/nginx.pid", "100\n"))
	return FS{Root: f.Root}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestListeners(t *testing.T) {
	got := fixture(t).Listeners()
	want := map[uint64]Listener{
		1001: {"tcp", "0.0.0.0:80"},
		1002: {"tcp", "127.0.0.1:6379"},
		1004: {"tcp", "[::]:80"},
		1005: {"tcp", "[::1]:631"},
		2001: {"unix", "/run/php/php8.4-fpm.sock"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("inode %d: got %v want %v", k, got[k], v)
		}
	}
}

func TestProcesses(t *testing.T) {
	fs := fixture(t)
	procs, err := fs.Processes()
	must(t, err)
	if len(procs) != 5 {
		t.Fatalf("got %d procs", len(procs))
	}
	p := procs[200]
	if p.Comm != "php-fpm: master (x)" || p.PPID != 1 || p.CPUTicks != 5 || p.RSSPages != 50 {
		t.Fatalf("parse: %+v", p)
	}
	if tree := Tree(procs, 100); !slices.Equal(tree, []int{100, 101, 102}) {
		t.Fatalf("tree %v", tree)
	}
	if Tree(procs, 999) != nil {
		t.Fatal("tree of missing pid")
	}
	if !fs.Alive(100) || fs.Alive(999) || fs.Alive(0) {
		t.Fatal("alive")
	}
	pid, err := fs.ReadPidFile("/run/nginx.pid")
	if err != nil || pid != 100 {
		t.Fatalf("pid file %d %v", pid, err)
	}
	inodes, err := fs.SocketInodes(100)
	if err != nil || !slices.Equal(inodes, []uint64{1001, 1004}) {
		t.Fatalf("inodes %v %v", inodes, err)
	}
	pids, ok := fs.FindExe(procs, "/usr/sbin/nginx")
	if !ok || !slices.Equal(pids, []int{100, 101, 102}) {
		t.Fatalf("findexe %v %v", pids, ok)
	}
}
