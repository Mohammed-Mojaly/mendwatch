import { Link, router, usePoll } from '@inertiajs/react';
import { FilterChips, FilterSelect, Toolbar } from '@/components/data';
import { IconAlert, IconChevron, IconServer } from '@/components/icons';
import {
    Badge,
    Card,
    cx,
    Dot,
    EmptyState,
    IncidentStatusBadge,
    PageHeader,
    Pagination,
    severityTone,
    type Tone,
} from '@/components/ui';
import { useT } from '@/i18n';
import { formatDateTime, formatRelative, formatSeconds, secondsBetween } from '@/lib/format';
import type { Incident, Paginator } from '@/types';

interface Props {
    incidents: Paginator<Incident>;
    filters: { status: string; severity: string; server: number };
    servers: { id: number; name: string }[] | null;
}

const accent: Record<Tone, string> = {
    red: 'bg-red-500',
    amber: 'bg-amber-500',
    blue: 'bg-sky-500',
    green: 'bg-emerald-500',
    gray: 'bg-slate-300',
    brand: 'bg-brand-500',
    violet: 'bg-violet-500',
};

const SEVERITIES = ['critical', 'warning', 'info'];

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
            <PageHeader
                title={t('incidents.title')}
                description={t('incidents.intro')}
                icon={<IconAlert size={20} />}
            />

            <Card padded={false} className="animate-fade-in overflow-hidden">
                <Toolbar>
                    <FilterChips
                        label={t('common.status')}
                        value={filters.status ?? ''}
                        onChange={(status) => apply({ status })}
                        options={[
                            { value: '', label: t('common.all') },
                            { value: 'open', label: t('incident.open'), dot: 'red' },
                            { value: 'resolved', label: t('incident.resolved'), dot: 'green' },
                        ]}
                    />
                    <span className="hidden h-5 w-px bg-slate-200 sm:block" aria-hidden="true" />
                    <FilterChips
                        label={t('common.severity')}
                        value={filters.severity ?? ''}
                        onChange={(severity) => apply({ severity })}
                        options={[
                            { value: '', label: t('incidents.anySeverity') },
                            ...SEVERITIES.map((s) => ({
                                value: s,
                                label: t.dynamic(`severity.${s}`, s),
                                dot: severityTone(s),
                            })),
                        ]}
                    />
                    <div className="ms-auto flex items-center gap-2">
                        <FilterSelect
                            label={t('common.server')}
                            value={filters.server ? String(filters.server) : ''}
                            onChange={(v) => apply({ server: Number(v) || 0 })}
                        >
                            <option value="">{t('incidents.anyServer')}</option>
                            {(servers ?? []).map((s) => (
                                <option key={s.id} value={s.id}>
                                    {s.name}
                                </option>
                            ))}
                        </FilterSelect>
                        {filtered && (
                            <button
                                type="button"
                                className="btn btn-ghost btn-sm"
                                onClick={() =>
                                    router.get(
                                        '/incidents',
                                        {},
                                        { preserveState: true, preserveScroll: true, replace: true },
                                    )
                                }
                            >
                                {t('common.clear')}
                            </button>
                        )}
                    </div>
                </Toolbar>

                {rows.length === 0 ? (
                    <EmptyState
                        title={filtered ? t('incidents.emptyFiltered') : t('incidents.empty')}
                        description={filtered ? undefined : t('incidents.emptyHint')}
                        icon={<IconAlert size={22} />}
                    />
                ) : (
                    <div className="overflow-x-auto">
                        <table className="table">
                            <thead>
                                <tr>
                                    <th className="ps-6!">{t('incidents.incident')}</th>
                                    <th>{t('common.server')}</th>
                                    <th>{t('common.status')}</th>
                                    <th>{t('incidents.opened')}</th>
                                    <th className="text-end!">{t('incidents.duration')}</th>
                                    <th className="w-8">
                                        <span className="sr-only">{t('common.view')}</span>
                                    </th>
                                </tr>
                            </thead>
                            <tbody>
                                {rows.map((i) => {
                                    const open = i.status === 'open';
                                    const seconds = secondsBetween(i.opened_at, i.resolved_at);
                                    return (
                                        <tr
                                            key={i.id}
                                            className="group cursor-pointer"
                                            onClick={(e) => {
                                                if (!(e.target as HTMLElement).closest('a,button')) {
                                                    router.visit(`/incidents/${i.id}`);
                                                }
                                            }}
                                        >
                                            <td className="relative max-w-md ps-6!">
                                                <span
                                                    className={cx(
                                                        'absolute inset-y-2.5 start-0 w-1 rounded-e-full',
                                                        open ? accent[severityTone(i.severity)] : 'bg-slate-200',
                                                    )}
                                                    aria-hidden="true"
                                                />
                                                <div className="flex items-center gap-2">
                                                    <Link
                                                        href={`/incidents/${i.id}`}
                                                        className={cx(
                                                            'truncate font-medium hover:text-brand-700',
                                                            open ? 'text-slate-900' : 'text-slate-600',
                                                        )}
                                                    >
                                                        {i.title}
                                                    </Link>
                                                </div>
                                                <div className="mt-0.5 flex min-w-0 items-center gap-1.5 text-xs text-slate-500">
                                                    <span
                                                        className={cx(
                                                            'font-medium',
                                                            i.severity === 'critical'
                                                                ? 'text-red-700'
                                                                : i.severity === 'warning'
                                                                  ? 'text-amber-700'
                                                                  : 'text-sky-800',
                                                        )}
                                                    >
                                                        {t.dynamic(`severity.${i.severity}`, i.severity)}
                                                    </span>
                                                    {i.service_key && (
                                                        <>
                                                            <span className="text-slate-300">·</span>
                                                            <span className="truncate font-mono">{i.service_key}</span>
                                                        </>
                                                    )}
                                                    {(i.rule_name || i.kind === 'offline') && (
                                                        <>
                                                            <span className="text-slate-300">·</span>
                                                            <span className="truncate">
                                                                {i.kind === 'offline'
                                                                    ? t('incidents.offline')
                                                                    : i.rule_name}
                                                            </span>
                                                        </>
                                                    )}
                                                </div>
                                            </td>
                                            <td>
                                                <Link
                                                    href={`/servers/${i.server_id}`}
                                                    className="inline-flex items-center gap-1.5 text-slate-700 hover:text-brand-700"
                                                >
                                                    <IconServer size={14} className="text-slate-400" />
                                                    {i.server?.name ?? `#${i.server_id}`}
                                                </Link>
                                            </td>
                                            <td>
                                                <div className="flex flex-wrap gap-1">
                                                    <IncidentStatusBadge status={i.status} />
                                                    {open && i.heal_state === 'healing' && (
                                                        <Badge tone="blue">{t('heal.healing')}</Badge>
                                                    )}
                                                    {i.heal_state === 'failed' && (
                                                        <Badge tone="red">{t('heal.failed')}</Badge>
                                                    )}
                                                    {i.heal_state === 'recovered' && (
                                                        <Badge tone="green">{t('heal.recovered')}</Badge>
                                                    )}
                                                </div>
                                            </td>
                                            <td className="text-xs whitespace-nowrap text-slate-500">
                                                <time dateTime={i.opened_at} title={formatDateTime(i.opened_at)}>
                                                    {formatRelative(i.opened_at)}
                                                </time>
                                            </td>
                                            <td className="text-end text-xs whitespace-nowrap tabular-nums">
                                                {open ? (
                                                    <span
                                                        className="inline-flex items-center gap-1.5 font-medium text-red-700"
                                                        title={t('incidents.ongoing')}
                                                    >
                                                        <Dot tone="red" pulse />
                                                        {formatSeconds(seconds)}
                                                    </span>
                                                ) : (
                                                    <span
                                                        className="text-slate-500"
                                                        title={`${t('incidents.resolvedAt')} ${formatDateTime(i.resolved_at)}`}
                                                    >
                                                        {formatSeconds(seconds)}
                                                    </span>
                                                )}
                                            </td>
                                            <td className="pe-3! text-slate-300 group-hover:text-slate-500">
                                                <IconChevron size={16} />
                                            </td>
                                        </tr>
                                    );
                                })}
                            </tbody>
                        </table>
                    </div>
                )}
                <Pagination paginator={incidents} />
            </Card>
        </>
    );
}
