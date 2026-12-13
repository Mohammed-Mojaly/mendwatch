// Package metrics stores samples in day-partitioned PostgreSQL tables, builds
// 1-minute and 1-hour rollups, enforces retention and answers chart queries.
// It is plain Go over database/sql-style methods; no framework imports.
package metrics

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// DB is the subset of *sql.DB (and of the framework's *db.DB) this package needs.
type DB interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// Retention controls how long each resolution is kept.
type Retention struct {
	Raw    time.Duration
	Minute time.Duration
	Hour   time.Duration
}

// DefaultRetention keeps raw samples 48 h, 1-minute rollups 30 days and hourly ones 1 year.
var DefaultRetention = Retention{Raw: 48 * time.Hour, Minute: 30 * 24 * time.Hour, Hour: 365 * 24 * time.Hour}

// Row is one raw sample. ServiceID 0 means the server itself.
type Row struct {
	ServerID     int64
	ServiceID    int64
	TS           time.Time
	CPUPercent   *float64
	MemPercent   *float64
	MemBytes     *float64
	SwapPercent  *float64
	Load1        *float64
	DiskPercent  *float64
	NetRxBps     *float64
	NetTxBps     *float64
	DiskReadBps  *float64
	DiskWriteBps *float64
}

// Accepts reports whether a sample timestamp may be stored: partitions exist
// only around the present, so samples from badly skewed clocks are dropped.
func Accepts(ts, now time.Time) bool {
	return !ts.Before(now.Add(-36*time.Hour)) && !ts.After(now.Add(10*time.Minute))
}

var partitioned = []string{"metric_samples", "metric_rollups_1m"}

func partitionName(table string, day time.Time) string {
	return fmt.Sprintf("%s_p%s", table, day.Format("20060102"))
}

// EnsurePartitions creates daily partitions from yesterday to three days ahead.
func EnsurePartitions(ctx context.Context, db DB, now time.Time) error {
	today := now.UTC().Truncate(24 * time.Hour)
	for _, table := range partitioned {
		for d := -1; d <= 3; d++ {
			day := today.AddDate(0, 0, d)
			q := fmt.Sprintf(`create table if not exists %s partition of %s for values from ('%s') to ('%s')`,
				partitionName(table, day), table, day.Format(time.RFC3339), day.AddDate(0, 0, 1).Format(time.RFC3339))
			if _, err := db.ExecContext(ctx, q); err != nil {
				return fmt.Errorf("create partition of %s for %s: %w", table, day.Format("2006-01-02"), err)
			}
		}
	}
	return nil
}

// Insert writes raw samples in batches.
func Insert(ctx context.Context, db DB, rows []Row) error {
	const cols = 13
	const batch = 400
	for start := 0; start < len(rows); start += batch {
		end := min(start+batch, len(rows))
		var sb strings.Builder
		sb.WriteString(`insert into metric_samples (server_id, service_id, ts, cpu_percent, mem_percent, mem_bytes, swap_percent, load1, disk_percent, net_rx_bps, net_tx_bps, disk_read_bps, disk_write_bps) values `)
		args := make([]any, 0, (end-start)*cols)
		for i, r := range rows[start:end] {
			if i > 0 {
				sb.WriteByte(',')
			}
			sb.WriteByte('(')
			for c := range cols {
				if c > 0 {
					sb.WriteByte(',')
				}
				fmt.Fprintf(&sb, "$%d", i*cols+c+1)
			}
			sb.WriteByte(')')
			args = append(args, r.ServerID, r.ServiceID, r.TS.UTC(), r.CPUPercent, r.MemPercent, r.MemBytes,
				r.SwapPercent, r.Load1, r.DiskPercent, r.NetRxBps, r.NetTxBps, r.DiskReadBps, r.DiskWriteBps)
		}
		if _, err := db.ExecContext(ctx, sb.String(), args...); err != nil {
			return fmt.Errorf("insert samples: %w", err)
		}
	}
	return nil
}

const rollupColumns = `samples, cpu_avg, cpu_min, cpu_max, mem_avg, mem_min, mem_max, mem_bytes_avg, mem_bytes_max,
	swap_avg, swap_max, load1_avg, load1_max, disk_avg, disk_max, net_rx_avg, net_rx_max, net_tx_avg, net_tx_max,
	disk_read_avg, disk_write_avg`

