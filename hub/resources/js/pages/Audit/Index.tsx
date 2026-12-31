import { Link, router } from '@inertiajs/react';
import { useState } from 'react';
import { FilterSelect, SearchInput, Toolbar } from '@/components/data';
import { IconAudit, IconX } from '@/components/icons';
import { Badge, Card, EmptyState, PageHeader, Pagination, type Tone } from '@/components/ui';
import { useT } from '@/i18n';
import { formatDateTime, formatRelative } from '@/lib/format';
import type { AuditEntry, Paginator } from '@/types';

interface Props {
    entries: Paginator<AuditEntry>;
    filters: { action: string };
}

/** Action prefixes the server filters on (it matches "action like prefix%"). */
const CATEGORIES = [
    'user.',
    'server.',
    'service.',
    'command.',
    'group.',
    'rule.',
    'channel.',
    'binding.',
    'enrollment.',
    'incident.',
    'security.',
    'settings.',
    'templates.',
] as const;

function actionTone(action: string): Tone {
    if (action.endsWith('failed') || action.endsWith('.deleted')) return 'red';
    if (action.endsWith('.created') || action.endsWith('.enrolled') || action === 'setup.completed') return 'green';
    if (action.endsWith('.updated') || action.endsWith('.reset') || action.endsWith('changed')) return 'blue';
    if (action.startsWith('command.')) return 'violet';
    return 'gray';
}

function subjectHref(e: AuditEntry): string | null {
    if (!e.subject_id && e.subject_type !== 'settings') return null;
    switch (e.subject_type) {
        case 'server':
            return `/servers/${e.subject_id}`;
        case 'channel':
            return e.action === 'channel.deleted' ? null : `/channels/${e.subject_id}/edit`;
        case 'group':
            return '/groups';
        case 'rule':
            return '/rules';
        case 'user':
            return '/users';
        case 'settings':
            return e.subject_id === 'notification_templates' ? '/notification-templates' : '/settings';
        default:
            return null;
    }
}

function Details({ details }: { details: Record<string, unknown> | null }) {
    if (!details || Object.keys(details).length === 0) {
        return <span className="text-slate-400">—</span>;
    }
    const scalars = Object.entries(details).filter(([, v]) => v === null || typeof v !== 'object');
    const text = JSON.stringify(details);
    return (
        <details className="group max-w-sm">
            <summary className="flex cursor-pointer list-none flex-wrap gap-1 [&::-webkit-details-marker]:hidden">
                {scalars.length > 0 ? (
                    scalars.slice(0, 3).map(([k, v]) => (
                        <span
                            key={k}
                            className="inline-flex max-w-full items-center rounded bg-slate-50 px-1.5 py-0.5 text-[11px] ring-1 ring-slate-200 ring-inset"
                        >
                            <span className="text-slate-400">{k}</span>
                            <span className="mx-1 text-slate-400">=</span>
                            <span className="truncate font-mono text-slate-700">{String(v)}</span>
                        </span>
                    ))
                ) : (
                    <span className="truncate font-mono text-xs text-slate-500">
                        {text.length > 60 ? `${text.slice(0, 60)}…` : text}
                    </span>
                )}
            </summary>
            <pre className="mt-2 max-h-64 overflow-auto rounded-md bg-slate-50 p-2 font-mono text-[11px] text-slate-700 ring-1 ring-slate-200 ring-inset">
                {JSON.stringify(details, null, 2)}
            </pre>
        </details>
    );
}

