package rules

import (
	"slices"
	"sort"
	"time"
)

// Scope types, from least to most specific.
const (
	ScopeGlobal  = "global"
	ScopeGroup   = "group"
	ScopeServer  = "server"
	ScopeService = "service"
)

// ScopeRank orders scopes by specificity.
func ScopeRank(scope string) int {
	switch scope {
	case ScopeGlobal:
		return 1
	case ScopeGroup:
		return 2
	case ScopeServer:
		return 3
	case ScopeService:
		return 4
	}
	return 0
}

// Scoped is a rule attached to a scope, as stored by the hub.
type Scoped struct {
	Rule      Rule
	ScopeType string
	ScopeID   string
	UpdatedAt time.Time
}

// ServerContext says which scopes apply to one server.
type ServerContext struct {
	ServerID   string
	GroupIDs   []string
	ServiceIDs []string // hub identifiers of the server's services, matched against service scopes
}

func (c ServerContext) applies(s Scoped) bool {
	switch s.ScopeType {
	case ScopeGlobal:
		return true
	case ScopeGroup:
		return slices.Contains(c.GroupIDs, s.ScopeID)
	case ScopeServer:
		return s.ScopeID == c.ServerID
	case ScopeService:
		return slices.Contains(c.ServiceIDs, s.ScopeID)
	}
	return false
}

// Key identifies what a rule decides, so a more specific rule replaces a broader one.
// Severity is part of the key so tiered rules (disk 85% warning, 95% critical) coexist.
func Key(r Rule) string {
	return r.Target.Type + "|" + r.Target.Value + "|" + conditionKey(r)
}

// conditionKey is the part of Key about the condition. A numeric threshold is
// left out, so a server can raise or lower one, but a status is kept: "down"
// and "degraded" are different problems with rules of their own.
func conditionKey(r Rule) string {
	k := r.When.Metric + "|" + r.When.Mount + "|" + r.Severity
	if r.When.Metric == MetricServiceStatus {
		k += "|" + r.When.Value.Str
	}
	return k
}

// Resolve flattens scoped rules into the final list for one server.
// For each key the most specific scope wins; at equal scope the most recently
// updated rule wins, then the smallest ID. A disabled winner removes the key,
// which is how a broader rule is switched off for one group, server or service.
func Resolve(all []Scoped, ctx ServerContext) []Rule {
	winners := map[string]Scoped{}
	for _, s := range all {
		if !ctx.applies(s) {
			continue
		}
		k := Key(s.Rule)
		cur, ok := winners[k]
		if !ok || beats(s, cur) {
			winners[k] = s
		}
	}

	out := make([]Rule, 0, len(winners))
	for _, s := range winners {
		if s.Rule.Enabled {
			out = append(out, s.Rule)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func beats(a, b Scoped) bool {
	ra, rb := ScopeRank(a.ScopeType), ScopeRank(b.ScopeType)
	if ra != rb {
		return ra > rb
	}
	if !a.UpdatedAt.Equal(b.UpdatedAt) {
		return a.UpdatedAt.After(b.UpdatedAt)
	}
	return a.Rule.ID < b.Rule.ID
}

// Subject describes a service for target matching on the agent.
type Subject struct {
	ID        string
	Kind      string
	Protected bool
}

// Matches reports whether a service-level rule targets the subject.
func (t Target) Matches(s Subject) bool {
	switch t.Type {
	case TargetService:
		return t.Value == s.ID
	case TargetKind:
		return t.Value == s.Kind
	case TargetProtected:
		return s.Protected
	case TargetAll:
		return true
	}
	return false
}

func targetRank(t string) int {
	switch t {
	case TargetService:
		return 3
	case TargetKind:
		return 2
	case TargetProtected:
		return 1
	}
	return 0
}

// ForService returns the rules that apply to one service. When several rules
// watch the same metric, mount and severity, only the one with the most specific
// target is kept, so a rule for one service replaces a rule for its kind.
func ForService(rs []Rule, s Subject) []Rule {
	best := map[string]Rule{}
	for _, r := range rs {
		if !r.Enabled || !IsServiceMetric(r.When.Metric) || !r.Target.Matches(s) {
			continue
		}
		k := conditionKey(r)
		cur, ok := best[k]
		if !ok || targetRank(r.Target.Type) > targetRank(cur.Target.Type) ||
			(targetRank(r.Target.Type) == targetRank(cur.Target.Type) && r.ID < cur.ID) {
			best[k] = r
		}
	}
	out := make([]Rule, 0, len(best))
	for _, r := range best {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// ForServer returns the enabled server-level rules the agent evaluates.
// server.offline is evaluated by the hub only and is left out.
func ForServer(rs []Rule) []Rule {
	var out []Rule
	for _, r := range rs {
		if r.Enabled && r.Target.Type == TargetServer && r.When.Metric != MetricServerOffline {
			out = append(out, r)
		}
	}
	return out
}
