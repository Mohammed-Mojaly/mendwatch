import type { Locale } from '@/types';

/** Arabic text keeps Latin digits: they read better next to hostnames, units and IDs. */
export function intlLocale(locale: Locale): string {
    return locale === 'ar' ? 'ar-u-nu-latn' : 'en';
}

export function parseDate(value: string | null | undefined): Date | null {
    if (!value) {
        return null;
    }
    const d = new Date(value);
    return Number.isNaN(d.getTime()) || d.getFullYear() < 2000 ? null : d;
}

export function formatDateTime(value: string | null | undefined, locale: Locale): string {
    const d = parseDate(value);
    if (!d) {
        return '—';
    }
    return new Intl.DateTimeFormat(intlLocale(locale), { dateStyle: 'medium', timeStyle: 'short' }).format(d);
}

export function formatTime(d: Date, locale: Locale, withDate: boolean, withSeconds = false): string {
    const opts: Intl.DateTimeFormatOptions = withDate
        ? { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' }
        : { hour: '2-digit', minute: '2-digit', ...(withSeconds ? { second: '2-digit' } : {}) };
    return new Intl.DateTimeFormat(intlLocale(locale), opts).format(d);
}

export function formatDay(d: Date, locale: Locale): string {
    return new Intl.DateTimeFormat(intlLocale(locale), { month: 'short', day: 'numeric' }).format(d);
}

const units: [Intl.RelativeTimeFormatUnit, number][] = [
    ['year', 365 * 24 * 3600],
    ['month', 30 * 24 * 3600],
    ['day', 24 * 3600],
    ['hour', 3600],
    ['minute', 60],
    ['second', 1],
];

export function formatRelative(value: string | null | undefined, locale: Locale, now = Date.now()): string {
    const d = parseDate(value);
    if (!d) {
        return '—';
    }
    const diff = (d.getTime() - now) / 1000;
    const abs = Math.abs(diff);
    const rtf = new Intl.RelativeTimeFormat(intlLocale(locale), { numeric: 'auto' });
    if (abs < 10) {
        return rtf.format(0, 'second');
    }
    for (const [unit, size] of units) {
        if (abs >= size || unit === 'second') {
            return rtf.format(Math.round(diff / size), unit);
        }
    }
    return '—';
}

export function formatNumber(n: number | null | undefined, locale: Locale, digits = 1): string {
    if (n === null || n === undefined || Number.isNaN(n)) {
        return '—';
    }
    return new Intl.NumberFormat(intlLocale(locale), { maximumFractionDigits: digits }).format(n);
}

export function formatPercent(n: number | null | undefined, locale: Locale, digits = 1): string {
    if (n === null || n === undefined || Number.isNaN(n)) {
        return '—';
    }
    return `${formatNumber(n, locale, digits)}%`;
}

const byteUnits = ['B', 'KB', 'MB', 'GB', 'TB', 'PB'];

export function formatBytes(n: number | null | undefined, locale: Locale, suffix = ''): string {
    if (n === null || n === undefined || Number.isNaN(n)) {
        return '—';
    }
    let v = Math.abs(n);
    let i = 0;
    while (v >= 1024 && i < byteUnits.length - 1) {
        v /= 1024;
        i++;
    }
    const digits = v < 10 && i > 0 ? 1 : 0;
    return `${formatNumber(Math.sign(n) * v, locale, digits)} ${byteUnits[i]}${suffix}`;
}

/** Formats a span of seconds compactly, such as "3d 4h" or "12m". */
export function formatSeconds(total: number | null | undefined): string {
    if (total === null || total === undefined || total < 0) {
        return '—';
    }
    const d = Math.floor(total / 86400);
    const h = Math.floor((total % 86400) / 3600);
    const m = Math.floor((total % 3600) / 60);
    const s = Math.floor(total % 60);
    if (d > 0) {
        return h > 0 ? `${d}d ${h}h` : `${d}d`;
    }
    if (h > 0) {
        return m > 0 ? `${h}h ${m}m` : `${h}h`;
    }
    if (m > 0) {
        return s > 0 && m < 10 ? `${m}m ${s}s` : `${m}m`;
    }
    return `${s}s`;
}

/** Shortens a Go duration string: "5m0s" becomes "5m", "1h0m0s" becomes "1h". */
export function prettyDuration(value: string | null | undefined): string {
    if (!value) {
        return '0s';
    }
    let v = value;
    if (/[hm]0s$/.test(v)) {
        v = v.slice(0, -2);
    }
    if (v.endsWith('h0m')) {
        v = v.slice(0, -2);
    }
    return v;
}

export function secondsBetween(
    from: string | null | undefined,
    to: string | null | undefined,
    now = Date.now(),
): number | null {
    const a = parseDate(from);
    if (!a) {
        return null;
    }
    const b = parseDate(to);
    return Math.max(0, ((b ? b.getTime() : now) - a.getTime()) / 1000);
}
