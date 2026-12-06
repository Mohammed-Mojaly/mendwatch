package bindings

import (
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/internal/alerting"
	"app/internal/notify"
	"app/models"
	"app/support"
)

type BindingInput struct {
	ScopeType   string   `json:"scope_type"`
	ScopeID     string   `json:"scope_id"`
	MinSeverity string   `json:"min_severity"`
	Events      []string `json:"events"`
}

func (f *BindingInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ScopeType, rule.Required, rule.In(alerting.BindGlobal, alerting.BindGroup, alerting.BindServer, alerting.BindRule)),
		rule.Field(&f.MinSeverity, rule.Required, rule.In("info", "warning", "critical")),
		rule.Field(&f.Events, rule.Required, rule.Each(rule.In(notify.Events...))),
	)
}

// Store routes a scope's alerts to a channel. Only channels that passed a test can be bound.
func Store(r *web.Request) *web.Response {
	ch, err := model.FromRoute[models.NotificationChannel](r, "channel")
	if err != nil {
		return web.Fail(err)
	}
	if ch.VerifiedAt == nil {
		return web.Fail(support.FieldError("scope_type", "Send a test message through this channel before routing alerts to it."))
	}
	form, err := r.Validate[BindingInput]()
	if err != nil {
		return web.Fail(err)
	}
	if form.ScopeType == alerting.BindGlobal {
		form.ScopeID = ""
	} else if !scopeExists(r, form.ScopeType, form.ScopeID) {
		return web.Fail(support.FieldError("scope_id", "Choose what this channel should receive alerts for."))
	}
	b := models.ChannelBinding{NotificationChannelID: ch.ID, ScopeType: form.ScopeType, ScopeID: form.ScopeID,
		MinSeverity: form.MinSeverity, Events: db.NewJSON(form.Events)}
	if err := model.Create(r, &b); err != nil {
		return web.Fail(err)
	}
	_ = actions.Audit(r, models.CurrentUser(r), r.IP(), "binding.created", "channel", strconv.FormatInt(ch.ID, 10),
		map[string]any{"scope": form.ScopeType + ":" + form.ScopeID, "min_severity": form.MinSeverity, "events": form.Events})
	inertia.Flash(r, "success", "saved")
	return web.Back()
}

func Destroy(r *web.Request) *web.Response {
	b, err := model.FromRoute[models.ChannelBinding](r, "binding")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &b); err != nil {
		return web.Fail(err)
	}
	_ = actions.Audit(r, models.CurrentUser(r), r.IP(), "binding.deleted", "channel", strconv.FormatInt(b.NotificationChannelID, 10),
		map[string]any{"scope": b.ScopeType + ":" + b.ScopeID})
	inertia.Flash(r, "success", "deleted")
	return web.Back()
}

func scopeExists(r *web.Request, typ, id string) bool {
	query := map[string]string{
		alerting.BindGroup:  `select exists (select 1 from server_groups where id::text = ?)`,
		alerting.BindServer: `select exists (select 1 from servers where id::text = ?)`,
		alerting.BindRule:   `select exists (select 1 from rules where uid = ?)`,
	}[typ]
	ok, err := db.SelectOne[bool](r, query, id)
	return err == nil && ok
}
