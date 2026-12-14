import { Link, router, useForm } from '@inertiajs/react';
import { type FormEvent, useState } from 'react';
import { SearchInput } from '@/components/data';
import { IconArrowRight, IconGroups, IconPencil, IconPlus, IconTrash } from '@/components/icons';
import { Card, ConfirmButton, cx, Dot, EmptyState, Field, Modal, PageHeader, serverTone } from '@/components/ui';
import { useT } from '@/i18n';
import type { ServerGroup } from '@/types';

interface ServerOption {
    id: number;
    name: string;
    status: string;
}

interface Props {
    groups: ServerGroup[] | null;
    servers: ServerOption[] | null;
}

const SHOWN = 8;

function GroupForm({ group, servers, onDone }: { group?: ServerGroup; servers: ServerOption[]; onDone: () => void }) {
    const t = useT();
    const [query, setQuery] = useState('');
    const form = useForm({
        name: group?.name ?? '',
        description: group?.description ?? '',
        server_ids: (group?.servers ?? []).map((s) => s.id),
    });

    const submit = (e: FormEvent) => {
        e.preventDefault();
        const options = { preserveScroll: true, onSuccess: () => onDone() };
        if (group) {
            form.put(`/groups/${group.id}`, options);
        } else {
            form.post('/groups', options);
        }
    };
    const id = group ? `g${group.id}` : 'new';
    const q = query.trim().toLowerCase();
    const visible = q ? servers.filter((s) => s.name.toLowerCase().includes(q)) : servers;
    const selected = form.data.server_ids;
    const toggle = (sid: number) =>
        form.setData('server_ids', selected.includes(sid) ? selected.filter((x) => x !== sid) : [...selected, sid]);

    return (
        <form onSubmit={submit} className="space-y-5">
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                <Field label={t('common.name')} htmlFor={`${id}-name`} error={form.errors.name}>
                    <input
                        id={`${id}-name`}
                        className="input"
                        value={form.data.name}
                        onChange={(e) => form.setData('name', e.target.value)}
                        required
                        autoFocus
                    />
                </Field>
                <Field label={t('common.description')} htmlFor={`${id}-desc`} error={form.errors.description} optional>
                    <input
                        id={`${id}-desc`}
                        className="input"
                        value={form.data.description}
                        onChange={(e) => form.setData('description', e.target.value)}
                    />
                </Field>
            </div>
            <div>
                <div className="mb-1.5 flex items-center justify-between gap-2">
                    <span className="label mb-0!">{t('groups.servers')}</span>
                    <span className="text-xs text-slate-500 tabular-nums">
                        {t('groups.selected', { n: selected.length, total: servers.length })}
                    </span>
                </div>
                {servers.length === 0 ? (
                    <p className="text-sm text-slate-500">{t('groups.noServers')}</p>
                ) : (
                    <div className="overflow-hidden rounded-lg border border-slate-200">
                        {servers.length > 8 && (
                            <div className="border-b border-slate-200 p-2">
                                <SearchInput value={query} onChange={setQuery} placeholder={t('groups.findServer')} />
                            </div>
                        )}
                        <ul className="grid max-h-64 grid-cols-1 gap-1 overflow-y-auto p-2 sm:grid-cols-2">
                            {visible.map((s) => {
                                const on = selected.includes(s.id);
                                return (
                                    <li key={s.id}>
                                        <label
                                            className={cx(
                                                'flex cursor-pointer items-center gap-2.5 rounded-md px-2.5 py-1.5 text-sm transition-colors',
                                                on ? 'bg-brand-50 text-brand-800' : 'text-slate-700 hover:bg-slate-50',
                                            )}
                                        >
                                            <input
                                                type="checkbox"
                                                className="size-4 shrink-0 rounded border-slate-300 accent-brand-600"
                                                checked={on}
                                                onChange={() => toggle(s.id)}
                                            />
                                            <Dot tone={serverTone(s.status)} />
                                            <span className="truncate">{s.name}</span>
                                        </label>
                                    </li>
                                );
                            })}
                            {visible.length === 0 && (
                                <li className="col-span-full px-2.5 py-2 text-xs text-slate-500">
                                    {t('groups.noMatch')}
                                </li>
                            )}
                        </ul>
                    </div>
                )}
                {Object.entries(form.errors as Record<string, string>)
                    .filter(([k]) => k.startsWith('server_ids'))
                    .map(([k, v]) => (
                        <p key={k} className="mt-1 text-xs font-medium text-red-600">
                            {v}
                        </p>
                    ))}
            </div>
            <div className="flex justify-end gap-2 border-t border-slate-100 pt-4">
                <button type="button" className="btn btn-secondary" onClick={onDone}>
                    {t('common.cancel')}
                </button>
                <button type="submit" className="btn btn-primary" disabled={form.processing}>
                    {group ? t('common.save') : t('groups.create')}
                </button>
            </div>
        </form>
    );
}

