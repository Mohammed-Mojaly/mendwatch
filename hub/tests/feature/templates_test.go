package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/queuetest"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"

	"app/actions"
	"app/jobs"
)

func templateBody(subject, text string, titles map[string]string) map[string]any {
	return map[string]any{"titles": titles, "subject": subject, "text": text, "html": ""}
}

func TestAlertTemplatesCanBeEditedPreviewedAndReset(t *testing.T) {
	client, _ := signedIn(t)

	client.Get("/notification-templates").AssertOK().AssertInertia("Templates/Edit").
		AssertProp("templates.titles.opened", "Problem detected")

	client.PatchJSON("/notification-templates", templateBody("{{.Title", "", nil)).AssertInvalid("templates")

	custom := templateBody("{{.Title}} - {{.Server}}", "{{.Title}} على {{.Server}}", map[string]string{"opened": "تم رصد مشكلة"})
	client.PatchJSON("/notification-templates", custom).AssertValid()
	client.Get("/notification-templates").AssertProp("templates.subject", "{{.Title}} - {{.Server}}").
		AssertProp("templates.titles.opened", "تم رصد مشكلة").
		AssertProp("templates.titles.resolved", "Resolved")

	client.PostJSON("/notification-templates/previews", map[string]any{"event": "opened", "subject": "{{.Title}} / {{.Server}}"}).
		AssertJSONPath("preview.subject", "Problem detected / web-01")
	client.PostJSON("/notification-templates/previews", map[string]any{"event": "opened", "text": "{{.Missing}}"}).
		AssertJSONPathWhere("error", func(s string) bool { return strings.Contains(s, "Missing") })

	client.Delete("/notification-templates").AssertValid()
	client.Get("/notification-templates").AssertProp("templates.subject", "[{{upper .Severity}}] {{.Title}}: {{.Server}}{{if .Service}} / {{.Service}}{{end}}")
}

func TestAlertsUseTheStoredTemplates(t *testing.T) {
	client, user := signedIn(t)
	queued := queuetest.New(client)
	tg := &fakeTelegram{}
	tg.start(t, client)
	telegramChannel(t, client, "Ops chat", "-1001", "info")

	body := templateBody("", "{{.Title}}: {{.Server}}", map[string]string{"opened": "تم رصد مشكلة"})
	body["telegram"] = "{{.Icon}} <b>{{.Title}}</b>: {{.Server}}"
	client.PatchJSON("/notification-templates", body).AssertValid()

	serverID, _ := enrolledServer(t, client, &user, nginx())
	err := (actions.AgentBackend{}).Event(client.Context(), serverID, "evt-tpl", protocol.Event{Kind: protocol.EventRuleFired,
		RuleID: "default-down-nginx", RuleName: "Nginx down", ServiceID: "nginx", Severity: "warning", At: client.Now()})
	if err != nil {
		t.Fatal(err)
	}
	pushed := queued.Pushed[jobs.DeliverNotification]()
	if len(pushed) != 1 {
		t.Fatalf("pushed %d deliveries", len(pushed))
	}
	client.Attempt(pushed[0].Job).AssertSucceeded()
	if len(tg.texts) != 1 || !strings.HasPrefix(tg.texts[0], "🟠 <b>تم رصد مشكلة</b>: ") {
		t.Fatalf("telegram got %q", tg.texts)
	}
}
