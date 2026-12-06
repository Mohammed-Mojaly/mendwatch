import { Link, router, useForm, usePoll } from '@inertiajs/react';
import { type FormEvent, type ReactNode, useRef, useState } from 'react';
import { IconRefresh, IconShield, IconTrash, IconWrench } from '@/components/icons';
import { MetricsPanel } from '@/components/MetricsPanel';
import {
    Alert,
    Badge,
    Card,
    Checkbox,
    ConfirmButton,
    cx,
    DescriptionList,
    EmptyState,
    Field,
    IncidentStatusBadge,
    Meter,
    PageHeader,
    ServerStatusBadge,
    ServiceStateBadge,
    SeverityBadge,
    Toggle,
} from '@/components/ui';
import { useT } from '@/i18n';
import { formatBytes, formatDateTime, formatNumber, formatRelative, formatSeconds } from '@/lib/format';
import { describeAction, describeCondition, describeTarget } from '@/lib/rules';
import type { AgentCommand, Incident, RuleDefinition, Server, ServerGroup, Service } from '@/types';

interface EffectiveChannel {
    id: number;
    name: string;
    type: string;
    scope_type: string;
    min_severity: string;
    healthy: boolean;
}

interface Props {
    server: Server;
    connected: boolean;
    services: Service[] | null;
    incidents: Incident[] | null;
    rules: RuleDefinition[] | null;
    channels: EffectiveChannel[] | null;
    commands: AgentCommand[] | null;
    groups: ServerGroup[] | null;
}

const visit = { preserveScroll: true, preserveState: true } as const;

function Stat({ label, children }: { label: string; children: ReactNode }) {
    return (
        <div className="rounded-md border border-slate-200 px-4 py-3">
            <p className="text-xs text-slate-500">{label}</p>
            <div className="mt-1 text-lg font-semibold text-slate-900 tabular-nums">{children}</div>
        </div>
    );
}

function ServicesTable({
    server,
    services,
    onChart,
}: {
    server: Server;
    services: Service[];
    onChart: (id: number) => void;
}) {
    const t = useT();
    const update = (svc: Service, values: { auto_heal?: boolean; maintenance?: boolean }) =>
        router.patch(`/services/${svc.id}`, values, visit);
    const command = (svc: Service, action: 'restart' | 'reload') =>
        router.post(`/services/${svc.id}/commands`, { action }, visit);

    if (services.length === 0) {
        return <EmptyState title={t('services.empty')} />;
    }
    return (
        <div className="overflow-x-auto">
            <table className="table">
                <thead>
                    <tr>
                        <th>{t('common.service')}</th>
                        <th>{t('services.state')}</th>
                        <th>{t('services.usage')}</th>
                        <th className="text-center!">{t('services.autoHeal')}</th>
                        <th className="text-center!">{t('services.maintenance')}</th>
                        <th className="text-end!">{t('common.actions')}</th>
                    </tr>
                </thead>
                <tbody>
                    {services.map((svc) => (
                        <tr key={svc.id} className={cx(!svc.present && 'opacity-60')}>
                            <td>
                                <div className="flex items-center gap-2">
                                    <span className="font-medium text-slate-900">{svc.name}</span>
                                    {svc.protected && (
                                        <span title={t('services.protectedHint')}>
                                            <Badge tone="violet">
                                                <IconShield size={12} />
                                                {t('services.protected')}
                                            </Badge>
                                        </span>
                                    )}
                                    {!svc.present && <Badge>{t('services.missing')}</Badge>}
                                </div>
                                <div className="text-xs text-slate-500" dir="ltr">
                                    <span className="inline-block">
                                        {svc.kind}
                                        {svc.version ? ` ${svc.version}` : ''}
                                        {svc.unit ? ` · ${svc.unit}` : ''}
                                    </span>
                                </div>
                            </td>
                            <td>
                                <ServiceStateBadge state={svc.state} />
                                {svc.state_changed_at && (
                                    <div className="mt-1 text-xs text-slate-400">
                                        {t('services.since', { time: formatRelative(svc.state_changed_at, t.locale) })}
                                    </div>
                                )}
                            </td>
                            <td className="text-xs whitespace-nowrap text-slate-600 tabular-nums">
                                {svc.last_sample_at ? (
                                    <>
                                        {formatNumber(svc.cpu_percent, t.locale)}% ·{' '}
                                        {formatBytes(svc.memory_bytes, t.locale)}
                                    </>
                                ) : (
                                    '—'
                                )}
                            </td>
                            <td className="text-center">
                                <Toggle
                                    checked={svc.auto_heal}
                                    disabled={svc.protected}
                                    label={`${t('services.autoHeal')}: ${svc.name}`}
                                    onChange={(v) => update(svc, { auto_heal: v })}
                                />
                            </td>
                            <td className="text-center">
                                <Toggle
                                    checked={svc.maintenance}
                                    label={`${t('services.maintenance')}: ${svc.name}`}
                                    onChange={(v) => update(svc, { maintenance: v })}
                                />
                            </td>
                            <td>
                                <div className="flex items-center justify-end gap-1.5">
                                    {svc.present && (
                                        <button
                                            type="button"
                                            className="btn btn-ghost btn-sm"
                                            onClick={() => onChart(svc.id)}
                                        >
                                            {t('services.chart')}
                                        </button>
                                    )}
                                    {!svc.protected && svc.present && (
                                        <>
                                            {svc.can_reload && (
                                                <ConfirmButton
                                                    className="btn btn-secondary btn-sm"
                                                    danger={false}
                                                    message={t('services.reloadConfirm', {
                                                        name: svc.name,
                                                        server: server.name,
                                                    })}
                                                    confirmLabel={t('services.reload')}
                                                    onConfirm={() => command(svc, 'reload')}
                                                >
                                                    {t('services.reload')}
                                                </ConfirmButton>
                                            )}
                                            <ConfirmButton
                                                className="btn btn-secondary btn-sm"
                                                message={t('services.restartConfirm', {
                                                    name: svc.name,
                                                    server: server.name,
                                                })}
                                                confirmLabel={t('services.restart')}
                                                onConfirm={() => command(svc, 'restart')}
                                            >
                                                <IconRefresh size={14} />
                                                {t('services.restart')}
                                            </ConfirmButton>
                                        </>
                                    )}
                                </div>
                            </td>
                        </tr>
                    ))}
                </tbody>
            </table>
        </div>
    );
}

