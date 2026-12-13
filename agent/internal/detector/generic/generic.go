// Package generic discovers well-known services from systemd units, using
// only the systemctl command line so it works on old systemd (CentOS 7).
package generic

import (
	"bufio"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/detector"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/systemd"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/brand"
)

const name = detector.GenericName

const cmdTimeout = 20 * time.Second

// Detector is the systemd detector.
type Detector struct{}

// New returns the systemd detector.
func New() Detector { return Detector{} }

func (Detector) Name() string { return name }

// Detect follows sd_booted(3): systemd is the init system when /run/systemd/system exists.
func (Detector) Detect(env detector.Env) bool { return env.FS().Exists("/run/systemd/system") }

type alias struct {
	re   *regexp.Regexp
	kind string
}

// aliases map unit names (without .service) to kinds; names differ between distributions.
var aliases = []alias{
	{regexp.MustCompile(`^nginx$`), detector.KindNginx},
	{regexp.MustCompile(`^(apache2|httpd)$`), detector.KindApache},
	// OpenLiteSpeed (CyberPanel): lsws and openlitespeed are aliases of lshttpd.
	// It has no config test that can run beside the live server.
	{regexp.MustCompile(`^(lshttpd|lsws|openlitespeed)$`), detector.KindOLS},
	{regexp.MustCompile(`^(mysql|mysqld|mariadb)$`), detector.KindMySQL},
	{regexp.MustCompile(`^postgresql([@-].+)?$`), detector.KindPostgreSQL},
	// Valkey (RHEL 10, Fedora) is a Redis fork with the same protocol.
	{regexp.MustCompile(`^(redis|redis-server|valkey|valkey-server)$`), detector.KindRedis},
	{regexp.MustCompile(`^php.*-fpm$`), detector.KindPHPFPM},
	{regexp.MustCompile(`^memcached$`), detector.KindMemcached},
	{regexp.MustCompile(`^(mongod|mongodb)$`), detector.KindMongoDB},
	{regexp.MustCompile(`^docker$`), detector.KindDocker},
	{regexp.MustCompile(`^supervisord?$`), detector.KindSupervisor},
	{regexp.MustCompile(`^crond?$`), detector.KindCron},
	{regexp.MustCompile(`^sshd?$`), detector.KindSSH},
	{regexp.MustCompile(`^bt$`), detector.KindPanel},
	{regexp.MustCompile(`^` + regexp.QuoteMeta(strings.TrimSuffix(brand.UnitName, ".service")) + `$`), detector.KindAgent},
}

// Kind returns the kind of a unit name (with or without .service), or "".
func Kind(unit string) string {
	n := strings.TrimSuffix(unit, ".service")
	for _, a := range aliases {
		if a.re.MatchString(n) {
			return a.kind
		}
	}
	return ""
}

var protectedKinds = map[string]bool{
	detector.KindSSH: true, detector.KindDocker: true, detector.KindPanel: true, detector.KindAgent: true,
}

// unitName is what systemd accepts as a unit name; custom units are checked against it.
var unitName = regexp.MustCompile(`^[A-Za-z0-9:_.\\@-]{1,200}$`)

// systemCritical units are never adopted as custom units: restarting them
// could cut the machine off.
var systemCritical = regexp.MustCompile(`^(systemd-.*|dbus(-broker)?|getty@.*|serial-getty@.*|user@.*|polkit|NetworkManager|networking|network|systemd-networkd|init|emergency|rescue)$`)

type unitInfo struct {
	name      string // full name, e.g. nginx.service
	load      string
	active    string
	sub       string
	fileState string
	listed    bool
}