function GroupCard({ group, onEdit }: { group: ServerGroup; onEdit: () => void }) {
    const t = useT();
    const members = group.servers ?? [];
    const online = members.filter((s) => s.status === 'online').length;
    const offline = members.filter((s) => s.status === 'offline').length;
    const other = members.length - online - offline;
    const pct = (n: number) => (members.length ? `${(n / members.length) * 100}%` : '0%');
    const shown = [...members].sort((a, b) => Number(b.status === 'offline') - Number(a.status === 'offline'));

    return (
        <section className="card flex flex-col">
            <header className="flex items-start gap-3 p-5 pb-3">
                <span className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-brand-50 text-brand-700 ring-1 ring-brand-600/20 ring-inset">
                    <IconGroups size={17} />
                </span>
                <div className="min-w-0 flex-1">
                    <h2 className="truncate text-sm font-semibold text-slate-900">{group.name}</h2>
                    <p className="truncate text-xs text-slate-500">
                        {group.description || t('groups.serverCount', { n: members.length })}
                    </p>
                </div>
                <div className="-me-1 flex shrink-0 items-center">
                    <button
                        type="button"
                        className="btn btn-ghost btn-sm btn-icon"
                        onClick={onEdit}
                        aria-label={t('common.edit')}
                        title={t('common.edit')}
                    >
                        <IconPencil size={15} />
                    </button>
                    <ConfirmButton
                        className="btn btn-ghost btn-sm btn-icon text-slate-500 hover:text-red-700"
                        message={t('groups.deleteConfirm', { name: group.name })}
                        confirmLabel={t('common.delete')}
                        onConfirm={() => router.delete(`/groups/${group.id}`, { preserveScroll: true })}
                        ariaLabel={t('common.delete')}
                    >
                        <IconTrash size={15} />
                    </ConfirmButton>
                </div>
            </header>

            <div className="px-5">
                <div className="flex items-baseline justify-between text-xs">
                    <span className="text-slate-500">
                        <span className="text-lg font-semibold text-slate-900 tabular-nums">{members.length}</span>{' '}
                        {t('groups.serversLabel')}
                    </span>
                    <span className="flex items-center gap-3 text-slate-500 tabular-nums">
                        <span className="inline-flex items-center gap-1">
                            <span className="size-1.5 rounded-full bg-emerald-500" aria-hidden="true" />
                            {t('groups.onlineN', { n: online })}
                        </span>
                        {offline > 0 && (
                            <span className="inline-flex items-center gap-1 font-medium text-red-700">
                                <span className="size-1.5 rounded-full bg-red-500" aria-hidden="true" />
                                {t('groups.offlineN', { n: offline })}
                            </span>
                        )}
                    </span>
                </div>
                <div className="mt-2 flex h-1.5 overflow-hidden rounded-full bg-slate-100" aria-hidden="true">
                    <span className="bg-emerald-500" style={{ width: pct(online) }} />
                    <span className="bg-red-500" style={{ width: pct(offline) }} />
                    <span className="bg-slate-300" style={{ width: pct(other) }} />
                </div>
            </div>

            <div className="flex-1 px-5 pt-4 pb-2">
                {members.length === 0 ? (
                    <button
                        type="button"
                        onClick={onEdit}
                        className="flex w-full items-center justify-center gap-2 rounded-lg border border-dashed border-slate-300 px-3 py-4 text-xs text-slate-500 transition-colors hover:border-brand-500 hover:text-brand-700"
                    >
                        <IconPlus size={14} />
                        {t('groups.addServers')}
                    </button>
                ) : (
                    <ul className="flex flex-wrap gap-1.5">
                        {shown.slice(0, SHOWN).map((s) => (
                            <li key={s.id}>
                                <Link
                                    href={`/servers/${s.id}`}
                                    className="inline-flex max-w-48 items-center gap-1.5 rounded-md border border-slate-200 bg-white px-2 py-1 text-xs text-slate-700 transition-colors hover:border-slate-300 hover:text-slate-900"
                                >
                                    <Dot tone={serverTone(s.status)} />
                                    <span className="truncate">{s.name}</span>
                                </Link>
                            </li>
                        ))}
                        {members.length > SHOWN && (
                            <li>
                                <Link
                                    href={`/servers?group=${group.id}`}
                                    className="inline-flex items-center rounded-md bg-slate-100 px-2 py-1 text-xs font-medium text-slate-600 hover:text-slate-900"
                                >
                                    {t('groups.more', { n: members.length - SHOWN })}
                                </Link>
                            </li>
                        )}
                    </ul>
                )}
            </div>

            {members.length > 0 && (
                <Link
                    href={`/servers?group=${group.id}`}
                    className="mt-2 flex items-center justify-between border-t border-slate-100 px-5 py-2.5 text-xs font-medium text-brand-700 hover:text-brand-800"
                >
                    {t('groups.viewServers')}
                    <IconArrowRight size={14} />
                </Link>
            )}
        </section>
    );
}

