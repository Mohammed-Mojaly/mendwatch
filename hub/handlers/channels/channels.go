package channels

import (
	"context"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/delivery"
	"app/internal/notify/smtp"
	"app/internal/notify/telegram"
	"app/models"
	"app/support"
)

type ChannelInput struct {
	Type          string          `json:"type"`
	Name          string          `json:"name"`
	Language      string          `json:"language"`
	Enabled       bool            `json:"enabled"`
	RatePerMinute int64           `json:"rate_per_minute"`
	SMTP          smtp.Config     `json:"smtp"`
	Telegram      telegram.Config `json:"telegram"`
}

func (f *ChannelInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Type, rule.Required, rule.In(delivery.TypeSMTP, delivery.TypeTelegram)),
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.Language, rule.Required, rule.In("en", "ar")),
	)
}

// Summary is what the dashboard may see of a channel's configuration: never a password or token.
type Summary struct {
	Host       string   `json:"host,omitempty"`
	Port       int      `json:"port,omitempty"`
	Encryption string   `json:"encryption,omitempty"`
	Username   string   `json:"username,omitempty"`
	From       string   `json:"from,omitempty"`
	FromName   string   `json:"from_name,omitempty"`
	Recipients []string `json:"recipients,omitempty"`
	Insecure   bool     `json:"insecure_skip_verify,omitempty"`
	ChatID     string   `json:"chat_id,omitempty"`
	HasSecret  bool     `json:"has_secret"`
}

type channelView struct {
	models.NotificationChannel
	Summary Summary `json:"summary"`
}