func (Detector) Services(env detector.Env) ([]detector.Service, error) {
	ctx := env.Context()
	units := map[string]*unitInfo{}
	get := func(n string) *unitInfo {
		u, ok := units[n]
		if !ok {
			u = &unitInfo{name: n}
			units[n] = u
		}
		return u
	}

	res := env.Runner.Run(ctx, cmdTimeout, "systemctl", "list-units", "--type=service", "--all", "--no-legend", "--plain", "--no-pager")
	if !res.OK() {
		return nil, fmt.Errorf("systemctl list-units: exit %d: %v: %s", res.ExitCode, res.Err, firstLine(res.Output))
	}
	for _, f := range lines(res.Output) {
		if len(f) < 4 || !strings.HasSuffix(f[0], ".service") {
			continue
		}
		u := get(f[0])
		u.load, u.active, u.sub, u.listed = f[1], f[2], f[3], true
	}
	if res := env.Runner.Run(ctx, cmdTimeout, "systemctl", "list-unit-files", "--type=service", "--no-legend", "--no-pager"); res.OK() {
		for _, f := range lines(res.Output) {
			if len(f) < 2 || !strings.HasSuffix(f[0], ".service") || strings.HasSuffix(f[0], "@.service") {
				continue
			}
			get(f[0]).fileState = f[1]
		}
	} else {
		env.Logger().Debug("systemctl list-unit-files failed", "exit", res.ExitCode, "err", res.Err)
	}

	custom := map[string]bool{}
	for _, c := range env.CustomUnits {
		n := c
		if !strings.HasSuffix(n, ".service") {
			n += ".service"
		}
		if !unitName.MatchString(n) || systemCritical.MatchString(strings.TrimSuffix(n, ".service")) {
			env.Logger().Warn("ignoring custom unit", "unit", c)
			continue
		}
		custom[n] = true
		get(n)
	}

	var picked []*unitInfo
	for _, u := range units {
		if custom[u.name] || (Kind(u.name) != "" && wanted(u)) {
			picked = append(picked, u)
		}
	}
	sort.Slice(picked, func(i, j int) bool { return picked[i].name < picked[j].name })
	if len(picked) == 0 {
		return nil, nil
	}

	props := show(env, picked)
	out := make([]detector.Service, 0, len(picked))
	for _, u := range picked {
		p := props[u.name]
		if p["LoadState"] == "not-found" {
			env.Logger().Debug("unit not found", "unit", u.name)
			continue
		}
		exec := execPath(p["ExecStart"])
		if exec == "/bin/true" || exec == "/usr/bin/true" {
			// Umbrella units such as Debian's postgresql.service run nothing themselves.
			env.Logger().Debug("skipping umbrella unit", "unit", u.name)
			continue
		}
		out = append(out, service(env, u.name, p))
	}
	return out, nil
}

// wanted keeps units that are running, failed or enabled. Installed but
// disabled and stopped units are left alone: starting them could, for
// example, start apache on a host that deliberately runs nginx.
func wanted(u *unitInfo) bool {
	if u.load == "not-found" || u.load == "masked" || u.fileState == "masked" {
		return false
	}
	if u.listed && u.active != "inactive" {
		return true
	}
	switch u.fileState {
	case "enabled", "enabled-runtime":
		return true
	}
	return false
}

func service(env detector.Env, unit string, p map[string]string) detector.Service {
	n := strings.TrimSuffix(unit, ".service")
	kind := Kind(unit)
	if kind == "" {
		kind = detector.KindCustom
	}
	s := detector.Service{
		ID:         name + ":" + n,
		Name:       n,
		Kind:       kind,
		Version:    version(kind, n),
		Detector:   name,
		Unit:       unit,
		MainBinary: execPath(p["ExecStart"]),
		StatusCmd:  []string{"systemctl", "is-active", unit},
		RestartCmd: []string{"systemctl", "restart", unit},
		Protected:  protectedKinds[kind],
	}
	if src := p["SourcePath"]; strings.HasPrefix(src, "/etc/init.d/") || strings.HasPrefix(src, "/etc/rc.d/init.d/") {
		s.InitScript = src
	}
	if p["CanReload"] == "yes" {
		s.ReloadCmd = []string{"systemctl", "reload", unit}
	}
	s.MainPID, _ = strconv.Atoi(p["MainPID"])
	s.TestCmd = testCmd(env, kind, s.MainBinary, expandArgs(execArgs(p["ExecStart"]), unitEnv(env, p)))
	if kind == detector.KindPHPFPM && s.Version != "" {
		s.Probes = existingSockets(env, "/run/php/php"+s.Version+"-fpm.sock")
	}
	return s
}

