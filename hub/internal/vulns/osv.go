package vulns

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

// OSV asks osv.dev: npm and Composer libraries and the distributions' packages.
type OSV struct {
	Endpoints
	Store Store
	// Exploited limits what is reported for kernels, whose advisories run into
	// the thousands, to the ones attackers use.
	Exploited map[string]bool
}

func (OSV) Name() string { return "osv" }

func (OSV) Handles(p Package) bool {
	if p.Ecosystem == "npm" || p.Ecosystem == "Packagist" {
		return true
	}
	return isDistro(p.Ecosystem)
}

func isDistro(ecosystem string) bool {
	name, _, ok := strings.Cut(ecosystem, ":")
	return ok && (name == "Ubuntu" || name == "Debian" || name == "AlmaLinux" || name == "Rocky Linux")
}

type osvQuery struct {
	Package struct {
		Name      string `json:"name"`
		Ecosystem string `json:"ecosystem"`
	} `json:"package"`
	Version   string `json:"version"`
	PageToken string `json:"page_token,omitempty"`
}

type osvRef struct {
	ID       string    `json:"id"`
	Modified time.Time `json:"modified"`
}

type osvEvent struct {
	Introduced   string `json:"introduced,omitempty"`
	Fixed        string `json:"fixed,omitempty"`
	LastAffected string `json:"last_affected,omitempty"`
}

type osvAffected struct {
	Package struct {
		Name      string `json:"name"`
		Ecosystem string `json:"ecosystem"`
	} `json:"package"`
	Ranges []struct {
		Type   string     `json:"type"`
		Events []osvEvent `json:"events"`
	} `json:"ranges,omitempty"`
}

// osvRecord is the part of an advisory that is kept.
type osvRecord struct {
	ID        string     `json:"id"`
	Modified  time.Time  `json:"modified"`
	Published time.Time  `json:"published"`
	Withdrawn *time.Time `json:"withdrawn,omitempty"`
	Summary   string     `json:"summary,omitempty"`
	Details   string     `json:"details,omitempty"`
	Aliases   []string   `json:"aliases,omitempty"`
	Upstream  []string   `json:"upstream,omitempty"`
	Severity  []struct {
		Type  string `json:"type"`
		Score string `json:"score"`
	} `json:"severity,omitempty"`
	Affected         []osvAffected `json:"affected"`
	DatabaseSpecific struct {
		Severity any `json:"severity,omitempty"`
	} `json:"database_specific"`
}

const (
	osvBatch    = 1000
	osvParallel = 32
	osvMaxPages = 20
)

func (s OSV) Lookup(ctx context.Context, packages []Package) (map[Package][]Advisory, error) {
	refs, err := s.query(ctx, packages)
	if err != nil {
		return nil, err
	}
	wanted := map[string]time.Time{}
	for _, list := range refs {
		for _, r := range list {
			wanted[r.ID] = r.Modified
		}
	}
	records, err := s.records(ctx, wanted)
	if err != nil {
		return nil, err
	}
	out := make(map[Package][]Advisory, len(packages))
	for _, p := range packages {
		out[p] = nil
		for _, r := range refs[p] {
			if rec, ok := records[r.ID]; ok {
				if a, ok := rec.advisory(p); ok && (a.Fixed != "" || !isDistro(p.Ecosystem) || Exploited(a, s.Exploited)) {
					out[p] = append(out[p], a)
				}
			}
		}
	}
	return out, nil
}

