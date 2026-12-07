import { usePage } from '@inertiajs/react';
import type { ReactNode } from 'react';
import { IconLogo } from '@/components/icons';
import { Toasts } from '@/components/Toasts';
import { useT } from '@/i18n';

export default function GuestLayout({ children }: { children: ReactNode }) {
    const t = useT();
    const name = usePage().props.name;

    return (
        <div className="flex min-h-screen flex-col bg-slate-100">
            <div className="flex flex-1 flex-col items-center px-4 pt-20 pb-16 sm:pt-26">
                <div className="mb-6 flex items-center gap-2.5">
                    <span className="flex size-9 items-center justify-center rounded-md bg-brand-600 text-on-accent">
                        <IconLogo size={22} />
                    </span>
                    <span>
                        <span className="block text-base leading-tight font-semibold text-slate-900">{name}</span>
                        <span className="block text-xs leading-tight text-slate-500">{t('app.tagline')}</span>
                    </span>
                </div>
                <div className="w-full max-w-md">{children}</div>
            </div>
            <Toasts />
        </div>
    );
}
