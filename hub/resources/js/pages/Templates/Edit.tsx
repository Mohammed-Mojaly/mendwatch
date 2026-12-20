import { router, useForm, usePage } from '@inertiajs/react';
import { type FormEvent, Fragment, type ReactNode, useEffect, useMemo, useRef, useState } from 'react';
import { Tabs, useTab } from '@/components/data';
import { IconLogo, IconTemplate } from '@/components/icons';
import { Alert, Card, ConfirmButton, Field, PageHeader } from '@/components/ui';
import { useT } from '@/i18n';

interface Templates {
    titles: Record<string, string>;
    subject: string;
    text: string;
    html: string;
    telegram: string;
}

interface Rendered {
    subject: string;
    text: string;
    html: string;
    telegram?: string;
}

interface Props {
    templates: Templates;
    defaults: Templates;
    events: string[];
    variables: { Name: string; Description: string }[];
}

type TextField = 'subject' | 'text' | 'html' | 'telegram';
type Channel = 'email' | 'telegram' | 'text';
const CHANNELS: Channel[] = ['email', 'telegram', 'text'];

type Editable = HTMLInputElement | HTMLTextAreaElement;

function xsrfToken(): string {
    const match = document.cookie.match(/(?:^|; )XSRF-TOKEN=([^;]*)/);
    return match ? decodeURIComponent(match[1]) : '';
}

/**
 * Renders Telegram's HTML subset as React elements. The markup is parsed into
 * an inert document and only the tags Telegram understands become elements;
 * every other tag is dropped (its text is kept) and reported back, because
 * Telegram rejects such a message and the hub then sends the plain text.
 */
function renderTelegram(html: string): { nodes: ReactNode; unsupported: string[] } {
    const doc = new DOMParser().parseFromString(html, 'text/html');
    const unsupported = new Set<string>();

    const walk = (node: Node, key: string): ReactNode => {
        if (node.nodeType === Node.TEXT_NODE) return node.textContent;
        if (node.nodeType !== Node.ELEMENT_NODE) return null;
        const el = node as Element;
        const tag = el.tagName.toLowerCase();
        const kids = Array.from(el.childNodes).map((c, i) => walk(c, `${key}.${i}`));
        switch (tag) {
            case 'b':
            case 'strong':
                return <strong key={key}>{kids}</strong>;
            case 'i':
            case 'em':
                return <em key={key}>{kids}</em>;
            case 'u':
            case 'ins':
                return <u key={key}>{kids}</u>;
            case 's':
            case 'strike':
            case 'del':
                return <s key={key}>{kids}</s>;
            case 'code':
                return (
                    <code key={key} className="rounded bg-slate-100 px-1 font-mono text-[0.85em] text-sky-800">
                        {kids}
                    </code>
                );
            case 'pre':
                return (
                    <pre
                        key={key}
                        className="my-1 overflow-x-auto rounded-md bg-slate-100 p-2 font-mono text-xs whitespace-pre-wrap"
                    >
                        {kids}
                    </pre>
                );
            case 'blockquote':
                return (
                    <blockquote key={key} className="my-1 border-s-2 border-sky-500 ps-2">
                        {kids}
                    </blockquote>
                );
            case 'a': {
                const href = el.getAttribute('href') ?? '';
                return (
                    <a
                        key={key}
                        href={/^(https?:|tg:|mailto:)/i.test(href) ? href : undefined}
                        target="_blank"
                        rel="noreferrer noopener"
                        className="text-sky-600 underline-offset-2 hover:underline"
                    >
                        {kids}
                    </a>
                );
            }
            default:
                unsupported.add(tag);
                return <Fragment key={key}>{kids}</Fragment>;
        }
    };

    const nodes = Array.from(doc.body.childNodes).map((c, i) => walk(c, String(i)));
    return { nodes, unsupported: [...unsupported] };
}