const rollupUpdate = `samples = excluded.samples, cpu_avg = excluded.cpu_avg, cpu_min = excluded.cpu_min, cpu_max = excluded.cpu_max,
	mem_avg = excluded.mem_avg, mem_min = excluded.mem_min, mem_max = excluded.mem_max,
	mem_bytes_avg = excluded.mem_bytes_avg, mem_bytes_max = excluded.mem_bytes_max,
	swap_avg = excluded.swap_avg, swap_max = excluded.swap_max, load1_avg = excluded.load1_avg, load1_max = excluded.load1_max,
	disk_avg = excluded.disk_avg, disk_max = excluded.disk_max, net_rx_avg = excluded.net_rx_avg, net_rx_max = excluded.net_rx_max,
	net_tx_avg = excluded.net_tx_avg, net_tx_max = excluded.net_tx_max,
	disk_read_avg = excluded.disk_read_avg, disk_write_avg = excluded.disk_write_avg`

// RollupMinutes aggregates raw samples of complete minutes in [from, to) into metric_rollups_1m.
// It is idempotent, so overlapping windows are safe.
func RollupMinutes(ctx context.Context, db DB, from, to time.Time) error {
	q := `insert into metric_rollups_1m (server_id, service_id, ts, ` + rollupColumns + `)
	select server_id, service_id, date_trunc('minute', ts), count(*),
		avg(cpu_percent), min(cpu_percent), max(cpu_percent),
		avg(mem_percent), min(mem_percent), max(mem_percent),
		avg(mem_bytes), max(mem_bytes), avg(swap_percent), max(swap_percent),
		avg(load1), max(load1), avg(disk_percent), max(disk_percent),
		avg(net_rx_bps), max(net_rx_bps), avg(net_tx_bps), max(net_tx_bps),
		avg(disk_read_bps), avg(disk_write_bps)
	from metric_samples where ts >= $1 and ts < $2
	group by server_id, service_id, date_trunc('minute', ts)
	on conflict (server_id, service_id, ts) do update set ` + rollupUpdate
	_, err := db.ExecContext(ctx, q, from.UTC().Truncate(time.Minute), to.UTC().Truncate(time.Minute))
	if err != nil {
		return fmt.Errorf("rollup minutes: %w", err)
	}
	return nil
}

// RollupHours aggregates minute rollups of complete hours in [from, to) into metric_rollups_1h.
func RollupHours(ctx context.Context, db DB, from, to time.Time) error {
	q := `insert into metric_rollups_1h (server_id, service_id, ts, ` + rollupColumns + `)
	select server_id, service_id, date_trunc('hour', ts), sum(samples),
		sum(cpu_avg * samples) / nullif(sum(samples), 0), min(cpu_min), max(cpu_max),
		sum(mem_avg * samples) / nullif(sum(samples), 0), min(mem_min), max(mem_max),
		sum(mem_bytes_avg * samples) / nullif(sum(samples), 0), max(mem_bytes_max),
		avg(swap_avg), max(swap_max), avg(load1_avg), max(load1_max), avg(disk_avg), max(disk_max),
		avg(net_rx_avg), max(net_rx_max), avg(net_tx_avg), max(net_tx_max), avg(disk_read_avg), avg(disk_write_avg)
	from metric_rollups_1m where ts >= $1 and ts < $2
	group by server_id, service_id, date_trunc('hour', ts)
	on conflict (server_id, service_id, ts) do update set ` + rollupUpdate
	_, err := db.ExecContext(ctx, q, from.UTC().Truncate(time.Hour), to.UTC().Truncate(time.Hour))
	if err != nil {
		return fmt.Errorf("rollup hours: %w", err)
	}
	return nil
}

