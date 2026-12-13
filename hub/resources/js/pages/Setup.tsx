import { Form, Head, usePage } from '@inertiajs/react';
import { Field } from '@/components/ui';
import { useT } from '@/i18n';

export default function Setup({ hub_url }: { hub_url: string }) {
    const t = useT();
    const name = usePage().props.name;
    const defaultHub = hub_url || (typeof window !== 'undefined' ? window.location.origin : '');

    return (
        <div className="card p-6 sm:p-8">
            <Head title={t('setup.title', { name })} />
            <h1 className="text-lg font-semibold text-slate-900">{t('setup.title', { name })}</h1>
            <p className="mt-1 text-sm text-slate-500">{t('setup.intro')}</p>

            <Form
                action="/setup"
                method="post"
                className="mt-6 space-y-5"
                resetOnError={['password', 'password_confirmation']}
            >
                {({ errors, processing }) => (
                    <>
                        <Field
                            label={t('setup.code')}
                            htmlFor="setup_code"
                            error={errors.setup_code}
                            hint={t('setup.codeHint')}
                        >
                            <input
                                id="setup_code"
                                name="setup_code"
                                className="input font-mono"
                                autoComplete="off"
                                spellCheck={false}
                                placeholder="XXXX-XXXX-XXXX"
                                required
                                autoFocus
                            />
                        </Field>
                        <fieldset className="space-y-4 border-t border-slate-200 pt-5">
                            <legend className="mb-3 text-xs font-semibold tracking-wide text-slate-500 uppercase">
                                {t('setup.admin')}
                            </legend>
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
                        </fieldset>
                        <fieldset className="space-y-4 border-t border-slate-200 pt-5">
                            <legend className="sr-only">{t('setup.hub')}</legend>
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
                                    className="input"
                                    defaultValue={defaultHub}
                                    required
                                />
                            </Field>
                        </fieldset>
                        <button type="submit" className="btn btn-primary w-full" disabled={processing}>
                            {processing ? t('common.saving') : t('setup.submit')}
                        </button>
                    </>
                )}
            </Form>
        </div>
    );
}
