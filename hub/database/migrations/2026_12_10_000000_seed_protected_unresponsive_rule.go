package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/rules"
)

// Hubs installed before the "protected service unresponsive" default rule get it too.
func seedProtectedUnresponsiveRule(ctx context.Context) error {
	r := rules.ProtectedUnresponsive()
	_, err := db.Exec(ctx, `insert into rules (uid, scope_type, scope_id, name, enabled, definition, is_default, created_at, updated_at)
		values (?, 'global', '', ?, ?, ?, true, now(), now()) on conflict do nothing`, r.ID, r.Name, r.Enabled, db.NewJSON(r))
	if err != nil {
		return fmt.Errorf("seed rule %s: %w", r.ID, err)
	}
	return nil
}