// query returns which advisories affect each package.
func (s OSV) query(ctx context.Context, packages []Package) (map[Package][]osvRef, error) {
	type item struct {
		p    Package
		page string
	}
	var todo []item
	for _, p := range packages {
		todo = append(todo, item{p: p})
	}
	out := map[Package][]osvRef{}
	for page := 0; len(todo) > 0; page++ {
		if page == osvMaxPages {
			return nil, errors.New("osv.dev keeps sending more pages")
		}
		var next []item
		for batch := range slices.Chunk(todo, osvBatch) {
			var body struct {
				Queries []osvQuery `json:"queries"`
			}
			for _, it := range batch {
				q := osvQuery{Version: it.p.Version, PageToken: it.page}
				q.Package.Name, q.Package.Ecosystem = it.p.Name, it.p.Ecosystem
				body.Queries = append(body.Queries, q)
			}
			raw, _ := json.Marshal(body)
			var answer struct {
				Results []struct {
					Vulns []osvRef `json:"vulns"`
					Next  string   `json:"next_page_token"`
				} `json:"results"`
			}
			if err := s.fetch(ctx, http.MethodPost, s.OSV+"/v1/querybatch", "application/json", string(raw), &answer); err != nil {
				return nil, err
			}
			if len(answer.Results) != len(batch) {
				return nil, fmt.Errorf("osv.dev answered %d of %d questions", len(answer.Results), len(batch))
			}
			for i, r := range answer.Results {
				for _, v := range r.Vulns {
					if s.relevant(batch[i].p, v.ID) {
						out[batch[i].p] = append(out[batch[i].p], v)
					}
				}
				if r.Next != "" {
					next = append(next, item{p: batch[i].p, page: r.Next})
				}
			}
		}
		todo = next
	}
	return out, nil
}

func (s OSV) relevant(p Package, id string) bool {
	if !isDistro(p.Ecosystem) {
		return true
	}
	// Security notices repeat the per-CVE records.
	for _, prefix := range []string{"USN-", "DSA-", "DLA-", "LSN-"} {
		if strings.HasPrefix(id, prefix) {
			return false
		}
	}
	if p.Name == "linux" || strings.HasPrefix(p.Name, "linux-") {
		return slices.ContainsFunc(cves(id), func(c string) bool { return s.Exploited[c] })
	}
	return true
}

// records loads the advisories, downloading only the new and changed ones.
func (s OSV) records(ctx context.Context, wanted map[string]time.Time) (map[string]osvRecord, error) {
	keys := make([]string, 0, len(wanted))
	for id := range wanted {
		keys = append(keys, "osv:"+id)
	}
	cached, err := s.Store.Load(ctx, keys)
	if err != nil {
		return nil, err
	}
	out := make(map[string]osvRecord, len(wanted))
	var missing []string
	for id, modified := range wanted {
		if e, ok := cached["osv:"+id]; ok {
			var r osvRecord
			if json.Unmarshal(e.Data, &r) == nil && !r.Modified.Before(modified) {
				out[id] = r
				continue
			}
		}
		missing = append(missing, id)
	}
	slices.Sort(missing)
	for chunk := range slices.Chunk(missing, 500) { // saved as it goes: a restart does not start over
		fresh, err := s.download(ctx, chunk, wanted)
		docs := make(map[string]any, len(fresh))
		for id, r := range fresh {
			out[id] = r
			docs["osv:"+id] = r
		}
		if saveErr := s.Store.Save(ctx, docs); saveErr != nil {
			return nil, saveErr
		}
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s OSV) download(ctx context.Context, idList []string, wanted map[string]time.Time) (map[string]osvRecord, error) {
	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		out   = map[string]osvRecord{}
		first error
		slots = make(chan struct{}, osvParallel)
	)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	for _, id := range idList {
		slots <- struct{}{}
		if ctx.Err() != nil {
			break
		}
		wg.Go(func() {
			defer func() { <-slots }()
			var r osvRecord
			err := s.fetch(ctx, http.MethodGet, s.OSV+"/v1/vulns/"+url.PathEscape(id), "", "", &r)
			if errors.Is(err, errNotFound) { // removed between the two requests
				return
			}
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if first == nil {
					first = err
					cancel()
				}
				return
			}
			out[id] = r.trim(wanted[id])
		})
	}
	wg.Wait()
	if first == nil {
		first = ctx.Err()
	}
	return out, first
}

// trim keeps what the cache needs.
func (r osvRecord) trim(modified time.Time) osvRecord {
	if r.Modified.Before(modified) {
		r.Modified = modified // the list may run ahead of the record
	}
	if r.Summary != "" {
		r.Details = ""
	}
	r.Summary, r.Details = clip(r.Summary, 200), clip(r.Details, 200)
	for i := range r.Affected {
		r.Affected[i].Ranges = slices.DeleteFunc(r.Affected[i].Ranges, func(x struct {
			Type   string     `json:"type"`
			Events []osvEvent `json:"events"`
		}) bool {
			return x.Type == "GIT"
		})
	}
	return r
}

