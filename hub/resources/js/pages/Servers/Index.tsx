import { Link, router, usePoll } from '@inertiajs/react';
import { useEffect, useState } from 'react';
import { Bar, FilterChips, FilterSelect, SearchInput, SortTh, Toolbar, useSort } from '@/components/data';
import { IconAlert, IconGrid, IconList, IconPlus, IconServer, IconWrench } from '@/components/icons';
import { Badge, Card, cx, Dot, EmptyState, Meter, PageHeader, serverTone } from '@/components/ui';
import { useT } from '@/i18n';
import { formatDateTime, formatRelative } from '@/lib/format';
import type { Server, ServerGroup } from '@/types';

interface Stats {
    server_id: number;
    services: number;
    services_down: number;
    open_incidents: number;
}

interface Props {
    servers: Server[] | null;
    groups: ServerGroup[] | null;
    filters: { search: string; status: string; group: number };
    stats: Stats[] | null;
}

type StatusFilter = 'all' | 'online' | 'offline' | 'unknown' | 'maintenance';
type View = 'table' | 'grid';

const VIEW_KEY = 'mendwatch.servers.view';
const EMPTY: Stats = { server_id: 0, services: 0, services_down: 0, open_incidents: 0 };

function ServicesCell({ s }: { s: Stats }) {
    const t = useT();
    if (s.services === 0) return <span className="text-slate-400">—</span>;
    return (
        <span
            className={cx(
                'text-xs whitespace-nowrap tabular-nums',
                s.services_down > 0 ? 'font-semibold text-red-700' : 'text-slate-600',
            )}
        >
            {t('sv.servicesUp', { up: s.services - s.services_down, n: s.services })}
        </span>
    );
}

function ServerCard({ server, stats }: { server: Server; stats: Stats }) {
    const t = useT();
    const tone = serverTone(server.status);
    const snap = server.latest;
    return (
        <Link href={`/servers/${server.id}`} className="card card-link group block overflow-hidden">
            <div
                className={cx(
                    'h-1',
                    server.maintenance
                        ? 'bg-violet-500'
                        : tone === 'green'
                          ? 'bg-emerald-500'
                          : tone === 'red'
                            ? 'bg-red-500'
                            : 'bg-slate-300',
                )}
            />
            <div className="p-4">
                <div className="flex items-start gap-3">
                    <Dot tone={tone} pulse={server.status === 'offline'} />
                    <div className="-mt-1 min-w-0 flex-1">
                        <p className="truncate font-semibold text-slate-900 group-hover:text-brand-700">
                            {server.name}
                        </p>
                        <p className="truncate text-xs text-slate-500">{server.os_pretty || server.hostname || '—'}</p>
                    </div>
                    {server.maintenance && (
                        <span className="text-violet-600" title={t('servers.maintenance')}>
                            <IconWrench size={15} />
                        </span>
                    )}
                </div>
                <div className="mt-4 space-y-2.5">
                    {(
                        [
                            [t('servers.cpu'), snap?.cpu_percent],
                            [t('servers.memory'), snap?.mem_percent],
                            [t('servers.disk'), snap?.disk_percent],
                        ] as const
                    ).map(([label, v]) => (
                        <div key={label} className="grid grid-cols-[4.5rem_1fr_2.5rem] items-center gap-2 text-xs">
                            <span className="text-slate-500">{label}</span>
                            <Bar value={v} />
                            <span className="text-end text-slate-700 tabular-nums">
                                {v === null || v === undefined ? '—' : `${Math.round(v)}%`}
                            </span>
                        </div>
                    ))}
                </div>
                <div className="mt-4 flex items-center justify-between gap-2 border-t border-slate-100 pt-3 text-xs">
                    <ServicesCell s={stats} />
                    {stats.open_incidents > 0 ? (
                        <span className="inline-flex items-center gap-1 font-medium text-red-700">
                            <IconAlert size={13} />
                            {stats.open_incidents}
                        </span>
                    ) : (
                        <span className="text-slate-400" title={formatDateTime(server.last_seen_at)}>
                            {formatRelative(server.last_seen_at)}
                        </span>
                    )}
                </div>
            </div>
        </Link>
    );
}

