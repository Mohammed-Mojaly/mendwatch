import { Link, router, usePoll } from '@inertiajs/react';
import { useEffect, useRef, useState } from 'react';
import { IconPlus, IconSearch, IconServer, IconWrench } from '@/components/icons';
import { Badge, Card, EmptyState, Meter, PageHeader, ServerStatusBadge } from '@/components/ui';
import { useT } from '@/i18n';
import { formatRelative } from '@/lib/format';
import type { Server, ServerGroup } from '@/types';

interface Props {
    servers: Server[] | null;
    groups: ServerGroup[] | null;
    filters: { search: string; status: string; group: number };
}

export default function ServersIndex({ servers, groups, filters }: Props) {
    const t = useT();
    usePoll(10000);
    const [search, setSearch] = useState(filters.search ?? '');
    const timer = useRef<ReturnType<typeof setTimeout>>(undefined);

    const apply = (next: Partial<Props['filters']>) => {
        const merged = { ...filters, search, ...next };
        const query: Record<string, string> = {};
        if (merged.search) query.search = merged.search;
        if (merged.status) query.status = merged.status;
        if (merged.group) query.group = String(merged.group);
        router.get('/servers', query, { preserveState: true, preserveScroll: true, replace: true });
    };

    useEffect(() => () => clearTimeout(timer.current), []);

    const onSearch = (value: string) => {
        setSearch(value);
        clearTimeout(timer.current);
        timer.current = setTimeout(() => apply({ search: value }), 300);
    };

    const list = servers ?? [];
    const filtered = Boolean(filters.search || filters.status || filters.group);

    return (
        <>
            <PageHeader
                title={t('servers.title')}
                actions={
                    <Link href="/enrollments/create" className="btn btn-primary">
                        <IconPlus size={16} />
                        {t('servers.add')}
                    </Link>
                }
            />

            <div className="mb-4 flex flex-wrap items-center gap-3">
                <div className="relative w-full sm:w-72">
                    <span className="pointer-events-none absolute inset-y-0 start-3 flex items-center text-slate-400">
                        <IconSearch size={16} />
                    </span>
                    <input
                        type="search"
                        className="input ps-9"
                        placeholder={t('servers.searchPlaceholder')}
                        value={search}
                        onChange={(e) => onSearch(e.target.value)}
                        aria-label={t('common.search')}
                    />
                </div>
                <select
                    className="input w-auto"
                    value={filters.status ?? ''}
                    onChange={(e) => apply({ status: e.target.value })}
                    aria-label={t('common.status')}
                >
                    <option value="">{t('servers.anyStatus')}</option>
                    <option value="online">{t('status.online')}</option>
                    <option value="offline">{t('status.offline')}</option>
                    <option value="unknown">{t('status.unknown')}</option>
                </select>
                <select
                    className="input w-auto"
                    value={filters.group || ''}
                    onChange={(e) => apply({ group: Number(e.target.value) || 0 })}
                    aria-label={t('servers.groups')}
                >
                    <option value="">{t('servers.anyGroup')}</option>
                    {(groups ?? []).map((g) => (
                        <option key={g.id} value={g.id}>
                            {g.name}
                        </option>
                    ))}
                </select>
                {filtered && (
                    <button
                        type="button"
                        className="btn btn-ghost btn-sm"
                        onClick={() => {
                            setSearch('');
                            router.get('/servers', {}, { preserveState: true, replace: true });
                        }}
                    >
                        {t('common.clear')}
                    </button>
                )}
            </div>

            <Card padded={false}>
                {list.length === 0 ? (
                    <EmptyState
                        title={filtered ? t('servers.emptyFiltered') : t('servers.empty')}
                        icon={<IconServer size={36} />}
                    >
                        {!filtered && (
                            <Link href="/enrollments/create" className="btn btn-primary mt-2">
                                <IconPlus size={16} />
                                {t('servers.add')}
                            </Link>
                        )}
                    </EmptyState>
                ) : (
                    <div className="overflow-x-auto">
                        <table className="table">
                            <thead>
                                <tr>
                                    <th>{t('common.name')}</th>
                                    <th>{t('common.status')}</th>
                                    <th>{t('servers.cpu')}</th>
                                    <th>{t('servers.memory')}</th>
                                    <th>{t('servers.disk')}</th>
                                    <th>{t('servers.groups')}</th>
                                    <th>{t('servers.lastSeen')}</th>
                                </tr>
                            </thead>
                            <tbody>
                                {list.map((s) => (
                                    <tr key={s.id} className="hover:bg-slate-50">
                                        <td>
                                            <Link
                                                href={`/servers/${s.id}`}
                                                className="font-medium text-slate-900 hover:text-brand-700"
                                            >
                                                {s.name}
                                            </Link>
                                            <div className="text-xs text-slate-500" dir="ltr">
                                                <span className="inline-block">{s.hostname || '—'}</span>
                                                {s.os_pretty && (
                                                    <span className="ms-2 text-slate-400">{s.os_pretty}</span>
                                                )}
                                            </div>
                                        </td>
                                        <td>
                                            <div className="flex flex-wrap items-center gap-1.5">
                                                <ServerStatusBadge status={s.status} />
                                                {s.maintenance && (
                                                    <Badge tone="violet">
                                                        <IconWrench size={12} />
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
                                            <div className="flex flex-wrap gap-1">
                                                {(s.groups ?? []).map((g) => (
                                                    <Badge key={g.id}>{g.name}</Badge>
                                                ))}
                                            </div>
                                        </td>
                                        <td className="text-xs whitespace-nowrap text-slate-500">
                                            {formatRelative(s.last_seen_at, t.locale)}
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </div>
                )}
            </Card>
        </>
    );
}
