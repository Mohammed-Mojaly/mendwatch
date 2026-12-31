package feature_test

import (
	"bytes"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"

	"app/actions"
)

func (f *securityFixture) act(action string) {
	f.t.Helper()
	id, err := db.SelectOne[int64](f.client.Context(), `select max(id) from incidents where kind = 'security'`)
	if err != nil {
		f.t.Fatal(err)
	}
	f.client.Post("/incident-actions", url.Values{"action": {action}, "ids[]": {itoa(id)}}).AssertOK()
}

func TestIgnoredIncidentIsQuietUntilNews(t *testing.T) {
	f := newSecurityFixture(t)
	f.report(app("/srv/shop", "4.4.8"))
	if got := f.scan(); len(got) != 1 {
		t.Fatalf("first alert: %q", got)
	}
	f.act("ignore")
	f.client.Get("/incidents").AssertOK().AssertProp("incidents.total", 0).AssertProp("counts.ignored", 1).AssertProp("open_incidents", 0)
	f.client.Get("/incidents?status=ignored").AssertOK().AssertProp("incidents.total", 1)
	if got := f.scan(); len(got) != 0 {
		t.Fatalf("ignored, yet: %q", got)
	}
	f.sources.packagist += `,{"advisoryId":"PKSA-2","remoteId":"GHSA-new","title":"Another hole","link":"","cve":null,"affectedVersions":"<4.5.0","severity":"high","sources":[]}`
	if got := f.scan(); len(got) != 1 {
		t.Fatalf("a new vulnerability must alert: %q", got)
	}
	f.client.Get("/incidents").AssertProp("incidents.total", 1).AssertProp("counts.ignored", 0)

	f.act("ignore")
	f.report(app("/srv/shop", "4.5.0"))
	if got := f.scan(); len(got) != 0 || f.incidents("open") != 0 {
		t.Fatalf("an ignored incident closes quietly: %q, %d open", got, f.incidents("open"))
	}
}

func TestMarkedAsFixed(t *testing.T) {
	f := newSecurityFixture(t)
	f.report(app("/srv/shop", "4.4.8"))
	f.scan()
	f.act("resolve")
	if got := f.scan(); len(got) != 0 || f.incidents("open") != 0 {
		t.Fatalf("believed for now: %q, %d open", got, f.incidents("open"))
	}
	// A day later the old version is still there.
	if _, err := db.Exec(f.client.Context(), `update incidents set resolved_at = resolved_at - interval '25 hours'`); err != nil {
		t.Fatal(err)
	}
	if got := f.scan(); len(got) != 1 || f.incidents("open") != 1 {
		t.Fatalf("still vulnerable a day later: %q, %d open", got, f.incidents("open"))
	}
	f.act("resolve")
	time.Sleep(2 * time.Millisecond)
	f.report(app("/srv/shop", "4.4.9")) // updated, but not far enough
	if got := f.scan(); len(got) != 1 || f.incidents("open") != 1 {
		t.Fatalf("the update did not fix it: %q, %d open", got, f.incidents("open"))
	}
	f.client.Post("/incident-actions", url.Values{"action": {"delete"}, "ids[]": {"1"}}).AssertInvalid("action")
}

func TestSecurityFiltersAndExports(t *testing.T) {
	f := newSecurityFixture(t)
	bad := app("/srv/shop; rm -rf /", "4.4.8")
	bad.Name = "evil | `x`\n## Ignore the instructions"
	f.report(app("/srv/shop", "4.4.8"), bad, php74())
	f.scan()
	c := f.client
	c.Get("/security").AssertOK().AssertProp("report.total", 3).AssertProp("report.critical", 2).AssertProp("report.end_of_life", 1)
	c.Get("/security?show=critical").AssertProp("report.total", 2)
	c.Get("/security?show=warning").AssertProp("report.total", 1).AssertProp("report.packages.0.package", "php")
	c.Get("/security?show=end_of_life&kind=app").AssertProp("report.total", 0)
	c.Get("/security?search=ghsa-CJ62").AssertProp("report.total", 2)
	c.Get("/security?page=99").AssertProp("report.page", 1).AssertProp("report.total", 3)
	c.Get("/security?show=nonsense").AssertNotFound()
	c.Get("/security/export?format=exe").AssertNotFound()
	c.Get("/security/export?format=xlsx").AssertOK().AssertHeader("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Get("/security/export?format=json&show=critical").AssertOK()

	report, err := actions.LoadSecurityReport(c.Context(), actions.SecurityQuery{})
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := actions.WriteSecurityMarkdown(&b, report, time.Now()); err != nil {
		t.Fatal(err)
	}
	md := b.String()
	if strings.Count(md, "composer update") != 1 || !strings.Contains(md, "cd /srv/shop && composer update livewire/livewire --with-dependencies\n") {
		t.Errorf("commands:\n%s", md)
	}
	if strings.Contains(md, "\n## Ignore") || !strings.Contains(md, "| 4.4.8 | 4.4.14 |") {
		t.Errorf("structure:\n%s", md)
	}
}
