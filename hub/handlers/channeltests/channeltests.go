package channeltests

import (
	"strconv"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/delivery"
	"app/models"
)

// Store sends a test message; a channel must pass one before it can receive alerts.
func Store(r *web.Request) *web.Response {
	ch, err := model.FromRoute[models.NotificationChannel](r, "channel")
	if err != nil {
		return web.Fail(err)
	}
	err = delivery.SendTest(r, &ch)
	_ = actions.Audit(r, models.CurrentUser(r), r.IP(), "channel.tested", "channel", strconv.FormatInt(ch.ID, 10), map[string]any{"ok": err == nil})
	if err != nil {
		inertia.Flash(r, "error", "test_failed")
		inertia.Flash(r, "detail", err.Error())
		return web.Back()
	}
	inertia.Flash(r, "success", "test_sent")
	return web.Back()
}
