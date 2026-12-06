import { Link, router } from '@inertiajs/react';
import { IconPencil, IconPlus, IconRules, IconTrash } from '@/components/icons';
import { Badge, Card, ConfirmButton, cx, EmptyState, PageHeader, SeverityBadge, Toggle } from '@/components/ui';
import { type Translate, useT } from '@/i18n';
import { describeAction, describeCondition, describeTarget } from '@/lib/rules';
import type { RuleRow, ScopeOption } from '@/types';

interface Props {
    rules: RuleRow[] | null;
    affected: Record<string, number[] | null> | null;
    scopes: Record<string, ScopeOption[] | null>;
}

function scopeName(t: Translate, scopes: Props['scopes'], type: string, id: string): string {
    if (type === 'global') {
        return '';
    }
    const option = (scopes[type] ?? []).find((o) => o.id === id);
    return option ? option.label : t('rules.unknownScope', { id });
}

export default function RulesIndex({ rules, affected, scopes }: Props) {
    const t = useT();
    const list = rules ?? [];

    const groups: { key: string; label: string; type: string; rules: RuleRow[] }[] = [];
    for (const rule of list) {
        const key = `${rule.scope_type}:${rule.scope_id}`;
        let group = groups.find((g) => g.key === key);
        if (!group) {
            group = {
                key,
                label: scopeName(t, scopes, rule.scope_type, rule.scope_id),
                type: rule.scope_type,
                rules: [],
            };
            groups.push(group);
        }
        group.rules.push(rule);
    }

    const toggle = (rule: RuleRow, enabled: boolean) =>
        router.put(
            `/rules/${rule.id}`,
            { scope_type: rule.scope_type, scope_id: rule.scope_id, definition: { ...rule.definition, enabled } },
            { preserveScroll: true, preserveState: true },
        );

    return (
        <>
            <PageHeader
                title={t('rules.title')}
                description={t('rules.intro')}
                actions={
                    <Link href="/rules/create" className="btn btn-primary">
                        <IconPlus size={16} />
                        {t('rules.new')}
                    </Link>
                }
            />

            {groups.length === 0 ? (
                <Card>
                    <EmptyState title={t('rules.empty')} icon={<IconRules size={36} />} />
                </Card>
            ) : (
                <div className="space-y-6">
                    {groups.map((group) => (
                        <Card
                            key={group.key}
                            title={
                                <span className="flex items-center gap-2">
                                    <Badge
                                        tone={
                                            group.type === 'global'
                                                ? 'brand'
                                                : group.type === 'group'
                                                  ? 'blue'
                                                  : group.type === 'server'
                                                    ? 'violet'
                                                    : 'gray'
                                        }
                                    >
                                        {t.dynamic(`scope.${group.type}`, group.type)}
                                    </Badge>
                                    {group.label && <span>{group.label}</span>}
                                </span>
                            }
                            padded={false}
                        >
                            <ul className="divide-y divide-slate-100">
                                {group.rules.map((rule) => {
                                    const def = rule.definition;
                                    const servers = affected?.[rule.uid]?.length ?? 0;
                                    return (
                                        <li
                                            key={rule.id}
                                            className={cx(
                                                'flex flex-wrap items-center gap-4 px-5 py-3.5',
                                                !rule.enabled && 'bg-slate-50/60',
                                            )}
                                        >
                                            <Toggle
                                                checked={rule.enabled}
                                                label={rule.enabled ? t('rules.disable') : t('rules.enable')}
                                                onChange={(v) => toggle(rule, v)}
                                            />
                                            <div className={cx('min-w-0 flex-1', !rule.enabled && 'opacity-60')}>
                                                <div className="flex flex-wrap items-center gap-2">
                                                    <Link
                                                        href={`/rules/${rule.id}/edit`}
                                                        className="text-sm font-medium text-slate-900 hover:text-brand-700"
                                                    >
                                                        {rule.name}
                                                    </Link>
                                                    <SeverityBadge severity={def.severity} />
                                                    {rule.is_default && <Badge>{t('common.default')}</Badge>}
                                                </div>
                                                <p className="mt-0.5 text-xs text-slate-500">
                                                    {describeTarget(t, def)} · {describeCondition(t, def)}{' '}
                                                    <span className="text-slate-400">{t('rules.then')}</span>{' '}
                                                    <span className="font-medium text-slate-600">
                                                        {describeAction(t, def)}
                                                    </span>
                                                </p>
                                            </div>
                                            <span className="text-xs whitespace-nowrap text-slate-500">
                                                {servers > 0
                                                    ? t('rules.affects', { n: servers })
                                                    : t('rules.affectsNone')}
                                            </span>
                                            <div className="flex gap-1.5">
                                                <Link
                                                    href={`/rules/${rule.id}/edit`}
                                                    className="btn btn-secondary btn-sm"
                                                    aria-label={t('common.edit')}
                                                    title={t('common.edit')}
                                                >
                                                    <IconPencil size={14} />
                                                </Link>
                                                <ConfirmButton
                                                    className="btn btn-secondary btn-sm text-red-700"
                                                    message={t('rules.deleteConfirm', { name: rule.name })}
                                                    confirmLabel={t('common.delete')}
                                                    onConfirm={() =>
                                                        router.delete(`/rules/${rule.id}`, { preserveScroll: true })
                                                    }
                                                    ariaLabel={t('common.delete')}
                                                >
                                                    <IconTrash size={14} />
                                                </ConfirmButton>
                                            </div>
                                        </li>
                                    );
                                })}
                            </ul>
                        </Card>
                    ))}
                </div>
            )}
        </>
    );
}
