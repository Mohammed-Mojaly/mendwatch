import { Form, router, usePage } from '@inertiajs/react';
import { useState } from 'react';
import { IconPlus, IconTrash } from '@/components/icons';
import { Badge, Card, ConfirmButton, Field, PageHeader } from '@/components/ui';
import { useT } from '@/i18n';
import { formatDateTime } from '@/lib/format';
import type { User } from '@/types';

export default function UsersIndex({ users }: { users: User[] | null }) {
    const t = useT();
    const me = usePage().props.auth.user;
    const [adding, setAdding] = useState(false);

    return (
        <>
            <PageHeader
                title={t('users.title')}
                description={t('users.intro')}
                actions={
                    !adding && (
                        <button type="button" className="btn btn-primary" onClick={() => setAdding(true)}>
                            <IconPlus size={16} />
                            {t('users.add')}
                        </button>
                    )
                }
            />

            <div className="max-w-4xl space-y-6">
                {adding && (
                    <Card title={t('users.add')}>
                        <Form
                            action="/users"
                            method="post"
                            className="space-y-4"
                            options={{ preserveScroll: true }}
                            resetOnError={['password', 'password_confirmation']}
                            onSuccess={() => setAdding(false)}
                        >
                            {({ errors, processing }) => (
                                <>
                                    <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
                                        <Field label={t('common.name')} htmlFor="u-name" error={errors.name}>
                                            <input id="u-name" name="name" className="input" required autoFocus />
                                        </Field>
                                        <Field label={t('common.email')} htmlFor="u-email" error={errors.email}>
                                            <input
                                                id="u-email"
                                                name="email"
                                                type="email"
                                                className="input"
                                                dir="ltr"
                                                autoComplete="off"
                                                required
                                            />
                                        </Field>
                                        <Field
                                            label={t('common.password')}
                                            htmlFor="u-password"
                                            error={errors.password}
                                        >
                                            <input
                                                id="u-password"
                                                name="password"
                                                type="password"
                                                className="input"
                                                autoComplete="new-password"
                                                required
                                            />
                                        </Field>
                                        <Field
                                            label={t('common.passwordConfirmation')}
                                            htmlFor="u-password2"
                                            error={errors.password_confirmation}
                                        >
                                            <input
                                                id="u-password2"
                                                name="password_confirmation"
                                                type="password"
                                                className="input"
                                                autoComplete="new-password"
                                                required
                                            />
                                        </Field>
                                    </div>
                                    <div className="flex gap-2">
                                        <button type="submit" className="btn btn-primary" disabled={processing}>
                                            {t('users.add')}
                                        </button>
                                        <button
                                            type="button"
                                            className="btn btn-secondary"
                                            onClick={() => setAdding(false)}
                                        >
                                            {t('common.cancel')}
                                        </button>
                                    </div>
                                </>
                            )}
                        </Form>
                    </Card>
                )}

                <Card padded={false}>
                    <div className="overflow-x-auto">
                        <table className="table">
                            <thead>
                                <tr>
                                    <th>{t('common.name')}</th>
                                    <th>{t('common.email')}</th>
                                    <th>{t('common.created')}</th>
                                    <th className="text-end!">{t('common.actions')}</th>
                                </tr>
                            </thead>
                            <tbody>
                                {(users ?? []).map((u) => (
                                    <tr key={u.id}>
                                        <td className="font-medium text-slate-900">
                                            {u.name} {me?.id === u.id && <Badge tone="brand">{t('users.you')}</Badge>}
                                        </td>
                                        <td className="text-slate-600" dir="ltr">
                                            <span className="inline-block">{u.email}</span>
                                        </td>
                                        <td className="text-xs text-slate-500">
                                            {formatDateTime(u.created_at, t.locale)}
                                        </td>
                                        <td className="text-end">
                                            {me?.id !== u.id && (
                                                <ConfirmButton
                                                    className="btn btn-secondary btn-sm text-red-700"
                                                    message={t('users.deleteConfirm', { name: u.name })}
                                                    confirmLabel={t('common.delete')}
                                                    onConfirm={() =>
                                                        router.delete(`/users/${u.id}`, { preserveScroll: true })
                                                    }
                                                >
                                                    <IconTrash size={14} />
                                                    {t('common.delete')}
                                                </ConfirmButton>
                                            )}
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </div>
                </Card>
            </div>
        </>
    );
}
