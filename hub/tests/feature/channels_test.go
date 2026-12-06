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
		"type": {"smtp"}, "name": {name}, "language": {"en"}, "enabled": {"1"},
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
