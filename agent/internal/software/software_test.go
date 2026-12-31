package software

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/procfs"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/runner"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
)

const packagist = `"notification-url":"https://packagist.org/downloads/"`

func write(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for p, c := range files {
		if err := (procfs.Fixture{Root: root}).WriteFile(p, c); err != nil {
			t.Fatal(err)
		}
	}
}

func byKey(targets []protocol.ComponentTarget) map[string]map[string]string {
	out := map[string]map[string]string{}
	for _, t := range targets {
		m := map[string]string{}
		for _, c := range t.Components {
			m[c.Ecosystem+"/"+c.Name] = c.Version
		}
		out[t.Key] = m
	}
	return out
}

func expect(t *testing.T, got map[string]map[string]string, key string, want map[string]string) {
	t.Helper()
	if len(got[key]) != len(want) {
		t.Errorf("%s: got %v, want %v", key, got[key], want)
		return
	}
	for k, v := range want {
		if got[key][k] != v {
			t.Errorf("%s %s: got %q, want %q", key, k, got[key][k], v)
		}
	}
}

func TestDebianPackages(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{
		"/etc/os-release":            "ID=ubuntu\nVERSION_ID=\"24.04\"\nVERSION=\"24.04.3 LTS (Noble Numbat)\"\nPRETTY_NAME=\"Ubuntu 24.04.3 LTS\"\n",
		"/proc/sys/kernel/osrelease": "6.8.0-49-generic\n",
		"/var/lib/dpkg/status": `Package: libssl3t64
Status: install ok installed
Maintainer: Ubuntu Developers <ubuntu-devel-discuss@lists.ubuntu.com>
Source: openssl
Version: 3.0.13-0ubuntu3.4
Description: libs
 Package: not-a-field

Package: removed
Status: deinstall ok config-files
Maintainer: Ubuntu Developers <ubuntu-devel-discuss@lists.ubuntu.com>
Version: 1.0

Package: linux-image-6.8.0-49-generic
Status: install ok installed
Maintainer: Canonical Kernel Team <kernel-team@lists.ubuntu.com>
Source: linux-signed
Version: 6.8.0-49.49

Package: linux-image-6.8.0-31-generic
Status: install ok installed
Maintainer: Canonical Kernel Team <kernel-team@lists.ubuntu.com>
Source: linux-signed
Version: 6.8.0-31.31

Package: php8.3-common
Status: install ok installed
Maintainer: Debian PHP Maintainers <team+pkg-php@tracker.debian.org>
Source: php8.3
Version: 8.3.30-1+ubuntu24.04.1+deb.sury.org+1

Package: company-internal-tool
Status: install ok installed
Maintainer: Someone <dev@company.example>
Version: 2.0.0
`,
	})
	targets, changed := (&Scanner{Root: root}).Scan(context.Background())
	if !changed {
		t.Fatal("first scan reported no change")
	}
	got := byKey(targets)
	expect(t, got, "system", map[string]string{
		"os/ubuntu": "24.04", "Ubuntu:24.04:LTS/openssl": "3.0.13-0ubuntu3.4", "Ubuntu:24.04:LTS/linux": "6.8.0-49.49",
	})
	expect(t, got, "software:php:8.3", map[string]string{"software/php": "8.3.30"})
	if len(got) != 2 {
		t.Errorf("targets: %v", got)
	}
}

