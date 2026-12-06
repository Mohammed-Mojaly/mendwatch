package audit

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

type Filters struct {
	Action string `json:"action"`
}

func Index(r *web.Request) *web.Response {
	filters, err := r.Query[Filters]()
	if err != nil {
		return web.Fail(err)
	}
	q := model.Query[models.AuditLog]().With("user").OrderByDesc("id")
	if filters.Action != "" {
		q = q.WhereRaw("action like ?", filters.Action+"%")
	}
	page, err := q.Paginate(r, r.Page(50))
	if err == nil {
		page = page.WithQueryString()
	}
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Audit/Index", inertia.Props{"entries": page, "filters": filters})
}