func (r osvRecord) advisory(p Package) (Advisory, bool) {
	if r.Withdrawn != nil {
		return Advisory{}, false
	}
	fixed, ok := r.fixedFor(p)
	if !ok {
		return Advisory{}, false
	}
	a := Advisory{
		ID: r.ID, Aliases: slices.Clone(r.Aliases), Kind: KindVulnerability, Fixed: fixed, Published: r.Published,
		Title: firstOf(r.Summary, r.Details), Severity: r.severity(), URL: "https://osv.dev/vulnerability/" + r.ID,
		CVEs: cves(append(append([]string{r.ID}, r.Aliases...), r.Upstream...)...),
	}
	// A distribution's record of one CVE is that CVE. Errata that fix several stay themselves.
	if strings.HasPrefix(r.ID, "UBUNTU-CVE-") || strings.HasPrefix(r.ID, "DEBIAN-CVE-") {
		a.Aliases = append(a.Aliases, cves(r.ID)...)
	}
	if strings.HasPrefix(r.ID, "MAL-") { // a package published to attack its users
		a.Severity = Critical
	}
	return a, true
}

// fixedFor finds the version that fixes p. ok is false when the advisory is
// about another build of the package: RHEL modules number theirs separately.
func (r osvRecord) fixedFor(p Package) (fixed string, ok bool) {
	var candidates []string
	other := false
	for _, a := range r.Affected {
		if a.Package.Name != p.Name || a.Package.Ecosystem != p.Ecosystem {
			continue
		}
		for _, rg := range a.Ranges {
			for i, e := range rg.Events {
				if e.Fixed == "" || Compare(p.Ecosystem, e.Fixed, p.Version) <= 0 {
					continue
				}
				if !sameStream(p.Version, e.Fixed) {
					other = true
					continue
				}
				// The range that contains the installed version names its own fix.
				if i > 0 && rg.Events[i-1].Introduced != "" && rg.Events[i-1].Introduced != "0" &&
					Compare(p.Ecosystem, rg.Events[i-1].Introduced, p.Version) > 0 {
					continue
				}
				candidates = append(candidates, e.Fixed)
			}
		}
	}
	if len(candidates) == 0 {
		return "", !other
	}
	return slices.MinFunc(candidates, func(a, b string) int { return Compare(p.Ecosystem, a, b) }), true
}

func sameStream(installed, fixed string) bool {
	im, fm := strings.Contains(installed, ".module"), strings.Contains(fixed, ".module")
	if im != fm {
		return false
	}
	return !im || line(installed) == line(fixed)
}

// line is major.minor without the epoch.
func line(v string) string {
	if _, rest, ok := strings.Cut(v, ":"); ok {
		v = rest
	}
	f := strings.SplitN(v, ".", 3)
	return strings.Join(f[:min(2, len(f))], ".")
}

func (r osvRecord) severity() string {
	// The distribution knows how its own build is exposed; ask it first.
	for _, s := range r.Severity {
		if s.Type == "Ubuntu" {
			return severityWord(s.Score)
		}
	}
	if w, ok := r.DatabaseSpecific.Severity.(string); ok {
		if s := severityWord(w); s != Unknown {
			return s
		}
	}
	if word, _, ok := strings.Cut(r.Summary, ":"); ok { // "Important: php security update"
		if s := severityWord(word); s != Unknown {
			return s
		}
	}
	best := Unknown
	for _, version := range []string{"CVSS_V3", "CVSS_V4"} {
		for _, s := range r.Severity {
			if s.Type == version && best == Unknown {
				best = severityOfVector(s.Score)
			}
		}
	}
	return best
}

func severityWord(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "critical":
		return Critical
	case "high", "important":
		return High
	case "medium", "moderate":
		return Medium
	case "low", "negligible", "untriaged-low":
		return Low
	}
	return Unknown
}

// Packagist asks packagist.org, where a Composer library's advisory appears
// hours or days before other databases copy it.
type Packagist struct{ Endpoints }

func (Packagist) Name() string { return "packagist" }

func (Packagist) Handles(p Package) bool { return p.Ecosystem == "Packagist" }

