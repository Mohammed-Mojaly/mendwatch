package migrations

import (
	"context"

	"go.laravel.com/db"
)

func createSecurityTables(ctx context.Context) error {
	_, err := db.Unprepared(ctx, securitySchema)
	return err
}

const securitySchema = `
alter table servers add column software_at timestamptz;

-- Where software is installed on a server: the system, a program or a project.
create table security_targets (
	id bigserial primary key,
	server_id bigint not null references servers(id) on delete cascade,
	key text not null,
	kind text not null,
	name text not null,
	path text not null default '',
	components jsonb not null default '[]',
	created_at timestamptz not null default now(),
	updated_at timestamptz not null default now(),
	unique (server_id, key)
);

-- What each source last said about each installed version.
create table security_lookups (
	source text not null,
	ecosystem text not null,
	name text not null,
	version text not null,
	advisories jsonb not null default '[]',
	primary key (source, ecosystem, name, version)
);

-- Documents downloaded from the sources.
create table security_cache (
	key text primary key,
	value jsonb not null,
	updated_at timestamptz not null default now()
);

create table security_sources (
	name text primary key,
	checked_at timestamptz not null,
	succeeded_at timestamptz,
	error text not null default ''
);

create table security_state (
	id integer primary key default 1 check (id = 1),
	scanned_at timestamptz,
	requested_at timestamptz
);
insert into security_state (id) values (1);

create table security_findings (
	id bigserial primary key,
	server_id bigint not null references servers(id) on delete cascade,
	target_id bigint not null references security_targets(id) on delete cascade,
	ecosystem text not null,
	package text not null,
	version text not null,
	advisory text not null,
	aliases jsonb not null default '[]',
	kind text not null,
	severity text not null,
	level text not null default '',
	exploited boolean not null default false,
	fixed_version text not null default '',
	title text not null,
	url text not null default '',
	published_at timestamptz,
	ignored boolean not null default false,
	notified_level text not null default '',
	created_at timestamptz not null default now(),
	updated_at timestamptz not null default now(),
	unique (target_id, ecosystem, package, advisory)
);
create index security_findings_level_idx on security_findings (level) where level <> '' and not ignored;
create index security_findings_server_idx on security_findings (server_id);

create table security_ignores (
	id bigserial primary key,
	target_id bigint references security_targets(id) on delete cascade, -- null: everywhere
	ecosystem text not null,
	package text not null,
	advisory text not null,
	user_id bigint references users(id) on delete set null,
	created_at timestamptz not null default now()
);
create index security_ignores_package_idx on security_ignores (ecosystem, package);
`
