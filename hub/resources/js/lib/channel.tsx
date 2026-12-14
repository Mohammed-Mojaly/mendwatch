import { cx, type Tone } from '@/components/ui';
import type { Translate } from '@/i18n';
import type { Channel } from '@/types';

function IconMail({ size = 18 }: { size?: number }) {
    return (
        <svg
            width={size}
            height={size}
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth={1.75}
            strokeLinecap="round"
            strokeLinejoin="round"
            aria-hidden="true"
        >
            <rect x="3" y="5" width="18" height="14" rx="2.5" />
            <path d="m3.5 7 8.5 6 8.5-6" />
        </svg>
    );
}

function IconSend({ size = 18 }: { size?: number }) {
    return (
        <svg
            width={size}
            height={size}
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth={1.75}
            strokeLinecap="round"
            strokeLinejoin="round"
            aria-hidden="true"
        >
            <path d="M21 3 3.5 10.2c-.7.3-.7 1.3.1 1.5L10 13.5l1.8 6.4c.2.8 1.2.9 1.6.2L21 3Z" />
            <path d="m10 13.5 4.5-4.5" />
        </svg>
    );
}

/** A tinted tile with the channel type's icon: violet for email, sky for Telegram. */
export function ChannelTypeIcon({ type, size = 'md' }: { type: string; size?: 'sm' | 'md' | 'lg' }) {
    const Icon = type === 'telegram' ? IconSend : IconMail;
    return (
        <span
            className={cx(
                'flex shrink-0 items-center justify-center ring-1 ring-inset',
                type === 'telegram'
                    ? 'bg-sky-50 text-sky-800 ring-sky-600/20'
                    : 'bg-violet-50 text-violet-800 ring-violet-600/20',
                size === 'sm' && 'size-7 rounded-lg',
                size === 'md' && 'size-9 rounded-lg',
                size === 'lg' && 'size-11 rounded-xl',
            )}
        >
            <Icon size={size === 'sm' ? 14 : size === 'md' ? 17 : 20} />
        </span>
    );
}

/** One word for where a channel stands, in the order that matters most. */
export function channelState(t: Translate, c: Channel): { tone: Tone; label: string } {
    if (!c.enabled) return { tone: 'gray', label: t('common.disabled') };
    if (!c.verified_at) return { tone: 'amber', label: t('ch.unverified') };
    if (!c.healthy) return { tone: 'red', label: t('ch.unhealthy') };
    return { tone: 'green', label: t('ch.healthy') };
}
