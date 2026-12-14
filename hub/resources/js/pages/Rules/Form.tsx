import { Link, useForm } from '@inertiajs/react';
import { type FormEvent, type ReactNode, useId } from 'react';
import { IconBell, IconPlus, IconRules, IconX } from '@/components/icons';
import { Alert, Badge, Checkbox, cx, Field, PageHeader, SeverityBadge, severityTone, Toggle } from '@/components/ui';
import { useT } from '@/i18n';
import { prettyDuration } from '@/lib/format';
import { describeAction, describeCondition, describeTarget, metricLabel } from '@/lib/rules';
import type { RuleDefinition, RuleRow, ScopeOption } from '@/types';

interface Schema {
    metrics: string[];
    ops: Record<string, string[]>;
    actions: string[];
    notify: string[];
    severities: string[];
    targets: string[];
    scopes: string[];
    events: string[];
    limits: { max_attempts: number };
    kinds: string[];
    schema_version: number;
}

interface Props {
    rule: RuleRow | null;
    scopes: Record<string, ScopeOption[] | null>;
    schema: Schema;
    prefill?: { scope_type: string; scope_id: string; return_to: string } | null;
}

function Section({
    n,
    title,
    description,
    children,
}: {
    n: number;
    title: string;
    description?: string;
    children: ReactNode;
}) {
    return (
        <section className="card animate-fade-in">
            <header className="flex items-start gap-3 border-b border-slate-100 px-5 py-4">
                <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-brand-50 text-xs font-semibold text-brand-800 ring-1 ring-brand-600/20">
                    {n}
                </span>
                <div>
                    <h2 className="text-sm font-semibold text-slate-900">{title}</h2>
                    {description && <p className="mt-0.5 text-xs text-slate-500">{description}</p>}
                </div>
            </header>
            <div className="p-5">{children}</div>
        </section>
    );
}

const choiceTone: Record<string, string> = {
    red: 'peer-checked:border-red-500 peer-checked:bg-red-50 peer-checked:text-red-800',
    amber: 'peer-checked:border-amber-500 peer-checked:bg-amber-50 peer-checked:text-amber-800',
    blue: 'peer-checked:border-sky-500 peer-checked:bg-sky-50 peer-checked:text-sky-800',
};

/** Radio cards: every option visible, one picked. */
function Choices({
    label,
    value,
    onChange,
    options,
    disabled,
}: {
    label: string;
    value: string;
    onChange: (value: string) => void;
    options: { value: string; label: string; hint?: string; tone?: string }[];
    disabled?: boolean;
}) {
    const name = useId();
    return (
        <div
            role="radiogroup"
            aria-label={label}
            className={cx(
                'grid gap-2',
                options.length > 3 ? 'grid-cols-2 sm:grid-cols-3 lg:grid-cols-5' : 'grid-cols-1 sm:grid-cols-3',
            )}
        >
            {options.map((o) => (
                <label
                    key={o.value}
                    className={cx('relative', disabled ? 'cursor-not-allowed opacity-60' : 'cursor-pointer')}
                >
                    <input
                        type="radio"
                        name={name}
                        value={o.value}
                        checked={value === o.value}
                        disabled={disabled}
                        onChange={() => onChange(o.value)}
                        className="peer sr-only"
                    />
                    <span
                        className={cx(
                            'flex h-full flex-col rounded-lg border border-slate-200 px-3 py-2.5 text-sm transition-colors peer-focus-visible:ring-2 peer-focus-visible:ring-brand-500 hover:border-slate-300',
                            o.tone
                                ? choiceTone[o.tone]
                                : 'peer-checked:border-brand-600 peer-checked:bg-brand-50 peer-checked:text-brand-800',
                        )}
                    >
                        <span className="font-medium">{o.label}</span>
                        {o.hint && <span className="mt-0.5 text-xs font-normal text-slate-500">{o.hint}</span>}
                    </span>
                </label>
            ))}
        </div>
    );
}

