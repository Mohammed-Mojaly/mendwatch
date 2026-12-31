package actions

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/rules"

	"app/internal/vulns"
	"app/models"
)

// Which packages a report holds. The default is those that need action.
const (
	ShowCritical  = "critical"
	ShowWarning   = "warning"
	ShowExploited = "exploited"
	ShowEndOfLife = "end_of_life"
	ShowListed    = "listed"
	ShowIgnored   = "ignored"
)

// SecurityQuery selects what a report holds.
type SecurityQuery struct {
	Show   string `json:"show"`
	Server int64  `json:"server"`
	Kind   string `json:"kind"`   // system, software or app; empty for all
	Search string `json:"search"` // in package, project, server and advisory names
	Page   int    `json:"page"`   // from 1; 0 for everything
}

// Valid reports whether the query names known values.
func (q SecurityQuery) Valid() bool {
	shows := []string{"", ShowCritical, ShowWarning, ShowExploited, ShowEndOfLife, ShowListed, ShowIgnored}
	kinds := []string{"", protocol.TargetSystem, protocol.TargetSoftware, protocol.TargetApp}
	return slices.Contains(shows, q.Show) && slices.Contains(kinds, q.Kind)
}

// SecurityPackage is one affected package of one target with all its problems.
type SecurityPackage struct {
	ServerID     int64             `json:"server_id"`
	ServerName   string            `json:"server_name"`
	TargetID     int64             `json:"target_id"`
	TargetName   string            `json:"target_name"`
	TargetKind   string            `json:"target_kind"`
	Path         string            `json:"path"`
	Ecosystem    string            `json:"ecosystem"`
	Package      string            `json:"package"`
	Version      string            `json:"version"`
	FixedVersion string            `json:"fixed_version"`
	Level        string            `json:"level"`
	Exploited    bool              `json:"exploited"`
	EndOfLife    bool              `json:"end_of_life"`
	Command      string            `json:"command"` // empty when there is no safe one to suggest
	Findings     []SecurityProblem `json:"findings"`
}

// SecurityProblem is one advisory of a SecurityPackage.
type SecurityProblem struct {
	ID          int64      `json:"id"`
	Advisory    string     `json:"advisory"`
	Kind        string     `json:"kind"`
	Severity    string     `json:"severity"`
	Exploited   bool       `json:"exploited"`
	Title       string     `json:"title"`
	URL         string     `json:"url"`
	PublishedAt *time.Time `json:"published_at"`
}

// SecurityReport is what the Security page shows. Counts are packages.
type SecurityReport struct {
	Critical  int               `json:"critical"`
	Warning   int               `json:"warning"`
	Exploited int               `json:"exploited"`
	EndOfLife int               `json:"end_of_life"`
	Listed    int               `json:"listed"`
	Ignored   int               `json:"ignored"`
	Packages  []SecurityPackage `json:"packages"`
	Total     int               `json:"total"` // on all pages
	Page      int               `json:"page"`
	Pages     int               `json:"pages"`
}

const reportPageSize = 25

// LoadSecurityReport groups findings by package, worst first.
func LoadSecurityReport(ctx context.Context, q SecurityQuery) (SecurityReport, error) {
	report := SecurityReport{Packages: []SecurityPackage{}}
	rows, err := db.Select[struct {
		models.SecurityFinding
		ServerName string
		TargetName string
		TargetKind string
		Path       string
	}](ctx, `select f.*, s.name as server_name, t.name as target_name, t.kind as target_kind, t.path
		from security_findings f join security_targets t on t.id = f.target_id join servers s on s.id = f.server_id
		where (? = 0 or f.server_id = ?) and (? = '' or t.kind = ?) order by f.id`, q.Server, q.Server, q.Kind, q.Kind)
	if err != nil {
		return report, err
	}
	type key struct {
		target             int64
		ecosystem, name    string
		ignored, endOfLife bool
	}
	groups := map[key]*SecurityPackage{}
	var order []key
	for _, f := range rows {
		k := key{f.TargetID, f.Ecosystem, f.Package, f.Ignored, f.Kind != vulns.KindVulnerability}
		g := groups[k]
		if g == nil {
			g = &SecurityPackage{ServerID: f.ServerID, ServerName: f.ServerName, TargetID: f.TargetID, TargetName: f.TargetName,
				TargetKind: f.TargetKind, Path: f.Path, Ecosystem: f.Ecosystem, Package: f.Package, Version: f.Version, EndOfLife: k.endOfLife}
			groups[k] = g
			order = append(order, k)
		}
		if rules.SeverityRank(f.Level) > rules.SeverityRank(g.Level) || g.Level == "" {
			g.Level = f.Level
		}
		g.Exploited = g.Exploited || f.Exploited
		g.FixedVersion = laterVersion(f.Ecosystem, g.FixedVersion, f.FixedVersion)
		g.Findings = append(g.Findings, SecurityProblem{ID: f.ID, Advisory: f.Advisory, Kind: f.Kind, Severity: f.Severity, Exploited: f.Exploited,
			Title: f.Title, URL: f.URL, PublishedAt: f.PublishedAt})
	}
	search := strings.ToLower(strings.TrimSpace(q.Search))
	for _, k := range order {
		g := groups[k]
		if !g.matches(search) {
			continue
		}
		action := !k.ignored && g.Level != ""
		show := false
		count := func(name string, in bool, n *int) {
			if in {
				*n++
				show = show || q.Show == name
			}
		}
		count(ShowIgnored, k.ignored, &report.Ignored)
		count(ShowListed, !k.ignored && g.Level == "", &report.Listed)
		count(ShowCritical, action && g.Level == rules.SeverityCritical, &report.Critical)
		count(ShowWarning, action && g.Level != rules.SeverityCritical, &report.Warning)
		count(ShowExploited, action && g.Exploited, &report.Exploited)
		count(ShowEndOfLife, action && g.EndOfLife, &report.EndOfLife)
		if !show && !(q.Show == "" && action) {
			continue
		}
		if !g.EndOfLife && g.FixedVersion != "" {
			g.Command = updateCommand(g.TargetKind, g.Path, g.Ecosystem, g.Package)
		}
		slices.SortStableFunc(g.Findings, func(a, b SecurityProblem) int {
			return cmp.Or(cmp.Compare(boolRank(b.Exploited), boolRank(a.Exploited)), cmp.Compare(vulns.SeverityRank(b.Severity), vulns.SeverityRank(a.Severity)))
		})
		report.Packages = append(report.Packages, *g)
	}
	slices.SortStableFunc(report.Packages, func(a, b SecurityPackage) int {
		return cmp.Or(
			cmp.Compare(rules.SeverityRank(b.Level), rules.SeverityRank(a.Level)),
			cmp.Compare(boolRank(b.Exploited), boolRank(a.Exploited)),
			strings.Compare(a.ServerName, b.ServerName), cmp.Compare(a.TargetID, b.TargetID), strings.Compare(a.Package, b.Package))
	})
	report.Total = len(report.Packages)
	report.Pages = max(1, (report.Total+reportPageSize-1)/reportPageSize)
	if q.Page > 0 {
		report.Page = min(q.Page, report.Pages)
		from := (report.Page - 1) * reportPageSize
		report.Packages = report.Packages[from:min(from+reportPageSize, report.Total)]
	}
	return report, nil
}

