import { Link, router, usePoll } from '@inertiajs/react';
import { useState } from 'react';
import { FilterChips, FilterSelect, Toolbar } from '@/components/data';
import { IconChevronDown, IconExternal, IconRefresh, IconServer, IconShield } from '@/components/icons';
import { Alert, Badge, Card, ConfirmButton, CopyButton, cx, Dot, EmptyState, PageHeader } from '@/components/ui';
import { type Translate, useT } from '@/i18n';
import { formatDateTime, formatRelative } from '@/lib/format';

interface Problem {
    id: number;
    advisory: string;
    kind: string;
    severity: string;
    exploited: boolean;
    title: string;
    url: string;
    published_at: string | null;
}

interface SecurityPackage {
    server_id: number;
    server_name: string;
    target_id: number;
    target_name: string;
    target_kind: string;
    path: string;
    ecosystem: string;
    package: string;
    version: string;
    fixed_version: string;
    /** critical, warning, or empty when it is only listed. */
    level: string;
    exploited: boolean;
    end_of_life: boolean;
    /** Empty when there is no safe command to suggest. */
    command: string;
    findings: Problem[];
}

interface Source {
    name: string;
    checked_at: string;
    succeeded_at: string | null;
    error: string;
}

interface ServerRow {
    id: number;
    name: string;
    agent_version: string;
    software_at: string | null;
}

interface Props {
    report: {
        critical: number;
        warning: number;
        listed: number;
        ignored: number;
        total: number;
        packages: SecurityPackage[];
    };
    filters: { show: string; server: number };
    sources: Source[] | null;
    servers: ServerRow[] | null;
    scanned_at: string | null;
    pending: boolean;
    enabled: boolean;
}

const visit = { preserveScroll: true, preserveState: true } as const;

function severityColor(severity: string): string {
    return severity === 'critical' || severity === 'high'
        ? 'text-red-700'
        : severity === 'medium'
          ? 'text-amber-700'
          : 'text-slate-600';
}

/** Advisory links come from public feeds: only web addresses become links. */
const isWebUrl = (url: string) => /^https?:\/\//i.test(url);

function Count({ label, value, tone }: { label: string; value: number; tone: string }) {
    return (
        <div className="px-5 py-4">
            <p className="text-xs text-slate-500">{label}</p>
            <p className={cx('mt-1 text-2xl font-semibold tabular-nums', value > 0 ? tone : 'text-slate-400')}>
                {value}
            </p>
        </div>
    );
}

function LevelBadge({ p, t }: { p: SecurityPackage; t: Translate }) {
    if (p.level === 'critical') return <Badge tone="red">{t('severity.critical')}</Badge>;
    if (p.level === 'warning') return <Badge tone="amber">{t('severity.warning')}</Badge>;
    return <Badge tone="gray">{t('security.listed')}</Badge>;
}

