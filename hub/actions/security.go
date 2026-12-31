package actions

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/rules"

	"app/internal/alerting"
	"app/internal/vulns"
	"app/models"
	"app/services"
)

// KindSecurity marks the incidents opened for vulnerable or unsupported software.
const KindSecurity = "security"

const (
	// SecurityScanEvery is how often the public sources are asked again.
	SecurityScanEvery   = 15 * time.Minute
	securityScanTimeout = 30 * time.Minute
	securityRulePrefix  = "security:"
	sourceKEV           = "cisa-kev"
)

// securityMu keeps a scan and a user's ignore from editing findings together.
// The hub is a single process.
var securityMu sync.Mutex

// Components stores the software an agent reported.
func (AgentBackend) Components(ctx context.Context, serverID int64, c protocol.Components) error {
	now := date.Now(ctx)
	changed := false
	for _, t := range c.Targets {
		res, err := db.Exec(ctx, `insert into security_targets as t (server_id, key, kind, name, path, components, created_at, updated_at)
			values (?, ?, ?, ?, ?, ?, ?, ?)
			on conflict (server_id, key) do update set kind = excluded.kind, name = excluded.name, path = excluded.path,
			components = excluded.components, updated_at = excluded.updated_at
			where (t.kind, t.name, t.path, t.components) is distinct from (excluded.kind, excluded.name, excluded.path, excluded.components)`,
			serverID, t.Key, t.Kind, t.Name, t.Path, db.NewJSON(t.Components), now, now)
		if err != nil {
			return fmt.Errorf("store software of %s: %w", t.Key, err)
		}
		if n, _ := res.RowsAffected(); n > 0 {
			changed = true
		}
	}
	keys := c.Keys
	if keys == nil {
		keys = []string{}
	}
	res, err := db.Exec(ctx, `delete from security_targets where server_id = ? and not (key = any(?))`, serverID, keys)
	if err != nil {
		return fmt.Errorf("drop removed software: %w", err)
	}
	if n, _ := res.RowsAffected(); n > 0 {
		changed = true
	}
	if _, err := db.Exec(ctx, `update servers set software_at = ? where id = ?`, now, serverID); err != nil {
		return err
	}
	if !changed {
		return nil
	}
	return RequestSecurityScan(ctx)
}

// RequestSecurityScan makes the next tick scan instead of waiting for its turn.
func RequestSecurityScan(ctx context.Context) error {
	_, err := db.Exec(ctx, `update security_state set requested_at = ?`, date.Now(ctx))
	return err
}

// SecurityScan compares all installed software with the public sources when a
// scan is due, and opens, updates or resolves security incidents.
func SecurityScan(ctx context.Context) error {
	settings, err := LoadSettings(ctx)
	if err != nil {
		return err
	}
	if !settings.SecurityScan {
		return clearSecurity(ctx)
	}
	now := date.Now(ctx)
	state, err := db.SelectOne[struct {
		ScannedAt   *time.Time
		RequestedAt *time.Time
	}](ctx, `select scanned_at, requested_at from security_state`)
	if err != nil {
		return err
	}
	requested := state.RequestedAt != nil && (state.ScannedAt == nil || !state.RequestedAt.Before(*state.ScannedAt))
	if state.ScannedAt != nil && !requested && now.Sub(*state.ScannedAt) < SecurityScanEvery {
		return nil
	}
	any, err := db.SelectOne[bool](ctx, `select exists (select 1 from security_targets)`)
	if err != nil {
		return err
	}
	if any {
		scan, cancel := context.WithTimeout(ctx, securityScanTimeout)
		defer cancel()
		if err := askSources(scan, now); err != nil {
			return err
		}
	}
	if err := ReconcileSecurity(ctx, false); err != nil {
		return err
	}
	// The start time: software reported during the scan asks for another one.
	_, err = db.Exec(ctx, `update security_state set scanned_at = ?,
		requested_at = case when requested_at <= ? then null else requested_at end`, now, now)
	return err
}

