import { usePage } from '@inertiajs/react';
import { useMemo } from 'react';
import type { Locale } from '@/types';
import { ar } from './ar';
import { en, type TranslationKey } from './en';

export type { TranslationKey };

const dictionaries: Record<Locale, Record<TranslationKey, string>> = { en, ar };

export type Params = Record<string, string | number>;

export type Translate = {
    (key: TranslationKey, params?: Params): string;
    /** Translates a key built at runtime, falling back to the given text when the key is unknown. */
    dynamic: (key: string, fallback: string, params?: Params) => string;
    locale: Locale;
};

function interpolate(text: string, params?: Params): string {
    if (!params) {
        return text;
    }
    return text.replace(/\{(\w+)\}/g, (match, name: string) => (name in params ? String(params[name]) : match));
}

export function makeTranslator(locale: Locale): Translate {
    const dict = dictionaries[locale] ?? en;
    const t = ((key: TranslationKey, params?: Params) => interpolate(dict[key] ?? en[key] ?? key, params)) as Translate;
    t.dynamic = (key, fallback, params) => {
        const text = (dict as Record<string, string>)[key] ?? (en as Record<string, string>)[key];
        return interpolate(text ?? fallback, params);
    };
    t.locale = locale;
    return t;
}

export function useLocale(): Locale {
    const locale = usePage().props.locale;
    return locale === 'ar' ? 'ar' : 'en';
}

export function useT(): Translate {
    const locale = useLocale();
    return useMemo(() => makeTranslator(locale), [locale]);
}

export function isRtl(locale: Locale): boolean {
    return locale === 'ar';
}
