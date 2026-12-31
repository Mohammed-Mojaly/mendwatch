// Command mendwatch-agent discovers, checks and repairs the services of a
// server and reports to a Mendwatch hub.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/agent"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/clock"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/collector"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/config"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/detector"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/detector/aapanel"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/detector/containers"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/detector/generic"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/healer"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/health"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/policy"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/procfs"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/runner"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/software"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/sysinfo"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/transport"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/brand"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
)

// Set with -ldflags "-X main.version=... -X main.commit=... -X main.date=...".
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

const usage = `Usage: ` + brand.AgentBinary + ` <command> [flags]

Commands:
  detect [--json] [--debug] [--root DIR]   print discovered services (no network)
  check  [--json] [--debug] [--root DIR]   run every health check once
  software [--json] [--root DIR]           print installed software as the hub sees it
  heal   --policy FILE [--dry-run]         run the healer loop with a local policy
  enroll --hub URL --token T [--insecure]  enroll with a hub and write the config
  run    [--config FILE]                   normal service mode
  version                                  print version information
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	args := os.Args[2:]
	switch os.Args[1] {
	case "detect":
		err = cmdDetect(args)
	case "check":
		err = cmdCheck(args)
	case "software":
		err = cmdSoftware(args)
	case "heal":
		err = cmdHeal(args)
	case "enroll":
		err = cmdEnroll(args)
	case "run":
		err = cmdRun(args)
	case "version", "--version", "-v":
		fmt.Printf("%s %s (commit %s, built %s)\n", brand.AgentBinary, version, commit, date)
	case "help", "--help", "-h":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", os.Args[1], usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func newLogger(debug bool) *slog.Logger {
	level := slog.LevelInfo
	if debug {
		level = slog.LevelDebug
	}
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
}

func detectors() []detector.Detector {
	return []detector.Detector{aapanel.New(), generic.New(), containers.New()}
}

// readOnly is the runner for commands that must never change the system.
func readOnly() runner.Runner { return runner.ReadOnly{Inner: runner.Exec{}} }

func customUnits(path string) []string {
	cfg, err := config.Load(path)
	if err != nil {
		return nil
	}
	return cfg.CustomUnits
}

func discover(ctx context.Context, root string, log *slog.Logger, r runner.Runner) detector.Result {
	env := detector.Env{Ctx: ctx, Root: root, Runner: r, Log: log, CustomUnits: customUnits(brand.ConfigFile)}
	return detector.Discover(env, detectors())
}

func cmdDetect(args []string) error {
	fl := flag.NewFlagSet("detect", flag.ExitOnError)
	asJSON := fl.Bool("json", false, "print JSON")
	debug := fl.Bool("debug", false, "verbose logs")
	root := fl.String("root", "/", "filesystem root (for fixtures)")
	fl.Parse(args)

	res := discover(context.Background(), *root, newLogger(*debug), readOnly())
	if *asJSON {
		return printJSON(res)
	}
	fmt.Printf("Detectors: %s\n\n", strings.Join(res.Detectors, ", "))
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tKIND\tVERSION\tCONTROL\tTEST\tPROTECTED\tPROBES")
	for _, s := range res.Services {
		control := s.Unit
		if control == "" {
			control = s.InitScript
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", s.ID, s.Kind, dash(s.Version), dash(control),
			yesNo(len(s.TestCmd) > 0), yesNo(s.Protected), probes(s.Probes))
	}
	return w.Flush()
}

func cmdSoftware(args []string) error {
	fl := flag.NewFlagSet("software", flag.ExitOnError)
	asJSON := fl.Bool("json", false, "print every component as JSON")
	root := fl.String("root", "/", "filesystem root (for fixtures)")
	fl.Parse(args)

	s := &software.Scanner{Root: *root, Runner: readOnly(), Log: newLogger(false)}
	targets, _ := s.Scan(context.Background())
	if *asJSON {
		return printJSON(targets)
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "KIND\tNAME\tPATH\tCOMPONENTS")
	for _, t := range targets {
		fmt.Fprintf(w, "%s\t%s\t%s\t%d\n", t.Kind, t.Name, dash(t.Path), len(t.Components))
	}
	return w.Flush()
}

type checkOutput struct {
	Server   protocol.ServerSample `json:"server"`
	Services []checkService        `json:"services"`
}

type checkService struct {
	health.Result
	Kind        string  `json:"kind"`
	CPUPercent  float64 `json:"cpu_percent"`
	MemoryBytes uint64  `json:"memory_bytes"`
}

func cmdCheck(args []string) error {
	fl := flag.NewFlagSet("check", flag.ExitOnError)
	asJSON := fl.Bool("json", false, "print JSON")
	debug := fl.Bool("debug", false, "verbose logs")
	root := fl.String("root", "/", "filesystem root (for fixtures)")
	fl.Parse(args)

	ctx := context.Background()
	log := newLogger(*debug)
	r := readOnly()
	res := discover(ctx, *root, log, r)
	checker := &health.Checker{Root: *root, Runner: r, Log: log}
	results := checker.Check(ctx, res.Services)

	procs := make([]collector.ServiceProc, 0, len(res.Services))
	for _, s := range res.Services {
		procs = append(procs, collector.ServiceProc{ID: s.ID, PID: results[s.ID].PID})
	}
	coll := collector.New(*root)
	coll.Sample(time.Now(), procs)
	time.Sleep(time.Second) // CPU and I/O rates need two samples
	sample := coll.Sample(time.Now(), procs)

	out := checkOutput{Server: sample}
	for i, s := range res.Services {
		cs := checkService{Result: results[s.ID], Kind: s.Kind}
		if i < len(sample.Services) {
			cs.CPUPercent, cs.MemoryBytes = sample.Services[i].CPUPercent, sample.Services[i].MemoryBytes
		}
		out.Services = append(out.Services, cs)
	}
	if *asJSON {
		return printJSON(out)
	}

	fmt.Printf("CPU %.1f%%  load %.2f %.2f %.2f  memory %.1f%% of %s  swap %.1f%%  uptime %s\n",
		sample.CPUPercent, sample.Load1, sample.Load5, sample.Load15, sample.MemPercent, bytes(sample.MemTotalBytes),
		sample.SwapPercent, (time.Duration(sample.UptimeSeconds) * time.Second).String())
	for _, d := range sample.Disks {
		fmt.Printf("disk %-20s %5.1f%% of %-9s inodes %4.1f%%  read %s/s write %s/s\n", d.Mount, d.Percent, bytes(d.TotalBytes), d.InodesPct, bytes(uint64(d.ReadBps)), bytes(uint64(d.WriteBps)))
	}
	for _, n := range sample.Net {
		fmt.Printf("net  %-20s rx %s/s tx %s/s\n", n.Iface, bytes(uint64(n.RxBps)), bytes(uint64(n.TxBps)))
	}
	fmt.Println()
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tSTATE\tPID\tCPU%\tMEMORY\tDETAIL")
	for _, s := range out.Services {
		detail := s.Reason
		for _, p := range s.Probes {
			mark := "ok"
			switch {
			case p.Inconclusive:
				mark = "n/a(permission)"
			case !p.OK:
				mark = "FAIL"
			}
			detail = strings.TrimSpace(detail + " " + p.Type + ":" + p.Address + "=" + mark)
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%.1f\t%s\t%s\n", s.ID, s.State, pid(s.PID), s.CPUPercent, bytes(s.MemoryBytes), dash(detail))
	}
	return w.Flush()
}

// stdoutSink prints events as JSON lines (for heal).
type stdoutSink struct{ mu sync.Mutex }

func (s *stdoutSink) Emit(id string, e protocol.Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, _ := json.Marshal(struct {
		ID string `json:"id"`
		protocol.Event
	}{id, e})
	fmt.Println(string(b))
}

func cmdHeal(args []string) error {
	fl := flag.NewFlagSet("heal", flag.ExitOnError)
	file := fl.String("policy", "", "policy file (JSON policy object or array of rules)")
	dryRun := fl.Bool("dry-run", false, "log what would be done instead of doing it")
	debug := fl.Bool("debug", false, "verbose logs")
	fl.Parse(args)
	if *file == "" {
		return errors.New("--policy is required")
	}
	b, err := os.ReadFile(*file)
	if err != nil {
		return err
	}
	pol, err := policy.Parse(b)
	if err != nil {
		return err
	}
	log := newLogger(*debug)
	var r runner.Runner = runner.Exec{}
	if *dryRun {
		r = readOnly()
		log.Info("dry-run: no service will be tested, restarted or reloaded")
	}
	h := healer.New(clock.Real{}, r, &stdoutSink{}, log, pol)
	h.DryRun = *dryRun
	a := &agent.Agent{
		Root: "/", Runner: r, Detectors: detectors(), CustomUnits: customUnits(brand.ConfigFile),
		Healer: h, Checker: &health.Checker{Root: "/", Runner: r, Log: log},
		Collector: collector.New("/"), Log: log, Version: version,
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	log.Info("healer running", "rules", len(pol.Rules), "dry_run", *dryRun)
	return a.Run(ctx)
}

func cmdEnroll(args []string) error {
	fl := flag.NewFlagSet("enroll", flag.ExitOnError)
	hub := fl.String("hub", "", "hub URL, e.g. https://hub.example.com")
	token := fl.String("token", "", "one-time enrollment token")
	insecure := fl.Bool("insecure", false, "allow plain http:// (local development only)")
	observe := fl.Bool("observe-only", false, "watch and alert, never repair (stored in the config)")
	path := fl.String("config", brand.ConfigFile, "config file to write")
	fl.Parse(args)
	if *hub == "" || *token == "" {
		return errors.New("--hub and --token are required")
	}
	ctx := context.Background()
	root := procfs.FS{Root: "/"}
	req := protocol.EnrollRequest{
		Token:        *token,
		Hostname:     sysinfo.Hostname(),
		MachineID:    sysinfo.MachineID(root),
		OS:           sysinfo.OS(ctx, root, readOnly()),
		AgentVersion: version,
	}
	resp, err := transport.Enroll(ctx, nil, strings.TrimRight(*hub, "/"), *insecure, req)
	if err != nil {
		return err
	}
	cfg, err := config.Load(*path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	cfg.HubURL, cfg.AgentID, cfg.Secret, cfg.Insecure = strings.TrimRight(*hub, "/"), resp.AgentID, resp.Secret, *insecure
	if *observe {
		cfg.ObserveOnly = true
	}
	if err := cfg.Save(*path); err != nil {
		return fmt.Errorf("write %s: %w", *path, err)
	}
	fmt.Printf("Enrolled as agent %s (server %d). Config written to %s\n", resp.AgentID, resp.ServerID, *path)
	return nil
}

func cmdRun(args []string) error {
	fl := flag.NewFlagSet("run", flag.ExitOnError)
	path := fl.String("config", brand.ConfigFile, "config file")
	debug := fl.Bool("debug", false, "verbose logs")
	fl.Parse(args)

	cfg, err := config.Load(*path)
	if err != nil {
		return err
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	log := newLogger(*debug || cfg.LogLevel == "debug")

	state := cfg.State()
	if err := os.MkdirAll(state, 0o700); err != nil {
		return err
	}
	store := policy.NewStore(state)
	pol, err := store.Load()
	if err != nil {
		log.Error("cached policy unreadable, using defaults", "err", err)
	}
	queue, err := transport.OpenQueue(filepath.Join(state, "events"), transport.DefaultQueueCap, log)
	if err != nil {
		return err
	}

	var r runner.Runner = runner.Exec{}
	if cfg.ObserveOnly {
		// Second line of defence: the runner itself refuses anything that changes the system.
		r = readOnly()
		log.Info("observe-only mode: no repairs, no commands")
	}
	h := healer.New(clock.Real{}, r, queue, log, pol)
	h.ObserveOnly = cfg.ObserveOnly
	h.ActionsFile = filepath.Join(state, "actions.json")
	if err := h.LoadActions(); err != nil {
		log.Error("cannot read action history", "err", err)
	}
	client := &transport.Client{Config: cfg, Queue: queue, Policies: store, Log: log}
	a := &agent.Agent{
		Root: "/", Runner: r, Detectors: detectors(), CustomUnits: cfg.CustomUnits,
		Healer: h, Checker: &health.Checker{Root: "/", Runner: r, Log: log},
		Collector: collector.New("/"), Publisher: client, Policies: store, Log: log, Version: version,
		Software: &software.Scanner{Root: "/", Runner: readOnly(), Log: log},
	}
	client.Handler = a

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	log.Info("agent starting", "version", version, "hub", cfg.HubURL, "policy_version", pol.Version)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := client.Run(ctx); err != nil {
			log.Error("transport stopped", "err", err)
		}
	}()
	err = a.Run(ctx)
	stop()
	wg.Wait()
	log.Info("agent stopped")
	return err
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func pid(p int) string {
	if p <= 0 {
		return "-"
	}
	return fmt.Sprint(p)
}

func probes(ps []detector.Probe) string {
	if len(ps) == 0 {
		return "-"
	}
	var out []string
	for _, p := range ps {
		out = append(out, p.Type+":"+p.Address)
	}
	return strings.Join(out, " ")
}

func bytes(n uint64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%dB", n)
	}
	div, exp := uint64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f%ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
