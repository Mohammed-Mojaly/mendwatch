package migrations

import (
	"context"

	"go.laravel.com/db"
)

// Alerts are written from editable templates, so a channel no longer picks a
// language, and each delivery keeps the HTML version it was rendered with.
func notificationTemplates(ctx context.Context) error {
	_, err := db.Unprepared(ctx, `
alter table notification_channels drop column language;
alter table notification_deliveries add column html text not null default '';
`)
	return err
}
