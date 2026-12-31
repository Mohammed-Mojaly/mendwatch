package vulns

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
)

// NVD answers for programs installed from upstream (aaPanel, vendor
// repositories), by the version ranges in the US national database. It keeps a
// copy of each program's records and asks only for what changed.
type NVD struct {
	Endpoints
	Store Store
	Now   time.Time
}

// cpes are the names a program has in NVD; some changed owner over time.
var cpes = map[string][]string{
	"php":        {"php:php"},
	"nginx":      {"f5:nginx_open_source", "f5:nginx", "nginx:nginx"},
	"apache":     {"apache:http_server"},
	"mysql":      {"oracle:mysql", "oracle:mysql_server"},
	"mariadb":    {"mariadb:mariadb"},
	"redis":      {"redis:redis"},
	"postgresql": {"postgresql:postgresql"},
	"mongodb":    {"mongodb:mongodb"},
	"memcached":  {"memcached:memcached"},
	"nodejs":     {"nodejs:node.js"},
}

func (NVD) Name() string { return "nvd" }

func (NVD) Handles(p Package) bool {
	// "7.4" alone cannot be placed in a range of patch versions.
	return p.Ecosystem == protocol.EcosystemSoftware && cpes[p.Name] != nil && (strings.Count(p.Version, ".") >= 2 || p.Name == "postgresql")
}

type nvdRange struct {
	Exact     string `json:"v,omitempty"`
	StartIncl string `json:"si,omitempty"`
	StartExcl string `json:"se,omitempty"`
	EndIncl   string `json:"ei,omitempty"`
	EndExcl   string `json:"ee,omitempty"`
}

type nvdItem struct {
	Title     string     `json:"t,omitempty"`
	Severity  string     `json:"s"`
	Published time.Time  `json:"p"`
	Ranges    []nvdRange `json:"r"`
}

// nvdFeed is the kept copy of one CPE's records.
type nvdFeed struct {
	Full  time.Time          `json:"full"`  // last complete download
	Until time.Time          `json:"until"` // changes are known up to here
	Items map[string]nvdItem `json:"items"`
}

const nvdFullEvery = 7 * 24 * time.Hour

func (s NVD) Lookup(ctx context.Context, packages []Package) (map[Package][]Advisory, error) {
	products := map[string]bool{}
	for _, p := range packages {
		products[p.Name] = true
	}
	var names []string
	for product := range products {
		names = append(names, cpes[product]...)
	}
	slices.Sort(names)
	feeds, err := s.feeds(ctx, names)
	if err != nil {
		return nil, err
	}
	out := make(map[Package][]Advisory, len(packages))
	for _, p := range packages {
		var list []Advisory
		for _, cpe := range cpes[p.Name] {
			for id, item := range feeds[cpe].Items {
				if fixed, ok := item.affects(p.Version); ok {
					list = append(list, Advisory{ID: id, CVEs: []string{id}, Kind: KindVulnerability, Title: item.Title, Severity: item.Severity,
						Fixed: fixed, Published: item.Published, URL: "https://nvd.nist.gov/vuln/detail/" + id})
				}
			}
		}
		list = Merge(list)
		slices.SortFunc(list, func(a, b Advisory) int { return strings.Compare(a.ID, b.ID) })
		out[p] = list
	}
	return out, nil
}

func (i nvdItem) affects(version string) (fixed string, ok bool) {
	for _, r := range i.Ranges {
		if r.Exact != "" {
			if compareGeneric(version, r.Exact) == 0 {
				ok = true
			}
			continue
		}
		if (r.StartIncl != "" && compareGeneric(version, r.StartIncl) < 0) || (r.StartExcl != "" && compareGeneric(version, r.StartExcl) <= 0) ||
			(r.EndIncl != "" && compareGeneric(version, r.EndIncl) > 0) || (r.EndExcl != "" && compareGeneric(version, r.EndExcl) >= 0) {
			continue
		}
		return r.EndExcl, true
	}
	return "", ok
}

