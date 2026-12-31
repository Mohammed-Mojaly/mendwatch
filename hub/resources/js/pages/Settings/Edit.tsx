import { Form, Link, useForm } from '@inertiajs/react';
import type { ComponentType, FormEvent, ReactNode } from 'react';
import {
    IconArrowRight,
    IconAudit,
    IconClock,
    IconSettings,
    IconShield,
    IconTemplate,
    IconUsers,
} from '@/components/icons';
import { CopyButton, Field, PageHeader, Toggle } from '@/components/ui';
import { useT } from '@/i18n';

interface Settings {
    hub_url: string;
    offline_seconds: number;
    retention_raw_hours: number;
    retention_minute_days: number;
    retention_hour_days: number;
    allow_insecure_agents: boolean;
    security_scan: boolean;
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
    unit,
    onChange,
}: {
    id: string;
    label: string;
    hint: string;
    error?: string;
    value: number;
    min: number;
    max: number;
    unit: string;
    onChange: (v: number) => void;
}) {
    return (
        <Field label={label} htmlFor={id} hint={hint} error={error}>
            <div className="relative">
                <input
                    id={id}
                    type="number"
                    min={min}
                    max={max}
                    className="input pe-16 tabular-nums"
                    value={Number.isNaN(value) ? '' : value}
                    onChange={(e) => onChange(e.target.valueAsNumber)}
                    required
                />
                <span className="pointer-events-none absolute inset-y-0 end-3 flex items-center text-xs text-slate-400">
                    {unit}
                </span>
            </div>
        </Field>
    );
}

