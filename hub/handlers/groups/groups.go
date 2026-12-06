package groups

import (
	"context"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/support"
)

type GroupInput struct {
	Name        string  `json:"name"`
	Description string  `json:"description"`
	ServerIDs   []int64 `json:"server_ids"`
}

func (f *GroupInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.Description, rule.Max(500)),
		rule.Field(&f.ServerIDs, rule.Each(model.Exists[models.Server]())),
	)
}

func Index(r *web.Request) *web.Response {
	groups, err := model.Query[models.ServerGroup]().With("servers").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	servers, err := db.Select[struct {
		ID     int64  `json:"id"`
		Name   string `json:"name"`
		Status string `json:"status"`
	}](r, `select id, name, status from servers order by name`)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Groups/Index", inertia.Props{"groups": groups, "servers": servers})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[GroupInput]()
	if err != nil {
		return web.Fail(err)
	}
	group := models.ServerGroup{Name: form.Name, Description: form.Description}
	err = db.Transaction(r, func(ctx context.Context) error {
		if err := model.Create(ctx, &group); err != nil {
			return err
		}
		if _, err := model.Sync(ctx, &group, "servers", form.ServerIDs); err != nil {
			return err
		}
		return actions.Audit(ctx, models.CurrentUser(r), r.IP(), "group.created", "group", strconv.FormatInt(group.ID, 10), map[string]any{"name": form.Name})
	})
	if db.IsUniqueViolation(err) {
		return web.Fail(support.FieldError("name", "A group with this name already exists."))
	}
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "success", "saved")
	return web.Redirect("/groups")
}

func Update(r *web.Request) *web.Response {
	group, err := model.FromRoute[models.ServerGroup](r, "group")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[GroupInput]()
	if err != nil {
		return web.Fail(err)
	}
	err = db.Transaction(r, func(ctx context.Context) error {
		if err := model.Update(ctx, &group, db.Values{"name": form.Name, "description": form.Description}); err != nil {
			return err
		}
		if _, err := model.Sync(ctx, &group, "servers", form.ServerIDs); err != nil {
			return err
		}
		return actions.Audit(ctx, models.CurrentUser(r), r.IP(), "group.updated", "group", strconv.FormatInt(group.ID, 10),
			map[string]any{"name": form.Name, "servers": form.ServerIDs})
	})
	if db.IsUniqueViolation(err) {
		return web.Fail(support.FieldError("name", "A group with this name already exists."))
	}
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "success", "saved")
	return web.Redirect("/groups")
}

func Destroy(r *web.Request) *web.Response {
	group, err := model.FromRoute[models.ServerGroup](r, "group")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &group); err != nil {
		return web.Fail(err)
	}
	_, _ = db.Exec(r, `delete from rules where scope_type = 'group' and scope_id = ?`, strconv.FormatInt(group.ID, 10))
	_, _ = db.Exec(r, `delete from channel_bindings where scope_type = 'group' and scope_id = ?`, strconv.FormatInt(group.ID, 10))
	_ = actions.Audit(r, models.CurrentUser(r), r.IP(), "group.deleted", "group", strconv.FormatInt(group.ID, 10), map[string]any{"name": group.Name})
	inertia.Flash(r, "success", "deleted")
	return web.Redirect("/groups")
}
