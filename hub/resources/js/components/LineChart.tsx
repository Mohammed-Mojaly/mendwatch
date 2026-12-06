import { type PointerEvent, useEffect, useMemo, useRef, useState } from 'react';
import { formatTime } from '@/lib/format';
import type { Locale } from '@/types';

export interface ChartSeries {
    key: string;
    label: string;
    color: string;
    values: (number | null)[];
}

interface Props {
    times: number[];
    series: ChartSeries[];
    domain: [number, number];
    format: (v: number) => string;
    fixedMax?: number;
    locale: Locale;
    height?: number;
    emptyLabel: string;
}

const PAD = { top: 10, right: 12, bottom: 22, left: 52 };

/** Rounds up to 1, 2, 2.5 or 5 times a power of ten. */
function niceCeil(v: number): number {
    if (v <= 0) {
        return 1;
    }
    const exp = Math.pow(10, Math.floor(Math.log10(v)));
    for (const step of [1, 2, 2.5, 5, 10]) {
        if (v <= step * exp) {
            return step * exp;
        }
    }
    return 10 * exp;
}

function median(nums: number[]): number {
    if (nums.length === 0) {
        return 0;
    }
    const sorted = [...nums].sort((a, b) => a - b);
    return sorted[Math.floor(sorted.length / 2)];
}

