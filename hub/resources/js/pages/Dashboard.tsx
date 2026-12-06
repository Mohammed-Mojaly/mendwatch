import { Link, usePoll } from '@inertiajs/react';
import type { ReactNode } from 'react';
import { IconAlert, IconBell, IconPlus, IconServer } from '@/components/icons';
import {
    Card,
    cx,
    Dot,
    EmptyState,
    Meter,
    PageHeader,
    serverTone,
    ServerStatusBadge,
    SeverityBadge,
} from '@/components/ui';
import { useT } from '@/i18n';
import { formatRelative } from '@/lib/format';
import type { Incident, Server } from '@/types';

interface Props {
    counts: { status: string; count: number }[] | null;
    totals: { services: number; services_down: number; open_incidents: number; unhealthy_channels: number };
    incidents: Incident[] | null;
    attention: Server[] | null;
}

function Stat({
    label,
    value,
    sub,
    href,
    tone = 'neutral',
    icon,
}: {
    label: string;
    value: ReactNode;
    sub?: ReactNode;
    href: string;
    tone?: 'neutral' | 'bad' | 'good';
    icon: ReactNode;
}) {
    return (
        <Link
            href={href}
            className="card group flex items-start justify-between gap-3 p-5 transition-shadow hover:shadow-md"
        >
            <div className="min-w-0">
                <p className="text-sm font-medium text-slate-500">{label}</p>
                <p
                    className={cx(
                        'mt-1 text-3xl font-semibold tabular-nums',
                        tone === 'bad' ? 'text-red-700' : 'text-slate-900',
                    )}
                >
                    {value}
                </p>
                {sub && <div className="mt-1.5 text-xs text-slate-500">{sub}</div>}
            </div>
            <span
                className={cx(
                    'rounded-md p-2',
                    tone === 'bad'
                        ? 'bg-red-50 text-red-600'
                        : tone === 'good'
                          ? 'bg-emerald-50 text-emerald-600'
                          : 'bg-slate-100 text-slate-500',
                )}
            >
                {icon}
            </span>
        </Link>
    );
}

export default function Dashboard({ counts, totals, incidents, attention }: Props) {
    const t = useT();
    usePoll(10000);

    const byStatus = Object.fromEntries((counts ?? []).map((c) => [c.status || 'unknown', c.count]));
    const totalServers = (counts ?? []).reduce((sum, c) => sum + c.count, 0);
    const online = byStatus.online ?? 0;
    const offline = byStatus.offline ?? 0;
    const unknown = totalServers - online - offline;

    return (
        <>
            <PageHeader title={t('dash.title')} />

            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
                <Stat
                    label={t('dash.servers')}
                    value={totalServers}
                    href="/servers"
                    tone={offline > 0 ? 'bad' : totalServers > 0 ? 'good' : 'neutral'}
                    icon={<IconServer size={20} />}
                    sub={
                        <span className="flex flex-wrap gap-x-3 gap-y-1">
                            <span className="inline-flex items-center gap-1.5">
                                <Dot tone="green" /> {online} {t('status.online')}
                            </span>
                            <span className="inline-flex items-center gap-1.5">
                                <Dot tone="red" /> {offline} {t('status.offline')}
                            </span>
                            {unknown > 0 && (
                                <span className="inline-flex items-center gap-1.5">
                                    <Dot tone="gray" /> {unknown} {t('status.unknown')}
                                </span>
                            )}
                        </span>
                    }
                />
                <Stat
                    label={t('dash.services')}
                    value={totals.services}
                    href="/servers"
                    tone={totals.services_down > 0 ? 'bad' : 'neutral'}
                    icon={<IconServer size={20} />}
                    sub={
                        totals.services_down > 0
                            ? t('dash.servicesDown', { n: totals.services_down })
                            : t('dash.allServicesUp')
                    }
                />
                <Stat
                    label={t('dash.openIncidents')}
                    value={totals.open_incidents}
                    href="/incidents?status=open"
                    tone={totals.open_incidents > 0 ? 'bad' : 'good'}
                    icon={<IconAlert size={20} />}
                />
                <Stat
                    label={t('dash.unhealthyChannels')}
                    value={totals.unhealthy_channels}
                    href="/channels"
                    tone={totals.unhealthy_channels > 0 ? 'bad' : 'good'}
                    icon={<IconBell size={20} />}
                    sub={totals.unhealthy_channels === 0 ? t('dash.channelsOk') : undefined}
                />
            </div>

            <div className="mt-6 grid grid-cols-1 gap-6 xl:grid-cols-2">
                <Card
                    title={t('dash.attention')}
                    padded={false}
                    actions={
                        <Link href="/servers" className="link text-xs">
                            {t('dash.viewAll')}
                        </Link>
                    }
                >
                    {totalServers === 0 ? (
                        <EmptyState title={t('dash.noServers')}>
                            <Link href="/enrollments/create" className="btn btn-primary mt-2">
                                <IconPlus size={16} />
                                {t('dash.addFirst')}
                            </Link>
                        </EmptyState>
                    ) : (attention ?? []).length === 0 ? (
                        <EmptyState title={t('dash.attentionEmpty')} />
                    ) : (
                        <ul className="divide-y divide-slate-100">
                            {(attention ?? []).map((s) => (
                                <li key={s.id}>
                                    <Link
                                        href={`/servers/${s.id}`}
                                        className="flex items-center gap-4 px-5 py-3 hover:bg-slate-50"
                                    >
                                        <Dot tone={serverTone(s.status)} pulse={s.status === 'offline'} />
                                        <div className="min-w-0 flex-1">
                                            <p className="truncate text-sm font-medium text-slate-900">{s.name}</p>
                                            <p className="truncate text-xs text-slate-500" dir="ltr">
                                                {s.hostname}
                                            </p>
                                        </div>
                                        <div className="hidden sm:block">
                                            <Meter value={s.latest?.cpu_percent} label={t('servers.cpu')} />
                                        </div>
                                        <ServerStatusBadge status={s.status} />
                                    </Link>
                                </li>
                            ))}
                        </ul>
                    )}
                </Card>

                <Card
                    title={t('dash.openIncidents')}
                    padded={false}
                    actions={
                        <Link href="/incidents?status=open" className="link text-xs">
                            {t('dash.viewAll')}
                        </Link>
                    }
                >
                    {(incidents ?? []).length === 0 ? (
                        <EmptyState title={t('dash.incidentsEmpty')} />
                    ) : (
                        <ul className="divide-y divide-slate-100">
                            {(incidents ?? []).map((i) => (
                                <li key={i.id}>
                                    <Link
                                        href={`/incidents/${i.id}`}
                                        className="flex items-center gap-4 px-5 py-3 hover:bg-slate-50"
                                    >
                                        <SeverityBadge severity={i.severity} />
                                        <div className="min-w-0 flex-1">
                                            <p className="truncate text-sm font-medium text-slate-900">{i.title}</p>
                                            <p className="truncate text-xs text-slate-500">
                                                {i.server?.name ?? `#${i.server_id}`}
                                                {i.service_key ? ` · ${i.service_key}` : ''}
                                            </p>
                                        </div>
                                        <span className="text-xs whitespace-nowrap text-slate-500">
                                            {formatRelative(i.last_event_at, t.locale)}
                                        </span>
                                    </Link>
                                </li>
                            ))}
                        </ul>
                    )}
                </Card>
            </div>
        </>
    );
}
