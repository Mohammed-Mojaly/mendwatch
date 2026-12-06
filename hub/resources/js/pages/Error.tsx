import { Head, Link } from '@inertiajs/react';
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
    return (
        <div className="flex min-h-[50vh] items-center justify-center">
            <Head title={String(error.status)} />
            <div className="card w-full max-w-md p-8 text-center">
                <p className="text-4xl font-semibold text-slate-300 tabular-nums">{error.status}</p>
                <p className="mt-3 text-sm text-slate-600">{message}</p>
                <Link href="/" className="btn btn-primary mt-6">
                    {t('error.home')}
                </Link>
            </div>
        </div>
    );
}