func TestDistributionOrVendorPackage(t *testing.T) {
	for _, c := range []struct {
		id, version, vendor string
		own                 bool
	}{
		{"debian", "8.2.29-1~deb12u1", "Debian PHP Maintainers <team+pkg-php@tracker.debian.org>", true},
		{"debian", "8.3.30-1+0~20260710.60+debian12~1.gbp1a2b", "Debian PHP Maintainers <team+pkg-php@tracker.debian.org>", false},
		{"debian", "1.28.0-1~bookworm", "NGINX Packaging <nginx-packaging@f5.com>", false},
		{"debian", "1.22.1-9+deb12u3", "Debian Nginx Maintainers <pkg-nginx-maintainers@alioth-lists.debian.net>", true},
		{"debian", "17.2-1.pgdg120+1", "Debian PostgreSQL Maintainers <team+postgresql@tracker.debian.org>", false},
		{"debian", "1:11.4.2+maria~deb12", "MariaDB Developers <maria-developers@lists.launchpad.net>", false},
		{"ubuntu", "8.0.36-0ubuntu0.22.04.1", "Ubuntu Developers <ubuntu-devel-discuss@lists.ubuntu.com>", true},
		{"ubuntu", "8.4.3-1ubuntu24.04", "MySQL Release Engineering <mysql-build@oss.oracle.com>", false},
	} {
		if got := distroDeb(c.id, pkg{version: c.version, vendor: c.vendor}); got != c.own {
			t.Errorf("%s %s: distribution=%v", c.id, c.version, got)
		}
	}
}

func TestRPMPackages(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{
		"/etc/os-release":           "ID=\"almalinux\"\nVERSION_ID=\"9.4\"\nNAME=\"AlmaLinux\"\n",
		"/var/lib/rpm/rpmdb.sqlite": "x",
	})
	f := runner.NewFake()
	f.SetOutput("openssl-libs\t1\t3.0.7-27.el9\tAlmaLinux\nbash\t(none)\t5.1.8-9.el9\tAlmaLinux\nkernel-core\t(none)\t5.14.0-1.el9\tAlmaLinux\n"+
		"php-common\t(none)\t8.3.30-1.el9.remi\tRemi's RPM repository\n",
		"rpm", "-qa", "--qf", `%{NAME}\t%{EPOCH}\t%{VERSION}-%{RELEASE}\t%{VENDOR}\n`)
	targets, _ := (&Scanner{Root: root, Runner: runner.ReadOnly{Inner: f}}).Scan(context.Background())
	got := byKey(targets)
	expect(t, got, "system", map[string]string{"os/almalinux": "9.4", "AlmaLinux:9/openssl-libs": "1:3.0.7-27.el9", "AlmaLinux:9/bash": "5.1.8-9.el9"})
	expect(t, got, "software:php:8.3", map[string]string{"software/php": "8.3.30"})
}

func TestPanelPrograms(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{
		"/www/server/nginx/version.pl":                        "1.24.0\n",
		"/www/server/mysql/version.pl":                        "mariadb_10.11.6",
		"/www/server/redis/version.pl":                        "7.2.4",
		"/www/server/php/74/include/php/main/php_version.h":   "#define PHP_MAJOR_VERSION 7\n#define PHP_VERSION \"7.4.33\"\n",
		"/www/server/php/83/version.pl":                       "8.3.30",
		"/www/server/php/56/sbin/php-fpm":                     "",
		"/www/server/php/80/etc/left-over-after-uninstalling": "",
	})
	targets, _ := (&Scanner{Root: root}).Scan(context.Background())
	got := byKey(targets)
	expect(t, got, "software:nginx:/www/server/nginx", map[string]string{"software/nginx": "1.24.0"})
	expect(t, got, "software:mariadb:/www/server/mysql", map[string]string{"software/mariadb": "10.11.6"})
	expect(t, got, "software:redis:/www/server/redis", map[string]string{"software/redis": "7.2.4"})
	expect(t, got, "software:php:/www/server/php/74", map[string]string{"software/php": "7.4.33"})
	expect(t, got, "software:php:/www/server/php/83", map[string]string{"software/php": "8.3.30"})
	expect(t, got, "software:php:/www/server/php/56", map[string]string{"software/php": "5.6"})
	if len(got) != 6 {
		t.Errorf("targets: %v", got)
	}
}

