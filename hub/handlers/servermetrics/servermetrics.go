package servermetrics

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/metrics"
	"app/models"
)

type Range struct {
	Range   string `json:"range"`
	Service int64  `json:"service"`
}

var spans = map[string]time.Duration{
	"1h": time.Hour, "6h": 6 * time.Hour, "24h": 24 * time.Hour, "7d": 7 * 24 * time.Hour, "30d": 30 * 24 * time.Hour, "1y": 365 * 24 * time.Hour,
}

func Show(r *web.Request) *web.Response {
	srv, err := model.FromRoute[models.Server](r, "server")
	if err != nil {
		return web.Fail(err)
	}
	q, err := r.Query[Range]()
	if err != nil {
		return web.Fail(err)
	}
	span, ok := spans[q.Range]
	if !ok {
		span = time.Hour
		q.Range = "1h"
	}
	if q.Service > 0 {
		owned, err := db.SelectOne[bool](r, `select exists (select 1 from services where id = ? and server_id = ?)`, q.Service, srv.ID)
		if err != nil {
			return web.Fail(err)
		}
		if !owned {
			return web.Abort(404)
		}
	}
	to := date.Now(r)
	points, err := metrics.Series(r, db.From(r), srv.ID, q.Service, to.Add(-span), to)
	if err != nil {
		return web.Fail(err)
	}
	if points == nil {
		points = []metrics.Point{}
	}
	return web.JSON(map[string]any{"range": q.Range, "source": metrics.Source(span), "points": points})
}
