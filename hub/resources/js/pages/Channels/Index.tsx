import { Link, router, useForm } from '@inertiajs/react';
import { type FormEvent, useState } from 'react';
import { IconBell, IconPencil, IconPlus, IconTrash, IconX } from '@/components/icons';
import { Badge, Card, Checkbox, ConfirmButton, EmptyState, Field, PageHeader, SeverityBadge } from '@/components/ui';
import { type Translate, useT } from '@/i18n';
import { formatRelative } from '@/lib/format';
import type { Channel, ChannelBinding, ScopeOption } from '@/types';

type Scopes = Record<string, ScopeOption[] | null>;

interface Props {
    channels: Channel[] | null;
    scopes: Scopes;
}

const EVENTS = ['opened', 'heal_succeeded', 'heal_failed', 'resolved'];
const SEVERITIES = ['info', 'warning', 'critical'];
const SCOPE_TYPES = ['global', 'group', 'server', 'rule'];

function bindingTarget(t: Translate, scopes: Scopes, b: ChannelBinding): string {
    if (b.scope_type === 'global') {
        return t('ch.allServers');
    }
    const option = (scopes[b.scope_type] ?? []).find((o) => o.id === b.scope_id);
    return `${t.dynamic(`scope.${b.scope_type}`, b.scope_type)}: ${option?.label ?? t('rules.unknownScope', { id: b.scope_id })}`;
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
        <form onSubmit={submit} className="space-y-4 rounded-md border border-slate-200 bg-slate-50 p-4">
            <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
                <Field label={t('ch.for')} htmlFor={`${id}-type`} error={errors.scope_type}>
                    <select
                        id={`${id}-type`}
                        className="input"
                        value={form.data.scope_type}
                        onChange={(e) => form.setData((cur) => ({ ...cur, scope_type: e.target.value, scope_id: '' }))}
                    >
                        {SCOPE_TYPES.map((s) => (
                            <option key={s} value={s}>
                                {s === 'global' ? t('ch.allServers') : t.dynamic(`scope.${s}`, s)}
                            </option>
                        ))}
                    </select>
                </Field>
                {form.data.scope_type !== 'global' ? (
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
                ) : (
                    <div className="hidden md:block" />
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
                <div className="flex flex-wrap gap-x-5 gap-y-2">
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
            <div className="flex gap-2">
                <button type="submit" className="btn btn-primary btn-sm" disabled={form.processing}>
                    {t('common.add')}
                </button>
                <button type="button" className="btn btn-secondary btn-sm" onClick={onDone}>
                    {t('common.cancel')}
                </button>
            </div>
        </form>
    );
}

function ChannelCard({ channel, scopes }: { channel: Channel; scopes: Scopes }) {
    const t = useT();
    const [adding, setAdding] = useState(false);
    const s = channel.summary;
    const verified = Boolean(channel.verified_at);

    return (
        <Card
            title={
                <span className="flex flex-wrap items-center gap-2">
                    <Link href={`/channels/${channel.id}/edit`} className="hover:text-brand-700">
                        {channel.name}
                    </Link>
                    <Badge>{t.dynamic(`ch.type.${channel.type}`, channel.type)}</Badge>
                    {!channel.enabled && <Badge>{t('common.disabled')}</Badge>}
                    {verified ? (
                        <Badge tone="green">{t('ch.verified')}</Badge>
                    ) : (
                        <Badge tone="amber">{t('ch.unverified')}</Badge>
                    )}
                    {channel.enabled &&
                        verified &&
                        (channel.healthy ? (
                            <Badge tone="green" dot>
                                {t('ch.healthy')}
                            </Badge>
                        ) : (
                            <Badge tone="red" dot>
                                {t('ch.unhealthy')}
                            </Badge>
                        ))}
                </span>
            }
            actions={
                <>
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
                    <Link
                        href={`/channels/${channel.id}/edit`}
                        className="btn btn-secondary btn-sm"
                        aria-label={t('common.edit')}
                        title={t('common.edit')}
                    >
                        <IconPencil size={14} />
                    </Link>
                    <ConfirmButton
                        className="btn btn-secondary btn-sm text-red-700"
                        message={t('ch.deleteConfirm', { name: channel.name })}
                        confirmLabel={t('common.delete')}
                        onConfirm={() => router.delete(`/channels/${channel.id}`, { preserveScroll: true })}
                        ariaLabel={t('common.delete')}
                    >
                        <IconTrash size={14} />
                    </ConfirmButton>
                </>
            }
        >
            <div className="grid grid-cols-1 gap-x-6 gap-y-2 text-sm md:grid-cols-2">
                {channel.type === 'smtp' ? (
                    <>
                        <p className="text-slate-600">
                            <span className="text-slate-400">{t('ch.from')}: </span>
                            <span dir="ltr">{s.from || '—'}</span>
                            <span className="text-slate-400" dir="ltr">
                                {' '}
                                ({s.host}:{s.port})
                            </span>
                        </p>
                        <p className="truncate text-slate-600">
                            <span className="text-slate-400">{t('ch.recipients')}: </span>
                            <span dir="ltr">{(s.recipients ?? []).join(', ') || '—'}</span>
                        </p>
                    </>
                ) : (
                    <p className="text-slate-600">
                        <span className="text-slate-400">{t('ch.chat')}: </span>
                        <span dir="ltr" className="font-mono text-xs">
                            {s.chat_id || '—'}
                        </span>
                    </p>
                )}
                <p className="text-slate-600">
                    <span className="text-slate-400">{t('ch.language')}: </span>
                    {t.dynamic(`lang.${channel.language}`, channel.language)}
                    {channel.last_success_at && (
                        <span className="text-slate-400">
                            {' · '}
                            {t('ch.lastSuccess')} {formatRelative(channel.last_success_at, t.locale)}
                        </span>
                    )}
                </p>
                {(!channel.healthy || !verified) && channel.last_error && (
                    <p className="text-red-700 md:col-span-2">
                        <span className="font-medium">{t('ch.lastError')}: </span>
                        {channel.last_error}
                        {channel.consecutive_failures > 0 && (
                            <span className="text-red-500">
                                {' '}
                                ({t('ch.failures', { n: channel.consecutive_failures })})
                            </span>
                        )}
                    </p>
                )}
            </div>

            <div className="mt-5 border-t border-slate-100 pt-4">
                <div className="mb-2 flex items-center justify-between">
                    <h3 className="text-xs font-semibold tracking-wide text-slate-500 uppercase">{t('ch.routing')}</h3>
                    {verified && !adding && (
                        <button type="button" className="btn btn-ghost btn-sm" onClick={() => setAdding(true)}>
                            <IconPlus size={14} />
                            {t('ch.addBinding')}
                        </button>
                    )}
                </div>
                {!verified && <p className="mb-2 text-sm text-amber-700">{t('ch.verifyFirst')}</p>}
                {(channel.bindings ?? []).length === 0 && verified && !adding && (
                    <p className="text-sm text-slate-500">{t('ch.noBindings')}</p>
                )}
                {(channel.bindings ?? []).length > 0 && (
                    <ul className="mb-3 divide-y divide-slate-100 rounded-md border border-slate-200">
                        {(channel.bindings ?? []).map((b) => (
                            <li key={b.id} className="flex flex-wrap items-center gap-3 px-3 py-2 text-sm">
                                <span className="font-medium text-slate-800">{bindingTarget(t, scopes, b)}</span>
                                <SeverityBadge severity={b.min_severity} />
                                <span className="flex-1 text-xs text-slate-500">
                                    {(b.events ?? []).map((ev) => t.dynamic(`nevent.${ev}`, ev)).join(' · ')}
                                </span>
                                <ConfirmButton
                                    className="btn btn-ghost btn-sm text-slate-500"
                                    message={t('ch.deleteBindingConfirm', { name: channel.name })}
                                    confirmLabel={t('common.remove')}
                                    onConfirm={() =>
                                        router.delete(`/bindings/${b.id}`, {
                                            preserveScroll: true,
                                            preserveState: true,
                                        })
                                    }
                                    ariaLabel={t('common.remove')}
                                >
                                    <IconX size={14} />
                                </ConfirmButton>
                            </li>
                        ))}
                    </ul>
                )}
                {adding && <BindingForm channel={channel} scopes={scopes} onDone={() => setAdding(false)} />}
            </div>
        </Card>
    );
}

export default function ChannelsIndex({ channels, scopes }: Props) {
    const t = useT();
    const list = channels ?? [];
    return (
        <>
            <PageHeader
                title={t('ch.title')}
                description={t('ch.intro')}
                actions={
                    <Link href="/channels/create" className="btn btn-primary">
                        <IconPlus size={16} />
                        {t('ch.new')}
                    </Link>
                }
            />
            {list.length === 0 ? (
                <Card>
                    <EmptyState title={t('ch.empty')} icon={<IconBell size={36} />} />
                </Card>
            ) : (
                <div className="space-y-4">
                    {list.map((c) => (
                        <ChannelCard key={c.id} channel={c} scopes={scopes} />
                    ))}
                </div>
            )}
        </>
    );
}
