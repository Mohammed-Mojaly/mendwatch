package feature_test

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/rules"

	"app/actions"
	"app/jobs"
	"app/models"
)

func TestHighMemoryAlertSaysWhichProcessesUsedIt(t *testing.T) {
	client, user := signedIn(t)
	queued := queuetest.New(client)
	tg := &fakeTelegram{}
	tg.start(t, client)
	telegramChannel(t, client, "Ops chat", "-1001", "info")
	serverID, _ := enrolledServer(t, client, &user, nginx())

	// The context arrives from the agent as decoded JSON.
	var ctx map[string]any
	if err := json.Unmarshal([]byte(`{"top":[
		{"name":"java","processes":1,"cpu_percent":4,"memory_bytes":1073741824},
		{"name":"nginx","service_id":"nginx","processes":9,"cpu_percent":12.5,"memory_bytes":3221225472}]}`), &ctx); err != nil {
		t.Fatal(err)
	}
	err := (actions.AgentBackend{}).Event(client.Context(), serverID, "evt-mem", protocol.Event{Kind: protocol.EventRuleFired,
		RuleID: "default-memory-high", RuleName: "Memory above 90%", Metric: rules.MetricServerMemory, Observed: "93.4",
		Severity: "warning", Action: rules.ActionNotify, At: client.Now(), Context: ctx})
	if err != nil {
		t.Fatal(err)
	}
	pushed := queued.Pushed[jobs.DeliverNotification]()
	if len(pushed) != 1 {
		t.Fatalf("pushed %d deliveries", len(pushed))
	}
	client.Attempt(pushed[0].Job).AssertSucceeded()
	if len(tg.texts) != 1 || !strings.Contains(tg.texts[0], "<b>Top processes</b>\n<code>Nginx: 3.0 GB, 12.5% CPU (9 processes)\njava: 1.0 GB, 4% CPU</code>") {
		t.Fatalf("telegram got %q", tg.texts)
	}

	inc, err := model.Query[models.Incident]().Where("server_id", "=", serverID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.Get("/incidents/"+strconv.FormatInt(inc.ID, 10)).AssertOK().
		AssertProp("processes.metric", rules.MetricServerMemory).
		AssertProp("processes.items.0.name", "Nginx").
		AssertProp("processes.items.1.name", "java")
}
