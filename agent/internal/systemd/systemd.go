// Package systemd parses systemctl output. It uses only the command line
// interface so it works with old systemd (219 on CentOS 7).
package systemd

import (
	"bufio"
	"strconv"
	"strings"
)

// ParseShow splits `systemctl show` output for several units into one map
// per unit. Blocks are separated by blank lines. When a key repeats (several
// ExecStart lines) the first value is kept.
func ParseShow(s string) []map[string]string {
	var out []map[string]string
	cur := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(s))
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if strings.TrimSpace(line) == "" {
			if len(cur) > 0 {
				out = append(out, cur)
				cur = map[string]string{}
			}
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok {
			if _, dup := cur[k]; !dup {
				cur[k] = v
			}
		}
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

// ParseVersion reads the version number from `systemctl --version`.
func ParseVersion(s string) int {
	f := strings.Fields(s)
	if len(f) < 2 || f[0] != "systemd" {
		return 0
	}
	n, _ := strconv.Atoi(f[1])
	return n
}
