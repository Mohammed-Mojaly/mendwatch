package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/rules"
)

// A new hub starts with the default rule set, so servers enrolled before the
// first admin edits rules are still watched. Deleted rules are not brought back.
func seedDefaultRules(ctx context.Context) error {
	for _, r := range rules.Defaults() {
		_, err := db.Exec(ctx, `insert into rules (uid, scope_type, scope_id, name, enabled, definition, is_default, created_at, updated_at)
			values (?, 'global', '', ?, ?, ?, true, now(), now()) on conflict do nothing`, r.ID, r.Name, r.Enabled, db.NewJSON(r))
		if err != nil {
			return fmt.Errorf("seed rule %s: %w", r.ID, err)
		}
	}
	return nil
}
