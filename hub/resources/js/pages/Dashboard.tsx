import { Head, Link, usePage, usePoll } from '@inertiajs/react';
import type { ReactNode } from 'react';
import { Ring } from '@/components/data';
import {
    IconAlert,
    IconArrowRight,
    IconBell,
    IconCheck,
    IconCpu,
    IconPlus,
    IconRefresh,
    IconRules,
    IconServer,
    IconWrench,
} from '@/components/icons';
import { Card, cx, Dot, EmptyState, Meter, serverTone, SeverityBadge, severityTone } from '@/components/ui';
import { useT } from '@/i18n';
import { formatRelative } from '@/lib/format';
import type { Incident, Server } from '@/types';

interface Totals {
    services: number;
    services_down: number;
    open_incidents: number;
    open_critical: number;
    unhealthy_channels: number;
    channels: number;
    rules: number;
    repairs_24h: number;
}

interface Props {
    counts: { status: string; count: number }[] | null;
    totals: Totals;
    incidents: Incident[] | null;
    attention: Server[] | null;
    fleet: Server[] | null;
}

function Tile({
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
        <Link href={href} className="card card-link group relative overflow-hidden p-5">
            <div className="flex items-start justify-between gap-3">
                <p className="text-sm font-medium text-slate-500">{label}</p>
                <span
                    className={cx(
                        'flex size-8 items-center justify-center rounded-lg',
                        tone === 'bad'
                            ? 'bg-red-50 text-red-600'
                            : tone === 'good'
                              ? 'bg-emerald-50 text-emerald-600'
                              : 'bg-slate-100 text-slate-500',
                    )}
                >
                    {icon}
                </span>
            </div>
            <p
                className={cx(
                    'mt-2 text-3xl font-semibold tracking-tight tabular-nums',
                    tone === 'bad' ? 'text-red-700' : 'text-slate-900',
                )}
            >
                {value}
            </p>
            {sub && <div className="mt-1.5 text-xs text-slate-500">{sub}</div>}
            <span className="absolute end-4 bottom-4 text-slate-300 opacity-0 transition-opacity group-hover:opacity-100">
                <IconArrowRight size={16} />
            </span>
        </Link>
    );
}

function Health({ total, online, issues, totals }: { total: number; online: number; issues: number; totals: Totals }) {
    const t = useT();
    const user = usePage().props.auth.user;
    const pct = total > 0 ? (online / total) * 100 : null;
    const ok = total > 0 && issues === 0;
    const hour = new Date().getHours();
    const greeting = hour < 12 ? t('dash.morning') : hour < 18 ? t('dash.afternoon') : t('dash.evening');
    return (
        <div
            className={cx(
                'card relative mb-6 animate-fade-in overflow-hidden',
                ok
                    ? 'bg-gradient-to-br from-emerald-50 via-white to-white'
                    : issues > 0
                      ? 'bg-gradient-to-br from-red-50 via-white to-white'
                      : '',
            )}
        >
            <div
                aria-hidden="true"
                className="pointer-events-none absolute -end-16 -top-20 size-72 rounded-full bg-brand-500/10 blur-3xl"
            />
            <div className="relative flex flex-wrap items-center gap-6 p-6">
                <Ring
                    value={pct}
                    size={88}
                    stroke={8}
                    color={pct === null ? undefined : pct >= 100 ? '#10b981' : pct >= 80 ? '#f59e0b' : '#ef4444'}
                >
                    <div className="text-center">
                        <p className="text-lg leading-none font-semibold text-slate-900 tabular-nums">
                            {pct === null ? '—' : `${Math.round(pct)}%`}
                        </p>
                        <p className="mt-0.5 text-[10px] text-slate-500">{t('status.online')}</p>
                    </div>
                </Ring>
                <div className="min-w-0 flex-1">
                    <p className="text-sm text-slate-500">
                        {greeting}
                        {user ? `, ${user.name.split(' ')[0]}` : ''}
                    </p>
                    <h1 className="mt-0.5 text-2xl font-semibold tracking-tight text-slate-900">
                        {total === 0
                            ? t('dash.welcome')
                            : ok
                              ? t('dash.allGood')
                              : t(issues === 1 ? 'dash.issuesOne' : 'dash.issues', { n: issues })}
                    </h1>
                    <p className="mt-1 text-sm text-slate-500">
                        {total === 0
                            ? t('dash.welcomeHint')
                            : t('dash.summary', { servers: total, services: totals.services, rules: totals.rules })}
                    </p>
                </div>
                <div className="flex flex-wrap gap-6 text-sm">
                    <div>
                        <p className="text-xs text-slate-500">{t('dash.repairs24h')}</p>
                        <p className="mt-0.5 flex items-center gap-1.5 text-xl font-semibold text-slate-900 tabular-nums">
                            <IconRefresh size={16} />
                            {totals.repairs_24h}
                        </p>
                    </div>
                    <div>
                        <p className="text-xs text-slate-500">{t('dash.channels')}</p>
                        <p className="mt-0.5 flex items-center gap-1.5 text-xl font-semibold text-slate-900 tabular-nums">
                            <IconBell size={16} />
                            {totals.channels}
                        </p>
                    </div>
                </div>
            </div>
        </div>
    );
}