function PackageRow({ p, ignored }: { p: SecurityPackage; ignored: boolean }) {
    const t = useT();
    const [open, setOpen] = useState(false);
    const first = p.findings[0];
    const ignore = (everywhere: boolean) => router.post('/security/ignores', { finding: first.id, everywhere }, visit);

    return (
        <li className="relative px-6 py-4">
            <span
                className={cx(
                    'absolute inset-y-4 start-0 w-1 rounded-e-full',
                    p.level === 'critical' ? 'bg-red-500' : p.level === 'warning' ? 'bg-amber-500' : 'bg-slate-300',
                )}
                aria-hidden="true"
            />
            <div className="flex flex-wrap items-start justify-between gap-x-6 gap-y-3">
                <div className="min-w-0 flex-1 basis-64">
                    <div className="flex flex-wrap items-center gap-2">
                        <span className="font-mono text-sm font-semibold break-all text-slate-900">{p.package}</span>
                        <LevelBadge p={p} t={t} />
                        {p.exploited && <Badge tone="red">{t('security.exploited')}</Badge>}
                        {p.end_of_life && <Badge tone="violet">{t('security.endOfLife')}</Badge>}
                    </div>
                    <p className="mt-1 flex flex-wrap items-center gap-x-1.5 gap-y-0.5 text-xs text-slate-500">
                        <Link
                            href={`/servers/${p.server_id}`}
                            className="inline-flex items-center gap-1 font-medium text-slate-700 hover:text-brand-700"
                        >
                            <IconServer size={13} />
                            {p.server_name}
                        </Link>
                        <span aria-hidden="true">·</span>
                        <span className="break-all">{p.target_name}</span>
                        {p.path && p.path !== p.target_name && (
                            <span className="font-mono break-all text-slate-500">{p.path}</span>
                        )}
                    </p>
                    <p className="mt-2 text-sm">
                        <span className="text-slate-500">{t('security.installed')} </span>
                        <span className="font-mono text-slate-800">{p.version}</span>
                        {p.fixed_version ? (
                            <>
                                <span className="mx-2 text-slate-400" aria-hidden="true">
                                    →
                                </span>
                                <span className="text-slate-500">
                                    {p.end_of_life ? t('security.moveTo') : t('security.fixedIn')}{' '}
                                </span>
                                <span className="font-mono font-semibold text-emerald-800">{p.fixed_version}</span>
                            </>
                        ) : (
                            !p.end_of_life && <span className="ms-2 text-slate-500">· {t('security.noFix')}</span>
                        )}
                    </p>
                </div>
                <div className="flex flex-wrap items-center gap-2">
                    {ignored ? (
                        <button
                            type="button"
                            className="btn btn-secondary btn-sm"
                            onClick={() => router.delete(`/security/ignores/${first.id}`, visit)}
                        >
                            {t('security.unignore')}
                        </button>
                    ) : (
                        <>
                            <ConfirmButton
                                danger={false}
                                className="btn btn-ghost btn-sm"
                                title={t('security.ignoreTitle', { name: p.package })}
                                message={t('security.ignoreHereHint', { server: p.server_name, target: p.target_name })}
                                confirmLabel={t('security.ignoreHere')}
                                onConfirm={() => ignore(false)}
                            >
                                {t('security.ignoreHere')}
                            </ConfirmButton>
                            <ConfirmButton
                                danger={false}
                                className="btn btn-ghost btn-sm"
                                title={t('security.ignoreTitle', { name: p.package })}
                                message={t('security.ignoreEverywhereHint')}
                                confirmLabel={t('security.ignoreEverywhere')}
                                onConfirm={() => ignore(true)}
                            >
                                {t('security.ignoreEverywhere')}
                            </ConfirmButton>
                        </>
                    )}
                </div>
            </div>

            {p.command && !ignored && (
                <div className="mt-3 flex items-center gap-2 rounded-lg bg-slate-50 px-3 py-2 ring-1 ring-slate-200 ring-inset">
                    <code className="min-w-0 flex-1 overflow-x-auto font-mono text-xs whitespace-nowrap text-slate-700">
                        {p.command}
                    </code>
                    <CopyButton text={p.command} />
                </div>
            )}

            <button
                type="button"
                className="mt-3 inline-flex items-center gap-1 text-xs font-medium text-slate-600 hover:text-slate-900"
                aria-expanded={open}
                onClick={() => setOpen((v) => !v)}
            >
                <span className={cx('transition-transform', open && 'rotate-180')}>
                    <IconChevronDown size={14} />
                </span>
                {p.findings.length === 1 ? t('security.oneProblem') : t('security.problems', { n: p.findings.length })}
            </button>
            {open && (
                <ul className="mt-2 divide-y divide-slate-100 rounded-lg border border-slate-200">
                    {p.findings.map((f) => (
                        <li key={f.id} className="px-3 py-2.5 text-sm">
                            <p className="break-words text-slate-800">{f.title || f.advisory}</p>
                            <p className="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-xs text-slate-500">
                                {isWebUrl(f.url) ? (
                                    <a
                                        href={f.url}
                                        target="_blank"
                                        rel="noreferrer"
                                        className="link inline-flex items-center gap-1 font-mono"
                                    >
                                        {f.advisory}
                                        <IconExternal size={12} />
                                    </a>
                                ) : (
                                    <span className="font-mono">{f.advisory}</span>
                                )}
                                {f.severity && (
                                    <span className={cx('font-medium', severityColor(f.severity))}>
                                        {t.dynamic(`security.severity.${f.severity}`, f.severity)}
                                    </span>
                                )}
                                {f.exploited && (
                                    <span className="font-medium text-red-700">{t('security.exploited')}</span>
                                )}
                                {f.published_at && (
                                    <time dateTime={f.published_at} title={formatDateTime(f.published_at)}>
                                        {t('security.published', { time: formatRelative(f.published_at) })}
                                    </time>
                                )}
                            </p>
                        </li>
                    ))}
                </ul>
            )}
        </li>
    );
}

function Sources({ sources }: { sources: Source[] }) {
    const t = useT();
    return (
        <Card title={t('security.sources')} description={t('security.sourcesHint')} padded={false}>
            {sources.length === 0 ? (
                <p className="px-5 py-4 text-sm text-slate-500">{t('security.sourcesEmpty')}</p>
            ) : (
                <ul className="divide-y divide-slate-100">
                    {sources.map((s) => (
                        <li key={s.name} className="px-5 py-3">
                            <div className="flex items-center gap-2.5 text-sm">
                                <Dot tone={s.error ? 'red' : 'green'} />
                                <span className="min-w-0 flex-1 font-medium text-slate-800">
                                    {t.dynamic(`security.source.${s.name}`, s.name)}
                                </span>
                                <span className="text-xs text-slate-500" title={formatDateTime(s.succeeded_at)}>
                                    {s.succeeded_at ? formatRelative(s.succeeded_at) : t('common.never')}
                                </span>
                            </div>
                            {s.error && <p className="mt-1 text-xs break-words text-red-700">{s.error}</p>}
                        </li>
                    ))}
                </ul>
            )}
        </Card>
    );
}

