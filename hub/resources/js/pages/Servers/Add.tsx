import { Link, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';
import { Alert, Card, CopyButton, Field, PageHeader } from '@/components/ui';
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

    return (
        <>
            <PageHeader
                title={t('add.title')}
                description={t('add.intro')}
                back={{ href: '/servers', label: t('nav.servers') }}
            />

            <div className="max-w-3xl space-y-6">
                {enrollment ? (
                    <Card
                        title={
                            enrollment.name ? `${t('add.commandTitle')} · ${enrollment.name}` : t('add.commandTitle')
                        }
                    >
                        <p className="mb-3 text-sm text-slate-600">{t('add.commandHint')}</p>
                        <div className="relative rounded-md bg-slate-900 p-4 pe-24" dir="ltr">
                            <code className="block font-mono text-xs leading-relaxed break-all text-slate-100 select-all">
                                {enrollment.command}
                            </code>
                            <div className="absolute end-3 top-3">
                                <CopyButton text={enrollment.command} />
                            </div>
                        </div>
                        <p
                            className="mt-3 text-sm text-slate-600"
                            title={formatDateTime(enrollment.expires_at, t.locale)}
                        >
                            {t('add.expires', { time: formatRelative(enrollment.expires_at, t.locale) })}
                        </p>
                        {enrollment.hub_url.startsWith('http://') && (
                            <div className="mt-3">
                                <Alert tone="amber">{t('add.insecureNote')}</Alert>
                            </div>
                        )}
                        <p className="mt-3 text-sm text-slate-500">{t('add.waiting')}</p>
                        <div className="mt-5 flex gap-2">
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
                                    onChange={(e) => form.setData('name', e.target.value)}
                                    autoFocus
                                />
                            </Field>
                            <Field label={t('add.group')} htmlFor="group" error={form.errors.server_group_id} optional>
                                <select
                                    id="group"
                                    className="input"
                                    value={form.data.server_group_id}
                                    onChange={(e) => form.setData('server_group_id', e.target.value)}
                                >
                                    <option value="">{t('add.noGroup')}</option>
                                    {(groups ?? []).map((g) => (
                                        <option key={g.id} value={g.id}>
                                            {g.name}
                                        </option>
                                    ))}
                                </select>
                            </Field>
                            <button type="submit" className="btn btn-primary" disabled={form.processing}>
                                {t('add.submit')}
                            </button>
                        </form>
                    </Card>
                )}
            </div>
        </>
    );
}
