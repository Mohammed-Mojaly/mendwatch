package software

import (
	"context"
	"encoding/json"
	"io"
	"net/url"
	"os"
	"path"
	"strings"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/procfs"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
)

// projectRoots are where hosting panels and people put sites.
var projectRoots = []string{"/www/wwwroot", "/var/www", "/srv", "/opt", "/home", "/usr/share/nginx"}

const (
	maxDepth    = 6
	maxDirs     = 100_000
	maxProjects = 400
	maxLockFile = 64 << 20
)

// skipDirs never hold a project of their own, or hold copies of old ones.
var skipDirs = map[string]bool{
	"node_modules": true, "vendor": true, "storage": true, "cache": true, "tmp": true, "logs": true, "log": true,
	"backup": true, "backups": true, "uploads": true, "Recycle_bin": true, "lost+found": true, "containerd": true,
}

// project is a directory with installed libraries.
type project struct{ dir string }

func (p project) composer() (installed, lock string) {
	return p.dir + "/vendor/composer/installed.json", p.dir + "/composer.lock"
}

func (p project) npm() (installed, lock string) {
	return p.dir + "/node_modules/.package-lock.json", p.dir + "/package-lock.json"
}

func (p project) files() []string {
	a, b := p.composer()
	c, d := p.npm()
	return []string{a, b, c, d}
}

func findProjects(ctx context.Context, fs procfs.FS) []project {
	var out []project
	dirs := 0
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		if ctx.Err() != nil || dirs >= maxDirs || len(out) >= maxProjects {
			return
		}
		dirs++
		entries, err := os.ReadDir(fs.Path(dir))
		if err != nil {
			return
		}
		names := make(map[string]os.DirEntry, len(entries))
		for _, e := range entries {
			names[e.Name()] = e
		}
		_, composer := names["composer.lock"]
		_, npm := names["package-lock.json"]
		if composer || npm || fs.Exists(dir+"/vendor/composer/installed.json") {
			out = append(out, project{dir: dir})
		}
		// Zero-downtime deployments keep old releases next to a "current" link:
		// only the live one counts.
		_, current := names["current"]
		if current && fs.Exists(dir+"/current") {
			walk(dir+"/current", depth+1)
		}
		if depth >= maxDepth {
			return
		}
		for _, e := range entries {
			n := e.Name()
			if !e.IsDir() || strings.HasPrefix(n, ".") || skipDirs[n] || n == "current" || (current && n == "releases") {
				continue
			}
			walk(path.Join(dir, n), depth+1)
		}
	}
	for _, r := range projectRoots {
		walk(r, 0)
	}
	return out
}

// read lists the libraries installed in the project.
func (p project) read(fs procfs.FS) (protocol.ComponentTarget, bool) {
	t := protocol.ComponentTarget{Key: "app:" + p.dir, Kind: protocol.TargetApp, Name: projectName(p.dir), Path: p.dir}
	installed, lock := p.composer()
	// vendor/ is what runs; the lock file only says what should be there.
	if b := readBounded(fs, installed); b != nil {
		t.Components = append(t.Components, composerInstalled(b)...)
	} else if b := readBounded(fs, lock); b != nil {
		t.Components = append(t.Components, composerLock(b)...)
	}
	installed, lock = p.npm()
	if b := readBounded(fs, installed); b != nil {
		t.Components = append(t.Components, npmLock(b)...)
	} else if fs.Exists(p.dir + "/node_modules") {
		// Without node_modules the packages were only used to build elsewhere.
		if b := readBounded(fs, lock); b != nil {
			t.Components = append(t.Components, npmLock(b)...)
		}
	}
	return t, len(t.Components) > 0
}

// projectName is the last telling part of the path: /home/shop/web/shop.com/public_html → shop.com.
func projectName(dir string) string {
	parts := strings.Split(strings.Trim(dir, "/"), "/")
	for i := len(parts) - 1; i > 0; i-- {
		switch parts[i] {
		case "current", "public_html", "htdocs", "html", "public", "httpdocs", "app", "src", "backend", "frontend", "web", "www":
			continue
		}
		return parts[i]
	}
	return dir
}

