import { Link, router, useForm } from '@inertiajs/react';
import { type ComponentType, type FormEvent, useState } from 'react';
import {
    IconArrowRight,
    IconBell,
    IconGroups,
    IconLayers,
    IconPencil,
    IconPlus,
    IconRules,
    IconServer,
    IconTrash,
    IconX,
} from '@/components/icons';
import {
    Badge,
    Card,
    Checkbox,
    ConfirmButton,
    cx,
    EmptyState,
    Field,
    Modal,
    PageHeader,
    severityTone,
    type Tone,
} from '@/components/ui';
import { type Translate, useT } from '@/i18n';
import { ChannelTypeIcon, channelState } from '@/lib/channel';
import { formatDateTime, formatRelative } from '@/lib/format';
import type { Channel, ChannelBinding, ScopeOption } from '@/types';

type Scopes = Record<string, ScopeOption[] | null>;

interface Props {
    channels: Channel[] | null;
    scopes: Scopes;
}

const EVENTS = ['opened', 'heal_succeeded', 'heal_failed', 'resolved'];
const SEVERITIES = ['info', 'warning', 'critical'];
const SCOPE_TYPES = ['global', 'group', 'server', 'rule'];

const scopeIcon: Record<string, ComponentType<{ size?: number }>> = {
    global: IconLayers,
    group: IconGroups,
    server: IconServer,
    rule: IconRules,
};

const stateRing: Record<Tone, string> = {
    green: 'bg-emerald-500',
    red: 'bg-red-500',
    amber: 'bg-amber-500',
    gray: 'bg-slate-300',
    blue: 'bg-sky-500',
    brand: 'bg-brand-500',
    violet: 'bg-violet-500',
};

function bindingTarget(t: Translate, scopes: Scopes, b: ChannelBinding): { label: string; href: string | null } {
    if (b.scope_type === 'global') {
        return { label: t('ch.allServers'), href: null };
    }
    const option = (scopes[b.scope_type] ?? []).find((o) => o.id === b.scope_id);
    const label = option?.label ?? t('rules.unknownScope', { id: b.scope_id });
    if (!option) return { label, href: null };
    const href =
        b.scope_type === 'server'
            ? `/servers/${b.scope_id}`
            : b.scope_type === 'group'
              ? `/servers?group=${b.scope_id}`
              : b.scope_type === 'rule'
                ? '/rules'
                : null;
    return { label, href };
}