function Fleet({ servers }: { servers: Server[] }) {
    const t = useT();
    if (servers.length === 0) return null;
    return (
        <Card
            title={t('dash.fleet')}
            description={t('dash.fleetHint')}
            actions={
                <span className="flex items-center gap-3 text-xs text-slate-500">
                    <span className="inline-flex items-center gap-1.5">
                        <Dot tone="green" /> {t('status.online')}
                    </span>
                    <span className="inline-flex items-center gap-1.5">
                        <Dot tone="red" /> {t('status.offline')}
                    </span>
                    <span className="inline-flex items-center gap-1.5">
                        <Dot tone="violet" /> {t('servers.maintenance')}
                    </span>
                </span>
            }
            className="mb-6"
        >
            <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 2xl:grid-cols-8">
                {servers.map((s) => {
                    const tone = s.maintenance ? 'violet' : serverTone(s.status);
                    const cpu = s.latest?.cpu_percent;
                    return (
                        <Link
                            key={s.id}
                            href={`/servers/${s.id}`}
                            title={`${s.name} · ${t.dynamic(`status.${s.status}`, s.status)}`}
                            className={cx(
                                'group rounded-lg border px-3 py-2.5 transition-all hover:-translate-y-px hover:shadow-sm',
                                tone === 'red'
                                    ? 'border-red-200 bg-red-50'
                                    : tone === 'violet'
                                      ? 'border-violet-200 bg-violet-50'
                                      : 'border-slate-200 bg-white hover:border-slate-300',
                            )}
                        >
                            <div className="flex items-center gap-2">
                                <Dot tone={tone} pulse={s.status === 'offline'} />
                                <span className="truncate text-xs font-medium text-slate-800">{s.name}</span>
                            </div>
                            <div className="mt-2 flex items-center gap-2 text-[10px] text-slate-500 tabular-nums">
                                <span className="h-1 flex-1 overflow-hidden rounded-full bg-slate-200/70">
                                    <span
                                        className={cx(
                                            'block h-full rounded-full',
                                            (cpu ?? 0) >= 90
                                                ? 'bg-red-500'
                                                : (cpu ?? 0) >= 75
                                                  ? 'bg-amber-500'
                                                  : 'bg-brand-500',
                                        )}
                                        style={{ width: `${Math.min(100, cpu ?? 0)}%` }}
                                    />
                                </span>
                                {cpu === undefined || cpu === null ? '—' : `${Math.round(cpu)}%`}
                            </div>
                        </Link>
                    );
                })}
            </div>
        </Card>
    );
}