type packagistAdvisory struct {
	AdvisoryID       string `json:"advisoryId"`
	RemoteID         string `json:"remoteId"`
	Title            string `json:"title"`
	Link             string `json:"link"`
	CVE              string `json:"cve"`
	AffectedVersions string `json:"affectedVersions"`
	ReportedAt       string `json:"reportedAt"`
	Severity         string `json:"severity"`
	Sources          []struct {
		RemoteID string `json:"remoteId"`
	} `json:"sources"`
}

func (s Packagist) Lookup(ctx context.Context, packages []Package) (map[Package][]Advisory, error) {
	byName := map[string][]Package{}
	for _, p := range packages {
		byName[p.Name] = append(byName[p.Name], p)
	}
	names := make([]string, 0, len(byName))
	for n := range byName {
		names = append(names, n)
	}
	slices.Sort(names)
	out := make(map[Package][]Advisory, len(packages))
	for _, p := range packages {
		out[p] = nil
	}
	for chunk := range slices.Chunk(names, 200) {
		form := url.Values{"packages[]": chunk}
		var answer struct {
			Advisories json.RawMessage `json:"advisories"`
		}
		if err := s.fetch(ctx, http.MethodPost, s.Packagist+"/api/security-advisories/", "application/x-www-form-urlencoded", form.Encode(), &answer); err != nil {
			return nil, err
		}
		found := map[string][]packagistAdvisory{}
		if string(answer.Advisories) != "[]" { // PHP writes an empty map as a list
			if err := json.Unmarshal(answer.Advisories, &found); err != nil {
				return nil, fmt.Errorf("unexpected answer from packagist.org: %w", err)
			}
		}
		for name, list := range found {
			for _, p := range byName[strings.ToLower(name)] {
				for _, a := range list {
					if affected, fixed := matchConstraint(a.AffectedVersions, p.Version); affected {
						out[p] = append(out[p], a.advisory(fixed))
					}
				}
			}
		}
	}
	return out, nil
}

func (a packagistAdvisory) advisory(fixed string) Advisory {
	names := []string{a.RemoteID, a.CVE, ghsa(a.Link)}
	for _, s := range a.Sources {
		names = append(names, s.RemoteID)
	}
	at, _ := time.Parse(time.DateTime, a.ReportedAt)
	return Advisory{
		ID: a.AdvisoryID, Kind: KindVulnerability, Title: clip(a.Title, 200), Severity: severityWord(a.Severity), Fixed: fixed,
		URL: a.Link, Published: at, CVEs: cves(names...),
		// File names such as "laravel/framework/2026-12-09-3.yaml" identify nothing elsewhere.
		Aliases: append(slices.DeleteFunc(names, func(n string) bool {
			return !strings.HasPrefix(n, "GHSA-") && !strings.HasPrefix(n, "CVE-")
		}), []string(nil)...),
	}
}

func ghsa(link string) string {
	i := strings.LastIndex(link, "/GHSA-")
	if i < 0 {
		return ""
	}
	id, _, _ := strings.Cut(link[i+1:], "?")
	return id
}

// Known reads the list of vulnerabilities attackers are known to use (CISA KEV).
// When the download fails it returns the last list along with the error.
func Known(ctx context.Context, e Endpoints, store Store) (map[string]bool, error) {
	const key = "kev"
	var feed struct {
		Vulnerabilities []struct {
			CVE string `json:"cveID"`
		} `json:"vulnerabilities"`
	}
	known := map[string]bool{}
	err := e.fetch(ctx, http.MethodGet, e.KEV, "", "", &feed)
	if err == nil && len(feed.Vulnerabilities) == 0 {
		err = errors.New("the list of exploited vulnerabilities is empty")
	}
	if err != nil {
		cached, loadErr := store.Load(ctx, []string{key})
		if loadErr != nil {
			return nil, loadErr
		}
		var list []string
		_ = json.Unmarshal(cached[key].Data, &list)
		for _, id := range list {
			known[id] = true
		}
		return known, err
	}
	list := make([]string, 0, len(feed.Vulnerabilities))
	for _, v := range feed.Vulnerabilities {
		known[v.CVE] = true
		list = append(list, v.CVE)
	}
	slices.SortFunc(list, cmp.Compare[string])
	return known, store.Save(ctx, map[string]any{key: list})
}
