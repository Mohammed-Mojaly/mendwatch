import { Link, router, useForm, usePage } from '@inertiajs/react';
import { type FormEvent, useState } from 'react';
import { Alert, Card, Checkbox, Field, PageHeader } from '@/components/ui';
import { useT } from '@/i18n';
import { translateError } from '@/i18n/errors';
import { formatRelative } from '@/lib/format';
import type { Channel } from '@/types';

interface Chat {
    id: string;
    title: string;
    type: string;
}

interface Props {
    channel: Channel | null;
    chats: Chat[] | null;
}

export default function ChannelForm({ channel, chats }: Props) {
    const t = useT();
    const pageErrors = usePage().props.errors as Record<string, string | undefined>;
    const [detecting, setDetecting] = useState(false);
    const s = channel?.summary;

    const form = useForm({
        type: channel?.type ?? 'smtp',
        name: channel?.name ?? '',
        language: channel?.language || t.locale,
        enabled: channel?.enabled ?? true,
        rate_per_minute: channel?.rate_per_minute ?? 20,
        host: s?.host ?? '',
        port: s?.port ?? 587,
        encryption: s?.encryption ?? 'starttls',
        username: s?.username ?? '',
        password: '',
        from: s?.from ?? '',
        from_name: s?.from_name ?? '',
        recipients: (s?.recipients ?? []).join('\n'),
        insecure_skip_verify: s?.insecure_skip_verify ?? false,
        bot_token: '',
        chat_id: s?.chat_id ?? '',
    });
    const d = form.data;
    form.transform((data) => ({
        type: data.type,
        name: data.name,
        language: data.language,
        enabled: data.enabled,
        rate_per_minute: Number(data.rate_per_minute) || 0,
        smtp: {
            host: data.host,
            port: Number(data.port) || 0,
            encryption: data.encryption,
            username: data.username,
            password: data.password,
            from: data.from,
            from_name: data.from_name,
            recipients: data.recipients
                .split(/[\n,;]/)
                .map((r) => r.trim())
                .filter(Boolean),
            insecure_skip_verify: data.insecure_skip_verify,
        },
        telegram: { bot_token: data.bot_token, chat_id: data.chat_id },
    }));

    const errors = form.errors as Record<string, string | undefined>;
    const configError = errors[d.type];
    const secretHint = channel?.summary.has_secret ? t('cf.secretKeep') : undefined;

    const submit = (e: FormEvent) => {
        e.preventDefault();
        const options = {
            preserveScroll: true,
            onSuccess: () => {
                const saved = { ...form.data, password: '', bot_token: '' };
                form.setDefaults(saved);
                form.setData(saved);
            },
        };
        if (channel) {
            form.put(`/channels/${channel.id}`, options);
        } else {
            form.post('/channels', options);
        }
    };

    const detect = () => {
        setDetecting(true);
        router.post(
            '/telegram-chats',
            { bot_token: d.bot_token, channel_id: channel?.id ?? 0 },
            { preserveState: true, preserveScroll: true, onFinish: () => setDetecting(false) },
        );
    };

    return (
        <>
            <PageHeader
                title={channel ? t('cf.titleEdit') : t('cf.titleNew')}
                back={{ href: '/channels', label: t('nav.channels') }}
            />

            <div className="grid max-w-5xl grid-cols-1 gap-6 lg:grid-cols-3">
                <form onSubmit={submit} className="space-y-6 lg:col-span-2">
                    {configError && <Alert tone="red">{translateError(configError, t.locale)}</Alert>}

                    <Card>
                        <div className="grid grid-cols-1 gap-5 md:grid-cols-2">
                            <Field
                                label={t('cf.type')}
                                htmlFor="type"
                                error={errors.type}
                                hint={channel ? t('cf.typeLocked') : undefined}
                            >
                                <select
                                    id="type"
                                    className="input"
                                    value={d.type}
                                    disabled={Boolean(channel)}
                                    onChange={(e) => form.setData('type', e.target.value)}
                                >
                                    <option value="smtp">{t('ch.type.smtp')}</option>
                                    <option value="telegram">{t('ch.type.telegram')}</option>
                                </select>
                            </Field>
                            <Field label={t('cf.name')} htmlFor="name" error={errors.name}>
                                <input
                                    id="name"
                                    className="input"
                                    value={d.name}
                                    onChange={(e) => form.setData('name', e.target.value)}
                                    required
                                    maxLength={120}
                                />
                            </Field>
                            <Field label={t('cf.language')} htmlFor="language" error={errors.language}>
                                <select
                                    id="language"
                                    className="input"
                                    value={d.language}
                                    onChange={(e) => form.setData('language', e.target.value)}
                                >
                                    <option value="en">{t('lang.en')}</option>
                                    <option value="ar">{t('lang.ar')}</option>
                                </select>
                            </Field>
                            <Field label={t('cf.rate')} htmlFor="rate" error={errors.rate_per_minute}>
                                <input
                                    id="rate"
                                    type="number"
                                    min={1}
                                    max={600}
                                    className="input tabular-nums"
                                    value={d.rate_per_minute}
                                    onChange={(e) => form.setData('rate_per_minute', Number(e.target.value))}
                                />
                            </Field>
                            <div className="md:col-span-2">
                                <Checkbox
                                    label={t('cf.enabled')}
                                    checked={d.enabled}
                                    onChange={(v) => form.setData('enabled', v)}
                                />
                            </div>
                        </div>
                    </Card>

                    {d.type === 'smtp' ? (
                        <Card title={t('cf.smtp')}>
                            <div className="grid grid-cols-1 gap-5 md:grid-cols-6">
                                <Field label={t('cf.host')} htmlFor="host" className="md:col-span-3">
                                    <input
                                        id="host"
                                        className="input"
                                        dir="ltr"
                                        value={d.host}
                                        onChange={(e) => form.setData('host', e.target.value)}
                                        required
                                        placeholder="smtp.example.com"
                                    />
                                </Field>
                                <Field label={t('cf.port')} htmlFor="port" className="md:col-span-1">
                                    <input
                                        id="port"
                                        type="number"
                                        min={1}
                                        max={65535}
                                        className="input tabular-nums"
                                        value={d.port}
                                        onChange={(e) => form.setData('port', Number(e.target.value))}
                                        required
                                    />
                                </Field>
                                <Field label={t('cf.encryption')} htmlFor="encryption" className="md:col-span-2">
                                    <select
                                        id="encryption"
                                        className="input"
                                        value={d.encryption}
                                        onChange={(e) => form.setData('encryption', e.target.value)}
                                    >
                                        <option value="none">{t('enc.none')}</option>
                                        <option value="starttls">{t('enc.starttls')}</option>
                                        <option value="tls">{t('enc.tls')}</option>
                                    </select>
                                </Field>
                                <Field label={t('cf.username')} htmlFor="username" className="md:col-span-3" optional>
                                    <input
                                        id="username"
                                        className="input"
                                        dir="ltr"
                                        autoComplete="off"
                                        value={d.username}
                                        onChange={(e) => form.setData('username', e.target.value)}
                                    />
                                </Field>
                                <Field
                                    label={t('cf.password')}
                                    htmlFor="password"
                                    className="md:col-span-3"
                                    hint={secretHint}
                                    optional={!channel?.summary.has_secret}
                                >
                                    <input
                                        id="password"
                                        type="password"
                                        className="input"
                                        autoComplete="new-password"
                                        placeholder={channel?.summary.has_secret ? '••••••••' : ''}
                                        value={d.password}
                                        onChange={(e) => form.setData('password', e.target.value)}
                                    />
                                </Field>
                                <Field label={t('cf.from')} htmlFor="from" className="md:col-span-3">
                                    <input
                                        id="from"
                                        type="email"
                                        className="input"
                                        dir="ltr"
                                        value={d.from}
                                        onChange={(e) => form.setData('from', e.target.value)}
                                        required
                                    />
                                </Field>
                                <Field label={t('cf.fromName')} htmlFor="from_name" className="md:col-span-3" optional>
                                    <input
                                        id="from_name"
                                        className="input"
                                        value={d.from_name}
                                        onChange={(e) => form.setData('from_name', e.target.value)}
                                    />
                                </Field>
                                <Field
                                    label={t('cf.recipients')}
                                    htmlFor="recipients"
                                    className="md:col-span-6"
                                    hint={t('cf.recipientsHint')}
                                >
                                    <textarea
                                        id="recipients"
                                        rows={3}
                                        className="input"
                                        dir="ltr"
                                        value={d.recipients}
                                        onChange={(e) => form.setData('recipients', e.target.value)}
                                        required
                                    />
                                </Field>
                                <div className="md:col-span-6">
                                    <Checkbox
                                        label={t('cf.insecure')}
                                        checked={d.insecure_skip_verify}
                                        onChange={(v) => form.setData('insecure_skip_verify', v)}
                                    />
                                </div>
                            </div>
                        </Card>
                    ) : (
                        <Card title={t('cf.telegram')}>
                            <div className="space-y-5">
                                <Field
                                    label={t('cf.botToken')}
                                    htmlFor="bot_token"
                                    hint={secretHint ?? t('cf.botTokenHint')}
                                    error={pageErrors['telegram.bot_token']}
                                    optional={Boolean(channel?.summary.has_secret)}
                                >
                                    <input
                                        id="bot_token"
                                        type="password"
                                        className="input font-mono"
                                        dir="ltr"
                                        autoComplete="off"
                                        placeholder={channel?.summary.has_secret ? '••••••••' : '123456:ABC-DEF…'}
                                        value={d.bot_token}
                                        onChange={(e) => form.setData('bot_token', e.target.value)}
                                    />
                                </Field>
                                <div className="flex flex-wrap items-end gap-3">
                                    <Field
                                        label={t('cf.chatId')}
                                        htmlFor="chat_id"
                                        hint={t('cf.chatIdHint')}
                                        className="min-w-56 flex-1"
                                    >
                                        <input
                                            id="chat_id"
                                            className="input font-mono"
                                            dir="ltr"
                                            value={d.chat_id}
                                            onChange={(e) => form.setData('chat_id', e.target.value)}
                                            required
                                        />
                                    </Field>
                                    <button
                                        type="button"
                                        className="btn btn-secondary mb-5"
                                        onClick={detect}
                                        disabled={detecting}
                                    >
                                        {detecting ? t('cf.detecting') : t('cf.detect')}
                                    </button>
                                </div>
                                <p className="-mt-3 text-xs text-slate-500">{t('cf.detectHint')}</p>
                                {chats && (
                                    <div className="rounded-md border border-slate-200">
                                        <p className="border-b border-slate-200 bg-slate-50 px-3 py-2 text-xs font-medium text-slate-600">
                                            {t('cf.chatsFound')}
                                        </p>
                                        {chats.length === 0 ? (
                                            <p className="px-3 py-3 text-sm text-slate-500">{t('cf.noChats')}</p>
                                        ) : (
                                            <ul className="divide-y divide-slate-100">
                                                {chats.map((c) => (
                                                    <li
                                                        key={c.id}
                                                        className="flex items-center gap-3 px-3 py-2 text-sm"
                                                    >
                                                        <span className="flex-1 truncate">{c.title || c.id}</span>
                                                        <span className="text-xs text-slate-400">{c.type}</span>
                                                        <span className="font-mono text-xs text-slate-500" dir="ltr">
                                                            {c.id}
                                                        </span>
                                                        <button
                                                            type="button"
                                                            className="btn btn-secondary btn-sm"
                                                            onClick={() => form.setData('chat_id', c.id)}
                                                        >
                                                            {t('cf.use')}
                                                        </button>
                                                    </li>
                                                ))}
                                            </ul>
                                        )}
                                    </div>
                                )}
                            </div>
                        </Card>
                    )}

                    <div className="flex gap-3">
                        <button type="submit" className="btn btn-primary" disabled={form.processing}>
                            {form.processing ? t('common.saving') : channel ? t('common.save') : t('cf.submitCreate')}
                        </button>
                        <Link href="/channels" className="btn btn-secondary">
                            {t('common.cancel')}
                        </Link>
                    </div>
                </form>

                <aside>
                    <Card title={t('cf.verification')}>
                        <p className="text-sm text-slate-600">{t('cf.testHint')}</p>
                        {channel && (
                            <>
                                <p className="mt-3 text-sm font-medium text-slate-800">
                                    {channel.verified_at
                                        ? t('cf.verifiedAt', { time: formatRelative(channel.verified_at, t.locale) })
                                        : t('cf.notVerified')}
                                </p>
                                {channel.last_error && (!channel.healthy || !channel.verified_at) && (
                                    <p className="mt-2 text-xs break-words text-red-700">{channel.last_error}</p>
                                )}
                                <button
                                    type="button"
                                    className="btn btn-primary mt-4 w-full"
                                    disabled={form.isDirty}
                                    title={form.isDirty ? t('cf.saveFirst') : undefined}
                                    onClick={() =>
                                        router.post(
                                            `/channels/${channel.id}/tests`,
                                            {},
                                            { preserveScroll: true, preserveState: true },
                                        )
                                    }
                                >
                                    {t('ch.sendTest')}
                                </button>
                                {form.isDirty && <p className="hint">{t('cf.saveFirst')}</p>}
                            </>
                        )}
                    </Card>
                </aside>
            </div>
        </>
    );
}
