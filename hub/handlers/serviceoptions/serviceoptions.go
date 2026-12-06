package serviceoptions

import (
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Options struct {
	AutoHeal    *bool `json:"auto_heal"`
	Maintenance *bool `json:"maintenance"`
}

func Update(r *web.Request) *web.Response {
	svc, err := model.FromRoute[models.Service](r, "service")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Bind[Options]()
	if err != nil {
		return web.Fail(err)
	}
	values := db.Values{}
	if form.AutoHeal != nil {
		values["auto_heal"] = *form.AutoHeal
	}
	if form.Maintenance != nil {
		values["maintenance"] = *form.Maintenance
	}
	if len(values) == 0 {
		return web.Back()
	}
	if err := model.Update(r, &svc, values); err != nil {
		return web.Fail(err)
	}
	_ = actions.Audit(r, models.CurrentUser(r), r.IP(), "service.updated", "service", strconv.FormatInt(svc.ID, 10),
		map[string]any{"service": svc.ServiceKey, "server_id": svc.ServerID, "changes": values})
	inertia.Flash(r, "success", "saved")
	return web.Back()
}
