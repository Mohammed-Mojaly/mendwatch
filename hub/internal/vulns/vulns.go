// Package vulns finds the published problems of installed software: known
// vulnerabilities and versions past their end of life. It asks public sources
// about package names and versions, nothing else, and has no framework imports.
package vulns

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/rules"
)

// Package is one piece of software to look up.
type Package struct{ Ecosystem, Name, Version string }

// Advisory kinds.
const (
	KindVulnerability = "vulnerability"
	KindEOL           = "eol"
	KindEOLSoon       = "eol_soon"
)

// Severities, as published.
const (
	Critical = "critical"
	High     = "high"
	Medium   = "medium"
	Low      = "low"
	Unknown  = "unknown"
)

// Advisory is one published problem of one package version.
type Advisory struct {
	ID string `json:"id"`
	// Aliases are the other names of the same problem in other databases.
	Aliases []string `json:"aliases,omitempty"`
	// CVEs are checked against the list of exploited vulnerabilities.
	CVEs      []string  `json:"cves,omitempty"`
	Kind      string    `json:"kind"`
	Title     string    `json:"title"`
	Severity  string    `json:"severity"`
	Fixed     string    `json:"fixed,omitempty"` // first version without the problem
	URL       string    `json:"url,omitempty"`
	Published time.Time `json:"published,omitzero"`
}

// Source answers for the packages it handles. An error means the whole answer
// is unknown: it must never be read as "nothing found".
type Source interface {
	Name() string
	Handles(p Package) bool
	Lookup(ctx context.Context, packages []Package) (map[Package][]Advisory, error)
}

// Entry is a cached document and when it was stored.
type Entry struct {
	Data []byte
	At   time.Time
}

// Store keeps downloaded documents between runs.
type Store interface {
	Load(ctx context.Context, keys []string) (map[string]Entry, error)
	Save(ctx context.Context, docs map[string]any) error
}

// Endpoints are the public sources; tests point them at fakes.
type Endpoints struct {
	OSV, Packagist, NVD, KEV, EOL string
	// NVDPause keeps below NVD's limit of 5 requests in 30 seconds.
	NVDPause time.Duration
	HTTP     *http.Client
}

// DefaultEndpoints are the real sources.
func DefaultEndpoints() Endpoints {
	return Endpoints{
		OSV:       "https://api.osv.dev",
		Packagist: "https://packagist.org",
		NVD:       "https://services.nvd.nist.gov",
		KEV:       "https://www.cisa.gov/sites/default/files/feeds/known_exploited_vulnerabilities.json",
		EOL:       "https://endoflife.date",
		NVDPause:  6500 * time.Millisecond,
		HTTP:      &http.Client{Timeout: time.Minute},
	}
}

const (
	userAgent = "Mendwatch (+https://github.com/Mohammed-Mojaly/mendwatch)"
	maxBody   = 64 << 20
)

// fetch runs a request and decodes its JSON answer, retrying a failure of the
// network or the server twice.
func (e Endpoints) fetch(ctx context.Context, method, url, contentType, body string, dst any) error {
	var err error
	for attempt := range 3 {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt) * retryPause):
			}
		}
		var retry bool
		if retry, err = e.fetchOnce(ctx, method, url, contentType, body, dst); err == nil || !retry {
			return err
		}
	}
	return err
}

var retryPause = 2 * time.Second

