import { Link, useForm } from '@inertiajs/react';
import { type FormEvent, useEffect, useRef, useState } from 'react';
import { IconCheck, IconPlus, IconServer, IconTerminal } from '@/components/icons';
import { Alert, Card, CopyButton, cx, Field, PageHeader } from '@/components/ui';
import { useT } from '@/i18n';
import { formatDateTime, formatRelative } from '@/lib/format';
import type { ServerGroup } from '@/types';

interface Enrollment {
    command: string;
    token: string;
    hub_url: string;
    expires_at: string;
    name: string;
}

interface Props {
    groups: ServerGroup[] | null;
    enrollment: Enrollment | null;
}

function Steps({ step }: { step: number }) {
    const t = useT();
    const steps = [t('add.step1'), t('add.step2'), t('add.step3')];
    return (
        <ol className="space-y-4">
            {steps.map((label, i) => {
                const n = i + 1;
                const done = n < step;
                const on = n === step;
                return (
                    <li key={label} className="flex items-start gap-3">
                        <span
                            className={cx(
                                'flex size-7 shrink-0 items-center justify-center rounded-full text-xs font-semibold ring-1',
                                done
                                    ? 'bg-brand-600 text-on-accent ring-brand-600'
                                    : on
                                      ? 'bg-brand-50 text-brand-800 ring-brand-600'
                                      : 'bg-white text-slate-400 ring-slate-300',
                            )}
                        >
                            {done ? <IconCheck size={14} /> : n}
                        </span>
                        <div className="pt-1">
                            <p className={cx('text-sm font-medium', on || done ? 'text-slate-900' : 'text-slate-500')}>
                                {label}
                            </p>
                            <p className="text-xs text-slate-500">{t.dynamic(`add.step${n}Hint`, '')}</p>
                        </div>
                    </li>
                );
            })}
        </ol>
    );
}

function GroupPicker({
    groups,
    value,
    onChange,
    error,
}: {
    groups: ServerGroup[];
    value: string;
    onChange: (v: string) => void;
    error?: string;
}) {
    const t = useT();
    const [adding, setAdding] = useState(false);
    const created = useRef<string | null>(null);
    const form = useForm({ name: '', description: '', server_ids: [] as number[] });

    useEffect(() => {
        if (!created.current) return;
        const g = groups.find((x) => x.name === created.current);
        if (g) {
            created.current = null;
            onChange(String(g.id));
        }
    }, [groups, onChange]);

    const create = () => {
        const name = form.data.name.trim();
        if (!name) return;
        created.current = name;
        form.post('/groups', {
            preserveState: true,
            preserveScroll: true,
            onError: () => {
                created.current = null;
            },
            onSuccess: () => {
                form.reset();
                setAdding(false);
            },
        });
    };

    return (
        <Field
            label={t('add.group')}
            htmlFor="group"
            error={error ?? form.errors.name}
            hint={t('add.groupHint')}
            optional
        >
            {adding ? (
                <div className="flex gap-2">
                    <input
                        className="input"
                        placeholder={t('sv.groupName')}
                        aria-label={t('sv.groupName')}
                        value={form.data.name}
                        autoFocus
                        onChange={(e) => form.setData('name', e.target.value)}
                        onKeyDown={(e) => {
                            if (e.key === 'Enter') {
                                e.preventDefault();
                                create();
                            }
                            if (e.key === 'Escape') setAdding(false);
                        }}
                    />
                    <button type="button" className="btn btn-primary" onClick={create} disabled={form.processing}>
                        {t('common.create')}
                    </button>
                    <button type="button" className="btn btn-ghost" onClick={() => setAdding(false)}>
                        {t('common.cancel')}
                    </button>
                </div>
            ) : (
                <div className="flex gap-2">
                    <select id="group" className="input" value={value} onChange={(e) => onChange(e.target.value)}>
                        <option value="">{t('add.noGroup')}</option>
                        {groups.map((g) => (
                            <option key={g.id} value={g.id}>
                                {g.name}
                            </option>
                        ))}
                    </select>
                    <button type="button" className="btn btn-secondary" onClick={() => setAdding(true)}>
                        <IconPlus size={15} />
                        {t('sv.newGroup')}
                    </button>
                </div>
            )}
        </Field>
    );
}