export function LineChart({ times, series, domain, format, fixedMax, locale, height = 170, emptyLabel }: Props) {
    const ref = useRef<HTMLDivElement>(null);
    const [width, setWidth] = useState(0);
    const [hoverIndex, setHover] = useState<number | null>(null);
    // A reload may bring fewer points than the index the pointer last pointed at.
    const hover = hoverIndex !== null && hoverIndex < times.length ? hoverIndex : null;

    useEffect(() => {
        const el = ref.current;
        if (!el) {
            return;
        }
        const ro = new ResizeObserver((entries) => setWidth(Math.floor(entries[0].contentRect.width)));
        ro.observe(el);
        setWidth(el.clientWidth);
        return () => ro.disconnect();
    }, []);

    const hasData = series.some((s) => s.values.some((v) => v !== null && v !== undefined));

    const geometry = useMemo(() => {
        const innerW = Math.max(10, width - PAD.left - PAD.right);
        const innerH = height - PAD.top - PAD.bottom;
        let max = 0;
        for (const s of series) {
            for (const v of s.values) {
                if (v !== null && v !== undefined && v > max) {
                    max = v;
                }
            }
        }
        const yMax = fixedMax ?? niceCeil(max * 1.1);
        const [from, to] = domain;
        const span = Math.max(1, to - from);
        const x = (tms: number) => PAD.left + ((tms - from) / span) * innerW;
        const y = (v: number) => PAD.top + innerH - (Math.min(v, yMax) / yMax) * innerH;
        const step = median(times.slice(1).map((tms, i) => tms - times[i]));
        const gap = step > 0 ? step * 2.5 : Infinity;

        const paths = series.map((s) => {
            let d = '';
            let open = false;
            let prevT = 0;
            s.values.forEach((v, i) => {
                const tms = times[i];
                if (v === null || v === undefined) {
                    open = false;
                    return;
                }
                const cmd = open && tms - prevT <= gap ? 'L' : 'M';
                d += `${cmd}${x(tms).toFixed(1)},${y(v).toFixed(1)}`;
                open = true;
                prevT = tms;
            });
            return d;
        });

        const ticks = [0, 0.25, 0.5, 0.75, 1].map((f) => f * yMax);
        const xTickCount = Math.max(2, Math.min(6, Math.floor(innerW / 110)));
        const withDate = span > 36 * 3600 * 1000;
        const xTicks = Array.from({ length: xTickCount }, (_, i) => from + (span * (i + 0.5)) / xTickCount);
        return { innerW, innerH, x, y, paths, ticks, xTicks, withDate };
    }, [width, height, series, times, domain, fixedMax]);

    const onMove = (e: PointerEvent<SVGRectElement>) => {
        if (times.length === 0) {
            return;
        }
        const rect = e.currentTarget.getBoundingClientRect();
        const px = e.clientX - rect.left;
        const [from, to] = domain;
        const target = from + (px / rect.width) * (to - from);
        let lo = 0;
        let hi = times.length - 1;
        while (hi - lo > 1) {
            const mid = (lo + hi) >> 1;
            if (times[mid] < target) {
                lo = mid;
            } else {
                hi = mid;
            }
        }
        setHover(Math.abs(times[lo] - target) <= Math.abs(times[hi] - target) ? lo : hi);
    };

    const { x, y } = geometry;
    const hoverX = hover !== null ? x(times[hover]) : 0;
    const tooltipLeft = hover !== null ? Math.min(Math.max(hoverX + 10, 0), Math.max(0, width - 170)) : 0;
    const flip = hover !== null && hoverX + 180 > width;

    return (
        <div ref={ref} className="relative w-full select-none" dir="ltr" style={{ height }}>
            {width > 0 && (
                <svg width={width} height={height} className="block" role="img">
                    {geometry.ticks.map((v, i) => (
                        <g key={i}>
                            <line
                                x1={PAD.left}
                                x2={PAD.left + geometry.innerW}
                                y1={y(v)}
                                y2={y(v)}
                                stroke={i === 0 ? '#cbd5e1' : '#eef2f6'}
                                strokeWidth={1}
                            />
                            <text
                                x={PAD.left - 8}
                                y={y(v)}
                                dy="0.32em"
                                textAnchor="end"
                                className="fill-slate-400 text-[10px] tabular-nums"
                            >
                                {format(v)}
                            </text>
                        </g>
                    ))}
                    {geometry.xTicks.map((tms, i) => (
                        <text
                            key={i}
                            x={x(tms)}
                            y={height - 6}
                            textAnchor="middle"
                            className="fill-slate-400 text-[10px] tabular-nums"
                        >
                            {formatTime(new Date(tms), locale, geometry.withDate)}
                        </text>
                    ))}
                    {hasData &&
                        series.map((s, i) =>
                            series.length === 1 ? (
                                <path
                                    key={`${s.key}-area`}
                                    d={`${geometry.paths[i]}`}
                                    fill="none"
                                    stroke={s.color}
                                    strokeOpacity={0.12}
                                    strokeWidth={6}
                                    strokeLinejoin="round"
                                />
                            ) : null,
                        )}
                    {hasData &&
                        // Draw the first series last so it stays on top where the lines overlap.
                        series
                            .map((s, i) => ({ s, d: geometry.paths[i] }))
                            .reverse()
                            .map(({ s, d }) => (
                                <path
                                    key={s.key}
                                    d={d}
                                    fill="none"
                                    stroke={s.color}
                                    strokeWidth={2}
                                    strokeLinejoin="round"
                                    strokeLinecap="round"
                                />
                            ))}
                    {hover !== null && (
                        <g>
                            <line
                                x1={hoverX}
                                x2={hoverX}
                                y1={PAD.top}
                                y2={PAD.top + geometry.innerH}
                                stroke="#94a3b8"
                                strokeDasharray="3 3"
                            />
                            {series.map((s) => {
                                const v = s.values[hover];
                                return v === null || v === undefined ? null : (
                                    <circle
                                        key={s.key}
                                        cx={hoverX}
                                        cy={y(v)}
                                        r={4}
                                        fill={s.color}
                                        stroke="#fff"
                                        strokeWidth={2}
                                    />
                                );
                            })}
                        </g>
                    )}
                    <rect
                        x={PAD.left}
                        y={PAD.top}
                        width={geometry.innerW}
                        height={geometry.innerH}
                        fill="transparent"
                        onPointerMove={onMove}
                        onPointerLeave={() => setHover(null)}
                    />
                </svg>
            )}
            {!hasData && width > 0 && (
                <div className="absolute inset-0 flex items-center justify-center pb-5 ps-12 text-xs text-slate-400">
                    {emptyLabel}
                </div>
            )}
            {hover !== null && hasData && (
                <div
                    className="pointer-events-none absolute top-1 z-10 min-w-36 rounded-md border border-slate-200 bg-white px-3 py-2 text-xs shadow-md"
                    style={flip ? { left: Math.max(0, hoverX - 170) } : { left: tooltipLeft }}
                >
                    <p className="mb-1 font-medium text-slate-500 tabular-nums">
                        {formatTime(new Date(times[hover]), locale, geometry.withDate, true)}
                    </p>
                    {series.map((s) => {
                        const v = s.values[hover];
                        return (
                            <p key={s.key} className="flex items-center justify-between gap-3">
                                <span className="flex items-center gap-1.5 text-slate-600">
                                    <span
                                        className="inline-block h-0.5 w-3 rounded"
                                        style={{ backgroundColor: s.color }}
                                    />
                                    {s.label}
                                </span>
                                <span className="font-medium text-slate-900 tabular-nums">
                                    {v === null || v === undefined ? '—' : format(v)}
                                </span>
                            </p>
                        );
                    })}
                </div>
            )}
        </div>
    );
}
