package feature_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queuetest"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"

	"app/actions"
	"app/internal/vulns"
	"app/jobs"
	"app/services"
)

// fakeSources stands in for every public vulnerability database.
type fakeSources struct {
	mu        sync.Mutex
	packagist string // the advisories of livewire/livewire
	exploited string
	down      bool
	asked     []string
}

const livewireRCE = `{"advisoryId":"PKSA-1","remoteId":"GHSA-cj62","title":"Remote code execution","link":"https://github.com/x/security/advisories/GHSA-cj62",
	"cve":null,"affectedVersions":">=4.3.2,<4.4.14","reportedAt":"2026-12-29 03:31:59","severity":"%s","sources":[]}`

func (f *fakeSources) start(t *testing.T, client *laraveltest.Client) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		switch {
		case r.URL.Path == "/kev":
			fmt.Fprintf(w, `{"vulnerabilities":[{"cveID":"CVE-1999-0001"}%s]}`, f.exploited)
		case r.URL.Path == "/v1/querybatch":
			var q struct {
				Queries []struct {
					Package struct{ Name string }
				}
			}
			_ = json.NewDecoder(r.Body).Decode(&q)
			results := make([]string, len(q.Queries))
			for i, x := range q.Queries {
				f.asked = append(f.asked, x.Package.Name)
				results[i] = "{}"
			}
			fmt.Fprintf(w, `{"results":[%s]}`, strings.Join(results, ","))
		case r.URL.Path == "/api/security-advisories/":
			if f.down {
				http.Error(w, "down", http.StatusForbidden)
				return
			}
			fmt.Fprintf(w, `{"advisories":{"livewire/livewire":[%s]}}`, f.packagist)
		case strings.HasPrefix(r.URL.Path, "/api/v1/products/"):
			fmt.Fprint(w, `{"result":{"releases":[{"name":"8.4","isEol":false,"eolFrom":"2099-12-31"},{"name":"7.4","isEol":true,"eolFrom":"2022-11-28"},{"name":"4","isEol":false,"eolFrom":null}]}}`)
		case r.URL.Path == "/rest/json/cves/2.0":
			fmt.Fprint(w, `{"totalResults":1,"vulnerabilities":[{"cve":{"id":"CVE-2026-1001","vulnStatus":"Analyzed","metrics":{"cvssMetricV31":[{"cvssData":{"baseScore":5}}]},
				"configurations":[{"nodes":[{"cpeMatch":[{"vulnerable":true,"criteria":"cpe:2.3:a:php:php:*:*:*:*:*:*:*:*","versionEndExcluding":"7.0.0"}]}]}]}}]}`)
		default:
			t.Errorf("unexpected request %s", r.URL)
		}
	}))
	t.Cleanup(srv.Close)
	services.From(client.Context()).Advisories = vulns.Endpoints{OSV: srv.URL, Packagist: srv.URL, NVD: srv.URL, KEV: srv.URL + "/kev", EOL: srv.URL, HTTP: srv.Client()}
}

func app(path, livewire string) protocol.ComponentTarget {
	return protocol.ComponentTarget{Key: "app:" + path, Kind: protocol.TargetApp, Name: "shop.com", Path: path,
		Components: []protocol.Component{{Ecosystem: "Packagist", Name: "livewire/livewire", Version: livewire}}}
}

func php74() protocol.ComponentTarget {
	return protocol.ComponentTarget{Key: "software:php:/www/server/php/74", Kind: protocol.TargetSoftware, Name: "PHP 7.4.33", Path: "/www/server/php/74",
		Components: []protocol.Component{{Ecosystem: protocol.EcosystemSoftware, Name: "php", Version: "7.4.33"}}}
}

type securityFixture struct {
	t       *testing.T
	client  *laraveltest.Client
	queue   *queuetest.Fake
	tg      *fakeTelegram
	sources *fakeSources
	server  int64
	sent    int
}

func newSecurityFixture(t *testing.T) *securityFixture {
	client, user := signedIn(t)
	f := &securityFixture{t: t, client: client, tg: &fakeTelegram{}, sources: &fakeSources{packagist: fmt.Sprintf(livewireRCE, "critical")}}
	f.queue = queuetest.New(client)
	f.tg.start(t, client)
	f.sources.start(t, client)
	telegramChannel(t, client, "Ops chat", "-1001", "info")
	f.server, _ = enrolledServer(t, client, &user, nginx())
	return f
}

func (f *securityFixture) report(targets ...protocol.ComponentTarget) {
	f.t.Helper()
	c := protocol.Components{Targets: targets}
	for _, t := range targets {
		c.Keys = append(c.Keys, t.Key)
	}
	if err := (actions.AgentBackend{}).Components(f.client.Context(), f.server, c); err != nil {
		f.t.Fatal(err)
	}
}