func Index(r *web.Request) *web.Response {
	list, err := model.Query[models.NotificationChannel]().With("bindings").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	views := make([]channelView, 0, len(list))
	for i := range list {
		views = append(views, view(r, &list[i]))
	}
	scopes, err := bindingScopes(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Channels/Index", inertia.Props{"channels": views, "scopes": scopes})
}

func Create(r *web.Request) *web.Response {
	return inertia.Render("Channels/Form", inertia.Props{"channel": nil, "chats": r.Session().Get("telegram_chats")})
}

func Edit(r *web.Request) *web.Response {
	ch, err := model.FromRoute[models.NotificationChannel](r, "channel")
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Channels/Form", inertia.Props{"channel": view(r, &ch), "chats": r.Session().Get("telegram_chats")})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[ChannelInput]()
	if err != nil {
		return web.Fail(err)
	}
	cfg := configOf(form)
	if err := cfg.Validate(form.Type); err != nil {
		return web.Fail(support.FieldError(form.Type, err.Error()))
	}
	enc, err := delivery.Encrypt(r, cfg)
	if err != nil {
		return web.Fail(err)
	}
	ch := models.NotificationChannel{Type: form.Type, Name: form.Name, Config: enc, Language: form.Language, Enabled: form.Enabled,
		Healthy: true, RatePerMinute: rate(form.RatePerMinute)}
	if err := model.Create(r, &ch); err != nil {
		return web.Fail(err)
	}
	_ = actions.Audit(r, models.CurrentUser(r), r.IP(), "channel.created", "channel", strconv.FormatInt(ch.ID, 10), map[string]any{"name": ch.Name, "type": ch.Type})
	r.Session().Put("telegram_chats", nil)
	inertia.Flash(r, "success", "saved")
	return web.Redirect("/channels/" + strconv.FormatInt(ch.ID, 10) + "/edit")
}

func Update(r *web.Request) *web.Response {
	ch, err := model.FromRoute[models.NotificationChannel](r, "channel")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[ChannelInput]()
	if err != nil {
		return web.Fail(err)
	}
	if form.Type != ch.Type {
		return web.Fail(support.FieldError("type", "The channel type cannot be changed."))
	}
	old, err := delivery.Decrypt(r, &ch)
	if err != nil {
		return web.Fail(err)
	}
	cfg := configOf(form)
	keepSecrets(&cfg, old)
	if err := cfg.Validate(form.Type); err != nil {
		return web.Fail(support.FieldError(form.Type, err.Error()))
	}
	enc, err := delivery.Encrypt(r, cfg)
	if err != nil {
		return web.Fail(err)
	}
	values := db.Values{"name": form.Name, "language": form.Language, "enabled": form.Enabled, "config": enc,
		"rate_per_minute": rate(form.RatePerMinute), "updated_at": date.Now(r)}
	if changed(old, cfg) {
		values["verified_at"] = nil
	}
	err = db.Transaction(r, func(ctx context.Context) error {
		if err := model.Update(ctx, &ch, values); err != nil {
			return err
		}
		return actions.Audit(ctx, models.CurrentUser(r), r.IP(), "channel.updated", "channel", strconv.FormatInt(ch.ID, 10), map[string]any{"name": ch.Name})
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "success", "saved")
	return web.Back()
}

func Destroy(r *web.Request) *web.Response {
	ch, err := model.FromRoute[models.NotificationChannel](r, "channel")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &ch); err != nil {
		return web.Fail(err)
	}
	_ = actions.Audit(r, models.CurrentUser(r), r.IP(), "channel.deleted", "channel", strconv.FormatInt(ch.ID, 10), map[string]any{"name": ch.Name})
	inertia.Flash(r, "success", "deleted")
	return web.Redirect("/channels")
}

func configOf(form ChannelInput) delivery.Config {
	if form.Type == delivery.TypeSMTP {
		c := form.SMTP
		c.Host = strings.TrimSpace(c.Host)
		recipients := make([]string, 0, len(c.Recipients))
		for _, addr := range c.Recipients {
			if addr = strings.TrimSpace(addr); addr != "" {
				recipients = append(recipients, addr)
			}
		}
		c.Recipients = recipients
		return delivery.Config{SMTP: &c}
	}
	c := form.Telegram
	c.BotToken = strings.TrimSpace(c.BotToken)
	c.ChatID = strings.TrimSpace(c.ChatID)
	return delivery.Config{Telegram: &c}
}

// keepSecrets lets the form leave the password or token blank to keep the stored one.
func keepSecrets(cfg *delivery.Config, old delivery.Config) {
	if cfg.SMTP != nil && old.SMTP != nil && cfg.SMTP.Password == "" {
		cfg.SMTP.Password = old.SMTP.Password
	}
	if cfg.Telegram != nil && old.Telegram != nil && cfg.Telegram.BotToken == "" {
		cfg.Telegram.BotToken = old.Telegram.BotToken
	}
}

func changed(a, b delivery.Config) bool {
	switch {
	case a.SMTP != nil && b.SMTP != nil:
		x, y := *a.SMTP, *b.SMTP
		return x.Host != y.Host || x.Port != y.Port || x.Encryption != y.Encryption || x.Username != y.Username ||
			x.Password != y.Password || x.From != y.From || strings.Join(x.Recipients, ",") != strings.Join(y.Recipients, ",") ||
			x.InsecureSkipVerify != y.InsecureSkipVerify
	case a.Telegram != nil && b.Telegram != nil:
		return *a.Telegram != *b.Telegram
	}
	return true
}

func rate(n int64) int64 {
	if n <= 0 {
		return 20
	}
	return min(n, 600)
}

func view(ctx context.Context, ch *models.NotificationChannel) channelView {
	v := channelView{NotificationChannel: *ch}
	cfg, err := delivery.Decrypt(ctx, ch)
	if err != nil {
		return v
	}
	if c := cfg.SMTP; c != nil {
		v.Summary = Summary{Host: c.Host, Port: c.Port, Encryption: c.Encryption, Username: c.Username, From: c.From, FromName: c.FromName,
			Recipients: c.Recipients, Insecure: c.InsecureSkipVerify, HasSecret: c.Password != ""}
	}
	if c := cfg.Telegram; c != nil {
		v.Summary = Summary{ChatID: c.ChatID, HasSecret: c.BotToken != ""}
	}
	return v
}

type option struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

func bindingScopes(ctx context.Context) (map[string][]option, error) {
	groups, err := db.Select[option](ctx, `select id::text as id, name as label from server_groups order by name`)
	if err != nil {
		return nil, err
	}
	servers, err := db.Select[option](ctx, `select id::text as id, name as label from servers order by name`)
	if err != nil {
		return nil, err
	}
	rules, err := db.Select[option](ctx, `select uid as id, name as label from rules order by name`)
	if err != nil {
		return nil, err
	}
	return map[string][]option{"group": groups, "server": servers, "rule": rules}, nil
}