// Prune drops expired day partitions and deletes expired hourly rollups.
func Prune(ctx context.Context, db DB, now time.Time, keep Retention) error {
	limits := map[string]time.Time{
		"metric_samples":    now.Add(-keep.Raw),
		"metric_rollups_1m": now.Add(-keep.Minute),
	}
	for table, cutoff := range limits {
		rows, err := db.QueryContext(ctx, `select c.relname from pg_inherits i
			join pg_class c on c.oid = i.inhrelid join pg_class p on p.oid = i.inhparent
			where p.relname = $1`, table)
		if err != nil {
			return fmt.Errorf("list partitions of %s: %w", table, err)
		}
		var expired []string
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				rows.Close()
				return err
			}
			day, ok := partitionDay(table, name)
			if ok && !day.AddDate(0, 0, 1).After(cutoff) {
				expired = append(expired, name)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, name := range expired {
			if _, err := db.ExecContext(ctx, `drop table if exists `+name); err != nil {
				return fmt.Errorf("drop %s: %w", name, err)
			}
		}
	}
	if _, err := db.ExecContext(ctx, `delete from metric_rollups_1h where ts < $1`, now.Add(-keep.Hour).UTC()); err != nil {
		return fmt.Errorf("prune hourly rollups: %w", err)
	}
	return nil
}

func partitionDay(table, name string) (time.Time, bool) {
	suffix, ok := strings.CutPrefix(name, table+"_p")
	if !ok || len(suffix) != 8 {
		return time.Time{}, false
	}
	day, err := time.Parse("20060102", suffix)
	return day, err == nil
}

// Point is one chart point.
type Point struct {
	TS        time.Time `json:"t"`
	CPU       *float64  `json:"cpu"`
	CPUMax    *float64  `json:"cpu_max"`
	Mem       *float64  `json:"mem"`
	MemBytes  *float64  `json:"mem_bytes"`
	Swap      *float64  `json:"swap"`
	Load1     *float64  `json:"load1"`
	Disk      *float64  `json:"disk"`
	NetRx     *float64  `json:"net_rx"`
	NetTx     *float64  `json:"net_tx"`
	DiskRead  *float64  `json:"disk_read"`
	DiskWrite *float64  `json:"disk_write"`
}

// Source names the table a chart reads, chosen by the requested range.
func Source(span time.Duration) string {
	switch {
	case span <= 6*time.Hour:
		return "metric_samples"
	case span <= 8*24*time.Hour:
		return "metric_rollups_1m"
	default:
		return "metric_rollups_1h"
	}
}

// MaxPoints bounds the points returned for a chart.
const MaxPoints = 360

// Series returns about MaxPoints averaged points for one server or service between from and to.
func Series(ctx context.Context, db DB, serverID, serviceID int64, from, to time.Time) ([]Point, error) {
	span := to.Sub(from)
	if span <= 0 {
		return nil, nil
	}
	bucket := max(span/MaxPoints, 10*time.Second)
	src := Source(span)

	var cols string
	if src == "metric_samples" {
		cols = `avg(cpu_percent), max(cpu_percent), avg(mem_percent), avg(mem_bytes), avg(swap_percent), avg(load1),
			avg(disk_percent), avg(net_rx_bps), avg(net_tx_bps), avg(disk_read_bps), avg(disk_write_bps)`
	} else {
		cols = `avg(cpu_avg), max(cpu_max), avg(mem_avg), avg(mem_bytes_avg), avg(swap_avg), avg(load1_avg),
			avg(disk_avg), avg(net_rx_avg), avg(net_tx_avg), avg(disk_read_avg), avg(disk_write_avg)`
	}
	q := fmt.Sprintf(`select date_bin($1::interval, ts, $2::timestamptz) as b, %s from %s
		where server_id = $3 and service_id = $4 and ts >= $2 and ts < $5
		group by b order by b`, cols, src)

	rows, err := db.QueryContext(ctx, q, fmt.Sprintf("%d seconds", int64(bucket.Seconds())), from.UTC(), serverID, serviceID, to.UTC())
	if err != nil {
		return nil, fmt.Errorf("query series: %w", err)
	}
	defer rows.Close()

	var out []Point
	for rows.Next() {
		var p Point
		if err := rows.Scan(&p.TS, &p.CPU, &p.CPUMax, &p.Mem, &p.MemBytes, &p.Swap, &p.Load1, &p.Disk,
			&p.NetRx, &p.NetTx, &p.DiskRead, &p.DiskWrite); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