function BindingForm({ channel, scopes, onDone }: { channel: Channel; scopes: Scopes; onDone: () => void }) {
    const t = useT();
    const form = useForm({ scope_type: 'global', scope_id: '', min_severity: 'warning', events: [...EVENTS] });
    const errors = form.errors as Record<string, string | undefined>;
    const eventsError = Object.entries(errors).find(([k]) => k.startsWith('events'))?.[1];
    const id = `b${channel.id}`;

    const submit = (e: FormEvent) => {
        e.preventDefault();
        form.post(`/channels/${channel.id}/bindings`, { preserveScroll: true, onSuccess: () => onDone() });
    };

    return (
        <form onSubmit={submit} className="space-y-5">
            <div>
                <span className="label">{t('ch.for')}</span>
                <div className="grid grid-cols-2 gap-2 sm:grid-cols-4" role="radiogroup" aria-label={t('ch.for')}>
                    {SCOPE_TYPES.map((s) => {
                        const Icon = scopeIcon[s];
                        const on = form.data.scope_type === s;
                        return (
                            <button
                                key={s}
                                type="button"
                                role="radio"
                                aria-checked={on}
                                onClick={() => form.setData((cur) => ({ ...cur, scope_type: s, scope_id: '' }))}
                                className={cx(
                                    'flex flex-col items-center gap-1 rounded-lg border px-2 py-2.5 text-xs font-medium transition-colors',
                                    on
                                        ? 'border-brand-500 bg-brand-50 text-brand-800 ring-1 ring-brand-500'
                                        : 'border-slate-200 text-slate-600 hover:border-slate-300 hover:text-slate-900',
                                )}
                            >
                                <Icon size={16} />
                                {s === 'global' ? t('ch.allServers') : t.dynamic(`scope.${s}`, s)}
                            </button>
                        );
                    })}
                </div>
                {errors.scope_type && <p className="mt-1 text-xs font-medium text-red-600">{errors.scope_type}</p>}
            </div>
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                {form.data.scope_type !== 'global' && (
                    <Field
                        label={t.dynamic(`scope.${form.data.scope_type}`, form.data.scope_type)}
                        htmlFor={`${id}-id`}
                        error={errors.scope_id}
                    >
                        <select
                            id={`${id}-id`}
                            className="input"
                            value={form.data.scope_id}
                            onChange={(e) => form.setData('scope_id', e.target.value)}
                            required
                        >
                            <option value="">{t('rf.choose')}</option>
                            {(scopes[form.data.scope_type] ?? []).map((o) => (
                                <option key={o.id} value={o.id}>
                                    {o.label}
                                </option>
                            ))}
                        </select>
                    </Field>
                )}
                <Field label={t('ch.minSeverity')} htmlFor={`${id}-sev`} error={errors.min_severity}>
                    <select
                        id={`${id}-sev`}
                        className="input"
                        value={form.data.min_severity}
                        onChange={(e) => form.setData('min_severity', e.target.value)}
                    >
                        {SEVERITIES.map((s) => (
                            <option key={s} value={s}>
                                {t('ch.atLeast', { severity: t.dynamic(`severity.${s}`, s) })}
                            </option>
                        ))}
                    </select>
                </Field>
            </div>
            <div>
                <span className="label">{t('ch.events')}</span>
                <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                    {EVENTS.map((ev) => (
                        <Checkbox
                            key={ev}
                            label={t.dynamic(`nevent.${ev}`, ev)}
                            checked={form.data.events.includes(ev)}
                            onChange={(on) =>
                                form.setData(
                                    'events',
                                    on ? [...form.data.events, ev] : form.data.events.filter((x) => x !== ev),
                                )
                            }
                        />
                    ))}
                </div>
                {eventsError && <p className="mt-1 text-xs font-medium text-red-600">{eventsError}</p>}
            </div>
            <div className="flex justify-end gap-2 border-t border-slate-100 pt-4">
                <button type="button" className="btn btn-secondary" onClick={onDone}>
                    {t('common.cancel')}
                </button>
                <button type="submit" className="btn btn-primary" disabled={form.processing}>
                    {t('ch.addBinding')}
                </button>
            </div>
        </form>
    );
}

function RouteRow({ channel, binding, scopes }: { channel: Channel; binding: ChannelBinding; scopes: Scopes }) {
    const t = useT();
    const target = bindingTarget(t, scopes, binding);
    const Icon = scopeIcon[binding.scope_type] ?? IconLayers;
    const events = binding.events ?? [];
    return (
        <li className="group flex items-center gap-3 px-3 py-2.5">
            <span className="flex size-7 shrink-0 items-center justify-center rounded-md bg-slate-100 text-slate-500">
                <Icon size={14} />
            </span>
            <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                    {target.href ? (
                        <Link
                            href={target.href}
                            className="truncate text-sm font-medium text-slate-800 hover:text-brand-700"
                        >
                            {target.label}
                        </Link>
                    ) : (
                        <span className="truncate text-sm font-medium text-slate-800">{target.label}</span>
                    )}
                    {binding.scope_type !== 'global' && (
                        <span className="text-[11px] text-slate-400">
                            {t.dynamic(`scope.${binding.scope_type}`, binding.scope_type)}
                        </span>
                    )}
                </div>
                <p className="mt-0.5 truncate text-xs text-slate-500">
                    {events.length === EVENTS.length
                        ? t('ch.allEvents')
                        : events.map((ev) => t.dynamic(`nevent.${ev}`, ev)).join(' · ')}
                </p>
            </div>
            <Badge tone={severityTone(binding.min_severity)}>
                {t('ch.atLeastShort', {
                    severity: t.dynamic(`severity.${binding.min_severity}`, binding.min_severity),
                })}
            </Badge>
            <ConfirmButton
                className="btn btn-ghost btn-sm btn-icon -me-1 text-slate-400 hover:text-red-700"
                message={t('ch.deleteBindingConfirm', { name: channel.name })}
                confirmLabel={t('common.remove')}
                onConfirm={() =>
                    router.delete(`/bindings/${binding.id}`, { preserveScroll: true, preserveState: true })
                }
                ariaLabel={t('common.remove')}
            >
                <IconX size={14} />
            </ConfirmButton>
        </li>
    );
}

