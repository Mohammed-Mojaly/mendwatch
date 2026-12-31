package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/audit"
	"app/handlers/bindings"
	"app/handlers/channels"
	"app/handlers/channeltests"
	"app/handlers/dashboard"
	"app/handlers/enrollments"
	"app/handlers/groups"
	"app/handlers/incidentactions"
	"app/handlers/incidents"
	"app/handlers/notificationtemplates"
	"app/handlers/passwords"
	"app/handlers/rescans"
	"app/handlers/rules"
	"app/handlers/security"
	"app/handlers/securityexports"
	"app/handlers/securityignores"
	"app/handlers/securityscans"
	"app/handlers/servermaintenance"
	"app/handlers/servermetrics"
	"app/handlers/servers"
	"app/handlers/servicecommands"
	"app/handlers/serviceoptions"
	"app/handlers/sessions"
	"app/handlers/settings"
	"app/handlers/setup"
	"app/handlers/telegramchats"
	"app/handlers/templatepreviews"
	"app/handlers/users"
	"app/middleware"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/setup", setup.Create).Name("setup")
	route.Post("/setup", setup.Store)

	route.Middleware(middleware.RequireSetup{}, auth.RedirectIfAuthenticated{}).Group(func(route *routing.Router) {
		route.Get("/login", sessions.Create).Name("login")
		route.Post("/login", sessions.Store)
	})

	route.Middleware(middleware.RequireSetup{}, auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Post("/logout", sessions.Destroy).Name("logout")
		route.Get("/", dashboard.Show).Name("dashboard")

		route.Resource("servers", routing.Resource{Index: servers.Index, Show: servers.Show, Update: servers.Update, Destroy: servers.Destroy})
		route.Get("/servers/{server}/metrics", servermetrics.Show).Name("servers.metrics")
		route.Post("/servers/{server}/maintenance", servermaintenance.Store).Name("servers.maintenance")
		route.Post("/servers/{server}/rescan", rescans.Store).Name("servers.rescan")
		route.Resource("enrollments", routing.Resource{Create: enrollments.Create, Store: enrollments.Store})

		route.Patch("/services/{service}", serviceoptions.Update).Name("services.update")
		route.Post("/services/{service}/commands", servicecommands.Store).Name("services.commands")

		route.Resource("groups", routing.Resource{Index: groups.Index, Store: groups.Store, Update: groups.Update, Destroy: groups.Destroy})
		route.Resource("rules", routing.Resource{Index: rules.Index, Create: rules.Create, Store: rules.Store, Edit: rules.Edit,
			Update: rules.Update, Destroy: rules.Destroy})

		route.Resource("channels", routing.Resource{Index: channels.Index, Create: channels.Create, Store: channels.Store,
			Edit: channels.Edit, Update: channels.Update, Destroy: channels.Destroy})
		route.Post("/channels/{channel}/tests", channeltests.Store).Name("channels.tests")
		route.Post("/channels/{channel}/bindings", bindings.Store).Name("channels.bindings")
		route.Delete("/bindings/{binding}", bindings.Destroy).Name("bindings.destroy")
		route.Post("/telegram-chats", telegramchats.Store).Name("telegram-chats")

		route.Resource("incidents", routing.Resource{Index: incidents.Index, Show: incidents.Show})
		route.Post("/incident-actions", incidentactions.Store).Name("incidents.actions")

		route.Get("/security", security.Index).Name("security")
		route.Get("/security/export", securityexports.Show).Name("security.export")
		route.Post("/security/scans", securityscans.Store).Name("security.scans")
		route.Post("/security/ignores", securityignores.Store).Name("security.ignores")
		route.Delete("/security/ignores/{finding}", securityignores.Destroy).Name("security.ignores.destroy")

		route.Get("/settings", settings.Edit).Name("settings.edit")
		route.Patch("/settings", settings.Update).Name("settings.update")
		route.Get("/notification-templates", notificationtemplates.Edit).Name("templates.edit")
		route.Patch("/notification-templates", notificationtemplates.Update).Name("templates.update")
		route.Delete("/notification-templates", notificationtemplates.Destroy).Name("templates.destroy")
		route.Post("/notification-templates/previews", templatepreviews.Store).Name("templates.previews")
		route.Patch("/password", passwords.Update).Name("password.update")
		route.Resource("users", routing.Resource{Index: users.Index, Store: users.Store, Destroy: users.Destroy})
		route.Get("/audit", audit.Index).Name("audit")
	})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
