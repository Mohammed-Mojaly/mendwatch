package generic

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/detector"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/runner"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/rules"
)

// fixtureEnv serves the captured systemctl outputs of a fixture host.
func fixtureEnv(t *testing.T, host string, custom ...string) (detector.Env, *runner.Fake) {
	t.Helper()
	root := filepath.Join("testdata", host)
	read := func(f string) string {
		b, err := os.ReadFile(filepath.Join(root, f))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	units, files, show := read("list-units.txt"), read("list-unit-files.txt"), read("show.txt")
	f := runner.NewFake()
	f.Handler = func(argv []string) (runner.Result, bool) {
		if len(argv) < 2 || argv[0] != "systemctl" {
			return runner.Result{}, false
		}
		switch argv[1] {
		case "list-units":
			return runner.Result{Output: units}, true
		case "list-unit-files":
			return runner.Result{Output: files}, true
		case "show":
			return runner.Result{Output: show}, true
		}
		return runner.Result{}, false
	}
	return detector.Env{Root: root, Runner: f, CustomUnits: custom}, f
}

func ids(svcs []detector.Service) []string {
	var out []string
	for _, s := range svcs {
		out = append(out, s.ID)
	}
	return out
}

func TestUbuntu(t *testing.T) {
	env, f := fixtureEnv(t, "ubuntu2204", "myapp", "ghost", "systemd-journald", "bad name;rm")
	if !New().Detect(env) {
		t.Fatal("systemd not detected")
	}
	svcs, err := New().Services(env)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"generic:apache2", "generic:cron", "generic:myapp", "generic:mysql", "generic:nginx",
		"generic:php7.4-fpm", "generic:php8.4-fpm", "generic:postgresql@14-main", "generic:postgresql@17-main",
		"generic:redis-server", "generic:ssh", "generic:supervisor",
	}
	if got := ids(svcs); !slices.Equal(got, want) {
		t.Fatalf("ids:\n got %v\nwant %v", got, want)
	}
	by := detector.ByID(svcs)

	ng := by["generic:nginx"]
	if ng.Kind != "nginx" || ng.Unit != "nginx.service" || ng.MainBinary != "/usr/sbin/nginx" || ng.MainPID != 1304059 ||
		!slices.Equal(ng.TestCmd, []string{"/usr/sbin/nginx", "-t"}) ||
		!slices.Equal(ng.RestartCmd, []string{"systemctl", "restart", "nginx.service"}) ||
		!slices.Equal(ng.ReloadCmd, []string{"systemctl", "reload", "nginx.service"}) ||
		!slices.Equal(ng.StatusCmd, []string{"systemctl", "is-active", "nginx.service"}) {
		t.Fatalf("nginx = %+v", ng)
	}
	php := by["generic:php8.4-fpm"]
	if php.Kind != "php-fpm" || php.Version != "8.4" ||
		!slices.Equal(php.TestCmd, []string{"/usr/sbin/php-fpm8.4", "-t", "--fpm-config", "/etc/php/8.4/fpm/php-fpm.conf"}) ||
		len(php.Probes) != 1 || php.Probes[0].Address != "/run/php/php8.4-fpm.sock" {
		t.Fatalf("php 8.4 = %+v", php)
	}
	if p := by["generic:php7.4-fpm"]; p.Version != "7.4" || p.TestCmd != nil {
		t.Fatalf("php 7.4 (failed, binary missing) = %+v", p)
	}
	if p := by["generic:postgresql@17-main"]; p.Kind != "postgresql" || p.Version != "17" {
		t.Fatalf("pg = %+v", p)
	}
	if a := by["generic:apache2"]; a.Kind != "apache" || !slices.Equal(a.TestCmd, []string{"/usr/sbin/apachectl", "configtest"}) {
		t.Fatalf("apache = %+v", a)
	}
	if s := by["generic:ssh"]; !s.Protected || s.Kind != "ssh" {
		t.Fatalf("ssh must be protected: %+v", s)
	}
	if m := by["generic:mysql"]; m.ReloadCmd != nil || m.Protected {
		t.Fatalf("mysql = %+v", m)
	}
	if c := by["generic:myapp"]; c.Kind != "custom" || c.MainPID != 4242 {
		t.Fatalf("custom = %+v", c)
	}

	// All three systemctl calls, nothing else, and never anything that changes state.
	for _, c := range f.Calls() {
		if !runner.IsReadOnly(c) {
			t.Fatalf("detector ran a mutating command: %v", c)
		}
	}
}