func TestProjects(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{
		// vendor/ wins over the lock file, and private packages stay private.
		"/www/wwwroot/shop.com/composer.lock": `{"packages":[{"name":"livewire/livewire","version":"v4.4.14",` + packagist + `}]}`,
		"/www/wwwroot/shop.com/vendor/composer/installed.json": `{"packages":[{"name":"livewire/livewire","version":"v4.4.0",` + packagist + `},
			{"name":"company/secret","version":"1.0.0"},{"name":"foo/bar","version":"dev-main",` + packagist + `}]}`,
		"/www/wwwroot/shop.com/package-lock.json": `{"packages":{"node_modules/vite":{"version":"5.0.0","resolved":"https://registry.npmjs.org/vite/-/vite-5.0.0.tgz"}}}`,
		// A node app: runtime packages only.
		"/home/api/app/package-lock.json": `{}`,
		"/home/api/app/node_modules/.package-lock.json": `{"packages":{"":{"version":"1.0.0"},
			"node_modules/express":{"version":"4.17.1","resolved":"https://registry.npmjs.org/express/-/express-4.17.1.tgz"},
			"node_modules/express/node_modules/@scope/dep":{"version":"2.0.0","resolved":"https://registry.npmjs.org/@scope/dep/-/dep-2.0.0.tgz"},
			"node_modules/jest":{"version":"29.0.0","dev":true,"resolved":"https://registry.npmjs.org/jest/-/jest-29.0.0.tgz"},
			"node_modules/@company/ui":{"version":"1.0.0","resolved":"https://npm.company.example/ui.tgz"}}}`,
		// Only the live release of a zero-downtime deployment counts.
		"/var/www/blog/releases/1/composer.lock": `{"packages":[{"name":"laravel/framework","version":"v9.0.0",` + packagist + `}]}`,
		"/var/www/blog/releases/2/composer.lock": `{"packages":[{"name":"laravel/framework","version":"v11.0.0",` + packagist + `}]}`,
	})
	if err := os.Symlink("releases/2", filepath.Join(root, "/var/www/blog/current")); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	s := &Scanner{Root: root, Now: func() time.Time { return now }}
	targets, _ := s.Scan(context.Background())
	got := byKey(targets)
	expect(t, got, "app:/www/wwwroot/shop.com", map[string]string{"Packagist/livewire/livewire": "4.4.0"})
	expect(t, got, "app:/home/api/app", map[string]string{"npm/express": "4.17.1", "npm/@scope/dep": "2.0.0"})
	expect(t, got, "app:/var/www/blog/current", map[string]string{"Packagist/laravel/framework": "11.0.0"})
	if len(got) != 3 {
		t.Errorf("targets: %v", got)
	}

	if _, changed := s.Scan(context.Background()); changed {
		t.Error("nothing changed, but the scan says so")
	}
	write(t, root, map[string]string{"/www/wwwroot/shop.com/vendor/composer/installed.json": `{"packages":[{"name":"livewire/livewire","version":"v4.4.14",` + packagist + `}]}`})
	targets, changed := s.Scan(context.Background())
	if !changed {
		t.Fatal("an updated library went unnoticed")
	}
	expect(t, byKey(targets), "app:/www/wwwroot/shop.com", map[string]string{"Packagist/livewire/livewire": "4.4.14"})

	// A new project is found at the next walk.
	write(t, root, map[string]string{"/var/www/new/composer.lock": `{"packages":[{"name":"a/b","version":"1.0.0",` + packagist + `}]}`})
	now = now.Add(2 * time.Hour)
	if targets, changed = s.Scan(context.Background()); !changed || len(targets) != 4 {
		t.Errorf("new project: changed=%v targets=%d", changed, len(targets))
	}
}

func TestProjectName(t *testing.T) {
	for dir, want := range map[string]string{
		"/www/wwwroot/shop.com":              "shop.com",
		"/home/u/web/shop.com/public_html":   "shop.com",
		"/var/www/blog/current":              "blog",
		"/home/cloud/htdocs/api.example.com": "api.example.com",
	} {
		if got := projectName(dir); got != want {
			t.Errorf("%s: %q", dir, got)
		}
	}
}