type lookupRow struct {
	Ecosystem  string                    `json:"ecosystem"`
	Name       string                    `json:"name"`
	Version    string                    `json:"version"`
	Advisories db.JSON[[]vulns.Advisory] `json:"advisories"`
}

// askSources refreshes what each source says. A failing source keeps its
// earlier answers, and the Security page says so.
func askSources(ctx context.Context, now time.Time) error {
	packages, err := db.Select[struct{ Ecosystem, Name, Version string }](ctx, `select distinct c->>'e' as ecosystem, c->>'n' as name, c->>'v' as version
		from security_targets, jsonb_array_elements(components) c`)
	if err != nil {
		return fmt.Errorf("list software: %w", err)
	}
	endpoints := services.From(ctx).Advisories
	store := securityStore{}
	known, err := vulns.Known(ctx, endpoints, store)
	if known == nil {
		return err
	}
	if err := recordSource(ctx, sourceKEV, now, err); err != nil {
		return err
	}

	sources := []vulns.Source{
		vulns.OSV{Endpoints: endpoints, Store: store, Exploited: known},
		vulns.Packagist{Endpoints: endpoints},
		vulns.NVD{Endpoints: endpoints, Store: store, Now: now},
		vulns.EOL{Endpoints: endpoints, Store: store, Now: now},
	}
	type answer struct {
		packages []vulns.Package
		found    map[vulns.Package][]vulns.Advisory
		err      error
	}
	answers := make([]answer, len(sources))
	for _, p := range packages {
		pkg := vulns.Package{Ecosystem: p.Ecosystem, Name: p.Name, Version: p.Version}
		for i, src := range sources {
			if src.Handles(pkg) {
				answers[i].packages = append(answers[i].packages, pkg)
			}
		}
	}
	// Lookups run side by side, and each is saved as it answers, so that a
	// slow source holds nobody back.
	done := make(chan int, len(sources))
	for i, src := range sources {
		go func() {
			if a := &answers[i]; len(a.packages) > 0 {
				a.found, a.err = src.Lookup(db.Concurrent(ctx), a.packages)
			}
			done <- i
		}()
	}
	work := db.Concurrent(ctx)
	var failed error
	for range sources {
		i := <-done
		src, a := sources[i], answers[i]
		if a.err == nil {
			a.err = saveLookups(work, src.Name(), a.packages, a.found)
		}
		logErr(ctx, "security source "+src.Name(), a.err)
		failed = errors.Join(failed, recordSource(work, src.Name(), now, a.err))
	}
	return failed
}

func recordSource(ctx context.Context, name string, now time.Time, failure error) error {
	ctx = context.WithoutCancel(ctx) // a scan that ran out of time is worth recording too
	msg := ""
	var ok *time.Time
	if failure != nil {
		msg = failure.Error()
	} else {
		ok = &now
	}
	_, err := db.Exec(ctx, `insert into security_sources as s (name, checked_at, succeeded_at, error) values (?, ?, ?, ?)
		on conflict (name) do update set checked_at = excluded.checked_at, error = excluded.error,
		succeeded_at = coalesce(excluded.succeeded_at, s.succeeded_at)`, name, now, ok, msg)
	return err
}

func saveLookups(ctx context.Context, source string, packages []vulns.Package, found map[vulns.Package][]vulns.Advisory) error {
	rows := make([]lookupRow, 0, len(packages))
	for _, p := range packages {
		list := found[p]
		if list == nil {
			list = []vulns.Advisory{}
		}
		rows = append(rows, lookupRow{Ecosystem: p.Ecosystem, Name: p.Name, Version: p.Version, Advisories: db.NewJSON(list)})
	}
	data, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		_, err := db.Exec(ctx, `insert into security_lookups as l (source, ecosystem, name, version, advisories)
			select ?, x.ecosystem, x.name, x.version, x.advisories
			from jsonb_to_recordset(?::jsonb) as x(ecosystem text, name text, version text, advisories jsonb)
			on conflict (source, ecosystem, name, version) do update set advisories = excluded.advisories
			where l.advisories is distinct from excluded.advisories`, source, string(data))
		if err != nil {
			return fmt.Errorf("store answers of %s: %w", source, err)
		}
		_, err = db.Exec(ctx, `delete from security_lookups l where source = ? and not exists (
			select 1 from jsonb_to_recordset(?::jsonb) as x(ecosystem text, name text, version text)
			where x.ecosystem = l.ecosystem and x.name = l.name and x.version = l.version)`, source, string(data))
		return err
	})
}