func TestCentOS7(t *testing.T) {
	env, _ := fixtureEnv(t, "centos7")
	svcs, err := New().Services(env)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"generic:bt", "generic:crond", "generic:httpd", "generic:mariadb", "generic:mendwatch-agent",
		"generic:nginx", "generic:php-fpm", "generic:postgresql-9.6", "generic:redis", "generic:sshd"}
	if got := ids(svcs); !slices.Equal(got, want) {
		t.Fatalf("ids:\n got %v\nwant %v", got, want)
	}
	by := detector.ByID(svcs)
	for id, kind := range map[string]string{"generic:mariadb": "mysql", "generic:httpd": "apache", "generic:crond": "cron", "generic:sshd": "ssh", "generic:bt": "aapanel", "generic:mendwatch-agent": "agent"} {
		if by[id].Kind != kind {
			t.Errorf("%s kind = %q want %q", id, by[id].Kind, kind)
		}
	}
	for _, id := range []string{"generic:sshd", "generic:bt", "generic:mendwatch-agent"} {
		if !by[id].Protected {
			t.Errorf("%s must be protected", id)
		}
	}
	if p := by["generic:postgresql-9.6"]; p.Version != "9.6" {
		t.Errorf("pg version %q", p.Version)
	}
	if n := by["generic:nginx"]; !slices.Equal(n.TestCmd, []string{"/usr/sbin/nginx", "-t", "-c", "/etc/nginx/nginx.conf"}) {
		t.Errorf("nginx test %v", n.TestCmd)
	}
	if p := by["generic:php-fpm"]; p.Version != "" || !slices.Equal(p.TestCmd, []string{"/usr/sbin/php-fpm", "-t"}) {
		t.Errorf("php-fpm %+v", p)
	}
	if b := by["generic:bt"]; b.InitScript != "/etc/rc.d/init.d/bt" {
		t.Errorf("bt init script %q", b.InitScript)
	}
}

// CentOS Stream 10 (captured 2026-12-13) ships Valkey instead of Redis: the
// same protocol under another name.
func TestCentOSStream10(t *testing.T) {
	env, _ := fixtureEnv(t, "centosstream10")
	svcs, err := New().Services(env)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"generic:crond", "generic:mariadb", "generic:mendwatch-agent", "generic:nginx",
		"generic:php-fpm", "generic:sshd", "generic:valkey"}
	if got := ids(svcs); !slices.Equal(got, want) {
		t.Fatalf("ids:\n got %v\nwant %v", got, want)
	}
	by := detector.ByID(svcs)
	if v := by["generic:valkey"]; v.Kind != detector.KindRedis || v.Protected {
		t.Errorf("valkey %+v", v)
	}
	// The unit starts plain /usr/sbin/nginx, so the test uses nginx's default config.
	if n := by["generic:nginx"]; !slices.Equal(n.TestCmd, []string{"/usr/sbin/nginx", "-t"}) {
		t.Errorf("nginx test %v", n.TestCmd)
	}
	if p := by["generic:php-fpm"]; !slices.Equal(p.TestCmd, []string{"/usr/sbin/php-fpm", "-t"}) {
		t.Errorf("php-fpm test %v", p.TestCmd)
	}
}

