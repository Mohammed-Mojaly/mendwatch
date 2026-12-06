import { Link, router, useForm } from '@inertiajs/react';
import { type FormEvent, useState } from 'react';
import { IconGroups, IconPencil, IconPlus, IconTrash } from '@/components/icons';
import { Badge, Card, Checkbox, ConfirmButton, Dot, EmptyState, Field, PageHeader, serverTone } from '@/components/ui';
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

function GroupForm({ group, servers, onDone }: { group?: ServerGroup; servers: ServerOption[]; onDone: () => void }) {
    const t = useT();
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

    return (
        <form onSubmit={submit} className="space-y-4">
            <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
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
                <span className="label">{t('groups.servers')}</span>
                {servers.length === 0 ? (
                    <p className="text-sm text-slate-500">{t('groups.noServers')}</p>
                ) : (
                    <div className="grid max-h-56 grid-cols-1 gap-2 overflow-y-auto rounded-md border border-slate-200 p-3 sm:grid-cols-2 lg:grid-cols-3">
                        {servers.map((s) => (
                            <Checkbox
                                key={s.id}
                                label={
                                    <span className="inline-flex items-center gap-2">
                                        <Dot tone={serverTone(s.status)} />
                                        {s.name}
                                    </span>
                                }
                                checked={form.data.server_ids.includes(s.id)}
                                onChange={(on) =>
                                    form.setData(
                                        'server_ids',
                                        on
                                            ? [...form.data.server_ids, s.id]
                                            : form.data.server_ids.filter((x) => x !== s.id),
                                    )
                                }
                            />
                        ))}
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
            <div className="flex gap-2">
                <button type="submit" className="btn btn-primary" disabled={form.processing}>
                    {group ? t('common.save') : t('groups.create')}
                </button>
                <button type="button" className="btn btn-secondary" onClick={onDone}>
                    {t('common.cancel')}
                </button>
            </div>
        </form>
    );
}

export default function GroupsIndex({ groups, servers }: Props) {
    const t = useT();
    const [creating, setCreating] = useState(false);
    const [editing, setEditing] = useState<number | null>(null);
    const list = groups ?? [];
    const serverList = servers ?? [];

    return (
        <>
            <PageHeader
                title={t('groups.title')}
                description={t('groups.intro')}
                actions={
                    !creating && (
                        <button type="button" className="btn btn-primary" onClick={() => setCreating(true)}>
                            <IconPlus size={16} />
                            {t('groups.new')}
                        </button>
                    )
                }
            />

            <div className="space-y-4">
                {creating && (
                    <Card title={t('groups.new')}>
                        <GroupForm servers={serverList} onDone={() => setCreating(false)} />
                    </Card>
                )}

                {list.length === 0 && !creating ? (
                    <Card>
                        <EmptyState title={t('groups.empty')} icon={<IconGroups size={36} />} />
                    </Card>
                ) : (
                    list.map((g) =>
                        editing === g.id ? (
                            <Card key={g.id} title={g.name}>
                                <GroupForm group={g} servers={serverList} onDone={() => setEditing(null)} />
                            </Card>
                        ) : (
                            <div key={g.id} className="card flex flex-wrap items-start gap-4 p-5">
                                <div className="min-w-0 flex-1">
                                    <div className="flex items-center gap-2">
                                        <h2 className="text-sm font-semibold text-slate-900">{g.name}</h2>
                                        <span className="text-xs text-slate-500">
                                            {t('groups.serverCount', { n: g.servers?.length ?? 0 })}
                                        </span>
                                    </div>
                                    {g.description && <p className="mt-0.5 text-sm text-slate-500">{g.description}</p>}
                                    <div className="mt-3 flex flex-wrap gap-1.5">
                                        {(g.servers ?? []).map((s) => (
                                            <Link key={s.id} href={`/servers/${s.id}`}>
                                                <Badge>
                                                    <Dot tone={serverTone(s.status)} />
                                                    {s.name}
                                                </Badge>
                                            </Link>
                                        ))}
                                    </div>
                                </div>
                                <div className="flex gap-2">
                                    <button
                                        type="button"
                                        className="btn btn-secondary btn-sm"
                                        onClick={() => setEditing(g.id)}
                                    >
                                        <IconPencil size={14} />
                                        {t('common.edit')}
                                    </button>
                                    <ConfirmButton
                                        className="btn btn-secondary btn-sm text-red-700"
                                        message={t('groups.deleteConfirm', { name: g.name })}
                                        confirmLabel={t('common.delete')}
                                        onConfirm={() => router.delete(`/groups/${g.id}`, { preserveScroll: true })}
                                    >
                                        <IconTrash size={14} />
                                        {t('common.delete')}
                                    </ConfirmButton>
                                </div>
                            </div>
                        ),
                    )
                )}
            </div>
        </>
    );
}
