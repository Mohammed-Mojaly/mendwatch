import { Link } from '@inertiajs/react';
import { Bar } from '@/components/data';
import { cx } from '@/components/ui';
import { useT } from '@/i18n';
import { formatBytes, formatPercent } from '@/lib/format';
import type { TopProcess } from '@/types';

/** The metrics whose rise the heaviest processes explain. */
export const PROCESS_METRICS = ['server.cpu_percent', 'server.memory_percent', 'server.swap_percent', 'server.load1'];

export function sortsByCpu(metric: string | null | undefined): boolean {
    return metric === 'server.cpu_percent' || metric === 'server.load1';
}

/**
 * Lists process groups: a service's whole process tree, or every other process
 * sharing a command name. Memory is shown against the server's total when known.
 */
export function ProcessList({
    items,
    serverId,
    memTotal,
    byCpu = false,
}: {
    items: TopProcess[];
    serverId: number;
    memTotal?: number | null;
    byCpu?: boolean;
}) {
    const t = useT();
    const maxMem = Math.max(1, ...items.map((i) => i.memory_bytes));
    const share = (bytes: number) => (memTotal ? (bytes / memTotal) * 100 : (bytes / maxMem) * 100);

    return (
        <div className="overflow-x-auto">
            <table className="table">
                <thead>
                    <tr>
                        <th>{t('proc.name')}</th>
                        <th className="text-end">{t('proc.count')}</th>
                        <th className={cx('w-[38%]', !byCpu && 'text-slate-700')}>{t('proc.memory')}</th>
                        <th className={cx('text-end', byCpu && 'text-slate-700')}>{t('proc.cpu')}</th>
                    </tr>
                </thead>
                <tbody>
                    {items.map((p) => (
                        <tr key={`${p.service_id ?? 'c'}:${p.name}`}>
                            <td className="max-w-56">
                                <div className="flex min-w-0 items-center gap-2">
                                    {p.service_id ? (
                                        <Link
                                            href={`/servers/${serverId}?tab=services`}
                                            className="truncate font-medium text-slate-900 hover:text-brand-700"
                                        >
                                            {p.name}
                                        </Link>
                                    ) : (
                                        <span className="truncate font-mono text-[13px] text-slate-800">{p.name}</span>
                                    )}
                                    {p.service_id && (
                                        <span className="shrink-0 rounded bg-brand-50 px-1.5 py-px text-[10px] font-medium text-brand-700 ring-1 ring-brand-600/20 ring-inset">
                                            {t('proc.service')}
                                        </span>
                                    )}
                                </div>
                            </td>
                            <td className="text-end text-slate-600 tabular-nums">{p.processes}</td>
                            <td>
                                <div className="flex items-center gap-3">
                                    {memTotal ? (
                                        <Bar value={share(p.memory_bytes)} className="flex-1" />
                                    ) : (
                                        <div className="h-1.5 flex-1 overflow-hidden rounded-full bg-slate-100">
                                            <div
                                                className="h-full rounded-full bg-brand-500"
                                                style={{ width: `${share(p.memory_bytes)}%` }}
                                            />
                                        </div>
                                    )}
                                    <span
                                        className={cx(
                                            'w-24 shrink-0 text-end text-xs tabular-nums',
                                            byCpu ? 'text-slate-600' : 'font-semibold text-slate-900',
                                        )}
                                    >
                                        {formatBytes(p.memory_bytes)}
                                        {memTotal ? (
                                            <span className="ms-1 font-normal text-slate-400">
                                                {formatPercent(share(p.memory_bytes), 0)}
                                            </span>
                                        ) : null}
                                    </span>
                                </div>
                            </td>
                            <td
                                className={cx(
                                    'text-end text-xs tabular-nums',
                                    byCpu ? 'font-semibold text-slate-900' : 'text-slate-600',
                                )}
                            >
                                {formatPercent(p.cpu_percent)}
                            </td>
                        </tr>
                    ))}
                </tbody>
            </table>
        </div>
    );
}
