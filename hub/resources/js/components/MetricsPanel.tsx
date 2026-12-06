import { useCallback, useEffect, useMemo, useState } from 'react';
import { type TranslationKey, useT } from '@/i18n';
import { formatBytes, formatNumber } from '@/lib/format';
import type { Service } from '@/types';
import { type ChartSeries, LineChart } from './LineChart';
import { Card, cx } from './ui';

export const RANGES = ['1h', '6h', '24h', '7d', '30d', '1y'] as const;
export type Range = (typeof RANGES)[number];

const SPAN_MS: Record<Range, number> = {
    '1h': 3600e3,
    '6h': 6 * 3600e3,
    '24h': 24 * 3600e3,
    '7d': 7 * 24 * 3600e3,
    '30d': 30 * 24 * 3600e3,
    '1y': 365 * 24 * 3600e3,
};

interface Point {
    t: string;
    cpu: number | null;
    cpu_max: number | null;
    mem: number | null;
    mem_bytes: number | null;
    swap: number | null;
    load1: number | null;
    disk: number | null;
    net_rx: number | null;
    net_tx: number | null;
    disk_read: number | null;
    disk_write: number | null;
}

interface MetricsResponse {
    range: string;
    source: string;
    points: Point[];
}

// Categorical slots 1 and 2 of the validated reference palette (blue, orange).
const C1 = '#257de0';
const C2 = '#f47230';

type Field = keyof Omit<Point, 't'>;

interface ChartDef {
    title: TranslationKey;
    series: { field: Field; label: TranslationKey; color: string }[];
    kind: 'percent' | 'number' | 'rate' | 'bytes';
}

const serverCharts: ChartDef[] = [
    {
        title: 'charts.cpu',
        kind: 'percent',
        series: [
            { field: 'cpu', label: 'charts.cpuAvg', color: C1 },
            { field: 'cpu_max', label: 'charts.cpuMax', color: C2 },
        ],
    },
    { title: 'charts.memory', kind: 'percent', series: [{ field: 'mem', label: 'charts.memory', color: C1 }] },
    { title: 'charts.swap', kind: 'percent', series: [{ field: 'swap', label: 'charts.swap', color: C1 }] },
    { title: 'charts.load', kind: 'number', series: [{ field: 'load1', label: 'charts.load', color: C1 }] },
    { title: 'charts.disk', kind: 'percent', series: [{ field: 'disk', label: 'charts.disk', color: C1 }] },
    {
        title: 'charts.network',
        kind: 'rate',
        series: [
            { field: 'net_rx', label: 'charts.rx', color: C1 },
            { field: 'net_tx', label: 'charts.tx', color: C2 },
        ],
    },
    {
        title: 'charts.diskIo',
        kind: 'rate',
        series: [
            { field: 'disk_read', label: 'charts.read', color: C1 },
            { field: 'disk_write', label: 'charts.write', color: C2 },
        ],
    },
];

const serviceCharts: ChartDef[] = [
    {
        title: 'charts.cpu',
        kind: 'percent',
        series: [
            { field: 'cpu', label: 'charts.cpuAvg', color: C1 },
            { field: 'cpu_max', label: 'charts.cpuMax', color: C2 },
        ],
    },
    {
        title: 'charts.memoryUsed',
        kind: 'bytes',
        series: [{ field: 'mem_bytes', label: 'charts.memoryUsed', color: C1 }],
    },
];