func (s NVD) feeds(ctx context.Context, names []string) (map[string]nvdFeed, error) {
	keys := make([]string, len(names))
	for i, n := range names {
		keys[i] = "nvd:" + n
	}
	cached, err := s.Store.Load(ctx, keys)
	if err != nil {
		return nil, err
	}
	out := map[string]nvdFeed{}
	asked := false
	for i, n := range names {
		var f nvdFeed
		if e, ok := cached[keys[i]]; ok {
			_ = json.Unmarshal(e.Data, &f)
		}
		query := url.Values{"virtualMatchString": {"cpe:2.3:a:" + n}}
		full := f.Items == nil || s.Now.Sub(f.Full) >= nvdFullEvery
		if full {
			f = nvdFeed{Full: s.Now, Items: map[string]nvdItem{}}
		} else {
			query.Set("lastModStartDate", f.Until.Add(-time.Hour).UTC().Format("2006-01-02T15:04:05.000Z")) // overlap: records surface late
			query.Set("lastModEndDate", s.Now.UTC().Format("2006-01-02T15:04:05.000Z"))
		}
		for start, total := 0, 1; start < total; {
			if asked {
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(s.NVDPause):
				}
			}
			asked = true
			query.Set("startIndex", fmt.Sprint(start))
			var page nvdPage
			if err := s.fetch(ctx, http.MethodGet, s.NVD+"/rest/json/cves/2.0?"+query.Encode(), "", "", &page); err != nil {
				return nil, err
			}
			for _, v := range page.Vulnerabilities {
				delete(f.Items, v.CVE.ID)
				if item, ok := v.CVE.item(n); ok {
					f.Items[v.CVE.ID] = item
				}
			}
			total = page.TotalResults
			if len(page.Vulnerabilities) == 0 {
				break
			}
			start += len(page.Vulnerabilities)
		}
		if full && len(f.Items) == 0 && n != "oracle:mysql_server" && n != "nginx:nginx" {
			return nil, fmt.Errorf("NVD has no records for %s", n)
		}
		f.Until = s.Now
		if err := s.Store.Save(ctx, map[string]any{keys[i]: f}); err != nil {
			return nil, err
		}
		out[n] = f
	}
	return out, nil
}

type nvdPage struct {
	TotalResults    int `json:"totalResults"`
	Vulnerabilities []struct {
		CVE nvdCVE `json:"cve"`
	} `json:"vulnerabilities"`
}

type nvdMetric struct {
	Type string `json:"type"`
	Data struct {
		Score float64 `json:"baseScore"`
	} `json:"cvssData"`
}

type nvdCVE struct {
	ID           string `json:"id"`
	Published    string `json:"published"`
	Status       string `json:"vulnStatus"`
	Descriptions []struct {
		Lang  string `json:"lang"`
		Value string `json:"value"`
	} `json:"descriptions"`
	Metrics        map[string]json.RawMessage `json:"metrics"`
	Configurations []struct {
		Operator string `json:"operator"`
		Nodes    []struct {
			CPEMatch []struct {
				Vulnerable bool   `json:"vulnerable"`
				Criteria   string `json:"criteria"`
				StartIncl  string `json:"versionStartIncluding"`
				StartExcl  string `json:"versionStartExcluding"`
				EndIncl    string `json:"versionEndIncluding"`
				EndExcl    string `json:"versionEndExcluding"`
			} `json:"cpeMatch"`
		} `json:"nodes"`
	} `json:"configurations"`
}

func (c nvdCVE) item(name string) (nvdItem, bool) {
	if c.Status == "Rejected" {
		return nvdItem{}, false
	}
	var ranges []nvdRange
	prefix := "cpe:2.3:a:" + name + ":"
	for _, conf := range c.Configurations {
		var own []nvdRange
		elsewhere := false
		for _, node := range conf.Nodes {
			for _, m := range node.CPEMatch {
				if !strings.HasPrefix(m.Criteria, prefix) {
					// "PHP, but only together with Windows".
					if conf.Operator == "AND" && !strings.Contains(m.Criteria, ":linux:linux_kernel:") {
						elsewhere = true
					}
					continue
				}
				if !m.Vulnerable {
					continue
				}
				r := nvdRange{StartIncl: m.StartIncl, StartExcl: m.StartExcl, EndIncl: m.EndIncl, EndExcl: m.EndExcl}
				f := strings.Split(strings.TrimPrefix(m.Criteria, prefix), ":")
				if r == (nvdRange{}) {
					// "Any version" is how old records say "unspecified".
					if f[0] == "*" || f[0] == "-" || (len(f) > 1 && f[1] != "*" && f[1] != "-") {
						continue
					}
					r.Exact = f[0]
				}
				own = append(own, r)
			}
		}
		if !elsewhere {
			ranges = append(ranges, own...)
		}
	}
	if len(ranges) == 0 {
		return nvdItem{}, false
	}
	at, _ := time.Parse("2006-01-02T15:04:05.000", c.Published)
	item := nvdItem{Published: at, Ranges: ranges, Severity: c.severity()}
	for _, d := range c.Descriptions {
		if d.Lang == "en" {
			item.Title = clip(d.Value, 200)
			break
		}
	}
	return item, true
}

// severity prefers NVD's own rating ("Primary") over the reporter's.
func (c nvdCVE) severity() string {
	for _, k := range []string{"cvssMetricV31", "cvssMetricV30", "cvssMetricV40", "cvssMetricV2"} {
		var list []nvdMetric
		if json.Unmarshal(c.Metrics[k], &list) != nil || len(list) == 0 {
			continue
		}
		m := list[0]
		if i := slices.IndexFunc(list, func(m nvdMetric) bool { return m.Type == "Primary" }); i >= 0 {
			m = list[i]
		}
		return severityOfScore(m.Data.Score)
	}
	return Unknown
}
