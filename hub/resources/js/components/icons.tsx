import type { ReactNode, SVGProps } from 'react';

type IconProps = SVGProps<SVGSVGElement> & { size?: number };

function Icon({ size = 18, children, ...props }: IconProps & { children: ReactNode }) {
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
            {...props}
        >
            {children}
        </svg>
    );
}

export const IconDashboard = (p: IconProps) => (
    <Icon {...p}>
        <rect x="3.5" y="3.5" width="7" height="8" rx="1.5" />
        <rect x="13.5" y="3.5" width="7" height="5" rx="1.5" />
        <rect x="13.5" y="11.5" width="7" height="9" rx="1.5" />
        <rect x="3.5" y="14.5" width="7" height="6" rx="1.5" />
    </Icon>
);

export const IconServer = (p: IconProps) => (
    <Icon {...p}>
        <rect x="3.5" y="4" width="17" height="7" rx="1.5" />
        <rect x="3.5" y="13" width="17" height="7" rx="1.5" />
        <path d="M7 7.5h.01M7 16.5h.01M11 7.5h6M11 16.5h6" />
    </Icon>
);

export const IconAlert = (p: IconProps) => (
    <Icon {...p}>
        <path d="M12 3.5 21 19.5H3z" />
        <path d="M12 10v4M12 17h.01" />
    </Icon>
);

export const IconRules = (p: IconProps) => (
    <Icon {...p}>
        <path d="M4 6h10M18 6h2M4 12h4M12 12h8M4 18h12M20 18h0" />
        <circle cx="16" cy="6" r="2" />
        <circle cx="10" cy="12" r="2" />
        <circle cx="18" cy="18" r="2" />
    </Icon>
);

export const IconBell = (p: IconProps) => (
    <Icon {...p}>
        <path d="M6 16V11a6 6 0 1 1 12 0v5l1.5 2h-15z" />
        <path d="M10 20.5a2 2 0 0 0 4 0" />
    </Icon>
);

export const IconTemplate = (p: IconProps) => (
    <Icon {...p}>
        <rect x="3.5" y="5" width="17" height="14" rx="2" />
        <path d="m4 6.5 8 6 8-6" />
    </Icon>
);

export const IconGroups = (p: IconProps) => (
    <Icon {...p}>
        <rect x="3.5" y="3.5" width="7" height="7" rx="1.5" />
        <rect x="13.5" y="3.5" width="7" height="7" rx="1.5" />
        <rect x="3.5" y="13.5" width="7" height="7" rx="1.5" />
        <rect x="13.5" y="13.5" width="7" height="7" rx="1.5" />
    </Icon>
);

export const IconSettings = (p: IconProps) => (
    <Icon {...p}>
        <circle cx="12" cy="12" r="3" />
        <path d="M12 2.5v3M12 18.5v3M2.5 12h3M18.5 12h3M5.3 5.3l2.1 2.1M16.6 16.6l2.1 2.1M5.3 18.7l2.1-2.1M16.6 7.4l2.1-2.1" />
    </Icon>
);

export const IconUsers = (p: IconProps) => (
    <Icon {...p}>
        <circle cx="9" cy="8" r="3.5" />
        <path d="M2.5 20c.8-3.5 3.4-5.5 6.5-5.5s5.7 2 6.5 5.5" />
        <path d="M15.5 4.8a3.5 3.5 0 0 1 0 6.4M18 14.8c1.8.8 3 2.6 3.5 5.2" />
    </Icon>
);

export const IconAudit = (p: IconProps) => (
    <Icon {...p}>
        <rect x="4.5" y="3.5" width="15" height="17" rx="1.5" />
        <path d="M8 8h8M8 12h8M8 16h5" />
    </Icon>
);

export const IconLogout = (p: IconProps) => (
    <Icon {...p}>
        <path d="M14 4.5H6.5a1 1 0 0 0-1 1v13a1 1 0 0 0 1 1H14" />
        <path d="M10.5 12h10M17 8.5l3.5 3.5-3.5 3.5" />
    </Icon>
);

export const IconMenu = (p: IconProps) => (
    <Icon {...p}>
        <path d="M4 7h16M4 12h16M4 17h16" />
    </Icon>
);

export const IconX = (p: IconProps) => (
    <Icon {...p}>
        <path d="M6 6l12 12M18 6 6 18" />
    </Icon>
);

