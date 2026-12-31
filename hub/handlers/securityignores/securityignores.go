package securityignores

import (
	"strconv"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type IgnoreInput struct {
	Finding    int64 `json:"finding"`
	Everywhere bool  `json:"everywhere"`
}

func (f *IgnoreInput) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Finding, rule.Required, rule.Exists("security_findings", "id")))
}

// Store ignores the current problems of the package a finding belongs to.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[IgnoreInput]()
	if err != nil {
		return web.Fail(err)
	}
	f, err := model.Find[models.SecurityFinding](r, form.Finding)
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	if err := actions.IgnoreSecurity(r, user, f, form.Everywhere); err != nil {
		return web.Fail(err)
	}
	_ = actions.Audit(r, user, r.IP(), "security.ignored", "server", strconv.FormatInt(f.ServerID, 10),
		map[string]any{"package": f.Package, "version": f.Version, "everywhere": form.Everywhere})
	inertia.Flash(r, "success", "ignored")
	return web.Back()
}

// Destroy watches the package of a finding again.
func Destroy(r *web.Request) *web.Response {
	f, err := model.Query[models.SecurityFinding]().FromRoute(r, "finding")
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.UnignoreSecurity(r, f); err != nil {
		return web.Fail(err)
	}
	_ = actions.Audit(r, models.CurrentUser(r), r.IP(), "security.unignored", "server", strconv.FormatInt(f.ServerID, 10),
		map[string]any{"package": f.Package})
	inertia.Flash(r, "success", "saved")
	return web.Back()
}