function SettingsForm({ server, groups }: { server: Server; groups: ServerGroup[] }) {
    const t = useT();
    const form = useForm({
        name: server.name,
        group_ids: (server.groups ?? []).map((g) => g.id),
        exclusive_channels: server.exclusive_channels,
        custom_units: (server.custom_units ?? []).join('\n'),
    });
    form.transform((data) => ({
        ...data,
        custom_units: data.custom_units
            .split(/[\n,]/)
            .map((u) => u.trim())
            .filter(Boolean),
    }));

    const submit = (e: FormEvent) => {
        e.preventDefault();
        form.patch(`/servers/${server.id}`, { preserveScroll: true });
    };
    const errors = form.errors as Record<string, string | undefined>;
    const unitError = Object.entries(errors).find(([k]) => k.startsWith('custom_units'))?.[1];
    const groupError = Object.entries(errors).find(([k]) => k.startsWith('group_ids'))?.[1];

    return (
        <Card title={t('server.settings')}>
            <form onSubmit={submit} className="grid grid-cols-1 gap-5 md:grid-cols-2">
                <Field label={t('server.name')} htmlFor="srv-name" error={form.errors.name}>
                    <input
                        id="srv-name"
                        className="input"
                        value={form.data.name}
                        onChange={(e) => form.setData('name', e.target.value)}
                        required
                    />
                </Field>
                <div>
                    <span className="label">{t('server.groups')}</span>
                    {groups.length === 0 ? (
                        <p className="text-sm text-slate-500">
                            {t('server.noGroups')}{' '}
                            <Link href="/groups" className="link">
                                {t('nav.groups')}
                            </Link>
                        </p>
                    ) : (
                        <div className="flex flex-wrap gap-x-5 gap-y-2 pt-1">
                            {groups.map((g) => (
                                <Checkbox
                                    key={g.id}
                                    label={g.name}
                                    checked={form.data.group_ids.includes(g.id)}
                                    onChange={(on) =>
                                        form.setData(
                                            'group_ids',
                                            on
                                                ? [...form.data.group_ids, g.id]
                                                : form.data.group_ids.filter((id) => id !== g.id),
                                        )
                                    }
                                />
                            ))}
                        </div>
                    )}
                    {groupError && <p className="mt-1 text-xs font-medium text-red-600">{groupError}</p>}
                </div>
                <Field
                    label={t('server.customUnits')}
                    htmlFor="srv-units"
                    error={unitError}
                    hint={t('server.customUnitsHint')}
                >
                    <textarea
                        id="srv-units"
                        className="input font-mono"
                        rows={3}
                        dir="ltr"
                        value={form.data.custom_units}
                        onChange={(e) => form.setData('custom_units', e.target.value)}
                    />
                </Field>
                <div className="pt-6">
                    <Checkbox
                        label={t('server.exclusiveChannels')}
                        hint={t('server.exclusiveHint')}
                        checked={form.data.exclusive_channels}
                        onChange={(v) => form.setData('exclusive_channels', v)}
                    />
                </div>
                <div className="md:col-span-2">
                    <button type="submit" className="btn btn-primary" disabled={form.processing}>
                        {form.processing ? t('common.saving') : t('common.save')}
                    </button>
                </div>
            </form>
        </Card>
    );
}