/** A duration field with one-click presets. */
function DurationInput({
    id,
    value,
    onChange,
    placeholder,
    presets,
}: {
    id: string;
    value: string;
    onChange: (v: string) => void;
    placeholder: string;
    presets: string[];
}) {
    return (
        <div className="space-y-2">
            <input
                id={id}
                className="input font-mono"
                placeholder={placeholder}
                value={value}
                onChange={(e) => onChange(e.target.value)}
            />
            <div className="flex flex-wrap gap-1.5">
                {presets.map((p) => (
                    <button
                        key={p}
                        type="button"
                        className="chip px-2 py-0.5 font-mono"
                        aria-pressed={value.trim() === p}
                        onClick={() => onChange(p)}
                    >
                        {p}
                    </button>
                ))}
            </div>
        </div>
    );
}

const MB = 1024 * 1024;
const DURATION = /^(\d+(\.\d+)?(ns|us|µs|ms|s|m|h))+$/;

const isServiceMetric = (metric: string) => metric.startsWith('service.');
// Rules for protected services or for every service only notify (pkg/rules).
const notifyOnlyTarget = (target: string) => target === 'protected' || target === 'all';

function initialValue(def: RuleDefinition | undefined): string {
    if (!def) {
        return '';
    }
    const v = def.when.value;
    if (def.when.metric === 'service.memory_bytes' && typeof v === 'number') {
        return String(Math.round((v / MB) * 100) / 100);
    }
    return String(v);
}

function valueKind(metric: string): string {
    if (metric === 'service.status' || metric === 'server.offline' || metric === 'service.memory_bytes') return metric;
    return 'number';
}

function defaultValue(metric: string): string {
    if (metric === 'service.status') return 'down';
    if (metric === 'server.offline') return 'true';
    return '';
}

