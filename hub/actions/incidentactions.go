package actions

import (
	"context"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/internal/alerting"
	"app/models"
)

// What people can do with open incidents.
const (
	IncidentIgnore   = "ignore"
	IncidentUnignore = "unignore"
	IncidentResolve  = "resolve"
)

// ActOnIncidents ignores incidents, watches them again or closes them as fixed,
// and returns the ones it changed. None of it sends a message.
//
// An ignored incident stays open but quiet until the problem ends. One closed
// as fixed opens again when the problem is reported again.
func ActOnIncidents(ctx context.Context, user *models.User, action string, ids []int64) ([]models.Incident, error) {
	securityMu.Lock() // a scan may be updating the same incidents
	defer securityMu.Unlock()

	by := "someone"
	if user != nil {
		by = user.Name
	}
	var set, where, kind, message string
	switch action {
	case IncidentIgnore:
		set, where = "ignored_at = (select now from n)", "ignored_at is null"
		kind, message = alerting.TimelineNote, "ignored by "+by+": no more messages about it"
	case IncidentUnignore:
		set, where = "ignored_at = null", "ignored_at is not null"
		kind, message = alerting.TimelineNote, "no longer ignored, by "+by
	case IncidentResolve:
		set = `status = 'resolved', resolved_at = (select now from n), last_event_at = (select now from n), closed_by_user = true, ignored_at = null,
			heal_state = case when heal_state in ('firing', 'healing') then '' else heal_state end`
		where, kind, message = "true", alerting.TimelineResolved, "marked as fixed by "+by
	default:
		return nil, fmt.Errorf("unknown incident action %q", action)
	}
	now := date.Now(ctx)
	var changed []models.Incident
	err := db.Transaction(ctx, func(ctx context.Context) error {
		var err error
		changed, err = db.Select[models.Incident](ctx, `with n as (select ?::timestamptz as now)
			update incidents set `+set+`, updated_at = (select now from n)
			where id = any(?) and status = 'open' and `+where+` returning *`, now, ids)
		if err != nil {
			return fmt.Errorf("%s incidents: %w", action, err)
		}
		for _, inc := range changed {
			if _, err := addTimeline(ctx, inc.ID, kind, message, map[string]any{}, now); err != nil {
				return err
			}
		}
		return nil
	})
	return changed, err
}
