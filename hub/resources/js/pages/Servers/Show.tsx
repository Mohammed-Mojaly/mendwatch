import { Head, Link, router, useForm, usePoll } from '@inertiajs/react';
import { type FormEvent, type ReactNode, useEffect, useMemo, useRef, useState } from 'react';
import { Bar, FilterChips, Ring, SearchInput, SortTh, Tabs, Toolbar, useSort, useTab } from '@/components/data';
import {
    IconActivity,
    IconAlert,
    IconBell,
    IconCheck,
    IconCpu,
    IconDashboard,
    IconExternal,
    IconPencil,
    IconPlus,
    IconRefresh,
    IconRules,
    IconServer,
    IconSettings,
    IconShield,
    IconTerminal,
    IconTrash,
    IconWrench,
} from '@/components/icons';
import { MetricsPanel } from '@/components/MetricsPanel';
import { ProcessList } from '@/components/ProcessList';
import {
    Alert,
    Badge,
    Card,
    Checkbox,
    ConfirmButton,
    cx,
    DescriptionList,
    Dot,
    EmptyState,
    Field,
    IncidentStatusBadge,
    Modal,
    serverTone,
    serviceTone,
    ServiceStateBadge,
    SeverityBadge,
    severityTone,
    Toggle,
} from '@/components/ui';
import { type Translate, useT } from '@/i18n';
import { formatBytes, formatDateTime, formatNumber, formatRelative, formatSeconds } from '@/lib/format';
import { describeAction, describeCondition, describeTarget } from '@/lib/rules';
import type { AgentCommand, Incident, RuleDefinition, Server, ServerGroup, Service, TopProcess } from '@/types';

interface EffectiveChannel {
    binding_id: number;
    id: number;
    name: string;
    type: string;
    scope_type: string;
    min_severity: string;
    healthy: boolean;
}

interface RuleRef {
    id: number;
    uid: string;
    scope_type: string;
    scope_id: string;
}

interface ChannelOption {
    id: number;
    name: string;
    type: string;
    verified: boolean;
    enabled: boolean;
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
    rule_refs: RuleRef[] | null;
    channel_options: ChannelOption[] | null;
    top_processes: TopProcess[] | null;
    security: SecurityCounts;
}

interface SecurityCounts {
    critical: number;
    warning: number;
    /** When the agent last sent its installed software. */
    software_at: string | null;
}

const TABS = ['overview', 'services', 'metrics', 'incidents', 'rules', 'alerts', 'activity', 'settings'] as const;
type Tab = (typeof TABS)[number];

const visit = { preserveScroll: true, preserveState: true } as const;
const EVENTS = ['opened', 'heal_succeeded', 'heal_failed', 'resolved'];

const needsAttention = (i: Incident) => i.status === 'open' && !i.ignored_at;

const isProblem = (svc: Service) => svc.present && (svc.state === 'stopped' || svc.state === 'degraded');

/* ------------------------------------------------------------------ header */

function Gauge({ label, value, icon }: { label: string; value: number | null | undefined; icon?: ReactNode }) {
    return (
        <div className="flex items-center gap-3">
            <Ring value={value} size={52} stroke={5}>
                <span className="text-[11px] font-semibold text-slate-800 tabular-nums">
                    {value === null || value === undefined ? '—' : `${Math.round(value)}%`}
                </span>
            </Ring>
            <div className="min-w-0">
                <p className="flex items-center gap-1 text-xs text-slate-500">
                    {icon}
                    {label}
                </p>
            </div>
        </div>
    );
}

function Fact({ label, children }: { label: string; children: ReactNode }) {
    return (
        <div className="min-w-0">
            <p className="text-xs text-slate-500">{label}</p>
            <p className="mt-0.5 truncate text-sm font-semibold text-slate-900 tabular-nums">{children}</p>
        </div>
    );
}

