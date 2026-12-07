package aapanel

import (
	"os"
	"slices"
	"testing"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/detector"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/procfs"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/runner"
)

func env(root string) detector.Env {
	return detector.Env{Root: root, Runner: runner.NewFake()}
}

func TestDetect(t *testing.T) {
	if !New().Detect(env("testdata/aapanel")) {
		t.Fatal("aaPanel tree not detected")
	}
	if New().Detect(env("testdata/empty")) {
		t.Fatal("empty tree detected as aaPanel")
	}
}

func TestServices(t *testing.T) {
	svcs, err := New().Services(env("testdata/aapanel"))
	if err != nil {
		t.Fatal(err)
	}
	byID := detector.ByID(svcs)
	var ids []string
	for _, s := range svcs {
		ids = append(ids, s.ID)
	}
	want := []string{"aapanel:mysql", "aapanel:nginx", "aapanel:panel", "aapanel:php-fpm-74", "aapanel:php-fpm-82", "aapanel:php-fpm-83", "aapanel:redis"}
	if !slices.Equal(ids, want) {
		t.Fatalf("ids = %v, want %v (php 56 has no init script and must be skipped)", ids, want)
	}

	ng := byID["aapanel:nginx"]
	if ng.Kind != "nginx" || ng.Version != "1.24.0" || ng.PidFile != "/www/server/nginx/logs/nginx.pid" ||
		!slices.Equal(ng.TestCmd, []string{"/www/server/nginx/sbin/nginx", "-t", "-c", "/www/server/nginx/conf/nginx.conf"}) ||
		!slices.Equal(ng.RestartCmd, []string{"/etc/init.d/nginx", "restart"}) ||
		!slices.Equal(ng.ReloadCmd, []string{"/etc/init.d/nginx", "reload"}) ||
		ng.StatusCmd != nil || ng.Protected {
		t.Fatalf("nginx = %+v", ng)
	}

	php := byID["aapanel:php-fpm-82"]
	if php.Kind != "php-fpm" || php.Version != "8.2" || php.Name != "php-fpm-82" ||
		php.PidFile != "/www/server/php/82/run/php-fpm.pid" ||
		!slices.Equal(php.TestCmd, []string{"/www/server/php/82/sbin/php-fpm", "-t", "-y", "/www/server/php/82/etc/php-fpm.conf"}) ||
		len(php.Probes) != 1 || php.Probes[0].Address != "/tmp/php-cgi-82.sock" {
		t.Fatalf("php 82 = %+v", php)
	}
	if v := byID["aapanel:php-fpm-74"]; v.Version != "7.4" || v.PidFile != "/www/server/php/74/var/run/php-fpm.pid" || len(v.Probes) != 0 {
		t.Fatalf("php 74 = %+v", v)
	}

	my := byID["aapanel:mysql"]
	if my.PidFile != "/www/server/data/host.pid" || my.TestCmd != nil || my.ReloadCmd != nil || len(my.Probes) != 1 {
		t.Fatalf("mysql = %+v", my)
	}
	if r := byID["aapanel:redis"]; r.PidFile != "/www/server/redis/redis.pid" {
		t.Fatalf("redis = %+v", r)
	}
	if p := byID["aapanel:panel"]; !p.Protected || p.Kind != "aapanel" || p.Unit != "btpanel.service" || p.StatusCmd != nil {
		t.Fatalf("panel = %+v", p)
	}
}

func TestMergeWithGeneric(t *testing.T) {
	e := env("testdata/aapanel")
	panel, _ := New().Services(e)
	generic := []detector.Service{
		{ID: "generic:nginx", Kind: "nginx", Detector: "generic", MainBinary: "/etc/init.d/nginx", InitScript: "/etc/init.d/nginx"},
		{ID: "generic:redis", Kind: "redis", Detector: "generic", MainBinary: "/usr/bin/redis-server"},
		{ID: "generic:ssh", Kind: "ssh", Detector: "generic", MainBinary: "/usr/sbin/sshd", Protected: true},
	}
	merged := detector.Merge(e, panel, generic)
	byID := detector.ByID(merged)
	if _, ok := byID["generic:nginx"]; ok {
		t.Fatal("generic nginx (sysv wrapper of the panel script) must be dropped")
	}
	if _, ok := byID["generic:redis"]; !ok {
		t.Fatal("a distro redis with another binary is a different service and must be kept")
	}
	if _, ok := byID["generic:ssh"]; !ok {
		t.Fatal("generic ssh must be kept")
	}
}

// Newer aaPanel (7.x, seen on Ubuntu 26.04 in 2026-12) installs a unit next
// to the init script. The agent must restart through it.
func TestServicesPreferAaPanelsOwnUnits(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("testdata/aapanel")); err != nil {
		t.Fatal(err)
	}
	fx := procfs.Fixture{Root: root}
	for _, err := range []error{
		// Captured from aaPanel's nginx 1.28 install.
		fx.WriteFile("/etc/systemd/system/nginx.service", `[Unit]
Description=nginx - high performance web server (BT Panel)
[Service]
Type=forking
PIDFile=/www/server/nginx/logs/nginx.pid
ExecStartPre=-/www/server/nginx/sbin/nginx -t -c /www/server/nginx/conf/nginx.conf
ExecStart=/www/server/nginx/sbin/nginx -c /www/server/nginx/conf/nginx.conf
ExecReload=/bin/kill -s HUP $MAINPID
ExecStop=/bin/kill -s QUIT $MAINPID
`),
		// A distro unit of the same name runs another binary: not aaPanel's.
		fx.WriteFile("/usr/lib/systemd/system/redis.service", "[Service]\nExecStart=/usr/bin/redis-server /etc/redis/redis.conf\n"),
		os.MkdirAll(root+"/run/systemd/system", 0o755), // systemd is running
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	byID := detector.ByID(must(New().Services(env(root))))
	ng := byID["aapanel:nginx"]
	if ng.Unit != "nginx.service" || ng.InitScript != "/etc/init.d/nginx" ||
		!slices.Equal(ng.RestartCmd, []string{"systemctl", "restart", "nginx.service"}) ||
		!slices.Equal(ng.ReloadCmd, []string{"systemctl", "reload", "nginx.service"}) {
		t.Fatalf("nginx = %+v", ng)
	}
	// No unit of its own: the init script runs in a scope of its own.
	if r := byID["aapanel:redis"]; r.Unit != "" ||
		!slices.Equal(r.RestartCmd, []string{"systemd-run", "--scope", "--description=redis (aaPanel, restarted by Mendwatch)", "/etc/init.d/redis", "restart"}) {
		t.Fatalf("redis must ignore the distro unit: %+v", r)
	}
	if p := byID["aapanel:php-fpm-82"]; p.RestartCmd[0] != "systemd-run" || !slices.Equal(p.ReloadCmd, []string{"/etc/init.d/php-fpm-82", "reload"}) {
		t.Fatalf("php 82 = %+v", p)
	}
}

func must(s []detector.Service, err error) []detector.Service {
	if err != nil {
		panic(err)
	}
	return s
}
