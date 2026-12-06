package actions

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/rules"

	"app/internal/gateway"
	"app/services"
)

type scopedRow struct {
	ScopeType  string
	ScopeID    string
	Enabled    bool
	Definition db.JSON[rules.Rule]
	UpdatedAt  time.Time
}

// ScopedRules loads every stored rule with its scope.
func ScopedRules(ctx context.Context) ([]rules.Scoped, error) {
	rows, err := db.Select[scopedRow](ctx, `select scope_type, scope_id, enabled, definition, updated_at from rules`)
	if err != nil {
		return nil, fmt.Errorf("load rules: %w", err)
	}
	out := make([]rules.Scoped, 0, len(rows))
	for _, r := range rows {
		rule := r.Definition.V
		rule.Enabled = r.Enabled
		out = append(out, rules.Scoped{Rule: rule, ScopeType: r.ScopeType, ScopeID: r.ScopeID, UpdatedAt: r.UpdatedAt})
	}
	return out, nil
}

// ServerScope returns the scopes that apply to a server.
func ServerScope(ctx context.Context, serverID int64) (rules.ServerContext, error) {
	sc := rules.ServerContext{ServerID: strconv.FormatInt(serverID, 10)}
	groups, err := db.Select[int64](ctx, `select server_group_id from server_group_members where server_id = ?`, serverID)
	if err != nil {
		return sc, err
	}
	for _, g := range groups {
		sc.GroupIDs = append(sc.GroupIDs, strconv.FormatInt(g, 10))
	}
	svcs, err := db.Select[int64](ctx, `select id from services where server_id = ?`, serverID)
	if err != nil {
		return sc, err
	}
	for _, s := range svcs {
		sc.ServiceIDs = append(sc.ServiceIDs, strconv.FormatInt(s, 10))
	}
	return sc, nil
}

// EffectiveRules resolves the final rule list for a server.
func EffectiveRules(ctx context.Context, serverID int64) ([]rules.Rule, error) {
	all, err := ScopedRules(ctx)
	if err != nil {
		return nil, err
	}
	sc, err := ServerScope(ctx, serverID)
	if err != nil {
		return nil, err
	}
	return rules.Resolve(all, sc), nil
}

// EffectivePolicy builds the server's policy and bumps its version when it changed.
func EffectivePolicy(ctx context.Context, serverID int64) (protocol.Policy, error) {
	resolved, err := EffectiveRules(ctx, serverID)
	if err != nil {
		return protocol.Policy{}, err
	}
	srv, err := db.SelectOne[struct {
		Maintenance   bool
		PolicyVersion int64
		PolicyHash    string
		CustomUnits   db.JSON[[]string]
	}](ctx, `select maintenance, policy_version, policy_hash, custom_units from servers where id = ?`, serverID)
	if err != nil {
		return protocol.Policy{}, err
	}
	maint, err := db.Select[string](ctx, `select service_key from services where server_id = ? and maintenance order by service_key`, serverID)
	if err != nil {
		return protocol.Policy{}, err
	}
	noHeal, err := db.Select[string](ctx, `select service_key from services where server_id = ? and not auto_heal order by service_key`, serverID)
	if err != nil {
		return protocol.Policy{}, err
	}

	agentRules := make([]rules.Rule, 0, len(resolved))
	for _, r := range resolved {
		if r.When.Metric != rules.MetricServerOffline {
			agentRules = append(agentRules, r)
		}
	}
	p := protocol.Policy{Rules: agentRules, Maintenance: srv.Maintenance, MaintenanceServices: maint, AutoHealDisabled: noHeal,
		CustomUnits: srv.CustomUnits.V}
	raw, _ := json.Marshal(p)
	sum := sha256.Sum256(raw)
	hash := hex.EncodeToString(sum[:])

	p.Version = srv.PolicyVersion
	if hash != srv.PolicyHash || p.Version == 0 {
		p.Version, err = db.SelectOne[int64](ctx, `update servers set policy_version = policy_version + 1, policy_hash = ?, updated_at = ?
			where id = ? returning policy_version`, hash, date.Now(ctx), serverID)
		if err != nil {
			return protocol.Policy{}, err
		}
	}
	return p, nil
}

// SyncPolicies pushes a new policy to every connected agent whose policy changed.
func SyncPolicies(ctx context.Context) error {
	gw := services.From(ctx).Gateway
	if gw == nil {
		return nil
	}
	for serverID, sent := range gw.Connected() {
		p, err := EffectivePolicy(ctx, serverID)
		if err != nil {
			logErr(ctx, "build policy", err)
			continue
		}
		if p.Version == sent {
			continue
		}
		if _, err := gw.Send(serverID, protocol.TypePolicy, p); err != nil && !errors.Is(err, gateway.ErrNotConnected) {
			logErr(ctx, "push policy", err)
		}
	}
	return nil
}

// AffectedServers maps each rule UID to the IDs of the servers where it is in effect.
func AffectedServers(ctx context.Context) (map[string][]int64, error) {
	all, err := ScopedRules(ctx)
	if err != nil {
		return nil, err
	}
	ids, err := db.Select[int64](ctx, `select id from servers order by id`)
	if err != nil {
		return nil, err
	}
	members, err := db.Select[struct {
		ServerID      int64
		ServerGroupID int64
	}](ctx, `select server_id, server_group_id from server_group_members`)
	if err != nil {
		return nil, err
	}
	svcs, err := db.Select[struct {
		ID       int64
		ServerID int64
	}](ctx, `select id, server_id from services`)
	if err != nil {
		return nil, err
	}
	contexts := map[int64]*rules.ServerContext{}
	for _, id := range ids {
		contexts[id] = &rules.ServerContext{ServerID: strconv.FormatInt(id, 10)}
	}
	for _, m := range members {
		if c := contexts[m.ServerID]; c != nil {
			c.GroupIDs = append(c.GroupIDs, strconv.FormatInt(m.ServerGroupID, 10))
		}
	}
	for _, s := range svcs {
		if c := contexts[s.ServerID]; c != nil {
			c.ServiceIDs = append(c.ServiceIDs, strconv.FormatInt(s.ID, 10))
		}
	}
	out := map[string][]int64{}
	for _, id := range ids {
		for _, r := range rules.Resolve(all, *contexts[id]) {
			out[r.ID] = append(out[r.ID], id)
		}
	}
	return out, nil
}
