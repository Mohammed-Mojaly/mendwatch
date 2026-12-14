import { Link, router } from '@inertiajs/react';
import { useState } from 'react';
import { FilterChips, FilterSelect, SearchInput, SortTh, Toolbar, useSort } from '@/components/data';
import { IconBell, IconPencil, IconPlus, IconRefresh, IconRules, IconTrash } from '@/components/icons';
import {
    Badge,
    Card,
    ConfirmButton,
    cx,
    EmptyState,
    PageHeader,
    SeverityBadge,
    type Tone,
    Toggle,
} from '@/components/ui';
import { type Translate, useT } from '@/i18n';
import { formatDateTime, formatRelative } from '@/lib/format';
import { describeCondition, describeTarget } from '@/lib/rules';
import type { RuleRow, ScopeOption } from '@/types';

interface Props {
    rules: RuleRow[] | null;
    affected: Record<string, number[] | null> | null;
    scopes: Record<string, ScopeOption[] | null>;
}

type ScopeFilter = 'all' | 'global' | 'group' | 'server' | 'service';
type StateFilter = 'all' | 'on' | 'off';

const scopeTones: Record<string, Tone> = { global: 'brand', group: 'blue', server: 'violet', service: 'amber' };
const severityRank: Record<string, number> = { info: 0, warning: 1, critical: 2 };

function scopeName(t: Translate, scopes: Props['scopes'], type: string, id: string): string {
    if (type === 'global') {
        return t('ch.allServers');
    }
    const option = (scopes[type] ?? []).find((o) => o.id === id);
    return option ? option.label : t('rules.unknownScope', { id });
}

function scopeHref(type: string, id: string): string | null {
    if (type === 'server') return `/servers/${id}?tab=rules`;
    if (type === 'group') return `/servers?group=${id}`;
    return null;
}

function ActionCell({ rule }: { rule: RuleRow }) {
    const t = useT();
    const then = rule.definition.then;
    const repair = then === 'restart' || then === 'reload';
    return (
        <span
            className={cx(
                'inline-flex items-center gap-1.5 text-xs font-medium',
                repair ? 'text-brand-700' : 'text-slate-600',
            )}
        >
            {repair ? <IconRefresh size={13} /> : <IconBell size={13} />}
            {t.dynamic(`rules.act.${then}`, then)}
            {repair && rule.definition.max_attempts ? (
                <span className="font-normal text-slate-400">×{rule.definition.max_attempts}</span>
            ) : null}
        </span>
    );
}

