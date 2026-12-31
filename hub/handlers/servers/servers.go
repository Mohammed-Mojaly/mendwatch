package servers

import (
	"context"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/rules"

	"app/actions"
	"app/models"
	"app/services"
)

type Filters struct {
	Search string `json:"search"`
	Status string `json:"status"`
	Group  int64  `json:"group"`
}

func Index(r *web.Request) *web.Response {
	filters, err := r.Query[Filters]()
	if err != nil {
		return web.Fail(err)
	}
	q := model.Query[models.Server]().With("groups").OrderBy("name").OrderBy("id")
	if filters.Search != "" {
		like := "%" + filters.Search + "%"
		q = q.WhereRaw("(name ilike ? or hostname ilike ?)", like, like)
	}
	if filters.Status != "" {
		q = q.Where("status", "=", filters.Status)
	}
	if filters.Group > 0 {
		q = q.WhereRaw("id in (select server_id from server_group_members where server_group_id = ?)", filters.Group)
	}
	list, err := q.Get(r)
	if err != nil {
		return web.Fail(err)
	}
	groups, err := model.Query[models.ServerGroup]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	stats, err := db.Select[serverStats](r, `select s.id as server_id,
		(select count(*) from services v where v.server_id = s.id and v.present) as services,
		(select count(*) from services v where v.server_id = s.id and v.present and v.state in ('stopped', 'degraded')) as services_down,
		(select count(*) from incidents i where i.server_id = s.id and i.status = 'open' and i.ignored_at is null) as open_incidents
		from servers s`)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Servers/Index", inertia.Props{"servers": list, "groups": groups, "filters": filters, "stats": stats})
}

type serverStats struct {
	ServerID      int64 `json:"server_id"`
	Services      int64 `json:"services"`
	ServicesDown  int64 `json:"services_down"`
	OpenIncidents int64 `json:"open_incidents"`
}

type ruleRef struct {
	ID        int64  `json:"id"`
	UID       string `json:"uid"`
	ScopeType string `json:"scope_type"`
	ScopeID   string `json:"scope_id"`
}

type channelOption struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Verified bool   `json:"verified"`
	Enabled  bool   `json:"enabled"`
}

type effectiveChannel struct {
	BindingID   int64  `json:"binding_id"`
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	ScopeType   string `json:"scope_type"`
	MinSeverity string `json:"min_severity"`
	Healthy     bool   `json:"healthy"`
}

func Show(r *web.Request) *web.Response {
	srv, err := model.Query[models.Server]().With("groups").FromRoute(r, "server")
	if err != nil {
		return web.Fail(err)
	}
	svcs, err := model.Query[models.Service]().Where("server_id", "=", srv.ID).OrderByDesc("present").OrderBy("kind").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	incidents, err := model.Query[models.Incident]().Where("server_id", "=", srv.ID).OrderByDesc("opened_at").Limit(25).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	effective, err := actions.EffectiveRules(r, srv.ID)
	if err != nil {
		return web.Fail(err)
	}
	channels, err := db.Select[effectiveChannel](r, `select b.id as binding_id, c.id, c.name, c.type, b.scope_type, b.min_severity, c.healthy
		from channel_bindings b join notification_channels c on c.id = b.notification_channel_id
		where c.enabled and c.verified_at is not null and (
			(? and b.scope_type = 'server' and b.scope_id = ?) or (not ? and (
				b.scope_type = 'global' or (b.scope_type = 'server' and b.scope_id = ?)
				or (b.scope_type = 'group' and b.scope_id in (select server_group_id::text from server_group_members where server_id = ?)))))
		order by c.name, b.id`, srv.ExclusiveChannels, strconv.FormatInt(srv.ID, 10), srv.ExclusiveChannels, strconv.FormatInt(srv.ID, 10), srv.ID)
	if err != nil {
		return web.Fail(err)
	}
	commands, err := model.Query[models.AgentCommand]().Where("server_id", "=", srv.ID).OrderByDesc("created_at").Limit(10).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	groups, err := model.Query[models.ServerGroup]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	if effective == nil {
		effective = []rules.Rule{}
	}
	refs, err := db.Select[ruleRef](r, `select id, uid, scope_type, scope_id from rules`)
	if err != nil {
		return web.Fail(err)
	}
	options, err := db.Select[channelOption](r, `select id, name, type, verified_at is not null as verified, enabled
		from notification_channels order by name`)
	if err != nil {
		return web.Fail(err)
	}
	var groupsNow []protocol.ProcessGroup
	if srv.Latest != nil {
		groupsNow = srv.Latest.V.Top
	}
	top, err := actions.TopProcesses(r, srv.ID, groupsNow)
	if err != nil {
		return web.Fail(err)
	}
	security, err := actions.ServerSecurity(r, srv.ID)
	if err != nil {
		return web.Fail(err)
	}
	gw := services.From(r).Gateway
	return inertia.Render("Servers/Show", inertia.Props{
		"security":        security,
		"top_processes":   top,
		"server":          srv,
		"connected":       gw != nil && gw.IsConnected(srv.ID),
		"services":        svcs,
		"incidents":       incidents,
		"rules":           effective,
		"channels":        channels,
		"commands":        commands,
		"groups":          groups,
		"rule_refs":       refs,
		"channel_options": options,
	})
}

type ServerInput struct {
	Name              string   `json:"name"`
	GroupIDs          []int64  `json:"group_ids"`
	ExclusiveChannels bool     `json:"exclusive_channels"`
	CustomUnits       []string `json:"custom_units"`
}

func (f *ServerInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.CustomUnits, rule.Max(100), rule.Each(rule.Regex(`^[A-Za-z0-9@._:-]{1,200}$`))),
		rule.Field(&f.GroupIDs, rule.Each(model.Exists[models.ServerGroup]())),
	)
}

func Update(r *web.Request) *web.Response {
	srv, err := model.FromRoute[models.Server](r, "server")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[ServerInput]()
	if err != nil {
		return web.Fail(err)
	}
	units := form.CustomUnits
	if units == nil {
		units = []string{}
	}
	err = db.Transaction(r, func(ctx context.Context) error {
		if err := model.Update(ctx, &srv, db.Values{"name": form.Name, "exclusive_channels": form.ExclusiveChannels,
			"custom_units": db.NewJSON(units)}); err != nil {
			return err
		}
		if _, err := model.Sync(ctx, &srv, "groups", form.GroupIDs); err != nil {
			return err
		}
		return actions.Audit(ctx, models.CurrentUser(r), r.IP(), "server.updated", "server", strconv.FormatInt(srv.ID, 10),
			map[string]any{"name": form.Name, "groups": form.GroupIDs, "exclusive_channels": form.ExclusiveChannels})
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "success", "saved")
	return web.Back()
}

func Destroy(r *web.Request) *web.Response {
	srv, err := model.FromRoute[models.Server](r, "server")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &srv); err != nil {
		return web.Fail(err)
	}
	_, _ = db.Exec(r, `delete from metric_samples where server_id = ?`, srv.ID)
	_ = actions.Audit(r, models.CurrentUser(r), r.IP(), "server.deleted", "server", strconv.FormatInt(srv.ID, 10), map[string]any{"name": srv.Name})
	inertia.Flash(r, "success", "deleted")
	return web.Redirect("/servers")
}