function Hero({
    server,
    connected,
    services,
    openIncidents,
    onTab,
}: {
    server: Server;
    connected: boolean;
    services: Service[];
    openIncidents: number;
    onTab: (tab: Tab) => void;
}) {
    const t = useT();
    const snap = server.latest;
    const present = services.filter((s) => s.present);
    const problems = present.filter(isProblem).length;
    const setMaintenance = (on: boolean) => router.post(`/servers/${server.id}/maintenance`, { on }, visit);
    const tone = serverTone(server.status);

    return (
        <div className="card mb-6 animate-fade-in overflow-hidden">
            <div
                className={cx(
                    'h-1',
                    tone === 'green' ? 'bg-emerald-500' : tone === 'red' ? 'bg-red-500' : 'bg-slate-300',
                    server.maintenance && 'bg-violet-500',
                )}
            />
            <div className="flex flex-wrap items-start justify-between gap-4 px-6 pt-5">
                <div className="flex min-w-0 items-start gap-4">
                    <span
                        className={cx(
                            'flex size-12 shrink-0 items-center justify-center rounded-xl ring-1',
                            tone === 'green'
                                ? 'bg-emerald-50 text-emerald-800 ring-emerald-600/20'
                                : tone === 'red'
                                  ? 'bg-red-50 text-red-800 ring-red-600/20'
                                  : 'bg-slate-100 text-slate-500 ring-slate-500/20',
                        )}
                    >
                        <IconServer size={24} />
                    </span>
                    <div className="min-w-0">
                        <Link href="/servers" className="text-xs font-medium text-slate-500 hover:text-slate-800">
                            ← {t('nav.servers')}
                        </Link>
                        <h1 className="mt-0.5 truncate text-2xl font-semibold tracking-tight text-slate-900">
                            {server.name}
                        </h1>
                        <div className="mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1.5 text-sm text-slate-500">
                            <span className="inline-flex items-center gap-1.5 font-medium text-slate-700">
                                <Dot tone={tone} pulse={server.status === 'offline'} />
                                {t.dynamic(`status.${server.status}`, server.status)}
                            </span>
                            <span className="text-slate-400">•</span>
                            <span>{connected ? t('server.connected') : t('server.disconnected')}</span>
                            {server.hostname && (
                                <>
                                    <span className="text-slate-400">•</span>
                                    <span className="font-mono text-xs">{server.hostname}</span>
                                </>
                            )}
                            {server.os_pretty && (
                                <>
                                    <span className="text-slate-400">•</span>
                                    <span>{server.os_pretty}</span>
                                </>
                            )}
                        </div>
                        <div className="mt-2.5 flex flex-wrap items-center gap-1.5">
                            {server.maintenance && (
                                <Badge tone="violet">
                                    <IconWrench size={12} />
                                    {t('servers.maintenance')}
                                </Badge>
                            )}
                            {(server.groups ?? []).map((g) => (
                                <Link key={g.id} href={`/servers?group=${g.id}`} title={t('sv.groupServers')}>
                                    <Badge tone="blue">{g.name}</Badge>
                                </Link>
                            ))}
                            <button
                                type="button"
                                className="text-xs text-slate-400 hover:text-brand-700"
                                onClick={() => onTab('settings')}
                            >
                                {(server.groups ?? []).length === 0 ? t('sv.addToGroup') : t('common.edit')}
                            </button>
                        </div>
                    </div>
                </div>
                <div className="flex flex-wrap items-center gap-2">
                    {server.maintenance ? (
                        <button type="button" className="btn btn-secondary" onClick={() => setMaintenance(false)}>
                            <IconWrench size={16} />
                            {t('server.endMaintenance')}
                        </button>
                    ) : (
                        <ConfirmButton
                            danger={false}
                            title={t('server.startMaintenanceConfirm', { name: server.name })}
                            message={t('sv.maintenanceExplain')}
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
                </div>
            </div>

            {server.maintenance && (
                <div className="mx-6 mt-4">
                    <Alert tone="violet">{t('sv.maintenanceExplain')}</Alert>
                </div>
            )}

            <div className="mt-5 grid grid-cols-2 gap-x-6 gap-y-5 border-t border-slate-100 bg-slate-50/50 px-6 py-5 sm:grid-cols-4 xl:grid-cols-8">
                <Gauge label={t('servers.cpu')} value={snap?.cpu_percent} />
                <Gauge label={t('servers.memory')} value={snap?.mem_percent} />
                <Gauge label={t('servers.disk')} value={snap?.disk_percent} />
                <Gauge label={t('servers.swap')} value={snap?.swap_percent} />
                <Fact label={t('servers.load')}>{snap ? formatNumber(snap.load1, 2) : '—'}</Fact>
                <Fact label={t('server.uptime')}>{snap ? formatSeconds(snap.uptime_seconds) : '—'}</Fact>
                <button type="button" className="text-start" onClick={() => onTab('services')}>
                    <Fact label={t('services.title')}>
                        <span className={problems > 0 ? 'text-red-700' : undefined}>
                            {t('sv.servicesUp', { up: present.length - problems, n: present.length })}
                        </span>
                    </Fact>
                </button>
                <button type="button" className="text-start" onClick={() => onTab('incidents')}>
                    <Fact label={t('sv.openIncidents')}>
                        <span className={openIncidents > 0 ? 'text-red-700' : 'text-emerald-700'}>{openIncidents}</span>
                    </Fact>
                </button>
            </div>
        </div>
    );
}

/* ---------------------------------------------------------------- overview */

function Overview({
    server,
    services,
    incidents,
    top,
    security,
    onTab,
}: {
    server: Server;
    services: Service[];
    incidents: Incident[];
    top: TopProcess[];
    security: SecurityCounts;
    onTab: (tab: Tab) => void;
}) {
    const t = useT();
    const snap = server.latest;
    const problems = services.filter(isProblem);
    const open = incidents.filter(needsAttention);

    return (
        <div className="grid grid-cols-1 gap-6 xl:grid-cols-3">
            <div className="space-y-6 xl:col-span-2">
                <Card title={t('sv.attention')} padded={false}>
                    {problems.length === 0 && open.length === 0 ? (
                        <div className="flex items-center gap-3 px-5 py-6">
                            <span className="flex size-9 items-center justify-center rounded-full bg-emerald-50 text-emerald-700">
                                <IconCheck size={18} />
                            </span>
                            <p className="text-sm text-slate-600">{t('sv.allGood')}</p>
                        </div>
                    ) : (
                        <ul className="divide-y divide-slate-100">
                            {problems.map((svc) => (
                                <li key={`s${svc.id}`} className="flex items-center gap-3 px-5 py-3">
                                    <Dot tone={serviceTone(svc.state)} pulse />
                                    <span className="min-w-0 flex-1 truncate text-sm font-medium text-slate-900">
                                        {svc.name}
                                    </span>
                                    <ServiceStateBadge state={svc.state} />
                                    <button
                                        type="button"
                                        className="btn btn-ghost btn-sm"
                                        onClick={() => onTab('services')}
                                    >
                                        {t('sv.tab.services')}
                                    </button>
                                </li>
                            ))}
                            {open.map((i) => (
                                <li key={`i${i.id}`}>
                                    <Link
                                        href={`/incidents/${i.id}`}
                                        className="flex items-center gap-3 px-5 py-3 hover:bg-slate-50"
                                    >
                                        <Dot tone={severityTone(i.severity)} pulse />
                                        <span className="min-w-0 flex-1 truncate text-sm text-slate-800">
                                            {i.title}
                                        </span>
                                        <SeverityBadge severity={i.severity} />
                                        <span className="text-xs whitespace-nowrap text-slate-500">
                                            {formatRelative(i.opened_at)}
                                        </span>
                                    </Link>
                                </li>
                            ))}
                        </ul>
                    )}
                </Card>

                <Card
                    title={t('proc.title')}
                    description={snap ? t('proc.hint', { time: formatRelative(snap.at) }) : undefined}
                    padded={false}
                >
                    {top.length === 0 ? (
                        <p className="px-5 py-4 text-sm text-slate-500">{t('proc.empty')}</p>
                    ) : (
                        <ProcessList items={top} serverId={server.id} memTotal={snap?.mem_total_bytes} />
                    )}
                </Card>

                <Card
                    title={t('services.title')}
                    actions={
                        <button type="button" className="link text-xs" onClick={() => onTab('services')}>
                            {t('sv.manage')}
                        </button>
                    }
                >
                    {services.filter((s) => s.present).length === 0 ? (
                        <p className="text-sm text-slate-500">{t('services.empty')}</p>
                    ) : (
                        <div className="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-3">
                            {services
                                .filter((s) => s.present)
                                .map((svc) => (
                                    <div
                                        key={svc.id}
                                        className="flex items-center gap-2.5 rounded-lg border border-slate-200/80 px-3 py-2"
                                    >
                                        <Dot tone={serviceTone(svc.state)} />
                                        <div className="min-w-0 flex-1">
                                            <p className="truncate text-sm font-medium text-slate-900">{svc.name}</p>
                                            <p className="truncate text-[11px] text-slate-500">
                                                {svc.kind}
                                                {svc.version ? ` ${svc.version}` : ''}
                                            </p>
                                        </div>
                                        {svc.protected && (
                                            <span className="text-violet-600" title={t('services.protectedHint')}>
                                                <IconShield size={14} />
                                            </span>
                                        )}
                                        {svc.maintenance && (
                                            <span className="text-violet-600" title={t('services.maintenance')}>
                                                <IconWrench size={14} />
                                            </span>
                                        )}
                                    </div>
                                ))}
                        </div>
                    )}
                </Card>
            </div>

            <div className="space-y-6">
                <Card
                    title={t('nav.security')}
                    actions={
                        <Link href={`/security?server=${server.id}`} className="link text-xs">
                            {t('common.view')}
                        </Link>
                    }
                >
                    {!security.software_at ? (
                        <p className="text-sm text-slate-500">{t('security.serverUnknown')}</p>
                    ) : security.critical + security.warning === 0 ? (
                        <p className="flex items-center gap-2 text-sm text-slate-600">
                            <span className="text-emerald-700">
                                <IconCheck size={16} />
                            </span>
                            {t('security.clean')}
                        </p>
                    ) : (
                        <div className="flex flex-wrap items-center gap-2">
                            {security.critical > 0 && (
                                <Badge tone="red">{t('security.nCritical', { n: security.critical })}</Badge>
                            )}
                            {security.warning > 0 && (
                                <Badge tone="amber">{t('security.nWarning', { n: security.warning })}</Badge>
                            )}
                        </div>
                    )}
                </Card>

                <Card title={t('sv.system')}>
                    <DescriptionList
                        rows
                        items={[
                            [t('server.hostname'), <span className="font-mono text-xs">{server.hostname || '—'}</span>],
                            [
                                t('servers.os'),
                                server.os_pretty ||
                                    [server.os_name, server.os_version].filter(Boolean).join(' ') ||
                                    '—',
                            ],
                            [t('server.kernel'), <span className="font-mono text-xs">{server.kernel || '—'}</span>],
                            [t('server.arch'), server.arch || '—'],
                            [t('server.agentVersion'), server.agent_version || '—'],
                            [t('server.systemd'), server.systemd_version || '—'],
                            [
                                t('server.lastSeen'),
                                <span title={formatDateTime(server.last_seen_at)}>
                                    {formatRelative(server.last_seen_at)}
                                </span>,
                            ],
                            [t('server.bootTime'), formatDateTime(server.boot_time)],
                        ]}
                    />
                    {(server.detectors ?? []).length > 0 && (
                        <div className="mt-4 flex flex-wrap gap-1.5 border-t border-slate-100 pt-4">
                            {(server.detectors ?? []).map((d) => (
                                <Badge key={d}>{d}</Badge>
                            ))}
                        </div>
                    )}
                </Card>
                <Card title={t('server.disks')}>
                    {snap?.disks && snap.disks.length > 0 ? (
                        <ul className="space-y-3.5">
                            {snap.disks.map((d) => (
                                <li key={d.mount}>
                                    <div className="mb-1.5 flex items-baseline justify-between gap-3 text-xs">
                                        <span className="truncate font-mono text-slate-700">{d.mount}</span>
                                        <span className="text-slate-500 tabular-nums">
                                            {formatBytes(d.used_bytes)} / {formatBytes(d.total_bytes)} ·{' '}
                                            <span className="font-semibold text-slate-800">
                                                {Math.round(d.percent)}%
                                            </span>
                                        </span>
                                    </div>
                                    <Bar value={d.percent} />
                                </li>
                            ))}
                        </ul>
                    ) : (
                        <p className="text-sm text-slate-500">{t('server.noSnapshot')}</p>
                    )}
                </Card>
            </div>
        </div>
    );
}

/* ---------------------------------------------------------------- services */

type ServiceFilter = 'all' | 'problems' | 'running' | 'missing';

function ServicesTab({
    server,
    services,
    onChart,
}: {
    server: Server;
    services: Service[];
    onChart: (id: number) => void;
}) {
    const t = useT();
    const [filter, setFilter] = useState<ServiceFilter>(services.some(isProblem) ? 'problems' : 'all');
    const [query, setQuery] = useState('');
    const update = (svc: Service, values: { auto_heal?: boolean; maintenance?: boolean }) =>
        router.patch(`/services/${svc.id}`, values, visit);
    const command = (svc: Service, action: 'restart' | 'reload') =>
        router.post(`/services/${svc.id}/commands`, { action }, visit);

    const counts = {
        all: services.length,
        problems: services.filter(isProblem).length,
        running: services.filter((s) => s.present && s.state === 'running').length,
        missing: services.filter((s) => !s.present).length,
    };
    const shown = services.filter((s) => {
        const q = query.trim().toLowerCase();
        if (q && ![s.name, s.kind, s.unit].some((v) => v?.toLowerCase().includes(q))) return false;
        if (filter === 'problems') return isProblem(s);
        if (filter === 'running') return s.present && s.state === 'running';
        if (filter === 'missing') return !s.present;
        return true;
    });
    const stateRank: Record<string, number> = { stopped: 0, degraded: 1, unknown: 2, running: 3 };
    const { rows, sort } = useSort(
        shown,
        {
            name: (s) => s.name,
            state: (s) => (s.present ? (stateRank[s.state] ?? 2) : 9),
            cpu: (s) => (s.last_sample_at ? s.cpu_percent : null),
            memory: (s) => (s.last_sample_at ? s.memory_bytes : null),
        },
        { key: 'state', dir: 'asc' },
    );

    if (services.length === 0) {
        return (
            <Card>
                <EmptyState title={t('services.empty')} icon={<IconCpu size={22} />} />
            </Card>
        );
    }
    const ruleHref = (svc: Service) =>
        `/rules/create?scope_type=service&scope_id=${svc.id}&return_to=${encodeURIComponent(`/servers/${server.id}?tab=rules`)}`;

    return (
        <Card padded={false}>
            <Toolbar>
                <SearchInput value={query} onChange={setQuery} className="w-full sm:w-64" />
                <FilterChips<ServiceFilter>
                    label={t('common.status')}
                    value={filter}
                    onChange={setFilter}
                    options={[
                        { value: 'all', label: t('sv.filter.all'), count: counts.all },
                        { value: 'problems', label: t('sv.filter.problems'), count: counts.problems, dot: 'red' },
                        { value: 'running', label: t('sv.filter.running'), count: counts.running, dot: 'green' },
                        ...(counts.missing > 0
                            ? [
                                  {
                                      value: 'missing' as const,
                                      label: t('sv.filter.missing'),
                                      count: counts.missing,
                                      dot: 'gray' as const,
                                  },
                              ]
                            : []),
                    ]}
                />
            </Toolbar>
            <p className="flex items-start gap-2 border-b border-slate-100 bg-slate-50/60 px-4 py-2.5 text-xs text-slate-500">
                <IconWrench size={14} />
                {t('sv.servicesHelp')}
            </p>
            {rows.length === 0 ? (
                <EmptyState title={t('sv.noMatch')} />
            ) : (
                <div className="overflow-x-auto">
                    <table className="table">
                        <thead>
                            <tr>
                                <SortTh sort={sort} k="name">
                                    {t('common.service')}
                                </SortTh>
                                <SortTh sort={sort} k="state">
                                    {t('services.state')}
                                </SortTh>
                                <SortTh sort={sort} k="cpu">
                                    {t('servers.cpu')}
                                </SortTh>
                                <SortTh sort={sort} k="memory">
                                    {t('servers.memory')}
                                </SortTh>
                                <th className="text-center!">{t('services.autoHeal')}</th>
                                <th className="text-center!">{t('services.maintenance')}</th>
                                <th className="text-end!">{t('common.actions')}</th>
                            </tr>
                        </thead>
                        <tbody>
                            {rows.map((svc) => (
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
                                        <div className="text-xs text-slate-500">
                                            {svc.kind}
                                            {svc.version ? ` ${svc.version}` : ''}
                                            {svc.unit ? <span className="font-mono"> · {svc.unit}</span> : ''}
                                        </div>
                                    </td>
                                    <td>
                                        <ServiceStateBadge state={svc.state} />
                                        {svc.state_changed_at && (
                                            <div className="mt-1 text-xs text-slate-400">
                                                {t('services.since', { time: formatRelative(svc.state_changed_at) })}
                                            </div>
                                        )}
                                    </td>
                                    <td className="text-xs text-slate-600 tabular-nums">
                                        {svc.last_sample_at ? `${formatNumber(svc.cpu_percent)}%` : '—'}
                                    </td>
                                    <td className="text-xs whitespace-nowrap text-slate-600 tabular-nums">
                                        {svc.last_sample_at ? formatBytes(svc.memory_bytes) : '—'}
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
                                        <div className="flex items-center justify-end gap-1">
                                            {svc.present && (
                                                <button
                                                    type="button"
                                                    className="btn btn-ghost btn-sm"
                                                    onClick={() => onChart(svc.id)}
                                                    title={t('services.chart')}
                                                    aria-label={`${t('services.chart')}: ${svc.name}`}
                                                >
                                                    <IconActivity size={14} />
                                                </button>
                                            )}
                                            <Link
                                                href={ruleHref(svc)}
                                                className="btn btn-ghost btn-sm"
                                                title={t('sv.ruleForService', { name: svc.name })}
                                                aria-label={t('sv.ruleForService', { name: svc.name })}
                                            >
                                                <IconRules size={14} />
                                            </Link>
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
            )}
        </Card>
    );
}

/* --------------------------------------------------------------- incidents */

function IncidentsTab({ server, incidents }: { server: Server; incidents: Incident[] }) {
    const t = useT();
    const [status, setStatus] = useState<'all' | 'open' | 'resolved'>(incidents.some(needsAttention) ? 'open' : 'all');
    const shown = incidents.filter((i) => status === 'all' || i.status === status);
    return (
        <Card padded={false}>
            <Toolbar>
                <FilterChips
                    label={t('common.status')}
                    value={status}
                    onChange={setStatus}
                    options={[
                        { value: 'all', label: t('sv.filter.all'), count: incidents.length },
                        {
                            value: 'open',
                            label: t('incident.open'),
                            count: incidents.filter(needsAttention).length,
                            dot: 'red',
                        },
                        {
                            value: 'resolved',
                            label: t('incident.resolved'),
                            count: incidents.filter((i) => i.status === 'resolved').length,
                            dot: 'green',
                        },
                    ]}
                />
                <span className="flex-1" />
                <Link href={`/incidents?status=all&server=${server.id}`} className="btn btn-ghost btn-sm">
                    {t('sv.openAll')}
                    <IconExternal size={13} />
                </Link>
            </Toolbar>
            {shown.length === 0 ? (
                <EmptyState title={t('incidents.empty')} icon={<IconCheck size={22} />} />
            ) : (
                <ul className="divide-y divide-slate-100">
                    {shown.map((i) => (
                        <li key={i.id}>
                            <Link
                                href={`/incidents/${i.id}`}
                                className="flex items-center gap-3 px-5 py-3 hover:bg-slate-50"
                            >
                                <Dot tone={i.status === 'open' ? severityTone(i.severity) : 'gray'} />
                                <div className="min-w-0 flex-1">
                                    <p className="truncate text-sm font-medium text-slate-900">{i.title}</p>
                                    <p className="truncate text-xs text-slate-500">
                                        {[i.service_key, i.rule_name].filter(Boolean).join(' · ') || '—'}
                                    </p>
                                </div>
                                <SeverityBadge severity={i.severity} />
                                <IncidentStatusBadge status={i.status} />
                                <span
                                    className="w-24 text-end text-xs whitespace-nowrap text-slate-500"
                                    title={formatDateTime(i.opened_at)}
                                >
                                    {formatRelative(i.opened_at)}
                                </span>
                            </Link>
                        </li>
                    ))}
                </ul>
            )}
        </Card>
    );
}

/* ------------------------------------------------------------------- rules */

function scopeTone(scope: string) {
    return scope === 'global' ? 'brand' : scope === 'group' ? 'blue' : scope === 'server' ? 'violet' : 'amber';
}

function RulesTab({ server, rules, refs }: { server: Server; rules: RuleDefinition[]; refs: RuleRef[] }) {
    const t = useT();
    const [query, setQuery] = useState('');
    const byUid = useMemo(() => new Map(refs.map((r) => [r.uid, r])), [refs]);
    const back = encodeURIComponent(`/servers/${server.id}?tab=rules`);
    const shown = rules.filter((r) => !query.trim() || r.name.toLowerCase().includes(query.trim().toLowerCase()));
    return (
        <Card padded={false}>
            <Toolbar>
                <SearchInput value={query} onChange={setQuery} className="w-full sm:w-64" />
                <span className="flex-1" />
                <Link
                    href={`/rules/create?scope_type=server&scope_id=${server.id}&return_to=${back}`}
                    className="btn btn-primary btn-sm"
                >
                    <IconPlus size={14} />
                    {t('sv.ruleForServer')}
                </Link>
            </Toolbar>
            <p className="border-b border-slate-100 bg-slate-50/60 px-4 py-2.5 text-xs text-slate-500">
                {t('sv.rulesIntro')}
            </p>
            {shown.length === 0 ? (
                <EmptyState title={t('server.noRules')} icon={<IconRules size={22} />} />
            ) : (
                <ul className="divide-y divide-slate-100">
                    {shown.map((r) => {
                        const ref = byUid.get(r.id);
                        return (
                            <li key={r.id} className="flex flex-wrap items-center gap-3 px-5 py-3">
                                <SeverityBadge severity={r.severity} />
                                <div className="min-w-0 flex-1">
                                    <p className="text-sm font-medium text-slate-900">{r.name}</p>
                                    <p className="text-xs text-slate-500">
                                        {describeTarget(t, r)} · {describeCondition(t, r)}{' '}
                                        <span className="text-slate-400">{t('rules.then')}</span>{' '}
                                        <span className="font-medium text-slate-600">{describeAction(t, r)}</span>
                                    </p>
                                </div>
                                {ref && (
                                    <Badge tone={scopeTone(ref.scope_type)}>
                                        {t.dynamic(`scope.${ref.scope_type}`, ref.scope_type)}
                                    </Badge>
                                )}
                                {ref && (
                                    <Link
                                        href={`/rules/${ref.id}/edit?return_to=${back}`}
                                        className="btn btn-ghost btn-sm"
                                        aria-label={`${t('common.edit')}: ${r.name}`}
                                        title={t('common.edit')}
                                    >
                                        <IconPencil size={14} />
                                    </Link>
                                )}
                            </li>
                        );
                    })}
                </ul>
            )}
        </Card>
    );
}

/* ------------------------------------------------------------------ alerts */

function RouteModal({
    server,
    options,
    open,
    onClose,
}: {
    server: Server;
    options: ChannelOption[];
    open: boolean;
    onClose: () => void;
}) {
    const t = useT();
    const usable = options.filter((o) => o.verified && o.enabled);
    const [channel, setChannel] = useState('');
    const form = useForm({
        scope_type: 'server',
        scope_id: String(server.id),
        min_severity: 'warning',
        events: [...EVENTS],
    });
    useEffect(() => {
        if (open) setChannel(usable[0] ? String(usable[0].id) : '');
        // only when the dialog opens
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [open]);
    const submit = (e: FormEvent) => {
        e.preventDefault();
        if (!channel) return;
        form.post(`/channels/${channel}/bindings`, {
            preserveScroll: true,
            preserveState: true,
            onSuccess: () => onClose(),
        });
    };
    const errors = form.errors as Record<string, string | undefined>;
    return (
        <Modal open={open} onClose={onClose} title={t('sv.route')} description={t('sv.routeHint')} size="lg">
            {options.length === 0 ? (
                <div className="space-y-3">
                    <p>{t('sv.noChannelsYet')}</p>
                    <Link href="/channels/create" className="btn btn-primary">
                        <IconPlus size={16} />
                        {t('ch.new')}
                    </Link>
                </div>
            ) : (
                <form onSubmit={submit} className="space-y-4">
                    <Field label={t('sv.channel')} htmlFor="route-channel" error={errors.scope_type}>
                        <select
                            id="route-channel"
                            className="input"
                            value={channel}
                            onChange={(e) => setChannel(e.target.value)}
                            required
                        >
                            {options.map((o) => (
                                <option key={o.id} value={o.id} disabled={!o.verified || !o.enabled}>
                                    {o.name} · {t.dynamic(`ch.type.${o.type}`, o.type)}
                                    {!o.verified
                                        ? ` (${t('sv.notVerified')})`
                                        : !o.enabled
                                          ? ` (${t('common.disabled')})`
                                          : ''}
                                </option>
                            ))}
                        </select>
                    </Field>
                    <Field label={t('ch.minSeverity')} htmlFor="route-sev">
                        <select
                            id="route-sev"
                            className="input"
                            value={form.data.min_severity}
                            onChange={(e) => form.setData('min_severity', e.target.value)}
                        >
                            {['info', 'warning', 'critical'].map((s) => (
                                <option key={s} value={s}>
                                    {t('ch.atLeast', { severity: t.dynamic(`severity.${s}`, s) })}
                                </option>
                            ))}
                        </select>
                    </Field>
                    <div>
                        <span className="label">{t('ch.events')}</span>
                        <div className="grid grid-cols-2 gap-2">
                            {EVENTS.map((ev) => (
                                <Checkbox
                                    key={ev}
                                    label={t.dynamic(`nevent.${ev}`, ev)}
                                    checked={form.data.events.includes(ev)}
                                    onChange={(on) =>
                                        form.setData(
                                            'events',
                                            on ? [...form.data.events, ev] : form.data.events.filter((x) => x !== ev),
                                        )
                                    }
                                />
                            ))}
                        </div>
                    </div>
                    {usable.length === 0 && <Alert tone="amber">{t('ch.verifyFirst')}</Alert>}
                    <div className="flex justify-end gap-2 pt-2">
                        <button type="button" className="btn btn-secondary" onClick={onClose}>
                            {t('common.cancel')}
                        </button>
                        <button
                            type="submit"
                            className="btn btn-primary"
                            disabled={form.processing || !channel || form.data.events.length === 0}
                        >
                            {t('sv.routeSubmit')}
                        </button>
                    </div>
                </form>
            )}
        </Modal>
    );
}

function AlertsTab({
    server,
    channels,
    options,
}: {
    server: Server;
    channels: EffectiveChannel[];
    options: ChannelOption[];
}) {
    const t = useT();
    const [open, setOpen] = useState(false);
    return (
        <Card padded={false}>
            <Toolbar>
                <p className="text-sm text-slate-600">{t('sv.alertsIntro')}</p>
                <span className="flex-1" />
                <Link href="/channels/create" className="btn btn-ghost btn-sm">
                    {t('ch.new')}
                </Link>
                <button type="button" className="btn btn-primary btn-sm" onClick={() => setOpen(true)}>
                    <IconPlus size={14} />
                    {t('sv.route')}
                </button>
            </Toolbar>
            {server.exclusive_channels && (
                <div className="border-b border-slate-100 px-4 py-2.5">
                    <Alert tone="violet">{t('sv.exclusiveOn')}</Alert>
                </div>
            )}
            {channels.length === 0 ? (
                <EmptyState
                    title={t('server.noChannels')}
                    description={t('sv.noChannelsHelp')}
                    icon={<IconBell size={22} />}
                >
                    <button type="button" className="btn btn-primary mt-2" onClick={() => setOpen(true)}>
                        <IconPlus size={16} />
                        {t('sv.route')}
                    </button>
                </EmptyState>
            ) : (
                <ul className="divide-y divide-slate-100">
                    {channels.map((c) => (
                        <li key={c.binding_id} className="flex flex-wrap items-center gap-3 px-5 py-3 text-sm">
                            <span className="flex size-8 items-center justify-center rounded-lg bg-slate-100 text-slate-500">
                                <IconBell size={16} />
                            </span>
                            <div className="min-w-0 flex-1">
                                <Link
                                    href={`/channels/${c.id}/edit`}
                                    className="font-medium text-slate-900 hover:text-brand-700"
                                >
                                    {c.name}
                                </Link>
                                <p className="text-xs text-slate-500">
                                    {t.dynamic(`ch.type.${c.type}`, c.type)} ·{' '}
                                    {c.scope_type === 'server'
                                        ? t('sv.direct')
                                        : t('sv.inherited', {
                                              scope: t.dynamic(`scope.${c.scope_type}`, c.scope_type),
                                          })}
                                </p>
                            </div>
                            <span className="text-xs text-slate-500">
                                {t('ch.atLeast', { severity: t.dynamic(`severity.${c.min_severity}`, c.min_severity) })}
                            </span>
                            {!c.healthy && <Badge tone="red">{t('ch.unhealthy')}</Badge>}
                            {c.scope_type === 'server' ? (
                                <ConfirmButton
                                    className="btn btn-ghost btn-sm text-red-700"
                                    message={t('sv.removeRouteConfirm', { name: c.name })}
                                    confirmLabel={t('sv.removeRoute')}
                                    onConfirm={() => router.delete(`/bindings/${c.binding_id}`, visit)}
                                    ariaLabel={t('sv.removeRoute')}
                                >
                                    <IconTrash size={14} />
                                </ConfirmButton>
                            ) : (
                                <span className="w-8" />
                            )}
                        </li>
                    ))}
                </ul>
            )}
            <RouteModal server={server} options={options} open={open} onClose={() => setOpen(false)} />
        </Card>
    );
}

/* ---------------------------------------------------------------- activity */

function ActivityTab({ commands }: { commands: AgentCommand[] }) {
    const t = useT();
    if (commands.length === 0) {
        return (
            <Card>
                <EmptyState title={t('server.noCommands')} icon={<IconTerminal size={22} />} />
            </Card>
        );
    }
    return (
        <Card title={t('server.commands')} padded={false}>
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
                        {commands.map((c) => (
                            <tr key={c.id}>
                                <td
                                    className="text-xs whitespace-nowrap text-slate-500"
                                    title={formatDateTime(c.created_at)}
                                >
                                    {formatRelative(c.created_at)}
                                </td>
                                <td className="text-xs font-medium">{t.dynamic(`action.${c.action}`, c.action)}</td>
                                <td className="font-mono text-xs">{c.service_key || '—'}</td>
                                <td>
                                    <Badge
                                        tone={
                                            c.status === 'failed' ? 'red' : c.status === 'succeeded' ? 'green' : 'gray'
                                        }
                                        dot
                                    >
                                        {t.dynamic(`cmd.${c.status}`, c.status || '—')}
                                    </Badge>
                                </td>
                                <td className="max-w-md truncate font-mono text-xs text-slate-600" title={c.result}>
                                    {c.result || '—'}
                                </td>
                            </tr>
                        ))}
                    </tbody>
                </table>
            </div>
        </Card>
    );
}

/* ---------------------------------------------------------------- settings */

function NewGroupInline({ onCreating }: { onCreating: (name: string | null) => void }) {
    const t = useT();
    const [open, setOpen] = useState(false);
    const form = useForm({ name: '', description: '', server_ids: [] as number[] });
    if (!open) {
        return (
            <button type="button" className="btn btn-ghost btn-sm mt-2" onClick={() => setOpen(true)}>
                <IconPlus size={14} />
                {t('sv.newGroup')}
            </button>
        );
    }
    const submit = () => {
        const name = form.data.name.trim();
        if (!name) return;
        onCreating(name);
        form.post('/groups', {
            preserveScroll: true,
            preserveState: true,
            onError: () => onCreating(null),
            onSuccess: () => {
                form.reset();
                setOpen(false);
            },
        });
    };
    return (
        <div className="mt-3 flex flex-wrap items-start gap-2">
            <div className="min-w-48 flex-1">
                <input
                    className={cx('input input-sm', form.errors.name && 'input-error')}
                    placeholder={t('sv.groupName')}
                    value={form.data.name}
                    autoFocus
                    onChange={(e) => form.setData('name', e.target.value)}
                    onKeyDown={(e) => {
                        if (e.key === 'Enter') {
                            e.preventDefault();
                            submit();
                        }
                        if (e.key === 'Escape') setOpen(false);
                    }}
                    aria-label={t('sv.groupName')}
                />
                {form.errors.name && <p className="mt-1 text-xs text-red-600">{form.errors.name}</p>}
            </div>
            <button type="button" className="btn btn-primary btn-sm" disabled={form.processing} onClick={submit}>
                {t('common.create')}
            </button>
            <button type="button" className="btn btn-ghost btn-sm" onClick={() => setOpen(false)}>
                {t('common.cancel')}
            </button>
        </div>
    );
}

function SettingsTab({ server, groups }: { server: Server; groups: ServerGroup[] }) {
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
    const pending = useRef<string | null>(null);
    useEffect(() => {
        if (!pending.current) return;
        const g = groups.find((x) => x.name === pending.current);
        if (g) {
            pending.current = null;
            form.setData('group_ids', [...new Set([...form.data.group_ids, g.id])]);
        }
        // runs when the group list reloads after a new group was created
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [groups]);

    const submit = (e: FormEvent) => {
        e.preventDefault();
        form.patch(`/servers/${server.id}`, { preserveScroll: true });
    };
    const errors = form.errors as Record<string, string | undefined>;
    const unitError = Object.entries(errors).find(([k]) => k.startsWith('custom_units'))?.[1];
    const groupError = Object.entries(errors).find(([k]) => k.startsWith('group_ids'))?.[1];

    return (
        <div className="grid grid-cols-1 gap-6 xl:grid-cols-3">
            <Card title={t('server.settings')} className="xl:col-span-2">
                <form onSubmit={submit} className="space-y-6">
                    <Field label={t('server.name')} htmlFor="srv-name" error={form.errors.name}>
                        <input
                            id="srv-name"
                            className="input max-w-md"
                            value={form.data.name}
                            onChange={(e) => form.setData('name', e.target.value)}
                            required
                        />
                    </Field>
                    <div>
                        <span className="label">{t('server.groups')}</span>
                        {groups.length === 0 ? (
                            <p className="text-sm text-slate-500">{t('server.noGroups')}</p>
                        ) : (
                            <div className="flex flex-wrap gap-2">
                                {groups.map((g) => {
                                    const on = form.data.group_ids.includes(g.id);
                                    return (
                                        <button
                                            key={g.id}
                                            type="button"
                                            className="chip"
                                            aria-pressed={on}
                                            onClick={() =>
                                                form.setData(
                                                    'group_ids',
                                                    on
                                                        ? form.data.group_ids.filter((id) => id !== g.id)
                                                        : [...form.data.group_ids, g.id],
                                                )
                                            }
                                        >
                                            {on && <IconCheck size={12} />}
                                            {g.name}
                                        </button>
                                    );
                                })}
                            </div>
                        )}
                        <NewGroupInline onCreating={(name) => (pending.current = name)} />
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
                            className="input max-w-md font-mono"
                            rows={3}
                            value={form.data.custom_units}
                            onChange={(e) => form.setData('custom_units', e.target.value)}
                        />
                    </Field>
                    <Checkbox
                        label={t('server.exclusiveChannels')}
                        hint={t('server.exclusiveHint')}
                        checked={form.data.exclusive_channels}
                        onChange={(v) => form.setData('exclusive_channels', v)}
                    />
                    <div className="border-t border-slate-100 pt-5">
                        <button type="submit" className="btn btn-primary" disabled={form.processing || !form.isDirty}>
                            {form.processing ? t('common.saving') : t('common.save')}
                        </button>
                    </div>
                </form>
            </Card>
            <Card title={t('sv.danger')} className="h-fit border-red-200">
                <p className="mb-4 text-sm text-slate-600">{t('sv.deleteHint')}</p>
                <ConfirmButton
                    className="btn btn-danger"
                    message={t('server.deleteConfirm', { name: server.name })}
                    confirmLabel={t('server.delete')}
                    onConfirm={() => router.delete(`/servers/${server.id}`)}
                >
                    <IconTrash size={16} />
                    {t('server.delete')}
                </ConfirmButton>
            </Card>
        </div>
    );
}

/* -------------------------------------------------------------------- page */

function tabLabel(t: Translate, id: Tab) {
    return t.dynamic(`sv.tab.${id}`, id);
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
    rule_refs,
    channel_options,
    top_processes,
    security,
}: Props) {
    const t = useT();
    usePoll(10000);
    const [tab, setTab] = useTab(TABS, 'overview');
    const [chartService, setChartService] = useState(0);
    const svcs = services ?? [];
    const incs = incidents ?? [];
    const openIncidents = incs.filter(needsAttention).length;
    const problems = svcs.filter(isProblem).length;

    const showChart = (id: number) => {
        setChartService(id);
        setTab('metrics');
    };

    const tabs = [
        { id: 'overview' as const, icon: IconDashboard },
        {
            id: 'services' as const,
            icon: IconCpu,
            count: problems || svcs.filter((s) => s.present).length,
            alert: problems > 0,
        },
        { id: 'metrics' as const, icon: IconActivity },
        { id: 'incidents' as const, icon: IconAlert, count: openIncidents || undefined, alert: openIncidents > 0 },
        { id: 'rules' as const, icon: IconRules, count: (rules ?? []).length },
        { id: 'alerts' as const, icon: IconBell, count: (channels ?? []).length },
        { id: 'activity' as const, icon: IconTerminal },
        { id: 'settings' as const, icon: IconSettings },
    ].map((x) => ({ ...x, label: tabLabel(t, x.id) }));

    return (
        <>
            <Head title={server.name} />
            <Hero server={server} connected={connected} services={svcs} openIncidents={openIncidents} onTab={setTab} />
            <Tabs tabs={tabs} value={tab} onChange={setTab} className="mb-6" />
            <div key={tab} className="animate-fade-in">
                {tab === 'overview' && (
                    <Overview
                        server={server}
                        services={svcs}
                        incidents={incs}
                        top={top_processes ?? []}
                        security={security}
                        onTab={setTab}
                    />
                )}
                {tab === 'services' && <ServicesTab server={server} services={svcs} onChart={showChart} />}
                {tab === 'metrics' && (
                    <MetricsPanel
                        serverId={server.id}
                        services={svcs}
                        service={chartService}
                        onServiceChange={setChartService}
                    />
                )}
                {tab === 'incidents' && <IncidentsTab server={server} incidents={incs} />}
                {tab === 'rules' && <RulesTab server={server} rules={rules ?? []} refs={rule_refs ?? []} />}
                {tab === 'alerts' && (
                    <AlertsTab server={server} channels={channels ?? []} options={channel_options ?? []} />
                )}
                {tab === 'activity' && <ActivityTab commands={commands ?? []} />}
                {tab === 'settings' && <SettingsTab server={server} groups={groups ?? []} />}
            </div>
        </>
    );
}
