// Package aapanel discovers the services aaPanel installs under /www/server
// and controls through init scripts in /etc/init.d, or through the systemd
// unit newer aaPanel versions install next to the script.
package aapanel

import (
	"bufio"
	"bytes"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/detector"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/procfs"
)

const (
	name      = "aapanel"
	panelDir  = "/www/server/panel"
	serverDir = "/www/server"
	initDir   = "/etc/init.d"
)

// Detector is the aaPanel detector.
type Detector struct{}

// New returns the aaPanel detector.
func New() Detector { return Detector{} }

func (Detector) Name() string { return name }

func (Detector) Detect(env detector.Env) bool { return env.FS().Exists(panelDir) }

func (Detector) Services(env detector.Env) ([]detector.Service, error) {
	fs := env.FS()
	var out []detector.Service
	add := func(s detector.Service, ok bool) {
		if ok {
			out = append(out, s)
		}
	}
	add(nginx(fs))
	add(mysql(fs))
	out = append(out, phpFPM(fs)...)
	add(redis(fs))
	add(apache(fs))
	add(postgres(fs))
	add(simple(fs, "mongodb", detector.KindMongoDB, "/www/server/mongodb/bin/mongod")) // UNVERIFIED: init script and binary path
	add(simple(fs, "memcached", detector.KindMemcached, "/usr/local/memcached/bin/memcached"))
	add(simple(fs, "pure-ftpd", detector.KindFTP, "/www/server/pure-ftpd/sbin/pure-ftpd")) // UNVERIFIED
	add(docker(fs))
	add(panel(fs))
	if fs.Exists("/run/systemd/system") {
		for i := range out {
			inOwnScope(&out[i])
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// base controls a service through its init script but never asks the script
// for status. aaPanel's scripts do not follow LSB exit codes: nginx's "status"
// exits 1 while running and 0 when stopped, and /etc/init.d/bt always exits 0.
// Every call to the nginx script also rewrites nginx.conf with sed. State
// comes from the pid file, the process table or a systemd unit instead.
func base(svcName, kind, script string, reload bool) detector.Service {
	s := detector.Service{
		ID:         name + ":" + svcName,
		Name:       svcName,
		Kind:       kind,
		Detector:   name,
		InitScript: script,
		RestartCmd: []string{script, "restart"},
	}
	if reload {
		s.ReloadCmd = []string{script, "reload"}
	}
	return s
}

func nginx(fs procfs.FS) (detector.Service, bool) {
	script := initDir + "/nginx"
	if !fs.Exists(script) {
		return detector.Service{}, false
	}
	const conf = "/www/server/nginx/conf/nginx.conf"
	s := base("nginx", detector.KindNginx, script, true)
	s.MainBinary = "/www/server/nginx/sbin/nginx"
	// The binary, not "configtest": the init script edits nginx.conf on every call.
	s.TestCmd = []string{s.MainBinary, "-t", "-c", conf}
	s.Version = versionFile(fs, "/www/server/nginx/version.pl")
	s.PidFile = "/www/server/nginx/logs/nginx.pid"
	if p := directive(fs, conf, "pid", " "); p != "" {
		s.PidFile = resolve("/www/server/nginx", p)
	}
	useUnit(fs, &s, "nginx.service")
	return s, true
}

func mysql(fs procfs.FS) (detector.Service, bool) {
	script := initDir + "/mysqld"
	if !fs.Exists(script) {
		return detector.Service{}, false
	}
	s := base("mysql", detector.KindMySQL, script, false)
	s.MainBinary = "/www/server/mysql/bin/mysqld"
	s.Version = versionFile(fs, "/www/server/mysql/version.pl") // UNVERIFIED
	// UNVERIFIED: pid-file from /etc/my.cnf, else the single *.pid in the data dir.
	if p := directive(fs, "/etc/my.cnf", "pid-file", "="); p != "" {
		s.PidFile = p
	} else if pids, _ := globFS(fs, "/www/server/data", ".pid"); len(pids) == 1 {
		s.PidFile = pids[0]
	}
	s.Probes = existingSockets(fs, "/tmp/mysql.sock") // UNVERIFIED fallback when /proc is unreadable
	useUnit(fs, &s, "mysqld.service", "mysql.service", "mariadb.service")
	return s, true
}

var phpDir = regexp.MustCompile(`^[0-9]{2}$`)

func phpFPM(fs procfs.FS) []detector.Service {
	entries, err := os.ReadDir(fs.Path(serverDir + "/php"))
	if err != nil {
		return nil
	}
	var out []detector.Service
	for _, e := range entries {
		nn := e.Name()
		if !e.IsDir() || !phpDir.MatchString(nn) {
			continue
		}
		script := initDir + "/php-fpm-" + nn
		if !fs.Exists(script) {
			continue
		}
		dir := serverDir + "/php/" + nn
		s := base("php-fpm-"+nn, detector.KindPHPFPM, script, true)
		s.Version = nn[:1] + "." + nn[1:]
		s.MainBinary = dir + "/sbin/php-fpm"
		s.TestCmd = []string{s.MainBinary, "-t", "-y", dir + "/etc/php-fpm.conf"}
		// UNVERIFIED default; the pid setting in php-fpm.conf wins when present.
		s.PidFile = dir + "/var/run/php-fpm.pid"
		if p := directive(fs, dir+"/etc/php-fpm.conf", "pid", "="); p != "" {
			s.PidFile = resolve(dir, p)
		}
		s.Probes = existingSockets(fs, "/tmp/php-cgi-"+nn+".sock") // UNVERIFIED
		useUnit(fs, &s, "php-fpm-"+nn+".service")
		out = append(out, s)
	}
	return out
}

func redis(fs procfs.FS) (detector.Service, bool) {
	script := initDir + "/redis"
	if !fs.Exists(script) {
		return detector.Service{}, false
	}
	s := base("redis", detector.KindRedis, script, false)
	s.MainBinary = "/www/server/redis/src/redis-server" // UNVERIFIED
	s.Version = versionFile(fs, "/www/server/redis/version.pl")
	if p := directive(fs, "/www/server/redis/redis.conf", "pidfile", " "); p != "" {
		s.PidFile = p
	}
	useUnit(fs, &s, "redis.service")
	return s, true
}

// UNVERIFIED: aaPanel Apache layout (init script httpd, prefix /www/server/apache).
func apache(fs procfs.FS) (detector.Service, bool) {
	script := initDir + "/httpd"
	if !fs.Exists(script) || !fs.Exists(serverDir+"/apache") {
		return detector.Service{}, false
	}
	s := base("apache", detector.KindApache, script, true)
	s.MainBinary = "/www/server/apache/bin/httpd"
	s.PidFile = "/www/server/apache/logs/httpd.pid"
	if ctl := "/www/server/apache/bin/apachectl"; fs.Exists(ctl) {
		s.TestCmd = []string{ctl, "configtest"}
	}
	return s, true
}

// UNVERIFIED: aaPanel PostgreSQL layout (init script pgsql, prefix /www/server/pgsql).
func postgres(fs procfs.FS) (detector.Service, bool) {
	script := initDir + "/pgsql"
	if !fs.Exists(script) || !fs.Exists(serverDir+"/pgsql") {
		return detector.Service{}, false
	}
	s := base("postgresql", detector.KindPostgreSQL, script, true)
	s.MainBinary = "/www/server/pgsql/bin/postgres"
	return s, true
}

// UNVERIFIED: init script names for MongoDB, Memcached and Pure-FTPd.
func simple(fs procfs.FS, script, kind, binary string) (detector.Service, bool) {
	p := initDir + "/" + script
	if !fs.Exists(p) {
		return detector.Service{}, false
	}
	s := base(script, kind, p, false)
	s.MainBinary = binary
	return s, true
}

// Docker from the distribution (/etc/init.d/docker next to docker.service). Docker is never restarted automatically.
func docker(fs procfs.FS) (detector.Service, bool) {
	p := initDir + "/docker"
	if !fs.Exists(p) {
		return detector.Service{}, false
	}
	s := base("docker", detector.KindDocker, p, false)
	s.MainBinary = "/usr/bin/dockerd"
	s.Unit = "docker.service"
	s.Protected = true
	return s, true
}

// The panel's own service script /etc/init.d/bt (verified on aaPanel, Ubuntu 26.04). Never restarted automatically.
func panel(fs procfs.FS) (detector.Service, bool) {
	p := initDir + "/bt"
	if !fs.Exists(p) {
		return detector.Service{}, false
	}
	s := base("panel", detector.KindPanel, p, false)
	// Recent aaPanel runs the panel as btpanel.service; without it the state is unknown.
	s.Unit = "btpanel.service"
	s.Protected = true
	return s, true
}

// unitDirs are where installers put unit files (not systemd's generator output).
var unitDirs = []string{"/etc/systemd/system", "/usr/lib/systemd/system", "/lib/systemd/system"}

// useUnit switches s to the first of units that aaPanel installed for it: a
// unit file that runs s's own binary. Restarting through the init script
// would start the daemon outside its unit (in the agent's cgroup), leave
// systemd believing it stopped, and for nginx rewrite nginx.conf. A distro
// unit of the same name runs another binary and is ignored.
func useUnit(fs procfs.FS, s *detector.Service, units ...string) {
	for _, u := range units {
		for _, d := range unitDirs {
			b, err := fs.ReadFile(d + "/" + u)
			if err != nil || !bytes.Contains(b, []byte(s.MainBinary)) {
				continue
			}
			s.Unit = u
			s.RestartCmd = []string{"systemctl", "restart", u}
			if s.ReloadCmd != nil {
				s.ReloadCmd = nil
				if bytes.Contains(b, []byte("ExecReload=")) {
					s.ReloadCmd = []string{"systemctl", "reload", u}
				}
			}
			return
		}
	}
}

// inOwnScope runs a restart through an init script in a scope of its own.
// Run directly, the daemon the script starts would live in the agent's
// cgroup: stopping or restarting the agent could take it down, and probes
// would not tell it from the agent. Reloads start no new process.
func inOwnScope(s *detector.Service) {
	if s.Unit != "" || len(s.RestartCmd) == 0 || s.RestartCmd[0] != s.InitScript {
		return
	}
	s.RestartCmd = append([]string{"systemd-run", "--scope", "--description=" + s.Name + " (aaPanel, restarted by Mendwatch)"}, s.RestartCmd...)
}

// directive returns the first value of key in a simple config file, where
// sep separates key and value ("pid /x;" for nginx, "pid = /x" for php-fpm).
func directive(fs procfs.FS, file, key, sep string) string {
	b, err := fs.ReadFile(file)
	if err != nil {
		return ""
	}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		k, v, ok := strings.Cut(line, sep)
		if !ok || strings.TrimSpace(k) != key {
			continue
		}
		v = strings.Trim(strings.TrimSpace(v), ";\"'")
		v = strings.TrimSpace(v)
		if v != "" {
			return v
		}
	}
	return ""
}

func resolve(prefix, p string) string {
	if path.IsAbs(p) {
		return path.Clean(p)
	}
	return path.Join(prefix, p)
}

func versionFile(fs procfs.FS, p string) string {
	b, err := fs.ReadFile(p)
	if err != nil || len(b) > 64 {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func globFS(fs procfs.FS, dir, suffix string) ([]string, error) {
	entries, err := os.ReadDir(fs.Path(dir))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), suffix) {
			out = append(out, dir+"/"+e.Name())
		}
	}
	return out, nil
}

func existingSockets(fs procfs.FS, paths ...string) []detector.Probe {
	var out []detector.Probe
	for _, p := range paths {
		if fs.Exists(p) {
			out = append(out, detector.Probe{Type: "unix", Address: p})
		}
	}
	return out
}
