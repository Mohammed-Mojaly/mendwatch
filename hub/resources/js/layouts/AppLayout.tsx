import { Link, router, usePage } from '@inertiajs/react';
import { type ComponentType, type ReactNode, useEffect, useRef, useState } from 'react';
import {
    IconAlert,
    IconAudit,
    IconBell,
    IconChevronDown,
    IconMoon,
    IconSun,
    IconDashboard,
    IconGithub,
    IconGroups,
    IconSearch,
    IconLogo,
    IconLogout,
    IconMenu,
    IconRules,
    IconServer,
    IconSettings,
    IconShield,
    IconTemplate,
    IconUsers,
    IconX,
} from '@/components/icons';
import { CommandPalette } from '@/components/CommandPalette';
import { Toasts } from '@/components/Toasts';
import { cx } from '@/components/ui';
import { type TranslationKey, useT } from '@/i18n';
import { useTheme } from '@/lib/theme';

interface NavItem {
    href: string;
    label: TranslationKey;
    icon: ComponentType<{ size?: number }>;
    match: (path: string) => boolean;
}

const prefix = (p: string) => (path: string) => path === p || path.startsWith(`${p}/`) || path.startsWith(`${p}?`);

const sections: { label: TranslationKey; items: NavItem[] }[] = [
    {
        label: 'nav.monitoring',
        items: [
            { href: '/', label: 'nav.dashboard', icon: IconDashboard, match: (p) => p === '/' || p.startsWith('/?') },
            {
                href: '/servers',
                label: 'nav.servers',
                icon: IconServer,
                match: (p) => prefix('/servers')(p) || prefix('/enrollments')(p),
            },
            { href: '/incidents', label: 'nav.incidents', icon: IconAlert, match: prefix('/incidents') },
            { href: '/security', label: 'nav.security', icon: IconShield, match: prefix('/security') },
        ],
    },
    {
        label: 'nav.configuration',
        items: [
            { href: '/rules', label: 'nav.rules', icon: IconRules, match: prefix('/rules') },
            { href: '/channels', label: 'nav.channels', icon: IconBell, match: prefix('/channels') },
            {
                href: '/notification-templates',
                label: 'nav.templates',
                icon: IconTemplate,
                match: prefix('/notification-templates'),
            },
            { href: '/groups', label: 'nav.groups', icon: IconGroups, match: prefix('/groups') },
        ],
    },
    {
        label: 'nav.administration',
        items: [
            { href: '/settings', label: 'nav.settings', icon: IconSettings, match: prefix('/settings') },
            { href: '/users', label: 'nav.users', icon: IconUsers, match: prefix('/users') },
            { href: '/audit', label: 'nav.audit', icon: IconAudit, match: prefix('/audit') },
        ],
    },
];

