package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

func TestCommandsToOfflineAgentsAreNotSent(t *testing.T) {
	client, user := signedIn(t)
	serverID, _ := enrolledServer(t, client, &user, nginx())
	svc, err := model.Query[models.Service]().Where("server_id", "=", serverID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	client.Post("/services/"+itoa(svc.ID)+"/commands", url.Values{"action": {"restart"}}).AssertRedirect("/")
	client.AssertDatabaseMissing("agent_commands", db.Values{"server_id": serverID})
}

func TestProtectedServicesCannotBeRestarted(t *testing.T) {
	client, user := signedIn(t)
	serverID, _ := enrolledServer(t, client, &user, sshd())
	svc, err := model.Query[models.Service]().Where("server_id", "=", serverID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	client.Post("/services/"+itoa(svc.ID)+"/commands", url.Values{"action": {"restart"}})
	client.AssertDatabaseMissing("agent_commands", db.Values{"server_id": serverID})
}
