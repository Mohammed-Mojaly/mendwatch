// Package delivery sends notification deliveries through their channels and
// keeps channel health. It never dispatches jobs, so jobs may call it freely.
package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/rate"

	"app/internal/alerting"
	"app/internal/notify"
	"app/internal/notify/smtp"
	"app/internal/notify/telegram"
	"app/models"
	"app/services"
)

// Channel types.
const (
	TypeSMTP     = "smtp"
	TypeTelegram = "telegram"
)

// Config is the decrypted channel configuration; exactly one field is set.
type Config struct {
	SMTP     *smtp.Config     `json:"smtp,omitempty"`
	Telegram *telegram.Config `json:"telegram,omitempty"`
}

// Validate checks the config for its channel type.
func (c Config) Validate(typ string) error {
	switch {
	case typ == TypeSMTP && c.SMTP != nil:
		return c.SMTP.Validate()
	case typ == TypeTelegram && c.Telegram != nil:
		return c.Telegram.Validate()
	}
	return errors.New("configuration does not match the channel type")
}

// Encrypt serialises and encrypts a config with the application key.
func Encrypt(ctx context.Context, cfg Config) (string, error) {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return "", err
	}
	return crypt.EncryptString(ctx, string(raw))
}

// Decrypt reads a channel's config.
func Decrypt(ctx context.Context, ch *models.NotificationChannel) (Config, error) {
	raw, err := crypt.DecryptString(ctx, ch.Config)
	if err != nil {
		return Config{}, fmt.Errorf("decrypt channel %d: %w", ch.ID, err)
	}
	var cfg Config
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return Config{}, fmt.Errorf("decode channel %d: %w", ch.ID, err)
	}
	return cfg, nil
}

// Recipients lists the addresses or chats a channel sends to.
func Recipients(ch *models.NotificationChannel, cfg Config) []alerting.Recipient {
	var out []alerting.Recipient
	switch {
	case ch.Type == TypeSMTP && cfg.SMTP != nil:
		for _, addr := range cfg.SMTP.Recipients {
			out = append(out, alerting.Recipient{ChannelID: ch.ID, Key: smtp.RecipientKey(addr), Address: addr})
		}
	case ch.Type == TypeTelegram && cfg.Telegram != nil:
		out = append(out, alerting.Recipient{ChannelID: ch.ID, Key: telegram.RecipientKey(cfg.Telegram.ChatID), Address: cfg.Telegram.ChatID})
	}
	return out
}

// Notifier builds the sender for a channel.
func Notifier(ctx context.Context, ch *models.NotificationChannel, cfg Config) (notify.Notifier, error) {
	switch {
	case ch.Type == TypeSMTP && cfg.SMTP != nil:
		return smtp.New(*cfg.SMTP), nil
	case ch.Type == TypeTelegram && cfg.Telegram != nil:
		return services.From(ctx).Telegram.New(*cfg.Telegram), nil
	}
	return nil, fmt.Errorf("channel %d has no usable configuration", ch.ID)
}

// RichBody is the rendered body a channel type formats itself: HTML mail, or Telegram's HTML subset.
func RichBody(channelType string, msg notify.Rendered) string {
	switch channelType {
	case TypeSMTP:
		return msg.HTML
	case TypeTelegram:
		return msg.Telegram
	}
	return ""
}

// SendTest sends a test message to every recipient of a channel and marks it verified on success.
func SendTest(ctx context.Context, ch *models.NotificationChannel) error {
	cfg, err := Decrypt(ctx, ch)
	if err != nil {
		return err
	}
	n, err := Notifier(ctx, ch, cfg)
	if err != nil {
		return err
	}
	msg := render(ctx, notify.Alert{Event: notify.EventTest, Severity: "info", Server: ch.Name, At: date.Now(ctx)})
	for _, r := range Recipients(ch, cfg) {
		if err := n.Send(ctx, notify.Message{Recipient: r.Address, Subject: msg.Subject, Text: msg.Text, HTML: RichBody(ch.Type, msg)}); err != nil {
			recordFailure(ctx, ch, err)
			return err
		}
	}
	now := date.Now(ctx)
	return model.Update(ctx, ch, db.Values{
		"verified_at": now, "healthy": true, "consecutive_failures": 0, "last_error": "", "last_success_at": now,
	})
}

// ErrRateLimited means the channel's per-minute budget is spent; the job releases itself.
var ErrRateLimited = errors.New("channel rate limit reached")