// securityStore keeps downloaded documents in the database.
type securityStore struct{}

func (securityStore) Load(ctx context.Context, keys []string) (map[string]vulns.Entry, error) {
	out := make(map[string]vulns.Entry, len(keys))
	for chunk := range slices.Chunk(keys, 1000) {
		rows, err := db.Select[struct {
			Key       string
			Value     string
			UpdatedAt time.Time
		}](ctx, `select key, value::text as value, updated_at from security_cache where key = any(?)`, chunk)
		if err != nil {
			return nil, fmt.Errorf("read security cache: %w", err)
		}
		for _, r := range rows {
			out[r.Key] = vulns.Entry{Data: []byte(r.Value), At: r.UpdatedAt}
		}
	}
	return out, nil
}

func (securityStore) Save(ctx context.Context, docs map[string]any) error {
	if len(docs) == 0 {
		return nil
	}
	data, err := json.Marshal(docs)
	if err != nil {
		return err
	}
	data = bytes.ReplaceAll(data, []byte(`\u0000`), nil) // PostgreSQL's jsonb refuses NUL
	_, err = db.Exec(ctx, `insert into security_cache (key, value, updated_at) select x.key, x.value, ? from jsonb_each(?::jsonb) x
		on conflict (key) do update set value = excluded.value, updated_at = excluded.updated_at`, date.Now(ctx), string(data))
	if err != nil {
		return fmt.Errorf("write security cache: %w", err)
	}
	return nil
}

type packageKey struct{ ecosystem, name string }

type ignoreRow struct {
	TargetID  *int64
	Ecosystem string
	Package   string
	Advisory  string
}

// ReconcileSecurity turns the sources' last answers into findings and
// incidents. quiet resolves incidents without a message: the user just did it.
func ReconcileSecurity(ctx context.Context, quiet bool) error {
	securityMu.Lock()
	defer securityMu.Unlock()

	sources := []vulns.Source{vulns.OSV{}, vulns.Packagist{}, vulns.NVD{}, vulns.EOL{}}
	rows, err := db.Select[struct {
		Source string
		lookupRow
	}](ctx, `select source, ecosystem, name, version, advisories from security_lookups`)
	if err != nil {
		return err
	}
	answers := make(map[string]map[vulns.Package][]vulns.Advisory, len(sources))
	for _, s := range sources {
		answers[s.Name()] = map[vulns.Package][]vulns.Advisory{}
	}
	for _, r := range rows {
		if m := answers[r.Source]; m != nil {
			m[vulns.Package{Ecosystem: r.Ecosystem, Name: r.Name, Version: r.Version}] = r.Advisories.V
		}
	}
	cached, err := securityStore{}.Load(ctx, []string{"kev"})
	if err != nil {
		return err
	}
	var list []string
	_ = json.Unmarshal(cached["kev"].Data, &list)
	known := make(map[string]bool, len(list))
	for _, id := range list {
		known[id] = true
	}
	ignoreRows, err := db.Select[ignoreRow](ctx, `select target_id, ecosystem, package, advisory from security_ignores`)
	if err != nil {
		return err
	}
	ignores := map[packageKey][]ignoreRow{}
	for _, r := range ignoreRows {
		k := packageKey{r.Ecosystem, r.Package}
		ignores[k] = append(ignores[k], r)
	}
	targets, err := db.Select[struct {
		models.SecurityTarget
		Maintenance bool
	}](ctx, `select t.*, s.maintenance from security_targets t join servers s on s.id = t.server_id order by t.server_id, t.id`)
	if err != nil {
		return err
	}

	for i := range targets {
		t := &targets[i].SecurityTarget
		want, unknown := findingsOf(t, sources, answers, known)
		for j := range want {
			f := &want[j]
			f.Ignored = slices.ContainsFunc(ignores[packageKey{f.Ecosystem, f.Package}], func(r ignoreRow) bool {
				return (r.TargetID == nil || *r.TargetID == t.ID) && slices.Contains(findingNames(*f), r.Advisory)
			})
		}
		err := db.Transaction(ctx, func(ctx context.Context) error {
			if err := storeFindings(ctx, t, want, unknown); err != nil {
				return err
			}
			if targets[i].Maintenance {
				return nil // told when the maintenance ends
			}
			return syncSecurityIncident(ctx, t, quiet)
		})
		if err != nil {
			return fmt.Errorf("security findings of target %d: %w", t.ID, err)
		}
	}
	return resolveRemovedTargets(ctx)
}