export default function ServerShow({
    server,
    connected,
    services,
    incidents,
    rules,
    channels,
    commands,
    groups,
}: Props) {
    const t = useT();
    usePoll(10000);
    const [chartService, setChartService] = useState(0);
    const chartsRef = useRef<HTMLDivElement>(null);
    const snap = server.latest;
    const svcs = services ?? [];

    const showChart = (id: number) => {
        setChartService(id);
        chartsRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' });
    };

    const setMaintenance = (on: boolean) => router.post(`/servers/${server.id}/maintenance`, { on }, visit);

    return (
        <>
            <PageHeader
                title={server.name}
                back={{ href: '/servers', label: t('nav.servers') }}
                description={
                    <span dir="ltr" className="inline-block">
                        {[server.hostname, server.os_pretty].filter(Boolean).join(' · ')}
                    </span>
                }
                actions={
                    <>
                        {server.maintenance ? (
                            <button type="button" className="btn btn-secondary" onClick={() => setMaintenance(false)}>
                                <IconWrench size={16} />
                                {t('server.endMaintenance')}
                            </button>
                        ) : (
                            <ConfirmButton
                                danger={false}
                                message={t('server.startMaintenanceConfirm', { name: server.name })}
                                confirmLabel={t('server.startMaintenance')}
                                onConfirm={() => setMaintenance(true)}
                            >
                                <IconWrench size={16} />
                                {t('server.startMaintenance')}
                            </ConfirmButton>
                        )}
                        <button
                            type="button"
                            className="btn btn-secondary"
                            onClick={() => router.post(`/servers/${server.id}/rescan`, {}, visit)}
                        >
                            <IconRefresh size={16} />
                            {t('server.rescan')}
                        </button>
                        <ConfirmButton
                            className="btn btn-secondary text-red-700"
                            message={t('server.deleteConfirm', { name: server.name })}
                            confirmLabel={t('server.delete')}
                            onConfirm={() => router.delete(`/servers/${server.id}`)}
                            ariaLabel={t('server.delete')}
                        >
                            <IconTrash size={16} />
                        </ConfirmButton>
                    </>
                }
            >
                <div className="mt-3 flex flex-wrap items-center gap-2">
                    <ServerStatusBadge status={server.status} />
                    <Badge tone={connected ? 'green' : 'gray'}>
                        {connected ? t('server.connected') : t('server.disconnected')}
                    </Badge>
                    {server.maintenance && (
                        <Badge tone="violet">
                            <IconWrench size={12} />
                            {t('servers.maintenance')}
                        </Badge>
                    )}
                    {(server.groups ?? []).map((g) => (
                        <Badge key={g.id}>{g.name}</Badge>
                    ))}
                </div>
            </PageHeader>

            <div className="space-y-6">
                {server.maintenance && <Alert tone="violet">{t('server.maintenanceOn')}</Alert>}

                <Card title={t('server.overview')}>
                    {snap ? (
                        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-6">
                            <Stat label={t('servers.cpu')}>{formatNumber(snap.cpu_percent, t.locale)}%</Stat>
                            <Stat label={t('servers.memory')}>{formatNumber(snap.mem_percent, t.locale)}%</Stat>
                            <Stat label={t('servers.swap')}>{formatNumber(snap.swap_percent, t.locale)}%</Stat>
                            <Stat label={t('servers.load')}>{formatNumber(snap.load1, t.locale, 2)}</Stat>
                            <Stat label={t('servers.disk')}>{formatNumber(snap.disk_percent, t.locale)}%</Stat>
                            <Stat label={t('server.uptime')}>{formatSeconds(snap.uptime_seconds)}</Stat>
                        </div>
                    ) : (
                        <p className="text-sm text-slate-500">{t('server.noSnapshot')}</p>
                    )}
                    <div className="mt-6 grid grid-cols-1 gap-6 lg:grid-cols-2">
                        <DescriptionList
                            items={[
                                [t('server.hostname'), <span dir="ltr">{server.hostname || '—'}</span>],
                                [
                                    t('servers.os'),
                                    server.os_pretty ||
                                        [server.os_name, server.os_version].filter(Boolean).join(' ') ||
                                        '—',
                                ],
                                [t('server.kernel'), <span dir="ltr">{server.kernel || '—'}</span>],
                                [t('server.arch'), server.arch || '—'],
                                [t('server.agentVersion'), server.agent_version || '—'],
                                [t('server.systemd'), server.systemd_version || '—'],
                                [t('server.detectors'), (server.detectors ?? []).join(', ') || '—'],
                                [
                                    t('server.lastSeen'),
                                    <span title={formatDateTime(server.last_seen_at, t.locale)}>
                                        {formatRelative(server.last_seen_at, t.locale)}
                                    </span>,
                                ],
                                [t('server.bootTime'), formatDateTime(server.boot_time, t.locale)],
                            ]}
                        />
                        {snap?.disks && snap.disks.length > 0 && (
                            <div>
                                <p className="mb-2 text-xs text-slate-500">{t('server.disks')}</p>
                                <ul className="space-y-2">
                                    {snap.disks.map((d) => (
                                        <li key={d.mount} className="flex items-center justify-between gap-3 text-sm">
                                            <span className="truncate font-mono text-xs text-slate-700" dir="ltr">
                                                {d.mount}
                                            </span>
                                            <span className="flex items-center gap-3">
                                                <span className="text-xs text-slate-500 tabular-nums" dir="ltr">
                                                    {formatBytes(d.used_bytes, t.locale)} /{' '}
                                                    {formatBytes(d.total_bytes, t.locale)}
                                                </span>
                                                <Meter value={d.percent} />
                                            </span>
                                        </li>
                                    ))}
                                </ul>
                            </div>
                        )}
                    </div>
                </Card>

                <div ref={chartsRef} className="scroll-mt-20">
                    <MetricsPanel
                        serverId={server.id}
                        services={svcs}
                        service={chartService}
                        onServiceChange={setChartService}
                    />
                </div>

                <Card title={t('services.title')} padded={false}>
                    <ServicesTable server={server} services={svcs} onChart={showChart} />
                </Card>

                <div className="grid grid-cols-1 gap-6 xl:grid-cols-2">
                    <Card
                        title={t('incidents.recent')}
                        padded={false}
                        actions={
                            <Link href={`/incidents?server=${server.id}`} className="link text-xs">
                                {t('dash.viewAll')}
                            </Link>
                        }
                    >
                        {(incidents ?? []).length === 0 ? (
                            <EmptyState title={t('incidents.empty')} />
                        ) : (
                            <ul className="divide-y divide-slate-100">
                                {(incidents ?? []).map((i) => (
                                    <li key={i.id}>
                                        <Link
                                            href={`/incidents/${i.id}`}
                                            className="flex items-center gap-3 px-5 py-3 hover:bg-slate-50"
                                        >
                                            <SeverityBadge severity={i.severity} />
                                            <span className="min-w-0 flex-1 truncate text-sm text-slate-800">
                                                {i.title}
                                            </span>
                                            <IncidentStatusBadge status={i.status} />
                                            <span className="text-xs whitespace-nowrap text-slate-500">
                                                {formatRelative(i.opened_at, t.locale)}
                                            </span>
                                        </Link>
                                    </li>
                                ))}
                            </ul>
                        )}
                    </Card>

                    <div className="space-y-6">
                        <Card title={t('server.effectiveRules')} padded={false}>
                            {(rules ?? []).length === 0 ? (
                                <EmptyState title={t('server.noRules')} />
                            ) : (
                                <ul className="divide-y divide-slate-100">
                                    {(rules ?? []).map((r) => (
                                        <li key={r.id} className="flex items-start gap-3 px-5 py-3">
                                            <SeverityBadge severity={r.severity} />
                                            <div className="min-w-0 flex-1">
                                                <p className="text-sm font-medium text-slate-900">{r.name}</p>
                                                <p className="text-xs text-slate-500">
                                                    {describeTarget(t, r)} · {describeCondition(t, r)} →{' '}
                                                    {describeAction(t, r)}
                                                </p>
                                            </div>
                                        </li>
                                    ))}
                                </ul>
                            )}
                        </Card>
                        <Card title={t('server.effectiveChannels')} padded={false}>
                            {(channels ?? []).length === 0 ? (
                                <EmptyState title={t('server.noChannels')} />
                            ) : (
                                <ul className="divide-y divide-slate-100">
                                    {(channels ?? []).map((c, i) => (
                                        <li key={`${c.id}-${i}`} className="flex items-center gap-3 px-5 py-3 text-sm">
                                            <Link
                                                href={`/channels/${c.id}/edit`}
                                                className="font-medium text-slate-900 hover:text-brand-700"
                                            >
                                                {c.name}
                                            </Link>
                                            <span className="text-xs text-slate-500">
                                                {t.dynamic(`ch.type.${c.type}`, c.type)}
                                            </span>
                                            <span className="flex-1" />
                                            <span className="text-xs text-slate-500">
                                                {t('server.via', {
                                                    scope: t.dynamic(`scope.${c.scope_type}`, c.scope_type),
                                                })}
                                            </span>
                                            <SeverityBadge severity={c.min_severity} />
                                            {!c.healthy && <Badge tone="red">{t('ch.unhealthy')}</Badge>}
                                        </li>
                                    ))}
                                </ul>
                            )}
                        </Card>
                    </div>
                </div>

                <Card title={t('server.commands')} padded={false}>
                    {(commands ?? []).length === 0 ? (
                        <EmptyState title={t('server.noCommands')} />
                    ) : (
                        <div className="overflow-x-auto">
                            <table className="table">
                                <thead>
                                    <tr>
                                        <th>{t('common.time')}</th>
                                        <th>{t('common.action')}</th>
                                        <th>{t('common.service')}</th>
                                        <th>{t('common.status')}</th>
                                        <th>{t('common.result')}</th>
                                    </tr>
                                </thead>
                                <tbody>
                                    {(commands ?? []).map((c) => (
                                        <tr key={c.id}>
                                            <td
                                                className="text-xs whitespace-nowrap text-slate-500"
                                                title={formatDateTime(c.created_at, t.locale)}
                                            >
                                                {formatRelative(c.created_at, t.locale)}
                                            </td>
                                            <td className="text-xs">{t.dynamic(`action.${c.action}`, c.action)}</td>
                                            <td className="font-mono text-xs">{c.service_key || '—'}</td>
                                            <td>
                                                <Badge
                                                    tone={
                                                        c.status === 'failed'
                                                            ? 'red'
                                                            : c.status === 'succeeded'
                                                              ? 'green'
                                                              : 'gray'
                                                    }
                                                >
                                                    {t.dynamic(`cmd.${c.status}`, c.status || '—')}
                                                </Badge>
                                            </td>
                                            <td className="max-w-md truncate text-xs text-slate-600" title={c.result}>
                                                {c.result || '—'}
                                            </td>
                                        </tr>
                                    ))}
                                </tbody>
                            </table>
                        </div>
                    )}
                </Card>

                <SettingsForm server={server} groups={groups ?? []} />
            </div>
        </>
    );
}