function Sidebar({ onNavigate }: { onNavigate?: () => void }) {
    const t = useT();
    const { url, props } = usePage();
    const path = url.split('#')[0];
    return (
        <div className="flex h-full flex-col bg-[radial-gradient(120%_60%_at_0%_0%,rgb(20_144_126/0.18),transparent_60%)]">
            <Link href="/" className="flex items-center gap-3 px-5 pt-5 pb-6" onClick={onNavigate}>
                <span className="flex size-9 items-center justify-center rounded-xl bg-gradient-to-br from-brand-400 to-brand-700 text-white shadow-lg ring-1 shadow-brand-500/30 ring-white/15">
                    <IconLogo size={20} />
                </span>
                <span>
                    <span className="block text-[15px] leading-tight font-semibold tracking-tight text-white">
                        {props.name}
                    </span>
                    <span className="block text-[11px] leading-tight text-slate-400">{t('app.tagline')}</span>
                </span>
            </Link>
            <nav className="flex-1 space-y-6 overflow-y-auto px-3 pb-6">
                {sections.map((section) => (
                    <div key={section.label}>
                        <p className="px-2.5 pb-1.5 text-[10px] font-semibold tracking-[0.12em] text-slate-500 uppercase">
                            {t(section.label)}
                        </p>
                        <ul className="space-y-0.5">
                            {section.items.map((item) => {
                                const active = item.match(path);
                                const Icon = item.icon;
                                const badge =
                                    item.href === '/incidents'
                                        ? props.open_incidents
                                        : item.href === '/security'
                                          ? props.security_critical
                                          : 0;
                                return (
                                    <li key={item.href}>
                                        <Link
                                            href={item.href}
                                            onClick={onNavigate}
                                            aria-current={active ? 'page' : undefined}
                                            className={cx(
                                                'relative flex items-center gap-2.5 rounded-lg px-2.5 py-2 text-sm font-medium transition-colors',
                                                active
                                                    ? 'bg-white/[0.08] text-white shadow-[inset_0_1px_0_rgb(255_255_255/0.06)]'
                                                    : 'text-slate-400 hover:bg-white/[0.04] hover:text-slate-100',
                                            )}
                                        >
                                            {active && (
                                                <span className="absolute inset-y-2 -start-3 w-1 rounded-e-full bg-brand-400" />
                                            )}
                                            <span className={active ? 'text-brand-300' : undefined}>
                                                <Icon size={18} />
                                            </span>
                                            <span className="flex-1">{t(item.label)}</span>
                                            {badge > 0 && (
                                                <span className="rounded-full bg-red-500 px-1.5 py-px text-[10px] font-semibold text-white tabular-nums">
                                                    {badge}
                                                </span>
                                            )}
                                        </Link>
                                    </li>
                                );
                            })}
                        </ul>
                    </div>
                ))}
            </nav>
            <div className="border-t border-white/[0.06] p-3">
                <a
                    href={props.repository}
                    target="_blank"
                    rel="noreferrer"
                    className="group flex items-center gap-3 rounded-lg px-2.5 py-2 text-slate-400 transition-colors hover:bg-white/[0.04] hover:text-white"
                >
                    <IconGithub size={18} />
                    <span className="min-w-0 flex-1">
                        <span className="block text-xs font-medium">{t('nav.github')}</span>
                        <span className="block text-[11px] text-slate-500 group-hover:text-slate-400">
                            {t('nav.githubHint')}
                        </span>
                    </span>
                    <span className="rounded-md bg-white/[0.06] px-1.5 py-0.5 font-mono text-[10px] text-slate-400">
                        {props.version}
                    </span>
                </a>
            </div>
        </div>
    );
}

function UserMenu() {
    const t = useT();
    const user = usePage().props.auth.user;
    const [open, setOpen] = useState(false);
    const ref = useRef<HTMLDivElement>(null);

    useEffect(() => {
        if (!open) {
            return;
        }
        const close = (e: MouseEvent | KeyboardEvent) => {
            if (e instanceof KeyboardEvent ? e.key === 'Escape' : !ref.current?.contains(e.target as Node)) {
                setOpen(false);
            }
        };
        document.addEventListener('mousedown', close);
        document.addEventListener('keydown', close);
        return () => {
            document.removeEventListener('mousedown', close);
            document.removeEventListener('keydown', close);
        };
    }, [open]);

    if (!user) {
        return null;
    }
    const initials = user.name
        .split(/\s+/)
        .filter(Boolean)
        .slice(0, 2)
        .map((w) => w[0]?.toUpperCase())
        .join('');

    return (
        <div className="relative" ref={ref}>
            <button
                type="button"
                className="flex items-center gap-2 rounded-md px-1.5 py-1 text-sm text-slate-700 hover:bg-slate-100"
                aria-haspopup="menu"
                aria-expanded={open}
                aria-label={t('user.menu')}
                onClick={() => setOpen((v) => !v)}
            >
                <span className="flex size-7 items-center justify-center rounded-full bg-brand-100 text-xs font-semibold text-brand-800">
                    {initials || '?'}
                </span>
                <span className="hidden max-w-40 truncate sm:inline">{user.name}</span>
                <IconChevronDown size={14} />
            </button>
            {open && (
                <div
                    role="menu"
                    className="absolute end-0 z-30 mt-1 w-60 rounded-lg border border-slate-200 bg-white py-1 shadow-lg"
                >
                    <div className="border-b border-slate-100 px-4 py-2.5">
                        <p className="truncate text-sm font-medium text-slate-900">{user.name}</p>
                        <p className="truncate text-xs text-slate-500">{user.email}</p>
                    </div>
                    <Link
                        href="/settings"
                        role="menuitem"
                        className="flex items-center gap-2 px-4 py-2 text-sm text-slate-700 hover:bg-slate-50"
                        onClick={() => setOpen(false)}
                    >
                        <IconSettings size={16} />
                        {t('nav.settings')}
                    </Link>
                    <button
                        type="button"
                        role="menuitem"
                        className="flex w-full items-center gap-2 px-4 py-2 text-start text-sm text-slate-700 hover:bg-slate-50"
                        onClick={() => router.post('/logout')}
                    >
                        <IconLogout size={16} />
                        {t('user.logout')}
                    </button>
                </div>
            )}
        </div>
    );
}