// The nginx.org package (HestiaCP installs it) starts nginx with
// "-c ${CONFFILE}" and sets CONFFILE in Environment= or /etc/default/nginx.
// Copied literally, the test checked a file named "${CONFFILE}", failed, and
// the healer refused to ever restart a crashed nginx.
func TestStartLineVariablesAreExpandedForTheConfigTest(t *testing.T) {
	root := t.TempDir()
	write := func(p, s string) {
		t.Helper()
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("etc/nginx/nginx.conf", "")
	write("etc/default/nginx", "# Defaults for nginx\nDAEMON_ARGS=\"\"\n\n# CONFFILE=\"/etc/nginx/other.conf\"\n")
	env := detector.Env{Root: root, Runner: runner.NewFake()}
	props := func(environment string) map[string]string {
		return map[string]string{
			"Id":               "nginx.service",
			"ExecStart":        "{ path=/usr/sbin/nginx ; argv[]=/usr/sbin/nginx -c ${CONFFILE} $cmdopts ; ignore_errors=no ; start_time=[n/a] ; stop_time=[n/a] ; pid=0 ; code=(null) ; status=0/0 }",
			"Environment":      environment,
			"EnvironmentFiles": "/etc/default/nginx (ignore_errors=yes)",
		}
	}

	s := service(env, "nginx.service", props("CONFFILE=/etc/nginx/nginx.conf cmdopts="))
	if want := []string{"/usr/sbin/nginx", "-t", "-c", "/etc/nginx/nginx.conf"}; !slices.Equal(s.TestCmd, want) {
		t.Fatalf("test = %q want %q", s.TestCmd, want)
	}

	// The environment file wins over Environment=, as in systemd.
	write("etc/nginx/other.conf", "")
	write("etc/default/nginx", "CONFFILE=\"/etc/nginx/other.conf\"\n")
	s = service(env, "nginx.service", props("CONFFILE=/etc/nginx/nginx.conf cmdopts="))
	if want := []string{"/usr/sbin/nginx", "-t", "-c", "/etc/nginx/other.conf"}; !slices.Equal(s.TestCmd, want) {
		t.Fatalf("test = %q want %q", s.TestCmd, want)
	}

	// A config path the agent cannot resolve or find is not tested at all:
	// a false "invalid config" would block every repair.
	write("etc/default/nginx", "CONFFILE=/etc/nginx/missing.conf\n")
	if s = service(env, "nginx.service", props("")); s.TestCmd != nil {
		t.Fatalf("missing config must not be tested: %q", s.TestCmd)
	}
	p := props("")
	p["EnvironmentFiles"] = ""
	p["ExecStart"] = strings.Replace(p["ExecStart"], "${CONFFILE}", "${CONF}/nginx.conf", 1)
	if s = service(env, "nginx.service", p); s.TestCmd != nil {
		t.Fatalf("unresolved config must not be tested: %q", s.TestCmd)
	}
}

func TestExpandArgs(t *testing.T) {
	vars := map[string]string{"A": "x y", "B": "/etc", "E": ""}
	got := expandArgs([]string{"bin", "$A", "${B}/f.conf", "$E", "-p${B}", "$MISSING"}, vars)
	if want := []string{"bin", "x", "y", "/etc/f.conf", "-p/etc"}; !slices.Equal(got, want) {
		t.Fatalf("got %q want %q", got, want)
	}
	env := parseEnvironment(`CONFFILE=/etc/nginx/nginx.conf cmdopts= "OPTS=-a -b" LANG=C`)
	if env["CONFFILE"] != "/etc/nginx/nginx.conf" || env["cmdopts"] != "" || env["OPTS"] != "-a -b" || env["LANG"] != "C" {
		t.Fatalf("environment = %q", env)
	}
}

func TestListFailure(t *testing.T) {
	f := runner.NewFake()
	if _, err := New().Services(detector.Env{Runner: f}); err == nil {
		t.Fatal("expected error when systemctl fails")
	}
}

func TestVersion(t *testing.T) {
	cases := map[string]string{
		"php8.4-fpm": "8.4", "php74-php-fpm": "7.4", "php-fpm": "", "php-fpm8.1": "", "php81-fpm": "8.1",
	}
	for n, want := range cases {
		if got := version("php-fpm", n); got != want {
			t.Errorf("version(%s) = %q want %q", n, got, want)
		}
	}
	for n, want := range map[string]string{"postgresql@17-main": "17", "postgresql-14": "14", "postgresql-9.6": "9.6", "postgresql": ""} {
		if got := version("postgresql", n); got != want {
			t.Errorf("version(%s) = %q want %q", n, got, want)
		}
	}
}

// CyberPanel 3 on Ubuntu 26.04: OpenLiteSpeed runs as lshttpd.service (with
// lsws and openlitespeed as aliases), next to MariaDB, Redis and Memcached.
func TestCyberPanel(t *testing.T) {
	env, _ := fixtureEnv(t, "cyberpanel")
	svcs, err := New().Services(env)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"generic:cron", "generic:lshttpd", "generic:mariadb", "generic:memcached",
		"generic:mendwatch-agent", "generic:redis-server", "generic:ssh",
	}
	if got := ids(svcs); !slices.Equal(got, want) {
		t.Fatalf("ids:\n got %v\nwant %v", got, want)
	}
	ols := detector.ByID(svcs)["generic:lshttpd"]
	if ols.Kind != detector.KindOLS || ols.Protected || ols.MainPID != 99198 || ols.TestCmd != nil ||
		!slices.Equal(ols.RestartCmd, []string{"systemctl", "restart", "lshttpd.service"}) {
		t.Fatalf("openlitespeed = %+v", ols)
	}
	if !slices.Contains(rules.RepairableKinds, ols.Kind) {
		t.Fatalf("kind %q is not repaired by the default rules", ols.Kind)
	}
}