function TelegramPreview({ html, botName }: { html: string; botName: string }) {
    const t = useT();
    const { nodes, unsupported } = useMemo(() => renderTelegram(html), [html]);
    return (
        <div className="space-y-3">
            {unsupported.length > 0 && (
                <Alert tone="amber">
                    {t('tpl.telegramUnsupported', { tags: unsupported.map((tag) => `<${tag}>`).join(', ') })}
                </Alert>
            )}
            <div
                className="rounded-xl bg-slate-100 p-4 ring-1 ring-slate-200 ring-inset"
                style={{
                    backgroundImage: 'radial-gradient(var(--color-slate-200) 1px, transparent 1px)',
                    backgroundSize: '14px 14px',
                }}
            >
                <div className="flex items-end gap-2">
                    <span
                        className="flex size-8 shrink-0 items-center justify-center rounded-full text-on-accent shadow-sm"
                        style={{ background: 'linear-gradient(135deg, #14907e, #0d5f59)' }}
                        aria-hidden="true"
                    >
                        <IconLogo size={16} />
                    </span>
                    <div className="relative max-w-[88%] min-w-40 rounded-2xl rounded-bl-md bg-white px-3.5 pt-2 pb-1.5 shadow-sm ring-1 ring-slate-900/5">
                        <p className="text-xs font-semibold text-sky-600">{botName}</p>
                        <div className="mt-0.5 text-sm leading-relaxed break-words whitespace-pre-wrap text-slate-800">
                            {nodes}
                        </div>
                        <p className="mt-1 text-end text-[10px] text-slate-400">{t('tpl.now')}</p>
                    </div>
                </div>
            </div>
        </div>
    );
}

