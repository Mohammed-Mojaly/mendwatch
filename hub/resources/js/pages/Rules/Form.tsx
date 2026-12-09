import { Link, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';
import { IconPlus, IconX } from '@/components/icons';
import { Alert, Card, Checkbox, Field, PageHeader } from '@/components/ui';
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

export default function RuleForm({ rule, scopes, schema }: Props) {
    const t = useT();
    const def = rule?.definition;
    const firstMetric = schema.metrics[0] ?? 'service.status';

    const form = useForm({
        scope_type: rule?.scope_type ?? 'global',
        scope_id: rule?.scope_id ?? '',
        name: def?.name ?? '',
        enabled: def?.enabled ?? true,
        target_type: def?.target.type ?? 'kind',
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

    return (
        <>
            <PageHeader
                title={rule ? t('rf.titleEdit') : t('rf.titleNew')}
                back={{ href: '/rules', label: t('nav.rules') }}
            />

            <form onSubmit={submit} className="max-w-4xl space-y-6">
                {errors.definition && <Alert tone="red">{errors.definition}</Alert>}

                <Card title={t('rf.general')}>
                    <div className="grid grid-cols-1 gap-5 md:grid-cols-2">
                        <Field label={t('rf.name')} htmlFor="name" error={errors.name}>
                            <input
                                id="name"
                                className="input"
                                value={d.name}
                                onChange={(e) => form.setData('name', e.target.value)}
                                required
                                maxLength={200}
                            />
                        </Field>
                        <div className="md:pt-7">
                            <Checkbox
                                label={t('rf.enabled')}
                                checked={d.enabled}
                                onChange={(v) => form.setData('enabled', v)}
                            />
                        </div>
                    </div>
                </Card>

                <Card title={t('rf.scope')}>
                    <div className="grid grid-cols-1 gap-5 md:grid-cols-2">
                        <Field label={t('rf.scopeType')} htmlFor="scope_type" error={errors.scope_type}>
                            <select
                                id="scope_type"
                                className="input"
                                value={d.scope_type}
                                onChange={(e) => setScopeType(e.target.value)}
                            >
                                {schema.scopes.map((s) => (
                                    <option key={s} value={s}>
                                        {t.dynamic(`scope.${s}`, s)}
                                    </option>
                                ))}
                            </select>
                        </Field>
                        {d.scope_type !== 'global' && (
                            <Field
                                label={t.dynamic(`scope.${d.scope_type}`, d.scope_type)}
                                htmlFor="scope_id"
                                error={errors.scope_id}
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
                    </div>
                </Card>

                <Card title={t('rf.condition')}>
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
                                            {[...new Set([...kinds, ...(d.target_value ? [d.target_value] : [])])].map(
                                                (k) => (
                                                    <option key={k} value={k}>
                                                        {k}
                                                    </option>
                                                ),
                                            )}
                                        </select>
                                    </Field>
                                ) : (
                                    <div />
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
                        <Field label={t('rf.for')} htmlFor="for" hint={t('rf.forHint')} error={durationError(d.for)}>
                            <input
                                id="for"
                                className="input font-mono"
                                placeholder="1m"
                                value={d.for}
                                onChange={(e) => form.setData('for', e.target.value)}
                            />
                        </Field>
                    </div>
                </Card>

                <Card title={t('rf.whatHappens')} description={t('rf.whatHappensHint')}>
                    <div className="space-y-6">
                        <section>
                            <h3 className="mb-1 text-sm font-semibold text-slate-900">{t('rf.notifications')}</h3>
                            <p className="mb-4 text-sm text-slate-500">
                                {t('rf.notificationsHint')}{' '}
                                <Link href="/channels" className="link">
                                    {t('nav.channels')}
                                </Link>
                            </p>
                            <div className="grid grid-cols-1 gap-5 md:grid-cols-2">
                                <Field label={t('rf.notify')} htmlFor="notify">
                                    <select
                                        id="notify"
                                        className="input"
                                        value={repairs ? d.notify : 'always'}
                                        onChange={(e) => form.setData('notify', e.target.value)}
                                    >
                                        {schema.notify.map((n) => (
                                            <option key={n} value={n} disabled={!repairs && n !== 'always'}>
                                                {t.dynamic(`notify.${n}`, n)}
                                            </option>
                                        ))}
                                    </select>
                                </Field>
                                <Field label={t('rf.severity')} htmlFor="severity">
                                    <select
                                        id="severity"
                                        className="input"
                                        value={d.severity}
                                        onChange={(e) => form.setData('severity', e.target.value)}
                                    >
                                        {schema.severities.map((s) => (
                                            <option key={s} value={s}>
                                                {t.dynamic(`severity.${s}`, s)}
                                            </option>
                                        ))}
                                    </select>
                                </Field>
                                {repairs && (
                                    <Field label={t('rf.onFailSeverity')} htmlFor="on_fail_severity">
                                        <select
                                            id="on_fail_severity"
                                            className="input"
                                            value={d.on_fail_severity}
                                            onChange={(e) => form.setData('on_fail_severity', e.target.value)}
                                        >
                                            <option value="">{t('rf.sameAsSeverity')}</option>
                                            {schema.severities.map((s) => (
                                                <option key={s} value={s}>
                                                    {t.dynamic(`severity.${s}`, s)}
                                                </option>
                                            ))}
                                        </select>
                                    </Field>
                                )}
                            </div>
                        </section>

                        <section className="border-t border-slate-200 pt-6">
                            <h3 className="mb-1 text-sm font-semibold text-slate-900">{t('rf.repair')}</h3>
                            <p className="mb-4 text-sm text-slate-500">
                                {notifyOnly ? t('rf.notifyOnly') : t('rf.repairHint')}
                            </p>
                            <div className="grid grid-cols-1 gap-5 md:grid-cols-2">
                                <Field label={t('rf.then')} htmlFor="then">
                                    <select
                                        id="then"
                                        className="input"
                                        value={notifyOnly ? 'notify' : d.action}
                                        disabled={notifyOnly}
                                        onChange={(e) => form.setData('action', e.target.value)}
                                    >
                                        {['notify', 'restart', 'reload'].map((a) => (
                                            <option key={a} value={a}>
                                                {t.dynamic(`repair.${a}`, a)}
                                            </option>
                                        ))}
                                    </select>
                                </Field>
                                {repairs && serverTarget ? (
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
                                ) : (
                                    <div className="hidden md:block" />
                                )}
                                {repairs && serverTarget && d.action_kind && (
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

                                {repairs && (
                                    <>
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
                                                className="input tabular-nums"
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
                                                                    d.backoff.map((b, j) =>
                                                                        j === i ? e.target.value : b,
                                                                    ),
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
                                    </>
                                )}
                            </div>
                        </section>

                        <section className="border-t border-slate-200 pt-6">
                            <h3 className="mb-4 text-sm font-semibold text-slate-900">{t('rf.limits')}</h3>
                            <div className="grid grid-cols-1 gap-5 md:grid-cols-2">
                                <Field
                                    label={t('rf.cooldown')}
                                    htmlFor="cooldown"
                                    hint={t('rf.cooldownHint')}
                                    error={durationError(d.cooldown)}
                                    optional
                                >
                                    <input
                                        id="cooldown"
                                        className="input font-mono"
                                        placeholder="10m"
                                        value={d.cooldown}
                                        onChange={(e) => form.setData('cooldown', e.target.value)}
                                    />
                                </Field>
                                <div className="md:pt-7">
                                    <Checkbox
                                        label={t('rf.skipMaintenance')}
                                        checked={d.skip_during_maintenance}
                                        onChange={(v) => form.setData('skip_during_maintenance', v)}
                                    />
                                </div>
                            </div>
                        </section>
                    </div>
                </Card>

                <div className="rounded-md border border-dashed border-slate-300 bg-white px-4 py-3 text-sm text-slate-600">
                    {describeTarget(t, preview)} · {describeCondition(t, preview)}{' '}
                    <span className="text-slate-400">{t('rules.then')}</span>{' '}
                    <span className="font-medium">{describeAction(t, preview)}</span>
                </div>

                <div className="flex items-center gap-3">
                    <button type="submit" className="btn btn-primary" disabled={form.processing}>
                        {form.processing ? t('common.saving') : rule ? t('rf.submitSave') : t('rf.submitCreate')}
                    </button>
                    <Link href="/rules" className="btn btn-secondary">
                        {t('common.cancel')}
                    </Link>
                    {errors.definition && <span className="text-sm text-red-600">{errors.definition}</span>}
                </div>
            </form>
        </>
    );
}
