package vulns

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
)

type memory struct {
	mu   sync.Mutex
	docs map[string]Entry
}

func (m *memory) Load(_ context.Context, keys []string) (map[string]Entry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]Entry{}
	for _, k := range keys {
		if e, ok := m.docs[k]; ok {
			out[k] = e
		}
	}
	return out, nil
}

func (m *memory) Save(_ context.Context, docs map[string]any) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.docs == nil {
		m.docs = map[string]Entry{}
	}
	for k, v := range docs {
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		m.docs[k] = Entry{Data: b, At: now}
	}
	return nil
}

var now = time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)

func serve(t *testing.T, h http.HandlerFunc) Endpoints {
	t.Helper()
	retryPause = time.Millisecond
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return Endpoints{OSV: srv.URL, Packagist: srv.URL, NVD: srv.URL, KEV: srv.URL + "/kev", EOL: srv.URL, HTTP: srv.Client()}
}

func TestCompare(t *testing.T) {
	for _, c := range []struct {
		ecosystem, older, newer string
	}{
		{"Packagist", "4.4.8", "4.4.14"}, {"Packagist", "v3.0.0-beta.1", "3.0.0"}, {"Packagist", "1.0.0-RC1", "1.0.0"},
		{"Packagist", "1.0.0-alpha2", "1.0.0-beta1"}, {"Packagist", "1.0", "1.0.1"}, {"Packagist", "1.0.0", "1.0.0-p1"},
		{"npm", "5.0.0-next.1", "5.0.0"}, {"npm", "4.17.15", "4.17.21"}, {"npm", "9.0.0", "10.0.0"},
		{"Ubuntu:24.04:LTS", "8.3.6-0ubuntu0.24.04.5", "8.3.6-0ubuntu0.24.04.13"}, {"Debian:12", "1.0~rc1-1", "1.0-1"},
		{"Debian:12", "9.9-1", "1:1.0-1"}, {"Debian:12", "8.2.29-1~deb12u1", "8.2.35-1~deb12u1"}, {"Debian:12", "1.22.1-9", "1.22.1-9+deb12u3"},
		{"Rocky Linux:9", "1:3.0.7-27.el9", "1:3.0.7-28.el9_4"}, {"Rocky Linux:9", "1.0~rc1-1", "1.0-1"}, {"AlmaLinux:9", "5.1.8-6.el9", "5.1.8-9.el9"},
		{"Rocky Linux:9", "1.0-1", "1.0^git1-1"},
	} {
		if Compare(c.ecosystem, c.older, c.newer) >= 0 || Compare(c.ecosystem, c.newer, c.older) <= 0 {
			t.Errorf("%s: %s should be older than %s", c.ecosystem, c.older, c.newer)
		}
	}
	for _, v := range [][2]string{{"1.0", "1.0.0"}, {"v2.1.0", "2.1.0"}, {"1.2.3+build5", "1.2.3"}} {
		if Compare("npm", v[0], v[1]) != 0 {
			t.Errorf("%s != %s", v[0], v[1])
		}
	}
}

func TestConstraint(t *testing.T) {
	for _, c := range []struct {
		constraint, version string
		affected            bool
		fixed               string
	}{
		{">=4.3.2,<4.4.14", "4.4.8", true, "4.4.14"},
		{">=4.3.2,<4.4.14", "4.4.14", false, ""},
		{">=4.3.2,<4.4.14", "4.3.1", false, ""},
		{">=3.0.0-beta.1,<3.5.2|<2.12.7", "2.12.6", true, "2.12.7"},
		{">=3.0.0-beta.1,<3.5.2 || <2.12.7", "3.4.0", true, "3.5.2"},
		{">=3.0.0-beta.1,<=3.8.2|>=4.0.0-beta.1,<=4.3.3", "4.3.3", true, ""},
		{"1.2.*", "1.2.9", true, ""}, {"1.2.*", "1.20.0", false, ""},
		{"*", "9.9.9", true, ""}, {"=1.0.0", "1.0.0", true, ""}, {"", "1.0.0", false, ""}, {"^1.0", "1.0.0", false, ""},
	} {
		affected, fixed := matchConstraint(c.constraint, c.version)
		if affected != c.affected || fixed != c.fixed {
			t.Errorf("%q with %s: %v %q", c.constraint, c.version, affected, fixed)
		}
	}
}

