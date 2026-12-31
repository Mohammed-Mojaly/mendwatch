package software

import (
	"bufio"
	"bytes"
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/procfs"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/runner"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
)

// pkg is one installed distribution or vendor package.
type pkg struct {
	name, version         string // binary package
	source, sourceVersion string
	vendor                string // maintainer or RPM vendor
}

// systemPackages splits the package database in two: packages the distribution
// maintains, which its own advisories cover, and well-known programs from other
// repositories (sury, nginx.org, PGDG...), which follow the upstream version.
func systemPackages(ctx context.Context, fs procfs.FS, r runner.Runner, osr map[string]string) (protocol.ComponentTarget, []protocol.ComponentTarget) {
	id, version := osr["ID"], osr["VERSION_ID"]
	name := osr["PRETTY_NAME"]
	if name == "" {
		name = strings.TrimSpace(id + " " + version)
	}
	sys := protocol.ComponentTarget{Key: "system", Kind: protocol.TargetSystem, Name: name}
	if id != "" && version != "" {
		product := id
		if id == "centos" && strings.Contains(osr["NAME"], "Stream") {
			product = "centos-stream"
		}
		sys.Components = append(sys.Components, protocol.Component{Ecosystem: protocol.EcosystemOS, Name: product, Version: version})
	}

	var programs []protocol.ComponentTarget
	eco := ecosystem(id, version, osr["VERSION"])
	add := func(p pkg, own bool, name, version string) {
		if own {
			if eco != "" {
				sys.Components = append(sys.Components, protocol.Component{Ecosystem: eco, Name: name, Version: version})
			}
			return
		}
		if prog, ok := upstream(p); ok {
			programs = append(programs, prog)
		}
	}
	if status, err := fs.ReadFile("/var/lib/dpkg/status"); err == nil && len(status) > 0 {
		kernel := ""
		if b, err := fs.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
			kernel = strings.TrimSpace(string(b))
		}
		for _, p := range parseDpkg(status) {
			if kernelSource.MatchString(p.source) {
				// Old kernels stay installed after an update: only the running one counts.
				if kernel != "" && (p.name == "linux-image-"+kernel || p.name == "linux-image-unsigned-"+kernel) && eco != "" {
					sys.Components = append(sys.Components, protocol.Component{Ecosystem: eco, Name: kernelName(p.source), Version: p.sourceVersion})
				}
				continue
			}
			add(p, distroDeb(id, p), p.source, p.sourceVersion)
		}
		return sys, programs
	}
	if r != nil && (fs.Exists("/var/lib/rpm") || fs.Exists("/usr/lib/sysimage/rpm")) {
		res := r.Run(ctx, time.Minute, "rpm", "-qa", "--qf", `%{NAME}\t%{EPOCH}\t%{VERSION}-%{RELEASE}\t%{VENDOR}\n`)
		if res.OK() {
			for _, p := range parseRPM(res.Output) {
				if strings.HasPrefix(p.name, "kernel") {
					continue // several stay installed, and dnf names the running one differently
				}
				add(p, distroRPM(id, p), p.name, p.version)
			}
		}
	}
	return sys, programs
}

// ecosystem is the distribution's name in the OSV database, or "" when OSV has none.
func ecosystem(id, version, long string) string {
	major, _, _ := strings.Cut(version, ".")
	switch id {
	case "ubuntu":
		if strings.Contains(long, "LTS") {
			return "Ubuntu:" + version + ":LTS"
		}
		return "Ubuntu:" + version
	case "debian":
		return "Debian:" + major
	case "almalinux":
		return "AlmaLinux:" + major
	case "rocky":
		return "Rocky Linux:" + major
	}
	return ""
}

// parseDpkg reads the installed packages from a dpkg status file.
func parseDpkg(b []byte) []pkg {
	var out []pkg
	var p pkg
	installed := false
	flush := func() {
		if installed && p.name != "" && p.version != "" {
			if p.source == "" {
				p.source = p.name
			}
			if p.sourceVersion == "" {
				p.sourceVersion = p.version
			}
			out = append(out, p)
		}
		p, installed = pkg{}, false
	}
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			flush()
			continue
		}
		k, v, ok := strings.Cut(line, ": ")
		if !ok || line[0] == ' ' {
			continue
		}
		switch k {
		case "Package":
			p.name = v
		case "Status":
			installed = strings.HasSuffix(v, " installed")
		case "Version":
			p.version = v
		case "Maintainer":
			p.vendor = v
		case "Source": // "php8.3" or "linux-signed (6.8.0-49.49)" when the versions differ
			name, ver, ok := strings.Cut(v, " (")
			p.source = name
			if ok {
				p.sourceVersion = strings.TrimSuffix(ver, ")")
			}
		}
	}
	flush()
	return out
}

