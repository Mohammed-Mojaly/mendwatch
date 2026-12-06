package actions

import (
	"context"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/rules"

	"app/internal/alerting"
	"app/models"
)

type pendingNotice struct {
	incidentID, eventID int64
	event               string
}

// ApplyEvent opens, updates or resolves the incident an agent event belongs to,
// then queues its notifications once the change is committed.
func ApplyEvent(ctx context.Context, serverID int64, ev protocol.Event) error {
	var notice *pendingNotice
	err := db.Transaction(ctx, func(ctx context.Context) error {
		inc, err := db.SelectOne[models.Incident](ctx, `select * from incidents where server_id = ? and service_key = ? and rule_uid = ?
			and status = 'open' for update`, serverID, ev.ServiceID, ev.RuleID)
		var open *alerting.Open
		if err == nil {
			open = &alerting.Open{Severity: inc.Severity, HealState: inc.HealState, Attempts: int(inc.Attempts)}
		} else if !db.IsNotFound(err) {
			return err
		}

		d := alerting.Apply(open, ev)
		if d.Ignore {
			return nil
		}
		now := date.Now(ctx)

		if d.Create {
			serviceID, err := serviceIDFor(ctx, serverID, ev.ServiceID)
			if err != nil {
				return err
			}
			inc, err = db.SelectOne[models.Incident](ctx, `insert into incidents (server_id, service_id, service_key, rule_uid, rule_name, kind,
				severity, status, heal_state, attempts, title, summary, opened_at, last_event_at, created_at, updated_at)
				values (?, ?, ?, ?, ?, 'rule', ?, 'open', ?, ?, ?, ?, ?, ?, ?, ?) returning *`,
				serverID, serviceID, ev.ServiceID, ev.RuleID, ev.RuleName, d.Severity, d.HealState, d.Attempts,
				alerting.Title(ev), d.Message, ev.At, ev.At, now, now)
			if err != nil {
				return fmt.Errorf("open incident: %w", err)
			}
		} else {
			status := "open"
			if d.Resolve {
				status = "resolved"
			}
			_, err := db.Exec(ctx, `update incidents set severity = ?, heal_state = ?, attempts = ?, status = ?, last_event_at = ?,
				resolved_at = case when ? = 'resolved' then ?::timestamptz else resolved_at end, summary = ?, updated_at = ? where id = ?`,
				d.Severity, d.HealState, d.Attempts, status, ev.At, status, ev.At, d.Message, now, inc.ID)
			if err != nil {
				return fmt.Errorf("update incident: %w", err)
			}
		}

		eventID, err := addTimeline(ctx, inc.ID, d.Timeline, d.Message, eventData(ev), ev.At)
		if err != nil {
			return err
		}
		if d.Notify != "" {
			notice = &pendingNotice{incidentID: inc.ID, eventID: eventID, event: d.Notify}
		}
		return nil
	})
	if err != nil || notice == nil {
		return err
	}
	return QueueNotifications(ctx, notice.incidentID, notice.eventID, notice.event)
}

// OpenOffline opens an offline incident for a server, if an enabled server.offline rule applies.
func OpenOffline(ctx context.Context, serverID int64) error {
	resolved, err := EffectiveRules(ctx, serverID)
	if err != nil {
		return err
	}
	var rule *rules.Rule
	for i := range resolved {
		if resolved[i].When.Metric == rules.MetricServerOffline {
			rule = &resolved[i]
			break
		}
	}
	if rule == nil {
		return nil
	}

	now := date.Now(ctx)
	inc, err := db.SelectOne[models.Incident](ctx, `insert into incidents (server_id, service_key, rule_uid, rule_name, kind, severity, status,
		heal_state, title, summary, opened_at, last_event_at, created_at, updated_at)
		values (?, '', ?, ?, 'offline', ?, 'open', 'firing', ?, 'no contact from the agent', ?, ?, ?, ?)
		on conflict (server_id, service_key, rule_uid) where status = 'open' do nothing returning *`,
		serverID, rule.ID, rule.Name, rule.Severity, rule.Name, now, now, now, now)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("open offline incident: %w", err)
	}
	eventID, err := addTimeline(ctx, inc.ID, alerting.TimelineFired, "no contact from the agent", map[string]any{}, now)
	if err != nil {
		return err
	}
	return QueueNotifications(ctx, inc.ID, eventID, alerting.NotifyOpened)
}

// ResolveOffline closes a server's open offline incident.
func ResolveOffline(ctx context.Context, serverID int64) error {
	now := date.Now(ctx)
	inc, err := db.SelectOne[models.Incident](ctx, `update incidents set status = 'resolved', resolved_at = ?, heal_state = 'recovered',
		last_event_at = ?, updated_at = ? where server_id = ? and kind = 'offline' and status = 'open' returning *`, now, now, now, serverID)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	eventID, err := addTimeline(ctx, inc.ID, alerting.TimelineResolved, "the agent is back online", map[string]any{}, now)
	if err != nil {
		return err
	}
	return QueueNotifications(ctx, inc.ID, eventID, alerting.NotifyResolved)
}

func addTimeline(ctx context.Context, incidentID int64, kind, message string, data map[string]any, at any) (int64, error) {
	id, err := db.SelectOne[int64](ctx, `insert into incident_events (incident_id, kind, message, data, at, created_at)
		values (?, ?, ?, ?, ?, ?) returning id`, incidentID, kind, message, db.NewJSON(data), at, date.Now(ctx))
	if err != nil {
		return 0, fmt.Errorf("add timeline: %w", err)
	}
	return id, nil
}

func serviceIDFor(ctx context.Context, serverID int64, key string) (*int64, error) {
	if key == "" {
		return nil, nil
	}
	id, err := db.SelectOne[int64](ctx, `select id from services where server_id = ? and service_key = ?`, serverID, key)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &id, nil
}

func eventData(ev protocol.Event) map[string]any {
	d := map[string]any{"kind": ev.Kind}
	add := func(k, v string) {
		if v != "" {
			d[k] = v
		}
	}
	add("metric", ev.Metric)
	add("observed", ev.Observed)
	add("action", ev.Action)
	add("reason", ev.Reason)
	add("message", ev.Message)
	if ev.Attempt > 0 {
		d["attempt"] = ev.Attempt
	}
	if len(ev.Context) > 0 {
		d["context"] = ev.Context
	}
	return d
}