// findingsOf lists the problems of a target. unknown holds the packages some
// source has not answered for yet: their earlier findings must stay.
func findingsOf(t *models.SecurityTarget, sources []vulns.Source, answers map[string]map[vulns.Package][]vulns.Advisory, known map[string]bool) ([]models.SecurityFinding, map[packageKey]bool) {
	unknown := map[packageKey]bool{}
	var out []models.SecurityFinding
	byPackage := map[packageKey][]int{}
	for _, c := range t.Components.V {
		p := vulns.Package{Ecosystem: c.Ecosystem, Name: c.Name, Version: c.Version}
		k := packageKey{c.Ecosystem, c.Name}
		var lists [][]vulns.Advisory
		for _, s := range sources {
			if !s.Handles(p) {
				continue
			}
			l, ok := answers[s.Name()][p]
			if !ok {
				unknown[k] = true
			}
			lists = append(lists, l)
		}
	advisories:
		for _, a := range vulns.Merge(lists...) {
			exploited := vulns.Exploited(a, known)
			f := models.SecurityFinding{
				ServerID: t.ServerID, TargetID: t.ID, Ecosystem: c.Ecosystem, Package: c.Name, Version: c.Version, Advisory: a.ID,
				Aliases: db.NewJSON(nonNil(a.Aliases)), Kind: a.Kind, Severity: a.Severity, Level: vulns.Level(a, t.Kind, exploited),
				Exploited: exploited, FixedVersion: a.Fixed, Title: a.Title, URL: a.URL,
			}
			if !a.Published.IsZero() {
				f.PublishedAt = &a.Published
			}
			// npm installs several versions of a package side by side: one line each problem.
			for _, i := range byPackage[k] {
				if sameFinding(out[i], f) {
					continue advisories
				}
			}
			byPackage[k] = append(byPackage[k], len(out))
			out = append(out, f)
		}
	}
	return out, unknown
}

func findingNames(f models.SecurityFinding) []string {
	return append([]string{f.Advisory}, f.Aliases.V...)
}

// sameFinding also recognises a problem that got its CVE number since.
func sameFinding(a, b models.SecurityFinding) bool {
	if a.Ecosystem != b.Ecosystem || a.Package != b.Package {
		return false
	}
	names := findingNames(b)
	return slices.ContainsFunc(findingNames(a), func(n string) bool { return slices.Contains(names, n) })
}