export default function GroupsIndex({ groups, servers }: Props) {
    const t = useT();
    const [creating, setCreating] = useState(false);
    const [editing, setEditing] = useState<number | null>(null);
    const [query, setQuery] = useState('');
    const list = groups ?? [];
    const serverList = servers ?? [];
    const editGroup = list.find((g) => g.id === editing);

    const q = query.trim().toLowerCase();
    const visible = q
        ? list.filter(
              (g) =>
                  g.name.toLowerCase().includes(q) ||
                  g.description.toLowerCase().includes(q) ||
                  (g.servers ?? []).some((s) => s.name.toLowerCase().includes(q)),
          )
        : list;
    const grouped = new Set(list.flatMap((g) => (g.servers ?? []).map((s) => s.id)));
    const ungrouped = serverList.filter((s) => !grouped.has(s.id)).length;

    return (
        <>
            <PageHeader
                title={t('groups.title')}
                description={t('groups.intro')}
                icon={<IconGroups size={20} />}
                actions={
                    <button type="button" className="btn btn-primary" onClick={() => setCreating(true)}>
                        <IconPlus size={16} />
                        {t('groups.new')}
                    </button>
                }
            />

            {list.length === 0 ? (
                <Card>
                    <EmptyState
                        title={t('groups.empty')}
                        description={t('groups.emptyHint')}
                        icon={<IconGroups size={22} />}
                    >
                        <button type="button" className="btn btn-primary btn-sm mt-2" onClick={() => setCreating(true)}>
                            <IconPlus size={14} />
                            {t('groups.new')}
                        </button>
                    </EmptyState>
                </Card>
            ) : (
                <>
                    <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
                        <p className="text-xs text-slate-500">
                            {t('groups.summary', { n: list.length })}
                            {ungrouped > 0 && (
                                <>
                                    <span className="mx-1.5 text-slate-300">·</span>
                                    {t('groups.ungrouped', { n: ungrouped })}
                                </>
                            )}
                        </p>
                        {list.length > 6 && (
                            <SearchInput
                                value={query}
                                onChange={setQuery}
                                placeholder={t('groups.search')}
                                className="w-full sm:w-64"
                            />
                        )}
                    </div>
                    {visible.length === 0 ? (
                        <Card>
                            <EmptyState title={t('groups.noMatch')} />
                        </Card>
                    ) : (
                        <div className="grid animate-fade-in grid-cols-1 gap-5 md:grid-cols-2 xl:grid-cols-3">
                            {visible.map((g) => (
                                <GroupCard key={g.id} group={g} onEdit={() => setEditing(g.id)} />
                            ))}
                        </div>
                    )}
                </>
            )}

            <Modal
                open={creating}
                onClose={() => setCreating(false)}
                title={t('groups.new')}
                description={t('groups.intro')}
                size="lg"
            >
                {creating && <GroupForm servers={serverList} onDone={() => setCreating(false)} />}
            </Modal>
            <Modal
                open={editGroup !== undefined}
                onClose={() => setEditing(null)}
                title={editGroup ? t('groups.editTitle', { name: editGroup.name }) : ''}
                size="lg"
            >
                {editGroup && (
                    <GroupForm
                        key={editGroup.id}
                        group={editGroup}
                        servers={serverList}
                        onDone={() => setEditing(null)}
                    />
                )}
            </Modal>
        </>
    );
}
