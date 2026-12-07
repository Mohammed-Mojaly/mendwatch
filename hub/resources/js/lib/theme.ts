import { useEffect, useState } from 'react';

export type Theme = 'light' | 'dark';

const KEY = 'mendwatch.theme';

function systemTheme(): Theme {
    return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
}

function storedTheme(): Theme | null {
    try {
        const v = window.localStorage.getItem(KEY);
        return v === 'light' || v === 'dark' ? v : null;
    } catch {
        return null;
    }
}

function apply(theme: Theme) {
    document.documentElement.classList.toggle('dark', theme === 'dark');
}

// useTheme follows the system setting until the user picks a theme, then remembers the choice.
export function useTheme(): [Theme, () => void] {
    const [theme, setTheme] = useState<Theme>(() =>
        typeof window === 'undefined' ? 'light' : (storedTheme() ?? systemTheme()),
    );

    useEffect(() => apply(theme), [theme]);

    useEffect(() => {
        const media = window.matchMedia('(prefers-color-scheme: dark)');
        const follow = () => {
            if (!storedTheme()) {
                setTheme(systemTheme());
            }
        };
        media.addEventListener('change', follow);
        return () => media.removeEventListener('change', follow);
    }, []);

    const toggle = () =>
        setTheme((cur) => {
            const next: Theme = cur === 'dark' ? 'light' : 'dark';
            try {
                window.localStorage.setItem(KEY, next);
            } catch {
                // private mode: the choice lasts for this page only
            }
            return next;
        });

    return [theme, toggle];
}
