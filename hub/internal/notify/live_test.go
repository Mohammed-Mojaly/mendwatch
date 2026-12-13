package notify_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"app/internal/notify"
	"app/internal/notify/smtp"
	"app/internal/notify/telegram"
)

// TestLiveSMTP sends real alerts (default templates) through a real SMTP account.
// It runs only when MENDWATCH_LIVE_SMTP holds an smtp.Config as JSON, e.g.
//
//	MENDWATCH_LIVE_SMTP='{"host":"smtp.example.com","port":587,"encryption":"starttls",
//	  "username":"u","password":"p","from":"u@example.com","recipients":["me@example.com"]}'
func TestLiveSMTP(t *testing.T) {
	raw := os.Getenv("MENDWATCH_LIVE_SMTP")
	if raw == "" {
		t.Skip("MENDWATCH_LIVE_SMTP not set")
	}
	var cfg smtp.Config
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatal(err)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}

	sender := smtp.New(cfg)
	for _, ev := range []string{notify.EventHealFailed, notify.EventResolved} {
		r := notify.DefaultTemplates().MustRender(notify.SampleAlert(ev))
		for _, to := range cfg.Recipients {
			msg := notify.Message{Recipient: to, Subject: "[live test] " + r.Subject, Text: r.Text, HTML: r.HTML}
			if err := sender.Send(context.Background(), msg); err != nil {
				t.Fatalf("%s to %s: %v", ev, to, err)
			}
			t.Logf("sent %s to %s", ev, to)
		}
	}
}

// TestLiveTelegram sends real alerts (default templates) through a real bot.
// It runs only when MENDWATCH_LIVE_TELEGRAM_TOKEN holds a bot token. The chat is
// MENDWATCH_LIVE_TELEGRAM_CHAT or, when that is empty, every chat that has
// messaged the bot (the dashboard's "detect chat" call).
func TestLiveTelegram(t *testing.T) {
	token := os.Getenv("MENDWATCH_LIVE_TELEGRAM_TOKEN")
	if token == "" {
		t.Skip("MENDWATCH_LIVE_TELEGRAM_TOKEN not set")
	}
	client := telegram.NewClient()
	ctx := context.Background()

	chats := []string{os.Getenv("MENDWATCH_LIVE_TELEGRAM_CHAT")}
	if chats[0] == "" {
		found, err := client.DetectChats(ctx, token)
		if err != nil {
			t.Fatal(err)
		}
		if len(found) == 0 {
			t.Fatal("no chat has messaged the bot yet: send it a message first")
		}
		chats = chats[:0]
		for _, c := range found {
			t.Logf("detected chat %s (%s)", c.ID, c.Type)
			chats = append(chats, c.ID)
		}
	}

	for _, chat := range chats {
		cfg := telegram.Config{BotToken: token, ChatID: chat}
		if err := cfg.Validate(); err != nil {
			t.Fatal(err)
		}
		sender := client.New(cfg)
		for _, ev := range []string{notify.EventTest, notify.EventOpened, notify.EventHealSucceeded, notify.EventResolved} {
			r := notify.DefaultTemplates().MustRender(notify.SampleAlert(ev))
			if err := sender.Send(ctx, notify.Message{Subject: r.Subject, Text: "[live test] " + r.Text}); err != nil {
				t.Fatalf("%s to %s: %v", ev, chat, err)
			}
			t.Logf("sent %s to %s", ev, chat)
		}
	}
}