func TestSeverityOfVector(t *testing.T) {
	for vector, want := range map[string]string{
		"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H":                        Critical, // 9.8
		"CVSS:3.1/AV:N/AC:H/PR:N/UI:N/S:U/C:H/I:H/A:H":                        High,     // 8.1
		"CVSS:3.1/AV:N/AC:L/PR:N/UI:R/S:C/C:L/I:L/A:N":                        Medium,   // 6.1
		"CVSS:3.1/AV:L/AC:H/PR:H/UI:R/S:U/C:L/I:N/A:N":                        Low,
		"CVSS:4.0/AV:N/AC:H/AT:P/PR:N/UI:N/VC:H/VI:H/VA:H/SC:N/SI:N/SA:N":     Critical,
		"CVSS:4.0/AV:L/AC:L/AT:N/PR:L/UI:N/VC:L/VI:N/VA:N/SC:N/SI:N/SA:N/E:X": Medium,
		"something else": Unknown,
	} {
		if got := severityOfVector(vector); got != want {
			t.Errorf("%s: %s, want %s", vector, got, want)
		}
	}
}

func TestMergeJoinsNames(t *testing.T) {
	got := Merge(
		[]Advisory{{ID: "GHSA-1", Aliases: []string{"CVE-2026-1001"}, Severity: Medium, Title: "a", Fixed: "1.2"}, {ID: "GHSA-9", Severity: Low, Title: "other"}},
		[]Advisory{{ID: "PKSA-1", Aliases: []string{"GHSA-1"}, Severity: Critical, Fixed: "1.3"}},
	)
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	var a Advisory
	for _, g := range got {
		if g.ID == "CVE-2026-1001" {
			a = g
		}
	}
	if a.Severity != Critical || a.Fixed != "1.3" || a.Title != "a" || strings.Join(a.Aliases, " ") != "GHSA-1 PKSA-1" {
		t.Errorf("%+v", a)
	}
}

func TestLevel(t *testing.T) {
	for _, c := range []struct {
		a         Advisory
		target    string
		exploited bool
		want      string
	}{
		{Advisory{Severity: Critical}, protocol.TargetApp, false, "critical"},
		{Advisory{Severity: Medium}, protocol.TargetApp, true, "critical"},
		{Advisory{Severity: High}, protocol.TargetApp, false, "warning"},
		{Advisory{Severity: Unknown}, protocol.TargetApp, false, "warning"},
		{Advisory{Severity: Medium}, protocol.TargetApp, false, ""},
		{Advisory{Severity: Critical}, protocol.TargetSystem, true, ""}, // no fix to install
		{Advisory{Severity: Critical, Fixed: "1"}, protocol.TargetSystem, false, "critical"},
		{Advisory{Severity: Unknown, Fixed: "1"}, protocol.TargetSystem, false, ""},
		{Advisory{Severity: High, Kind: KindEOL}, protocol.TargetSystem, false, "warning"},
	} {
		if got := Level(c.a, c.target, c.exploited); got != c.want {
			t.Errorf("%+v: %q, want %q", c, got, c.want)
		}
	}
}

