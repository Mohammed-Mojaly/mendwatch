import { Link, router, usePoll } from '@inertiajs/react';
import { type ReactNode, useEffect, useRef, useState } from 'react';
import { FilterChips, FilterSelect, SearchInput, Toolbar } from '@/components/data';
import {
    IconChevronDown,
    IconCopy,
    IconDownload,
    IconExternal,
    IconRefresh,
    IconServer,
    IconShield,
} from '@/components/icons';
import { Alert, Badge, Card, ConfirmButton, CopyButton, cx, Dot, EmptyState, PageHeader } from '@/components/ui';
import { type TranslationKey, useT } from '@/i18n';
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

interface Filters {
    show: string;
    server: number;
    kind: string;
    search: string;
    page: number;
}

interface Props {
    report: {
        critical: number;
        warning: number;
        listed: number;
        ignored: number;
        exploited: number;
        end_of_life: number;
        total: number;
        page: number;
        pages: number;
        packages: SecurityPackage[];
    };
    filters: Filters;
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

function queryOf(f: Filters): Record<string, string> {
    const query: Record<string, string> = {};
    if (f.show) query.show = f.show;
    if (f.server) query.server = String(f.server);
    if (f.kind) query.kind = f.kind;
    if (f.search) query.search = f.search;
    if (f.page > 1) query.page = String(f.page);
    return query;
}

/** Downloads the listed packages, on every page, with the current filters. */
function ExportMenu({ filters, disabled }: { filters: Filters; disabled: boolean }) {
    const t = useT();
    const [open, setOpen] = useState(false);
    const [copied, setCopied] = useState<'' | 'done' | 'failed'>('');
    const ref = useRef<HTMLDivElement>(null);

    useEffect(() => {
        if (!open) return;
        const close = (e: MouseEvent | KeyboardEvent) => {
            if (e instanceof KeyboardEvent ? e.key === 'Escape' : !ref.current?.contains(e.target as Node)) {
                setOpen(false);
            }
        };
        document.addEventListener('mousedown', close);
        document.addEventListener('keydown', close);
        return () => {
            document.removeEventListener('mousedown', close);
            document.removeEventListener('keydown', close);
        };
    }, [open]);

    const href = (format: string) =>
        `/security/export?${new URLSearchParams({ ...queryOf({ ...filters, page: 0 }), format }).toString()}`;
    const copy = async () => {
        try {
            const res = await fetch(href('md'));
            if (!res.ok) throw new Error(res.statusText);
            await navigator.clipboard.writeText(await res.text());
            setCopied('done');
        } catch {
            setCopied('failed');
        }
        setTimeout(() => setCopied(''), 3000);
    };
    const files: { format: string; label: TranslationKey; hint: TranslationKey }[] = [
        { format: 'xlsx', label: 'security.export.xlsx', hint: 'security.export.xlsxHint' },
        { format: 'md', label: 'security.export.md', hint: 'security.export.mdHint' },
        { format: 'json', label: 'security.export.json', hint: 'security.export.jsonHint' },
    ];
    const item = 'flex w-full items-start gap-3 px-4 py-2.5 text-start hover:bg-slate-50';
    const text = (label: string, hint: string): ReactNode => (
        <span>
            <span className="block text-sm font-medium text-slate-800">{label}</span>
            <span className="block text-xs text-slate-500">{hint}</span>
        </span>
    );

    return (
        <div className="relative" ref={ref}>
            <button
                type="button"
                className="btn btn-primary"
                aria-haspopup="menu"
                aria-expanded={open}
                disabled={disabled}
                onClick={() => setOpen((v) => !v)}
            >
                <IconDownload size={16} />
                {t('security.export')}
                <IconChevronDown size={14} />
            </button>
            {open && (
                <div
                    role="menu"
                    className="absolute start-0 z-30 mt-1 w-72 rounded-lg border border-slate-200 bg-white py-1 shadow-lg sm:start-auto sm:end-0"
                >
                    <p className="px-4 pt-2 pb-1 text-xs text-slate-500">{t('security.export.scope')}</p>
                    {files.map((f) => (
                        <a
                            key={f.format}
                            role="menuitem"
                            href={href(f.format)}
                            download
                            className={item}
                            onClick={() => setOpen(false)}
                        >
                            <span className="mt-0.5 text-slate-500">
                                <IconDownload size={15} />
                            </span>
                            {text(t(f.label), t(f.hint))}
                        </a>
                    ))}
                    <button type="button" role="menuitem" className={item} onClick={() => void copy()}>
                        <span className="mt-0.5 text-slate-500">
                            <IconCopy size={15} />
                        </span>
                        {text(
                            copied === 'done'
                                ? t('common.copied')
                                : copied === 'failed'
                                  ? t('security.export.copyFailed')
                                  : t('security.export.copy'),
                            t('security.export.copyHint'),
                        )}
                    </button>
                </div>
            )}
        </div>
    );
}

function PackageRow({ p, ignored }: { p: SecurityPackage; ignored: boolean }) {
    const t = useT();
    const [open, setOpen] = useState(false);
    const first = p.findings[0];
    const ignore = (everywhere: boolean) => router.post('/security/ignores', { finding: first.id, everywhere }, visit);

    return (
        <li>
            <button
                type="button"
                className="flex w-full items-center gap-3 px-4 py-2.5 text-start hover:bg-slate-50 sm:px-5"
                aria-expanded={open}
                onClick={() => setOpen((v) => !v)}
            >
                <Dot tone={p.level === 'critical' ? 'red' : p.level === 'warning' ? 'amber' : 'gray'} />
                <span className="sr-only">
                    {p.level ? t.dynamic(`severity.${p.level}`, p.level) : t('security.listed')}
                </span>
                <span className="grid min-w-0 flex-1 grid-cols-1 gap-x-4 gap-y-0.5 md:grid-cols-12 md:items-center">
                    <span className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 md:col-span-5">
                        <span className="font-mono text-[13px] font-semibold break-all text-slate-900">
                            {p.package}
                        </span>
                        {p.exploited && <Badge tone="red">{t('security.exploited')}</Badge>}
                        {p.end_of_life && <Badge tone="violet">{t('security.endOfLife')}</Badge>}
                    </span>
                    <span className="min-w-0 truncate text-xs text-slate-500 md:col-span-4">
                        <span className="font-medium text-slate-700">{p.server_name}</span> · {p.target_name}
                    </span>
                    <span className="min-w-0 truncate font-mono text-xs text-slate-600 md:col-span-3">
                        {p.version}
                        {p.fixed_version && (
                            <>
                                {' → '}
                                <span className="font-semibold text-emerald-800">{p.fixed_version}</span>
                            </>
                        )}
                    </span>
                </span>
                <span className={cx('shrink-0 text-slate-400 transition-transform', open && 'rotate-180')}>
                    <IconChevronDown size={16} />
                </span>
            </button>
            {open && (
                <div className="space-y-3 border-t border-slate-100 bg-slate-50/50 px-4 py-4 sm:px-5">
                    <div className="flex flex-wrap items-center justify-between gap-3 text-xs text-slate-500">
                        <span className="min-w-0">
                            <Link
                                href={`/servers/${p.server_id}`}
                                className="inline-flex items-center gap-1 font-medium text-slate-700 hover:text-brand-700"
                            >
                                <IconServer size={13} />
                                {p.server_name}
                            </Link>
                            {p.path && <span className="ms-2 font-mono break-all">{p.path}</span>}
                            {!p.fixed_version && !p.end_of_life && (
                                <span className="ms-2">· {t('security.noFix')}</span>
                            )}
                        </span>
                        <span className="flex flex-wrap items-center gap-1">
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
                                        className="btn btn-secondary btn-sm"
                                        title={t('security.ignoreTitle', { name: p.package })}
                                        message={t('security.ignoreHereHint', {
                                            server: p.server_name,
                                            target: p.target_name,
                                        })}
                                        confirmLabel={t('security.ignoreHere')}
                                        onConfirm={() => ignore(false)}
                                    >
                                        {t('security.ignoreHere')}
                                    </ConfirmButton>
                                    <ConfirmButton
                                        danger={false}
                                        className="btn btn-secondary btn-sm"
                                        title={t('security.ignoreTitle', { name: p.package })}
                                        message={t('security.ignoreEverywhereHint')}
                                        confirmLabel={t('security.ignoreEverywhere')}
                                        onConfirm={() => ignore(true)}
                                    >
                                        {t('security.ignoreEverywhere')}
                                    </ConfirmButton>
                                </>
                            )}
                        </span>
                    </div>
                    {p.command && !ignored && (
                        <div className="flex items-center gap-2 rounded-lg bg-white px-3 py-2 ring-1 ring-slate-200 ring-inset">
                            <code className="min-w-0 flex-1 overflow-x-auto font-mono text-xs whitespace-nowrap text-slate-700">
                                {p.command}
                            </code>
                            <CopyButton text={p.command} />
                        </div>
                    )}
                    <ul className="max-h-96 divide-y divide-slate-100 overflow-y-auto rounded-lg border border-slate-200 bg-white">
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
                </div>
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

    const [search, setSearch] = useState(filters.search ?? '');
    const apply = (next: Partial<Filters>) =>
        router.get('/security', queryOf({ ...filters, search, page: 1, ...next }), { ...visit, replace: true });
    useEffect(() => {
        if (search === (filters.search ?? '')) return;
        const timer = setTimeout(() => apply({ search }), 350);
        return () => clearTimeout(timer);
        // Only typing starts a search.
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [search]);
    const filtered = Boolean(filters.server || filters.kind || filters.search);

    const list = servers ?? [];
    const silent = list.filter((s) => !s.software_at);
    const covered = list.length - silent.length;
    const empty = !enabled
        ? { title: t('security.off'), hint: undefined }
        : covered === 0
          ? { title: t('security.noInventory'), hint: t('security.noInventoryHint') }
          : !scanned_at
            ? { title: t('security.firstScan'), hint: t('security.firstScanHint') }
            : filtered || (filters.show && !['listed', 'ignored'].includes(filters.show))
              ? { title: t('security.noMatch'), hint: undefined }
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
                    <>
                        {enabled && (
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
                        )}
                        <ExportMenu filters={filters} disabled={report.total === 0} />
                    </>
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

            <div className="grid grid-cols-1 items-start gap-6 xl:grid-cols-4">
                <Card padded={false} className="min-w-0 animate-fade-in overflow-hidden xl:col-span-3">
                    <Toolbar>
                        <FilterChips
                            label={t('security.show')}
                            value={filters.show ?? ''}
                            onChange={(show) => apply({ show })}
                            options={[
                                {
                                    value: '',
                                    label: t('security.needsAction'),
                                    count: report.critical + report.warning,
                                },
                                {
                                    value: 'critical',
                                    label: t('severity.critical'),
                                    count: report.critical,
                                    dot: 'red',
                                },
                                {
                                    value: 'warning',
                                    label: t('severity.warning'),
                                    count: report.warning,
                                    dot: 'amber',
                                },
                                {
                                    value: 'exploited',
                                    label: t('security.exploited'),
                                    count: report.exploited,
                                    dot: 'red',
                                },
                                {
                                    value: 'end_of_life',
                                    label: t('security.endOfLife'),
                                    count: report.end_of_life,
                                    dot: 'violet',
                                },
                                { value: 'listed', label: t('security.listed'), count: report.listed, dot: 'gray' },
                                { value: 'ignored', label: t('security.ignored'), count: report.ignored },
                            ]}
                        />
                        <div className="flex w-full flex-wrap items-center gap-2">
                            <SearchInput
                                className="min-w-48 flex-1"
                                value={search}
                                onChange={setSearch}
                                placeholder={t('security.search')}
                            />
                            <FilterSelect
                                label={t('security.kind')}
                                value={filters.kind ?? ''}
                                onChange={(kind) => apply({ kind })}
                            >
                                <option value="">{t('security.kind.all')}</option>
                                <option value="app">{t('security.kind.app')}</option>
                                <option value="software">{t('security.kind.software')}</option>
                                <option value="system">{t('security.kind.system')}</option>
                            </FilterSelect>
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
                    {report.pages > 1 && (
                        <nav
                            className="flex items-center justify-between gap-3 border-t border-slate-200 px-4 py-3"
                            aria-label={t('security.pages')}
                        >
                            <p className="text-xs text-slate-500">
                                {t('security.pageOf', {
                                    page: report.page,
                                    pages: report.pages,
                                    total: report.total,
                                })}
                            </p>
                            <div className="flex gap-1">
                                <button
                                    type="button"
                                    className="btn btn-secondary btn-sm"
                                    disabled={report.page <= 1}
                                    onClick={() => apply({ page: report.page - 1 })}
                                >
                                    {t('common.previous')}
                                </button>
                                <button
                                    type="button"
                                    className="btn btn-secondary btn-sm"
                                    disabled={report.page >= report.pages}
                                    onClick={() => apply({ page: report.page + 1 })}
                                >
                                    {t('common.next')}
                                </button>
                            </div>
                        </nav>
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
