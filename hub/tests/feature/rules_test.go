package feature_test

import (
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/rules"

	"app/models"
)

func TestRulesAreValidatedBeforeSaving(t *testing.T) {
	client, _ := signedIn(t)

	client.PostJSON("/rules", map[string]any{
		"scope_type": "global",
		"definition": map[string]any{
			"name": "Bad", "enabled": true, "target": map[string]any{"type": "kind", "value": "nginx"},
			"when": map[string]any{"metric": "service.cpu_percent", "op": ">", "value": 90},
			"for":  "1m", "then": "restart", "max_attempts": 99, "severity": "warning",
		},
	}).AssertUnprocessable()
	client.AssertDatabaseMissing("rules", db.Values{"name": "Bad"})
}

func TestServiceScopedRulesTargetTheirService(t *testing.T) {
	client, user := signedIn(t)
	serverID, _ := enrolledServer(t, client, &user, nginx())
	svc, err := model.Query[models.Service]().Where("server_id", "=", serverID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	client.PostJSON("/rules", map[string]any{
		"scope_type": "service", "scope_id": itoa(svc.ID),
		"definition": map[string]any{
			"name": "Nginx CPU", "enabled": true, "target": map[string]any{"type": "kind", "value": "mysql"},
			"when": map[string]any{"metric": "service.cpu_percent", "op": ">", "value": 90},
			"for":  "5m", "then": "notify", "severity": "warning",
		},
	}).AssertRedirect("/rules")

	rule, err := model.Query[models.Rule]().Where("name", "=", "Nginx CPU").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got := rule.Definition.V.Target; got != (rules.Target{Type: rules.TargetService, Value: "nginx"}) {
		t.Fatalf("target = %+v", got)
	}
	if rule.Definition.V.ID != rule.UID {
		t.Fatalf("definition id %q != uid %q", rule.Definition.V.ID, rule.UID)
	}
}

func TestRuleFormReturnsToThePageItWasOpenedFrom(t *testing.T) {
	client, _ := signedIn(t)
	def := func(name string) map[string]any {
		return map[string]any{
			"name": name, "enabled": true, "target": map[string]any{"type": "server"},
			"when": map[string]any{"metric": "server.cpu_percent", "op": ">", "value": 95},
			"for":  "5m", "then": "notify", "severity": "warning",
		}
	}
	client.Get("/rules/create?scope_type=global&return_to=/servers/1?tab=rules").AssertOK().
		AssertProp("prefill.return_to", "/servers/1?tab=rules")
	client.PostJSON("/rules", map[string]any{"scope_type": "global", "definition": def("Back home"),
		"return_to": "/servers/1?tab=rules"}).AssertRedirect("/servers/1?tab=rules")
	for _, unsafe := range []string{"//evil.example", "https://evil.example", "/\\evil.example"} {
		client.PostJSON("/rules", map[string]any{"scope_type": "global", "definition": def("Unsafe " + unsafe),
			"return_to": unsafe}).AssertRedirect("/rules")
	}
}
