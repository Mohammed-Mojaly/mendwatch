import { usePage } from '@inertiajs/react';
import type { ComponentType, ReactNode } from 'react';
import { IconAlert, IconBell, IconGithub, IconLogo, IconWrench } from '@/components/icons';
import { Toasts } from '@/components/Toasts';
import { useT } from '@/i18n';

/* Fixed colours: the brand panel looks the same in light and dark mode. */
const panelStyle = {
    background:
        'radial-gradient(120% 80% at 0% 0%, rgb(47 179 157 / .35), transparent 60%), linear-gradient(160deg, #0f766e 0%, #0c4a46 70%, #082f2c 100%)',
};
const gridStyle = {
    backgroundImage:
        'linear-gradient(rgb(255 255 255 / .06) 1px, transparent 1px), linear-gradient(90deg, rgb(255 255 255 / .06) 1px, transparent 1px)',
    backgroundSize: '32px 32px',
    maskImage: 'radial-gradient(ellipse at 30% 20%, black 20%, transparent 75%)',
};
const tileStyle = { background: 'linear-gradient(135deg, #2fb39d, #0d5f59)' };

function LogoTile({ size = 'md' }: { size?: 'md' | 'lg' }) {
    return (
        <span
            className={
                size === 'lg'
                    ? 'flex size-12 items-center justify-center rounded-2xl text-on-accent shadow-lg ring-1 shadow-black/20 ring-white/20 ring-inset'
                    : 'flex size-10 items-center justify-center rounded-xl text-on-accent shadow-md ring-1 shadow-brand-900/20 ring-white/20 ring-inset'
            }
            style={tileStyle}
        >
            <IconLogo size={size === 'lg' ? 26 : 22} />
        </span>
    );
}

function Feature({ icon: Icon, title, text }: { icon: ComponentType<{ size?: number }>; title: string; text: string }) {
    return (
        <li className="flex gap-3.5">
            <span className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-[rgb(255_255_255/0.08)] text-on-accent ring-1 ring-[rgb(255_255_255/0.12)] ring-inset">
                <Icon size={17} />
            </span>
            <span>
                <span className="block text-sm font-medium text-on-accent">{title}</span>
                <span className="block text-sm text-[rgb(255_255_255/0.65)]">{text}</span>
            </span>
        </li>
    );
}

export default function GuestLayout({ children }: { children: ReactNode }) {
    const t = useT();
    const { name, version, repository } = usePage().props;

    return (
        <div className="flex min-h-screen bg-slate-50">
            <aside
                className="relative hidden w-[44%] max-w-xl shrink-0 flex-col justify-between overflow-hidden p-10 lg:flex xl:p-14"
                style={panelStyle}
            >
                <div className="pointer-events-none absolute inset-0" style={gridStyle} aria-hidden="true" />
                <div className="relative flex items-center gap-3">
                    <LogoTile size="lg" />
                    <span>
                        <span className="block text-lg leading-tight font-semibold text-on-accent">{name}</span>
                        <span className="block text-sm text-[rgb(255_255_255/0.65)]">{t('app.tagline')}</span>
                    </span>
                </div>
                <div className="relative">
                    <h2 className="max-w-sm text-3xl leading-tight font-semibold tracking-tight text-balance text-on-accent">
                        {t('guest.headline')}
                    </h2>
                    <ul className="mt-8 space-y-5">
                        <Feature icon={IconAlert} title={t('guest.watchTitle')} text={t('guest.watchText')} />
                        <Feature icon={IconWrench} title={t('guest.healTitle')} text={t('guest.healText')} />
                        <Feature icon={IconBell} title={t('guest.alertTitle')} text={t('guest.alertText')} />
                    </ul>
                </div>
                <p className="relative text-xs text-[rgb(255_255_255/0.5)]">{t('guest.selfHosted')}</p>
            </aside>

            <div className="relative flex min-w-0 flex-1 flex-col">
                <div
                    className="pointer-events-none absolute inset-x-0 top-0 h-72 lg:hidden"
                    style={{
                        background: 'radial-gradient(60% 100% at 50% 0%, rgb(20 144 126 / .14), transparent 70%)',
                    }}
                    aria-hidden="true"
                />
                <main className="relative flex flex-1 flex-col items-center justify-center px-4 py-12 sm:px-8">
                    <div className="mb-8 flex flex-col items-center gap-3 text-center lg:hidden">
                        <LogoTile />
                        <span>
                            <span className="block text-base leading-tight font-semibold text-slate-900">{name}</span>
                            <span className="block text-xs text-slate-500">{t('app.tagline')}</span>
                        </span>
                    </div>
                    <div className="w-full max-w-md animate-fade-in">{children}</div>
                </main>
                <footer className="relative flex items-center justify-center gap-3 px-4 pb-6 text-xs text-slate-400">
                    {repository && (
                        <a
                            href={repository}
                            target="_blank"
                            rel="noreferrer"
                            className="inline-flex items-center gap-1.5 hover:text-slate-700"
                        >
                            <IconGithub size={14} />
                            {t('guest.github')}
                        </a>
                    )}
                    {repository && version && <span aria-hidden="true">·</span>}
                    {version && <span className="font-mono">{version}</span>}
                </footer>
            </div>
            <Toasts />
        </div>
    );
}
