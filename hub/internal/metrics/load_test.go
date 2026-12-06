package metrics

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"
)

// TestChartLatency measures chart queries on a database filled by
// test/load/metrics.sh (MENDWATCH_LOAD_PG). Skipped otherwise.
func TestChartLatency(t *testing.T) {
	dsn := os.Getenv("MENDWATCH_LOAD_PG")
	if dsn == "" {
		t.Skip("MENDWATCH_LOAD_PG not set")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	var now time.Time
	if err := db.QueryRowContext(ctx, `select max(ts) from metric_samples`).Scan(&now); err != nil {
		t.Fatal(err)
	}
	for _, r := range []struct {
		name    string
		span    time.Duration
		service int64
		limit   time.Duration
	}{
		{"1h server", time.Hour, 0, 300 * time.Millisecond},
		{"6h service", 6 * time.Hour, 3, 300 * time.Millisecond},
		{"24h server", 24 * time.Hour, 0, 300 * time.Millisecond},
		{"7d server", 7 * 24 * time.Hour, 0, 500 * time.Millisecond},
		{"30d server", 30 * 24 * time.Hour, 0, 500 * time.Millisecond},
		{"30d service", 30 * 24 * time.Hour, 5, 500 * time.Millisecond},
	} {
		start := time.Now()
		pts, err := Series(ctx, db, 7, r.service, now.Add(-r.span), now)
		took := time.Since(start)
		if err != nil {
			t.Fatalf("%s: %v", r.name, err)
		}
		t.Logf("%-12s %4d points in %v", r.name, len(pts), took)
		if len(pts) == 0 {
			t.Errorf("%s: no points", r.name)
		}
		if took > r.limit {
			t.Errorf("%s took %v, want under %v", r.name, took, r.limit)
		}
	}
}
