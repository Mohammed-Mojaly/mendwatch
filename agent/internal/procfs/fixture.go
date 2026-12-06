package procfs

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

// Fixture builds fake /proc trees for tests in this and other packages.
type Fixture struct{ Root string }

// WriteFile writes a file below the fixture root, creating directories.
func (f Fixture) WriteFile(p, content string) error {
	full := filepath.Join(f.Root, p)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	return os.WriteFile(full, []byte(content), 0o644)
}

// AddProc adds /proc/<pid>/stat and optional exe link and socket fds.
func (f Fixture) AddProc(pid, ppid int, comm string, ticks, rssPages uint64, exe string, sockets ...uint64) error {
	stat := fmt.Sprintf("%d (%s) S %d %d %d 0 -1 4194560 100 0 0 0 %d 0 0 0 20 0 1 0 100 1000000 %d 18446744073709551615\n",
		pid, comm, ppid, pid, pid, ticks, rssPages)
	if err := f.WriteFile(fmt.Sprintf("/proc/%d/stat", pid), stat); err != nil {
		return err
	}
	dir := filepath.Join(f.Root, "proc", strconv.Itoa(pid))
	if exe != "" {
		if err := os.Symlink(exe, filepath.Join(dir, "exe")); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, "fd"), 0o755); err != nil {
		return err
	}
	for i, ino := range sockets {
		if err := os.Symlink(fmt.Sprintf("socket:[%d]", ino), filepath.Join(dir, "fd", strconv.Itoa(i+3))); err != nil {
			return err
		}
	}
	return nil
}
