import { Link, router, usePoll } from '@inertiajs/react';
import { IconAlert } from '@/components/icons';
import { Badge, Card, EmptyState, IncidentStatusBadge, PageHeader, Pagination, SeverityBadge } from '@/components/ui';
import { useT } from '@/i18n';
import { formatDateTime, formatRelative, formatSeconds, secondsBetween } from '@/lib/format';
import type { Incident, Paginator } from '@/types';

interface Props {
    incidents: Paginator<Incident>;
    filters: { status: string; severity: string; server: number };
    servers: { id: number; name: string }[] | null;
}

export default function IncidentsIndex({ incidents, filters, servers }: Props) {
    const t = useT();
    usePoll(10000);

    const apply = (next: Partial<Props['filters']>) => {
        const merged = { ...filters, ...next };
        const query: Record<string, string> = {};
        if (merged.status) query.status = merged.status;
        if (merged.severity) query.severity = merged.severity;
        if (merged.server) query.server = String(merged.server);
        router.get('/incidents', query, { preserveState: true, preserveScroll: true, replace: true });
    };
    const filtered = Boolean(filters.status || filters.severity || filters.server);
    const rows = incidents.data ?? [];

    return (
        <>
            <PageHeader title={t('incidents.title')} />

            <div className="mb-4 flex flex-wrap items-center gap-3">
                <select
                    className="input w-auto"
                    value={filters.status ?? ''}
                    onChange={(e) => apply({ status: e.target.value })}
                    aria-label={t('common.status')}
                >
                    <option value="">{t('incidents.anyStatus')}</option>
                    <option value="open">{t('incident.open')}</option>
                    <option value="resolved">{t('incident.resolved')}</option>
                </select>
                <select
                    className="input w-auto"
                    value={filters.severity ?? ''}
                    onChange={(e) => apply({ severity: e.target.value })}
                    aria-label={t('common.severity')}
                >
                    <option value="">{t('incidents.anySeverity')}</option>
                    {['critical', 'warning', 'info'].map((s) => (
                        <option key={s} value={s}>
                            {t.dynamic(`severity.${s}`, s)}
                        </option>
                    ))}
                </select>
                <select
                    className="input w-auto"
                    value={filters.server || ''}
                    onChange={(e) => apply({ server: Number(e.target.value) || 0 })}
                    aria-label={t('common.server')}
                >
                    <option value="">{t('incidents.anyServer')}</option>
                    {(servers ?? []).map((s) => (
                        <option key={s.id} value={s.id}>
                            {s.name}
                        </option>
                    ))}
                </select>
                {filtered && (
                    <button
                        type="button"
                        className="btn btn-ghost btn-sm"
                        onClick={() => router.get('/incidents', {}, { preserveState: true, replace: true })}
                    >
                        {t('common.clear')}
                    </button>
                )}
            </div>

            <Card padded={false}>
                {rows.length === 0 ? (
                    <EmptyState
                        title={filtered ? t('incidents.emptyFiltered') : t('incidents.empty')}
                        icon={<IconAlert size={36} />}
                    />
                ) : (
                    <div className="overflow-x-auto">
                        <table className="table">
                            <thead>
                                <tr>
                                    <th>{t('common.severity')}</th>
                                    <th>{t('incidents.title')}</th>
                                    <th>{t('common.server')}</th>
                                    <th>{t('common.status')}</th>
                                    <th>{t('incidents.opened')}</th>
                                    <th>{t('incidents.duration')}</th>
                                </tr>
                            </thead>
                            <tbody>
                                {rows.map((i) => (
                                    <tr key={i.id} className="hover:bg-slate-50">
                                        <td>
                                            <SeverityBadge severity={i.severity} />
                                        </td>
                                        <td className="max-w-md">
                                            <Link
                                                href={`/incidents/${i.id}`}
                                                className="font-medium text-slate-900 hover:text-brand-700"
                                            >
                                                {i.title}
                                            </Link>
                                            <div className="truncate text-xs text-slate-500">
                                                {i.service_key && <span className="font-mono">{i.service_key}</span>}
                                                {i.service_key && i.rule_name && ' · '}
                                                {i.rule_name}
                                            </div>
                                        </td>
                                        <td>
                                            {i.server ? (
                                                <Link
                                                    href={`/servers/${i.server_id}`}
                                                    className="text-slate-700 hover:text-brand-700"
                                                >
                                                    {i.server.name}
                                                </Link>
                                            ) : (
                                                `#${i.server_id}`
                                            )}
                                        </td>
                                        <td>
                                            <div className="flex flex-wrap gap-1">
                                                <IncidentStatusBadge status={i.status} />
                                                {i.status === 'open' && i.heal_state === 'healing' && (
                                                    <Badge tone="blue">{t('heal.healing')}</Badge>
                                                )}
                                                {i.heal_state === 'failed' && (
                                                    <Badge tone="red">{t('heal.failed')}</Badge>
                                                )}
                                            </div>
                                        </td>
                                        <td
                                            className="text-xs whitespace-nowrap text-slate-500"
                                            title={formatDateTime(i.opened_at, t.locale)}
                                        >
                                            {formatRelative(i.opened_at, t.locale)}
                                        </td>
                                        <td className="text-xs whitespace-nowrap text-slate-500 tabular-nums">
                                            {formatSeconds(secondsBetween(i.opened_at, i.resolved_at))}
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </div>
                )}
                <Pagination paginator={incidents} />
            </Card>
        </>
    );
}