var versionRe = map[string]*regexp.Regexp{
	detector.KindPHPFPM:     regexp.MustCompile(`^php-?(\d)\.?(\d+)`),
	detector.KindPostgreSQL: regexp.MustCompile(`^postgresql[@-](\d+)(?:\.(\d+))?`),
}

// version extracts a version from the unit name: php8.4-fpm → 8.4,
// php74-php-fpm → 7.4, postgresql@17-main → 17, postgresql-9.6 → 9.6.
func version(kind, n string) string {
	re, ok := versionRe[kind]
	if !ok {
		return ""
	}
	m := re.FindStringSubmatch(n)
	if m == nil {
		return ""
	}
	if m[2] == "" {
		return m[1]
	}
	return m[1] + "." + m[2]
}

func testCmd(env detector.Env, kind, bin string, args []string) []string {
	fs := env.FS()
	switch kind {
	case detector.KindNginx:
		if path.Base(bin) != "nginx" {
			bin = firstExisting(env, "/usr/sbin/nginx", "/usr/local/sbin/nginx")
		}
		if bin == "" {
			return nil
		}
		cmd := []string{bin, "-t"}
		if c := flagValue(args, "-c"); c != "" {
			if !resolved(env, c) {
				return nil
			}
			cmd = append(cmd, "-c", c)
		}
		return cmd
	case detector.KindApache:
		if ctl := firstExisting(env, "/usr/sbin/apachectl", "/usr/sbin/apache2ctl"); ctl != "" {
			return []string{ctl, "configtest"}
		}
	case detector.KindPHPFPM:
		if bin == "" || !strings.Contains(path.Base(bin), "php-fpm") || !fs.Exists(bin) {
			return nil
		}
		cmd := []string{bin, "-t"}
		c := flagValue(args, "--fpm-config")
		if c == "" {
			c = flagValue(args, "-y")
		}
		if c != "" {
			if !resolved(env, c) {
				return nil
			}
			cmd = append(cmd, "--fpm-config", c)
		}
		return cmd
	}
	return nil
}

// resolved reports whether a config path from the start line is one the
// agent can test. A path it got wrong would fail the test and block every
// repair, so an unresolved or missing path means no test at all.
func resolved(env detector.Env, conf string) bool {
	return path.IsAbs(conf) && !strings.Contains(conf, "$") && env.FS().Exists(conf)
}

var (
	wholeVar  = regexp.MustCompile(`^\$([A-Za-z_][A-Za-z0-9_]*)$`)
	bracedVar = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)
)

// expandArgs applies systemd's ExecStart substitution: "$VAR" alone is
// split into words (none when empty), "${VAR}" is replaced in place.
// Unset variables are empty, as in systemd.
func expandArgs(args []string, vars map[string]string) []string {
	out := make([]string, 0, len(args))
	for _, a := range args {
		if m := wholeVar.FindStringSubmatch(a); m != nil {
			out = append(out, strings.Fields(vars[m[1]])...)
			continue
		}
		out = append(out, bracedVar.ReplaceAllStringFunc(a, func(v string) string {
			return vars[v[2:len(v)-1]]
		}))
	}
	return out
}

// unitEnv is the unit's environment: Environment= overlaid by its
// EnvironmentFile, which wins in systemd. Only the first environment file is
// read (systemctl show repeats the key); a variable it misses leaves the
// config path unresolved, and then nothing is tested.
func unitEnv(env detector.Env, p map[string]string) map[string]string {
	vars := parseEnvironment(p["Environment"])
	f := strings.TrimSpace(p["EnvironmentFiles"])
	if i := strings.Index(f, " ("); i >= 0 {
		f = f[:i]
	}
	if f == "" {
		return vars
	}
	b, err := env.FS().ReadFile(f)
	if err != nil {
		return vars
	}
	sc := bufio.NewScanner(strings.NewReader(string(b)))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		}
		vars[strings.TrimSpace(k)] = v
	}
	return vars
}