export default function SecurityIndex({ report, filters, sources, servers, scanned_at, pending, enabled }: Props) {
    const t = useT();
    usePoll(15000);

    const apply = (next: Partial<Props['filters']>) => {
        const merged = { ...filters, ...next };
        const query: Record<string, string> = {};
        if (merged.show) query.show = merged.show;
        if (merged.server) query.server = String(merged.server);
        router.get('/security', query, { ...visit, replace: true });
    };

    const list = servers ?? [];
    const silent = list.filter((s) => !s.software_at);
    const covered = list.length - silent.length;
    const empty = !enabled
        ? { title: t('security.off'), hint: undefined }
        : covered === 0
          ? { title: t('security.noInventory'), hint: t('security.noInventoryHint') }
          : !scanned_at
            ? { title: t('security.firstScan'), hint: t('security.firstScanHint') }
            : filters.show === 'ignored'
              ? { title: t('security.noneIgnored'), hint: undefined }
              : filters.show === 'listed'
                ? { title: t('security.noneListed'), hint: undefined }
                : { title: t('security.clean'), hint: t('security.cleanHint') };

    return (
        <>
            <PageHeader
                title={t('security.title')}
                description={t('security.intro')}
                icon={<IconShield size={20} />}
                actions={
                    enabled && (
                        <button
                            type="button"
                            className="btn btn-secondary"
                            disabled={pending}
                            onClick={() => router.post('/security/scans', {}, visit)}
                        >
                            <span className={pending ? 'animate-spin' : undefined}>
                                <IconRefresh size={16} />
                            </span>
                            {pending ? t('security.checking') : t('security.checkNow')}
                        </button>
                    )
                }
            >
                {enabled && scanned_at && (
                    <p className="mt-1.5 text-xs text-slate-500" title={formatDateTime(scanned_at)}>
                        {t('security.lastCheck', { time: formatRelative(scanned_at) })}
                    </p>
                )}
            </PageHeader>

            <div className="mb-6 space-y-3 empty:hidden">
                {!enabled && (
                    <Alert>
                        {t('security.disabled')}{' '}
                        <Link href="/settings" className="font-medium underline">
                            {t('nav.settings')}
                        </Link>
                    </Alert>
                )}
                {enabled && silent.length > 0 && (
                    <Alert>
                        {t('security.oldAgents')}{' '}
                        {silent.map((s, i) => (
                            <span key={s.id}>
                                {i > 0 && ', '}
                                <Link href={`/servers/${s.id}`} className="font-medium underline">
                                    {s.name}
                                </Link>
                                {s.agent_version && ` (${s.agent_version})`}
                            </span>
                        ))}
                    </Alert>
                )}
            </div>

            <div className="card mb-6 grid animate-fade-in grid-cols-2 divide-slate-100 md:grid-cols-4 md:divide-x">
                <Count label={t('severity.critical')} value={report.critical} tone="text-red-700" />
                <Count label={t('severity.warning')} value={report.warning} tone="text-amber-700" />
                <Count label={t('security.listed')} value={report.listed} tone="text-slate-900" />
                <Count label={t('security.ignored')} value={report.ignored} tone="text-slate-900" />
            </div>

            <div className="grid grid-cols-1 items-start gap-6 xl:grid-cols-4">
                <Card padded={false} className="min-w-0 animate-fade-in overflow-hidden xl:col-span-3">
                    <Toolbar>
                        <FilterChips
                            label={t('security.show')}
                            value={filters.show ?? ''}
                            onChange={(show) => apply({ show })}
                            options={[
                                { value: '', label: t('security.needsAction'), dot: 'red' },
                                { value: 'listed', label: t('security.listed') },
                                { value: 'ignored', label: t('security.ignored') },
                            ]}
                        />
                        <div className="ms-auto">
                            <FilterSelect
                                label={t('common.server')}
                                value={filters.server ? String(filters.server) : ''}
                                onChange={(v) => apply({ server: Number(v) || 0 })}
                            >
                                <option value="">{t('incidents.anyServer')}</option>
                                {list.map((s) => (
                                    <option key={s.id} value={s.id}>
                                        {s.name}
                                    </option>
                                ))}
                            </FilterSelect>
                        </div>
                    </Toolbar>
                    {filters.show === 'listed' && report.packages.length > 0 && (
                        <p className="border-b border-slate-100 px-6 py-3 text-xs text-slate-500">
                            {t('security.listedHint')}
                        </p>
                    )}
                    {report.packages.length === 0 ? (
                        <EmptyState title={empty.title} description={empty.hint} icon={<IconShield size={22} />} />
                    ) : (
                        <ul className="divide-y divide-slate-100">
                            {report.packages.map((p) => (
                                <PackageRow key={p.findings[0].id} p={p} ignored={filters.show === 'ignored'} />
                            ))}
                        </ul>
                    )}
                    {report.total > report.packages.length && (
                        <p className="border-t border-slate-100 px-6 py-3 text-xs text-slate-500">
                            {t('security.limited', { n: report.packages.length, total: report.total })}
                        </p>
                    )}
                </Card>
                <div className="min-w-0 space-y-6">
                    <Sources sources={sources ?? []} />
                    <Card title={t('security.limits')}>
                        <p className="text-xs leading-relaxed text-slate-500">{t('security.limitsText')}</p>
                    </Card>
                </div>
            </div>
        </>
    );
}
