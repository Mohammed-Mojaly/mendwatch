package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/db"

	"app/database/factories"
	"app/tests"
)

func TestSignInSignOutAndFailedSignInsAreAudited(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.Post("/login", url.Values{"email": {user.Email}, "password": {"wrong-password"}}).AssertInvalid("email")
	client.AssertDatabaseHas("audit_log", db.Values{"action": "user.login_failed", "user_id": nil})

	client.Post("/login", url.Values{"email": {user.Email}, "password": {"password"}}).AssertRedirect("/")
	client.AssertDatabaseHas("audit_log", db.Values{"action": "user.login", "user_id": user.ID})

	client.Post("/logout", nil).AssertRedirect("/login")
	client.AssertDatabaseHas("audit_log", db.Values{"action": "user.logout", "user_id": user.ID})
}