func parseRPM(out string) []pkg {
	var list []pkg
	for _, line := range strings.Split(out, "\n") {
		f := strings.Split(line, "\t")
		if len(f) != 4 || f[0] == "gpg-pubkey" {
			continue
		}
		v := f[2]
		if f[1] != "" && f[1] != "(none)" && f[1] != "0" {
			v = f[1] + ":" + v
		}
		list = append(list, pkg{name: f[0], version: v, source: f[0], sourceVersion: v, vendor: f[3]})
	}
	return list
}

var kernelSource = regexp.MustCompile(`^linux(-(signed|meta|restricted|hwe|aws|azure|gcp|gke|oracle|kvm|lowlatency|raspi|ibm|oem|realtime|riscv|nvidia).*)?$`)

// kernelName turns the source of a signed kernel image into the kernel's own:
// linux-signed → linux, linux-signed-aws → linux-aws, linux-signed-amd64 → linux.
func kernelName(source string) string {
	n := strings.Replace(source, "-signed", "", 1)
	switch n {
	case "linux-amd64", "linux-arm64":
		return "linux"
	}
	return n
}

// vendorVersion marks Debian-style packages built outside the distribution:
// sury, MariaDB, PGDG, nginx.org ("1.28.0-1~bookworm") and similar.
var vendorVersion = regexp.MustCompile(`sury|\.gbp|\+maria|pgdg|nodesource|~(buster|bullseye|bookworm|trixie|forky|focal|jammy|noble|resolute)|(\d|\+)(buster|bullseye|bookworm|trixie|focal|jammy|noble)\d*$`)

func distroDeb(id string, p pkg) bool {
	if vendorVersion.MatchString(p.version) {
		return false
	}
	if id == "ubuntu" {
		return strings.Contains(p.vendor, "ubuntu.com") || strings.Contains(p.vendor, "canonical.com")
	}
	for _, v := range []string{"nginx.com", "nginx.org", "mariadb.", "oracle.com", "redis.", "nodesource", "docker.com", "litespeedtech"} {
		if strings.Contains(strings.ToLower(p.vendor), v) {
			return false
		}
	}
	return true
}

func distroRPM(id string, p pkg) bool {
	switch id {
	case "almalinux":
		return strings.Contains(p.vendor, "AlmaLinux")
	case "rocky":
		return strings.Contains(p.vendor, "Rocky")
	case "centos":
		return strings.Contains(p.vendor, "CentOS")
	}
	return false
}

// programs maps the main package of a vendor repository to its upstream name.
var programs = []struct {
	re      *regexp.Regexp
	product string
	label   string
}{
	{regexp.MustCompile(`^(php\d\.\d-common|lsphp\d\d|lsphp\d\d-common|php-common|php\d\d-php-common)$`), "php", "PHP"},
	{regexp.MustCompile(`^nginx$`), "nginx", "nginx"},
	{regexp.MustCompile(`^(mariadb-server|MariaDB-server)$`), "mariadb", "MariaDB"},
	{regexp.MustCompile(`^mysql-community-server$`), "mysql", "MySQL"},
	{regexp.MustCompile(`^(redis-server|redis)$`), "redis", "Redis"},
	{regexp.MustCompile(`^(postgresql-\d+|postgresql\d+-server)$`), "postgresql", "PostgreSQL"},
	{regexp.MustCompile(`^(apache2|httpd)$`), "apache", "Apache"},
	{regexp.MustCompile(`^nodejs$`), "nodejs", "Node.js"},
	{regexp.MustCompile(`^memcached$`), "memcached", "Memcached"},
	{regexp.MustCompile(`^mongodb-org-server$`), "mongodb", "MongoDB"},
}

var plainVersion = regexp.MustCompile(`^\d+(\.\d+)+`)

func upstream(p pkg) (protocol.ComponentTarget, bool) {
	v := p.version
	if _, after, ok := strings.Cut(v, ":"); ok {
		v = after
	}
	if v = plainVersion.FindString(v); v == "" {
		return protocol.ComponentTarget{}, false
	}
	for _, m := range programs {
		if m.re.MatchString(p.name) {
			return program(m.product, m.label, v, ""), true
		}
	}
	return protocol.ComponentTarget{}, false
}

// program is a target for one program. The key leaves out the patch version, so
// an update changes the target instead of replacing it.
func program(product, label, version, path string) protocol.ComponentTarget {
	line := version
	if f := strings.SplitN(version, ".", 3); len(f) >= 2 {
		line = f[0] + "." + f[1]
	}
	key := "software:" + product
	if path != "" {
		key += ":" + path
	} else if product == "php" || product == "postgresql" { // several versions run side by side
		key += ":" + line
	}
	return protocol.ComponentTarget{Key: key, Kind: protocol.TargetSoftware, Name: label + " " + version, Path: path,
		Components: []protocol.Component{{Ecosystem: protocol.EcosystemSoftware, Name: product, Version: version}}}
}
