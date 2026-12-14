package delivery

import (
	"context"
	"encoding/json"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/internal/notify"
)

const templatesKey = "notification_templates"

// Templates returns the stored notification templates over the defaults.
func Templates(ctx context.Context) (notify.Templates, error) {
	raw, err := db.SelectOne[string](ctx, "select value::text from settings where key = ?", templatesKey)
	if db.IsNotFound(err) {
		return notify.DefaultTemplates(), nil
	}
	if err != nil {
		return notify.DefaultTemplates(), fmt.Errorf("load templates: %w", err)
	}
	var t notify.Templates
	if err := json.Unmarshal([]byte(raw), &t); err != nil {
		return notify.DefaultTemplates(), fmt.Errorf("decode templates: %w", err)
	}
	return t.WithDefaults(), nil
}

// SaveTemplates stores templates; fields equal to the defaults are stored empty
// so later improvements to the defaults still reach them.
func SaveTemplates(ctx context.Context, t notify.Templates) error {
	d := notify.DefaultTemplates()
	stored := notify.Templates{Titles: map[string]string{}}
	for _, ev := range notify.TitleEvents {
		if v := t.Titles[ev]; v != "" && v != d.Titles[ev] {
			stored.Titles[ev] = v
		}
	}
	if t.Subject != d.Subject {
		stored.Subject = t.Subject
	}
	if t.Text != d.Text {
		stored.Text = t.Text
	}
	if t.HTML != d.HTML {
		stored.HTML = t.HTML
	}
	if t.Telegram != d.Telegram {
		stored.Telegram = t.Telegram
	}
	_, err := db.Exec(ctx, `insert into settings (key, value, updated_at) values (?, ?::jsonb, ?)
		on conflict (key) do update set value = excluded.value, updated_at = excluded.updated_at`,
		templatesKey, db.NewJSON(stored), date.Now(ctx))
	return err
}

// ResetTemplates goes back to the built-in templates.
func ResetTemplates(ctx context.Context) error {
	_, err := db.Exec(ctx, "delete from settings where key = ?", templatesKey)
	return err
}

// render renders an alert with the stored templates, falling back to the
// defaults when they cannot be loaded or fail.
func render(ctx context.Context, a notify.Alert) notify.Rendered {
	t, _ := Templates(ctx)
	return t.MustRender(a)
}

// Render is render for callers outside the package.
func Render(ctx context.Context, a notify.Alert) notify.Rendered { return render(ctx, a) }
