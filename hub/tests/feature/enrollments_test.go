package feature_test

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"app/services"
)

func TestAddingAServerShowsAOneTimeInstallCommand(t *testing.T) {
	client, _ := signedIn(t)

	client.Post("/enrollments", url.Values{"name": {"web-9"}}).
		AssertRedirect("/enrollments/create").
		AssertInertia("Servers/Add").
		AssertProp("enrollment.name", "web-9")
	client.Get("/enrollments/create").AssertProp("enrollment", nil)
}

func TestEnrollmentCommandPrintsTheInstallCommand(t *testing.T) {
	client, _ := signedIn(t)

	client.Command("enrollment:create --name db-2").AssertSuccessful().AssertOutputContains("install.sh | sudo sh -s -- --hub")
}

func TestServersInstallTheAgentFromTheHub(t *testing.T) {
	client, _ := signedIn(t)
	dist := t.TempDir()
	if err := os.WriteFile(filepath.Join(dist, "install.sh"), []byte("#!/bin/sh\necho mendwatch installer\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dist, "mendwatch-agent-linux-amd64"), []byte("ELF"), 0o755); err != nil {
		t.Fatal(err)
	}
	services.From(client.Context()).AgentDist = dist

	guest := client.NewBrowser()
	guest.Get("/agent/install.sh").AssertOK().AssertSee("mendwatch installer")
	guest.Get("/agent/mendwatch-agent-linux-amd64").AssertOK().AssertHeaderContains("Content-Disposition", "attachment")
	guest.Get("/agent/SHA256SUMS").AssertNotFound()
	guest.Get("/agent/agent.yaml").AssertNotFound()

	client.Command("enrollment:create --name web-3").AssertSuccessful().
		AssertOutputContains("/agent/install.sh | sudo sh -s -- --hub").
		AssertOutputContains("--download ")
}
