package incidentactions

import (
	"strconv"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type ActionInput struct {
	Action string  `json:"action"`
	IDs    []int64 `json:"ids"`
}

func (f *ActionInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Action, rule.Required, rule.In(actions.IncidentIgnore, actions.IncidentUnignore, actions.IncidentResolve)),
		rule.Field(&f.IDs, rule.Required, rule.Max(200)),
	)
}

var done = map[string]string{
	actions.IncidentIgnore:   "incidents_ignored",
	actions.IncidentUnignore: "incidents_unignored",
	actions.IncidentResolve:  "incidents_resolved",
}

// Store ignores open incidents, watches them again or closes them as fixed.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[ActionInput]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	changed, err := actions.ActOnIncidents(r, user, form.Action, form.IDs)
	if err != nil {
		return web.Fail(err)
	}
	for _, inc := range changed {
		_ = actions.Audit(r, user, r.IP(), "incident."+form.Action, "incident", strconv.FormatInt(inc.ID, 10), map[string]any{"title": inc.Title})
	}
	inertia.Flash(r, "success", done[form.Action])
	return web.Back()
}