// parseEnvironment reads systemctl show's Environment= value: KEY=VALUE
// words, double-quoted when the value holds spaces.
func parseEnvironment(s string) map[string]string {
	vars := map[string]string{}
	var word strings.Builder
	quoted, escaped, started := false, false, false
	flush := func() {
		if k, v, ok := strings.Cut(word.String(), "="); ok && k != "" {
			vars[k] = v
		}
		word.Reset()
		started = false
	}
	for _, r := range s {
		switch {
		case escaped:
			word.WriteRune(r)
			escaped = false
		case r == '\\':
			escaped = true
		case r == '"':
			quoted = !quoted
			started = true
		case r == ' ' && !quoted:
			if started || word.Len() > 0 {
				flush()
			}
		default:
			word.WriteRune(r)
			started = true
		}
	}
	if started || word.Len() > 0 {
		flush()
	}
	return vars
}

func firstExisting(env detector.Env, paths ...string) string {
	for _, p := range paths {
		if env.FS().Exists(p) {
			return p
		}
	}
	return ""
}

func existingSockets(env detector.Env, paths ...string) []detector.Probe {
	var out []detector.Probe
	for _, p := range paths {
		if env.FS().Exists(p) {
			out = append(out, detector.Probe{Type: "unix", Address: p})
		}
	}
	return out
}

func flagValue(args []string, flag string) string {
	for i, a := range args {
		if a == flag && i+1 < len(args) {
			return args[i+1]
		}
		if v, ok := strings.CutPrefix(a, flag+"="); ok {
			return v
		}
	}
	return ""
}

// show reads unit properties in one call. Values are KEY=VALUE lines, one
// block per unit separated by blank lines; --value is avoided (systemd < 230).
func show(env detector.Env, units []*unitInfo) map[string]map[string]string {
	argv := []string{"systemctl", "show", "--no-pager", "-p", "Id", "-p", "LoadState", "-p", "ExecStart", "-p", "SourcePath", "-p", "MainPID", "-p", "CanReload", "-p", "Environment", "-p", "EnvironmentFiles", "--"}
	for _, u := range units {
		argv = append(argv, u.name)
	}
	res := env.Runner.Run(env.Context(), cmdTimeout, argv...)
	out := map[string]map[string]string{}
	if res.Err != nil {
		env.Logger().Warn("systemctl show failed", "err", res.Err)
		return out
	}
	for _, block := range systemd.ParseShow(res.Output) {
		if id := block["Id"]; id != "" {
			out[id] = block
		}
	}
	return out
}

// execPath extracts path= from systemctl's ExecStart rendering.
func execPath(v string) string {
	if p, ok := field(v, "path="); ok {
		return p
	}
	return ""
}

func execArgs(v string) []string {
	if a, ok := field(v, "argv[]="); ok {
		return strings.Fields(a)
	}
	return nil
}

func field(v, key string) (string, bool) {
	i := strings.Index(v, key)
	if i < 0 {
		return "", false
	}
	rest := v[i+len(key):]
	if j := strings.Index(rest, " ;"); j >= 0 {
		rest = rest[:j]
	}
	return strings.TrimSpace(rest), true
}

// lines splits command output into fields, dropping the status markers
// (● or *) that old systemd prints in front of failed units.
func lines(s string) [][]string {
	var out [][]string
	sc := bufio.NewScanner(strings.NewReader(s))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		for len(f) > 0 && (f[0] == "●" || f[0] == "*" || f[0] == "○") {
			f = f[1:]
		}
		if len(f) > 0 {
			out = append(out, f)
		}
	}
	return out
}

func firstLine(s string) string {
	l, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return l
}
