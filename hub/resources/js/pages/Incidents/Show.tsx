import { Link, usePoll } from '@inertiajs/react';
import { useEffect } from 'react';
import {
    Badge,
    Card,
    cx,
    DescriptionList,
    EmptyState,
    IncidentStatusBadge,
    PageHeader,
    SeverityBadge,
    type Tone,
} from '@/components/ui';
import { useT } from '@/i18n';
import { formatDateTime, formatRelative, formatSeconds, secondsBetween } from '@/lib/format';
import type { Incident, IncidentEvent } from '@/types';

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
}

function eventTone(kind: string): Tone {
    if (kind.includes('failed') || kind === 'check_error' || kind === 'rule_fired' || kind === 'opened') return 'red';
    if (kind.includes('succeeded') || kind.includes('recovered') || kind === 'resolved') return 'green';
    if (kind === 'heal_attempt') return 'blue';
    return 'gray';
}

const dotColor: Record<Tone, string> = {
    red: 'bg-red-500',
    green: 'bg-emerald-500',
    blue: 'bg-sky-500',
    gray: 'bg-slate-400',
    amber: 'bg-amber-500',
    brand: 'bg-brand-500',
    violet: 'bg-violet-500',
};

/** Shows the small scalar fields of an event's data without dumping nested objects. */
function EventData({ data }: { data: Record<string, unknown> | null }) {
    if (!data) return null;
    const entries = Object.entries(data).filter(
        ([, v]) => v !== null && v !== '' && (typeof v !== 'object' || Array.isArray(v)),
    );
    if (entries.length === 0) return null;
    return (
        <div className="mt-1 flex flex-wrap gap-x-3 gap-y-0.5 text-xs text-slate-500" dir="ltr">
            {entries.map(([k, v]) => (
                <span key={k}>
                    <span className="text-slate-400">{k}=</span>
                    <span className="font-mono">{Array.isArray(v) ? v.join(',') : String(v)}</span>
                </span>
            ))}
        </div>
    );
}

