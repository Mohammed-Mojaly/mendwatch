package feature_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"

	"app/actions"
	"app/delivery"
	"app/internal/notify/telegram"
	"app/jobs"
	"app/models"
	"app/services"
)

// fakeTelegram records the chats it was asked to message.
type fakeTelegram struct {
	mu    sync.Mutex
	chats []string
	texts []string
}

func (f *fakeTelegram) start(t *testing.T, client *laraveltest.Client) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ChatID string `json:"chat_id"`
			Text   string `json:"text"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		f.chats = append(f.chats, body.ChatID)
		f.texts = append(f.texts, body.Text)
		f.mu.Unlock()
		w.Write([]byte(`{"ok":true,"result":{}}`))
	}))
	t.Cleanup(srv.Close)
	services.From(client.Context()).Telegram.API = srv.URL
}

func telegramChannel(t *testing.T, client *laraveltest.Client, name, chat, minSeverity string) models.NotificationChannel {
	t.Helper()
	ctx := client.Context()
	enc, err := delivery.Encrypt(ctx, delivery.Config{Telegram: &telegram.Config{BotToken: "123456789:AAEexampleexampleexampleexample123", ChatID: chat}})
	if err != nil {
		t.Fatal(err)
	}
	now := date.Now(ctx)
	ch := models.NotificationChannel{Type: delivery.TypeTelegram, Name: name, Config: enc, Enabled: true,
		Healthy: true, RatePerMinute: 20, VerifiedAt: &now}
	if err := model.Create(ctx, &ch); err != nil {
		t.Fatal(err)
	}
	b := models.ChannelBinding{NotificationChannelID: ch.ID, ScopeType: "global", MinSeverity: minSeverity,
		Events: db.NewJSON([]string{"opened", "heal_succeeded", "heal_failed", "resolved"})}
	if err := model.Create(ctx, &b); err != nil {
		t.Fatal(err)
	}
	return ch
}

func TestIncidentsReachEachRecipientOnceAndRespectSeverity(t *testing.T) {
	client, user := signedIn(t)
	queued := queuetest.New(client)
	tg := &fakeTelegram{}
	tg.start(t, client)

	telegramChannel(t, client, "Ops chat", "-1001", "warning")
	telegramChannel(t, client, "Ops chat again", "-1001", "info")
	telegramChannel(t, client, "Managers", "-1002", "critical")

	serverID, _ := enrolledServer(t, client, &user, nginx())
	err := (actions.AgentBackend{}).Event(client.Context(), serverID, "evt-n1", protocol.Event{Kind: protocol.EventRuleFired,
		RuleID: "default-down-nginx", RuleName: "Nginx down", ServiceID: "nginx", Severity: "warning", At: client.Now()})
	if err != nil {
		t.Fatal(err)
	}

	pushed := queued.Pushed[jobs.DeliverNotification]()
	if len(pushed) != 1 {
		t.Fatalf("pushed %d deliveries, want 1 (one chat, deduplicated; managers only get critical)", len(pushed))
	}
	client.Attempt(pushed[0].Job).AssertSucceeded()

	if len(tg.chats) != 1 || tg.chats[0] != "-1001" {
		t.Fatalf("messaged chats %v, want [-1001]", tg.chats)
	}
	client.AssertDatabaseHas("notification_deliveries", db.Values{"id": pushed[0].Job.DeliveryID, "status": "sent"})
	client.AssertDatabaseHas("incident_events", db.Values{"kind": "notified"})

	// The agent resends the same event after a reconnect: nothing new is sent.
	_ = (actions.AgentBackend{}).Event(client.Context(), serverID, "evt-n1", protocol.Event{Kind: protocol.EventRuleFired,
		RuleID: "default-down-nginx", ServiceID: "nginx", Severity: "warning", At: client.Now().Add(time.Second)})
	if got := len(queued.Pushed[jobs.DeliverNotification]()); got != 1 {
		t.Fatalf("a resent event queued %d deliveries in total, want 1", got)
	}
}

func TestFailingChannelsBecomeUnhealthy(t *testing.T) {
	client, user := signedIn(t)
	queued := queuetest.New(client)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"ok":false,"description":"Unauthorized"}`))
	}))
	t.Cleanup(srv.Close)
	services.From(client.Context()).Telegram.API = srv.URL
	ch := telegramChannel(t, client, "Broken bot", "-1003", "info")

	serverID, _ := enrolledServer(t, client, &user, nginx())
	for i, id := range []string{"evt-f1", "evt-f2", "evt-f3"} {
		_ = (actions.AgentBackend{}).Event(client.Context(), serverID, id, protocol.Event{Kind: protocol.EventRuleFired,
			RuleID: "rule-" + id, RuleName: "r", ServiceID: "nginx", Severity: "warning", At: client.Now().Add(time.Duration(i) * time.Second)})
	}
	for _, job := range queued.Pushed[jobs.DeliverNotification]() {
		client.Attempt(job.Job, queuetest.Number(jobs.DeliverNotification{}.JobOptions().Tries)).AssertFailed()
	}
	client.AssertDatabaseHas("notification_channels", db.Values{"id": ch.ID, "healthy": false})
}

func TestRulesCanNotifyOnlyWhenTheRepairFails(t *testing.T) {
	client, user := signedIn(t)
	queued := queuetest.New(client)
	telegramChannel(t, client, "Ops chat", "-1001", "info")
	if _, err := db.Exec(client.Context(), `update rules set definition = jsonb_set(definition::jsonb, '{notify}', '"on_failure"')
		where uid = 'default-down-nginx'`); err != nil {
		t.Fatal(err)
	}

	serverID, _ := enrolledServer(t, client, &user, nginx())
	send := func(id string, ev protocol.Event) int {
		ev.RuleID, ev.RuleName, ev.ServiceID, ev.At = "default-down-nginx", "Nginx down", "nginx", client.Now()
		if err := (actions.AgentBackend{}).Event(client.Context(), serverID, id, ev); err != nil {
			t.Fatal(err)
		}
		return len(queued.Pushed[jobs.DeliverNotification]())
	}

	if n := send("e1", protocol.Event{Kind: protocol.EventRuleFired, Severity: "warning"}); n != 0 {
		t.Fatalf("problem detected sent %d messages, want none", n)
	}
	if n := send("e2", protocol.Event{Kind: protocol.EventHealFailed, Severity: "critical", Attempt: 3}); n != 1 {
		t.Fatalf("repair failed sent %d messages, want 1", n)
	}
	if n := send("e3", protocol.Event{Kind: protocol.EventRuleRecovered, Severity: "critical"}); n != 2 {
		t.Fatalf("resolved after a failure sent %d messages in total, want 2", n)
	}
}
