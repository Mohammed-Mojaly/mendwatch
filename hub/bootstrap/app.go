package bootstrap

import (
	"context"
	"net/http"
	"os"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/internal/buildinfo"
	"app/internal/gateway"
	"app/jobs"
	"app/listeners"
	"app/models"
	"app/resources"
	"app/routes"
	"app/services"
)

func Options() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{
			Web:      routes.Web,
			API:      routes.API,
			Bare:     routes.Agents,
			Channels: routes.Channels,
			Health:   "/up",
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			if proxies := trustedProxies(); len(proxies) > 0 {
				m.Proxies = proxies
			}
			m.Web.Append(auth.Session[models.User]{})

			m.Web.Append(inertia.Middleware{
				Share:     share,
				ErrorPage: "Error",
				// The browser encrypts history only in a secure context; a hub on plain http would break navigation.
				EncryptHistory: strings.HasPrefix(cfg.App.URL, "https://"),
			})
		},
		Views: resources.Views,

		Drivers:    []db.Driver{postgres.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Commands:  commands.All,
		Schedule:  commands.Schedule,
		Listeners: listeners.All,
		Jobs:      jobs.All,
		Ticks:     ticks(),

		Services: laravel.BuildServices(buildServices),
	}
}

// trustedProxies reads MENDWATCH_TRUSTED_PROXIES, a comma-separated list of the
// reverse proxies' addresses or networks (or "*"), so r.IP() sees the visitor.
func trustedProxies() []string {
	var out []string
	for _, p := range strings.Split(os.Getenv("MENDWATCH_TRUSTED_PROXIES"), ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func buildServices(env *config.Env, app *laravel.App) services.Services {
	s := services.New(env, app)
	s.Gateway = gateway.New(actions.AgentBackend{}, gateway.Options{
		ClientIP: func(r *http.Request) string { return web.NewRequest(r).IP() },
	})
	return s
}

func ticks() []laravel.Tick {
	server := func(host laravel.Host) bool { return host.IsServer() }
	return []laravel.Tick{
		{Name: "detect-offline", Every: 5 * time.Second, When: server, Run: actions.DetectOffline},
		{Name: "sync-policies", Every: 3 * time.Second, When: server, Run: actions.SyncPolicies},
		{Name: "maintain-metrics", Every: time.Minute, Immediately: true, When: server, Run: actions.MaintainMetrics},
		{Name: "security-scan", Every: 20 * time.Second, When: server, Run: actions.SecurityScan},
		{Name: "prune-data", Every: time.Hour, Immediately: true, When: server, Run: actions.PruneData},
	}
}

type jumpServer struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Hostname string `json:"hostname"`
	Status   string `json:"status"`
}

func share(r *web.Request) (inertia.Props, error) {
	var user any
	var openIncidents, criticalSecurity int64
	if u := models.CurrentUser(r); u != nil {
		user = map[string]any{"id": u.ID, "name": u.Name, "email": u.Email}
		openIncidents, _ = db.SelectOne[int64](r, `select count(*) from incidents where status = 'open' and ignored_at is null`)
		criticalSecurity, _ = db.SelectOne[int64](r, `select count(distinct (target_id, ecosystem, package)) from security_findings
			where level = 'critical' and not ignored`)
	}
	return inertia.Props{
		"name":           config.From(r).App.Name,
		"status":         r.Session().Get("status"),
		"auth":           map[string]any{"user": user},
		"version":        buildinfo.Version,
		"repository":     buildinfo.Repository,
		"open_incidents": openIncidents,
		// Installed packages with a critical problem.
		"security_critical": criticalSecurity,
		// The quick-jump palette loads these only when it opens.
		"jump_servers": inertia.Optional(func(ctx context.Context) ([]jumpServer, error) {
			if models.CurrentUser(r) == nil {
				return []jumpServer{}, nil
			}
			return db.Select[jumpServer](ctx, `select id, name, hostname, status from servers order by name limit 500`)
		}),
	}, nil
}
