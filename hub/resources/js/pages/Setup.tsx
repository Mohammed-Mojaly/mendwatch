import { Form, Head, usePage } from '@inertiajs/react';
import type { ReactNode } from 'react';
import { Field } from '@/components/ui';
import { useT } from '@/i18n';

function Step({ n, title, children, last }: { n: number; title: string; children: ReactNode; last?: boolean }) {
    return (
        <fieldset className="relative ps-10">
            {!last && <span className="absolute start-3 top-8 -bottom-5 w-px bg-slate-200" aria-hidden="true" />}
            <span
                className="absolute start-0 top-0 flex size-6 items-center justify-center rounded-full bg-brand-600 text-[11px] font-semibold text-on-accent tabular-nums"
                aria-hidden="true"
            >
                {n}
            </span>
            <legend className="mb-3 text-sm leading-6 font-semibold text-slate-900">{title}</legend>
            <div className="space-y-4">{children}</div>
        </fieldset>
    );
}

export default function Setup({ hub_url }: { hub_url: string }) {
    const t = useT();
    const name = usePage().props.name;
    const defaultHub = hub_url || (typeof window !== 'undefined' ? window.location.origin : '');

    return (
        <div className="card p-6 shadow-xl shadow-slate-900/5 sm:p-8">
            <Head title={t('setup.title', { name })} />
            <h1 className="text-xl font-semibold tracking-tight text-slate-900">{t('setup.title', { name })}</h1>
            <p className="mt-1 text-sm text-slate-500">{t('setup.intro')}</p>

            <Form
                action="/setup"
                method="post"
                className="mt-7 space-y-7"
                resetOnError={['password', 'password_confirmation']}
            >
                {({ errors, processing }) => (
                    <>
                        <Step n={1} title={t('setup.code')}>
                            <Field
                                label={<span className="sr-only">{t('setup.code')}</span>}
                                htmlFor="setup_code"
                                error={errors.setup_code}
                                hint={t('setup.codeHint')}
                            >
                                <input
                                    id="setup_code"
                                    name="setup_code"
                                    className="input -mt-1.5 font-mono tracking-widest"
                                    autoComplete="off"
                                    spellCheck={false}
                                    placeholder="XXXX-XXXX-XXXX"
                                    required
                                    autoFocus
                                />
                            </Field>
                        </Step>
                        <Step n={2} title={t('setup.admin')}>
                            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                                <Field label={t('common.name')} htmlFor="name" error={errors.name}>
                                    <input id="name" name="name" className="input" autoComplete="name" required />
                                </Field>
                                <Field label={t('common.email')} htmlFor="email" error={errors.email}>
                                    <input
                                        id="email"
                                        name="email"
                                        type="email"
                                        className="input"
                                        autoComplete="email"
                                        required
                                    />
                                </Field>
                                <Field label={t('common.password')} htmlFor="password" error={errors.password}>
                                    <input
                                        id="password"
                                        name="password"
                                        type="password"
                                        className="input"
                                        autoComplete="new-password"
                                        required
                                    />
                                </Field>
                                <Field
                                    label={t('common.passwordConfirmation')}
                                    htmlFor="password_confirmation"
                                    error={errors.password_confirmation}
                                >
                                    <input
                                        id="password_confirmation"
                                        name="password_confirmation"
                                        type="password"
                                        className="input"
                                        autoComplete="new-password"
                                        required
                                    />
                                </Field>
                            </div>
                        </Step>
                        <Step n={3} title={t('setup.hub')} last>
                            <Field
                                label={t('setup.hubUrl')}
                                htmlFor="hub_url"
                                error={errors.hub_url}
                                hint={t('setup.hubUrlHint')}
                            >
                                <input
                                    id="hub_url"
                                    name="hub_url"
                                    type="url"
                                    className="input font-mono text-[13px]"
                                    defaultValue={defaultHub}
                                    required
                                />
                            </Field>
                        </Step>
                        <button type="submit" className="btn btn-primary w-full py-2.5" disabled={processing}>
                            {processing ? t('common.saving') : t('setup.submit')}
                        </button>
                    </>
                )}
            </Form>
        </div>
    );
}
