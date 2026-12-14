package templatepreviews

import (
	"slices"

	"go.laravel.com/web"

	"app/internal/notify"
)

type PreviewInput struct {
	Event    string            `json:"event"`
	Titles   map[string]string `json:"titles"`
	Subject  string            `json:"subject"`
	Text     string            `json:"text"`
	HTML     string            `json:"html"`
	Telegram string            `json:"telegram"`
}

// Store renders unsaved templates with a sample alert, for the editor's preview.
func Store(r *web.Request) *web.Response {
	form, err := r.Bind[PreviewInput]()
	if err != nil {
		return web.Fail(err)
	}
	if !slices.Contains(notify.TitleEvents, form.Event) {
		form.Event = notify.EventOpened
	}
	t := notify.Templates{Titles: form.Titles, Subject: form.Subject, Text: form.Text, HTML: form.HTML, Telegram: form.Telegram}
	if err := t.Validate(); err != nil {
		return web.JSON(map[string]any{"error": err.Error()})
	}
	out, err := t.WithDefaults().Render(notify.SampleAlert(form.Event))
	if err != nil {
		return web.JSON(map[string]any{"error": err.Error()})
	}
	return web.JSON(map[string]any{"preview": out})
}