// Send delivers one queued delivery. A returned error makes the queue retry it.
func Send(ctx context.Context, deliveryID int64) error {
	d, err := model.Find[models.NotificationDelivery](ctx, deliveryID)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if d.Status == "sent" || d.Status == "skipped" {
		return nil
	}
	ch, err := model.Find[models.NotificationChannel](ctx, d.NotificationChannelID)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !ch.Enabled {
		return model.Update(ctx, &d, db.Values{"status": "skipped", "error": "channel disabled"})
	}

	limit := rate.PerMinute(int(max(ch.RatePerMinute, 1)))
	if _, err := rate.Attempt(ctx, "notify-channel:"+strconv.FormatInt(ch.ID, 10), limit); err != nil {
		if _, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return queue.Release(30 * time.Second)
		}
		return err
	}

	cfg, err := Decrypt(ctx, &ch)
	if err != nil {
		return model.Update(ctx, &d, db.Values{"status": "failed", "error": err.Error()})
	}
	n, err := Notifier(ctx, &ch, cfg)
	if err != nil {
		return model.Update(ctx, &d, db.Values{"status": "failed", "error": err.Error()})
	}

	sendErr := n.Send(ctx, notify.Message{Recipient: d.Recipient, Subject: d.Subject, Text: d.Body, HTML: d.HTML})
	now := date.Now(ctx)
	if sendErr == nil {
		if err := model.Update(ctx, &d, db.Values{"status": "sent", "attempts": d.Attempts + 1, "sent_at": now, "error": ""}); err != nil {
			return err
		}
		return model.Update(ctx, &ch, db.Values{"healthy": true, "consecutive_failures": 0, "last_error": "", "last_success_at": now})
	}

	attempt := queue.AttemptOf(ctx)
	final := attempt == nil || attempt.Number() >= Tries
	status := "pending"
	if final {
		status = "failed"
	}
	if err := model.Update(ctx, &d, db.Values{"status": status, "attempts": d.Attempts + 1, "error": sendErr.Error()}); err != nil {
		return err
	}
	recordFailure(ctx, &ch, sendErr)
	return sendErr
}

// Tries is how many times a delivery is attempted.
const Tries = 5

// Backoff is the wait between delivery attempts.
var Backoff = []time.Duration{10 * time.Second, 30 * time.Second, 2 * time.Minute, 10 * time.Minute}

func recordFailure(ctx context.Context, ch *models.NotificationChannel, sendErr error) {
	wasHealthy := ch.Healthy
	failures := ch.ConsecutiveFailures + 1
	healthy := alerting.ChannelHealth(int(failures))
	err := model.Update(ctx, ch, db.Values{
		"consecutive_failures": failures, "healthy": healthy, "last_error": truncate(sendErr.Error(), 500), "last_failure_at": date.Now(ctx),
	})
	if err != nil {
		slog.ErrorContext(ctx, "record channel failure", "channel", ch.ID, "err", err)
		return
	}
	if wasHealthy && !healthy {
		alertFallback(ctx, ch)
	}
}

// alertFallback tells the other healthy global channels that a channel is failing.
// It sends directly and best effort: a queued fallback could itself be stuck.
func alertFallback(ctx context.Context, failed *models.NotificationChannel) {
	others, err := db.Select[models.NotificationChannel](ctx, `select c.* from notification_channels c
		where c.enabled and c.healthy and c.verified_at is not null and c.id <> ?
		and exists (select 1 from channel_bindings b where b.notification_channel_id = c.id and b.scope_type = 'global')`, failed.ID)
	if err != nil {
		slog.ErrorContext(ctx, "load fallback channels", "err", err)
		return
	}
	for i := range others {
		ch := &others[i]
		cfg, err := Decrypt(ctx, ch)
		if err != nil {
			continue
		}
		n, err := Notifier(ctx, ch, cfg)
		if err != nil {
			continue
		}
		msg := render(ctx, notify.Alert{
			Event: notify.EventChannelDown, Severity: "critical", Server: failed.Name,
			What: failed.LastError, Reason: fmt.Sprintf("%d consecutive failures", alerting.UnhealthyAfter), At: date.Now(ctx),
		})
		for _, r := range Recipients(ch, cfg) {
			if err := n.Send(ctx, notify.Message{Recipient: r.Address, Subject: msg.Subject, Text: msg.Text, HTML: RichBody(ch.Type, msg)}); err != nil {
				slog.WarnContext(ctx, "fallback alert failed", "channel", ch.ID, "err", err)
			}
		}
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
