import { createContext, useContext, useEffect, type ReactNode } from 'react';

import { defaultLanguage, languageCodes, translate, type MessageKey } from './lang';

/** Shape of the provider's value: a translate function bound to a language. */
export type Translate = (key: MessageKey, vars?: Record<string, string | number>) => string;

const LanguageContext = createContext<{
    language: string;
    t: Translate;
    setLanguage: (language: string) => void;
}>({
    language: defaultLanguage,
    t: (key, vars) => translate(defaultLanguage, key, vars),
    setLanguage: () => {},
});

/** LanguageProvider supplies the language the settings pick, and a setter so a
 * switch redraws the page in place: the text changes at once, and the choice is
 * saved behind it. */
export function LanguageProvider({
    language,
    onLanguageChange,
    children,
}: {
    language: string;
    onLanguageChange: (language: string) => void;
    children: ReactNode;
}) {
    const resolved = languageCodes.includes(language) ? language : defaultLanguage;

    // The document element names the language the page is in, so a screen reader
    // reads a Chinese page with a Chinese voice and the browser picks its
    // fallback font for the right script. The root view writes it once on a full
    // page load; a switch happens without asking the server for a page, so it is
    // set here, in the one provider every page renders under. The sign-in page
    // mounts its own provider, and that is why this belongs here and not in the
    // app root.
    useEffect(() => {
        document.documentElement.lang = resolved;
    }, [resolved]);

    return (
        <LanguageContext.Provider
            value={{
                language: resolved,
                t: (key, vars) => translate(resolved, key, vars),
                setLanguage: onLanguageChange,
            }}
        >
            {children}
        </LanguageContext.Provider>
    );
}

/** useT returns the translate function for the active language. */
export function useT(): Translate {
    return useContext(LanguageContext).t;
}

/** useLanguage returns the active language, its translator, and the way to
 * choose another one without asking the server for the page again. */
export function useLanguage(): { language: string; t: Translate; setLanguage: (language: string) => void } {
    return useContext(LanguageContext);
}