func TestOSV(t *testing.T) {
	php := Package{"Ubuntu:24.04:LTS", "php8.3", "8.3.6-0ubuntu0.24.04.5"}
	linux := Package{"Ubuntu:24.04:LTS", "linux", "6.8.0-49.49"}
	lodash := Package{"npm", "lodash", "4.17.15"}
	module := Package{"AlmaLinux:9", "php", "8.0.30-1.el9_2"}
	records := map[string]string{
		"UBUNTU-CVE-2026-1001": `{"id":"UBUNTU-CVE-2026-1001","modified":"2026-12-01T00:00:00Z","upstream":["CVE-2026-1001"],"details":"RCE",
			"severity":[{"type":"CVSS_V3","score":"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H"},{"type":"Ubuntu","score":"high"}],
			"affected":[{"package":{"ecosystem":"Ubuntu:22.04:LTS","name":"php8.3"},"ranges":[{"type":"ECOSYSTEM","events":[{"introduced":"0"},{"fixed":"9"}]}]},
			{"package":{"ecosystem":"Ubuntu:24.04:LTS","name":"php8.3"},"ranges":[{"type":"ECOSYSTEM","events":[{"introduced":"0"},{"fixed":"8.3.6-0ubuntu0.24.04.13"}]}]}]}`,
		"UBUNTU-CVE-2026-1002": `{"id":"UBUNTU-CVE-2026-1002","affected":[{"package":{"ecosystem":"Ubuntu:24.04:LTS","name":"php8.3"},"ranges":[{"type":"ECOSYSTEM","events":[{"introduced":"0"}]}]}]}`,
		"UBUNTU-CVE-2026-1007": `{"id":"UBUNTU-CVE-2026-1007","upstream":["CVE-2026-1007"],"affected":[{"package":{"ecosystem":"Ubuntu:24.04:LTS","name":"linux"},"ranges":[{"type":"ECOSYSTEM","events":[{"introduced":"0"},{"fixed":"6.8.0-60.60"}]}]}]}`,
		"GHSA-x": `{"id":"GHSA-x","summary":"Prototype pollution","aliases":["CVE-2026-1005"],"database_specific":{"severity":"MODERATE"},
			"affected":[{"package":{"ecosystem":"npm","name":"lodash"},"ranges":[{"type":"SEMVER","events":[{"introduced":"3.0.0"},{"fixed":"3.9.9"},{"introduced":"4.0.0"},{"fixed":"4.17.21"}]}]}]}`,
		"GHSA-w":      `{"id":"GHSA-w","withdrawn":"2026-01-01T00:00:00Z","affected":[{"package":{"ecosystem":"npm","name":"lodash"}}]}`,
		"ALSA-2026:1": `{"id":"ALSA-2026:1","summary":"Important: php:8.1 security update","affected":[{"package":{"ecosystem":"AlmaLinux:9","name":"php"},"ranges":[{"type":"ECOSYSTEM","events":[{"introduced":"0"},{"fixed":"8.1.14-1.module_el9.1.0+15"}]}]}]}`,
	}
	downloads := 0
	var mu sync.Mutex
	broken := false
	e := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/querybatch" {
			var q struct{ Queries []osvQuery }
			_ = json.NewDecoder(r.Body).Decode(&q)
			var results []string
			for _, x := range q.Queries {
				switch {
				case x.Package.Name == "php8.3" && x.PageToken == "":
					results = append(results, `{"vulns":[{"id":"UBUNTU-CVE-2026-1001","modified":"2026-12-01T00:00:00Z"},{"id":"USN-1-1","modified":"2026-12-01T00:00:00Z"}],"next_page_token":"p2"}`)
				case x.Package.Name == "php8.3":
					results = append(results, `{"vulns":[{"id":"UBUNTU-CVE-2026-1002","modified":"2026-12-01T00:00:00Z"}]}`)
				case x.Package.Name == "linux":
					results = append(results, `{"vulns":[{"id":"UBUNTU-CVE-2026-1006"},{"id":"UBUNTU-CVE-2026-1007"}]}`)
				case x.Package.Name == "lodash":
					results = append(results, `{"vulns":[{"id":"GHSA-x"},{"id":"GHSA-w"},{"id":"GHSA-gone"}]}`)
				default:
					results = append(results, `{"vulns":[{"id":"ALSA-2026:1"}]}`)
				}
			}
			fmt.Fprintf(w, `{"results":[%s]}`, strings.Join(results, ","))
			return
		}
		mu.Lock()
		downloads++
		mu.Unlock()
		if broken {
			http.Error(w, "down", http.StatusBadGateway)
			return
		}
		rec, ok := records[strings.TrimPrefix(r.URL.Path, "/v1/vulns/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, rec)
	})
	src := OSV{Endpoints: e, Store: &memory{}, Exploited: map[string]bool{"CVE-2026-1007": true}}
	all := []Package{php, linux, lodash, module}
	got, err := src.Lookup(t.Context(), all)
	if err != nil {
		t.Fatal(err)
	}
	if l := got[php]; len(l) != 1 || l[0].Fixed != "8.3.6-0ubuntu0.24.04.13" || l[0].Severity != High || l[0].Title != "RCE" || Merge(l)[0].ID != "CVE-2026-1001" {
		t.Errorf("php: %+v", l)
	}
	if l := got[linux]; len(l) != 1 || l[0].CVEs[0] != "CVE-2026-1007" {
		t.Errorf("only exploited kernel problems count: %+v", l)
	}
	if l := got[lodash]; len(l) != 1 || l[0].Fixed != "4.17.21" || l[0].Severity != Medium {
		t.Errorf("lodash: %+v", l)
	}
	if l := got[module]; len(l) != 0 {
		t.Errorf("another module stream: %+v", l)
	}

	before := downloads
	if _, err := src.Lookup(t.Context(), []Package{php}); err != nil || downloads != before {
		t.Errorf("unchanged records were downloaded again: %d, %v", downloads-before, err)
	}
	broken = true
	src.Store = &memory{}
	if _, err := src.Lookup(t.Context(), all); err == nil {
		t.Error("a failing source must not look like a clean result")
	}
}