export function MetricsPanel({
    serverId,
    services,
    service,
    onServiceChange,
}: {
    serverId: number;
    services: Service[];
    service: number;
    onServiceChange: (id: number) => void;
}) {
    const t = useT();
    const [range, setRange] = useState<Range>('1h');
    const [data, setData] = useState<{ points: Point[]; to: number } | null>(null);
    const [error, setError] = useState(false);
    const [loading, setLoading] = useState(false);
    const [tick, setTick] = useState(0);

    const load = useCallback(
        async (signal: AbortSignal) => {
            setLoading(true);
            setError(false);
            try {
                const query = new URLSearchParams({ range });
                if (service > 0) {
                    query.set('service', String(service));
                }
                const res = await fetch(`/servers/${serverId}/metrics?${query.toString()}`, {
                    headers: { Accept: 'application/json' },
                    credentials: 'same-origin',
                    signal,
                });
                if (!res.ok || !(res.headers.get('content-type') ?? '').includes('json')) {
                    throw new Error(`HTTP ${res.status}`);
                }
                const body = (await res.json()) as MetricsResponse;
                setData({ points: body.points ?? [], to: Date.now() });
            } catch (e) {
                if (!(e instanceof DOMException && e.name === 'AbortError')) {
                    setError(true);
                }
            } finally {
                if (!signal.aborted) {
                    setLoading(false);
                }
            }
        },
        [serverId, range, service],
    );

    useEffect(() => {
        const ctrl = new AbortController();
        void load(ctrl.signal);
        return () => ctrl.abort();
    }, [load, tick]);

    useEffect(() => {
        const every = range === '1h' || range === '6h' ? 30e3 : 300e3;
        const timer = setInterval(() => setTick((n) => n + 1), every);
        return () => clearInterval(timer);
    }, [range]);

    const times = useMemo(() => (data?.points ?? []).map((p) => new Date(p.t).getTime()), [data]);
    const domain: [number, number] = useMemo(() => {
        const to = data?.to ?? Date.now();
        return [to - SPAN_MS[range], to];
    }, [data, range]);

    const fmt = (kind: ChartDef['kind']) => (v: number) => {
        switch (kind) {
            case 'percent':
                return `${formatNumber(v, t.locale, v < 10 ? 1 : 0)}%`;
            case 'rate':
                return formatBytes(v, t.locale, '/s');
            case 'bytes':
                return formatBytes(v, t.locale);
            default:
                return formatNumber(v, t.locale, 2);
        }
    };

    const charts = service > 0 ? serviceCharts : serverCharts;
    const presentServices = services.filter((s) => s.present);

    return (
        <Card
            title={t('charts.title')}
            actions={
                <>
                    <select
                        className="input w-auto py-1.5"
                        value={service}
                        onChange={(e) => onServiceChange(Number(e.target.value))}
                        aria-label={t('charts.showFor')}
                    >
                        <option value={0}>{t('charts.whole')}</option>
                        {presentServices.map((s) => (
                            <option key={s.id} value={s.id}>
                                {s.name}
                            </option>
                        ))}
                    </select>
                    <div
                        className="inline-flex rounded-md border border-slate-300 bg-white p-0.5"
                        role="group"
                        dir="ltr"
                    >
                        {RANGES.map((r) => (
                            <button
                                key={r}
                                type="button"
                                onClick={() => setRange(r)}
                                aria-pressed={range === r}
                                title={t(`range.${r}`)}
                                className={cx(
                                    'rounded px-2.5 py-1 text-xs font-medium',
                                    range === r ? 'bg-slate-800 text-white' : 'text-slate-600 hover:bg-slate-100',
                                )}
                            >
                                {r}
                            </button>
                        ))}
                    </div>
                </>
            }
        >
            {error ? (
                <div className="flex flex-col items-center gap-2 py-10 text-sm text-slate-500">
                    {t('charts.error')}
                    <button type="button" className="btn btn-secondary btn-sm" onClick={() => setTick((n) => n + 1)}>
                        {t('charts.retry')}
                    </button>
                </div>
            ) : (
                <div
                    className={cx('grid grid-cols-1 gap-x-6 gap-y-6 md:grid-cols-2', loading && !data && 'opacity-50')}
                >
                    {charts.map((chart) => {
                        const series: ChartSeries[] = chart.series.map((s) => ({
                            key: s.field,
                            label: t(s.label),
                            color: s.color,
                            values: (data?.points ?? []).map((p) => p[s.field]),
                        }));
                        return (
                            <div key={chart.title}>
                                <div className="mb-1 flex items-center justify-between gap-2">
                                    <h3 className="text-xs font-semibold text-slate-700">{t(chart.title)}</h3>
                                    {series.length > 1 && (
                                        <div className="flex items-center gap-3 text-[11px] text-slate-500">
                                            {series.map((s) => (
                                                <span key={s.key} className="flex items-center gap-1.5">
                                                    <span
                                                        className="inline-block h-0.5 w-3 rounded"
                                                        style={{ backgroundColor: s.color }}
                                                    />
                                                    {s.label}
                                                </span>
                                            ))}
                                        </div>
                                    )}
                                </div>
                                <LineChart
                                    times={times}
                                    series={series}
                                    domain={domain}
                                    format={fmt(chart.kind)}
                                    fixedMax={chart.kind === 'percent' && service === 0 ? 100 : undefined}
                                    locale={t.locale}
                                    emptyLabel={data ? t('charts.empty') : t('common.loading')}
                                />
                            </div>
                        );
                    })}
                </div>
            )}
        </Card>
    );
}
