package servermaintenance

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Toggle struct {
	On bool `json:"on"`
}

func Store(r *web.Request) *web.Response {
	srv, err := model.FromRoute[models.Server](r, "server")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Bind[Toggle]()
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.SetServerMaintenance(r, models.CurrentUser(r), r.IP(), &srv, form.On); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "success", "saved")
	return web.Back()
}
