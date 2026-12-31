import { Link, router, usePoll } from '@inertiajs/react';
import { type ComponentType, type ReactNode, useEffect } from 'react';
import {
    IconActivity,
    IconAlert,
    IconArrowRight,
    IconBell,
    IconCheck,
    IconClock,
    IconRules,
    IconServer,
    IconShield,
    IconTerminal,
    IconWrench,
    IconX,
} from '@/components/icons';
import {
    Badge,
    Card,
    ConfirmButton,
    cx,
    EmptyState,
    IncidentStatusBadge,
    PageHeader,
    ServerStatusBadge,
    SeverityBadge,
    severityTone,
    type Tone,
} from '@/components/ui';
import { useT } from '@/i18n';
import { PROCESS_METRICS, ProcessList, sortsByCpu } from '@/components/ProcessList';
import { ChannelTypeIcon } from '@/lib/channel';
import { formatDateTime, formatRelative, formatSeconds, secondsBetween } from '@/lib/format';
import type { Incident, IncidentEvent, IncidentProcesses } from '@/types';

interface Delivery {
    id: number;
    notification_channel_id: number;
    event: string;
    recipient: string;
    status: string;
    attempts: number;
    error: string;
    subject: string;
    sent_at: string | null;
    created_at: string;
    channel_name: string;
    channel_type: string;
}

interface Props {
    incident: Incident;
    events: IncidentEvent[] | null;
    deliveries: Delivery[] | null;
    processes: IncidentProcesses | null;
}

type IconC = ComponentType<{ size?: number }>;

function eventStyle(kind: string): { tone: Tone; icon: IconC } {
    if (kind === 'heal_attempt' || kind === 'attempt') return { tone: 'blue', icon: IconWrench };
    if (kind === 'notified') return { tone: 'brand', icon: IconActivity };
    if (kind === 'command_result') return { tone: 'violet', icon: IconTerminal };
    if (kind.includes('failed') || kind === 'check_error') return { tone: 'red', icon: IconX };
    if (kind === 'rule_fired' || kind === 'opened' || kind === 'fired') return { tone: 'red', icon: IconAlert };
    if (kind.includes('succeeded') || kind.includes('recovered') || kind === 'resolved') {
        return { tone: 'green', icon: IconCheck };
    }
    return { tone: 'gray', icon: IconActivity };
}

const markerClasses: Record<Tone, string> = {
    red: 'bg-red-50 text-red-700 ring-red-600/25',
    green: 'bg-emerald-50 text-emerald-800 ring-emerald-600/25',
    blue: 'bg-sky-50 text-sky-800 ring-sky-600/25',
    amber: 'bg-amber-50 text-amber-800 ring-amber-600/25',
    violet: 'bg-violet-50 text-violet-800 ring-violet-600/25',
    brand: 'bg-brand-50 text-brand-800 ring-brand-600/25',
    gray: 'bg-slate-100 text-slate-600 ring-slate-500/20',
};

const severityStripe: Record<Tone, string> = {
    red: 'from-red-500/80',
    amber: 'from-amber-500/80',
    blue: 'from-sky-500/80',
    green: 'from-emerald-500/80',
    gray: 'from-slate-400/80',
    brand: 'from-brand-500/80',
    violet: 'from-violet-500/80',
};

/** The packages to update that a security event names, one line each. */
function securityLines(ev: IncidentEvent): string[] {
    const lines = (ev.data?.security as { lines?: unknown } | undefined)?.lines;
    return Array.isArray(lines) ? lines.filter((l): l is string => typeof l === 'string') : [];
}

/** Shows the small scalar fields of an event's data without dumping nested objects. */
function EventData({ data }: { data: Record<string, unknown> | null }) {
    if (!data) return null;
    const entries = Object.entries(data).filter(
        ([, v]) => v !== null && v !== '' && (typeof v !== 'object' || Array.isArray(v)),
    );
    if (entries.length === 0) return null;
    return (
        <div className="mt-2 flex flex-wrap gap-1.5">
            {entries.map(([k, v]) => (
                <span
                    key={k}
                    className="inline-flex max-w-full items-center rounded-md bg-slate-50 px-1.5 py-0.5 text-[11px] ring-1 ring-slate-200 ring-inset"
                >
                    <span className="text-slate-400">{k}</span>
                    <span className="mx-1 text-slate-400">=</span>
                    <span className="truncate font-mono text-slate-700">
                        {Array.isArray(v) ? v.join(',') : String(v)}
                    </span>
                </span>
            ))}
        </div>
    );
}

