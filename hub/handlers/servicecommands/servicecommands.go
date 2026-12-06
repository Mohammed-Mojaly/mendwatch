package servicecommands

import (
	"errors"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"

	"app/actions"
	"app/models"
)

type Command struct {
	Action string `json:"action"`
}

func (f *Command) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Action, rule.Required, rule.In(protocol.CommandRestart, protocol.CommandReload)))
}

func Store(r *web.Request) *web.Response {
	svc, err := model.FromRoute[models.Service](r, "service")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Command]()
	if err != nil {
		return web.Fail(err)
	}
	_, err = actions.SendServiceCommand(r, models.CurrentUser(r), r.IP(), &svc, form.Action)
	switch {
	case errors.Is(err, actions.ErrAgentOffline):
		inertia.Flash(r, "error", "agent_offline")
	case errors.Is(err, actions.ErrProtected):
		inertia.Flash(r, "error", "service_protected")
	case err != nil:
		return web.Fail(err)
	default:
		inertia.Flash(r, "success", "command_sent")
	}
	return web.Back()
}
