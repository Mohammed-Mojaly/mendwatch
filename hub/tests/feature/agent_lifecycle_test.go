package feature_test

import (
	"errors"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"

	"app/actions"
	"app/internal/gateway"
	"app/models"
)

func TestEnrollmentTokensWorkOnce(t *testing.T) {
	client, user := signedIn(t)
	ctx := client.Context()
	token, _, err := actions.CreateEnrollmentToken(ctx, &user, "db-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	req := protocol.EnrollRequest{Token: token, Hostname: "db-1"}
	if _, err := (actions.AgentBackend{}).Enroll(ctx, req, "203.0.113.9"); err != nil {
		t.Fatal(err)
	}
	if _, err := (actions.AgentBackend{}).Enroll(ctx, req, "203.0.113.9"); !errors.Is(err, gateway.ErrUnauthorized) {
		t.Fatalf("second enrollment: got %v, want ErrUnauthorized", err)
	}
}

func TestExpiredEnrollmentTokensAreRefused(t *testing.T) {
	client, user := signedIn(t)
	token, _, err := actions.CreateEnrollmentToken(client.Context(), &user, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	client.Travel(2 * time.Hour)
	_, err = (actions.AgentBackend{}).Enroll(client.Context(), protocol.EnrollRequest{Token: token, Hostname: "late"}, "")
	if !errors.Is(err, gateway.ErrUnauthorized) {
		t.Fatalf("got %v, want ErrUnauthorized", err)
	}
}

func TestAgentsAuthenticateWithTheirSecretOnly(t *testing.T) {
	client, user := signedIn(t)
	serverID, creds := enrolledServer(t, client, &user)
	backend := actions.AgentBackend{}

	got, err := backend.Authenticate(client.Context(), creds.AgentID, creds.Secret)
	if err != nil || got != serverID {
		t.Fatalf("authenticate: got %d, %v", got, err)
	}
	if _, err := backend.Authenticate(client.Context(), creds.AgentID, "wrong"); !errors.Is(err, gateway.ErrUnauthorized) {
		t.Fatalf("wrong secret: got %v", err)
	}
	client.AssertDatabaseMissing("agent_credentials", db.Values{"secret_hash": creds.Secret})
}

func TestConnectingRecordsInventoryAndBuildsAPolicy(t *testing.T) {
	client, user := signedIn(t)
	serverID, _ := enrolledServer(t, client, &user, nginx(), sshd())

	client.AssertDatabaseHas("servers", db.Values{"id": serverID, "status": "online", "agent_version": "0.1.0"})
	client.AssertDatabaseHas("services", db.Values{"server_id": serverID, "service_key": "nginx", "can_reload": true, "present": true})
	client.AssertDatabaseHas("services", db.Values{"server_id": serverID, "service_key": "sshd", "protected": true})

	policy, err := actions.EffectivePolicy(client.Context(), serverID)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, r := range policy.Rules {
		ids[r.ID] = true
	}
	if !ids["default-down-nginx"] || !ids["default-disk-critical"] {
		t.Fatalf("policy rules = %v", ids)
	}
	if ids["default-server-offline"] {
		t.Fatal("the hub-side offline rule must not be sent to agents")
	}
}

func TestMetricsUpdateTheServerSnapshot(t *testing.T) {
	client, user := signedIn(t)
	serverID, _ := enrolledServer(t, client, &user, nginx())
	actions.MaintainMetrics(client.Context())

	now := client.Now()
	err := (actions.AgentBackend{}).Metrics(client.Context(), serverID, protocol.Metrics{Samples: []protocol.ServerSample{{
		TS: now, CPUPercent: 42.5, MemPercent: 61, Load1: 1.5,
		Disks:    []protocol.DiskSample{{Mount: "/", Percent: 71, TotalBytes: 100, UsedBytes: 71}},
		Services: []protocol.ServiceSample{{ID: "nginx", State: protocol.StateRunning, CPUPercent: 3, MemoryBytes: 1 << 20}},
	}}})
	if err != nil {
		t.Fatal(err)
	}

	srv, err := model.Find[models.Server](client.Context(), serverID)
	if err != nil {
		t.Fatal(err)
	}
	if srv.Latest == nil || srv.Latest.V.CPUPercent != 42.5 || srv.Latest.V.DiskPercent != 71 {
		t.Fatalf("latest = %+v", srv.Latest)
	}
	client.AssertDatabaseHas("services", db.Values{"server_id": serverID, "service_key": "nginx", "state": "running"})
	client.GetJSON("/servers/" + itoa(serverID) + "/metrics?range=1h").AssertOK()
}

func TestAMetricsSampleOlderThanAStateChangeKeepsTheNewState(t *testing.T) {
	client, user := signedIn(t)
	serverID, _ := enrolledServer(t, client, &user, nginx())
	actions.MaintainMetrics(client.Context())
	backend := actions.AgentBackend{}
	ctx := client.Context()
	now := client.Now()

	if err := backend.ServiceState(ctx, serverID, protocol.ServiceState{ServiceID: "nginx", To: protocol.StateRunning, At: now}); err != nil {
		t.Fatal(err)
	}
	err := backend.Metrics(ctx, serverID, protocol.Metrics{Samples: []protocol.ServerSample{{
		TS:       now.Add(-5 * time.Second),
		Services: []protocol.ServiceSample{{ID: "nginx", State: protocol.StateStopped, CPUPercent: 1}},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("services", db.Values{"server_id": serverID, "service_key": "nginx", "state": "running", "cpu_percent": 1})

	err = backend.Metrics(ctx, serverID, protocol.Metrics{Samples: []protocol.ServerSample{{
		TS:       now.Add(5 * time.Second),
		Services: []protocol.ServiceSample{{ID: "nginx", State: protocol.StateStopped}},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("services", db.Values{"server_id": serverID, "service_key": "nginx", "state": "stopped"})
}

func TestRuleEventsOpenAndResolveIncidentsOnce(t *testing.T) {
	client, user := signedIn(t)
	serverID, _ := enrolledServer(t, client, &user, nginx())
	backend := actions.AgentBackend{}
	ctx := client.Context()
	at := client.Now()

	fired := protocol.Event{Kind: protocol.EventRuleFired, RuleID: "default-down-nginx", RuleName: "Nginx down", ServiceID: "nginx",
		Metric: "service.status", Severity: "warning", Reason: "inactive", At: at}
	for range 2 {
		if err := backend.Event(ctx, serverID, "evt-1", fired); err != nil {
			t.Fatal(err)
		}
	}
	client.AssertDatabaseCount("incidents", 1)
	client.AssertDatabaseHas("incidents", db.Values{"server_id": serverID, "rule_uid": "default-down-nginx", "status": "open"})

	healed := protocol.Event{Kind: protocol.EventHealSucceeded, RuleID: "default-down-nginx", ServiceID: "nginx", Action: "restart",
		Attempt: 1, At: at.Add(20 * time.Second)}
	if err := backend.Event(ctx, serverID, "evt-2", healed); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("incidents", db.Values{"server_id": serverID, "rule_uid": "default-down-nginx", "status": "resolved"})
}

// A panel uninstalled while one of its services was failing left that
// incident open for good: no agent would ever report the service again.
func TestIncidentsOfServicesThatAreGoneAreResolved(t *testing.T) {
	client, user := signedIn(t)
	serverID, _ := enrolledServer(t, client, &user, nginx(), sshd())
	backend := actions.AgentBackend{}
	ctx := client.Context()

	fired := protocol.Event{Kind: protocol.EventRuleFired, RuleID: "default-down-nginx", RuleName: "Nginx down", ServiceID: "nginx",
		Metric: "service.status", Severity: "warning", Reason: "inactive", At: client.Now()}
	if err := backend.Event(ctx, serverID, "evt-1", fired); err != nil {
		t.Fatal(err)
	}
	if err := backend.Inventory(ctx, serverID, protocol.Inventory{Services: []protocol.Service{sshd()}}); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("services", db.Values{"server_id": serverID, "service_key": "nginx", "present": false})
	client.AssertDatabaseHas("incidents", db.Values{"server_id": serverID, "rule_uid": "default-down-nginx", "status": "resolved"})
	client.AssertDatabaseHas("incident_events", db.Values{"kind": "resolved", "message": "the service is no longer on the server"})
}

// An agent connects before its first scan and says hello with no service
// list: that must not mark the services gone or close their incidents.
func TestAHelloWithoutAServiceListKeepsTheInventory(t *testing.T) {
	client, user := signedIn(t)
	serverID, _ := enrolledServer(t, client, &user, nginx())
	backend := actions.AgentBackend{}
	ctx := client.Context()

	fired := protocol.Event{Kind: protocol.EventRuleFired, RuleID: "default-down-nginx", RuleName: "Nginx down", ServiceID: "nginx",
		Metric: "service.status", Severity: "warning", Reason: "inactive", At: client.Now()}
	if err := backend.Event(ctx, serverID, "evt-1", fired); err != nil {
		t.Fatal(err)
	}
	if err := backend.Connected(ctx, serverID, protocol.Version, protocol.Hello{AgentVersion: "0.1.0", Hostname: "web-1.example"}); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("services", db.Values{"server_id": serverID, "service_key": "nginx", "present": true})
	client.AssertDatabaseHas("incidents", db.Values{"server_id": serverID, "rule_uid": "default-down-nginx", "status": "open"})
}

func TestSilentServersGoOfflineAndRecover(t *testing.T) {
	client, user := signedIn(t)
	serverID, _ := enrolledServer(t, client, &user)
	client.Travel(10 * time.Minute)
	if err := actions.DetectOffline(client.Context()); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("servers", db.Values{"id": serverID, "status": "offline"})
	client.AssertDatabaseHas("incidents", db.Values{"server_id": serverID, "kind": "offline", "status": "open"})

	if err := (actions.AgentBackend{}).Seen(client.Context(), serverID); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("servers", db.Values{"id": serverID, "status": "online"})
	client.AssertDatabaseHas("incidents", db.Values{"server_id": serverID, "kind": "offline", "status": "resolved"})
}