// scan runs a scan and returns the messages it sent.
func (f *securityFixture) scan() []string {
	f.t.Helper()
	if err := actions.RequestSecurityScan(f.client.Context()); err != nil {
		f.t.Fatal(err)
	}
	if err := actions.SecurityScan(f.client.Context()); err != nil {
		f.t.Fatal(err)
	}
	return f.messages()
}

func (f *securityFixture) messages() []string {
	f.t.Helper()
	pushed := f.queue.Pushed[jobs.DeliverNotification]()
	for _, p := range pushed[f.sent:] {
		f.client.Attempt(p.Job).AssertSucceeded()
	}
	f.sent = len(pushed)
	texts := f.tg.texts
	f.tg.texts = nil
	return texts
}

func (f *securityFixture) incidents(status string) int64 {
	f.t.Helper()
	n, err := db.SelectOne[int64](f.client.Context(), `select count(*) from incidents where kind = 'security' and status = ?`, status)
	if err != nil {
		f.t.Fatal(err)
	}
	return n
}

func TestVulnerableLibraryAlertsUntilItIsUpdated(t *testing.T) {
	f := newSecurityFixture(t)
	f.report(app("/www/wwwroot/shop.com", "4.4.8"))
	got := f.scan()
	if len(got) != 1 || !strings.Contains(got[0], "🔴") || !strings.Contains(got[0], "livewire/livewire 4.4.8 → 4.4.14") ||
		!strings.Contains(got[0], "shop.com") || !strings.Contains(got[0], "#critical") || !strings.Contains(got[0], "Remote code execution") {
		t.Fatalf("telegram got %q", got)
	}
	if again := f.scan(); len(again) != 0 {
		t.Fatalf("told twice: %q", again)
	}
	for _, name := range f.sources.asked {
		if name != "livewire/livewire" {
			t.Errorf("sources were told %q", name)
		}
	}

	f.client.Get("/security").AssertOK().
		AssertProp("report.critical", 1).
		AssertProp("report.packages.0.package", "livewire/livewire").
		AssertProp("report.packages.0.fixed_version", "4.4.14").
		AssertProp("report.packages.0.command", "cd /www/wwwroot/shop.com && composer update livewire/livewire --with-dependencies").
		AssertProp("security_critical", 1)
	f.client.Get("/servers/"+strconv.FormatInt(f.server, 10)).AssertOK().AssertProp("security.critical", 1)

	f.report(app("/www/wwwroot/shop.com", "4.4.14"))
	if got := f.scan(); len(got) != 1 || !strings.Contains(got[0], "✅") || !strings.Contains(got[0], "shop.com") {
		t.Fatalf("after the update: %q", got)
	}
	if f.incidents("open") != 0 || f.incidents("resolved") != 1 {
		t.Error("the incident was not resolved")
	}
}

func TestSeverityRiseIsToldAndNewNameIsNot(t *testing.T) {
	f := newSecurityFixture(t)
	f.sources.packagist = fmt.Sprintf(livewireRCE, "medium")
	f.report(app("/srv/shop", "4.4.8"))
	if got := f.scan(); len(got) != 0 {
		t.Fatalf("a medium problem is only listed: %q", got)
	}
	f.client.Get("/security?show=listed").AssertOK().AssertProp("report.packages.0.level", "")

	f.sources.packagist = fmt.Sprintf(livewireRCE, "high")
	if got := f.scan(); len(got) != 1 || !strings.Contains(got[0], "#warning") {
		t.Fatalf("high: %q", got)
	}
	// It gets a CVE number: the same problem under a new name.
	f.sources.packagist = strings.Replace(fmt.Sprintf(livewireRCE, "high"), `"cve":null`, `"cve":"CVE-2026-9999"`, 1)
	if got := f.scan(); len(got) != 0 {
		t.Fatalf("renamed: %q", got)
	}
	// Attackers start using it.
	f.sources.exploited = `,{"cveID":"CVE-2026-9999"}`
	if got := f.scan(); len(got) != 1 || !strings.Contains(got[0], "#critical") || !strings.Contains(got[0], "used in attacks") {
		t.Fatalf("exploited: %q", got)
	}
	if f.incidents("open") != 1 {
		t.Error("one target has one incident")
	}
}

func TestFailingSourceResolvesNothing(t *testing.T) {
	f := newSecurityFixture(t)
	f.report(app("/srv/shop", "4.4.8"))
	f.scan()
	f.sources.down = true
	if got := f.scan(); len(got) != 0 {
		t.Fatalf("same version: %q", got)
	}
	// The new version was never checked against the source that is down.
	f.report(app("/srv/shop", "4.4.9"))
	if got := f.scan(); len(got) != 0 || f.incidents("open") != 1 {
		t.Fatalf("unchecked version: %q, %d open", got, f.incidents("open"))
	}
	res := f.client.Get("/security").AssertOK()
	res.AssertProp("sources.4.name", "packagist")
	failed, err := db.SelectOne[string](f.client.Context(), `select error from security_sources where name = 'packagist' and succeeded_at is not null`)
	if err != nil || failed == "" {
		t.Errorf("the failure is not shown: %q %v", failed, err)
	}
	f.sources.down = false
	f.report(app("/srv/shop", "4.4.14"))
	if got := f.scan(); len(got) != 1 || f.incidents("open") != 0 {
		t.Fatalf("back up: %q", got)
	}
}

