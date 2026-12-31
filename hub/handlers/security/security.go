package security

import (
	"net/http"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
)

type Filters struct {
	Show   string `json:"show"`
	Server int64  `json:"server"`
}

type source struct {
	Name        string     `json:"name"`
	CheckedAt   time.Time  `json:"checked_at"`
	SucceededAt *time.Time `json:"succeeded_at"`
	Error       string     `json:"error"`
}

type serverRow struct {
	ID           int64      `json:"id"`
	Name         string     `json:"name"`
	AgentVersion string     `json:"agent_version"`
	SoftwareAt   *time.Time `json:"software_at"`
}

func Index(r *web.Request) *web.Response {
	filters, err := r.Query[Filters]()
	if err != nil {
		return web.Fail(err)
	}
	switch filters.Show {
	case "", actions.ShowListed, actions.ShowIgnored:
	default:
		return web.Abort(http.StatusNotFound)
	}
	report, err := actions.LoadSecurityReport(r, filters.Show, filters.Server)
	if err != nil {
		return web.Fail(err)
	}
	settings, err := actions.LoadSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	sources, err := db.Select[source](r, `select name, checked_at, succeeded_at, error from security_sources order by name`)
	if err != nil {
		return web.Fail(err)
	}
	servers, err := db.Select[serverRow](r, `select id, name, agent_version, software_at from servers order by name`)
	if err != nil {
		return web.Fail(err)
	}
	state, err := db.SelectOne[struct {
		ScannedAt *time.Time
		Pending   bool
	}](r, `select scanned_at, requested_at is not null or scanned_at is null as pending from security_state`)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Security/Index", inertia.Props{
		"report": report, "filters": filters, "sources": sources, "servers": servers,
		"scanned_at": state.ScannedAt, "pending": state.Pending, "enabled": settings.SecurityScan,
	})
}
