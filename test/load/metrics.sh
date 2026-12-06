#!/bin/sh
# Fills a throwaway database with what 20 agents leave after a month (each
# server plus 8 services; a sample every 10 s kept 48 h; 30 days of 1-minute
# and 1-hour rollups) and times the chart queries against it.
#
# Usage: test/load/metrics.sh   (from the repository root, after `. .tools/env.sh`)
set -eu
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
DB=mendwatch_load
psql -q -d mendwatch -c "drop database if exists $DB" -c "create database $DB"
export DATABASE_URL="postgres://mendwatch@127.0.0.1:55432/$DB?sslmode=disable"
(cd "$ROOT/hub" && go run . migrate --force >/dev/null)

echo "== partitions and data (takes a few minutes)"
time psql -q -v ON_ERROR_STOP=1 -d "$DB" <<'SQL'
do $$
declare d date; t text;
begin
	for d in select generate_series(current_date - 31, current_date + 1, interval '1 day')::date loop
		foreach t in array array['metric_samples', 'metric_rollups_1m'] loop
			execute format('create table if not exists %I partition of %I for values from (%L) to (%L)',
				t || '_p' || to_char(d, 'YYYYMMDD'), t, d, d + 1);
		end loop;
	end loop;
end $$;

insert into metric_samples (server_id, service_id, ts, cpu_percent, mem_percent, mem_bytes, swap_percent, load1,
	disk_percent, net_rx_bps, net_tx_bps, disk_read_bps, disk_write_bps)
select s, v, ts, random() * 100, 40 + random() * 20, random() * 1e9, random() * 5, random() * 4,
	60 + random() * 5, random() * 1e6, random() * 1e6, random() * 1e6, random() * 1e6
from generate_series(1, 20) s, generate_series(0, 8) v,
	generate_series(date_trunc('minute', now()) - interval '48 hours', date_trunc('minute', now()), interval '10 seconds') ts;

insert into metric_rollups_1m (server_id, service_id, ts, samples, cpu_avg, cpu_min, cpu_max, mem_avg, mem_min, mem_max,
	mem_bytes_avg, mem_bytes_max, swap_avg, swap_max, load1_avg, load1_max, disk_avg, disk_max, net_rx_avg, net_rx_max,
	net_tx_avg, net_tx_max, disk_read_avg, disk_write_avg)
select s, v, ts, 6, random() * 100, 0, 100, 50, 40, 60, 5e8, 1e9, 2, 5, 1, 4, 62, 65, 5e5, 1e6, 5e5, 1e6, 5e5, 5e5
from generate_series(1, 20) s, generate_series(0, 8) v,
	generate_series(date_trunc('minute', now()) - interval '30 days', date_trunc('minute', now()), interval '1 minute') ts;

insert into metric_rollups_1h
select server_id, service_id, date_trunc('hour', ts), sum(samples), avg(cpu_avg), min(cpu_min), max(cpu_max), avg(mem_avg),
	min(mem_min), max(mem_max), avg(mem_bytes_avg), max(mem_bytes_max), avg(swap_avg), max(swap_max), avg(load1_avg),
	max(load1_max), avg(disk_avg), max(disk_max), avg(net_rx_avg), max(net_rx_max), avg(net_tx_avg), max(net_tx_max),
	avg(disk_read_avg), avg(disk_write_avg)
from metric_rollups_1m group by 1, 2, 3;

analyze;
SQL
psql -qtA -d "$DB" -c "select 'raw rows: ' || count(*) from metric_samples" -c "select '1m rows: ' || count(*) from metric_rollups_1m" -c "select '1h rows: ' || count(*) from metric_rollups_1h"

echo "== chart queries"
cd "$ROOT/hub"
MENDWATCH_LOAD_PG="$DATABASE_URL" go test -count=1 -run TestChartLatency -v ./internal/metrics | grep -v "^=== RUN"