func TestPackagist(t *testing.T) {
	answer := `{"advisories":{"livewire/livewire":[{"advisoryId":"PKSA-knp3","remoteId":"GHSA-cj62","title":"RCE","link":"https://github.com/livewire/livewire/security/advisories/GHSA-cj62",
		"cve":null,"affectedVersions":">=4.3.2,<4.4.14","reportedAt":"2026-12-29 03:31:59","severity":"critical","sources":[{"remoteId":"GHSA-cj62"},{"remoteId":"livewire/x.yaml"}]}]}}`
	e := serve(t, func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Method != http.MethodPost || len(r.PostForm["packages[]"]) == 0 {
			t.Errorf("%s %v", r.Method, r.PostForm)
		}
		fmt.Fprint(w, answer)
	})
	old, fixed := Package{"Packagist", "livewire/livewire", "4.4.8"}, Package{"Packagist", "livewire/livewire", "4.4.14"}
	got, err := Packagist{e}.Lookup(t.Context(), []Package{old, fixed})
	if err != nil {
		t.Fatal(err)
	}
	if l := got[old]; len(l) != 1 || l[0].Severity != Critical || l[0].Fixed != "4.4.14" || Merge(l)[0].ID != "GHSA-cj62" || Merge(l)[0].Aliases[0] != "PKSA-knp3" {
		t.Errorf("%+v", l)
	}
	if len(got[fixed]) != 0 {
		t.Errorf("fixed version: %+v", got[fixed])
	}
	answer = `{"advisories":[]}`
	if got, err := (Packagist{e}).Lookup(t.Context(), []Package{old}); err != nil || len(got[old]) != 0 {
		t.Errorf("empty answer: %v %v", got, err)
	}
}