function ThemeToggle() {
    const t = useT();
    const [theme, toggle] = useTheme();
    const label = theme === 'dark' ? t('theme.light') : t('theme.dark');
    return (
        <button
            type="button"
            className="rounded-md p-1.5 text-slate-600 hover:bg-slate-100 hover:text-slate-900"
            onClick={toggle}
            aria-label={label}
            title={label}
        >
            {theme === 'dark' ? <IconSun size={18} /> : <IconMoon size={18} />}
        </button>
    );
}

function SearchButton({ onOpen }: { onOpen: () => void }) {
    const t = useT();
    const mac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform);
    return (
        <button
            type="button"
            onClick={onOpen}
            className="flex w-full max-w-sm items-center gap-2.5 rounded-lg border border-slate-200 bg-slate-50 px-3 py-1.5 text-sm text-slate-400 transition-colors hover:border-slate-300 hover:bg-white hover:text-slate-600"
        >
            <IconSearch size={15} />
            <span className="flex-1 text-start">{t('palette.open')}</span>
            <span className="hidden items-center gap-0.5 sm:flex">
                <span className="kbd">{mac ? '⌘' : 'Ctrl'}</span>
                <span className="kbd">K</span>
            </span>
        </button>
    );
}

export default function AppLayout({ children }: { children: ReactNode }) {
    const t = useT();
    const [drawer, setDrawer] = useState(false);
    const [palette, setPalette] = useState(false);

    useEffect(() => {
        const onKey = (e: KeyboardEvent) => {
            if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
                e.preventDefault();
                setPalette((v) => !v);
            }
        };
        document.addEventListener('keydown', onKey);
        return () => document.removeEventListener('keydown', onKey);
    }, []);

    return (
        <div className="min-h-screen">
            <aside className="theme-fixed fixed inset-y-0 start-0 z-20 hidden w-64 bg-[#0b1120] lg:block">
                <Sidebar />
            </aside>

            {drawer && (
                <div className="fixed inset-0 z-40 lg:hidden">
                    <div className="absolute inset-0 bg-black/50" onClick={() => setDrawer(false)} />
                    <aside className="theme-fixed absolute inset-y-0 start-0 w-64 bg-[#0b1120] shadow-xl">
                        <button
                            type="button"
                            className="absolute end-2 top-4 z-10 rounded-md p-1.5 text-slate-400 hover:text-white"
                            onClick={() => setDrawer(false)}
                            aria-label={t('nav.closeMenu')}
                        >
                            <IconX size={18} />
                        </button>
                        <Sidebar onNavigate={() => setDrawer(false)} />
                    </aside>
                </div>
            )}

            <div className="lg:ps-64">
                <header className="sticky top-0 z-10 flex h-14 items-center gap-3 border-b border-slate-200/80 bg-white/80 px-4 backdrop-blur-md sm:px-6 lg:px-8">
                    <button
                        type="button"
                        className="rounded-md p-1.5 text-slate-600 hover:bg-slate-100 lg:hidden"
                        onClick={() => setDrawer(true)}
                        aria-label={t('nav.openMenu')}
                    >
                        <IconMenu size={20} />
                    </button>
                    <SearchButton onOpen={() => setPalette(true)} />
                    <div className="flex-1" />
                    <ThemeToggle />
                    <UserMenu />
                </header>
                <main className="mx-auto max-w-[1400px] px-4 py-7 sm:px-6 lg:px-8">{children}</main>
            </div>
            <CommandPalette open={palette} onClose={() => setPalette(false)} />
            <Toasts />
        </div>
    );
}
