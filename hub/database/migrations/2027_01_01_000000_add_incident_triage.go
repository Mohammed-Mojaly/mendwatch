package migrations

import (
	"context"

	"go.laravel.com/db"
)

// addIncidentTriage lets people silence an open incident or close it themselves.
func addIncidentTriage(ctx context.Context) error {
	_, err := db.Unprepared(ctx, `
alter table incidents add column ignored_at timestamptz;
alter table incidents add column closed_by_user boolean not null default false;
`)
	return err
}
