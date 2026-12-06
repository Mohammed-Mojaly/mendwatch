import { useEffect } from 'react';
import { isRtl, useLocale } from '@/i18n';

/** Keeps <html lang dir> in step with the shared locale after client-side visits. */
export function useDocumentLocale() {
    const locale = useLocale();
    useEffect(() => {
        const html = document.documentElement;
        html.lang = locale;
        html.dir = isRtl(locale) ? 'rtl' : 'ltr';
    }, [locale]);
}
