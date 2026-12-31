package dashboard

import (
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

type statusCount struct {
	Status string `json:"status"`
	Count  int64  `json:"count"`
}

func Show(r *web.Request) *web.Response {
	counts, err := db.Select[statusCount](r, `select status, count(*) as count from servers group by status`)
	if err != nil {
		return web.Fail(err)
	}
	incidents, err := model.Query[models.Incident]().Where("status", "=", "open").WhereRaw("ignored_at is null").With("server").
		OrderByRaw("case severity when 'critical' then 0 when 'warning' then 1 else 2 end").OrderByDesc("last_event_at").Limit(20).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	attention, err := db.Select[models.Server](r, `select s.* from servers s where s.status = 'offline'
		or exists (select 1 from incidents i where i.server_id = s.id and i.status = 'open' and i.ignored_at is null)
		or exists (select 1 from services v where v.server_id = s.id and v.present and v.state in ('stopped', 'degraded'))
		order by s.name limit 20`)
	if err != nil {
		return web.Fail(err)
	}
	totals, err := db.SelectOne[struct {
		Services          int64 `json:"services"`
		ServicesDown      int64 `json:"services_down"`
		OpenIncidents     int64 `json:"open_incidents"`
		OpenCritical      int64 `json:"open_critical"`
		UnhealthyChannels int64 `json:"unhealthy_channels"`
		Channels          int64 `json:"channels"`
		Rules             int64 `json:"rules"`
		Repairs24h        int64 `json:"repairs_24h"`
	}](r, `select (select count(*) from services where present) as services,
		(select count(*) from services where present and state in ('stopped', 'degraded')) as services_down,
		(select count(*) from incidents where status = 'open' and ignored_at is null) as open_incidents,
		(select count(*) from incidents where status = 'open' and ignored_at is null and severity = 'critical') as open_critical,
		(select count(*) from notification_channels where enabled and not healthy) as unhealthy_channels,
		(select count(*) from notification_channels where enabled and verified_at is not null) as channels,
		(select count(*) from rules where enabled) as rules,
		(select count(*) from incident_events where kind = 'succeeded' and at > now() - interval '24 hours') as repairs_24h`)
	if err != nil {
		return web.Fail(err)
	}
	fleet, err := model.Query[models.Server]().OrderBy("name").Limit(300).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Dashboard", inertia.Props{
		"fleet":     fleet,
		"counts":    counts,
		"totals":    totals,
		"incidents": incidents,
		"attention": attention,
	})
}