func storeFindings(ctx context.Context, t *models.SecurityTarget, want []models.SecurityFinding, unknown map[packageKey]bool) error {
	now := date.Now(ctx)
	have, err := db.Select[models.SecurityFinding](ctx, `select * from security_findings where target_id = ? order by id`, t.ID)
	if err != nil {
		return err
	}
	kept := map[int64]bool{}
	var insert []models.SecurityFinding
	type change struct {
		id int64
		f  models.SecurityFinding
	}
	var update []change
	for _, f := range want {
		i := slices.IndexFunc(have, func(h models.SecurityFinding) bool { return !kept[h.ID] && sameFinding(h, f) })
		if i < 0 {
			insert = append(insert, f)
			continue
		}
		h := have[i]
		kept[h.ID] = true
		if h.Version != f.Version || h.Advisory != f.Advisory || !slices.Equal(h.Aliases.V, f.Aliases.V) || h.Kind != f.Kind || h.Severity != f.Severity ||
			h.Level != f.Level || h.Exploited != f.Exploited || h.FixedVersion != f.FixedVersion || h.Title != f.Title || h.URL != f.URL || h.Ignored != f.Ignored {
			update = append(update, change{h.ID, f})
		}
	}
	// Deletions go first: a finding may take over the name of one that is gone.
	gone := []int64{}
	for _, h := range have {
		if !kept[h.ID] && !unknown[packageKey{h.Ecosystem, h.Package}] {
			gone = append(gone, h.ID)
		}
	}
	if len(gone) > 0 {
		if _, err := db.Exec(ctx, `delete from security_findings where id = any(?)`, gone); err != nil {
			return err
		}
	}
	for _, c := range update {
		f := c.f
		if _, err := db.Exec(ctx, `update security_findings set version = ?, advisory = ?, aliases = ?, kind = ?, severity = ?, level = ?, exploited = ?,
			fixed_version = ?, title = ?, url = ?, published_at = ?, ignored = ?, updated_at = ? where id = ?`, f.Version, f.Advisory, f.Aliases, f.Kind,
			f.Severity, f.Level, f.Exploited, f.FixedVersion, f.Title, f.URL, f.PublishedAt, f.Ignored, now, c.id); err != nil {
			return err
		}
	}
	for _, f := range insert {
		if _, err := db.Exec(ctx, `insert into security_findings (server_id, target_id, ecosystem, package, version, advisory, aliases, kind, severity,
			level, exploited, fixed_version, title, url, published_at, ignored, created_at, updated_at)
			values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			on conflict (target_id, ecosystem, package, advisory) do nothing`,
			f.ServerID, f.TargetID, f.Ecosystem, f.Package, f.Version, f.Advisory, f.Aliases, f.Kind, f.Severity, f.Level, f.Exploited,
			f.FixedVersion, f.Title, f.URL, f.PublishedAt, f.Ignored, now, now); err != nil {
			return err
		}
	}
	return nil
}

// syncSecurityIncident keeps one incident per target: opened by its first
// serious finding, told again only about news, resolved when nothing is left.
func syncSecurityIncident(ctx context.Context, t *models.SecurityTarget, quiet bool) error {
	open, err := db.Select[models.SecurityFinding](ctx, `select * from security_findings where target_id = ? and level <> '' and not ignored`, t.ID)
	if err != nil {
		return err
	}
	sortFindings(open)
	rule := securityRulePrefix + strconv.FormatInt(t.ID, 10)
	inc, err := db.SelectOne[models.Incident](ctx, `select * from incidents where server_id = ? and kind = ? and rule_uid = ? and status = 'open'
		for update`, t.ServerID, KindSecurity, rule)
	exists := err == nil
	if err != nil && !db.IsNotFound(err) {
		return err
	}
	if len(open) == 0 {
		if !exists {
			return nil
		}
		message := "nothing left to update"
		if quiet {
			message = "the remaining findings were ignored"
		}
		return resolveSecurity(ctx, inc, t.Name, message, quiet)
	}

	var news []models.SecurityFinding
	for _, f := range open {
		if rules.SeverityRank(f.Level) > rules.SeverityRank(f.NotifiedLevel) || f.NotifiedLevel == "" {
			news = append(news, f)
		}
	}
	now := date.Now(ctx)
	severity, summary := open[0].Level, securitySummary(open)
	switch {
	case !exists:
		if len(news) == 0 {
			waiting, err := markedFixed(ctx, t, rule, now)
			if err != nil || waiting {
				return err
			}
		}
		inc, err = db.SelectOne[models.Incident](ctx, `insert into incidents (server_id, service_key, rule_uid, rule_name, kind, severity, status,
			heal_state, title, summary, opened_at, last_event_at, created_at, updated_at)
			values (?, '', ?, 'Security', ?, ?, 'open', '', ?, ?, ?, ?, ?, ?) returning *`,
			t.ServerID, rule, KindSecurity, severity, t.Name+": security update needed", summary, now, now, now, now)
		if err != nil {
			return fmt.Errorf("open security incident: %w", err)
		}
		news = open // also what was alerted before an earlier incident closed
	case len(news) == 0:
		if inc.Severity != severity || inc.Summary != summary {
			_, err := db.Exec(ctx, `update incidents set severity = ?, summary = ?, updated_at = ? where id = ?`, severity, summary, now, inc.ID)
			return err
		}
		return nil
	default:
		// Something new: an ignored incident speaks up again.
		if _, err := db.Exec(ctx, `update incidents set severity = ?, summary = ?, last_event_at = ?, updated_at = ?, ignored_at = null where id = ?`,
			severity, summary, now, now, inc.ID); err != nil {
			return err
		}
	}
	if _, err := db.Exec(ctx, `update security_findings set notified_level = level where target_id = ? and level <> '' and not ignored`, t.ID); err != nil {
		return err
	}
	eventID, err := addTimeline(ctx, inc.ID, alerting.TimelineFired, securitySummary(news), map[string]any{
		"security": map[string]any{"target": t.Name, "lines": securityLines(news)}}, now)
	if err != nil {
		return err
	}
	return QueueNotifications(ctx, inc.ID, eventID, alerting.NotifyOpened)
}

