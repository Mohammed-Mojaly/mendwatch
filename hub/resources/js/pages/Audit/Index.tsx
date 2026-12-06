import { router } from '@inertiajs/react';
import { type FormEvent, useState } from 'react';
import { IconSearch } from '@/components/icons';
import { Card, EmptyState, PageHeader, Pagination } from '@/components/ui';
import { useT } from '@/i18n';
import { formatDateTime, formatRelative } from '@/lib/format';
import type { AuditEntry, Paginator } from '@/types';

interface Props {
    entries: Paginator<AuditEntry>;
    filters: { action: string };
}

function Details({ details }: { details: Record<string, unknown> | null }) {
    if (!details || Object.keys(details).length === 0) {
        return <span className="text-slate-400">—</span>;
    }
    const text = JSON.stringify(details);
    return (
        <details className="max-w-md">
            <summary className="cursor-pointer truncate font-mono text-xs text-slate-500" dir="ltr">
                {text.length > 80 ? `${text.slice(0, 80)}…` : text}
            </summary>
            <pre
                className="mt-2 max-h-64 overflow-auto rounded bg-slate-50 p-2 font-mono text-[11px] text-slate-700"
                dir="ltr"
            >
                {JSON.stringify(details, null, 2)}
            </pre>
        </details>
    );
}

export default function AuditIndex({ entries, filters }: Props) {
    const t = useT();
    const [action, setAction] = useState(filters.action ?? '');
    const rows = entries.data ?? [];

    const submit = (e: FormEvent) => {
        e.preventDefault();
        router.get('/audit', action.trim() ? { action: action.trim() } : {}, { preserveState: true, replace: true });
    };

    return (
        <>
            <PageHeader title={t('audit.title')} />

            <form onSubmit={submit} className="mb-4 flex flex-wrap items-center gap-2">
                <div className="relative w-full sm:w-80">
                    <span className="pointer-events-none absolute inset-y-0 start-3 flex items-center text-slate-400">
                        <IconSearch size={16} />
                    </span>
                    <input
                        type="search"
                        className="input ps-9 font-mono"
                        dir="ltr"
                        placeholder={t('audit.filterPlaceholder')}
                        value={action}
                        onChange={(e) => setAction(e.target.value)}
                        aria-label={t('audit.action')}
                    />
                </div>
                <button type="submit" className="btn btn-secondary">
                    {t('common.search')}
                </button>
                {filters.action && (
                    <button
                        type="button"
                        className="btn btn-ghost btn-sm"
                        onClick={() => {
                            setAction('');
                            router.get('/audit', {}, { preserveState: true, replace: true });
                        }}
                    >
                        {t('common.clear')}
                    </button>
                )}
            </form>

            <Card padded={false}>
                {rows.length === 0 ? (
                    <EmptyState title={t('audit.empty')} />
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
                                {rows.map((e) => (
                                    <tr key={e.id}>
                                        <td
                                            className="text-xs whitespace-nowrap text-slate-500"
                                            title={formatRelative(e.created_at, t.locale)}
                                        >
                                            {formatDateTime(e.created_at, t.locale)}
                                        </td>
                                        <td className="text-sm">
                                            {e.user?.name ?? (
                                                <span className="text-slate-400">{t('common.system')}</span>
                                            )}
                                        </td>
                                        <td>
                                            <button
                                                type="button"
                                                className="font-mono text-xs text-brand-700 hover:underline"
                                                onClick={() => {
                                                    setAction(e.action);
                                                    router.get('/audit', { action: e.action }, { preserveState: true });
                                                }}
                                            >
                                                {e.action}
                                            </button>
                                        </td>
                                        <td className="font-mono text-xs text-slate-600" dir="ltr">
                                            {e.subject_type
                                                ? `${e.subject_type}${e.subject_id ? `#${e.subject_id}` : ''}`
                                                : '—'}
                                        </td>
                                        <td>
                                            <Details details={e.details} />
                                        </td>
                                        <td className="font-mono text-xs text-slate-500" dir="ltr">
                                            {e.ip || '—'}
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </div>
                )}
                <Pagination paginator={entries} />
            </Card>
        </>
    );
}