func TestNVD(t *testing.T) {
	record := func(id, config string) string {
		return fmt.Sprintf(`{"cve":{"id":%q,"published":"2026-10-21T00:00:00.000","vulnStatus":"Analyzed","descriptions":[{"lang":"en","value":"Bad"}],
			"metrics":{"cvssMetricV31":[{"type":"Secondary","cvssData":{"baseScore":5}},{"type":"Primary","cvssData":{"baseScore":9.8}}]},"configurations":[%s]}}`, id, config)
	}
	const php = "cpe:2.3:a:php:php:%s:*:*:*:*:*:*:*"
	var queries []string
	changed := ""
	e := serve(t, func(w http.ResponseWriter, r *http.Request) {
		queries = append(queries, r.URL.RawQuery)
		if r.URL.Query().Has("lastModStartDate") {
			fmt.Fprintf(w, `{"totalResults":1,"vulnerabilities":[%s]}`, changed)
			return
		}
		all := []string{
			record("CVE-2026-1001", `{"nodes":[{"cpeMatch":[{"vulnerable":true,"criteria":"`+fmt.Sprintf(php, "*")+`","versionStartIncluding":"7.3.0","versionEndExcluding":"8.2.35"},
				{"vulnerable":true,"criteria":"`+fmt.Sprintf(php, "*")+`","versionStartIncluding":"8.3.0","versionEndExcluding":"8.3.36"}]}]}`),
			record("CVE-2024-4577", `{"operator":"AND","nodes":[{"cpeMatch":[{"vulnerable":true,"criteria":"`+fmt.Sprintf(php, "*")+`","versionEndExcluding":"9"}]},
				{"cpeMatch":[{"vulnerable":false,"criteria":"cpe:2.3:o:microsoft:windows:-:*:*:*:*:*:*:*"}]}]}`),
			record("CVE-2007-1", `{"nodes":[{"cpeMatch":[{"vulnerable":true,"criteria":"`+fmt.Sprintf(php, "*")+`"}]}]}`),
			record("CVE-2022-1", `{"nodes":[{"cpeMatch":[{"vulnerable":true,"criteria":"`+fmt.Sprintf(php, "7.4.33")+`"}]}]}`),
		}
		start := 0
		_, _ = fmt.Sscan(r.URL.Query().Get("startIndex"), &start)
		end := min(start+3, len(all)) // two pages
		fmt.Fprintf(w, `{"totalResults":%d,"vulnerabilities":[%s]}`, len(all), strings.Join(all[start:end], ","))
	})
	old, patched := Package{protocol.EcosystemSoftware, "php", "7.4.33"}, Package{protocol.EcosystemSoftware, "php", "8.3.36"}
	src := NVD{Endpoints: e, Store: &memory{}, Now: now}
	if src.Handles(Package{protocol.EcosystemSoftware, "php", "7.4"}) {
		t.Error("7.4 says nothing about the patch version")
	}
	got, err := src.Lookup(t.Context(), []Package{old, patched})
	if err != nil {
		t.Fatal(err)
	}
	if l := got[old]; len(l) != 2 || l[0].ID != "CVE-2022-1" || l[1].ID != "CVE-2026-1001" || l[1].Fixed != "8.2.35" || l[1].Severity != Critical {
		t.Errorf("7.4.33: %+v", l)
	}
	if len(got[patched]) != 0 || len(queries) != 2 {
		t.Errorf("8.3.36: %+v after %d queries", got[patched], len(queries))
	}

	// Later runs ask only for changes: the fix turned out to be incomplete.
	changed = record("CVE-2026-1002", `{"nodes":[{"cpeMatch":[{"vulnerable":true,"criteria":"`+fmt.Sprintf(php, "*")+`","versionStartIncluding":"8.3.0","versionEndExcluding":"8.3.37"}]}]}`)
	src.Now = now.Add(15 * time.Minute)
	if got, err = src.Lookup(t.Context(), []Package{patched}); err != nil || len(got[patched]) != 1 || len(queries) != 3 {
		t.Errorf("update: %+v %v after %d queries", got[patched], err, len(queries))
	}
}

func TestEndOfLife(t *testing.T) {
	requests := 0
	e := serve(t, func(w http.ResponseWriter, r *http.Request) {
		requests++
		fmt.Fprint(w, `{"result":{"releases":[{"name":"8.6","isEol":false,"eolFrom":"2030-12-31","releaseDate":"2027-11-19"},{"name":"8.4","isEol":false,"eolFrom":"2028-12-31"},
			{"name":"8.2","isEol":false,"eolFrom":"2027-01-31"},{"name":"7.4","isEol":true,"eolFrom":"2022-11-28"}]}}`)
	})
	src := EOL{Endpoints: e, Store: &memory{}, Now: now}
	p := func(v string) Package { return Package{protocol.EcosystemSoftware, "php", v} }
	got, err := src.Lookup(t.Context(), []Package{p("7.4.33"), p("8.2.30"), p("8.4.1"), p("7.40.1")})
	if err != nil {
		t.Fatal(err)
	}
	if l := got[p("7.4.33")]; len(l) != 1 || l[0].Kind != KindEOL || l[0].Title != "PHP 7.4 stopped getting security fixes on 2022-11-28" || l[0].Fixed != "8.4" {
		t.Errorf("7.4: %+v", l)
	}
	if l := got[p("8.2.30")]; len(l) != 1 || l[0].Kind != KindEOLSoon {
		t.Errorf("8.2: %+v", l)
	}
	if len(got[p("8.4.1")])+len(got[p("7.40.1")]) != 0 {
		t.Errorf("supported: %+v", got)
	}
	if _, err := src.Lookup(t.Context(), []Package{p("7.4.33")}); err != nil || requests != 1 {
		t.Errorf("dates were downloaded again: %d requests, %v", requests, err)
	}
}

func TestKnownKeepsTheLastList(t *testing.T) {
	ok := true
	e := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if !ok {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprint(w, `{"vulnerabilities":[{"cveID":"CVE-2026-1001"}]}`)
	})
	store := &memory{}
	if k, err := Known(t.Context(), e, store); err != nil || !k["CVE-2026-1001"] {
		t.Fatal(k, err)
	}
	ok = false
	if k, err := Known(t.Context(), e, store); err == nil || !k["CVE-2026-1001"] {
		t.Fatal(k, err)
	}
}