// fixedGrace is how long "marked as fixed" is believed while the server still
// reports the old version.
const fixedGrace = 24 * time.Hour

// markedFixed says whether a person closed the target's last incident as fixed
// and nothing contradicts it yet: the server has not sent this target's
// software again since, and the grace period is not over.
func markedFixed(ctx context.Context, t *models.SecurityTarget, rule string, now time.Time) (bool, error) {
	inc, err := db.SelectOne[models.Incident](ctx, `select * from incidents where server_id = ? and kind = ? and rule_uid = ?
		order by id desc limit 1`, t.ServerID, KindSecurity, rule)
	if db.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return inc.ClosedByUser && inc.ResolvedAt != nil && now.Sub(*inc.ResolvedAt) < fixedGrace && !t.UpdatedAt.After(*inc.ResolvedAt), nil
}

func resolveSecurity(ctx context.Context, inc models.Incident, target, message string, quiet bool) error {
	now := date.Now(ctx)
	if _, err := db.Exec(ctx, `update incidents set status = 'resolved', resolved_at = ?, last_event_at = ?, summary = ?, updated_at = ? where id = ?`,
		now, now, message, now, inc.ID); err != nil {
		return err
	}
	eventID, err := addTimeline(ctx, inc.ID, alerting.TimelineResolved, message, map[string]any{"security": map[string]any{"target": target}}, now)
	if err != nil || quiet {
		return err
	}
	return QueueNotifications(ctx, inc.ID, eventID, alerting.NotifyResolved)
}

// resolveRemovedTargets closes the incidents of deleted projects and uninstalled programs.
func resolveRemovedTargets(ctx context.Context) error {
	gone, err := db.Select[models.Incident](ctx, `select i.* from incidents i where i.kind = ? and i.status = 'open'
		and not exists (select 1 from security_targets t where i.rule_uid = ?::text || t.id::text)`, KindSecurity, securityRulePrefix)
	if err != nil {
		return err
	}
	for _, inc := range gone {
		name, _, _ := strings.Cut(inc.Title, ": security update needed")
		if err := resolveSecurity(ctx, inc, name, "it is no longer on the server", false); err != nil {
			return err
		}
	}
	return nil
}

// clearSecurity forgets every finding once the checks are switched off.
func clearSecurity(ctx context.Context) error {
	open, err := db.Select[models.Incident](ctx, `select * from incidents where kind = ? and status = 'open'`, KindSecurity)
	if err != nil {
		return err
	}
	for _, inc := range open {
		if err := resolveSecurity(ctx, inc, inc.Title, "security checks were switched off", true); err != nil {
			return err
		}
	}
	for _, table := range []string{"security_findings", "security_lookups", "security_sources"} {
		if _, err := db.Exec(ctx, "delete from "+table); err != nil {
			return err
		}
	}
	_, err = db.Exec(ctx, `update security_state set scanned_at = null where scanned_at is not null`)
	return err
}

