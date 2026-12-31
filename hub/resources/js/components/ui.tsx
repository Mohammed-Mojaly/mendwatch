import { Head, Link, usePage } from '@inertiajs/react';
import { type ReactNode, useEffect, useId, useRef, useState } from 'react';
import { useT } from '@/i18n';
import type { Paginator } from '@/types';
import { IconCheck, IconCopy, IconX } from './icons';

export function cx(...classes: (string | false | null | undefined)[]): string {
    return classes.filter(Boolean).join(' ');
}

export function PageHeader({
    title,
    description,
    actions,
    back,
    icon,
    children,
}: {
    title: string;
    description?: ReactNode;
    actions?: ReactNode;
    back?: { href: string; label: string };
    icon?: ReactNode;
    children?: ReactNode;
}) {
    return (
        <div className="relative z-[1] mb-6 animate-fade-in">
            <Head title={title} />
            {back && (
                <Link
                    href={back.href}
                    className="mb-3 inline-flex items-center gap-1 text-xs font-medium text-slate-500 hover:text-slate-800"
                >
                    <span aria-hidden="true">←</span>
                    {back.label}
                </Link>
            )}
            <div className="flex flex-wrap items-start justify-between gap-4">
                <div className="flex min-w-0 items-start gap-3.5">
                    {icon && (
                        <span className="mt-0.5 flex size-10 shrink-0 items-center justify-center rounded-xl bg-gradient-to-br from-brand-500 to-brand-700 text-on-accent shadow-sm shadow-brand-900/20">
                            {icon}
                        </span>
                    )}
                    <div className="min-w-0">
                        <h1 className="text-2xl font-semibold tracking-tight text-slate-900">{title}</h1>
                        {description && <div className="mt-1 max-w-3xl text-sm text-slate-500">{description}</div>}
                        {children}
                    </div>
                </div>
                {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
            </div>
        </div>
    );
}

export function Card({
    title,
    description,
    actions,
    children,
    padded = true,
    className,
}: {
    title?: ReactNode;
    description?: ReactNode;
    actions?: ReactNode;
    children: ReactNode;
    padded?: boolean;
    className?: string;
}) {
    return (
        <section className={cx('card', className)}>
            {(title || actions) && (
                <header className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-100 px-5 py-3.5">
                    <div className="min-w-0">
                        {title && <h2 className="text-sm font-semibold text-slate-900">{title}</h2>}
                        {description && <p className="mt-0.5 text-xs text-slate-500">{description}</p>}
                    </div>
                    {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
                </header>
            )}
            <div className={padded ? 'p-5' : undefined}>{children}</div>
        </section>
    );
}

export function Field({
    label,
    error,
    hint,
    htmlFor,
    optional,
    children,
    className,
}: {
    label: ReactNode;
    error?: string;
    hint?: ReactNode;
    htmlFor?: string;
    optional?: boolean;
    children: ReactNode;
    className?: string;
}) {
    const t = useT();
    return (
        <div className={className}>
            <label htmlFor={htmlFor} className="label">
                {label}
                {optional && <span className="ms-1 font-normal text-slate-400">({t('common.optional')})</span>}
            </label>
            {children}
            {hint && !error && <p className="hint">{hint}</p>}
            <InputError message={error} />
        </div>
    );
}

export function InputError({ message }: { message?: string }) {
    if (!message) {
        return null;
    }
    return (
        <p className="mt-1 text-xs font-medium text-red-600" role="alert">
            {message}
        </p>
    );
}

export function Checkbox({
    checked,
    onChange,
    label,
    hint,
    disabled,
    id,
}: {
    checked: boolean;
    onChange: (checked: boolean) => void;
    label: ReactNode;
    hint?: ReactNode;
    disabled?: boolean;
    id?: string;
}) {
    const auto = useId();
    const inputId = id ?? auto;
    return (
        <div className="flex items-start gap-2.5">
            <input
                id={inputId}
                type="checkbox"
                className="mt-0.5 size-4 shrink-0 rounded border-slate-300 accent-brand-600"
                checked={checked}
                disabled={disabled}
                onChange={(e) => onChange(e.target.checked)}
            />
            <div>
                <label htmlFor={inputId} className="text-sm text-slate-700">
                    {label}
                </label>
                {hint && <p className="hint">{hint}</p>}
            </div>
        </div>
    );
}

export function Toggle({
    checked,
    onChange,
    label,
    disabled,
}: {
    checked: boolean;
    onChange: (checked: boolean) => void;
    label: string;
    disabled?: boolean;
}) {
    return (
        <button
            type="button"
            role="switch"
            aria-checked={checked}
            aria-label={label}
            title={label}
            disabled={disabled}
            onClick={() => onChange(!checked)}
            className={cx(
                'relative inline-flex h-5 w-9 shrink-0 items-center rounded-full transition-colors disabled:opacity-50',
                checked ? 'bg-brand-600' : 'bg-slate-300',
            )}
        >
            <span
                className={cx(
                    'inline-block size-4 rounded-full bg-on-accent shadow-sm transition-transform',
                    checked ? 'translate-x-4.5' : 'translate-x-0.5',
                )}
            />
        </button>
    );
}

export type Tone = 'green' | 'red' | 'amber' | 'gray' | 'blue' | 'brand' | 'violet';

const toneClasses: Record<Tone, string> = {
    green: 'bg-emerald-50 text-emerald-800 ring-emerald-600/20',
    red: 'bg-red-50 text-red-800 ring-red-600/20',
    amber: 'bg-amber-50 text-amber-800 ring-amber-600/25',
    gray: 'bg-slate-100 text-slate-700 ring-slate-500/20',
    blue: 'bg-sky-50 text-sky-800 ring-sky-600/20',
    brand: 'bg-brand-50 text-brand-800 ring-brand-600/20',
    violet: 'bg-violet-50 text-violet-800 ring-violet-600/20',
};

const dotClasses: Record<Tone, string> = {
    green: 'bg-emerald-500',
    red: 'bg-red-500',
    amber: 'bg-amber-500',
    gray: 'bg-slate-400',
    blue: 'bg-sky-500',
    brand: 'bg-brand-500',
    violet: 'bg-violet-500',
};

export function Badge({
    tone = 'gray',
    dot,
    children,
    title,
}: {
    tone?: Tone;
    dot?: boolean;
    children: ReactNode;
    title?: string;
}) {
    return (
        <span
            title={title}
            className={cx(
                'inline-flex items-center gap-1.5 rounded-full px-2 py-0.5 text-xs font-medium whitespace-nowrap ring-1 ring-inset',
                toneClasses[tone],
            )}
        >
            {dot && <span className={cx('size-1.5 rounded-full', dotClasses[tone])} aria-hidden="true" />}
            {children}
        </span>
    );
}

export function Dot({ tone, pulse }: { tone: Tone; pulse?: boolean }) {
    return (
        <span className="relative inline-flex size-2.5 shrink-0" aria-hidden="true">
            {pulse && (
                <span className={cx('absolute inset-0 animate-ping rounded-full opacity-60', dotClasses[tone])} />
            )}
            <span className={cx('relative inline-flex size-2.5 rounded-full', dotClasses[tone])} />
        </span>
    );
}

export function serverTone(status: string): Tone {
    return status === 'online' ? 'green' : status === 'offline' ? 'red' : 'gray';
}

export function ServerStatusBadge({ status }: { status: string }) {
    const t = useT();
    return (
        <Badge tone={serverTone(status)} dot>
            {t.dynamic(`status.${status}`, status)}
        </Badge>
    );
}

export function serviceTone(state: string): Tone {
    switch (state) {
        case 'running':
            return 'green';
        case 'degraded':
            return 'amber';
        case 'stopped':
            return 'red';
        default:
            return 'gray';
    }
}

export function ServiceStateBadge({ state }: { state: string }) {
    const t = useT();
    return (
        <Badge tone={serviceTone(state)} dot>
            {t.dynamic(`state.${state || 'unknown'}`, state)}
        </Badge>
    );
}

export function severityTone(severity: string): Tone {
    return severity === 'critical' ? 'red' : severity === 'warning' ? 'amber' : 'blue';
}

export function SeverityBadge({ severity }: { severity: string }) {
    const t = useT();
    return <Badge tone={severityTone(severity)}>{t.dynamic(`severity.${severity}`, severity)}</Badge>;
}

export function IncidentStatusBadge({ status, ignored }: { status: string; ignored?: boolean }) {
    const t = useT();
    if (ignored && status === 'open') {
        return <Badge tone="gray">{t('incident.ignored')}</Badge>;
    }
    return (
        <Badge tone={status === 'open' ? 'red' : 'green'} dot>
            {t.dynamic(`incident.${status}`, status)}
        </Badge>
    );
}

export function Meter({ value, label }: { value: number | null | undefined; label?: string }) {
    if (value === null || value === undefined) {
        return <span className="text-slate-400">—</span>;
    }
    const v = Math.max(0, Math.min(100, value));
    const color = v >= 90 ? 'bg-red-500' : v >= 75 ? 'bg-amber-500' : 'bg-brand-500';
    return (
        <div className="flex min-w-24 items-center gap-2" title={label}>
            <div className="h-1.5 w-16 overflow-hidden rounded-full bg-slate-100">
                <div
                    className={cx('h-full rounded-full transition-[width] duration-500', color)}
                    style={{ width: `${v}%` }}
                />
            </div>
            <span
                className={cx(
                    'w-8 text-xs tabular-nums',
                    v >= 90 ? 'font-semibold text-red-700' : v >= 75 ? 'text-amber-700' : 'text-slate-600',
                )}
            >
                {Math.round(value)}%
            </span>
        </div>
    );
}

export function EmptyState({
    title,
    children,
    icon,
    description,
}: {
    title: string;
    children?: ReactNode;
    icon?: ReactNode;
    description?: ReactNode;
}) {
    return (
        <div className="flex flex-col items-center justify-center gap-2 px-6 py-12 text-center">
            {icon && (
                <div className="mb-1 flex size-12 items-center justify-center rounded-full bg-slate-100 text-slate-400 ring-8 ring-slate-50">
                    {icon}
                </div>
            )}
            <p className="text-sm font-medium text-slate-700">{title}</p>
            {description && <p className="max-w-sm text-xs text-slate-500">{description}</p>}
            {children}
        </div>
    );
}

export function Modal({
    open,
    onClose,
    title,
    description,
    children,
    footer,
    size = 'md',
}: {
    open: boolean;
    onClose: () => void;
    title: string;
    description?: ReactNode;
    children?: ReactNode;
    footer?: ReactNode;
    size?: 'md' | 'lg';
}) {
    const ref = useRef<HTMLDialogElement>(null);
    useEffect(() => {
        const el = ref.current;
        if (!el) {
            return;
        }
        if (open && !el.open) {
            el.showModal();
        } else if (!open && el.open) {
            el.close();
        }
    }, [open]);
    return (
        <dialog
            ref={ref}
            onClose={onClose}
            onClick={(e) => {
                if (e.target === ref.current) {
                    onClose();
                }
            }}
            className={cx(
                'm-auto w-[calc(100%-2rem)] rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/50 backdrop:backdrop-blur-[2px]',
                size === 'lg' ? 'max-w-xl' : 'max-w-md',
            )}
        >
            {open && (
                <div className="animate-fade-in p-6">
                    <h2 className="text-base font-semibold text-slate-900">{title}</h2>
                    {description && <p className="mt-1 text-sm text-slate-500">{description}</p>}
                    {children && <div className="mt-3 text-sm text-slate-600">{children}</div>}
                    {footer && <div className="mt-6 flex justify-end gap-2">{footer}</div>}
                </div>
            )}
        </dialog>
    );
}

/** A button that asks for confirmation in a dialog before running its action. */
export function ConfirmButton({
    title,
    message,
    confirmLabel,
    onConfirm,
    className = 'btn btn-secondary',
    danger = true,
    disabled,
    children,
    ariaLabel,
}: {
    title?: string;
    message: ReactNode;
    confirmLabel?: string;
    onConfirm: () => void;
    className?: string;
    danger?: boolean;
    disabled?: boolean;
    children: ReactNode;
    ariaLabel?: string;
}) {
    const t = useT();
    const [open, setOpen] = useState(false);
    return (
        <>
            <button
                type="button"
                className={className}
                disabled={disabled}
                onClick={() => setOpen(true)}
                aria-label={ariaLabel}
                title={ariaLabel}
            >
                {children}
            </button>
            <Modal
                open={open}
                onClose={() => setOpen(false)}
                title={title ?? t('common.areYouSure')}
                footer={
                    <>
                        <button type="button" className="btn btn-secondary" onClick={() => setOpen(false)}>
                            {t('common.cancel')}
                        </button>
                        <button
                            type="button"
                            className={danger ? 'btn btn-danger' : 'btn btn-primary'}
                            autoFocus
                            onClick={() => {
                                setOpen(false);
                                onConfirm();
                            }}
                        >
                            {confirmLabel ?? t('common.confirm')}
                        </button>
                    </>
                }
            >
                {message}
            </Modal>
        </>
    );
}

export function CopyButton({ text }: { text: string }) {
    const t = useT();
    const [copied, setCopied] = useState(false);
    const copy = async () => {
        try {
            await navigator.clipboard.writeText(text);
        } catch {
            const area = document.createElement('textarea');
            area.value = text;
            document.body.appendChild(area);
            area.select();
            document.execCommand('copy');
            area.remove();
        }
        setCopied(true);
        setTimeout(() => setCopied(false), 2000);
    };
    return (
        <button type="button" className="btn btn-secondary btn-sm" onClick={() => void copy()}>
            {copied ? <IconCheck size={14} /> : <IconCopy size={14} />}
            {copied ? t('common.copied') : t('common.copy')}
        </button>
    );
}

/** Returns the current URL with the given query parameters replaced (empty values are dropped). */
export function urlWith(current: string, params: Record<string, string | number | null | undefined>): string {
    const url = new URL(current, 'http://local');
    for (const [key, value] of Object.entries(params)) {
        if (value === null || value === undefined || value === '' || value === 0) {
            url.searchParams.delete(key);
        } else {
            url.searchParams.set(key, String(value));
        }
    }
    const qs = url.searchParams.toString();
    return url.pathname + (qs ? `?${qs}` : '');
}

export function Pagination<T>({ paginator }: { paginator: Paginator<T> }) {
    const t = useT();
    const { url } = usePage();
    if (paginator.last_page <= 1) {
        return paginator.total > 0 ? (
            <p className="px-4 py-3 text-xs text-slate-500">
                {t('common.showing', { from: paginator.from ?? 0, to: paginator.to ?? 0, total: paginator.total })}
            </p>
        ) : null;
    }
    const links = paginator.links ?? [];
    const pages = links.slice(1, -1);
    const pageHref = (page: number) => urlWith(url, { page: page > 1 ? page : null });
    const current = paginator.current_page;
    return (
        <nav
            className="flex flex-wrap items-center justify-between gap-3 border-t border-slate-200 px-4 py-3"
            aria-label="Pagination"
        >
            <p className="text-xs text-slate-500">
                {t('common.showing', { from: paginator.from ?? 0, to: paginator.to ?? 0, total: paginator.total })}
            </p>
            <div className="flex flex-wrap items-center gap-1">
                {current > 1 ? (
                    <Link href={pageHref(current - 1)} className="btn btn-secondary btn-sm" preserveScroll>
                        {t('common.previous')}
                    </Link>
                ) : (
                    <span className="btn btn-secondary btn-sm opacity-50">{t('common.previous')}</span>
                )}
                {pages.map((link, i) =>
                    link.page ? (
                        <Link
                            key={i}
                            href={pageHref(link.page)}
                            className={cx('btn btn-sm tabular-nums', link.active ? 'btn-primary' : 'btn-ghost')}
                            aria-current={link.active ? 'page' : undefined}
                        >
                            {link.page}
                        </Link>
                    ) : (
                        <span key={i} className="px-1 text-xs text-slate-400">
                            …
                        </span>
                    ),
                )}
                {current < paginator.last_page ? (
                    <Link href={pageHref(current + 1)} className="btn btn-secondary btn-sm">
                        {t('common.next')}
                    </Link>
                ) : (
                    <span className="btn btn-secondary btn-sm opacity-50">{t('common.next')}</span>
                )}
            </div>
        </nav>
    );
}

export function Alert({
    tone = 'amber',
    children,
    onClose,
}: {
    tone?: Tone;
    children: ReactNode;
    onClose?: () => void;
}) {
    return (
        <div className={cx('flex items-start gap-3 rounded-md px-4 py-3 text-sm ring-1 ring-inset', toneClasses[tone])}>
            <div className="min-w-0 flex-1">{children}</div>
            {onClose && (
                <button type="button" onClick={onClose} className="opacity-60 hover:opacity-100">
                    <IconX size={16} />
                </button>
            )}
        </div>
    );
}

export function DescriptionList({ items, rows }: { items: [ReactNode, ReactNode][]; rows?: boolean }) {
    if (rows) {
        return (
            <dl className="divide-y divide-slate-100 text-sm">
                {items.map(([term, value], i) => (
                    <div key={i} className="flex items-baseline justify-between gap-4 py-2 first:pt-0 last:pb-0">
                        <dt className="shrink-0 text-xs text-slate-500">{term}</dt>
                        <dd className="min-w-0 truncate text-end text-slate-800">{value}</dd>
                    </div>
                ))}
            </dl>
        );
    }
    return (
        <dl className="grid grid-cols-1 gap-x-6 gap-y-3 text-sm sm:grid-cols-2">
            {items.map(([term, value], i) => (
                <div key={i} className="min-w-0">
                    <dt className="text-xs text-slate-500">{term}</dt>
                    <dd className="mt-0.5 truncate text-slate-800">{value}</dd>
                </div>
            ))}
        </dl>
    );
}