export const IconCheck = (p: IconProps) => (
    <Icon {...p}>
        <path d="M5 12.5l4.5 4.5L19 7.5" />
    </Icon>
);

export const IconRefresh = (p: IconProps) => (
    <Icon {...p}>
        <path d="M19.5 12a7.5 7.5 0 1 1-2.2-5.3" />
        <path d="M19.5 4.5v4h-4" />
    </Icon>
);

export const IconPlus = (p: IconProps) => (
    <Icon {...p}>
        <path d="M12 5v14M5 12h14" />
    </Icon>
);

export const IconTrash = (p: IconProps) => (
    <Icon {...p}>
        <path d="M4.5 6.5h15M9.5 6.5V4.5h5v2M6.5 6.5l1 13h9l1-13M10 10.5v6M14 10.5v6" />
    </Icon>
);

export const IconPencil = (p: IconProps) => (
    <Icon {...p}>
        <path d="M15.5 4.5l4 4L9 19H5v-4z" />
        <path d="M13 7l4 4" />
    </Icon>
);

export const IconChevronDown = (p: IconProps) => (
    <Icon {...p}>
        <path d="M6 9l6 6 6-6" />
    </Icon>
);

export const IconChevron = (p: IconProps) => (
    <Icon {...p}>
        <path d="M9 6l6 6-6 6" />
    </Icon>
);

export const IconCopy = (p: IconProps) => (
    <Icon {...p}>
        <rect x="8.5" y="8.5" width="11" height="11" rx="1.5" />
        <path d="M15.5 8.5V5.5a1 1 0 0 0-1-1h-9a1 1 0 0 0-1 1v9a1 1 0 0 0 1 1h3" />
    </Icon>
);

export const IconWrench = (p: IconProps) => (
    <Icon {...p}>
        <path d="M14.5 4a4.5 4.5 0 0 0-4.2 6.1L4 16.4V20h3.6l6.3-6.3A4.5 4.5 0 0 0 20 9.5l-2.8 2.8-3.5-3.5L16.5 6A4.5 4.5 0 0 0 14.5 4z" />
    </Icon>
);

export const IconDownload = (p: IconProps) => (
    <Icon {...p}>
        <path d="M12 4v11M7.5 11l4.5 4.5 4.5-4.5M5 19.5h14" />
    </Icon>
);

export const IconSearch = (p: IconProps) => (
    <Icon {...p}>
        <circle cx="11" cy="11" r="6.5" />
        <path d="M16 16l4.5 4.5" />
    </Icon>
);

export const IconPlay = (p: IconProps) => (
    <Icon {...p}>
        <path d="M7 5v14l11-7z" />
    </Icon>
);

export const IconInfo = (p: IconProps) => (
    <Icon {...p}>
        <circle cx="12" cy="12" r="8.5" />
        <path d="M12 11v5M12 8h.01" />
    </Icon>
);

export const IconShield = (p: IconProps) => (
    <Icon {...p}>
        <path d="M12 3.5l7.5 3v5.5c0 4.5-3.2 7.7-7.5 9-4.3-1.3-7.5-4.5-7.5-9V6.5z" />
    </Icon>
);

export const IconLogo = (p: IconProps) => (
    <Icon {...p} strokeWidth={2}>
        <path d="M3 12h4l2.5-6 5 12 2.5-6h4" />
    </Icon>
);

export const IconSun = (p: IconProps) => (
    <Icon {...p}>
        <circle cx="12" cy="12" r="4" />
        <path d="M12 2.5v2M12 19.5v2M4.6 4.6l1.4 1.4M18 18l1.4 1.4M2.5 12h2M19.5 12h2M4.6 19.4 6 18M18 6l1.4-1.4" />
    </Icon>
);

export const IconMoon = (p: IconProps) => (
    <Icon {...p}>
        <path d="M20 14.5A8 8 0 0 1 9.5 4a8 8 0 1 0 10.5 10.5Z" />
    </Icon>
);

