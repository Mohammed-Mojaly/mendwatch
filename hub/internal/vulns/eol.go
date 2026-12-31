package vulns

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
)

// EOL reads support dates from endoflife.date.
type EOL struct {
	Endpoints
	Store Store
	Now   time.Time
}

const (
	// EOLSoon is how long before the end of support people are told.
	EOLSoon = 90 * 24 * time.Hour
	// eolFresh is how long a product's dates are kept; they rarely move.
	eolFresh = 6 * time.Hour
)

type eolProduct struct{ slug, label string }

var eolProducts = map[string]map[string]eolProduct{
	protocol.EcosystemOS: {
		"ubuntu": {"ubuntu", "Ubuntu"}, "debian": {"debian", "Debian"}, "almalinux": {"almalinux", "AlmaLinux"},
		"rocky": {"rocky-linux", "Rocky Linux"}, "centos": {"centos", "CentOS"}, "centos-stream": {"centos-stream", "CentOS Stream"},
	},
	protocol.EcosystemSoftware: {
		"php": {"php", "PHP"}, "nginx": {"nginx", "nginx"}, "apache": {"apache-http-server", "Apache"}, "mysql": {"mysql", "MySQL"},
		"mariadb": {"mariadb", "MariaDB"}, "redis": {"redis", "Redis"}, "postgresql": {"postgresql", "PostgreSQL"},
		"mongodb": {"mongodb", "MongoDB"}, "memcached": {"memcached", "Memcached"}, "nodejs": {"nodejs", "Node.js"},
	},
	"Packagist": {
		"laravel/framework": {"laravel", "Laravel"}, "livewire/livewire": {"livewire", "Livewire"},
		"symfony/framework-bundle": {"symfony", "Symfony"}, "drupal/core": {"drupal", "Drupal"},
	},
}

func (EOL) Name() string { return "endoflife" }

func (EOL) Handles(p Package) bool { _, ok := eolProducts[p.Ecosystem][p.Name]; return ok }

type eolRelease struct {
	Name    string `json:"name"`
	IsEOL   bool   `json:"isEol"`
	EOLFrom string `json:"eolFrom"`
	Release string `json:"releaseDate"`
}

func (s EOL) Lookup(ctx context.Context, packages []Package) (map[Package][]Advisory, error) {
	slugs := map[string]bool{}
	for _, p := range packages {
		slugs[eolProducts[p.Ecosystem][p.Name].slug] = true
	}
	keys := make([]string, 0, len(slugs))
	for slug := range slugs {
		keys = append(keys, "eol:"+slug)
	}
	slices.Sort(keys)
	cached, err := s.Store.Load(ctx, keys)
	if err != nil {
		return nil, err
	}
	releases := map[string][]eolRelease{}
	for _, key := range keys {
		slug := strings.TrimPrefix(key, "eol:")
		var list []eolRelease
		if e, ok := cached[key]; ok && s.Now.Sub(e.At) < eolFresh && json.Unmarshal(e.Data, &list) == nil && len(list) > 0 {
			releases[slug] = list
			continue
		}
		var answer struct {
			Result struct {
				Releases []eolRelease `json:"releases"`
			} `json:"result"`
		}
		if err := s.fetch(ctx, http.MethodGet, s.EOL+"/api/v1/products/"+slug, "", "", &answer); err != nil {
			return nil, err
		}
		if len(answer.Result.Releases) == 0 {
			return nil, errors.New("endoflife.date has no releases for " + slug)
		}
		releases[slug] = answer.Result.Releases
		if err := s.Store.Save(ctx, map[string]any{key: answer.Result.Releases}); err != nil {
			return nil, err
		}
	}
	out := make(map[Package][]Advisory, len(packages))
	for _, p := range packages {
		out[p] = nil
		prod := eolProducts[p.Ecosystem][p.Name]
		if a, ok := endOfLife(prod, p.Version, releases[prod.slug], s.Now); ok {
			out[p] = []Advisory{a}
		}
	}
	return out, nil
}

func endOfLife(prod eolProduct, version string, releases []eolRelease, now time.Time) (Advisory, bool) {
	var r *eolRelease
	for i := range releases {
		n := releases[i].Name
		if (version == n || strings.HasPrefix(version, n+".")) && (r == nil || len(n) > len(r.Name)) {
			r = &releases[i]
		}
	}
	if r == nil {
		return Advisory{}, false
	}
	at, err := time.Parse(time.DateOnly, r.EOLFrom)
	dated := err == nil
	a := Advisory{Severity: High, URL: "https://endoflife.date/" + prod.slug, Published: at}
	name := prod.label + " " + r.Name
	switch {
	case r.IsEOL || (dated && now.After(at.Add(24*time.Hour))):
		a.ID, a.Kind = "eol:"+prod.slug+"-"+r.Name, KindEOL
		a.Title = name + " no longer gets security fixes"
		if dated {
			a.Title = fmt.Sprintf("%s stopped getting security fixes on %s", name, r.EOLFrom)
		}
	case dated && at.Sub(now) <= EOLSoon:
		a.ID, a.Kind, a.Severity = "eol-soon:"+prod.slug+"-"+r.Name, KindEOLSoon, Medium
		a.Title = fmt.Sprintf("%s stops getting security fixes on %s", name, r.EOLFrom)
	default:
		return Advisory{}, false
	}
	a.Fixed = successor(r.Name, releases, now)
	return a, true
}

// successor is the nearest later release with a year of support left.
func successor(current string, releases []eolRelease, now time.Time) string {
	best := ""
	for _, r := range releases {
		if at, err := time.Parse(time.DateOnly, r.EOLFrom); r.IsEOL || (err == nil && at.Sub(now) < 360*24*time.Hour) || compareGeneric(r.Name, current) <= 0 {
			continue
		}
		if at, err := time.Parse(time.DateOnly, r.Release); err == nil && at.After(now) {
			continue
		}
		if best == "" || compareGeneric(r.Name, best) < 0 {
			best = r.Name
		}
	}
	return best
}
