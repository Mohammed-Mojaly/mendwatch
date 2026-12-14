import { Form, router, usePage } from '@inertiajs/react';
import { useState } from 'react';
import { SearchInput, SortTh, Toolbar, useSort } from '@/components/data';
import { IconPlus, IconTrash, IconUsers } from '@/components/icons';
import { Badge, Card, ConfirmButton, EmptyState, Field, Modal, PageHeader } from '@/components/ui';
import { useT } from '@/i18n';
import { formatDateTime, formatRelative } from '@/lib/format';
import type { User } from '@/types';

const avatarTints = [
    'bg-brand-50 text-brand-800 ring-brand-600/20',
    'bg-sky-50 text-sky-800 ring-sky-600/20',
    'bg-violet-50 text-violet-800 ring-violet-600/20',
    'bg-amber-50 text-amber-800 ring-amber-600/25',
    'bg-emerald-50 text-emerald-800 ring-emerald-600/20',
];

function initials(name: string): string {
    const parts = name.trim().split(/\s+/).filter(Boolean);
    const letters = parts.length > 1 ? parts[0][0] + parts[parts.length - 1][0] : (parts[0] ?? '?').slice(0, 2);
    return letters.toUpperCase();
}

function Avatar({ user }: { user: User }) {
    return (
        <span
            className={`flex size-8 shrink-0 items-center justify-center rounded-full text-xs font-semibold ring-1 ring-inset ${avatarTints[user.id % avatarTints.length]}`}
            aria-hidden="true"
        >
            {initials(user.name)}
        </span>
    );
}

export default function UsersIndex({ users }: { users: User[] | null }) {
    const t = useT();
    const me = usePage().props.auth.user;
    const [adding, setAdding] = useState(false);
    const [query, setQuery] = useState('');
    const all = users ?? [];
    const q = query.trim().toLowerCase();
    const filtered = q ? all.filter((u) => u.name.toLowerCase().includes(q) || u.email.toLowerCase().includes(q)) : all;
    const { rows, sort } = useSort(
        filtered,
        { name: (u) => u.name, email: (u) => u.email, created: (u) => u.created_at },
        { key: 'name', dir: 'asc' },
    );

    return (
        <>
            <PageHeader
                title={t('users.title')}
                description={t('users.intro')}
                icon={<IconUsers size={20} />}
                actions={
                    <button type="button" className="btn btn-primary" onClick={() => setAdding(true)}>
                        <IconPlus size={16} />
                        {t('users.add')}
                    </button>
                }
            />

            <div className="max-w-5xl">
                <Card padded={false} className="animate-fade-in overflow-hidden">
                    <Toolbar>
                        <SearchInput
                            value={query}
                            onChange={setQuery}
                            placeholder={t('users.search')}
                            className="w-full sm:w-72"
                        />
                        <span className="ms-auto text-xs text-slate-500 tabular-nums">
                            {t('users.count', { n: all.length })}
                        </span>
                    </Toolbar>
                    {rows.length === 0 ? (
                        <EmptyState title={t('users.noMatch')} icon={<IconUsers size={22} />} />
                    ) : (
                        <div className="overflow-x-auto">
                            <table className="table">
                                <thead>
                                    <tr>
                                        <SortTh sort={sort} k="name">
                                            {t('common.name')}
                                        </SortTh>
                                        <SortTh sort={sort} k="email">
                                            {t('common.email')}
                                        </SortTh>
                                        <SortTh sort={sort} k="created">
                                            {t('common.created')}
                                        </SortTh>
                                        <th className="text-end!">
                                            <span className="sr-only">{t('common.actions')}</span>
                                        </th>
                                    </tr>
                                </thead>
                                <tbody>
                                    {rows.map((u) => (
                                        <tr key={u.id}>
                                            <td>
                                                <div className="flex items-center gap-3">
                                                    <Avatar user={u} />
                                                    <span className="font-medium text-slate-900">{u.name}</span>
                                                    {me?.id === u.id && <Badge tone="brand">{t('users.you')}</Badge>}
                                                </div>
                                            </td>
                                            <td className="text-slate-600">
                                                <a href={`mailto:${u.email}`} className="hover:text-brand-700">
                                                    {u.email}
                                                </a>
                                            </td>
                                            <td className="text-xs whitespace-nowrap text-slate-500">
                                                <time dateTime={u.created_at} title={formatDateTime(u.created_at)}>
                                                    {formatRelative(u.created_at)}
                                                </time>
                                            </td>
                                            <td className="text-end">
                                                {me?.id !== u.id && (
                                                    <ConfirmButton
                                                        className="btn btn-ghost btn-sm btn-icon text-slate-400 hover:text-red-700"
                                                        message={t('users.deleteConfirm', { name: u.name })}
                                                        confirmLabel={t('common.delete')}
                                                        onConfirm={() =>
                                                            router.delete(`/users/${u.id}`, { preserveScroll: true })
                                                        }
                                                        ariaLabel={t('common.delete')}
                                                    >
                                                        <IconTrash size={15} />
                                                    </ConfirmButton>
                                                )}
                                            </td>
                                        </tr>
                                    ))}
                                </tbody>
                            </table>
                        </div>
                    )}
                </Card>
            </div>

            <Modal
                open={adding}
                onClose={() => setAdding(false)}
                title={t('users.add')}
                description={t('users.addHint')}
                size="lg"
            >
                {adding && (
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
                                <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                                    <Field label={t('common.name')} htmlFor="u-name" error={errors.name}>
                                        <input id="u-name" name="name" className="input" required autoFocus />
                                    </Field>
                                    <Field label={t('common.email')} htmlFor="u-email" error={errors.email}>
                                        <input
                                            id="u-email"
                                            name="email"
                                            type="email"
                                            className="input"
                                            autoComplete="off"
                                            required
                                        />
                                    </Field>
                                    <Field label={t('common.password')} htmlFor="u-password" error={errors.password}>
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
                                <div className="flex justify-end gap-2 border-t border-slate-100 pt-4">
                                    <button
                                        type="button"
                                        className="btn btn-secondary"
                                        onClick={() => setAdding(false)}
                                    >
                                        {t('common.cancel')}
                                    </button>
                                    <button type="submit" className="btn btn-primary" disabled={processing}>
                                        {t('users.add')}
                                    </button>
                                </div>
                            </>
                        )}
                    </Form>
                )}
            </Modal>
        </>
    );
}
