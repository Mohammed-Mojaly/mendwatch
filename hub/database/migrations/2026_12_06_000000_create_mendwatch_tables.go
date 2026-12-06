package migrations

import (
	"context"

	"go.laravel.com/db"
)

// Mendwatch targets PostgreSQL only, so its schema is written in PostgreSQL's own SQL:
// partitioned metric tables and partial unique indexes have no schema-builder form.
func createMendwatchTables(ctx context.Context) error {
	_, err := db.Unprepared(ctx, mendwatchSchema)
	return err
}

const mendwatchSchema = `
create table settings (
	key text primary key,
	value jsonb not null,
	updated_at timestamptz not null default now()
);

create table servers (
	id bigserial primary key,
	name text not null,
	hostname text not null default '',
	machine_id text not null default '',
	os_id text not null default '',
	os_name text not null default '',
	os_version text not null default '',
	os_pretty text not null default '',
	kernel text not null default '',
	arch text not null default '',
	systemd_version integer not null default 0,
	agent_version text not null default '',
	protocol_version integer not null default 0,
	detectors jsonb not null default '[]',
	status text not null default 'pending',
	last_seen_at timestamptz,
	connected_at timestamptz,
	status_changed_at timestamptz,
	boot_time timestamptz,
	maintenance boolean not null default false,
	exclusive_channels boolean not null default false,
	custom_units jsonb not null default '[]',
	policy_version bigint not null default 0,
	policy_hash text not null default '',
	latest jsonb,
	created_at timestamptz not null default now(),
	updated_at timestamptz not null default now()
);

create table server_groups (
	id bigserial primary key,
	name text not null unique,
	description text not null default '',
	created_at timestamptz not null default now(),
	updated_at timestamptz not null default now()
);

create table server_group_members (
	server_id bigint not null references servers(id) on delete cascade,
	server_group_id bigint not null references server_groups(id) on delete cascade,
	primary key (server_id, server_group_id)
);
create index server_group_members_group_idx on server_group_members (server_group_id);

create table enrollment_tokens (
	id bigserial primary key,
	token_hash text not null unique,
	name text not null default '',
	server_group_id bigint references server_groups(id) on delete set null,
	user_id bigint references users(id) on delete set null,
	expires_at timestamptz not null,
	used_at timestamptz,
	server_id bigint references servers(id) on delete set null,
	created_at timestamptz not null default now(),
	updated_at timestamptz not null default now()
);

create table agent_credentials (
	id bigserial primary key,
	server_id bigint not null unique references servers(id) on delete cascade,
	agent_id text not null unique,
	secret_hash text not null,
	last_used_at timestamptz,
	created_at timestamptz not null default now(),
	updated_at timestamptz not null default now()
);

create table services (
	id bigserial primary key,
	server_id bigint not null references servers(id) on delete cascade,
	service_key text not null,
	name text not null,
	kind text not null,
	version text not null default '',
	detector text not null,
	unit text not null default '',
	probes jsonb not null default '[]',
	protected boolean not null default false,
	can_reload boolean not null default false,
	has_test boolean not null default false,
	present boolean not null default true,
	state text not null default 'unknown',
	state_changed_at timestamptz,
	auto_heal boolean not null default true,
	maintenance boolean not null default false,
	cpu_percent double precision not null default 0,
	memory_bytes bigint not null default 0,
	last_sample_at timestamptz,
	created_at timestamptz not null default now(),
	updated_at timestamptz not null default now(),
	unique (server_id, service_key)
);

create table rules (
	id bigserial primary key,
	uid text not null unique,
	scope_type text not null,
	scope_id text not null default '',
	name text not null,
	enabled boolean not null default true,
	definition jsonb not null,
	is_default boolean not null default false,
	created_at timestamptz not null default now(),
	updated_at timestamptz not null default now()
);
create index rules_scope_idx on rules (scope_type, scope_id);

create table incidents (
	id bigserial primary key,
	server_id bigint not null references servers(id) on delete cascade,
	service_id bigint references services(id) on delete set null,
	service_key text not null default '',
	rule_uid text not null default '',
	rule_name text not null default '',
	kind text not null default 'rule',
	severity text not null,
	status text not null default 'open',
	heal_state text not null default '',
	attempts integer not null default 0,
	title text not null,
	summary text not null default '',
	opened_at timestamptz not null,
	last_event_at timestamptz not null,
	resolved_at timestamptz,
	created_at timestamptz not null default now(),
	updated_at timestamptz not null default now()
);
create unique index incidents_one_open_idx on incidents (server_id, service_key, rule_uid) where status = 'open';
create index incidents_status_idx on incidents (status, last_event_at desc);
create index incidents_server_idx on incidents (server_id, opened_at desc);

create table incident_events (
	id bigserial primary key,
	incident_id bigint not null references incidents(id) on delete cascade,
	kind text not null,
	message text not null default '',
	data jsonb not null default '{}',
	at timestamptz not null,
	created_at timestamptz not null default now()
);
create index incident_events_incident_idx on incident_events (incident_id, at);

create table agent_event_receipts (
	server_id bigint not null references servers(id) on delete cascade,
	event_uid text not null,
	received_at timestamptz not null default now(),
	primary key (server_id, event_uid)
);
create index agent_event_receipts_received_idx on agent_event_receipts (received_at);

create table agent_commands (
	id bigserial primary key,
	uid text not null unique,
	server_id bigint not null references servers(id) on delete cascade,
	service_key text not null default '',
	action text not null,
	status text not null default 'pending',
	result text not null default '',
	user_id bigint references users(id) on delete set null,
	created_at timestamptz not null default now(),
	updated_at timestamptz not null default now()
);
create index agent_commands_server_idx on agent_commands (server_id, created_at desc);

create table notification_channels (
	id bigserial primary key,
	type text not null,
	name text not null,
	config text not null,
	language text not null default 'en',
	enabled boolean not null default true,
	verified_at timestamptz,
	healthy boolean not null default true,
	consecutive_failures integer not null default 0,
	last_error text not null default '',
	last_success_at timestamptz,
	last_failure_at timestamptz,
	rate_per_minute integer not null default 20,
	created_at timestamptz not null default now(),
	updated_at timestamptz not null default now()
);

create table channel_bindings (
	id bigserial primary key,
	notification_channel_id bigint not null references notification_channels(id) on delete cascade,
	scope_type text not null,
	scope_id text not null default '',
	min_severity text not null default 'warning',
	events jsonb not null default '["opened","heal_succeeded","heal_failed","resolved"]',
	created_at timestamptz not null default now(),
	updated_at timestamptz not null default now()
);
create index channel_bindings_scope_idx on channel_bindings (scope_type, scope_id);

create table notification_deliveries (
	id bigserial primary key,
	notification_channel_id bigint not null references notification_channels(id) on delete cascade,
	incident_id bigint references incidents(id) on delete set null,
	incident_event_id bigint references incident_events(id) on delete set null,
	event text not null,
	recipient text not null,
	dedupe_key text not null unique,
	status text not null default 'pending',
	attempts integer not null default 0,
	error text not null default '',
	subject text not null default '',
	body text not null default '',
	sent_at timestamptz,
	created_at timestamptz not null default now(),
	updated_at timestamptz not null default now()
);
create index notification_deliveries_channel_idx on notification_deliveries (notification_channel_id, created_at desc);
create index notification_deliveries_incident_idx on notification_deliveries (incident_id);

create table audit_log (
	id bigserial primary key,
	user_id bigint references users(id) on delete set null,
	action text not null,
	subject_type text not null default '',
	subject_id text not null default '',
	details jsonb not null default '{}',
	ip text not null default '',
	created_at timestamptz not null default now()
);
create index audit_log_created_idx on audit_log (created_at desc);

create table metric_samples (
	server_id bigint not null,
	service_id bigint not null default 0,
	ts timestamptz not null,
	cpu_percent double precision,
	mem_percent double precision,
	mem_bytes double precision,
	swap_percent double precision,
	load1 double precision,
	disk_percent double precision,
	net_rx_bps double precision,
	net_tx_bps double precision,
	disk_read_bps double precision,
	disk_write_bps double precision
) partition by range (ts);
create index metric_samples_series_idx on metric_samples (server_id, service_id, ts);

create table metric_rollups_1m (
	server_id bigint not null,
	service_id bigint not null default 0,
	ts timestamptz not null,
	samples integer not null,
	cpu_avg double precision, cpu_min double precision, cpu_max double precision,
	mem_avg double precision, mem_min double precision, mem_max double precision,
	mem_bytes_avg double precision, mem_bytes_max double precision,
	swap_avg double precision, swap_max double precision,
	load1_avg double precision, load1_max double precision,
	disk_avg double precision, disk_max double precision,
	net_rx_avg double precision, net_rx_max double precision,
	net_tx_avg double precision, net_tx_max double precision,
	disk_read_avg double precision, disk_write_avg double precision,
	primary key (server_id, service_id, ts)
) partition by range (ts);

create table metric_rollups_1h (
	server_id bigint not null,
	service_id bigint not null default 0,
	ts timestamptz not null,
	samples integer not null,
	cpu_avg double precision, cpu_min double precision, cpu_max double precision,
	mem_avg double precision, mem_min double precision, mem_max double precision,
	mem_bytes_avg double precision, mem_bytes_max double precision,
	swap_avg double precision, swap_max double precision,
	load1_avg double precision, load1_max double precision,
	disk_avg double precision, disk_max double precision,
	net_rx_avg double precision, net_rx_max double precision,
	net_tx_avg double precision, net_tx_max double precision,
	disk_read_avg double precision, disk_write_avg double precision,
	primary key (server_id, service_id, ts)
);
create index metric_rollups_1h_ts_idx on metric_rollups_1h (ts);
`