function ChannelCard({ channel, scopes }: { channel: Channel; scopes: Scopes }) {
    const t = useT();
    const [adding, setAdding] = useState(false);
    const s = channel.summary;
    const verified = Boolean(channel.verified_at);
    const state = channelState(t, channel);
    const bindings = channel.bindings ?? [];
    const destination = channel.type === 'smtp' ? (s.recipients ?? []).join(', ') || '—' : s.chat_id || '—';

    return (
        <section className="card flex flex-col">
            <header className="flex items-start gap-3.5 p-5 pb-4">
                <ChannelTypeIcon type={channel.type} size="lg" />
                <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                        <Link
                            href={`/channels/${channel.id}/edit`}
                            className="truncate text-base font-semibold text-slate-900 hover:text-brand-700"
                        >
                            {channel.name}
                        </Link>
                        <Badge tone={state.tone} dot>
                            {state.label}
                        </Badge>
                    </div>
                    <p className="mt-0.5 truncate text-xs text-slate-500">
                        {t.dynamic(`ch.type.${channel.type}`, channel.type)}
                        <span className="mx-1.5 text-slate-300">·</span>
                        {channel.type === 'smtp' ? (
                            <span title={`${s.host}:${s.port}`}>{s.from || '—'}</span>
                        ) : (
                            <span className="font-mono">{s.chat_id || '—'}</span>
                        )}
                    </p>
                </div>
                <div className="flex shrink-0 items-center gap-1">
                    <Link
                        href={`/channels/${channel.id}/edit`}
                        className="btn btn-ghost btn-sm btn-icon"
                        aria-label={t('common.edit')}
                        title={t('common.edit')}
                    >
                        <IconPencil size={15} />
                    </Link>
                    <ConfirmButton
                        className="btn btn-ghost btn-sm btn-icon text-slate-500 hover:text-red-700"
                        message={t('ch.deleteConfirm', { name: channel.name })}
                        confirmLabel={t('common.delete')}
                        onConfirm={() => router.delete(`/channels/${channel.id}`, { preserveScroll: true })}
                        ariaLabel={t('common.delete')}
                    >
                        <IconTrash size={15} />
                    </ConfirmButton>
                </div>
            </header>

            <dl className="mx-5 grid grid-cols-3 divide-x divide-slate-100 rounded-lg bg-slate-50 py-2.5 text-center ring-1 ring-slate-100 ring-inset">
                <div className="min-w-0 px-2">
                    <dt className="eyebrow">{channel.type === 'smtp' ? t('ch.recipients') : t('ch.chat')}</dt>
                    <dd className="mt-0.5 truncate text-xs font-medium text-slate-700" title={destination}>
                        {channel.type === 'smtp' ? (s.recipients ?? []).length : destination}
                    </dd>
                </div>
                <div className="min-w-0 px-2">
                    <dt className="eyebrow">{t('ch.lastSuccess')}</dt>
                    <dd
                        className="mt-0.5 truncate text-xs font-medium text-slate-700"
                        title={formatDateTime(channel.last_success_at)}
                    >
                        {channel.last_success_at ? formatRelative(channel.last_success_at) : t('common.never')}
                    </dd>
                </div>
                <div className="min-w-0 px-2">
                    <dt className="eyebrow">{t('ch.rate')}</dt>
                    <dd className="mt-0.5 truncate text-xs font-medium text-slate-700 tabular-nums">
                        {t('ch.perMinute', { n: channel.rate_per_minute })}
                    </dd>
                </div>
            </dl>

            {(!channel.healthy || !verified) && channel.last_error && (
                <div className="mx-5 mt-3 rounded-lg bg-red-50 px-3 py-2 text-xs text-red-800 ring-1 ring-red-600/20 ring-inset">
                    <span className="font-semibold">{t('ch.lastError')}: </span>
                    <span className="break-words">{channel.last_error}</span>
                    {channel.consecutive_failures > 0 && (
                        <span className="opacity-75"> ({t('ch.failures', { n: channel.consecutive_failures })})</span>
                    )}
                </div>
            )}

            <div className="mt-4 flex flex-1 flex-col border-t border-slate-100 px-5 pt-3 pb-4">
                <div className="mb-2 flex items-center justify-between gap-2">
                    <h3 className="eyebrow flex items-center gap-2">
                        {t('ch.routing')}
                        <span className="rounded-full bg-slate-100 px-1.5 text-[10px] text-slate-500 tabular-nums">
                            {bindings.length}
                        </span>
                    </h3>
                    {verified && (
                        <button type="button" className="btn btn-ghost btn-sm" onClick={() => setAdding(true)}>
                            <IconPlus size={14} />
                            {t('ch.addBinding')}
                        </button>
                    )}
                </div>
                {!verified ? (
                    <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg bg-amber-50 px-3 py-2.5 text-xs text-amber-800 ring-1 ring-amber-600/25 ring-inset">
                        <span>{t('ch.verifyFirst')}</span>
                        <button
                            type="button"
                            className="btn btn-secondary btn-sm"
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
                    </div>
                ) : bindings.length === 0 ? (
                    <button
                        type="button"
                        onClick={() => setAdding(true)}
                        className="flex w-full items-center justify-center gap-2 rounded-lg border border-dashed border-slate-300 px-3 py-4 text-xs text-slate-500 transition-colors hover:border-brand-500 hover:text-brand-700"
                    >
                        <IconPlus size={14} />
                        {t('ch.noBindings')}
                    </button>
                ) : (
                    <ul className="divide-y divide-slate-100 rounded-lg border border-slate-200">
                        {bindings.map((b) => (
                            <RouteRow key={b.id} channel={channel} binding={b} scopes={scopes} />
                        ))}
                    </ul>
                )}
                {verified && (
                    <div className="mt-3 flex justify-end">
                        <button
                            type="button"
                            className="btn btn-ghost btn-sm text-slate-500"
                            onClick={() =>
                                router.post(
                                    `/channels/${channel.id}/tests`,
                                    {},
                                    { preserveScroll: true, preserveState: true },
                                )
                            }
                        >
                            <IconBell size={14} />
                            {t('ch.sendTest')}
                        </button>
                    </div>
                )}
            </div>

            <Modal
                open={adding}
                onClose={() => setAdding(false)}
                title={t('ch.addBinding')}
                description={t('ch.addBindingHint', { name: channel.name })}
                size="lg"
            >
                {adding && <BindingForm channel={channel} scopes={scopes} onDone={() => setAdding(false)} />}
            </Modal>
        </section>
    );
}

