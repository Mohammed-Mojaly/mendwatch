package incidents

import (
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Filters struct {
	Status   string `json:"status"`
	Severity string `json:"severity"`
	Server   int64  `json:"server"`
}

func Index(r *web.Request) *web.Response {
	filters, err := r.Query[Filters]()
	if err != nil {
		return web.Fail(err)
	}
	q := model.Query[models.Incident]().With("server").OrderByRaw("status = 'open' desc").OrderByDesc("last_event_at").OrderByDesc("id")
	switch filters.Status {
	case "resolved":
		q = q.Where("status", "=", "resolved")
	case "ignored":
		q = q.Where("status", "=", "open").WhereRaw("ignored_at is not null")
	case "all":
	default: // what still needs someone
		filters.Status = ""
		q = q.Where("status", "=", "open").WhereRaw("ignored_at is null")
	}
	if filters.Severity != "" {
		q = q.Where("severity", "=", filters.Severity)
	}
	if filters.Server > 0 {
		q = q.Where("server_id", "=", filters.Server)
	}
	page, err := q.Paginate(r, r.Page(25))
	if err == nil {
		page = page.WithQueryString()
	}
	if err != nil {
		return web.Fail(err)
	}
	servers, err := db.Select[struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}](r, `select id, name from servers order by name`)
	if err != nil {
		return web.Fail(err)
	}
	counts, err := db.SelectOne[struct {
		Open    int64 `json:"open"`
		Ignored int64 `json:"ignored"`
	}](r, `select count(*) filter (where ignored_at is null) as open, count(ignored_at) as ignored from incidents
		where status = 'open' and (? = 0 or server_id = ?) and (? = '' or severity = ?)`, filters.Server, filters.Server, filters.Severity, filters.Severity)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Incidents/Index", inertia.Props{"counts": counts, "incidents": page, "filters": filters, "servers": servers})
}

func Show(r *web.Request) *web.Response {
	incident, err := model.Query[models.Incident]().With("server").FromRoute(r, "incident")
	if err != nil {
		return web.Fail(err)
	}
	events, err := model.Query[models.IncidentEvent]().Where("incident_id", "=", incident.ID).OrderBy("at").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	deliveries, err := db.Select[struct {
		models.NotificationDelivery
		ChannelName string `json:"channel_name"`
		ChannelType string `json:"channel_type"`
	}](r, `select d.*, c.name as channel_name, c.type as channel_type from notification_deliveries d
		join notification_channels c on c.id = d.notification_channel_id where d.incident_id = ? order by d.created_at, d.id`, incident.ID)
	if err != nil {
		return web.Fail(err)
	}
	processes, err := actions.IncidentTop(r, incident.ID, incident.ServerID)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Incidents/Show", inertia.Props{"incident": incident, "events": events, "deliveries": deliveries,
		"processes": processes})
}