export default function IncidentShow({ incident, events, deliveries }: Props) {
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

    return (
        <>
            <PageHeader
                title={incident.title}
                back={{ href: '/incidents', label: t('nav.incidents') }}
                description={incident.summary || undefined}
            >
                <div className="mt-3 flex flex-wrap items-center gap-2">
                    <SeverityBadge severity={incident.severity} />
                    <IncidentStatusBadge status={incident.status} />
                    {incident.heal_state && (
                        <Badge
                            tone={
                                incident.heal_state === 'failed'
                                    ? 'red'
                                    : incident.heal_state === 'recovered'
                                      ? 'green'
                                      : 'blue'
                            }
                        >
                            {t.dynamic(`heal.${incident.heal_state}`, incident.heal_state)}
                        </Badge>
                    )}
                </div>
            </PageHeader>

            <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
                <div className="space-y-6 lg:col-span-2">
                    <Card title={t('incidents.timeline')}>
                        {(events ?? []).length === 0 ? (
                            <p className="text-sm text-slate-500">{t('incidents.noEvents')}</p>
                        ) : (
                            <ol className="relative space-y-5 border-s border-slate-200 ps-6">
                                {(events ?? []).map((ev) => (
                                    <li key={ev.id} className="relative">
                                        <span
                                            className={cx(
                                                'absolute -start-[1.95rem] top-1 size-3 rounded-full ring-4 ring-white',
                                                dotColor[eventTone(ev.kind)],
                                            )}
                                            aria-hidden="true"
                                        />
                                        <div className="flex flex-wrap items-baseline justify-between gap-2">
                                            <p className="text-sm font-medium text-slate-900">
                                                {t.dynamic(`event.${ev.kind}`, ev.kind)}
                                            </p>
                                            <time
                                                className="text-xs text-slate-500 tabular-nums"
                                                dateTime={ev.at}
                                                title={formatRelative(ev.at, t.locale)}
                                            >
                                                {formatDateTime(ev.at, t.locale)}
                                            </time>
                                        </div>
                                        {ev.message && (
                                            <p className="mt-0.5 text-sm break-words text-slate-600">{ev.message}</p>
                                        )}
                                        <EventData data={ev.data} />
                                    </li>
                                ))}
                            </ol>
                        )}
                    </Card>

                    <Card title={t('incidents.deliveries')} padded={false}>
                        {(deliveries ?? []).length === 0 ? (
                            <EmptyState title={t('incidents.noDeliveries')} />
                        ) : (
                            <div className="overflow-x-auto">
                                <table className="table">
                                    <thead>
                                        <tr>
                                            <th>{t('incidents.channel')}</th>
                                            <th>{t('incidents.event')}</th>
                                            <th>{t('incidents.recipient')}</th>
                                            <th>{t('common.status')}</th>
                                            <th>{t('incidents.sentAt')}</th>
                                        </tr>
                                    </thead>
                                    <tbody>
                                        {(deliveries ?? []).map((dl) => (
                                            <tr key={dl.id}>
                                                <td>
                                                    <Link
                                                        href={`/channels/${dl.notification_channel_id}/edit`}
                                                        className="text-slate-800 hover:text-brand-700"
                                                    >
                                                        {dl.channel_name}
                                                    </Link>
                                                    <div className="text-xs text-slate-500">
                                                        {t.dynamic(`ch.type.${dl.channel_type}`, dl.channel_type)}
                                                    </div>
                                                </td>
                                                <td className="text-xs">{t.dynamic(`nevent.${dl.event}`, dl.event)}</td>
                                                <td className="font-mono text-xs" dir="ltr">
                                                    {dl.recipient}
                                                </td>
                                                <td>
                                                    <Badge
                                                        tone={
                                                            dl.status === 'sent'
                                                                ? 'green'
                                                                : dl.status === 'failed'
                                                                  ? 'red'
                                                                  : 'gray'
                                                        }
                                                    >
                                                        {t.dynamic(`delivery.${dl.status}`, dl.status)}
                                                    </Badge>
                                                    {dl.error && (
                                                        <div
                                                            className="mt-1 max-w-xs truncate text-xs text-red-600"
                                                            title={dl.error}
                                                        >
                                                            {dl.error}
                                                        </div>
                                                    )}
                                                </td>
                                                <td className="text-xs whitespace-nowrap text-slate-500">
                                                    {dl.sent_at ? formatRelative(dl.sent_at, t.locale) : '—'}
                                                </td>
                                            </tr>
                                        ))}
                                    </tbody>
                                </table>
                            </div>
                        )}
                    </Card>
                </div>

                <Card title={t('common.details')}>
                    <div className="[&_dl]:grid-cols-1!">
                        <DescriptionList
                            items={[
                                [
                                    t('common.server'),
                                    incident.server ? (
                                        <Link href={`/servers/${incident.server_id}`} className="link">
                                            {incident.server.name}
                                        </Link>
                                    ) : (
                                        `#${incident.server_id}`
                                    ),
                                ],
                                [
                                    t('common.service'),
                                    incident.service_key ? (
                                        <span className="font-mono text-xs">{incident.service_key}</span>
                                    ) : (
                                        '—'
                                    ),
                                ],
                                [
                                    t('incidents.rule'),
                                    incident.kind === 'offline' ? t('incidents.offline') : incident.rule_name || '—',
                                ],
                                [t('incidents.opened'), formatDateTime(incident.opened_at, t.locale)],
                                [t('incidents.lastEvent'), formatDateTime(incident.last_event_at, t.locale)],
                                [t('incidents.resolvedAt'), formatDateTime(incident.resolved_at, t.locale)],
                                [
                                    t('incidents.duration'),
                                    formatSeconds(secondsBetween(incident.opened_at, incident.resolved_at)),
                                ],
                                [t('incidents.attempts'), String(incident.attempts)],
                            ]}
                        />
                    </div>
                </Card>
            </div>
        </>
    );
}