export default function Dashboard({ counts, totals, incidents, attention, fleet }: Props) {
    const t = useT();
    usePoll(10000);

    const byStatus = Object.fromEntries((counts ?? []).map((c) => [c.status || 'unknown', c.count]));
    const totalServers = (counts ?? []).reduce((sum, c) => sum + c.count, 0);
    const online = byStatus.online ?? 0;
    const offline = byStatus.offline ?? 0;
    const issues = (attention ?? []).length;

    return (
        <>
            <Head title={t('dash.title')} />
            <Health total={totalServers} online={online} issues={issues} totals={totals} />

            {totalServers === 0 ? (
                <Card>
                    <EmptyState
                        title={t('dash.noServers')}
                        description={t('servers.emptyHint')}
                        icon={<IconServer size={22} />}
                    >
                        <Link href="/enrollments/create" className="btn btn-primary mt-2">
                            <IconPlus size={16} />
                            {t('dash.addFirst')}
                        </Link>
                    </EmptyState>
                </Card>
            ) : (
                <>
                    <div className="mb-6 grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
                        <Tile
                            label={t('dash.servers')}
                            value={totalServers}
                            href="/servers"
                            tone={offline > 0 ? 'bad' : 'good'}
                            icon={<IconServer size={17} />}
                            sub={
                                <span className="flex flex-wrap gap-x-3 gap-y-1">
                                    <span className="inline-flex items-center gap-1.5">
                                        <Dot tone="green" /> {online} {t('status.online')}
                                    </span>
                                    <span className="inline-flex items-center gap-1.5">
                                        <Dot tone="red" /> {offline} {t('status.offline')}
                                    </span>
                                </span>
                            }
                        />
                        <Tile
                            label={t('dash.services')}
                            value={totals.services}
                            href="/servers"
                            tone={totals.services_down > 0 ? 'bad' : 'good'}
                            icon={<IconCpu size={17} />}
                            sub={
                                totals.services_down > 0
                                    ? t('dash.servicesDown', { n: totals.services_down })
                                    : t('dash.allServicesUp')
                            }
                        />
                        <Tile
                            label={t('dash.openIncidents')}
                            value={totals.open_incidents}
                            href="/incidents?status=open"
                            tone={totals.open_incidents > 0 ? 'bad' : 'good'}
                            icon={<IconAlert size={17} />}
                            sub={
                                totals.open_incidents > 0
                                    ? t('dash.criticalOpen', { n: totals.open_critical })
                                    : t('dash.incidentsEmpty')
                            }
                        />
                        <Tile
                            label={t('dash.rulesActive')}
                            value={totals.rules}
                            href="/rules"
                            tone="neutral"
                            icon={<IconRules size={17} />}
                            sub={
                                totals.unhealthy_channels > 0 ? (
                                    <span className="font-medium text-red-700">
                                        {t('dash.channelsFailing', { n: totals.unhealthy_channels })}
                                    </span>
                                ) : (
                                    t('dash.channelsOk')
                                )
                            }
                        />
                    </div>

                    <Fleet servers={fleet ?? []} />

                    <div className="grid grid-cols-1 gap-6 xl:grid-cols-2">
                        <Card
                            title={t('dash.attention')}
                            padded={false}
                            actions={
                                <Link href="/servers" className="link text-xs">
                                    {t('dash.viewAll')}
                                </Link>
                            }
                        >
                            {(attention ?? []).length === 0 ? (
                                <EmptyState title={t('dash.attentionEmpty')} icon={<IconCheck size={22} />} />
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
                                                    <p className="truncate text-sm font-medium text-slate-900">
                                                        {s.name}
                                                    </p>
                                                    <p className="truncate text-xs text-slate-500">{s.hostname}</p>
                                                </div>
                                                {s.maintenance && (
                                                    <span className="text-violet-600" title={t('servers.maintenance')}>
                                                        <IconWrench size={14} />
                                                    </span>
                                                )}
                                                <div className="hidden sm:block">
                                                    <Meter value={s.latest?.cpu_percent} label={t('servers.cpu')} />
                                                </div>
                                                <span className="text-xs font-medium text-slate-600">
                                                    {t.dynamic(`status.${s.status}`, s.status)}
                                                </span>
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
                                <EmptyState title={t('dash.incidentsEmpty')} icon={<IconCheck size={22} />} />
                            ) : (
                                <ul className="divide-y divide-slate-100">
                                    {(incidents ?? []).map((i) => (
                                        <li key={i.id}>
                                            <Link
                                                href={`/incidents/${i.id}`}
                                                className="flex items-center gap-4 px-5 py-3 hover:bg-slate-50"
                                            >
                                                <Dot
                                                    tone={severityTone(i.severity)}
                                                    pulse={i.severity === 'critical'}
                                                />
                                                <div className="min-w-0 flex-1">
                                                    <p className="truncate text-sm font-medium text-slate-900">
                                                        {i.title}
                                                    </p>
                                                    <p className="truncate text-xs text-slate-500">
                                                        {i.server?.name ?? `#${i.server_id}`}
                                                        {i.service_key ? ` · ${i.service_key}` : ''}
                                                    </p>
                                                </div>
                                                <SeverityBadge severity={i.severity} />
                                                <span className="w-20 text-end text-xs whitespace-nowrap text-slate-500">
                                                    {formatRelative(i.last_event_at)}
                                                </span>
                                            </Link>
                                        </li>
                                    ))}
                                </ul>
                            )}
                        </Card>
                    </div>
                </>
            )}
        </>
    );
}