function Stat({ icon: Icon, label, value, tone }: { icon: IconC; label: string; value: ReactNode; tone?: string }) {
    return (
        <div className="flex items-center gap-3 px-4 py-3">
            <span className="flex size-8 shrink-0 items-center justify-center rounded-lg bg-slate-100 text-slate-500">
                <Icon size={16} />
            </span>
            <div className="min-w-0">
                <p className="eyebrow">{label}</p>
                <p className={cx('truncate text-sm font-semibold tabular-nums', tone ?? 'text-slate-900')}>{value}</p>
            </div>
        </div>
    );
}

function Row({ label, children }: { label: string; children: ReactNode }) {
    return (
        <div className="flex items-start justify-between gap-4 py-2.5 text-sm">
            <dt className="shrink-0 text-slate-500">{label}</dt>
            <dd className="min-w-0 text-end text-slate-800">{children}</dd>
        </div>
    );
}

function healTone(state: string): Tone {
    return state === 'failed' ? 'red' : state === 'recovered' ? 'green' : 'blue';
}

export default function IncidentShow({ incident, events, deliveries, processes }: Props) {
    const t = useT();
    const open = incident.status === 'open';
    const { start, stop, polling } = usePoll(10000, {}, { autoStart: open });
    useEffect(() => {
        if (open && !polling) {
            start();
        } else if (!open && polling) {
            stop();
        }
    }, [open, polling, start, stop]);

    const act = (action: string) =>
        router.post('/incident-actions', { action, ids: [incident.id] }, { preserveScroll: true });
    const list = events ?? [];
    const sent = deliveries ?? [];
    const opened = incident.opened_at;
    const duration = formatSeconds(secondsBetween(opened, incident.resolved_at));
    const delivered = sent.filter((d) => d.status === 'sent').length;
    const sevTone = severityTone(incident.severity);
    const metric = list.map((e) => e.data?.metric).find((m): m is string => typeof m === 'string');
    const explainable = metric !== undefined && PROCESS_METRICS.includes(metric);

    return (
        <>
            <PageHeader
                title={incident.title}
                back={{ href: '/incidents', label: t('nav.incidents') }}
                description={incident.summary || undefined}
                icon={<IconAlert size={20} />}
                actions={
                    open && (
                        <>
                            <button
                                type="button"
                                className="btn btn-secondary"
                                title={incident.ignored_at ? undefined : t('incidents.ignoreHint')}
                                onClick={() => act(incident.ignored_at ? 'unignore' : 'ignore')}
                            >
                                {incident.ignored_at ? t('incidents.unignore') : t('incidents.ignore')}
                            </button>
                            <ConfirmButton
                                danger={false}
                                title={t('incidents.fixedTitle')}
                                message={t('incidents.fixedHint')}
                                confirmLabel={t('incidents.markFixed')}
                                onConfirm={() => act('resolve')}
                            >
                                <IconCheck size={16} />
                                {t('incidents.markFixed')}
                            </ConfirmButton>
                        </>
                    )
                }
            >
                <div className="mt-3 flex flex-wrap items-center gap-2">
                    <SeverityBadge severity={incident.severity} />
                    <IncidentStatusBadge status={incident.status} ignored={Boolean(incident.ignored_at)} />
                    {incident.heal_state && (
                        <Badge tone={healTone(incident.heal_state)}>
                            {t.dynamic(`heal.${incident.heal_state}`, incident.heal_state)}
                        </Badge>
                    )}
                    <span className="text-xs text-slate-500">
                        {t('incidents.openedOn', {
                            time: formatRelative(opened),
                            server: incident.server?.name ?? `#${incident.server_id}`,
                        })}
                    </span>
                </div>
            </PageHeader>

            <div className="card relative mb-6 grid animate-fade-in grid-cols-2 divide-slate-100 overflow-hidden md:grid-cols-4 md:divide-x">
                <span
                    className={cx(
                        'absolute inset-x-0 top-0 h-0.5 bg-gradient-to-r to-transparent',
                        severityStripe[open ? sevTone : 'green'],
                    )}
                    aria-hidden="true"
                />
                <Stat
                    icon={IconClock}
                    label={open ? t('incidents.ongoing') : t('incidents.duration')}
                    value={duration}
                    tone={open ? 'text-red-700' : undefined}
                />
                <Stat icon={IconWrench} label={t('incidents.attempts')} value={incident.attempts} />
                <Stat icon={IconActivity} label={t('incidents.events')} value={list.length} />
                <Stat
                    icon={IconBell}
                    label={t('incidents.deliveries')}
                    value={sent.length === 0 ? '0' : t('incidents.sentOf', { n: delivered, total: sent.length })}
                />
            </div>

            <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
                <div className="min-w-0 space-y-6 lg:col-span-2">
                    {incident.kind === 'security' && (
                        <Link
                            href={`/security?server=${incident.server_id}`}
                            className="card card-link flex items-center gap-3 px-5 py-4 text-sm"
                        >
                            <span className="text-slate-500">
                                <IconShield size={18} />
                            </span>
                            <span className="flex-1 font-medium text-slate-800">{t('security.openReport')}</span>
                            <IconArrowRight size={14} className="text-slate-400" />
                        </Link>
                    )}
                    {processes && processes.items.length > 0 ? (
                        <Card
                            title={t('proc.cause')}
                            description={t('proc.causeHint', { time: formatDateTime(processes.at) })}
                            padded={false}
                        >
                            <ProcessList
                                items={processes.items}
                                serverId={incident.server_id}
                                memTotal={incident.server?.latest?.mem_total_bytes}
                                byCpu={sortsByCpu(processes.metric)}
                            />
                        </Card>
                    ) : (
                        explainable && (
                            <Card title={t('proc.cause')}>
                                <p className="text-sm text-slate-500">{t('proc.noneRecorded')}</p>
                            </Card>
                        )
                    )}

                    <Card title={t('incidents.timeline')}>
                        {list.length === 0 ? (
                            <p className="text-sm text-slate-500">{t('incidents.noEvents')}</p>
                        ) : (
                            <ol className="relative">
                                {list.map((ev, idx) => {
                                    const { tone, icon: Icon } = eventStyle(ev.kind);
                                    const offset = secondsBetween(opened, ev.at);
                                    const last = idx === list.length - 1;
                                    return (
                                        <li key={ev.id} className="relative flex gap-4 pb-6 last:pb-0">
                                            {!last && (
                                                <span
                                                    className="absolute start-[13px] top-8 bottom-1 w-px bg-slate-200"
                                                    aria-hidden="true"
                                                />
                                            )}
                                            <span
                                                className={cx(
                                                    'relative z-10 flex size-7 shrink-0 items-center justify-center rounded-full ring-1 ring-inset',
                                                    markerClasses[tone],
                                                )}
                                                aria-hidden="true"
                                            >
                                                <Icon size={14} />
                                            </span>
                                            <div className="min-w-0 flex-1 pt-0.5">
                                                <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-0.5">
                                                    <p className="text-sm font-medium text-slate-900">
                                                        {t.dynamic(`event.${ev.kind}`, ev.kind)}
                                                    </p>
                                                    <p className="flex items-baseline gap-2 text-xs text-slate-500 tabular-nums">
                                                        {offset !== null && offset >= 1 && (
                                                            <span className="text-slate-400">
                                                                +{formatSeconds(offset)}
                                                            </span>
                                                        )}
                                                        <time dateTime={ev.at} title={formatRelative(ev.at)}>
                                                            {formatDateTime(ev.at)}
                                                        </time>
                                                    </p>
                                                </div>
                                                {ev.message && (
                                                    <p className="mt-0.5 text-sm break-words text-slate-600">
                                                        {ev.message}
                                                    </p>
                                                )}
                                                {securityLines(ev).length > 0 && (
                                                    <ul className="mt-2 space-y-1 rounded-lg bg-slate-50 px-3 py-2 text-sm text-slate-700 ring-1 ring-slate-200 ring-inset">
                                                        {securityLines(ev).map((line) => (
                                                            <li key={line} className="break-words">
                                                                {line}
                                                            </li>
                                                        ))}
                                                    </ul>
                                                )}
                                                <EventData data={ev.data} />
                                            </div>
                                        </li>
                                    );
                                })}
                            </ol>
                        )}
                    </Card>

                    <Card
                        title={t('incidents.deliveries')}
                        description={sent.length > 0 ? t('incidents.deliveriesHint') : undefined}
                        padded={false}
                    >
                        {sent.length === 0 ? (
                            <EmptyState
                                title={t('incidents.noDeliveries')}
                                description={t('incidents.noDeliveriesHint')}
                                icon={<IconBell size={22} />}
                            >
                                <Link href="/channels" className="btn btn-secondary btn-sm mt-2">
                                    {t('incidents.manageChannels')}
                                    <IconArrowRight size={14} />
                                </Link>
                            </EmptyState>
                        ) : (
                            <ul className="divide-y divide-slate-100">
                                {sent.map((dl) => (
                                    <li key={dl.id} className="flex flex-wrap items-center gap-x-4 gap-y-2 px-5 py-3">
                                        <ChannelTypeIcon type={dl.channel_type} size="sm" />
                                        <div className="min-w-0 flex-1">
                                            <div className="flex flex-wrap items-center gap-x-2">
                                                <Link
                                                    href={`/channels/${dl.notification_channel_id}/edit`}
                                                    className="text-sm font-medium text-slate-800 hover:text-brand-700"
                                                >
                                                    {dl.channel_name}
                                                </Link>
                                                <span className="text-xs text-slate-400">
                                                    {t.dynamic(`nevent.${dl.event}`, dl.event)}
                                                </span>
                                            </div>
                                            <p
                                                className="truncate font-mono text-xs text-slate-500"
                                                title={dl.recipient}
                                            >
                                                {dl.recipient}
                                            </p>
                                            {dl.error && (
                                                <p className="mt-0.5 truncate text-xs text-red-700" title={dl.error}>
                                                    {dl.error}
                                                </p>
                                            )}
                                        </div>
                                        <div className="flex flex-col items-end gap-0.5">
                                            <Badge
                                                tone={
                                                    dl.status === 'sent'
                                                        ? 'green'
                                                        : dl.status === 'failed'
                                                          ? 'red'
                                                          : 'gray'
                                                }
                                                dot
                                            >
                                                {t.dynamic(`delivery.${dl.status}`, dl.status)}
                                            </Badge>
                                            <span
                                                className="text-[11px] text-slate-400 tabular-nums"
                                                title={formatDateTime(dl.sent_at ?? dl.created_at)}
                                            >
                                                {dl.sent_at ? formatRelative(dl.sent_at) : '—'}
                                                {dl.attempts > 1 && ` · ×${dl.attempts}`}
                                            </span>
                                        </div>
                                    </li>
                                ))}
                            </ul>
                        )}
                    </Card>
                </div>

                <aside className="min-w-0 space-y-6 lg:sticky lg:top-6 lg:self-start">
                    <Card title={t('common.details')}>
                        <Link
                            href={`/servers/${incident.server_id}`}
                            className="card-link -mx-1 mb-3 flex items-center gap-3 rounded-lg border border-slate-200 p-3"
                        >
                            <span className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-slate-100 text-slate-500">
                                <IconServer size={17} />
                            </span>
                            <span className="min-w-0 flex-1">
                                <span className="block truncate text-sm font-medium text-slate-900">
                                    {incident.server?.name ?? `#${incident.server_id}`}
                                </span>
                                <span className="block truncate text-xs text-slate-500">
                                    {incident.server?.hostname ?? t('common.server')}
                                </span>
                            </span>
                            {incident.server && <ServerStatusBadge status={incident.server.status} />}
                        </Link>
                        <dl className="divide-y divide-slate-100">
                            <Row label={t('common.service')}>
                                {incident.service_key ? (
                                    <span className="font-mono text-xs">{incident.service_key}</span>
                                ) : (
                                    <span className="text-slate-400">—</span>
                                )}
                            </Row>
                            <Row label={t('incidents.rule')}>
                                {incident.kind === 'offline' ? (
                                    t('incidents.offline')
                                ) : incident.kind === 'security' ? (
                                    <Link
                                        href={`/security?server=${incident.server_id}`}
                                        className="link inline-flex items-center gap-1"
                                    >
                                        <IconShield size={13} />
                                        {t('nav.security')}
                                    </Link>
                                ) : incident.rule_name ? (
                                    <Link href="/rules" className="link inline-flex items-center gap-1">
                                        <IconRules size={13} />
                                        {incident.rule_name}
                                    </Link>
                                ) : (
                                    <span className="text-slate-400">—</span>
                                )}
                            </Row>
                            <Row label={t('incidents.heal')}>
                                {incident.heal_state ? (
                                    <Badge tone={healTone(incident.heal_state)}>
                                        {t.dynamic(`heal.${incident.heal_state}`, incident.heal_state)}
                                    </Badge>
                                ) : (
                                    <span className="text-slate-400">—</span>
                                )}
                                {incident.attempts > 0 && (
                                    <span className="ms-2 text-xs text-slate-500">
                                        {t('incidents.attemptsN', { n: incident.attempts })}
                                    </span>
                                )}
                            </Row>
                            <Row label={t('incidents.opened')}>
                                <span title={formatRelative(incident.opened_at)}>
                                    {formatDateTime(incident.opened_at)}
                                </span>
                            </Row>
                            <Row label={t('incidents.lastEvent')}>
                                <span title={formatDateTime(incident.last_event_at)}>
                                    {formatRelative(incident.last_event_at)}
                                </span>
                            </Row>
                            <Row label={t('incidents.resolvedAt')}>
                                {incident.resolved_at ? (
                                    <span title={formatRelative(incident.resolved_at)}>
                                        {formatDateTime(incident.resolved_at)}
                                    </span>
                                ) : (
                                    <span className="text-slate-400">—</span>
                                )}
                            </Row>
                        </dl>
                        <Link
                            href={`/incidents?status=all&server=${incident.server_id}`}
                            className="mt-3 flex items-center justify-between rounded-lg px-1 py-1.5 text-xs font-medium text-brand-700 hover:text-brand-800"
                        >
                            {t('incidents.moreOnServer')}
                            <IconArrowRight size={14} />
                        </Link>
                    </Card>
                </aside>
            </div>
        </>
    );
}
