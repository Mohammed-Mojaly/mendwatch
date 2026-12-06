import { usePage } from '@inertiajs/react';
import type { ReactNode } from 'react';
import { IconGlobe, IconLogo } from '@/components/icons';
import { Toasts } from '@/components/Toasts';
import { useLocale, useT } from '@/i18n';
import { switchLocale } from './AppLayout';
import { useDocumentLocale } from './useDocumentLocale';

export default function GuestLayout({ children }: { children: ReactNode }) {
    const t = useT();
    const locale = useLocale();
    const name = usePage().props.name;
    useDocumentLocale();
    const other = locale === 'ar' ? 'en' : 'ar';

    return (
        <div className="flex min-h-screen flex-col bg-slate-100">
            <div className="flex justify-end p-4">
                <button type="button" className="btn btn-ghost btn-sm" onClick={() => switchLocale(other)} lang={other}>
                    <IconGlobe size={16} />
                    {t(other === 'ar' ? 'lang.ar' : 'lang.en')}
                </button>
            </div>
            <div className="flex flex-1 flex-col items-center px-4 pt-4 pb-16 sm:pt-10">
                <div className="mb-6 flex items-center gap-2.5">
                    <span className="flex size-9 items-center justify-center rounded-md bg-brand-600 text-white">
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
