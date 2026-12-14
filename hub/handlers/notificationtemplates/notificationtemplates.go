package notificationtemplates

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/delivery"
	"app/internal/notify"
	"app/models"
	"app/support"
)

type TemplatesInput struct {
	Titles   map[string]string `json:"titles"`
	Subject  string            `json:"subject"`
	Text     string            `json:"text"`
	HTML     string            `json:"html"`
	Telegram string            `json:"telegram"`
}

func (f TemplatesInput) templates() notify.Templates {
	return notify.Templates{Titles: f.Titles, Subject: f.Subject, Text: f.Text, HTML: f.HTML, Telegram: f.Telegram}
}

func Edit(r *web.Request) *web.Response {
	current, err := delivery.Templates(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Templates/Edit", inertia.Props{
		"templates": current,
		"defaults":  notify.DefaultTemplates(),
		"events":    notify.TitleEvents,
		"variables": notify.Variables,
	})
}

func Update(r *web.Request) *web.Response {
	form, err := r.Bind[TemplatesInput]()
	if err != nil {
		return web.Fail(err)
	}
	t := form.templates()
	if err := t.Validate(); err != nil {
		return web.Fail(support.FieldError("templates", err.Error()))
	}
	if err := delivery.SaveTemplates(r, t); err != nil {
		return web.Fail(err)
	}
	_ = actions.Audit(r, models.CurrentUser(r), r.IP(), "templates.updated", "settings", "notification_templates", nil)
	inertia.Flash(r, "success", "saved")
	return web.Back()
}

// Destroy resets the templates to the built-in defaults.
func Destroy(r *web.Request) *web.Response {
	if err := delivery.ResetTemplates(r); err != nil {
		return web.Fail(err)
	}
	_ = actions.Audit(r, models.CurrentUser(r), r.IP(), "templates.reset", "settings", "notification_templates", nil)
	inertia.Flash(r, "success", "saved")
	return web.Back()
}
