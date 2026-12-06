package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/laraveltest"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

// signedIn returns a client acting as a fresh admin, with the default rules seeded.
func signedIn(t *testing.T) (*laraveltest.Client, models.User) {
	t.Helper()
	client := tests.New(t)
	user := client.Create(factories.User)
	if err := actions.SeedDefaultRules(client.Context()); err != nil {
		t.Fatal(err)
	}
	return client.ActingAs(&user), user
}

// enrolledServer enrolls a server through the agent backend and connects it with the given services.
func enrolledServer(t *testing.T, client *laraveltest.Client, user *models.User, services ...protocol.Service) (int64, protocol.EnrollResponse) {
	t.Helper()
	ctx := client.Context()
	token, _, err := actions.CreateEnrollmentToken(ctx, user, "web-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	backend := actions.AgentBackend{}
	resp, err := backend.Enroll(ctx, protocol.EnrollRequest{Token: token, Hostname: "web-1.example", MachineID: "m1",
		OS: protocol.OSInfo{ID: "ubuntu", Version: "22.04", SystemdVersion: 249}, AgentVersion: "0.1.0"}, "203.0.113.5")
	if err != nil {
		t.Fatal(err)
	}
	hello := protocol.Hello{AgentVersion: "0.1.0", Hostname: "web-1.example", Services: services, BootTime: client.Now().Add(-time.Hour)}
	if err := backend.Connected(ctx, resp.ServerID, protocol.Version, hello); err != nil {
		t.Fatal(err)
	}
	return resp.ServerID, resp
}

func nginx() protocol.Service {
	return protocol.Service{ID: "nginx", Name: "Nginx", Kind: "nginx", Detector: "aapanel", Unit: "nginx.service", CanReload: true}
}

func sshd() protocol.Service {
	return protocol.Service{ID: "sshd", Name: "SSH", Kind: "sshd", Detector: "generic", Unit: "ssh.service", Protected: true}
}
