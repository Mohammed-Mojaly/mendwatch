package metrics

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// These tests need a scratch PostgreSQL: set MENDWATCH_TEST_PG to a DSN of a
// database the tests may freely change. They are skipped otherwise.
func open(t *testing.T) *sql.DB {
	dsn := os.Getenv("MENDWATCH_TEST_PG")
	if dsn == "" {
		t.Skip("MENDWATCH_TEST_PG not set")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ctx := context.Background()
	for _, q := range []string{
		`drop table if exists metric_samples, metric_rollups_1m, metric_rollups_1h cascade`,
		`create table metric_samples (server_id bigint not null, service_id bigint not null default 0, ts timestamptz not null,
			cpu_percent double precision, mem_percent double precision, mem_bytes double precision, swap_percent double precision,
			load1 double precision, disk_percent double precision, net_rx_bps double precision, net_tx_bps double precision,
			disk_read_bps double precision, disk_write_bps double precision) partition by range (ts)`,
		`create table metric_rollups_1m (server_id bigint not null, service_id bigint not null default 0, ts timestamptz not null,
			samples integer not null, cpu_avg double precision, cpu_min double precision, cpu_max double precision,
			mem_avg double precision, mem_min double precision, mem_max double precision, mem_bytes_avg double precision,
			mem_bytes_max double precision, swap_avg double precision, swap_max double precision, load1_avg double precision,
			load1_max double precision, disk_avg double precision, disk_max double precision, net_rx_avg double precision,
			net_rx_max double precision, net_tx_avg double precision, net_tx_max double precision, disk_read_avg double precision,
			disk_write_avg double precision, primary key (server_id, service_id, ts)) partition by range (ts)`,
		`create table metric_rollups_1h (like metric_rollups_1m including all)`,
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func f(v float64) *float64 { return &v }

func TestIngestRollupQueryPrune(t *testing.T) {
	db := open(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Hour).Add(-30 * time.Minute)

	if err := EnsurePartitions(ctx, db, now); err != nil {
		t.Fatal(err)
	}
	if err := EnsurePartitions(ctx, db, now); err != nil {
		t.Fatalf("second call must be idempotent: %v", err)
	}

	var rows []Row
	for i := range 360 { // one hour of 10 s samples
		ts := now.Add(time.Duration(i) * 10 * time.Second)
		rows = append(rows, Row{ServerID: 1, TS: ts, CPUPercent: f(float64(i % 100)), MemPercent: f(50)})
	}
	if err := Insert(ctx, db, rows); err != nil {
		t.Fatal(err)
	}
	if err := RollupMinutes(ctx, db, now, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := RollupMinutes(ctx, db, now, now.Add(time.Hour)); err != nil {
		t.Fatalf("rollup must be idempotent: %v", err)
	}
	var minutes, samples int
	if err := db.QueryRowContext(ctx, `select count(*), sum(samples) from metric_rollups_1m`).Scan(&minutes, &samples); err != nil {
		t.Fatal(err)
	}
	if minutes != 60 || samples != 360 {
		t.Fatalf("expected 60 minutes / 360 samples, got %d / %d", minutes, samples)
	}
	if err := RollupHours(ctx, db, now.Add(-time.Hour), now.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}

	pts, err := Series(ctx, db, 1, 0, now, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(pts) == 0 || len(pts) > MaxPoints || pts[0].Mem == nil || *pts[0].Mem != 50 {
		t.Fatalf("unexpected raw series: %d points", len(pts))
	}
	pts, err = Series(ctx, db, 1, 0, now.Add(-12*time.Hour), now.Add(12*time.Hour))
	if err != nil || len(pts) == 0 {
		t.Fatalf("minute series: %v %d", err, len(pts))
	}

	if err := Prune(ctx, db, now.Add(10*24*time.Hour), DefaultRetention); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := db.QueryRowContext(ctx, `select count(*) from metric_samples`).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Fatalf("expired raw partitions should be dropped, %d rows left", left)
	}
}

func TestSourceByRange(t *testing.T) {
	if Source(time.Hour) != "metric_samples" || Source(24*time.Hour) != "metric_rollups_1m" || Source(30*24*time.Hour) != "metric_rollups_1h" {
		t.Fatal("wrong source selection")
	}
	now := time.Now()
	if !Accepts(now, now) || Accepts(now.Add(time.Hour), now) || Accepts(now.Add(-48*time.Hour), now) {
		t.Fatal("wrong timestamp window")
	}
}