export default function RulesIndex({ rules, affected, scopes }: Props) {
    const t = useT();
    const list = rules ?? [];
    const [query, setQuery] = useState('');
    const [scope, setScope] = useState<ScopeFilter>('all');
    const [state, setState] = useState<StateFilter>('all');
    const [severity, setSeverity] = useState('');
    const [action, setAction] = useState('');
    const [origin, setOrigin] = useState('');

    const servers = (r: RuleRow) => affected?.[r.uid]?.length ?? 0;
    const q = query.trim().toLowerCase();
    const shown = list.filter((r) => {
        const def = r.definition;
        if (q) {
            const hay = [
                r.name,
                describeTarget(t, def),
                describeCondition(t, def),
                scopeName(t, scopes, r.scope_type, r.scope_id),
            ]
                .join(' ')
                .toLowerCase();
            if (!hay.includes(q)) return false;
        }
        if (scope !== 'all' && r.scope_type !== scope) return false;
        if (state === 'on' && !r.enabled) return false;
        if (state === 'off' && r.enabled) return false;
        if (severity && def.severity !== severity) return false;
        if (action === 'notify' && def.then !== 'notify') return false;
        if (action === 'repair' && def.then === 'notify') return false;
        if (origin === 'default' && !r.is_default) return false;
        if (origin === 'custom' && r.is_default) return false;
        return true;
    });

    const { rows, sort } = useSort(
        shown,
        {
            name: (r) => r.name,
            scope: (r) => `${r.scope_type}:${scopeName(t, scopes, r.scope_type, r.scope_id)}`,
            severity: (r) => severityRank[r.definition.severity] ?? 0,
            action: (r) => r.definition.then,
            servers,
            updated: (r) => r.updated_at,
        },
        { key: 'updated', dir: 'desc' },
    );

    const toggle = (rule: RuleRow, enabled: boolean) =>
        router.put(
            `/rules/${rule.id}`,
            {
                scope_type: rule.scope_type,
                scope_id: rule.scope_id,
                definition: { ...rule.definition, enabled },
                return_to: '/rules',
            },
            { preserveScroll: true, preserveState: true },
        );

    const count = (f: ScopeFilter) => list.filter((r) => f === 'all' || r.scope_type === f).length;
    const filtered = Boolean(q || scope !== 'all' || state !== 'all' || severity || action || origin);
    const enabledCount = list.filter((r) => r.enabled).length;

    return (
        <>
            <PageHeader
                title={t('rules.title')}
                description={t('rules.intro')}
                icon={<IconRules size={20} />}
                actions={
                    <Link href="/rules/create" className="btn btn-primary">
                        <IconPlus size={16} />
                        {t('rules.new')}
                    </Link>
                }
            >
                <p className="mt-2 text-xs text-slate-500">
                    {t('rules.summary', { n: list.length, on: enabledCount })}
                </p>
            </PageHeader>

            <Card padded={false}>
                <Toolbar>
                    <SearchInput
                        value={query}
                        onChange={setQuery}
                        placeholder={t('rules.search')}
                        className="w-full sm:w-64"
                    />
                    <FilterChips<ScopeFilter>
                        label={t('rf.scope')}
                        value={scope}
                        onChange={setScope}
                        options={(['all', 'global', 'group', 'server', 'service'] as const)
                            .filter((s) => s === 'all' || count(s) > 0)
                            .map((s) => ({
                                value: s,
                                label: s === 'all' ? t('sv.filter.all') : t.dynamic(`scope.${s}`, s),
                                count: count(s),
                                dot: s === 'all' ? undefined : scopeTones[s],
                            }))}
                    />
                </Toolbar>
                <Toolbar className="bg-slate-50/50 py-2">
                    <FilterChips<StateFilter>
                        label={t('common.status')}
                        value={state}
                        onChange={setState}
                        options={[
                            { value: 'all', label: t('rules.anyState') },
                            { value: 'on', label: t('common.enabled'), dot: 'green' },
                            { value: 'off', label: t('common.disabled'), dot: 'gray' },
                        ]}
                    />
                    <FilterSelect value={severity} onChange={setSeverity} label={t('rf.severity')}>
                        <option value="">{t('rules.anySeverity')}</option>
                        {['critical', 'warning', 'info'].map((s) => (
                            <option key={s} value={s}>
                                {t.dynamic(`severity.${s}`, s)}
                            </option>
                        ))}
                    </FilterSelect>
                    <FilterSelect value={action} onChange={setAction} label={t('rules.action')}>
                        <option value="">{t('rules.anyAction')}</option>
                        <option value="repair">{t('rules.repairs')}</option>
                        <option value="notify">{t('rules.notifyOnly')}</option>
                    </FilterSelect>
                    <FilterSelect value={origin} onChange={setOrigin} label={t('rules.origin')}>
                        <option value="">{t('rules.anyOrigin')}</option>
                        <option value="default">{t('rules.builtIn')}</option>
                        <option value="custom">{t('rules.custom')}</option>
                    </FilterSelect>
                    {filtered && (
                        <button
                            type="button"
                            className="btn btn-ghost btn-sm"
                            onClick={() => {
                                setQuery('');
                                setScope('all');
                                setState('all');
                                setSeverity('');
                                setAction('');
                                setOrigin('');
                            }}
                        >
                            {t('common.clear')}
                        </button>
                    )}
                    <span className="ms-auto text-xs text-slate-500 tabular-nums">
                        {t('rules.showing', { n: rows.length, total: list.length })}
                    </span>
                </Toolbar>

                {list.length === 0 ? (
                    <EmptyState title={t('rules.empty')} icon={<IconRules size={22} />}>
                        <Link href="/rules/create" className="btn btn-primary mt-2">
                            <IconPlus size={16} />
                            {t('rules.new')}
                        </Link>
                    </EmptyState>
                ) : rows.length === 0 ? (
                    <EmptyState title={t('rules.noMatch')} icon={<IconRules size={22} />} />
                ) : (
                    <div className="overflow-x-auto">
                        <table className="table">
                            <thead>
                                <tr>
                                    <th className="w-12">
                                        <span className="sr-only">{t('common.enabled')}</span>
                                    </th>
                                    <SortTh sort={sort} k="name">
                                        {t('rules.rule')}
                                    </SortTh>
                                    <SortTh sort={sort} k="scope">
                                        {t('rf.scope')}
                                    </SortTh>
                                    <SortTh sort={sort} k="severity">
                                        {t('rf.severity')}
                                    </SortTh>
                                    <SortTh sort={sort} k="action">
                                        {t('rules.action')}
                                    </SortTh>
                                    <SortTh sort={sort} k="servers" align="center">
                                        {t('nav.servers')}
                                    </SortTh>
                                    <SortTh sort={sort} k="updated">
                                        {t('rules.updated')}
                                    </SortTh>
                                    <th className="text-end!">
                                        <span className="sr-only">{t('common.actions')}</span>
                                    </th>
                                </tr>
                            </thead>
                            <tbody>
                                {rows.map((rule) => {
                                    const def = rule.definition;
                                    const href = scopeHref(rule.scope_type, rule.scope_id);
                                    const label = scopeName(t, scopes, rule.scope_type, rule.scope_id);
                                    const n = servers(rule);
                                    return (
                                        <tr key={rule.id} className={cx(!rule.enabled && 'bg-slate-50/50')}>
                                            <td>
                                                <Toggle
                                                    checked={rule.enabled}
                                                    label={rule.enabled ? t('rules.disable') : t('rules.enable')}
                                                    onChange={(v) => toggle(rule, v)}
                                                />
                                            </td>
                                            <td className={cx('max-w-sm', !rule.enabled && 'opacity-55')}>
                                                <div className="flex flex-wrap items-center gap-2">
                                                    <Link
                                                        href={`/rules/${rule.id}/edit`}
                                                        className="font-medium text-slate-900 hover:text-brand-700"
                                                    >
                                                        {rule.name}
                                                    </Link>
                                                    {rule.is_default && <Badge>{t('rules.builtIn')}</Badge>}
                                                </div>
                                                <p className="mt-0.5 max-w-sm truncate text-xs text-slate-500">
                                                    {describeTarget(t, def)} · {describeCondition(t, def)}
                                                </p>
                                            </td>
                                            <td className={cx(!rule.enabled && 'opacity-55')}>
                                                <div className="flex items-center gap-2">
                                                    <Badge tone={scopeTones[rule.scope_type] ?? 'gray'}>
                                                        {t.dynamic(`scope.${rule.scope_type}`, rule.scope_type)}
                                                    </Badge>
                                                    {rule.scope_type !== 'global' &&
                                                        (href ? (
                                                            <Link
                                                                href={href}
                                                                className="truncate text-xs text-slate-600 hover:text-brand-700"
                                                            >
                                                                {label}
                                                            </Link>
                                                        ) : (
                                                            <span className="truncate text-xs text-slate-600">
                                                                {label}
                                                            </span>
                                                        ))}
                                                </div>
                                            </td>
                                            <td className={cx(!rule.enabled && 'opacity-55')}>
                                                <SeverityBadge severity={def.severity} />
                                            </td>
                                            <td className={cx(!rule.enabled && 'opacity-55')}>
                                                <ActionCell rule={rule} />
                                            </td>
                                            <td className="text-center text-xs text-slate-600 tabular-nums">
                                                {n > 0 ? n : <span className="text-slate-300">0</span>}
                                            </td>
                                            <td
                                                className="text-xs whitespace-nowrap text-slate-500"
                                                title={formatDateTime(rule.updated_at)}
                                            >
                                                {formatRelative(rule.updated_at)}
                                            </td>
                                            <td>
                                                <div className="flex justify-end gap-1">
                                                    <Link
                                                        href={`/rules/${rule.id}/edit`}
                                                        className="btn btn-ghost btn-sm"
                                                        aria-label={`${t('common.edit')}: ${rule.name}`}
                                                        title={t('common.edit')}
                                                    >
                                                        <IconPencil size={14} />
                                                    </Link>
                                                    <ConfirmButton
                                                        className="btn btn-ghost btn-sm text-red-700"
                                                        message={t('rules.deleteConfirm', { name: rule.name })}
                                                        confirmLabel={t('common.delete')}
                                                        onConfirm={() =>
                                                            router.delete(`/rules/${rule.id}`, { preserveScroll: true })
                                                        }
                                                        ariaLabel={`${t('common.delete')}: ${rule.name}`}
                                                    >
                                                        <IconTrash size={14} />
                                                    </ConfirmButton>
                                                </div>
                                            </td>
                                        </tr>
                                    );
                                })}
                            </tbody>
                        </table>
                    </div>
                )}
            </Card>
        </>
    );
}
