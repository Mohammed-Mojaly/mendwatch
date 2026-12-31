package actions

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/queue"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/rules"

	"app/delivery"
	"app/internal/alerting"
	"app/internal/notify"
	"app/jobs"
	"app/models"
)

type incidentContext struct {
	models.Incident
	ServerName        string
	ExclusiveChannels bool
	ServiceName       *string
}

// QueueNotifications routes an incident event to its channels, creates one
// delivery per unique recipient and dispatches the deliveries.
func QueueNotifications(ctx context.Context, incidentID, incidentEventID int64, event string) error {
	inc, err := db.SelectOne[incidentContext](ctx, `select i.*, s.name as server_name, s.exclusive_channels, svc.name as service_name
		from incidents i join servers s on s.id = i.server_id left join services svc on svc.id = i.service_id where i.id = ?`, incidentID)
	if err != nil {
		return fmt.Errorf("load incident %d: %w", incidentID, err)
	}
	if allowed, err := ruleAllows(ctx, inc.Incident, event); err != nil || !allowed {
		return err
	}
	if inc.IgnoredAt != nil {
		return nil
	}
	groups, err := db.Select[int64](ctx, `select server_group_id from server_group_members where server_id = ?`, inc.ServerID)
	if err != nil {
		return err
	}
	bindingRows, err := db.Select[models.ChannelBinding](ctx, `select b.* from channel_bindings b
		join notification_channels c on c.id = b.notification_channel_id
		where c.enabled and c.verified_at is not null`)
	if err != nil {
		return err
	}
	bindings := make([]alerting.Binding, 0, len(bindingRows))
	for _, b := range bindingRows {
		bindings = append(bindings, alerting.Binding{ChannelID: b.NotificationChannelID, ScopeType: b.ScopeType, ScopeID: b.ScopeID,
			MinSeverity: b.MinSeverity, Events: b.Events.V})
	}

	target := alerting.Target{ServerID: inc.ServerID, GroupIDs: groups, RuleUID: inc.RuleUID, Exclusive: inc.ExclusiveChannels}
	channelIDs := alerting.Route(bindings, target, event, inc.Severity)
	if len(channelIDs) == 0 {
		return nil
	}

	channels, err := db.Select[models.NotificationChannel](ctx, `select * from notification_channels where id = any(?) order by id`, channelIDs)
	if err != nil {
		return err
	}
	byID := map[int64]*models.NotificationChannel{}
	var recipients []alerting.Recipient
	for i := range channels {
		ch := &channels[i]
		cfg, err := delivery.Decrypt(ctx, ch)
		if err != nil {
			logErr(ctx, "decrypt channel", err)
			continue
		}
		byID[ch.ID] = ch
		recipients = append(recipients, delivery.Recipients(ch, cfg)...)
	}

	settings, err := LoadSettings(ctx)
	if err != nil {
		return err
	}
	top, err := IncidentTop(ctx, inc.ID, inc.ServerID)
	if err != nil {
		return err
	}
	service := deref(inc.ServiceName, inc.ServiceKey)
	findings := ""
	if inc.Kind == KindSecurity {
		if service, findings, err = securityNotice(ctx, incidentEventID); err != nil {
			return err
		}
	}
	alert := notify.Alert{
		Event:       event,
		Severity:    inc.Severity,
		Server:      inc.ServerName,
		Service:     service,
		Rule:        inc.RuleName,
		What:        inc.Summary,
		Action:      healAction(inc.Incident),
		Top:         topLines(top),
		Findings:    findings,
		IncidentURL: IncidentURL(settings, inc.ID),
		At:          date.Now(ctx),
	}

	var ids []int64
	now := date.Now(ctx)
	msg := delivery.Render(ctx, alert)
	for _, r := range alerting.Dedupe(recipients) {
		ch := byID[r.ChannelID]
		html := delivery.RichBody(ch.Type, msg)
		key := strconv.FormatInt(incidentEventID, 10) + ":" + r.Key
		id, err := db.SelectOne[int64](ctx, `insert into notification_deliveries (notification_channel_id, incident_id, incident_event_id,
			event, recipient, dedupe_key, status, subject, body, html, created_at, updated_at)
			values (?, ?, ?, ?, ?, ?, 'pending', ?, ?, ?, ?, ?) on conflict (dedupe_key) do nothing returning id`,
			ch.ID, inc.ID, incidentEventID, event, r.Address, key, msg.Subject, msg.Text, html, now, now)
		if db.IsNotFound(err) {
			continue
		}
		if err != nil {
			return fmt.Errorf("create delivery: %w", err)
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil
	}

	names := make([]string, 0, len(byID))
	for _, ch := range byID {
		names = append(names, ch.Name)
	}
	if _, err := addTimeline(ctx, inc.ID, alerting.TimelineNotified,
		fmt.Sprintf("%s: %d recipient(s) via %s", event, len(ids), strings.Join(names, ", ")), map[string]any{"event": event}, now); err != nil {
		return err
	}
	return db.AfterCommit(ctx, func(ctx context.Context) error {
		for _, id := range ids {
			if _, err := queue.Dispatch(ctx, jobs.DeliverNotification{DeliveryID: id}); err != nil {
				return fmt.Errorf("dispatch delivery %d: %w", id, err)
			}
		}
		return nil
	})
}

func healAction(inc models.Incident) string {
	switch inc.HealState {
	case alerting.HealHealing:
		return fmt.Sprintf("repair attempt %d", inc.Attempts)
	case alerting.HealRecovered:
		if inc.Attempts > 0 {
			return fmt.Sprintf("repaired after %d attempt(s)", inc.Attempts)
		}
		return "recovered"
	case alerting.HealFailed:
		return fmt.Sprintf("gave up after %d attempt(s)", inc.Attempts)
	}
	return ""
}

func deref(s *string, fallback string) string {
	if s != nil && *s != "" {
		return *s
	}
	return fallback
}

// ruleAllows applies the notify setting of the rule that opened the incident.
func ruleAllows(ctx context.Context, inc models.Incident, event string) (bool, error) {
	if inc.RuleUID == "" {
		return true, nil
	}
	resolved, err := EffectiveRules(ctx, inc.ServerID)
	if err != nil {
		return false, err
	}
	mode := ""
	for _, r := range resolved {
		if r.ID == inc.RuleUID {
			mode = r.Notify
			break
		}
	}
	told := false
	if mode == rules.NotifyOnFailure && event == alerting.NotifyResolved {
		told, err = db.SelectOne[bool](ctx, `select exists (select 1 from notification_deliveries where incident_id = ?)`, inc.ID)
		if err != nil {
			return false, err
		}
	}
	return alerting.RuleAllows(mode, event, told), nil
}
