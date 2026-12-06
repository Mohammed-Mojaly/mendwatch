import { en, type TranslationKey } from './en';

export type { TranslationKey };

export type Params = Record<string, string | number>;

export type Translate = {
    (key: TranslationKey, params?: Params): string;
    /** Translates a key built at runtime, falling back to the given text when the key is unknown. */
    dynamic: (key: string, fallback: string, params?: Params) => string;
};

function interpolate(text: string, params?: Params): string {
    if (!params) {
        return text;
    }
    return text.replace(/\{(\w+)\}/g, (match, name: string) => (name in params ? String(params[name]) : match));
}

const t = ((key: TranslationKey, params?: Params) => interpolate(en[key] ?? key, params)) as Translate;
t.dynamic = (key, fallback, params) => interpolate((en as Record<string, string>)[key] ?? fallback, params);

export function useT(): Translate {
    return t;
}
