package middleware

import (

	"go.laravel.com/web"

	"app/actions"
)

// RequireSetup sends every visitor to the first-run page until an admin exists.
type RequireSetup struct{}

func (RequireSetup) Handle(r *web.Request, next web.Next) *web.Response {
	done, err := actions.SetupComplete(r)
	if err != nil {
		return web.Fail(err)
	}
	if !done {
		return web.Redirect("/setup")
	}
	return next(r)
}