function Section({
    icon: Icon,
    title,
    description,
    children,
    footer,
}: {
    icon: ComponentType<{ size?: number }>;
    title: string;
    description: string;
    children: ReactNode;
    footer?: ReactNode;
}) {
    return (
        <section className="grid grid-cols-1 gap-x-8 gap-y-4 lg:grid-cols-3">
            <div className="lg:pt-1">
                <div className="flex items-center gap-2.5">
                    <span className="flex size-8 items-center justify-center rounded-lg bg-slate-100 text-slate-500">
                        <Icon size={16} />
                    </span>
                    <h2 className="text-sm font-semibold text-slate-900">{title}</h2>
                </div>
                <p className="mt-2 text-sm text-slate-500">{description}</p>
            </div>
            <div className="card lg:col-span-2">
                <div className="p-5">{children}</div>
                {footer && (
                    <div className="flex items-center justify-end gap-3 rounded-b-xl border-t border-slate-100 bg-slate-50/60 px-5 py-3">
                        {footer}
                    </div>
                )}
            </div>
        </section>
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

    const saveBar = (
        <>
            {form.isDirty && <span className="text-xs text-slate-500">{t('settings.unsaved')}</span>}
            <button type="submit" className="btn btn-primary" disabled={form.processing}>
                {form.processing ? t('common.saving') : t('common.save')}
            </button>
        </>
    );

    const links: { href: string; icon: ComponentType<{ size?: number }>; label: string }[] = [
        { href: '/notification-templates', icon: IconTemplate, label: t('nav.templates') },
        { href: '/users', icon: IconUsers, label: t('nav.users') },
        { href: '/audit', icon: IconAudit, label: t('nav.audit') },
    ];

    return (
        <>
            <PageHeader
                title={t('settings.title')}
                description={t('settings.intro')}
                icon={<IconSettings size={20} />}
            />

            <div className="max-w-5xl animate-fade-in space-y-10">
                <form onSubmit={submit} className="space-y-10">
                    <Section
                        icon={IconSettings}
                        title={t('settings.hub')}
                        description={t('settings.hubDesc')}
                        footer={saveBar}
                    >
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
                                    className="input font-mono text-[13px]"
                                    value={d.hub_url}
                                    onChange={(e) => form.setData('hub_url', e.target.value)}
                                    required
                                />
                            </Field>
                            <div className="sm:w-1/2">
                                <NumberField
                                    id="offline_seconds"
                                    label={t('settings.offline')}
                                    hint={t('settings.offlineHint')}
                                    error={form.errors.offline_seconds}
                                    value={d.offline_seconds}
                                    min={20}
                                    max={3600}
                                    unit={t('settings.unitSeconds')}
                                    onChange={(v) => form.setData('offline_seconds', v)}
                                />
                            </div>
                            <div className="flex items-start justify-between gap-4 rounded-lg border border-slate-200 px-4 py-3">
                                <div>
                                    <p className="text-sm font-medium text-slate-700">{t('settings.insecure')}</p>
                                    <p className="mt-0.5 text-xs text-slate-500">{t('settings.insecureHint')}</p>
                                </div>
                                <Toggle
                                    label={t('settings.insecure')}
                                    checked={d.allow_insecure_agents}
                                    onChange={(v) => form.setData('allow_insecure_agents', v)}
                                />
                            </div>
                            {release_url && (
                                <div>
                                    <span className="label">{t('settings.releaseUrl')}</span>
                                    <div className="flex items-center gap-2 rounded-lg bg-slate-50 px-3 py-2 ring-1 ring-slate-200 ring-inset">
                                        <code
                                            className="min-w-0 flex-1 truncate font-mono text-xs text-slate-600"
                                            title={release_url}
                                        >
                                            {release_url}
                                        </code>
                                        <CopyButton text={release_url} />
                                    </div>
                                </div>
                            )}
                        </div>
                    </Section>

                    <Section
                        icon={IconShield}
                        title={t('nav.security')}
                        description={t('settings.securityDesc')}
                        footer={saveBar}
                    >
                        <div className="flex items-start justify-between gap-4 rounded-lg border border-slate-200 px-4 py-3">
                            <div>
                                <p className="text-sm font-medium text-slate-700">{t('settings.securityScan')}</p>
                                <p className="mt-0.5 text-xs text-slate-500">{t('settings.securityScanHint')}</p>
                            </div>
                            <Toggle
                                label={t('settings.securityScan')}
                                checked={d.security_scan}
                                onChange={(v) => form.setData('security_scan', v)}
                            />
                        </div>
                    </Section>

                    <Section
                        icon={IconClock}
                        title={t('settings.retention')}
                        description={t('settings.retentionDesc')}
                        footer={saveBar}
                    >
                        <div className="grid grid-cols-1 gap-5 md:grid-cols-3">
                            <NumberField
                                id="raw"
                                label={t('settings.raw')}
                                hint={t('settings.rawHint')}
                                error={form.errors.retention_raw_hours}
                                value={d.retention_raw_hours}
                                min={1}
                                max={168}
                                unit={t('settings.unitHours')}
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
                                unit={t('settings.unitDays')}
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
                                unit={t('settings.unitDays')}
                                onChange={(v) => form.setData('retention_hour_days', v)}
                            />
                        </div>
                    </Section>
                </form>

                <Form
                    action="/password"
                    method="patch"
                    options={{ preserveScroll: true }}
                    resetOnSuccess
                    resetOnError={['current_password', 'password', 'password_confirmation']}
                >
                    {({ errors, processing }) => (
                        <Section
                            icon={IconShield}
                            title={t('settings.password')}
                            description={t('settings.passwordDesc')}
                            footer={
                                <button type="submit" className="btn btn-secondary" disabled={processing}>
                                    {t('settings.updatePassword')}
                                </button>
                            }
                        >
                            <div className="space-y-4">
                                <Field
                                    label={t('settings.currentPassword')}
                                    htmlFor="current_password"
                                    error={errors.current_password}
                                >
                                    <input
                                        id="current_password"
                                        name="current_password"
                                        type="password"
                                        className="input sm:w-1/2"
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
                            </div>
                        </Section>
                    )}
                </Form>

                <nav
                    className="grid grid-cols-1 gap-3 border-t border-slate-200 pt-8 sm:grid-cols-3"
                    aria-label={t('settings.related')}
                >
                    {links.map(({ href, icon: Icon, label }) => (
                        <Link
                            key={href}
                            href={href}
                            className="card card-link flex items-center gap-3 px-4 py-3 text-sm"
                        >
                            <span className="text-slate-400">
                                <Icon size={17} />
                            </span>
                            <span className="flex-1 font-medium text-slate-700">{label}</span>
                            <IconArrowRight size={14} className="text-slate-400" />
                        </Link>
                    ))}
                </nav>
            </div>
        </>
    );
}
