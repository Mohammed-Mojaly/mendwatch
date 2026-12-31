package securityexports

import (
	"bytes"
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/web"

	"app/actions"
)

type exportQuery struct {
	actions.SecurityQuery
	Format string `json:"format"`
}

// Show downloads the packages the Security page lists, with the same filters.
func Show(r *web.Request) *web.Response {
	q, err := r.Query[exportQuery]()
	if err != nil {
		return web.Fail(err)
	}
	if !q.Valid() {
		return web.Abort(http.StatusNotFound)
	}
	q.Page = 0
	report, err := actions.LoadSecurityReport(r, q.SecurityQuery)
	if err != nil {
		return web.Fail(err)
	}
	now := date.Now(r)
	var b bytes.Buffer
	mime := ""
	switch q.Format {
	case "md":
		mime, err = "text/markdown; charset=utf-8", actions.WriteSecurityMarkdown(&b, report, now)
	case "xlsx":
		mime, err = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", actions.WriteSecurityWorkbook(&b, report)
	case "json":
		mime, err = "application/json", actions.WriteSecurityJSON(&b, report, now)
	default:
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Attachment("mendwatch-security-"+now.Format("2006-01-02")+"."+q.Format, &b).
		WithHeader("Content-Type", mime).WithHeader("Cache-Control", "no-store")
}
