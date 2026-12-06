package rescans

import (
	"errors"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

func Store(r *web.Request) *web.Response {
	srv, err := model.FromRoute[models.Server](r, "server")
	if err != nil {
		return web.Fail(err)
	}
	if _, err := actions.SendRescan(r, models.CurrentUser(r), r.IP(), srv.ID); err != nil {
		if errors.Is(err, actions.ErrAgentOffline) {
			inertia.Flash(r, "error", "agent_offline")
			return web.Back()
		}
		return web.Fail(err)
	}
	inertia.Flash(r, "success", "rescan_sent")
	return web.Back()
}
