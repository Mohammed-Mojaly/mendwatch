package feature_test

import (
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/delivery"
	"app/models"
)

func smtpForm(name, password string) url.Values {
	return url.Values{
		"type": {"smtp"}, "name": {name}, "enabled": {"1"},
		"smtp[host]": {"smtp.example.com"}, "smtp[port]": {"587"}, "smtp[encryption]": {"starttls"},
		"smtp[username]": {"alerts"}, "smtp[password]": {password}, "smtp[from]": {"alerts@example.com"},
		"smtp[recipients][]": {"ops@example.com"},
	}
}

func TestChannelSecretsAreEncryptedAndKeptWhenLeftBlank(t *testing.T) {
	client, _ := signedIn(t)

	client.Post("/channels", smtpForm("Ops mail", "s3cret-pass")).AssertValid()
	ch, err := model.Query[models.NotificationChannel]().Where("name", "=", "Ops mail").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(ch.Config, "s3cret-pass") {
		t.Fatal("the stored config holds the password in clear text")
	}

	client.Patch("/channels/"+itoa(ch.ID), smtpForm("Ops mail", "")).AssertValid()
	ch, err = model.Find[models.NotificationChannel](client.Context(), ch.ID)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := delivery.Decrypt(client.Context(), &ch)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SMTP.Password != "s3cret-pass" {
		t.Fatalf("password = %q, want it kept", cfg.SMTP.Password)
	}
}

func TestUnverifiedChannelsCannotReceiveAlerts(t *testing.T) {
	client, _ := signedIn(t)
	client.Post("/channels", smtpForm("New mail", "pw")).AssertValid()
	ch, err := model.Query[models.NotificationChannel]().Where("name", "=", "New mail").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	client.Post("/channels/"+itoa(ch.ID)+"/bindings", url.Values{
		"scope_type": {"global"}, "min_severity": {"warning"}, "events[]": {"opened"},
	}).AssertInvalid("scope_type")
	client.AssertDatabaseMissing("channel_bindings", db.Values{"notification_channel_id": ch.ID})
}

func TestInvalidChannelSettingsAreRejected(t *testing.T) {
	client, _ := signedIn(t)
	form := smtpForm("Broken", "pw")
	form.Set("smtp[host]", "")

	client.Post("/channels", form).AssertInvalid("smtp")
	client.AssertDatabaseMissing("notification_channels", db.Values{"name": "Broken"})
}

// A channel that passed its first test receives every alert until the user
// narrows it: without a route it would stay silent, and a first-time user
// may not know routes exist.
func TestFirstSuccessfulTestRoutesEveryAlertToTheChannel(t *testing.T) {
	client, _ := signedIn(t)
	tg := &fakeTelegram{}
	tg.start(t, client)

	client.Post("/channels", url.Values{
		"type": {"telegram"}, "name": {"My phone"}, "enabled": {"1"},
		"telegram[bot_token]": {"123456789:AAEexampleexampleexampleexample123"}, "telegram[chat_id]": {"42"},
	}).AssertValid()
	ch, err := model.Query[models.NotificationChannel]().Where("name", "=", "My phone").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseMissing("channel_bindings", db.Values{"notification_channel_id": ch.ID})

	client.Post("/channels/"+itoa(ch.ID)+"/tests", url.Values{}).AssertValid()
	client.AssertDatabaseHas("channel_bindings", db.Values{"notification_channel_id": ch.ID, "scope_type": "global", "min_severity": "info"})

	// A second test adds nothing, and a route the user removed stays removed.
	client.Post("/channels/"+itoa(ch.ID)+"/tests", url.Values{}).AssertValid()
	n, err := db.SelectOne[int64](client.Context(), `select count(*) from channel_bindings where notification_channel_id = ?`, ch.ID)
	if err != nil || n != 1 {
		t.Fatalf("bindings = %d (%v), want 1", n, err)
	}
	if _, err := db.Exec(client.Context(), `delete from channel_bindings where notification_channel_id = ?`, ch.ID); err != nil {
		t.Fatal(err)
	}
	client.Post("/channels/"+itoa(ch.ID)+"/tests", url.Values{}).AssertValid()
	client.AssertDatabaseMissing("channel_bindings", db.Values{"notification_channel_id": ch.ID})
}