export default function ChannelsIndex({ channels, scopes }: Props) {
    const t = useT();
    const list = channels ?? [];
    const failing = list.filter((c) => c.enabled && c.verified_at && !c.healthy).length;
    const unverified = list.filter((c) => c.enabled && !c.verified_at).length;
    const routes = list.reduce((n, c) => n + (c.bindings ?? []).length, 0);

    return (
        <>
            <PageHeader
                title={t('ch.title')}
                description={t('ch.intro')}
                icon={<IconBell size={20} />}
                actions={
                    <>
                        <Link href="/notification-templates" className="btn btn-secondary">
                            {t('ch.editTemplates')}
                        </Link>
                        <Link href="/channels/create" className="btn btn-primary">
                            <IconPlus size={16} />
                            {t('ch.new')}
                        </Link>
                    </>
                }
            />
            {list.length === 0 ? (
                <Card>
                    <EmptyState title={t('ch.empty')} icon={<IconBell size={22} />}>
                        <Link href="/channels/create" className="btn btn-primary btn-sm mt-2">
                            <IconPlus size={14} />
                            {t('ch.new')}
                        </Link>
                    </EmptyState>
                </Card>
            ) : (
                <>
                    <div className="mb-4 flex flex-wrap items-center gap-x-5 gap-y-2 text-xs text-slate-500">
                        <span className="inline-flex items-center gap-1.5">
                            <span className={cx('size-1.5 rounded-full', stateRing.brand)} aria-hidden="true" />
                            {t('ch.summaryChannels', { n: list.length })}
                        </span>
                        <span className="inline-flex items-center gap-1.5">
                            <IconArrowRight size={12} />
                            {t('ch.summaryRoutes', { n: routes })}
                        </span>
                        {failing > 0 && (
                            <span className="inline-flex items-center gap-1.5 font-medium text-red-700">
                                <span className={cx('size-1.5 rounded-full', stateRing.red)} aria-hidden="true" />
                                {t('ch.summaryFailing', { n: failing })}
                            </span>
                        )}
                        {unverified > 0 && (
                            <span className="inline-flex items-center gap-1.5 font-medium text-amber-700">
                                <span className={cx('size-1.5 rounded-full', stateRing.amber)} aria-hidden="true" />
                                {t('ch.summaryUnverified', { n: unverified })}
                            </span>
                        )}
                    </div>
                    <div className="grid animate-fade-in grid-cols-1 gap-5 xl:grid-cols-2">
                        {list.map((c) => (
                            <ChannelCard key={c.id} channel={c} scopes={scopes} />
                        ))}
                    </div>
                </>
            )}
        </>
    );
}
