import type { Translate } from '@/i18n';
import type { RuleDefinition } from '@/types';
import { formatBytes, prettyDuration } from './format';

export function metricLabel(t: Translate, metric: string): string {
    return t.dynamic(`metric.${metric}`, metric);
}

export function valueLabel(t: Translate, metric: string, value: number | string): string {
    if (metric === 'service.memory_bytes' && typeof value === 'number') {
        return formatBytes(value);
    }
    if (typeof value === 'string') {
        return t.dynamic(`value.${value}`, value);
    }
    const unit = metric.endsWith('_percent') ? '%' : '';
    return `${value}${unit}`;
}

export function describeCondition(t: Translate, def: RuleDefinition): string {
    const { metric, op, value, mount } = def.when;
    const where = mount ? ` (${mount})` : '';
    const forPart =
        def.for && prettyDuration(def.for) !== '0s' ? ` ${t('rules.for', { d: prettyDuration(def.for) })}` : '';
    return `${metricLabel(t, metric)}${where} ${op} ${valueLabel(t, metric, value)}${forPart}`;
}

export function describeAction(t: Translate, def: RuleDefinition): string {
    const repairs = def.then === 'restart' || def.then === 'reload';
    const notify = repairs ? def.notify || 'always' : 'always';
    const parts: string[] = [];
    if (notify !== 'never') {
        parts.push(t.dynamic(`notify.short.${notify}`, notify));
    }
    if (repairs) {
        const kind = def.action_kind ? ` ${def.action_kind}` : '';
        parts.push(`${t.dynamic(`action.${def.then}`, def.then)}${kind} ×${def.max_attempts ?? 1}`);
    }
    return parts.join(' + ');
}

export function describeTarget(t: Translate, def: RuleDefinition): string {
    const type = def.target?.type ?? '';
    const label = t.dynamic(`rf.target.${type}`, type);
    return def.target?.value ? `${label}: ${def.target.value}` : label;
}
