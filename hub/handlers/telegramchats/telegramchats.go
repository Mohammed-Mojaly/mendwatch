package telegramchats

import (
	"strconv"
	"strings"

	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/delivery"
	"app/models"
	"app/services"
	"app/support"
)

type Lookup struct {
	BotToken  string `json:"bot_token"`
	ChannelID int64  `json:"channel_id"`
}

func (f *Lookup) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.BotToken, rule.Max(200)))
}

// Store lists the chats that recently messaged the bot, so the admin can pick one.
// With a blank token, the stored token of the given channel is used.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Lookup]()
	if err != nil {
		return web.Fail(err)
	}
	token := strings.TrimSpace(form.BotToken)
	if token == "" && form.ChannelID > 0 {
		ch, err := model.Find[models.NotificationChannel](r, form.ChannelID)
		if err == nil {
			if cfg, err := delivery.Decrypt(r, &ch); err == nil && cfg.Telegram != nil {
				token = cfg.Telegram.BotToken
			}
		}
	}
	if token == "" {
		return web.Fail(support.FieldError("telegram.bot_token", "Enter the bot token first."))
	}
	chats, err := services.From(r).Telegram.DetectChats(r, token)
	if err != nil {
		return web.Fail(support.FieldError("telegram.bot_token", err.Error()))
	}
	r.Session().Put("telegram_chats", chats)
	if form.ChannelID > 0 {
		return web.Redirect("/channels/" + strconv.FormatInt(form.ChannelID, 10) + "/edit")
	}
	return web.Back()
}
