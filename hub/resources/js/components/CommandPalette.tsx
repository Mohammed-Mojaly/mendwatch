import { router, usePage } from '@inertiajs/react';
import { type ComponentType, useEffect, useMemo, useRef, useState } from 'react';
import { type TranslationKey, useT } from '@/i18n';
import {
    IconAlert,
    IconArrowRight,
    IconAudit,
    IconBell,
    IconDashboard,
    IconGroups,
    IconPlus,
    IconRules,
    IconSearch,
    IconServer,
    IconSettings,
    IconShield,
    IconTemplate,
    IconUsers,
} from './icons';
import { cx, Dot, serverTone } from './ui';

interface Item {
    id: string;
    label: string;
    hint?: string;
    href: string;
    icon: ComponentType<{ size?: number }>;
    status?: string;
    section: TranslationKey;
}

const pages: { label: TranslationKey; href: string; icon: ComponentType<{ size?: number }> }[] = [
    { label: 'nav.dashboard', href: '/', icon: IconDashboard },
    { label: 'nav.servers', href: '/servers', icon: IconServer },
    { label: 'nav.incidents', href: '/incidents', icon: IconAlert },
    { label: 'nav.security', href: '/security', icon: IconShield },
    { label: 'nav.rules', href: '/rules', icon: IconRules },
    { label: 'nav.channels', href: '/channels', icon: IconBell },
    { label: 'nav.templates', href: '/notification-templates', icon: IconTemplate },
    { label: 'nav.groups', href: '/groups', icon: IconGroups },
    { label: 'nav.settings', href: '/settings', icon: IconSettings },
    { label: 'nav.users', href: '/users', icon: IconUsers },
    { label: 'nav.audit', href: '/audit', icon: IconAudit },
];

const actions: { label: TranslationKey; href: string }[] = [
    { label: 'servers.add', href: '/enrollments/create' },
    { label: 'rules.new', href: '/rules/create' },
    { label: 'ch.new', href: '/channels/create' },
];

/** Ctrl/⌘+K: jump to any server, page or common action. */
export function CommandPalette({ open, onClose }: { open: boolean; onClose: () => void }) {
    const t = useT();
    const { props } = usePage();
    const [query, setQuery] = useState('');
    const [active, setActive] = useState(0);
    const dialog = useRef<HTMLDialogElement>(null);
    const listRef = useRef<HTMLUListElement>(null);

    useEffect(() => {
        const el = dialog.current;
        if (!el) return;
        if (open && !el.open) {
            setQuery('');
            setActive(0);
            el.showModal();
            router.reload({ only: ['jump_servers'] });
        } else if (!open && el.open) {
            el.close();
        }
    }, [open]);

    const items = useMemo<Item[]>(() => {
        const q = query.trim().toLowerCase();
        const match = (...s: (string | undefined)[]) => !q || s.some((v) => v?.toLowerCase().includes(q));
        const servers: Item[] = (props.jump_servers ?? [])
            .filter((s) => match(s.name, s.hostname))
            .slice(0, 8)
            .map((s) => ({
                id: `s${s.id}`,
                label: s.name,
                hint: s.hostname,
                href: `/servers/${s.id}`,
                icon: IconServer,
                status: s.status,
                section: 'palette.servers',
            }));
        const nav: Item[] = pages
            .filter((p) => match(t(p.label)))
            .map((p) => ({ id: p.href, label: t(p.label), href: p.href, icon: p.icon, section: 'palette.pages' }));
        const act: Item[] = actions
            .filter((a) => match(t(a.label)))
            .map((a) => ({ id: a.href, label: t(a.label), href: a.href, icon: IconPlus, section: 'palette.actions' }));
        return [...servers, ...nav, ...act];
    }, [query, props.jump_servers, t]);

    useEffect(() => setActive(0), [query]);
    useEffect(() => {
        listRef.current?.querySelector<HTMLElement>(`[data-index="${active}"]`)?.scrollIntoView({ block: 'nearest' });
    }, [active]);

    const go = (item: Item | undefined) => {
        if (!item) return;
        onClose();
        router.visit(item.href);
    };

    let lastSection = '';
    return (
        <dialog
            ref={dialog}
            onClose={onClose}
            onClick={(e) => e.target === dialog.current && onClose()}
            className="mx-auto mt-[12vh] w-[calc(100%-2rem)] max-w-xl overflow-hidden rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/50 backdrop:backdrop-blur-[2px]"
        >
            {open && (
                <div className="animate-fade-in">
                    <div className="flex items-center gap-3 border-b border-slate-200 px-4">
                        <IconSearch size={18} />
                        <input
                            autoFocus
                            className="h-13 w-full bg-transparent text-sm text-slate-900 placeholder:text-slate-400 focus:outline-none"
                            placeholder={t('palette.placeholder')}
                            value={query}
                            onChange={(e) => setQuery(e.target.value)}
                            onKeyDown={(e) => {
                                if (e.key === 'ArrowDown') {
                                    e.preventDefault();
                                    setActive((i) => Math.min(i + 1, items.length - 1));
                                } else if (e.key === 'ArrowUp') {
                                    e.preventDefault();
                                    setActive((i) => Math.max(i - 1, 0));
                                } else if (e.key === 'Enter') {
                                    e.preventDefault();
                                    go(items[active]);
                                }
                            }}
                            aria-label={t('palette.placeholder')}
                        />
                        <span className="kbd">Esc</span>
                    </div>
                    <ul ref={listRef} className="max-h-[50vh] overflow-y-auto p-2" role="listbox">
                        {items.length === 0 && (
                            <li className="px-3 py-8 text-center text-sm text-slate-500">{t('palette.none')}</li>
                        )}
                        {items.map((item, i) => {
                            const heading = item.section !== lastSection ? item.section : null;
                            lastSection = item.section;
                            const Icon = item.icon;
                            return (
                                <li key={item.id} role="presentation">
                                    {heading && <p className="eyebrow px-3 pt-3 pb-1.5">{t(heading)}</p>}
                                    <button
                                        type="button"
                                        role="option"
                                        aria-selected={i === active}
                                        data-index={i}
                                        onMouseMove={() => setActive(i)}
                                        onClick={() => go(item)}
                                        className={cx(
                                            'flex w-full items-center gap-3 rounded-lg px-3 py-2 text-start text-sm',
                                            i === active ? 'bg-brand-50 text-brand-800' : 'text-slate-700',
                                        )}
                                    >
                                        <span className="text-slate-400">
                                            <Icon size={16} />
                                        </span>
                                        <span className="min-w-0 flex-1 truncate font-medium">{item.label}</span>
                                        {item.hint && (
                                            <span className="truncate text-xs text-slate-400">{item.hint}</span>
                                        )}
                                        {item.status && <Dot tone={serverTone(item.status)} />}
                                        {i === active && <IconArrowRight size={14} />}
                                    </button>
                                </li>
                            );
                        })}
                    </ul>
                </div>
            )}
        </dialog>
    );
}