func sortFindings(list []models.SecurityFinding) {
	slices.SortStableFunc(list, func(a, b models.SecurityFinding) int {
		return cmp.Or(
			cmp.Compare(rules.SeverityRank(b.Level), rules.SeverityRank(a.Level)),
			cmp.Compare(boolRank(b.Exploited), boolRank(a.Exploited)),
			cmp.Compare(kindRank(a.Kind), kindRank(b.Kind)),
			strings.Compare(a.Package, b.Package),
			strings.Compare(a.Advisory, b.Advisory),
		)
	})
}

func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}

func kindRank(k string) int {
	switch k {
	case vulns.KindVulnerability:
		return 0
	case vulns.KindEOL:
		return 1
	}
	return 2
}

// securitySummary says how much is wrong and what the worst of it is. The list must be sorted.
func securitySummary(list []models.SecurityFinding) string {
	worst := list[0]
	s := worst.Title
	if worst.Kind == vulns.KindVulnerability {
		s = fmt.Sprintf("%s %s has a known vulnerability: %s", worst.Package, worst.Version, worst.Title)
		if worst.Exploited {
			s = fmt.Sprintf("Attackers are using a vulnerability in %s %s: %s", worst.Package, worst.Version, worst.Title)
		}
	}
	if len(list) > 1 {
		s = strings.TrimRight(s, ".…") + fmt.Sprintf(" (and %d more)", len(list)-1)
	}
	return s
}

const maxSecurityLines = 8

// securityLines names each affected package once, worst first, with the version to install.
func securityLines(list []models.SecurityFinding) []string {
	type group struct {
		first models.SecurityFinding
		fixed string
		count int
		used  bool
	}
	var groups []*group
	byKey := map[packageKey]*group{}
	for _, f := range list {
		k := packageKey{f.Ecosystem, f.Package}
		if f.Kind != vulns.KindVulnerability {
			k.name += " " + f.Kind
		}
		g := byKey[k]
		if g == nil {
			g = &group{first: f}
			byKey[k] = g
			groups = append(groups, g)
		}
		g.count++
		g.used = g.used || f.Exploited
		g.fixed = laterVersion(f.Ecosystem, g.fixed, f.FixedVersion)
	}
	var lines []string
	for i, g := range groups {
		if i == maxSecurityLines {
			lines = append(lines, fmt.Sprintf("…and %d more packages", len(groups)-i))
			break
		}
		icon := "🟠"
		if g.first.Level == rules.SeverityCritical {
			icon = "🔴"
		}
		if g.first.Kind != vulns.KindVulnerability {
			line := icon + " " + g.first.Title
			if g.fixed != "" {
				line += ". Move to " + g.fixed + " or later"
			}
			lines = append(lines, line)
			continue
		}
		line := fmt.Sprintf("%s %s %s", icon, g.first.Package, g.first.Version)
		if g.fixed != "" {
			line += " → " + g.fixed
		} else {
			line += " (no fixed version published)"
		}
		if g.used {
			line += ", used in attacks"
		}
		if g.count > 1 {
			line += fmt.Sprintf(", %d vulnerabilities", g.count)
		}
		lines = append(lines, line)
	}
	return lines
}

func laterVersion(ecosystem, a, b string) string {
	if a == "" || (b != "" && vulns.Compare(ecosystem, b, a) > 0) {
		return b
	}
	return a
}

// securityNotice reads the target and lines recorded with a timeline event.
func securityNotice(ctx context.Context, eventID int64) (target, lines string, err error) {
	row, err := db.SelectOne[struct {
		Data db.JSON[struct {
			Security struct {
				Target string   `json:"target"`
				Lines  []string `json:"lines"`
			} `json:"security"`
		}]
	}](ctx, `select data from incident_events where id = ?`, eventID)
	if err != nil {
		return "", "", err
	}
	s := row.Data.V.Security
	return s.Target, strings.Join(s.Lines, "\n"), nil
}