export default function RuleForm({ rule, scopes, schema, prefill }: Props) {
    const t = useT();
    const def = rule?.definition;
    const firstMetric = schema.metrics[0] ?? 'service.status';

    const preScope = !rule && prefill && schema.scopes.includes(prefill.scope_type) ? prefill : null;
    const form = useForm({
        scope_type: rule?.scope_type ?? preScope?.scope_type ?? 'global',
        scope_id: rule?.scope_id ?? preScope?.scope_id ?? '',
        name: def?.name ?? '',
        enabled: def?.enabled ?? true,
        target_type: def?.target.type ?? (preScope?.scope_type === 'service' ? 'service' : 'kind'),
        target_value: def?.target.value ?? '',
        metric: def?.when.metric ?? firstMetric,
        op: def?.when.op ?? schema.ops[firstMetric]?.[0] ?? '==',
        value: def ? initialValue(def) : defaultValue(firstMetric),
        mount: def?.when.mount ?? '',
        for: def ? prettyDuration(def.for) : '1m',
        action: def?.then ?? 'notify',
        notify: def?.notify || 'always',
        action_kind: def?.action_kind ?? '',
        max_attempts: def?.max_attempts ?? 3,
        backoff: (def?.backoff ?? []).map(prettyDuration),
        cooldown: def?.cooldown ? prettyDuration(def.cooldown) : '',
        severity: def?.severity ?? 'warning',
        on_fail_severity: def?.on_fail_severity ?? '',
        skip_during_maintenance: def?.skip_during_maintenance ?? true,
    });
    const d = form.data;
    type Data = typeof d;

    const serviceScope = d.scope_type === 'service';
    const targetType = serviceScope ? 'service' : d.target_type;
    const serverTarget = targetType === 'server';
    const metrics = schema.metrics.filter((m) => (serverTarget ? !isServiceMetric(m) : isServiceMetric(m)));
    const ops = schema.ops[d.metric] ?? [];
    const notifyOnly = d.metric === 'server.offline' || notifyOnlyTarget(targetType);
    const repairs = !notifyOnly && (d.action === 'restart' || d.action === 'reload');
    const kinds = (scopes.kind ?? []).map((k) => k.id);
    const scopeOptions = scopes[d.scope_type] ?? [];
    const scopedServer =
        d.scope_type === 'server' ? (scopes.server ?? []).find((o) => o.id === d.scope_id)?.label : undefined;
    const matching =
        scopedServer === undefined
            ? null
            : (scopes.service ?? [])
                  .filter((o) => o.extra === d.action_kind && o.label.startsWith(`${scopedServer} / `))
                  .map((o) => o.label.slice(scopedServer.length + 3));

    const buildValue = (data: Data): number | string => {
        if (data.metric === 'service.status') return data.value || 'down';
        if (data.metric === 'server.offline') return 'true';
        const n = Number(data.value);
        if (data.value.trim() === '' || Number.isNaN(n)) return data.value;
        return data.metric === 'service.memory_bytes' ? Math.round(n * MB) : n;
    };

    const buildDefinition = (data: Data): RuleDefinition => {
        const tt = data.scope_type === 'service' ? 'service' : data.target_type;
        const repair =
            !(data.metric === 'server.offline' || notifyOnlyTarget(tt)) &&
            (data.action === 'restart' || data.action === 'reload');
        return {
            schema: schema.schema_version,
            id: rule?.uid ?? '',
            name: data.name.trim(),
            enabled: data.enabled,
            target: {
                type: tt,
                value:
                    tt === 'kind' ? data.target_value : tt === 'service' ? (rule?.definition.target.value ?? '') : '',
            },
            when: {
                metric: data.metric,
                op: data.op,
                value: buildValue(data),
                ...(data.metric === 'server.disk_percent' && data.mount.trim() ? { mount: data.mount.trim() } : {}),
            },
            for: data.for.trim() || '0s',
            // The rule JSON names its action field `then`.
            // oxlint-disable-next-line unicorn/no-thenable
            then: repair ? data.action : 'notify',
            notify: repair && data.notify !== 'always' ? data.notify : '',
            action_kind: repair && tt === 'server' ? data.action_kind : '',
            max_attempts: repair ? Number(data.max_attempts) : 0,
            backoff: repair ? data.backoff.map((b) => b.trim()).filter(Boolean) : [],
            cooldown: data.cooldown.trim(),
            severity: data.severity,
            on_fail_severity: repair ? data.on_fail_severity : '',
            skip_during_maintenance: data.skip_during_maintenance,
        };
    };

    form.transform((data) => ({
        scope_type: data.scope_type,
        scope_id: data.scope_type === 'global' ? '' : data.scope_id,
        definition: buildDefinition(data) as unknown as Record<string, unknown>,
        return_to: prefill?.return_to ?? '',
    }));

    const submit = (e: FormEvent) => {
        e.preventDefault();
        if (rule) {
            form.put(`/rules/${rule.id}`);
        } else {
            form.post('/rules');
        }
    };

    const setMetric = (metric: string) => {
        const nextOps = schema.ops[metric] ?? [];
        form.setData((cur) => ({
            ...cur,
            metric,
            op: nextOps.includes(cur.op) ? cur.op : (nextOps[0] ?? ''),
            value: valueKind(metric) === valueKind(cur.metric) ? cur.value : defaultValue(metric),
            action: metric === 'server.offline' ? 'notify' : cur.action,
        }));
    };

    const retarget = (cur: Data, type: string): Data => {
        const wantServer = type === 'server';
        const fits = (m: string) => (wantServer ? !isServiceMetric(m) : isServiceMetric(m));
        const metric = fits(cur.metric) ? cur.metric : (schema.metrics.find(fits) ?? cur.metric);
        const nextOps = schema.ops[metric] ?? [];
        return {
            ...cur,
            target_type: type,
            metric,
            op: nextOps.includes(cur.op) ? cur.op : (nextOps[0] ?? ''),
            value: metric === cur.metric ? cur.value : defaultValue(metric),
            action: notifyOnlyTarget(type) ? 'notify' : cur.action,
        };
    };

    const setTarget = (type: string) => form.setData((cur) => retarget(cur, type));

    const setScopeType = (type: string) =>
        form.setData((cur) => {
            const next = { ...cur, scope_type: type, scope_id: '' };
            if (type === 'service') {
                return retarget(next, 'service');
            }
            return cur.target_type === 'service' ? retarget(next, 'kind') : next;
        });

    const durationError = (v: string) =>
        v.trim() !== '' && !DURATION.test(v.trim()) ? t('rf.durationHint') : undefined;
    const errors = form.errors as Record<string, string | undefined>;
    const preview = buildDefinition(d);

    const cancelHref = prefill?.return_to?.startsWith('/') ? prefill.return_to : '/rules';
    const scopeLabel =
        d.scope_type === 'global'
            ? t('ch.allServers')
            : (scopeOptions.find((o) => o.id === d.scope_id)?.label ?? t('rf.choose'));

    return (
        <>
            <PageHeader
                title={rule ? t('rf.titleEdit') : t('rf.titleNew')}
                description={rule ? rule.name : t('rf.introNew')}
                icon={<IconRules size={20} />}
                back={{ href: cancelHref, label: cancelHref === '/rules' ? t('nav.rules') : t('common.back') }}
            />

            <form onSubmit={submit} className="grid grid-cols-1 gap-6 xl:grid-cols-[minmax(0,1fr)_20rem]">
                <div className="min-w-0 space-y-6">
                    {errors.definition && <Alert tone="red">{errors.definition}</Alert>}

                    <Section n={1} title={t('rf.general')}>
                        <div className="grid grid-cols-1 gap-5 md:grid-cols-[1fr_auto]">
                            <Field label={t('rf.name')} htmlFor="name" error={errors.name}>
                                <input
                                    id="name"
                                    className="input"
                                    value={d.name}
                                    placeholder={t('rf.namePlaceholder')}
                                    onChange={(e) => form.setData('name', e.target.value)}
                                    required
                                    maxLength={200}
                                />
                            </Field>
                            <div className="flex items-center gap-3 md:pt-7">
                                <Toggle
                                    checked={d.enabled}
                                    label={t('rf.enabled')}
                                    onChange={(v) => form.setData('enabled', v)}
                                />
                                <span className="text-sm text-slate-700">{t('rf.enabled')}</span>
                            </div>
                        </div>
                    </Section>

                    <Section n={2} title={t('rf.scope')} description={t('rf.scopeHint')}>
                        <Choices
                            label={t('rf.scopeType')}
                            value={d.scope_type}
                            onChange={setScopeType}
                            options={schema.scopes.map((sc) => ({
                                value: sc,
                                label: t.dynamic(`scope.${sc}`, sc),
                                hint: t.dynamic(`rf.scopeHint.${sc}`, ''),
                            }))}
                        />
                        {d.scope_type !== 'global' && (
                            <Field
                                label={t.dynamic(`scope.${d.scope_type}`, d.scope_type)}
                                htmlFor="scope_id"
                                error={errors.scope_id}
                                className="mt-5 max-w-md"
                            >
                                <select
                                    id="scope_id"
                                    className="input"
                                    value={d.scope_id}
                                    onChange={(e) => form.setData('scope_id', e.target.value)}
                                    required
                                >
                                    <option value="">{t('rf.choose')}</option>
                                    {scopeOptions.map((o) => (
                                        <option key={o.id} value={o.id}>
                                            {o.label}
                                            {o.extra ? ` (${o.extra})` : ''}
                                        </option>
                                    ))}
                                </select>
                            </Field>
                        )}
                    </Section>

                    <Section n={3} title={t('rf.condition')} description={t('rf.conditionHint')}>
                        <div className="grid grid-cols-1 gap-5 md:grid-cols-2">
                            {serviceScope ? (
                                <div className="md:col-span-2">
                                    <span className="label">{t('rf.target')}</span>
                                    <p className="text-sm text-slate-500">{t('rf.targetFixed')}</p>
                                </div>
                            ) : (
                                <>
                                    <Field label={t('rf.target')} htmlFor="target_type">
                                        <select
                                            id="target_type"
                                            className="input"
                                            value={d.target_type}
                                            onChange={(e) => setTarget(e.target.value)}
                                        >
                                            {schema.targets.map((tt) => (
                                                <option key={tt} value={tt}>
                                                    {t.dynamic(`rf.target.${tt}`, tt)}
                                                </option>
                                            ))}
                                        </select>
                                    </Field>
                                    {d.target_type === 'kind' ? (
                                        <Field label={t('rf.kind')} htmlFor="target_value">
                                            <select
                                                id="target_value"
                                                className="input"
                                                value={d.target_value}
                                                onChange={(e) => form.setData('target_value', e.target.value)}
                                                required
                                            >
                                                <option value="">{t('rf.choose')}</option>
                                                {[
                                                    ...new Set([...kinds, ...(d.target_value ? [d.target_value] : [])]),
                                                ].map((k) => (
                                                    <option key={k} value={k}>
                                                        {k}
                                                    </option>
                                                ))}
                                            </select>
                                        </Field>
                                    ) : (
                                        <div className="hidden md:block" />
                                    )}
                                </>
                            )}

                            <Field label={t('rf.metric')} htmlFor="metric">
                                <select
                                    id="metric"
                                    className="input"
                                    value={d.metric}
                                    onChange={(e) => setMetric(e.target.value)}
                                >
                                    {metrics.map((m) => (
                                        <option key={m} value={m}>
                                            {metricLabel(t, m)}
                                        </option>
                                    ))}
                                </select>
                            </Field>
                            <div className="grid grid-cols-[6rem_1fr] gap-3">
                                <Field label={t('rf.op')} htmlFor="op">
                                    <select
                                        id="op"
                                        className="input font-mono"
                                        value={d.op}
                                        onChange={(e) => form.setData('op', e.target.value)}
                                    >
                                        {ops.map((o) => (
                                            <option key={o} value={o}>
                                                {o}
                                            </option>
                                        ))}
                                    </select>
                                </Field>
                                {d.metric === 'service.status' ? (
                                    <Field label={t('rf.value')} htmlFor="value">
                                        <select
                                            id="value"
                                            className="input"
                                            value={d.value}
                                            onChange={(e) => form.setData('value', e.target.value)}
                                        >
                                            <option value="down">{t('value.down')}</option>
                                            <option value="degraded">{t('value.degraded')}</option>
                                        </select>
                                    </Field>
                                ) : d.metric === 'server.offline' ? (
                                    <Field label={t('rf.value')} htmlFor="value">
                                        <input id="value" className="input" value={t('value.true')} disabled />
                                    </Field>
                                ) : (
                                    <Field
                                        label={d.metric === 'service.memory_bytes' ? t('rf.valueMb') : t('rf.value')}
                                        htmlFor="value"
                                    >
                                        <input
                                            id="value"
                                            type="number"
                                            min={0}
                                            step="any"
                                            className="input tabular-nums"
                                            value={d.value}
                                            onChange={(e) => form.setData('value', e.target.value)}
                                            required
                                        />
                                    </Field>
                                )}
                            </div>

                            {d.metric === 'server.disk_percent' && (
                                <Field label={t('rf.mount')} htmlFor="mount" hint={t('rf.mountHint')} optional>
                                    <input
                                        id="mount"
                                        className="input font-mono"
                                        placeholder="/"
                                        value={d.mount}
                                        onChange={(e) => form.setData('mount', e.target.value)}
                                    />
                                </Field>
                            )}
                            <Field
                                label={t('rf.for')}
                                htmlFor="for"
                                hint={t('rf.forHint')}
                                error={durationError(d.for)}
                            >
                                <DurationInput
                                    id="for"
                                    value={d.for}
                                    placeholder="1m"
                                    presets={['0s', '30s', '1m', '5m', '15m']}
                                    onChange={(v) => form.setData('for', v)}
                                />
                            </Field>
                        </div>
                    </Section>

                    <Section n={4} title={t('rf.whatHappens')} description={t('rf.whatHappensHint')}>
                        <div className="space-y-6">
                            <div>
                                <span className="label">{t('rf.severity')}</span>
                                <Choices
                                    label={t('rf.severity')}
                                    value={d.severity}
                                    onChange={(v) => form.setData('severity', v)}
                                    options={schema.severities.map((sv) => ({
                                        value: sv,
                                        label: t.dynamic(`severity.${sv}`, sv),
                                        tone: severityTone(sv),
                                    }))}
                                />
                            </div>

                            <div className="border-t border-slate-100 pt-6">
                                <span className="label">{t('rf.then')}</span>
                                <p className="mb-3 text-sm text-slate-500">
                                    {notifyOnly ? t('rf.notifyOnly') : t('rf.repairHint')}
                                </p>
                                <Choices
                                    label={t('rf.then')}
                                    value={notifyOnly ? 'notify' : d.action}
                                    onChange={(v) => form.setData('action', v)}
                                    disabled={notifyOnly}
                                    options={['notify', 'restart', 'reload'].map((a) => ({
                                        value: a,
                                        label: t.dynamic(`rules.act.${a}`, a),
                                        hint: t.dynamic(`repair.${a}`, ''),
                                    }))}
                                />
                            </div>

                            {repairs && (
                                <div className="grid grid-cols-1 gap-5 border-t border-slate-100 pt-6 md:grid-cols-2">
                                    {serverTarget && (
                                        <Field label={t('rf.actionKind')} htmlFor="action_kind">
                                            <select
                                                id="action_kind"
                                                className="input"
                                                value={d.action_kind}
                                                onChange={(e) => form.setData('action_kind', e.target.value)}
                                                required
                                            >
                                                <option value="">{t('rf.choose')}</option>
                                                {schema.kinds.map((k) => (
                                                    <option key={k} value={k}>
                                                        {k}
                                                    </option>
                                                ))}
                                            </select>
                                        </Field>
                                    )}
                                    {serverTarget && d.action_kind && (
                                        <div className="md:col-span-2">
                                            <Alert tone="amber">
                                                {t('rf.actionKindAll', { kind: d.action_kind })}
                                                {matching !== null && (
                                                    <span className="mt-1 block">
                                                        {matching.length > 0
                                                            ? t('rf.actionKindMatches', { list: matching.join(', ') })
                                                            : t('rf.actionKindNone')}
                                                    </span>
                                                )}
                                            </Alert>
                                        </div>
                                    )}
                                    <Field
                                        label={t('rf.maxAttempts')}
                                        htmlFor="max_attempts"
                                        hint={t('rf.maxAttemptsHint', { n: schema.limits.max_attempts })}
                                    >
                                        <input
                                            id="max_attempts"
                                            type="number"
                                            min={1}
                                            max={schema.limits.max_attempts}
                                            className="input max-w-32 tabular-nums"
                                            value={d.max_attempts}
                                            onChange={(e) => form.setData('max_attempts', Number(e.target.value))}
                                            required
                                        />
                                    </Field>
                                    <div>
                                        <span className="label">{t('rf.backoff')}</span>
                                        <div className="space-y-2">
                                            {d.backoff.map((step, i) => (
                                                <div key={i} className="flex items-center gap-2">
                                                    <span className="w-6 text-xs text-slate-400 tabular-nums">
                                                        {i + 1}.
                                                    </span>
                                                    <input
                                                        className={`input font-mono ${durationError(step) ? 'input-error' : ''}`}
                                                        value={step}
                                                        placeholder="30s"
                                                        aria-label={`${t('rf.backoff')} ${i + 1}`}
                                                        onChange={(e) =>
                                                            form.setData(
                                                                'backoff',
                                                                d.backoff.map((b, j) => (j === i ? e.target.value : b)),
                                                            )
                                                        }
                                                    />
                                                    <button
                                                        type="button"
                                                        className="btn btn-ghost btn-sm"
                                                        aria-label={t('common.remove')}
                                                        onClick={() =>
                                                            form.setData(
                                                                'backoff',
                                                                d.backoff.filter((_, j) => j !== i),
                                                            )
                                                        }
                                                    >
                                                        <IconX size={14} />
                                                    </button>
                                                </div>
                                            ))}
                                            {d.backoff.length < schema.limits.max_attempts && (
                                                <button
                                                    type="button"
                                                    className="btn btn-secondary btn-sm"
                                                    onClick={() =>
                                                        form.setData('backoff', [
                                                            ...d.backoff,
                                                            d.backoff.length === 0 ? '30s' : '2m',
                                                        ])
                                                    }
                                                >
                                                    <IconPlus size={14} />
                                                    {t('rf.addStep')}
                                                </button>
                                            )}
                                        </div>
                                        <p className="hint">{t('rf.backoffHint')}</p>
                                    </div>
                                    <Field label={t('rf.notify')} htmlFor="notify">
                                        <select
                                            id="notify"
                                            className="input"
                                            value={d.notify}
                                            onChange={(e) => form.setData('notify', e.target.value)}
                                        >
                                            {schema.notify.map((n) => (
                                                <option key={n} value={n}>
                                                    {t.dynamic(`notify.${n}`, n)}
                                                </option>
                                            ))}
                                        </select>
                                    </Field>
                                    <Field label={t('rf.onFailSeverity')} htmlFor="on_fail_severity">
                                        <select
                                            id="on_fail_severity"
                                            className="input"
                                            value={d.on_fail_severity}
                                            onChange={(e) => form.setData('on_fail_severity', e.target.value)}
                                        >
                                            <option value="">{t('rf.sameAsSeverity')}</option>
                                            {schema.severities.map((sv) => (
                                                <option key={sv} value={sv}>
                                                    {t.dynamic(`severity.${sv}`, sv)}
                                                </option>
                                            ))}
                                        </select>
                                    </Field>
                                </div>
                            )}
                            <p className="flex items-center gap-2 rounded-lg bg-slate-50 px-3 py-2.5 text-xs text-slate-500">
                                <IconBell size={14} />
                                <span>
                                    {t('rf.notificationsHint')}{' '}
                                    <Link href="/channels" className="link">
                                        {t('nav.channels')}
                                    </Link>
                                </span>
                            </p>
                        </div>
                    </Section>

                    <Section n={5} title={t('rf.limits')}>
                        <div className="grid grid-cols-1 gap-5 md:grid-cols-2">
                            <Field
                                label={t('rf.cooldown')}
                                htmlFor="cooldown"
                                hint={t('rf.cooldownHint')}
                                error={durationError(d.cooldown)}
                                optional
                            >
                                <DurationInput
                                    id="cooldown"
                                    value={d.cooldown}
                                    placeholder="10m"
                                    presets={['5m', '10m', '30m', '1h']}
                                    onChange={(v) => form.setData('cooldown', v)}
                                />
                            </Field>
                            <div className="md:pt-7">
                                <Checkbox
                                    label={t('rf.skipMaintenance')}
                                    hint={t('rf.skipMaintenanceHint')}
                                    checked={d.skip_during_maintenance}
                                    onChange={(v) => form.setData('skip_during_maintenance', v)}
                                />
                            </div>
                        </div>
                    </Section>
                </div>

                <aside className="xl:sticky xl:top-20 xl:self-start">
                    <div className="card overflow-hidden">
                        <div className="border-b border-slate-100 bg-gradient-to-br from-brand-50 to-white px-5 py-4">
                            <p className="eyebrow text-brand-700">{t('rf.summary')}</p>
                            <p className="mt-1.5 text-sm leading-relaxed text-slate-800">
                                {t('rf.sentence', {
                                    target: describeTarget(t, preview),
                                    condition: describeCondition(t, preview),
                                })}{' '}
                                <span className="font-semibold">{describeAction(t, preview)}</span>
                            </p>
                        </div>
                        <dl className="space-y-3 px-5 py-4 text-sm">
                            <div className="flex items-center justify-between gap-3">
                                <dt className="text-slate-500">{t('rf.scope')}</dt>
                                <dd className="truncate text-end font-medium text-slate-800">{scopeLabel}</dd>
                            </div>
                            <div className="flex items-center justify-between gap-3">
                                <dt className="text-slate-500">{t('rf.severity')}</dt>
                                <dd>
                                    <SeverityBadge severity={d.severity} />
                                </dd>
                            </div>
                            <div className="flex items-center justify-between gap-3">
                                <dt className="text-slate-500">{t('common.status')}</dt>
                                <dd>
                                    <Badge tone={d.enabled ? 'green' : 'gray'} dot>
                                        {d.enabled ? t('common.enabled') : t('common.disabled')}
                                    </Badge>
                                </dd>
                            </div>
                        </dl>
                        <div className="flex gap-2 border-t border-slate-100 px-5 py-4">
                            <button type="submit" className="btn btn-primary flex-1" disabled={form.processing}>
                                {form.processing
                                    ? t('common.saving')
                                    : rule
                                      ? t('rf.submitSave')
                                      : t('rf.submitCreate')}
                            </button>
                            <Link href={cancelHref} className="btn btn-secondary">
                                {t('common.cancel')}
                            </Link>
                        </div>
                        {errors.definition && (
                            <p className="border-t border-red-100 bg-red-50 px-5 py-3 text-xs text-red-700">
                                {errors.definition}
                            </p>
                        )}
                    </div>
                </aside>
            </form>
        </>
    );
}