export default function AuditIndex({ entries, filters }: Props) {
    const t = useT();
    const [query, setQuery] = useState('');
    const all = entries.data ?? [];
    const action = filters.action ?? '';
    const category = (CATEGORIES as readonly string[]).includes(action) ? action : '';

    const filterBy = (next: string) =>
        router.get('/audit', next ? { action: next } : {}, {
            preserveState: true,
            preserveScroll: true,
            replace: true,
        });

    const q = query.trim().toLowerCase();
    const rows = q
        ? all.filter((e) =>
              [
                  e.action,
                  e.user?.name,
                  e.user?.email,
                  e.subject_type,
                  e.subject_id,
                  e.ip,
                  JSON.stringify(e.details ?? {}),
              ]
                  .join(' ')
                  .toLowerCase()
                  .includes(q),
          )
        : all;

    return (
        <>
            <PageHeader title={t('audit.title')} description={t('audit.intro')} icon={<IconAudit size={20} />} />

            <Card padded={false} className="animate-fade-in overflow-hidden">
                <Toolbar>
                    <SearchInput
                        value={query}
                        onChange={setQuery}
                        placeholder={t('audit.searchPage')}
                        className="w-full sm:w-72"
                    />
                    <FilterSelect label={t('audit.action')} value={category} onChange={filterBy}>
                        <option value="">{t('audit.anyAction')}</option>
                        {CATEGORIES.map((c) => (
                            <option key={c} value={c}>
                                {t.dynamic(`audit.cat.${c.slice(0, -1)}`, c.slice(0, -1))}
                            </option>
                        ))}
                    </FilterSelect>
                    {action && !category && (
                        <span className="inline-flex items-center gap-1 rounded-full bg-brand-50 py-0.5 ps-2.5 pe-1 font-mono text-xs text-brand-800 ring-1 ring-brand-600/20 ring-inset">
                            {action}
                            <button
                                type="button"
                                onClick={() => filterBy('')}
                                className="rounded-full p-0.5 hover:bg-brand-100"
                                aria-label={t('common.clear')}
                            >
                                <IconX size={12} />
                            </button>
                        </span>
                    )}
                    {q && (
                        <span className="ms-auto text-xs text-slate-500 tabular-nums">
                            {t('audit.matches', { n: rows.length, total: all.length })}
                        </span>
                    )}
                </Toolbar>

                {rows.length === 0 ? (
                    <EmptyState
                        title={q || action ? t('audit.noMatch') : t('audit.empty')}
                        icon={<IconAudit size={22} />}
                    />
                ) : (
                    <div className="overflow-x-auto">
                        <table className="table">
                            <thead>
                                <tr>
                                    <th>{t('common.time')}</th>
                                    <th>{t('common.user')}</th>
                                    <th>{t('audit.action')}</th>
                                    <th>{t('audit.subject')}</th>
                                    <th>{t('common.details')}</th>
                                    <th>{t('audit.ip')}</th>
                                </tr>
                            </thead>
                            <tbody>
                                {rows.map((e) => {
                                    const href = subjectHref(e);
                                    const subject = e.subject_type
                                        ? `${e.subject_type}${e.subject_id ? ` #${e.subject_id}` : ''}`
                                        : '';
                                    return (
                                        <tr key={e.id}>
                                            <td className="text-xs whitespace-nowrap text-slate-500">
                                                <time dateTime={e.created_at} title={formatDateTime(e.created_at)}>
                                                    {formatRelative(e.created_at)}
                                                </time>
                                            </td>
                                            <td className="text-sm whitespace-nowrap">
                                                {e.user ? (
                                                    <span className="text-slate-800">{e.user.name}</span>
                                                ) : (
                                                    <span className="text-slate-400">{t('common.system')}</span>
                                                )}
                                            </td>
                                            <td>
                                                <button
                                                    type="button"
                                                    onClick={() => filterBy(e.action)}
                                                    title={t('audit.filterThis')}
                                                    className="rounded-full transition-opacity hover:opacity-80"
                                                >
                                                    <Badge tone={actionTone(e.action)}>
                                                        <span className="font-mono">{e.action}</span>
                                                    </Badge>
                                                </button>
                                            </td>
                                            <td className="font-mono text-xs whitespace-nowrap text-slate-600">
                                                {!subject ? (
                                                    <span className="text-slate-400">—</span>
                                                ) : href ? (
                                                    <Link href={href} className="hover:text-brand-700 hover:underline">
                                                        {subject}
                                                    </Link>
                                                ) : (
                                                    subject
                                                )}
                                            </td>
                                            <td>
                                                <Details details={e.details} />
                                            </td>
                                            <td className="font-mono text-xs text-slate-500">{e.ip || '—'}</td>
                                        </tr>
                                    );
                                })}
                            </tbody>
                        </table>
                    </div>
                )}
                <Pagination paginator={entries} />
            </Card>
        </>
    );
}
