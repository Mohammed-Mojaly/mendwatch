package rules

import (
	"context"
	"encoding/json"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/rules"
	"github.com/google/uuid"

	"app/actions"
	"app/internal/notify"
	"app/models"
	"app/support"
)

// RuleInput carries the rule as raw JSON: rule durations and values have their own JSON forms.
type RuleInput struct {
	ScopeType  string         `json:"scope_type"`
	ScopeID    string         `json:"scope_id"`
	Definition map[string]any `json:"definition"`
	ReturnTo   string         `json:"return_to"`
}

// Prefill opens the rule form for a scope, e.g. from a server's page, and goes back there after saving.
type Prefill struct {
	ScopeType string `json:"scope_type"`
	ScopeID   string `json:"scope_id"`
	ReturnTo  string `json:"return_to"`
}

// afterSave sends the user back to a page of this app they came from, or to the rule list.
func afterSave(to string) *web.Response {
	if strings.HasPrefix(to, "/") && !strings.HasPrefix(to, "//") && !strings.ContainsAny(to, "\\\r\n") {
		return web.Redirect(to)
	}
	return web.Redirect("/rules")
}

func Index(r *web.Request) *web.Response {
	list, err := model.Query[models.Rule]().OrderByRaw("case scope_type when 'global' then 0 when 'group' then 1 when 'server' then 2 else 3 end").
		OrderBy("scope_id").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	affected, err := actions.AffectedServers(r)
	if err != nil {
		return web.Fail(err)
	}
	scopes, err := scopeOptions(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Rules/Index", inertia.Props{"rules": list, "affected": affected, "scopes": scopes})
}

func Create(r *web.Request) *web.Response {
	scopes, err := scopeOptions(r)
	if err != nil {
		return web.Fail(err)
	}
	prefill, err := r.Query[Prefill]()
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Rules/Form", inertia.Props{"rule": nil, "scopes": scopes, "schema": schema(), "prefill": prefill})
}

func Edit(r *web.Request) *web.Response {
	rule, err := model.FromRoute[models.Rule](r, "rule")
	if err != nil {
		return web.Fail(err)
	}
	scopes, err := scopeOptions(r)
	if err != nil {
		return web.Fail(err)
	}
	prefill, err := r.Query[Prefill]()
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Rules/Form", inertia.Props{"rule": rule, "scopes": scopes, "schema": schema(), "prefill": prefill})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Bind[RuleInput]()
	if err != nil {
		return web.Fail(err)
	}
	def, err := normalize(r, &form)
	if err != nil {
		return web.Fail(err)
	}
	def.ID = uuid.NewString()
	row := models.Rule{UID: def.ID, ScopeType: form.ScopeType, ScopeID: form.ScopeID, Name: def.Name, Enabled: def.Enabled, Definition: db.NewJSON(def)}
	err = db.Transaction(r, func(ctx context.Context) error {
		if err := model.Create(ctx, &row); err != nil {
			return err
		}
		return actions.Audit(ctx, models.CurrentUser(r), r.IP(), "rule.created", "rule", row.UID, map[string]any{"rule": def, "scope": form.ScopeType + ":" + form.ScopeID})
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "success", "saved")
	return afterSave(form.ReturnTo)
}

func Update(r *web.Request) *web.Response {
	row, err := model.FromRoute[models.Rule](r, "rule")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Bind[RuleInput]()
	if err != nil {
		return web.Fail(err)
	}
	def, err := normalize(r, &form)
	if err != nil {
		return web.Fail(err)
	}
	def.ID = row.UID
	err = db.Transaction(r, func(ctx context.Context) error {
		if err := model.Update(ctx, &row, db.Values{"scope_type": form.ScopeType, "scope_id": form.ScopeID, "name": def.Name,
			"enabled": def.Enabled, "definition": db.NewJSON(def)}); err != nil {
			return err
		}
		return actions.Audit(ctx, models.CurrentUser(r), r.IP(), "rule.updated", "rule", row.UID, map[string]any{"rule": def, "scope": form.ScopeType + ":" + form.ScopeID})
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "success", "saved")
	return afterSave(form.ReturnTo)
}

func Destroy(r *web.Request) *web.Response {
	row, err := model.FromRoute[models.Rule](r, "rule")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &row); err != nil {
		return web.Fail(err)
	}
	_, _ = db.Exec(r, `delete from channel_bindings where scope_type = 'rule' and scope_id = ?`, row.UID)
	_ = actions.Audit(r, models.CurrentUser(r), r.IP(), "rule.deleted", "rule", row.UID, map[string]any{"name": row.Name})
	inertia.Flash(r, "success", "deleted")
	return web.Back()
}

// normalize validates the scope, ties service-scope rules to their service, and validates the rule.
func normalize(ctx context.Context, form *RuleInput) (rules.Rule, error) {
	var def rules.Rule
	raw, err := json.Marshal(form.Definition)
	if err == nil {
		err = json.Unmarshal(raw, &def)
	}
	if err != nil {
		return def, support.FieldError("definition", "The rule could not be read: "+err.Error())
	}
	def.Schema = rules.SchemaVersion
	def.Name = strings.TrimSpace(def.Name)
	if def.Notify == rules.NotifyAlways {
		def.Notify = ""
	}
	switch form.ScopeType {
	case rules.ScopeGlobal:
		form.ScopeID = ""
	case rules.ScopeGroup:
		if !exists(ctx, `select exists (select 1 from server_groups where id::text = ?)`, form.ScopeID) {
			return def, support.FieldError("scope_id", "Choose a group.")
		}
	case rules.ScopeServer:
		if !exists(ctx, `select exists (select 1 from servers where id::text = ?)`, form.ScopeID) {
			return def, support.FieldError("scope_id", "Choose a server.")
		}
	case rules.ScopeService:
		key, err := db.SelectOne[string](ctx, `select service_key from services where id::text = ?`, form.ScopeID)
		if err != nil {
			return def, support.FieldError("scope_id", "Choose a service.")
		}
		def.Target = rules.Target{Type: rules.TargetService, Value: key}
	default:
		return def, support.FieldError("scope_type", "Choose where the rule applies.")
	}
	if err := def.Validate(); err != nil {
		return def, support.FieldError("definition", err.Error())
	}
	return def, nil
}

func exists(ctx context.Context, query string, args ...any) bool {
	ok, err := db.SelectOne[bool](ctx, query, args...)
	return err == nil && ok
}

type option struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Extra string `json:"extra,omitempty"`
}

func scopeOptions(ctx context.Context) (map[string][]option, error) {
	groups, err := db.Select[option](ctx, `select id::text as id, name as label from server_groups order by name`)
	if err != nil {
		return nil, err
	}
	servers, err := db.Select[option](ctx, `select id::text as id, name as label from servers order by name`)
	if err != nil {
		return nil, err
	}
	svcs, err := db.Select[option](ctx, `select v.id::text as id, s.name || ' / ' || v.name as label, v.kind as extra
		from services v join servers s on s.id = v.server_id where v.present order by s.name, v.name`)
	if err != nil {
		return nil, err
	}
	kinds, err := db.Select[string](ctx, `select distinct kind from services order by kind`)
	if err != nil {
		return nil, err
	}
	kindOpts := make([]option, 0, len(kinds)+len(rules.RepairableKinds))
	seen := map[string]bool{}
	for _, k := range append(append([]string{}, rules.RepairableKinds...), kinds...) {
		if !seen[k] {
			seen[k] = true
			kindOpts = append(kindOpts, option{ID: k, Label: k})
		}
	}
	return map[string][]option{"group": groups, "server": servers, "service": svcs, "kind": kindOpts}, nil
}

func schema() map[string]any {
	ops := map[string][]string{}
	for _, m := range rules.Metrics() {
		ops[m] = rules.OpsFor(m)
	}
	return map[string]any{
		"metrics":        rules.Metrics(),
		"ops":            ops,
		"actions":        []string{rules.ActionRestart, rules.ActionReload, rules.ActionNotify},
		"notify":         []string{rules.NotifyAlways, rules.NotifyOnFailure, rules.NotifyNever},
		"severities":     []string{rules.SeverityInfo, rules.SeverityWarning, rules.SeverityCritical},
		"targets":        []string{rules.TargetKind, rules.TargetServer, rules.TargetProtected, rules.TargetAll},
		"scopes":         []string{rules.ScopeGlobal, rules.ScopeGroup, rules.ScopeServer, rules.ScopeService},
		"events":         notify.Events,
		"limits":         map[string]any{"max_attempts": rules.MaxAttemptsLimit},
		"kinds":          rules.RepairableKinds,
		"schema_version": rules.SchemaVersion,
	}
}
