package feature_test

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"

	"app/actions"
	"app/database/factories"
	"app/tests"
)

func TestEveryPageSendsVisitorsToSetupUntilAnAdminExists(t *testing.T) {
	client := tests.New(t)

	client.Get("/").AssertRedirect("/setup")
	client.Get("/login").AssertRedirect("/setup")
}

func TestSetupCreatesTheFirstAdminAndDefaultRules(t *testing.T) {
	client := tests.New(t)

	client.Post("/setup", url.Values{
		"name":                  {"Admin"},
		"email":                 {"Admin@Example.com"},
		"password":              {"correct-horse-battery-staple"},
		"password_confirmation": {"correct-horse-battery-staple"},
		"hub_url":               {"https://hub.example.com/"},
		"setup_code":            {actions.SetupCode(context.Background())},
	}).AssertRedirect("/")

	client.AssertDatabaseHas("users", db.Values{"email": "admin@example.com"})
	client.AssertDatabaseHas("rules", db.Values{"uid": "default-server-offline", "scope_type": "global"})
	client.AssertDatabaseHas("settings", db.Values{"key": "hub_url"})
	client.Get("/servers").AssertOK()
}

// Until the first admin exists the form is open to anyone who can reach the
// hub, so it also asks for a one-time code the hub writes only to its own log.
func TestSetupNeedsTheCodeFromTheHubLog(t *testing.T) {
	client := tests.New(t)
	form := func(code string) url.Values {
		return url.Values{
			"name": {"Early bird"}, "email": {"bird@example.com"}, "password": {"correct-horse-battery-staple"},
			"password_confirmation": {"correct-horse-battery-staple"}, "hub_url": {"https://hub.example.com"},
			"setup_code": {code},
		}
	}

	client.Post("/setup", form("")).AssertInvalid("setup_code")
	client.Post("/setup", form("AAAA-BBBB-CCCC")).AssertInvalid("setup_code")
	client.AssertDatabaseMissing("users", db.Values{"email": "bird@example.com"})

	// Case, spaces and dashes do not matter when the code is typed by hand.
	code := strings.ToLower(strings.ReplaceAll(actions.SetupCode(context.Background()), "-", " "))
	client.Post("/setup", form(code)).AssertRedirect("/")
	client.AssertDatabaseHas("users", db.Values{"email": "bird@example.com"})
}

func TestSetupCannotRunTwice(t *testing.T) {
	client := tests.New(t)
	client.Create(factories.User)

	client.Post("/setup", url.Values{
		"name": {"Intruder"}, "email": {"x@example.com"}, "password": {"correct-horse-battery-staple"},
		"password_confirmation": {"correct-horse-battery-staple"}, "hub_url": {"https://evil.example"},
	}).AssertForbidden()
	client.AssertDatabaseMissing("users", db.Values{"email": "x@example.com"})
}

func TestGuestsAreSentToLogin(t *testing.T) {
	client := tests.New(t)
	client.Create(factories.User)

	client.Get("/servers").AssertRedirect("/login")
	client.Get("/settings").AssertRedirect("/login")
}
