package software

import (
	"os"
	"regexp"
	"strings"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/procfs"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
)

// aaPanel builds programs from source under /www/server and records their
// version in version.pl; PHP also ships its version in its own header.
const panelRoot = "/www/server"

var (
	phpDir     = regexp.MustCompile(`^\d{2}$`)
	phpVersion = regexp.MustCompile(`#define PHP_VERSION "(\d+\.\d+\.\d+)`)
	anyVersion = regexp.MustCompile(`\d+(\.\d+)+`)
)

var panelProducts = []struct{ dir, product, label string }{
	{"nginx", "nginx", "nginx"},
	{"apache", "apache", "Apache"},
	{"mysql", "mysql", "MySQL"},
	{"redis", "redis", "Redis"},
	{"pgsql", "postgresql", "PostgreSQL"},
	{"mongodb", "mongodb", "MongoDB"},
}

func phpDirs(fs procfs.FS) []string {
	entries, err := os.ReadDir(fs.Path(panelRoot + "/php"))
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && phpDir.MatchString(e.Name()) {
			out = append(out, panelRoot+"/php/"+e.Name())
		}
	}
	return out
}

func phpFiles(dir string) []string {
	return []string{dir + "/include/php/main/php_version.h", dir + "/version.pl"}
}

func panelVersionFiles(fs procfs.FS) []string {
	var out []string
	for _, p := range panelProducts {
		out = append(out, panelRoot+"/"+p.dir+"/version.pl")
	}
	for _, d := range phpDirs(fs) {
		out = append(out, phpFiles(d)...)
	}
	return out
}

func panelPrograms(fs procfs.FS) []protocol.ComponentTarget {
	var out []protocol.ComponentTarget
	for _, p := range panelProducts {
		dir := panelRoot + "/" + p.dir
		b, err := fs.ReadFile(dir + "/version.pl")
		if err != nil || len(b) > 256 {
			continue
		}
		text := strings.ToLower(string(b))
		v := anyVersion.FindString(text)
		if v == "" {
			continue
		}
		product, label := p.product, p.label
		switch {
		case strings.Contains(text, "mariadb"):
			product, label = "mariadb", "MariaDB"
		case strings.Contains(text, "tengine"), strings.Contains(text, "openresty"), strings.Contains(text, "alisql"),
			strings.Contains(text, "greatsql"), strings.Contains(text, "percona"):
			continue // forks number their versions differently: a match would mean nothing
		}
		out = append(out, program(product, label, v, dir))
	}
	for _, dir := range phpDirs(fs) {
		files := phpFiles(dir)
		v := ""
		if b, err := fs.ReadFile(files[0]); err == nil {
			if m := phpVersion.FindSubmatch(b); m != nil {
				v = string(m[1])
			}
		}
		if b, err := fs.ReadFile(files[1]); v == "" && err == nil && len(b) <= 256 {
			v = anyVersion.FindString(string(b))
		}
		if v == "" {
			// Without its files the directory name still says 7.4: enough for end of life.
			if !fs.Exists(dir + "/sbin/php-fpm") {
				continue
			}
			nn := dir[len(dir)-2:]
			v = nn[:1] + "." + nn[1:]
		}
		out = append(out, program("php", "PHP", v, dir))
	}
	return out
}