export default function TemplatesEdit({ templates, defaults, events, variables }: Props) {
    const t = useT();
    const botName = usePage().props.name;
    const form = useForm<Templates>({
        ...templates,
        telegram: templates.telegram ?? '',
        titles: { ...templates.titles },
    });
    const d = form.data;
    const errors = form.errors as Record<string, string | undefined>;
    const [event, setEvent] = useState(events[0] ?? 'opened');
    const [preview, setPreview] = useState<Rendered | null>(null);
    const [previewError, setPreviewError] = useState<string | null>(null);
    const [tab, setTab] = useTab(CHANNELS, 'email');
    const focused = useRef<{ el: Editable; set: (value: string) => void } | null>(null);
    const mainField = useRef<Partial<Record<TextField, Editable | null>>>({});

    useEffect(() => {
        const controller = new AbortController();
        const timer = window.setTimeout(async () => {
            try {
                const res = await fetch('/notification-templates/previews', {
                    method: 'POST',
                    signal: controller.signal,
                    headers: {
                        'Content-Type': 'application/json',
                        Accept: 'application/json',
                        'X-XSRF-TOKEN': xsrfToken(),
                    },
                    body: JSON.stringify({ ...d, event }),
                });
                const body = (await res.json()) as { preview?: Rendered; error?: string };
                setPreviewError(body.error ?? null);
                if (body.preview) {
                    setPreview(body.preview);
                }
            } catch (err) {
                if (!controller.signal.aborted) {
                    setPreviewError(String(err));
                }
            }
        }, 300);
        return () => {
            controller.abort();
            window.clearTimeout(timer);
        };
    }, [d, event]);

    const submit = (e: FormEvent) => {
        e.preventDefault();
        form.patch('/notification-templates', { preserveScroll: true });
    };

    const reset = () =>
        router.delete('/notification-templates', {
            preserveScroll: true,
            onSuccess: () => router.reload(),
        });

    const eventLabel = (ev: string) => t.dynamic(`event.${ev}`, ev.replaceAll('_', ' '));

    const track = (el: Editable, set: (value: string) => void) => {
        focused.current = { el, set };
    };

    const insert = (token: string) => {
        let target = focused.current;
        if (!target || !target.el.isConnected) {
            const name: TextField = tab === 'email' ? 'html' : tab;
            const el = mainField.current[name];
            if (!el) return;
            target = { el, set: (v) => form.setData(name, v) };
        }
        const { el, set } = target;
        const start = el.selectionStart ?? el.value.length;
        const end = el.selectionEnd ?? start;
        set(el.value.slice(0, start) + token + el.value.slice(end));
        requestAnimationFrame(() => {
            el.focus();
            el.setSelectionRange(start + token.length, start + token.length);
        });
    };

    const textField = (name: TextField, label: string, hint: string | undefined, rows: number) => (
        <Field
            label={
                <span className="flex items-center justify-between gap-2">
                    <span>{label}</span>
                    <DefaultTag
                        isDefault={d[name] === defaults[name]}
                        onReset={() => form.setData(name, defaults[name])}
                    />
                </span>
            }
            htmlFor={name}
            hint={hint}
            error={errors[name]}
        >
            {rows === 1 ? (
                <input
                    id={name}
                    ref={(el) => {
                        mainField.current[name] = el;
                    }}
                    className="input font-mono text-xs"
                    value={d[name]}
                    onChange={(e) => form.setData(name, e.target.value)}
                    onFocus={(e) => track(e.currentTarget, (v) => form.setData(name, v))}
                    spellCheck={false}
                />
            ) : (
                <textarea
                    id={name}
                    ref={(el) => {
                        mainField.current[name] = el;
                    }}
                    className="input min-h-24 resize-y bg-slate-50/60 font-mono text-xs leading-5"
                    rows={rows}
                    value={d[name]}
                    onChange={(e) => form.setData(name, e.target.value)}
                    onFocus={(e) => track(e.currentTarget, (v) => form.setData(name, v))}
                    spellCheck={false}
                />
            )}
        </Field>
    );

    const custom = (['subject', 'html', 'telegram', 'text'] as TextField[]).filter((f) => d[f] !== defaults[f]);
    const tabs = [
        { id: 'email' as const, label: t('tpl.tabEmail') },
        { id: 'telegram' as const, label: t('tpl.tabTelegram') },
        { id: 'text' as const, label: t('tpl.tabText') },
    ];

    return (
        <>
            <PageHeader
                title={t('tpl.title')}
                description={t('tpl.description')}
                icon={<IconTemplate size={20} />}
                actions={
                    <>
                        <ConfirmButton message={t('tpl.resetConfirm')} confirmLabel={t('tpl.reset')} onConfirm={reset}>
                            {t('tpl.reset')}
                        </ConfirmButton>
                        <button
                            type="submit"
                            form="templates-form"
                            className="btn btn-primary"
                            disabled={form.processing}
                        >
                            {t('tpl.save')}
                        </button>
                    </>
                }
            />

            <form id="templates-form" onSubmit={submit} className="grid grid-cols-1 gap-6 xl:grid-cols-2">
                <div className="min-w-0 space-y-6">
                    {errors.templates && <Alert tone="red">{errors.templates}</Alert>}

                    <Card padded={false}>
                        <div className="flex flex-wrap items-end justify-between gap-2 px-5 pt-3">
                            <Tabs tabs={tabs} value={tab} onChange={setTab} className="border-b-0" />
                            {custom.length > 0 && (
                                <span className="mb-2.5 text-xs text-amber-700">
                                    {t('tpl.customCount', { n: custom.length })}
                                </span>
                            )}
                        </div>
                        <div className="space-y-5 border-t border-slate-200 p-5">
                            {tab === 'email' && (
                                <>
                                    {textField('subject', t('tpl.subject'), undefined, 1)}
                                    {textField('html', t('tpl.html'), t('tpl.htmlHint'), 18)}
                                </>
                            )}
                            {tab === 'telegram' && textField('telegram', t('tpl.telegram'), t('tpl.telegramHint'), 16)}
                            {tab === 'text' && textField('text', t('tpl.text'), t('tpl.textFallbackHint'), 16)}
                        </div>
                    </Card>

                    <Card title={t('tpl.variables')} description={t('tpl.variablesHint')}>
                        <p className="mb-3 text-xs text-slate-500">{t('tpl.insertHint')}</p>
                        <ul className="grid grid-cols-1 gap-1 sm:grid-cols-2">
                            {variables.map((v) => (
                                <li key={v.Name}>
                                    <button
                                        type="button"
                                        onMouseDown={(e) => e.preventDefault()}
                                        onClick={() => insert(`{{${v.Name}}}`)}
                                        className="group flex w-full items-start gap-2 rounded-md px-2 py-1.5 text-start transition-colors hover:bg-slate-50"
                                        title={t('tpl.insert')}
                                    >
                                        <code className="shrink-0 rounded bg-brand-50 px-1.5 py-0.5 font-mono text-[11px] text-brand-800 ring-1 ring-brand-600/15 group-hover:ring-brand-600/40">
                                            {`{{${v.Name}}}`}
                                        </code>
                                        <span className="min-w-0 text-xs leading-5 text-slate-500">
                                            {v.Description}
                                        </span>
                                    </button>
                                </li>
                            ))}
                        </ul>
                    </Card>

                    <Card title={t('tpl.titles')} description={t('tpl.titlesHint')}>
                        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                            {events.map((ev) => (
                                <Field
                                    key={ev}
                                    htmlFor={`title-${ev}`}
                                    label={
                                        <span className="flex items-center justify-between gap-2">
                                            <span>{eventLabel(ev)}</span>
                                            <DefaultTag
                                                isDefault={(d.titles[ev] ?? '') === defaults.titles[ev]}
                                                onReset={() =>
                                                    form.setData('titles', { ...d.titles, [ev]: defaults.titles[ev] })
                                                }
                                            />
                                        </span>
                                    }
                                >
                                    <input
                                        id={`title-${ev}`}
                                        className="input"
                                        value={d.titles[ev] ?? ''}
                                        placeholder={defaults.titles[ev]}
                                        onChange={(e) => form.setData('titles', { ...d.titles, [ev]: e.target.value })}
                                        onFocus={(e) =>
                                            track(e.currentTarget, (v) =>
                                                form.setData('titles', { ...form.data.titles, [ev]: v }),
                                            )
                                        }
                                    />
                                </Field>
                            ))}
                        </div>
                    </Card>

                    <div className="flex items-center justify-end gap-3">
                        {form.isDirty && <span className="text-xs text-slate-500">{t('tpl.unsaved')}</span>}
                        <button type="submit" className="btn btn-primary" disabled={form.processing}>
                            {t('tpl.save')}
                        </button>
                    </div>
                </div>

                <div className="min-w-0">
                    <div className="space-y-4 xl:sticky xl:top-6">
                        <Card
                            title={t('tpl.preview')}
                            description={t('tpl.previewHint')}
                            actions={
                                <label className="flex items-center gap-2 text-xs text-slate-600">
                                    {t('tpl.previewEvent')}
                                    <select
                                        className="input input-sm w-auto"
                                        value={event}
                                        onChange={(e) => setEvent(e.target.value)}
                                    >
                                        {events.map((ev) => (
                                            <option key={ev} value={ev}>
                                                {eventLabel(ev)}
                                            </option>
                                        ))}
                                    </select>
                                </label>
                            }
                        >
                            {previewError && (
                                <div className="mb-4">
                                    <Alert tone="red">{previewError}</Alert>
                                </div>
                            )}
                            {preview && tab === 'email' && (
                                <div className="overflow-hidden rounded-lg ring-1 ring-slate-200">
                                    <div className="space-y-1 border-b border-slate-200 bg-slate-50 px-4 py-3">
                                        <p className="flex gap-2 text-xs text-slate-500">
                                            <span className="w-14 shrink-0">{t('tpl.subjectShort')}</span>
                                            <span className="min-w-0 font-medium break-words text-slate-900">
                                                {preview.subject}
                                            </span>
                                        </p>
                                    </div>
                                    <iframe
                                        title={t('tpl.previewEmail')}
                                        sandbox=""
                                        srcDoc={preview.html}
                                        className="h-[520px] w-full bg-[#fff]"
                                    />
                                </div>
                            )}
                            {preview && tab === 'telegram' && (
                                <TelegramPreview html={preview.telegram ?? ''} botName={botName} />
                            )}
                            {preview && tab === 'text' && (
                                <pre className="theme-fixed max-h-[560px] overflow-auto rounded-lg bg-slate-900 p-4 font-mono text-xs leading-5 whitespace-pre-wrap text-slate-100">
                                    {preview.text}
                                </pre>
                            )}
                        </Card>
                    </div>
                </div>
            </form>
        </>
    );
}

function DefaultTag({ isDefault, onReset }: { isDefault: boolean; onReset: () => void }) {
    const t = useT();
    if (isDefault) {
        return <span className="text-xs font-normal text-slate-400">{t('tpl.default')}</span>;
    }
    return (
        <span className="flex items-center gap-2 text-xs font-normal">
            <span className="rounded-full bg-amber-50 px-1.5 py-px text-amber-800 ring-1 ring-amber-600/25 ring-inset">
                {t('tpl.customised')}
            </span>
            <button type="button" className="text-slate-500 underline hover:text-slate-800" onClick={onReset}>
                {t('tpl.useDefault')}
            </button>
        </span>
    );
}
