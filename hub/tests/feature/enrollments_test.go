package feature_test

import (
	"net/url"
	"testing"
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
