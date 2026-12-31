// Package runner executes external commands behind an interface so callers
// can be tested with canned outputs. Commands are argv slices, never shell strings.
package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// DefaultTimeout bounds a command when the caller gives no deadline.
const DefaultTimeout = 30 * time.Second

// Result is the outcome of one command.
type Result struct {
	Output   string // combined stdout and stderr
	ExitCode int    // -1 when the process did not run or was killed
	Err      error  // set when the command could not run or timed out
}

// OK reports whether the command ran and exited 0.
func (r Result) OK() bool { return r.Err == nil && r.ExitCode == 0 }

// Runner runs a command and returns its combined output and exit code.
type Runner interface {
	Run(ctx context.Context, timeout time.Duration, argv ...string) Result
}

// Exec runs real processes.
type Exec struct{}

func (Exec) Run(ctx context.Context, timeout time.Duration, argv ...string) Result {
	if len(argv) == 0 {
		return Result{ExitCode: -1, Err: errors.New("empty command")}
	}
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	// Stable, uncoloured, non-paged output from systemctl and friends.
	cmd.Env = append(os.Environ(), "LC_ALL=C", "SYSTEMD_PAGER=", "SYSTEMD_COLORS=0", "PAGER=cat")
	cmd.WaitDelay = 2 * time.Second
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()

	res := Result{Output: out.String(), ExitCode: -1}
	var exitErr *exec.ExitError
	switch {
	case ctx.Err() != nil:
		res.Err = fmt.Errorf("%s: timed out after %s", argv[0], timeout)
	case errors.As(err, &exitErr):
		res.ExitCode = exitErr.ExitCode()
	case err != nil:
		res.Err = err
	default:
		res.ExitCode = 0
	}
	return res
}

// ReadOnly wraps a Runner and refuses every command that could change the
// system. detect, check and heal --dry-run use it as a second line of defence.
type ReadOnly struct{ Inner Runner }

func (r ReadOnly) Run(ctx context.Context, timeout time.Duration, argv ...string) Result {
	if !IsReadOnly(argv) {
		return Result{ExitCode: -1, Err: fmt.Errorf("refused in read-only mode: %s", strings.Join(argv, " "))}
	}
	return r.Inner.Run(ctx, timeout, argv...)
}

// IsReadOnly reports whether argv only inspects the system.
func IsReadOnly(argv []string) bool {
	if len(argv) == 0 {
		return false
	}
	base := argv[0][strings.LastIndex(argv[0], "/")+1:]
	if base == "systemctl" {
		for _, a := range argv[1:] {
			if strings.HasPrefix(a, "-") {
				continue
			}
			switch a {
			case "show", "list-units", "list-unit-files", "is-active", "is-enabled", "status":
				return true
			}
			return false
		}
		return len(argv) == 2 && argv[1] == "--version"
	}
	if base == "rpm" { // the query of the software inventory
		return len(argv) == 4 && argv[1] == "-qa" && argv[2] == "--qf"
	}
	return len(argv) == 2 && argv[1] == "status"
}

// Fake returns canned results and records every call. Safe for concurrent use.
type Fake struct {
	mu      sync.Mutex
	results map[string]Result
	// Handler, when set, is consulted before the canned results.
	Handler func(argv []string) (Result, bool)
	calls   [][]string
}

// NewFake returns an empty fake. Unknown commands fail with exit code 127.
func NewFake() *Fake { return &Fake{results: map[string]Result{}} }

// Set registers the result for an exact argv.
func (f *Fake) Set(res Result, argv ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.results[strings.Join(argv, " ")] = res
}

// SetOutput registers a successful result with the given output.
func (f *Fake) SetOutput(out string, argv ...string) { f.Set(Result{Output: out}, argv...) }

func (f *Fake) Run(_ context.Context, _ time.Duration, argv ...string) Result {
	f.mu.Lock()
	f.calls = append(f.calls, append([]string(nil), argv...))
	h := f.Handler
	res, ok := f.results[strings.Join(argv, " ")]
	f.mu.Unlock()
	if h != nil {
		if r, handled := h(argv); handled {
			return r
		}
	}
	if !ok {
		return Result{Output: "command not found", ExitCode: 127}
	}
	return res
}

// Calls returns a copy of every argv run so far.
func (f *Fake) Calls() [][]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([][]string, len(f.calls))
	copy(out, f.calls)
	return out
}

// Count returns how many calls matched argv exactly.
func (f *Fake) Count(argv ...string) int {
	want := strings.Join(argv, " ")
	n := 0
	for _, c := range f.Calls() {
		if strings.Join(c, " ") == want {
			n++
		}
	}
	return n
}
