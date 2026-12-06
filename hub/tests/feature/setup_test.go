package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/db"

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
	}).AssertRedirect("/")

	client.AssertDatabaseHas("users", db.Values{"email": "admin@example.com"})
	client.AssertDatabaseHas("rules", db.Values{"uid": "default-server-offline", "scope_type": "global"})
	client.AssertDatabaseHas("settings", db.Values{"key": "hub_url"})
	client.Get("/servers").AssertOK()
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