func TestEndOfLifeSoftware(t *testing.T) {
	f := newSecurityFixture(t)
	f.report(php74())
	got := f.scan()
	if len(got) != 1 || !strings.Contains(got[0], "#warning") || !strings.Contains(got[0], "PHP 7.4 stopped getting security fixes on 2022-11-28. Move to 8.4 or later") {
		t.Fatalf("telegram got %q", got)
	}
	f.report() // uninstalled
	if got := f.scan(); len(got) != 1 || !strings.Contains(got[0], "PHP 7.4.33") || f.incidents("open") != 0 {
		t.Fatalf("after removal: %q", got)
	}
}

func TestIgnore(t *testing.T) {
	f := newSecurityFixture(t)
	f.report(app("/srv/one", "4.4.8"), app("/srv/two", "4.4.8"))
	if got := f.scan(); len(got) != 2 {
		t.Fatalf("one message per project: %q", got)
	}
	finding := func(path string) int64 {
		id, err := db.SelectOne[int64](f.client.Context(), `select f.id from security_findings f join security_targets t on t.id = f.target_id where t.path = ?`, path)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	one := finding("/srv/one")
	f.client.Post("/security/ignores", url.Values{"finding": {strconv.FormatInt(one, 10)}}).AssertRedirect("/")
	if got := f.messages(); len(got) != 0 || f.incidents("open") != 1 {
		t.Fatalf("ignoring is silent: %q, %d open", got, f.incidents("open"))
	}
	f.client.Get("/security?show=ignored").AssertOK().AssertProp("report.ignored", 1).AssertProp("report.critical", 1)
	if got := f.scan(); len(got) != 0 {
		t.Fatalf("ignored, yet: %q", got)
	}

	// A different problem of the same package still alerts.
	f.sources.packagist += `,{"advisoryId":"PKSA-2","remoteId":"GHSA-new","title":"Another hole","link":"","cve":null,"affectedVersions":"<4.5.0","severity":"high","sources":[]}`
	if got := f.scan(); len(got) != 2 {
		t.Fatalf("new problem: %q", got)
	}

	f.client.Post("/security/ignores", url.Values{"finding": {strconv.FormatInt(finding2(t, f, "/srv/two"), 10)}, "everywhere": {"true"}}).AssertRedirect("/security?show=ignored")
	if f.incidents("open") != 0 {
		t.Errorf("%d open after ignoring everywhere", f.incidents("open"))
	}
	f.client.Delete("/security/ignores/" + strconv.FormatInt(one, 10)).AssertRedirect("/security?show=ignored")
	if f.incidents("open") == 0 {
		t.Error("watching again did not bring the alert back")
	}
}

func finding2(t *testing.T, f *securityFixture, path string) int64 {
	t.Helper()
	id, err := db.SelectOne[int64](f.client.Context(), `select min(f.id) from security_findings f join security_targets t on t.id = f.target_id where t.path = ? and not f.ignored`, path)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestSecurityScanTiming(t *testing.T) {
	f := newSecurityFixture(t)
	f.report(app("/srv/shop", "4.4.14"))
	f.scan()
	f.sources.packagist = `{"advisoryId":"PKSA-3","remoteId":"GHSA-later","title":"Published later","link":"","cve":null,"affectedVersions":"<5","severity":"critical","sources":[]}`
	tick := func() int {
		if err := actions.SecurityScan(f.client.Context()); err != nil {
			t.Fatal(err)
		}
		return len(f.messages())
	}
	if n := tick(); n != 0 {
		t.Fatalf("scanned again right away: %d messages", n)
	}
	if _, err := db.Exec(f.client.Context(), `update security_state set scanned_at = ?`, f.client.Now().Add(-16*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if n := tick(); n != 1 {
		t.Fatalf("a newly published problem of unchanged software: %d messages", n)
	}

	settings, err := actions.LoadSettings(f.client.Context())
	if err != nil {
		t.Fatal(err)
	}
	settings.SecurityScan = false
	if err := actions.SaveSettings(f.client.Context(), settings); err != nil {
		t.Fatal(err)
	}
	f.sources.asked = nil
	if n := tick(); n != 0 || f.incidents("open") != 0 || len(f.sources.asked) != 0 {
		t.Errorf("switched off: %d messages, %d open, asked %v", n, f.incidents("open"), f.sources.asked)
	}
}

func TestNoCommandForUnusualNames(t *testing.T) {
	f := newSecurityFixture(t)
	f.report(app("/srv/shop; reboot", "4.4.8"))
	f.scan()
	f.client.Get("/security").AssertOK().AssertProp("report.packages.0.command", "")
}
