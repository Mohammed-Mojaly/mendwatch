package notify_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"app/internal/notify"
	"app/internal/notify/smtp"
)

// TestLiveSMTP sends one real alert per language through a real SMTP account.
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
	alert := notify.Alert{
		Event:    notify.EventHealSucceeded,
		Severity: "warning",
		Server:   "live-test",
		Service:  "nginx",
		Rule:     "nginx is down",
		What:     "nginx is down",
		Action:   "restart attempt 1 of 3",
		At:       time.Now(),
	}
	for _, lang := range []string{"en", "ar"} {
		subject, body := notify.Render(alert, lang)
		for _, to := range cfg.Recipients {
			err := sender.Send(context.Background(), notify.Message{Recipient: to, Subject: "[live test] " + subject, Text: body})
			if err != nil {
				t.Fatalf("%s to %s: %v", lang, to, err)
			}
			t.Logf("sent %s alert to %s", lang, to)
		}
	}
}
