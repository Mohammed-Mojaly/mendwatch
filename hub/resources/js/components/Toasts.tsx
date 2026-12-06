import { usePage } from '@inertiajs/react';
import { useEffect, useRef, useState } from 'react';
import { useT } from '@/i18n';
import { cx } from './ui';
import { IconAlert, IconCheck, IconX } from './icons';

interface Toast {
    id: number;
    tone: 'success' | 'error' | 'info';
    /** A flash code such as "saved", or a literal message. */
    message: string;
    detail?: string;
}

let nextId = 1;

/** Shows the page's flash data (and the session `status` notice) as dismissible toasts. */
export function Toasts() {
    const t = useT();
    const page = usePage();
    const flash = page.flash;
    const status = page.props.status;
    const [toasts, setToasts] = useState<Toast[]>([]);
    const lastStatus = useRef<unknown>(null);

    useEffect(() => {
        const add: Toast[] = [];
        if (flash && typeof flash.success === 'string') {
            add.push({ id: nextId++, tone: 'success', message: flash.success });
        }
        if (flash && typeof flash.error === 'string') {
            add.push({
                id: nextId++,
                tone: 'error',
                message: flash.error,
                detail: typeof flash.detail === 'string' ? flash.detail : undefined,
            });
        }
        if (add.length > 0) {
            setToasts((cur) => [...cur, ...add].slice(-4));
        }
    }, [flash]);

    useEffect(() => {
        if (typeof status === 'string' && status !== '' && status !== lastStatus.current) {
            setToasts((cur) => [...cur, { id: nextId++, tone: 'info' as const, message: status }].slice(-4));
        }
        lastStatus.current = status;
    }, [status]);

    useEffect(() => {
        if (toasts.length === 0) {
            return;
        }
        const timer = setTimeout(() => setToasts((cur) => cur.slice(1)), toasts[0].tone === 'error' ? 9000 : 5000);
        return () => clearTimeout(timer);
    }, [toasts]);

    return (
        <div
            aria-live="polite"
            className="pointer-events-none fixed inset-x-0 top-4 z-50 flex flex-col items-center gap-2 px-4 sm:items-end sm:pe-6"
        >
            {toasts.map((toast) => (
                <div
                    key={toast.id}
                    role={toast.tone === 'error' ? 'alert' : 'status'}
                    className={cx(
                        'pointer-events-auto flex w-full max-w-sm items-start gap-3 rounded-lg border bg-white px-4 py-3 text-sm shadow-lg',
                        toast.tone === 'error'
                            ? 'border-red-200'
                            : toast.tone === 'success'
                              ? 'border-emerald-200'
                              : 'border-slate-200',
                    )}
                >
                    <span
                        className={cx(
                            'mt-0.5',
                            toast.tone === 'error'
                                ? 'text-red-600'
                                : toast.tone === 'success'
                                  ? 'text-emerald-600'
                                  : 'text-slate-500',
                        )}
                    >
                        {toast.tone === 'error' ? <IconAlert size={16} /> : <IconCheck size={16} />}
                    </span>
                    <div className="min-w-0 flex-1">
                        <p className="font-medium text-slate-800">
                            {t.dynamic(`flash.${toast.message}`, toast.message)}
                        </p>
                        {toast.detail && <p className="mt-1 text-xs break-words text-slate-500">{toast.detail}</p>}
                    </div>
                    <button
                        type="button"
                        className="text-slate-400 hover:text-slate-700"
                        aria-label={t('common.dismiss')}
                        onClick={() => setToasts((cur) => cur.filter((x) => x.id !== toast.id))}
                    >
                        <IconX size={16} />
                    </button>
                </div>
            ))}
        </div>
    );
}