var (
	plainPath    = regexp.MustCompile(`^/[A-Za-z0-9._/@+-]*$`)
	plainPackage = regexp.MustCompile(`^@?[A-Za-z0-9][A-Za-z0-9._/-]*$`)
)

func (g *SecurityPackage) matches(search string) bool {
	if search == "" {
		return true
	}
	has := func(s string) bool { return strings.Contains(strings.ToLower(s), search) }
	return has(g.Package) || has(g.TargetName) || has(g.Path) || has(g.ServerName) ||
		slices.ContainsFunc(g.Findings, func(f SecurityProblem) bool { return has(f.Advisory) || has(f.Title) })
}

// updateCommand suggests how to update packages of one target. Names and paths
// come from the server, and people paste this into a root shell: anything
// unusual gets no command instead of a quoted one.
func updateCommand(kind, path, ecosystem string, packages ...string) string {
	switch {
	case kind == protocol.TargetApp:
		if !plainPath.MatchString(path) || slices.ContainsFunc(packages, func(p string) bool { return !plainPackage.MatchString(p) }) {
			return ""
		}
		names := strings.Join(packages, " ")
		switch ecosystem {
		case "Packagist":
			return fmt.Sprintf("cd %s && composer update %s --with-dependencies", path, names)
		case "npm":
			return fmt.Sprintf("cd %s && npm update %s", path, names)
		}
	case strings.HasPrefix(ecosystem, "Ubuntu:"), strings.HasPrefix(ecosystem, "Debian:"):
		return "sudo apt update && sudo apt upgrade"
	case strings.HasPrefix(ecosystem, "AlmaLinux:"), strings.HasPrefix(ecosystem, "Rocky Linux:"):
		return "sudo dnf upgrade"
	}
	return ""
}

// IgnoreSecurity silences the current problems of a finding's package, on its
// target or everywhere. Problems published later alert as usual.
func IgnoreSecurity(ctx context.Context, user *models.User, f models.SecurityFinding, everywhere bool) error {
	var target, userID *int64
	if !everywhere {
		target = &f.TargetID
	}
	if user != nil {
		userID = &user.ID
	}
	_, err := db.Exec(ctx, `insert into security_ignores (target_id, ecosystem, package, advisory, user_id, created_at)
		select distinct ?::bigint, ecosystem, package, advisory, ?::bigint, ?::timestamptz from security_findings
		where ecosystem = ? and package = ? and not ignored and (? or target_id = ?)
		and (kind = 'vulnerability') = (? = 'vulnerability')`,
		target, userID, date.Now(ctx), f.Ecosystem, f.Package, everywhere, f.TargetID, f.Kind)
	if err != nil {
		return fmt.Errorf("ignore %s: %w", f.Package, err)
	}
	return ReconcileSecurity(ctx, true)
}

// UnignoreSecurity removes the ignores that cover a finding's package.
func UnignoreSecurity(ctx context.Context, f models.SecurityFinding) error {
	_, err := db.Exec(ctx, `delete from security_ignores where ecosystem = ? and package = ? and (target_id is null or target_id = ?)`,
		f.Ecosystem, f.Package, f.TargetID)
	if err != nil {
		return fmt.Errorf("watch %s again: %w", f.Package, err)
	}
	return ReconcileSecurity(ctx, true)
}

// SecurityCounts are the affected packages of one server.
type SecurityCounts struct {
	Critical   int64      `json:"critical"`
	Warning    int64      `json:"warning"`
	SoftwareAt *time.Time `json:"software_at"`
}

// ServerSecurity summarises one server for its own page.
func ServerSecurity(ctx context.Context, serverID int64) (SecurityCounts, error) {
	return db.SelectOne[SecurityCounts](ctx, `with p as (
			select bool_or(level = 'critical') as critical from security_findings
			where server_id = ? and level <> '' and not ignored group by target_id, ecosystem, package, kind = 'vulnerability')
		select (select count(*) from p where critical) as critical, (select count(*) from p where not critical) as warning, software_at
		from servers where id = ?`, serverID, serverID)
}
