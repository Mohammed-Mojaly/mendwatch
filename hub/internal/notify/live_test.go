package notify_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"app/internal/notify"
	"app/internal/notify/smtp"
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
