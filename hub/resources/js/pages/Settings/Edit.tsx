import { Form, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';
import { Card, Checkbox, Field, PageHeader } from '@/components/ui';
import { useT } from '@/i18n';

interface Settings {
    hub_url: string;
    offline_seconds: number;
    retention_raw_hours: number;
    retention_minute_days: number;
    retention_hour_days: number;
    allow_insecure_agents: boolean;
}

interface Props {
    settings: Settings;
    release_url: string;
}

function NumberField({
    id,
    label,
    hint,
    error,
    value,
    min,
    max,
    onChange,
}: {
    id: string;
    label: string;
    hint: string;
    error?: string;
    value: number;
    min: number;
    max: number;
    onChange: (v: number) => void;
}) {
    return (
        <Field label={label} htmlFor={id} hint={hint} error={error}>
            <input
                id={id}
                type="number"
                min={min}
                max={max}
                className="input tabular-nums"
                value={Number.isNaN(value) ? '' : value}
                onChange={(e) => onChange(e.target.valueAsNumber)}
                required
            />
        </Field>
    );
}

export default function SettingsEdit({ settings, release_url }: Props) {
    const t = useT();
    const form = useForm({ ...settings });
    const d = form.data;

    const submit = (e: FormEvent) => {
        e.preventDefault();
        form.patch('/settings', { preserveScroll: true });
    };

    return (
        <>
            <PageHeader title={t('settings.title')} />

            <div className="max-w-3xl space-y-6">
                <form onSubmit={submit} className="space-y-6">
                    <Card title={t('settings.hub')}>
                        <div className="space-y-5">
                            <Field
                                label={t('settings.hubUrl')}
                                htmlFor="hub_url"
                                hint={t('settings.hubUrlHint')}
                                error={form.errors.hub_url}
                            >
                                <input
                                    id="hub_url"
                                    type="url"
                                    className="input"
                                    dir="ltr"
                                    value={d.hub_url}
                                    onChange={(e) => form.setData('hub_url', e.target.value)}
                                    required
                                />
                            </Field>
                            <NumberField
                                id="offline_seconds"
                                label={t('settings.offline')}
                                hint={t('settings.offlineHint')}
                                error={form.errors.offline_seconds}
                                value={d.offline_seconds}
                                min={20}
                                max={3600}
                                onChange={(v) => form.setData('offline_seconds', v)}
                            />
                            <Checkbox
                                label={t('settings.insecure')}
                                hint={t('settings.insecureHint')}
                                checked={d.allow_insecure_agents}
                                onChange={(v) => form.setData('allow_insecure_agents', v)}
                            />
                            {release_url && (
                                <div>
                                    <span className="label">{t('settings.releaseUrl')}</span>
                                    <p className="font-mono text-xs break-all text-slate-600" dir="ltr">
                                        {release_url}
                                    </p>
                                </div>
                            )}
                        </div>
                    </Card>

                    <Card title={t('settings.retention')}>
                        <div className="grid grid-cols-1 gap-5 md:grid-cols-3">
                            <NumberField
                                id="raw"
                                label={t('settings.raw')}
                                hint={t('settings.rawHint')}
                                error={form.errors.retention_raw_hours}
                                value={d.retention_raw_hours}
                                min={1}
                                max={168}
                                onChange={(v) => form.setData('retention_raw_hours', v)}
                            />
                            <NumberField
                                id="minute"
                                label={t('settings.minute')}
                                hint={t('settings.minuteHint')}
                                error={form.errors.retention_minute_days}
                                value={d.retention_minute_days}
                                min={1}
                                max={90}
                                onChange={(v) => form.setData('retention_minute_days', v)}
                            />
                            <NumberField
                                id="hour"
                                label={t('settings.hour')}
                                hint={t('settings.hourHint')}
                                error={form.errors.retention_hour_days}
                                value={d.retention_hour_days}
                                min={7}
                                max={1825}
                                onChange={(v) => form.setData('retention_hour_days', v)}
                            />
                        </div>
                    </Card>

                    <button type="submit" className="btn btn-primary" disabled={form.processing}>
                        {form.processing ? t('common.saving') : t('common.save')}
                    </button>
                </form>

                <Card title={t('settings.password')}>
                    <Form
                        action="/password"
                        method="patch"
                        className="space-y-4"
                        options={{ preserveScroll: true }}
                        resetOnSuccess
                        resetOnError={['current_password', 'password', 'password_confirmation']}
                    >
                        {({ errors, processing }) => (
                            <>
                                <Field
                                    label={t('settings.currentPassword')}
                                    htmlFor="current_password"
                                    error={errors.current_password}
                                >
                                    <input
                                        id="current_password"
                                        name="current_password"
                                        type="password"
                                        className="input"
                                        autoComplete="current-password"
                                        required
                                    />
                                </Field>
                                <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
                                    <Field
                                        label={t('settings.newPassword')}
                                        htmlFor="new_password"
                                        error={errors.password}
                                    >
                                        <input
                                            id="new_password"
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
                                <button type="submit" className="btn btn-secondary" disabled={processing}>
                                    {t('settings.updatePassword')}
                                </button>
                            </>
                        )}
                    </Form>
                </Card>
            </div>
        </>
    );
}
