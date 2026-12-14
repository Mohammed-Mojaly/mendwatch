import { type ComponentType, type ReactNode, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useT } from '@/i18n';
import { IconSearch, IconX } from './icons';
import { cx, type Tone } from './ui';

/* ------------------------------------------------------------------ sorting */

export type SortDir = 'asc' | 'desc';
type SortValue = string | number | boolean | null | undefined;

export interface Sort<K extends string> {
    key: K;
    dir: SortDir;
    toggle: (key: K) => void;
}

/**
 * Sorts rows on the client. Clicking a column sorts it (numbers and dates
 * start high, text starts at A); clicking it again flips the order.
 */
export function useSort<T, K extends string>(
    rows: T[],
    accessors: Record<K, (row: T) => SortValue>,
    initial: { key: NoInfer<K>; dir: SortDir },
): { rows: T[]; sort: Sort<K> } {
    const [state, setState] = useState(initial);
    const sorted = useMemo(() => {
        const get = accessors[state.key];
        const factor = state.dir === 'asc' ? 1 : -1;
        return [...rows].sort((a, b) => {
            const va = get(a);
            const vb = get(b);
            if (va === vb) return 0;
            if (va === null || va === undefined || va === '') return 1;
            if (vb === null || vb === undefined || vb === '') return -1;
            if (typeof va === 'string' && typeof vb === 'string') {
                return va.localeCompare(vb, undefined, { numeric: true, sensitivity: 'base' }) * factor;
            }
            return (Number(va) - Number(vb)) * factor;
        });
        // accessors are declared inline by callers; the key and direction decide the order
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [rows, state]);
    const toggle = useCallback(
        (key: K) =>
            setState((cur) => {
                if (cur.key === key) {
                    return { key, dir: cur.dir === 'asc' ? 'desc' : 'asc' };
                }
                const sample = rows.map(accessors[key]).find((v) => v !== null && v !== undefined && v !== '');
                return { key, dir: typeof sample === 'string' && !/^\d{4}-\d\d-\d\d/.test(sample) ? 'asc' : 'desc' };
            }),
        // eslint-disable-next-line react-hooks/exhaustive-deps
        [rows],
    );
    return { rows: sorted, sort: { key: state.key, dir: state.dir, toggle } };
}

function SortArrows({ active, dir }: { active: boolean; dir: SortDir }) {
    return (
        <svg width="10" height="12" viewBox="0 0 10 12" aria-hidden="true" className="shrink-0">
            <path d="M5 1 8.5 4.5h-7z" className={cx(active && dir === 'asc' ? 'fill-brand-600' : 'fill-slate-300')} />
            <path d="M5 11 1.5 7.5h7z" className={cx(active && dir === 'desc' ? 'fill-brand-600' : 'fill-slate-300')} />
        </svg>
    );
}

/** A table header that sorts its column. */
export function SortTh<K extends string>({
    sort,
    k,
    children,
    align = 'start',
    className,
}: {
    sort: Sort<K>;
    k: NoInfer<K>;
    children: ReactNode;
    align?: 'start' | 'center' | 'end';
    className?: string;
}) {
    const active = sort.key === k;
    return (
        <th
            className={cx(align === 'end' && 'text-end!', align === 'center' && 'text-center!', className)}
            aria-sort={active ? (sort.dir === 'asc' ? 'ascending' : 'descending') : 'none'}
        >
            <button
                type="button"
                onClick={() => sort.toggle(k)}
                className={cx(
                    'group inline-flex items-center gap-1.5 uppercase hover:text-slate-900',
                    active && 'text-slate-800',
                    align === 'end' && 'flex-row-reverse',
                )}
            >
                {children}
                <SortArrows active={active} dir={sort.dir} />
            </button>
        </th>
    );
}

/* ------------------------------------------------------------------ filters */

export function SearchInput({
    value,
    onChange,
    placeholder,
    className,
    autoFocus,
}: {
    value: string;
    onChange: (value: string) => void;
    placeholder?: string;
    className?: string;
    autoFocus?: boolean;
}) {
    const t = useT();
    return (
        <div className={cx('relative', className)}>
            <span className="pointer-events-none absolute inset-y-0 start-3 flex items-center text-slate-400">
                <IconSearch size={15} />
            </span>
            <input
                type="search"
                className="input ps-9 pe-8 [&::-webkit-search-cancel-button]:hidden"
                placeholder={placeholder ?? t('common.search')}
                value={value}
                onChange={(e) => onChange(e.target.value)}
                aria-label={placeholder ?? t('common.search')}
                autoFocus={autoFocus}
            />
            {value && (
                <button
                    type="button"
                    className="absolute inset-y-0 end-2 flex items-center text-slate-400 hover:text-slate-700"
                    onClick={() => onChange('')}
                    aria-label={t('common.clear')}
                >
                    <IconX size={14} />
                </button>
            )}
        </div>
    );
}

export interface ChipOption<V extends string> {
    value: V;
    label: ReactNode;
    count?: number;
    dot?: Tone;
}

const chipDot: Record<Tone, string> = {
    green: 'bg-emerald-500',
    red: 'bg-red-500',
    amber: 'bg-amber-500',
    gray: 'bg-slate-400',
    blue: 'bg-sky-500',
    brand: 'bg-brand-500',
    violet: 'bg-violet-500',
};

/** A row of toggle chips: pick one value. */
export function FilterChips<V extends string>({
    options,
    value,
    onChange,
    label,
}: {
    options: ChipOption<V>[];
    value: V;
    onChange: (value: V) => void;
    label: string;
}) {
    return (
        <div className="flex flex-wrap items-center gap-1.5" role="group" aria-label={label}>
            {options.map((o) => {
                const on = o.value === value;
                return (
                    <button
                        key={o.value}
                        type="button"
                        className="chip"
                        aria-pressed={on}
                        onClick={() => onChange(o.value)}
                    >
                        {o.dot && (
                            <span
                                className={cx('size-1.5 rounded-full', on ? 'bg-on-accent' : chipDot[o.dot])}
                                aria-hidden="true"
                            />
                        )}
                        {o.label}
                        {o.count !== undefined && (
                            <span
                                className={cx(
                                    'rounded-full px-1.5 text-[10px] tabular-nums',
                                    on ? 'bg-white/20' : 'bg-slate-100 text-slate-500',
                                )}
                            >
                                {o.count}
                            </span>
                        )}
                    </button>
                );
            })}
        </div>
    );
}

/** A compact select for filter bars. */
export function FilterSelect({
    value,
    onChange,
    label,
    children,
}: {
    value: string;
    onChange: (value: string) => void;
    label: string;
    children: ReactNode;
}) {
    return (
        <select
            className={cx('input w-auto py-1.5 text-xs', value && 'border-brand-500 text-brand-800')}
            value={value}
            onChange={(e) => onChange(e.target.value)}
            aria-label={label}
        >
            {children}
        </select>
    );
}

/** The bar above a table: search on the start side, filters after it. */
export function Toolbar({ children, className }: { children: ReactNode; className?: string }) {
    return (
        <div className={cx('flex flex-wrap items-center gap-2.5 border-b border-slate-200 px-4 py-3', className)}>
            {children}
        </div>
    );
}

/* --------------------------------------------------------------------- tabs */

export interface TabDef<V extends string> {
    id: V;
    label: ReactNode;
    icon?: ComponentType<{ size?: number }>;
    count?: number;
    alert?: boolean;
}

/** Keeps the open tab in the address (?tab=) so a reload or a shared link opens the same tab. */
export function useTab<V extends string>(ids: readonly V[], fallback: V): [V, (id: V) => void] {
    const read = (): V => {
        if (typeof window === 'undefined') return fallback;
        const v = new URLSearchParams(window.location.search).get('tab') as V | null;
        return v && ids.includes(v) ? v : fallback;
    };
    const [tab, setTab] = useState<V>(read);
    const select = useCallback(
        (id: V) => {
            setTab(id);
            const url = new URL(window.location.href);
            if (id === fallback) {
                url.searchParams.delete('tab');
            } else {
                url.searchParams.set('tab', id);
            }
            window.history.replaceState(window.history.state, '', url.pathname + url.search + url.hash);
        },
        [fallback],
    );
    return [tab, select];
}

export function Tabs<V extends string>({
    tabs,
    value,
    onChange,
    className,
}: {
    tabs: TabDef<V>[];
    value: V;
    onChange: (id: V) => void;
    className?: string;
}) {
    const listRef = useRef<HTMLDivElement>(null);
    useEffect(() => {
        listRef.current
            ?.querySelector<HTMLElement>('[aria-selected="true"]')
            ?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
    }, [value]);
    const move = (dir: number) => {
        const i = tabs.findIndex((t) => t.id === value);
        const next = tabs[(i + dir + tabs.length) % tabs.length];
        onChange(next.id);
        listRef.current?.querySelector<HTMLElement>(`[data-tab="${next.id}"]`)?.focus();
    };
    return (
        <div
            ref={listRef}
            role="tablist"
            className={cx('-mb-px flex gap-1 overflow-x-auto border-b border-slate-200', className)}
            onKeyDown={(e) => {
                if (e.key === 'ArrowRight') move(1);
                if (e.key === 'ArrowLeft') move(-1);
            }}
        >
            {tabs.map((tab) => {
                const on = tab.id === value;
                const Icon = tab.icon;
                return (
                    <button
                        key={tab.id}
                        type="button"
                        role="tab"
                        data-tab={tab.id}
                        aria-selected={on}
                        tabIndex={on ? 0 : -1}
                        onClick={() => onChange(tab.id)}
                        className={cx(
                            'relative flex shrink-0 items-center gap-2 border-b-2 px-3 py-2.5 text-sm font-medium transition-colors',
                            on
                                ? 'border-brand-600 text-slate-900'
                                : 'border-transparent text-slate-500 hover:border-slate-300 hover:text-slate-800',
                        )}
                    >
                        {Icon && <Icon size={16} />}
                        {tab.label}
                        {tab.count !== undefined && (
                            <span
                                className={cx(
                                    'rounded-full px-1.5 py-px text-[10px] font-semibold tabular-nums',
                                    tab.alert
                                        ? 'bg-red-500 text-on-accent'
                                        : on
                                          ? 'bg-brand-100 text-brand-800'
                                          : 'bg-slate-100 text-slate-500',
                                )}
                            >
                                {tab.count}
                            </span>
                        )}
                    </button>
                );
            })}
        </div>
    );
}

/* ------------------------------------------------------------------- gauges */

export function gaugeTone(value: number | null | undefined): string {
    if (value === null || value === undefined) return '#94a3b8';
    if (value >= 90) return '#ef4444';
    if (value >= 75) return '#f59e0b';
    return '#14907e';
}

/** A ring that fills with a percentage. */
export function Ring({
    value,
    size = 64,
    stroke = 6,
    color,
    children,
}: {
    value: number | null | undefined;
    size?: number;
    stroke?: number;
    /** Overrides the usage colours (green until 75%, then amber, red from 90%). */
    color?: string;
    children?: ReactNode;
}) {
    const r = (size - stroke) / 2;
    const c = 2 * Math.PI * r;
    const v = value === null || value === undefined ? 0 : Math.max(0, Math.min(100, value));
    return (
        <div
            className="relative inline-flex shrink-0 items-center justify-center"
            style={{ width: size, height: size }}
        >
            <svg width={size} height={size} className="-rotate-90" aria-hidden="true">
                <circle
                    cx={size / 2}
                    cy={size / 2}
                    r={r}
                    fill="none"
                    strokeWidth={stroke}
                    className="stroke-slate-100"
                />
                <circle
                    cx={size / 2}
                    cy={size / 2}
                    r={r}
                    fill="none"
                    strokeWidth={stroke}
                    strokeLinecap="round"
                    stroke={color ?? gaugeTone(value)}
                    strokeDasharray={c}
                    strokeDashoffset={c - (v / 100) * c}
                    style={{ transition: 'stroke-dashoffset .6s ease' }}
                />
            </svg>
            <div className="absolute inset-0 flex items-center justify-center">{children}</div>
        </div>
    );
}

/** A thin bar for a percentage, coloured by how full it is. */
export function Bar({ value, className }: { value: number | null | undefined; className?: string }) {
    const v = value === null || value === undefined ? 0 : Math.max(0, Math.min(100, value));
    return (
        <div className={cx('h-1.5 overflow-hidden rounded-full bg-slate-100', className)}>
            <div
                className="h-full rounded-full transition-[width] duration-500"
                style={{ width: `${v}%`, background: gaugeTone(value) }}
            />
        </div>
    );
}
