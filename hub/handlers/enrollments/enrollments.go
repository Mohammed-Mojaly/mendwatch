package enrollments

import (
	"fmt"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/services"
)

type NewServer struct {
	Name          string `json:"name"`
	ServerGroupID *int64 `json:"server_group_id"`
}

func (f *NewServer) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Max(120)),
		rule.Field(&f.ServerGroupID, model.Exists[models.ServerGroup]()),
	)
}

func Create(r *web.Request) *web.Response {
	groups, err := model.Query[models.ServerGroup]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Servers/Add", inertia.Props{"groups": groups, "enrollment": nil})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[NewServer]()
	if err != nil {
		return web.Fail(err)
	}
	settings, err := actions.LoadSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	token, rec, err := actions.CreateEnrollmentToken(r, models.CurrentUser(r), form.Name, form.ServerGroupID)
	if err != nil {
		return web.Fail(err)
	}
	groups, err := model.Query[models.ServerGroup]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	_ = actions.Audit(r, models.CurrentUser(r), r.IP(), "enrollment.created", "enrollment_token", fmt.Sprint(rec.ID), map[string]any{"name": form.Name})

	release := strings.TrimRight(services.From(r).AgentReleaseURL, "/")
	flags := ""
	if strings.HasPrefix(settings.HubURL, "http://") {
		flags = " --insecure"
	}
	command := fmt.Sprintf("curl -fsSL %s/install.sh | sudo sh -s -- --hub %s --token %s%s", release, settings.HubURL, token, flags)
	return inertia.Render("Servers/Add", inertia.Props{
		"groups": groups,
		"enrollment": map[string]any{
			"command":    command,
			"token":      token,
			"hub_url":    settings.HubURL,
			"expires_at": rec.ExpiresAt,
			"name":       form.Name,
		},
	})
}
