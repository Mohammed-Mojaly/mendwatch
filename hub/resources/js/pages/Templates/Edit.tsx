import { router, useForm } from '@inertiajs/react';
import { type FormEvent, useEffect, useState } from 'react';
import { Alert, Card, ConfirmButton, Field, PageHeader } from '@/components/ui';
import { useT } from '@/i18n';

interface Templates {
    titles: Record<string, string>;
    subject: string;
    text: string;
    html: string;
}

interface Rendered {
    subject: string;
    text: string;
    html: string;
}

interface Props {
    templates: Templates;
    defaults: Templates;
    events: string[];
    variables: { Name: string; Description: string }[];
}

type TextField = 'subject' | 'text' | 'html';

function xsrfToken(): string {
    const match = document.cookie.match(/(?:^|; )XSRF-TOKEN=([^;]*)/);
    return match ? decodeURIComponent(match[1]) : '';
}

export default function TemplatesEdit({ templates, defaults, events, variables }: Props) {
    const t = useT();
    const form = useForm<Templates>({ ...templates, titles: { ...templates.titles } });
    const d = form.data;
    const errors = form.errors as Record<string, string | undefined>;
    const [event, setEvent] = useState(events[0] ?? 'opened');
    const [preview, setPreview] = useState<Rendered | null>(null);
    const [previewError, setPreviewError] = useState<string | null>(null);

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
        >
            {rows === 1 ? (
                <input
                    id={name}
                    className="input font-mono text-xs"
                    value={d[name]}
                    onChange={(e) => form.setData(name, e.target.value)}
                    spellCheck={false}
                />
            ) : (
                <textarea
                    id={name}
                    className="input min-h-24 font-mono text-xs leading-5"
                    rows={rows}
                    value={d[name]}
                    onChange={(e) => form.setData(name, e.target.value)}
                    spellCheck={false}
                />
            )}
        </Field>
    );

    return (
        <>
            <PageHeader
                title={t('tpl.title')}
                description={t('tpl.description')}
                actions={
                    <ConfirmButton message={t('tpl.resetConfirm')} confirmLabel={t('tpl.reset')} onConfirm={reset}>
                        {t('tpl.reset')}
                    </ConfirmButton>
                }
            />

            <form onSubmit={submit} className="grid grid-cols-1 gap-6 xl:grid-cols-2">
                <div className="min-w-0 space-y-6">
                    {errors.templates && <Alert tone="red">{errors.templates}</Alert>}

                    <Card title={t('tpl.titles')} description={t('tpl.titlesHint')}>
                        <div className="space-y-4">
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
                                    />
                                </Field>
                            ))}
                        </div>
                    </Card>

                    <Card title={t('tpl.messages')}>
                        <div className="space-y-5">
                            {textField('subject', t('tpl.subject'), undefined, 1)}
                            {textField('text', t('tpl.text'), t('tpl.textHint'), 12)}
                            {textField('html', t('tpl.html'), t('tpl.htmlHint'), 16)}
                        </div>
                    </Card>

                    <Card title={t('tpl.variables')} description={t('tpl.variablesHint')}>
                        <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1.5 text-sm">
                            {variables.map((v) => (
                                <div key={v.Name} className="contents">
                                    <dt className="font-mono text-xs leading-5 text-slate-800">{`{{${v.Name}}}`}</dt>
                                    <dd className="text-slate-600">{v.Description}</dd>
                                </div>
                            ))}
                        </dl>
                    </Card>

                    <div className="flex justify-end">
                        <button type="submit" className="btn btn-primary" disabled={form.processing}>
                            {t('tpl.save')}
                        </button>
                    </div>
                </div>

                <div className="min-w-0">
                    <div className="space-y-4 xl:sticky xl:top-6">
                        <Card
                            title={t('tpl.preview')}
                            actions={
                                <label className="flex items-center gap-2 text-sm text-slate-600">
                                    {t('tpl.previewEvent')}
                                    <select
                                        className="input w-auto py-1"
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
                            {preview && (
                                <div className="space-y-4">
                                    <div>
                                        <span className="label">{t('tpl.previewEmail')}</span>
                                        <div className="overflow-hidden rounded-md ring-1 ring-slate-200">
                                            <div className="border-b border-slate-200 bg-slate-50 px-3 py-2 text-sm font-medium text-slate-800">
                                                {preview.subject}
                                            </div>
                                            <iframe
                                                title={t('tpl.previewEmail')}
                                                sandbox=""
                                                srcDoc={preview.html}
                                                className="h-[460px] w-full bg-[#fff]"
                                            />
                                        </div>
                                    </div>
                                    <div>
                                        <span className="label">{t('tpl.previewText')}</span>
                                        <pre className="max-h-72 overflow-auto rounded-md bg-slate-900 p-3 font-mono text-xs leading-5 whitespace-pre-wrap text-slate-100">
                                            {preview.text}
                                        </pre>
                                    </div>
                                </div>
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
            <span className="text-amber-700">{t('tpl.customised')}</span>
            <button type="button" className="text-slate-500 underline hover:text-slate-800" onClick={onReset}>
                {t('tpl.useDefault')}
            </button>
        </span>
    );
}