export default function ServersIndex({ servers, groups, filters, stats }: Props) {
    const t = useT();
    usePoll(10000);
    const [query, setQuery] = useState(filters.search ?? '');
    const [status, setStatus] = useState<StatusFilter>(
        (['online', 'offline', 'unknown'].includes(filters.status) ? filters.status : 'all') as StatusFilter,
    );
    const [view, setView] = useState<View>(() =>
        typeof window !== 'undefined' && window.localStorage.getItem(VIEW_KEY) === 'grid' ? 'grid' : 'table',
    );
    useEffect(() => {
        try {
            window.localStorage.setItem(VIEW_KEY, view);
        } catch {
            // private mode: the choice lasts for this page only
        }
    }, [view]);

    const byId = new Map((stats ?? []).map((s) => [s.server_id, s]));
    const statOf = (s: Server) => byId.get(s.id) ?? EMPTY;
    const all = servers ?? [];
    const count = (f: StatusFilter) =>
        all.filter((s) => (f === 'all' ? true : f === 'maintenance' ? s.maintenance : s.status === f)).length;

    const q = query.trim().toLowerCase();
    const shown = all.filter((s) => {
        if (
            q &&
            ![s.name, s.hostname, s.os_pretty, ...(s.groups ?? []).map((g) => g.name)].some((v) =>
                v?.toLowerCase().includes(q),
            )
        ) {
            return false;
        }
        if (status === 'maintenance') return s.maintenance;
        return status === 'all' || s.status === status;
    });

    const statusRank: Record<string, number> = { offline: 0, unknown: 1, online: 2 };
    const { rows, sort } = useSort(
        shown,
        {
            name: (s) => s.name,
            status: (s) => statusRank[s.status] ?? 1,
            cpu: (s) => s.latest?.cpu_percent,
            memory: (s) => s.latest?.mem_percent,
            disk: (s) => s.latest?.disk_percent,
            services: (s) => statOf(s).services_down * 1000 + statOf(s).services,
            incidents: (s) => statOf(s).open_incidents,
            seen: (s) => s.last_seen_at,
        },
        { key: 'name', dir: 'asc' },
    );

    const setGroup = (group: string) =>
        router.get('/servers', group ? { group } : {}, { preserveState: true, preserveScroll: true, replace: true });
    const filtered = Boolean(q || status !== 'all' || filters.group);

    return (
        <>
            <PageHeader
                title={t('servers.title')}
                description={t('servers.intro')}
                icon={<IconServer size={20} />}
                actions={
                    <Link href="/enrollments/create" className="btn btn-primary">
                        <IconPlus size={16} />
                        {t('servers.add')}
                    </Link>
                }
            />

            <Card padded={false}>
                <Toolbar>
                    <SearchInput
                        value={query}
                        onChange={setQuery}
                        placeholder={t('servers.searchPlaceholder')}
                        className="w-full sm:w-72"
                    />
                    <FilterChips<StatusFilter>
                        label={t('common.status')}
                        value={status}
                        onChange={setStatus}
                        options={[
                            { value: 'all', label: t('sv.filter.all'), count: count('all') },
                            { value: 'online', label: t('status.online'), count: count('online'), dot: 'green' },
                            { value: 'offline', label: t('status.offline'), count: count('offline'), dot: 'red' },
                            ...(count('unknown') > 0
                                ? [
                                      {
                                          value: 'unknown' as const,
                                          label: t('status.unknown'),
                                          count: count('unknown'),
                                          dot: 'gray' as const,
                                      },
                                  ]
                                : []),
                            ...(count('maintenance') > 0
                                ? [
                                      {
                                          value: 'maintenance' as const,
                                          label: t('servers.maintenance'),
                                          count: count('maintenance'),
                                          dot: 'violet' as const,
                                      },
                                  ]
                                : []),
                        ]}
                    />
                    {(groups ?? []).length > 0 && (
                        <FilterSelect
                            value={filters.group ? String(filters.group) : ''}
                            onChange={setGroup}
                            label={t('servers.groups')}
                        >
                            <option value="">{t('servers.anyGroup')}</option>
                            {(groups ?? []).map((g) => (
                                <option key={g.id} value={g.id}>
                                    {g.name}
                                </option>
                            ))}
                        </FilterSelect>
                    )}
                    {filtered && (
                        <button
                            type="button"
                            className="btn btn-ghost btn-sm"
                            onClick={() => {
                                setQuery('');
                                setStatus('all');
                                if (filters.group) setGroup('');
                            }}
                        >
                            {t('common.clear')}
                        </button>
                    )}
                    <span className="flex-1" />
                    <div
                        className="flex rounded-lg border border-slate-200 p-0.5"
                        role="group"
                        aria-label={t('servers.view')}
                    >
                        {(
                            [
                                ['table', IconList, t('servers.viewTable')],
                                ['grid', IconGrid, t('servers.viewGrid')],
                            ] as const
                        ).map(([v, Icon, label]) => (
                            <button
                                key={v}
                                type="button"
                                aria-pressed={view === v}
                                aria-label={label}
                                title={label}
                                onClick={() => setView(v)}
                                className={cx(
                                    'rounded-md p-1.5',
                                    view === v ? 'bg-slate-100 text-slate-900' : 'text-slate-400 hover:text-slate-700',
                                )}
                            >
                                <Icon size={15} />
                            </button>
                        ))}
                    </div>
                </Toolbar>

                {rows.length === 0 ? (
                    <EmptyState
                        title={filtered ? t('servers.emptyFiltered') : t('servers.empty')}
                        description={filtered ? undefined : t('servers.emptyHint')}
                        icon={<IconServer size={22} />}
                    >
                        {!filtered && (
                            <Link href="/enrollments/create" className="btn btn-primary mt-2">
                                <IconPlus size={16} />
                                {t('servers.add')}
                            </Link>
                        )}
                    </EmptyState>
                ) : view === 'grid' ? (
                    <div className="grid grid-cols-1 gap-4 p-4 sm:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4">
                        {rows.map((s) => (
                            <ServerCard key={s.id} server={s} stats={statOf(s)} />
                        ))}
                    </div>
                ) : (
                    <div className="overflow-x-auto">
                        <table className="table">
                            <thead>
                                <tr>
                                    <SortTh sort={sort} k="name">
                                        {t('common.name')}
                                    </SortTh>
                                    <SortTh sort={sort} k="status">
                                        {t('common.status')}
                                    </SortTh>
                                    <SortTh sort={sort} k="cpu">
                                        {t('servers.cpu')}
                                    </SortTh>
                                    <SortTh sort={sort} k="memory">
                                        {t('servers.memory')}
                                    </SortTh>
                                    <SortTh sort={sort} k="disk">
                                        {t('servers.disk')}
                                    </SortTh>
                                    <SortTh sort={sort} k="services">
                                        {t('services.title')}
                                    </SortTh>
                                    <SortTh sort={sort} k="incidents" align="center">
                                        {t('nav.incidents')}
                                    </SortTh>
                                    <SortTh sort={sort} k="seen" align="end">
                                        {t('servers.lastSeen')}
                                    </SortTh>
                                </tr>
                            </thead>
                            <tbody>
                                {rows.map((s) => {
                                    const st = statOf(s);
                                    return (
                                        <tr
                                            key={s.id}
                                            className="cursor-pointer"
                                            onClick={(e) => {
                                                if (!(e.target as HTMLElement).closest('a,button')) {
                                                    router.visit(`/servers/${s.id}`);
                                                }
                                            }}
                                        >
                                            <td>
                                                <div className="flex items-center gap-3">
                                                    <span
                                                        className={cx(
                                                            'flex size-8 shrink-0 items-center justify-center rounded-lg',
                                                            s.status === 'online'
                                                                ? 'bg-emerald-50 text-emerald-700'
                                                                : s.status === 'offline'
                                                                  ? 'bg-red-50 text-red-700'
                                                                  : 'bg-slate-100 text-slate-500',
                                                        )}
                                                    >
                                                        <IconServer size={16} />
                                                    </span>
                                                    <div className="min-w-0">
                                                        <div className="flex items-center gap-2">
                                                            <Link
                                                                href={`/servers/${s.id}`}
                                                                className="font-medium whitespace-nowrap text-slate-900 hover:text-brand-700"
                                                            >
                                                                {s.name}
                                                            </Link>
                                                            {(s.groups ?? []).slice(0, 2).map((g) => (
                                                                <span
                                                                    key={g.id}
                                                                    className="rounded bg-sky-50 px-1.5 text-[10px] font-medium whitespace-nowrap text-sky-800"
                                                                >
                                                                    {g.name}
                                                                </span>
                                                            ))}
                                                        </div>
                                                        <p
                                                            className="max-w-60 truncate text-xs text-slate-500"
                                                            title={s.os_pretty || s.hostname}
                                                        >
                                                            {s.os_pretty || s.hostname || '—'}
                                                        </p>
                                                    </div>
                                                </div>
                                            </td>
                                            <td>
                                                <div className="flex flex-wrap items-center gap-1.5">
                                                    <span className="inline-flex items-center gap-1.5 text-xs font-medium text-slate-700">
                                                        <Dot
                                                            tone={serverTone(s.status)}
                                                            pulse={s.status === 'offline'}
                                                        />
                                                        {t.dynamic(`status.${s.status}`, s.status)}
                                                    </span>
                                                    {s.maintenance && (
                                                        <Badge tone="violet">
                                                            <IconWrench size={11} />
                                                            {t('servers.maintenance')}
                                                        </Badge>
                                                    )}
                                                </div>
                                            </td>
                                            <td>
                                                <Meter value={s.latest?.cpu_percent} />
                                            </td>
                                            <td>
                                                <Meter value={s.latest?.mem_percent} />
                                            </td>
                                            <td>
                                                <Meter value={s.latest?.disk_percent} />
                                            </td>
                                            <td>
                                                <ServicesCell s={st} />
                                            </td>
                                            <td className="text-center">
                                                {st.open_incidents > 0 ? (
                                                    <Link href={`/servers/${s.id}?tab=incidents`}>
                                                        <Badge tone="red">{st.open_incidents}</Badge>
                                                    </Link>
                                                ) : (
                                                    <span className="text-slate-300">0</span>
                                                )}
                                            </td>
                                            <td
                                                className="text-end text-xs whitespace-nowrap text-slate-500"
                                                title={formatDateTime(s.last_seen_at)}
                                            >
                                                {formatRelative(s.last_seen_at)}
                                            </td>
                                        </tr>
                                    );
                                })}
                            </tbody>
                        </table>
                    </div>
                )}
            </Card>
        </>
    );
}
