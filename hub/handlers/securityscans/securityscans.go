package securityscans

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
)

// Store asks for a scan now.
func Store(r *web.Request) *web.Response {
	if err := actions.RequestSecurityScan(r); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "success", "scan_requested")
	return web.Back()
}