func (e Endpoints) fetchOnce(ctx context.Context, method, url, contentType, body string, dst any) (retry bool, err error) {
	req, err := http.NewRequestWithContext(ctx, method, url, strings.NewReader(body))
	if err != nil {
		return false, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := e.HTTP.Do(req)
	if err != nil {
		return ctx.Err() == nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return false, errNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests, fmt.Errorf("%s answered %s", req.URL.Host, resp.Status)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return true, fmt.Errorf("read from %s: %w", req.URL.Host, err)
	}
	if len(raw) > maxBody {
		return false, fmt.Errorf("%s sent too much data", req.URL.Host)
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return false, fmt.Errorf("unexpected answer from %s: %w", req.URL.Host, err)
	}
	return false, nil
}

var errNotFound = errors.New("not found")

// Merge joins what several sources say about one package: the same problem
// under different names becomes one advisory, keeping the worst severity.
func Merge(lists ...[]Advisory) []Advisory {
	var out []Advisory
	for _, a := range slices.Concat(lists...) {
		joined := a
		kept := out[:0]
		for _, b := range out {
			if Same(joined, b) {
				joined = join(b, joined)
				continue
			}
			kept = append(kept, b)
		}
		out = append(kept, joined)
	}
	for i := range out {
		out[i] = canonical(out[i])
	}
	return out
}

// Names are every identifier of an advisory.
func (a Advisory) Names() []string { return append([]string{a.ID}, a.Aliases...) }

// Same reports whether two advisories describe the same problem.
func Same(a, b Advisory) bool {
	names := b.Names()
	return slices.ContainsFunc(a.Names(), func(n string) bool { return slices.Contains(names, n) })
}

func join(a, b Advisory) Advisory {
	a.Aliases = append(slices.Clone(a.Aliases), b.Names()...)
	a.CVEs = append(slices.Clone(a.CVEs), b.CVEs...)
	if SeverityRank(b.Severity) > SeverityRank(a.Severity) {
		a.Severity = b.Severity
	}
	a.Title = firstOf(a.Title, b.Title)
	a.URL = firstOf(a.URL, b.URL)
	switch {
	case a.Fixed == "":
		a.Fixed = b.Fixed
	case b.Fixed != "" && Compare("", b.Fixed, a.Fixed) > 0:
		a.Fixed = b.Fixed
	}
	if a.Published.IsZero() || (!b.Published.IsZero() && b.Published.Before(a.Published)) {
		a.Published = b.Published
	}
	return a
}

// canonical names an advisory after its CVE, else its GitHub advisory, else as published.
func canonical(a Advisory) Advisory {
	names := a.Names()
	slices.Sort(names)
	names = slices.Compact(names)
	id := a.ID
	for _, p := range []string{"CVE-", "GHSA-"} {
		if i := slices.IndexFunc(names, func(n string) bool { return strings.HasPrefix(n, p) }); i >= 0 {
			id = names[i]
			break
		}
	}
	a.ID = id
	a.Aliases = slices.DeleteFunc(names, func(n string) bool { return n == id })
	slices.Sort(a.CVEs)
	a.CVEs = slices.Compact(a.CVEs)
	if a.Title == "" {
		a.Title = id
	}
	return a
}

// SeverityRank orders severities; higher is worse.
func SeverityRank(s string) int {
	switch s {
	case Critical:
		return 5
	case High:
		return 4
	case Medium:
		return 3
	case Low:
		return 2
	case Unknown:
		return 1
	}
	return 0
}

// Exploited reports whether attackers are known to use the problem.
func Exploited(a Advisory, known map[string]bool) bool {
	return slices.ContainsFunc(append(a.Names(), a.CVEs...), func(n string) bool { return known[n] })
}

// Level is the alert severity of an advisory, or "" when it is only listed.
func Level(a Advisory, targetKind string, exploited bool) string {
	switch {
	case a.Kind == KindEOL || a.Kind == KindEOLSoon:
		return rules.SeverityWarning
	case targetKind == protocol.TargetSystem && a.Fixed == "":
		return "" // the distribution has no fix yet, or considers itself unaffected: nothing to do
	case exploited || a.Severity == Critical:
		return rules.SeverityCritical
	case a.Severity == High:
		return rules.SeverityWarning
	case a.Severity == Unknown && targetKind != protocol.TargetSystem:
		// New advisories sometimes come before their rating.
		return rules.SeverityWarning
	}
	return ""
}

var cveID = regexp.MustCompile(`CVE-\d{4}-\d{4,}`)

func cves(names ...string) []string {
	var out []string
	for _, n := range names {
		if m := cveID.FindString(n); m != "" && !slices.Contains(out, m) {
			out = append(out, m)
		}
	}
	return out
}

func firstOf(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func clip(s string, n int) string {
	s = strings.Join(strings.Fields(strings.ToValidUTF8(s, "")), " ")
	if r := []rune(s); len(r) > n {
		return strings.TrimSpace(string(r[:n-1])) + "…"
	}
	return s
}