export default function ServersAdd({ groups, enrollment }: Props) {
    const t = useT();
    const form = useForm({ name: '', server_group_id: '' });
    form.transform((data) => ({
        name: data.name.trim(),
        server_group_id: data.server_group_id ? Number(data.server_group_id) : null,
    }));

    const submit = (e: FormEvent) => {
        e.preventDefault();
        form.post('/enrollments');
    };
    const setGroup = (v: string) => form.setData('server_group_id', v);

    return (
        <>
            <PageHeader
                title={t('add.title')}
                description={t('add.intro')}
                icon={<IconServer size={20} />}
                back={{ href: '/servers', label: t('nav.servers') }}
            />

            <div className="grid grid-cols-1 gap-6 lg:grid-cols-[16rem_1fr] xl:max-w-5xl">
                <div className="lg:pt-2">
                    <Steps step={enrollment ? 2 : 1} />
                </div>

                {enrollment ? (
                    <Card
                        title={
                            <span className="flex items-center gap-2">
                                <IconTerminal size={16} />
                                {enrollment.name
                                    ? `${t('add.commandTitle')} · ${enrollment.name}`
                                    : t('add.commandTitle')}
                            </span>
                        }
                    >
                        <p className="mb-3 text-sm text-slate-600">{t('add.commandHint')}</p>
                        <div className="theme-fixed overflow-hidden rounded-xl bg-[#0b1120] ring-1 ring-white/10">
                            <div className="flex items-center justify-between gap-3 border-b border-white/10 px-4 py-2">
                                <span className="flex gap-1.5" aria-hidden="true">
                                    <span className="size-2.5 rounded-full bg-red-400/80" />
                                    <span className="size-2.5 rounded-full bg-amber-400/80" />
                                    <span className="size-2.5 rounded-full bg-emerald-400/80" />
                                </span>
                                <CopyButton text={enrollment.command} />
                            </div>
                            <code className="block p-4 font-mono text-xs leading-relaxed break-all text-slate-100 select-all">
                                <span className="text-brand-300 select-none">$ </span>
                                {enrollment.command}
                            </code>
                        </div>
                        <p className="mt-3 text-xs text-slate-500" title={formatDateTime(enrollment.expires_at)}>
                            {t('add.expires', { time: formatRelative(enrollment.expires_at) })}
                        </p>
                        {enrollment.hub_url.startsWith('http://') && (
                            <div className="mt-3">
                                <Alert tone="amber">{t('add.insecureNote')}</Alert>
                            </div>
                        )}
                        <div className="mt-5 flex items-center gap-3 rounded-lg bg-brand-50 px-4 py-3 text-sm text-brand-800">
                            <span className="relative flex size-2.5">
                                <span className="absolute inset-0 animate-ping rounded-full bg-brand-500 opacity-60" />
                                <span className="relative size-2.5 rounded-full bg-brand-500" />
                            </span>
                            {t('add.waiting')}
                        </div>
                        <div className="mt-5 flex flex-wrap gap-2">
                            <Link href="/servers" className="btn btn-primary">
                                {t('nav.servers')}
                            </Link>
                            <Link href="/enrollments/create" className="btn btn-secondary">
                                {t('add.another')}
                            </Link>
                        </div>
                    </Card>
                ) : (
                    <Card>
                        <form onSubmit={submit} className="space-y-5">
                            <Field
                                label={t('add.name')}
                                htmlFor="name"
                                error={form.errors.name}
                                hint={t('add.nameHint')}
                                optional
                            >
                                <input
                                    id="name"
                                    className="input"
                                    value={form.data.name}
                                    placeholder="web-01"
                                    onChange={(e) => form.setData('name', e.target.value)}
                                    autoFocus
                                />
                            </Field>
                            <GroupPicker
                                groups={groups ?? []}
                                value={form.data.server_group_id}
                                onChange={setGroup}
                                error={form.errors.server_group_id}
                            />
                            <div className="flex items-center gap-3 border-t border-slate-100 pt-5">
                                <button type="submit" className="btn btn-primary" disabled={form.processing}>
                                    <IconTerminal size={16} />
                                    {t('add.submit')}
                                </button>
                                <span className="text-xs text-slate-500">{t('add.supported')}</span>
                            </div>
                        </form>
                    </Card>
                )}
            </div>
        </>
    );
}