func readBounded(fs procfs.FS, p string) []byte {
	f, err := os.Open(fs.Path(p))
	if err != nil {
		return nil
	}
	defer f.Close()
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() || fi.Size() > maxLockFile {
		return nil
	}
	b, err := io.ReadAll(io.LimitReader(f, maxLockFile))
	if err != nil {
		return nil
	}
	return b
}

type composerPackage struct {
	Name            string `json:"name"`
	Version         string `json:"version"`
	NotificationURL string `json:"notification-url"`
}

func composerComponents(list []composerPackage) []protocol.Component {
	var out []protocol.Component
	for _, p := range list {
		// Packagist sets this URL; a private repository or a local path does not.
		if !strings.HasPrefix(p.NotificationURL, "https://packagist.org/") {
			continue
		}
		v := strings.TrimPrefix(p.Version, "v")
		if v == "" || v[0] < '0' || v[0] > '9' { // dev-main has no version to compare
			continue
		}
		out = append(out, protocol.Component{Ecosystem: "Packagist", Name: strings.ToLower(p.Name), Version: v})
	}
	return out
}

func composerInstalled(b []byte) []protocol.Component {
	var v2 struct {
		Packages []composerPackage `json:"packages"`
	}
	if json.Unmarshal(b, &v2) == nil {
		return composerComponents(v2.Packages)
	}
	var v1 []composerPackage // Composer 1
	_ = json.Unmarshal(b, &v1)
	return composerComponents(v1)
}

func composerLock(b []byte) []protocol.Component {
	var lock struct {
		Packages []composerPackage `json:"packages"`
	}
	if json.Unmarshal(b, &lock) != nil {
		return nil
	}
	return composerComponents(lock.Packages)
}

type npmDep struct {
	Version      string            `json:"version"`
	Resolved     string            `json:"resolved"`
	Name         string            `json:"name"`
	Dev          bool              `json:"dev"`
	Link         bool              `json:"link"`
	Dependencies map[string]npmDep `json:"dependencies"`
}

// npmLock reads a package-lock.json. Development dependencies are left out:
// they build the site but do not serve it.
func npmLock(b []byte) []protocol.Component {
	var lock struct {
		Packages     map[string]npmDep `json:"packages"`
		Dependencies map[string]npmDep `json:"dependencies"`
	}
	if json.Unmarshal(b, &lock) != nil {
		return nil
	}
	var out []protocol.Component
	add := func(name string, d npmDep) {
		if name == "" || d.Dev || d.Link || !publicNPM(name, d.Resolved) || d.Version == "" || d.Version[0] < '0' || d.Version[0] > '9' {
			return
		}
		out = append(out, protocol.Component{Ecosystem: "npm", Name: name, Version: d.Version})
	}
	if len(lock.Packages) > 0 {
		for key, d := range lock.Packages {
			i := strings.LastIndex(key, "node_modules/")
			if i < 0 { // the project itself or a workspace
				continue
			}
			name := key[i+len("node_modules/"):]
			if d.Name != "" { // installed under an alias
				name = d.Name
			}
			add(name, d)
		}
		return out
	}
	var old func(deps map[string]npmDep) // lockfile version 1
	old = func(deps map[string]npmDep) {
		for name, d := range deps {
			add(name, d)
			old(d.Dependencies)
		}
	}
	old(lock.Dependencies)
	return out
}

// publicNPM keeps the names of private packages on the server. A bundled
// package has no address; a scoped one may then be private.
func publicNPM(name, resolved string) bool {
	if resolved == "" {
		return !strings.HasPrefix(name, "@")
	}
	u, err := url.Parse(resolved)
	if err != nil {
		return false
	}
	switch u.Hostname() {
	case "registry.npmjs.org", "registry.yarnpkg.com", "registry.npmmirror.com":
		return true
	}
	return false
}
