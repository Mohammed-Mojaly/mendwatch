import { Head, Link } from '@inertiajs/react';
import { IconAlert, IconArrowRight, IconSearch, IconShield } from '@/components/icons';
import { useT } from '@/i18n';

interface Props {
    error: {
        status: number;
        message: string;
    };
}

export default function Error({ error }: Props) {
    const t = useT();
    const message =
        error.status === 404
            ? t('error.404')
            : error.status === 403
              ? t('error.403')
              : error.message || t('error.title');
    const Icon = error.status === 404 ? IconSearch : error.status === 403 ? IconShield : IconAlert;
    return (
        <div className="flex min-h-[50vh] items-center justify-center">
            <Head title={String(error.status)} />
            <div className="card w-full max-w-md animate-fade-in overflow-hidden text-center">
                <div
                    className="flex flex-col items-center px-8 pt-10 pb-6"
                    style={{
                        backgroundImage: 'radial-gradient(var(--color-slate-200) 1px, transparent 1px)',
                        backgroundSize: '16px 16px',
                    }}
                >
                    <span className="flex size-14 items-center justify-center rounded-2xl bg-white text-slate-500 shadow-sm ring-1 ring-slate-200">
                        <Icon size={26} />
                    </span>
                    <p className="mt-4 bg-gradient-to-b from-slate-700 to-slate-400 bg-clip-text text-5xl font-semibold tracking-tight text-transparent tabular-nums">
                        {error.status}
                    </p>
                </div>
                <div className="px-8 pb-8">
                    <p className="text-sm text-slate-600">{message}</p>
                    <div className="mt-6 flex flex-wrap justify-center gap-2">
                        <button type="button" className="btn btn-secondary" onClick={() => window.history.back()}>
                            {t('common.back')}
                        </button>
                        <Link href="/" className="btn btn-primary">
                            {t('error.home')}
                            <IconArrowRight size={15} />
                        </Link>
                    </div>
                </div>
            </div>
        </div>
    );
}
