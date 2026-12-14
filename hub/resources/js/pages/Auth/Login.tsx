import { Form, Head, usePage } from '@inertiajs/react';
import { Field } from '@/components/ui';
import { useT } from '@/i18n';

export default function Login() {
    const t = useT();
    const name = usePage().props.name;

    return (
        <div className="card p-6 shadow-xl shadow-slate-900/5 sm:p-8">
            <Head title={t('login.title')} />
            <h1 className="text-xl font-semibold tracking-tight text-slate-900">{t('login.welcome')}</h1>
            <p className="mt-1 text-sm text-slate-500">{t('login.subtitle', { name })}</p>

            <Form
                action="/login"
                method="post"
                className="mt-7 space-y-4"
                resetOnError={['password']}
                transform={(data) => ({ ...data, remember: data.remember === 'on' || data.remember === true })}
            >
                {({ errors, processing }) => (
                    <>
                        <Field label={t('common.email')} htmlFor="email" error={errors.email}>
                            <input
                                id="email"
                                name="email"
                                type="email"
                                className="input py-2.5"
                                autoComplete="username"
                                placeholder="you@example.com"
                                required
                                autoFocus
                            />
                        </Field>
                        <Field label={t('common.password')} htmlFor="password" error={errors.password}>
                            <input
                                id="password"
                                name="password"
                                type="password"
                                className="input py-2.5"
                                autoComplete="current-password"
                                required
                            />
                        </Field>
                        <label className="flex items-center gap-2 text-sm text-slate-600">
                            <input
                                type="checkbox"
                                name="remember"
                                className="size-4 rounded border-slate-300 accent-brand-600"
                            />
                            {t('login.remember')}
                        </label>
                        <button type="submit" className="btn btn-primary w-full py-2.5" disabled={processing}>
                            {processing ? t('login.signingIn') : t('login.submit')}
                        </button>
                    </>
                )}
            </Form>
        </div>
    );
}
