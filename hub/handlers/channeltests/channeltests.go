package channeltests

import (
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/delivery"
	"app/internal/alerting"
	"app/internal/notify"
	"app/models"
)

// Store sends a test message; a channel must pass one before it can receive alerts.
func Store(r *web.Request) *web.Response {
	ch, err := model.FromRoute[models.NotificationChannel](r, "channel")
	if err != nil {
		return web.Fail(err)
	}
	firstTest := ch.VerifiedAt == nil
	err = delivery.SendTest(r, &ch)
	_ = actions.Audit(r, models.CurrentUser(r), r.IP(), "channel.tested", "channel", strconv.FormatInt(ch.ID, 10), map[string]any{"ok": err == nil})
	if err != nil {
		inertia.Flash(r, "error", "test_failed")
		inertia.Flash(r, "detail", err.Error())
		return web.Back()
	}
	if firstTest {
		if err := routeEverything(r, &ch); err != nil {
			return web.Fail(err)
		}
	}
	inertia.Flash(r, "success", "test_sent")
	return web.Back()
}

// routeEverything gives a channel that just passed its first test a route for
// every alert of every server, unless it already has one. Without a route a
// channel stays silent, and a first-time user may not know routes exist; the
// route can be narrowed or removed on the channel's page.
func routeEverything(r *web.Request, ch *models.NotificationChannel) error {
	has, err := db.SelectOne[bool](r, `select exists (select 1 from channel_bindings where notification_channel_id = ?)`, ch.ID)
	if err != nil || has {
		return err
	}
	b := models.ChannelBinding{NotificationChannelID: ch.ID, ScopeType: alerting.BindGlobal, MinSeverity: "info",
		Events: db.NewJSON(notify.Events)}
	if err := model.Create(r, &b); err != nil {
		return err
	}
	_ = actions.Audit(r, models.CurrentUser(r), r.IP(), "binding.created", "channel", strconv.FormatInt(ch.ID, 10),
		map[string]any{"scope": alerting.BindGlobal + ":", "min_severity": "info", "events": notify.Events, "automatic": true})
	return nil
}