export const IconGithub = ({ size = 18, ...p }: IconProps) => (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="currentColor" aria-hidden="true" {...p}>
        <path d="M12 2a10 10 0 0 0-3.16 19.49c.5.09.68-.22.68-.48v-1.7c-2.78.6-3.37-1.34-3.37-1.34-.45-1.16-1.1-1.46-1.1-1.46-.91-.62.07-.6.07-.6 1 .07 1.53 1.03 1.53 1.03.9 1.52 2.34 1.08 2.91.83.09-.65.35-1.09.63-1.34-2.22-.25-4.55-1.11-4.55-4.94 0-1.09.39-1.98 1.03-2.68-.1-.25-.45-1.27.1-2.64 0 0 .84-.27 2.75 1.02a9.6 9.6 0 0 1 5 0c1.91-1.3 2.75-1.02 2.75-1.02.55 1.37.2 2.39.1 2.64.64.7 1.03 1.59 1.03 2.68 0 3.84-2.34 4.68-4.57 4.93.36.31.68.92.68 1.85v2.74c0 .27.18.58.69.48A10 10 0 0 0 12 2" />
    </svg>
);

export const IconExternal = (p: IconProps) => (
    <Icon {...p}>
        <path d="M14 4h6v6M20 4l-9 9M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5" />
    </Icon>
);

export const IconCpu = (p: IconProps) => (
    <Icon {...p}>
        <rect x="6" y="6" width="12" height="12" rx="2" />
        <rect x="9.5" y="9.5" width="5" height="5" rx=".5" />
        <path d="M9 3v3M15 3v3M9 18v3M15 18v3M3 9h3M3 15h3M18 9h3M18 15h3" />
    </Icon>
);

export const IconMemory = (p: IconProps) => (
    <Icon {...p}>
        <rect x="3" y="7" width="18" height="10" rx="1.5" />
        <path d="M7 10.5v3M11 10.5v3M15 10.5v3M6 17v2.5M10 17v2.5M14 17v2.5M18 17v2.5" />
    </Icon>
);

export const IconDisk = (p: IconProps) => (
    <Icon {...p}>
        <ellipse cx="12" cy="6" rx="8" ry="3" />
        <path d="M4 6v12c0 1.66 3.58 3 8 3s8-1.34 8-3V6M4 12c0 1.66 3.58 3 8 3s8-1.34 8-3" />
    </Icon>
);

export const IconActivity = (p: IconProps) => (
    <Icon {...p}>
        <path d="M3 12h4l2.5-6 5 12 2.5-6h4" />
    </Icon>
);

export const IconClock = (p: IconProps) => (
    <Icon {...p}>
        <circle cx="12" cy="12" r="8.5" />
        <path d="M12 7.5V12l3 2" />
    </Icon>
);

export const IconTerminal = (p: IconProps) => (
    <Icon {...p}>
        <rect x="3" y="4.5" width="18" height="15" rx="2" />
        <path d="m7 9.5 3 2.5-3 2.5M12.5 15H17" />
    </Icon>
);

export const IconLayers = (p: IconProps) => (
    <Icon {...p}>
        <path d="m12 3.5 8.5 4.5-8.5 4.5L3.5 8z" />
        <path d="m3.5 12 8.5 4.5 8.5-4.5M3.5 16l8.5 4.5 8.5-4.5" />
    </Icon>
);

export const IconArrowRight = (p: IconProps) => (
    <Icon {...p}>
        <path d="M5 12h14M13 6l6 6-6 6" />
    </Icon>
);

export const IconGrid = (p: IconProps) => (
    <Icon {...p}>
        <rect x="4" y="4" width="6.5" height="6.5" rx="1.5" />
        <rect x="13.5" y="4" width="6.5" height="6.5" rx="1.5" />
        <rect x="4" y="13.5" width="6.5" height="6.5" rx="1.5" />
        <rect x="13.5" y="13.5" width="6.5" height="6.5" rx="1.5" />
    </Icon>
);

export const IconList = (p: IconProps) => (
    <Icon {...p}>
        <path d="M8.5 6.5H20M8.5 12H20M8.5 17.5H20M4 6.5h.01M4 12h.01M4 17.5h.01" />
    </Icon>
);

export const IconHeart = (p: IconProps) => (
    <Icon {...p}>
        <path d="M12 19.5s-7.5-4.4-7.5-10A4.2 4.2 0 0 1 12 7a4.2 4.2 0 0 1 7.5 2.5c0 5.6-7.5 10-7.5 10z" />
    </Icon>
);
