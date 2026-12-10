// The reader's choice of colour scheme: light, dark, or whatever the device
// says. One attribute, `data-color-scheme` on <html>, is the whole interface
// between this choice and the stylesheet, and `resources/css/app.css` reads it.
//
// The choice travels in a cookie, not in localStorage, because the server
// renders the page: it writes the attribute on the first byte, so a reader who
// picked dark never sees a flash of light while the scripts load. That cookie
// needs no identity, so a guest may choose one too.
//
// ui-sdk's `Preferences` is not used here for the same reason. Its server
// support is built for React Server Components, where the page is rendered by
// React; this page is rendered by Go, and its `Preferences` would write the
// attribute after hydration, which is the flash this avoids.

/** The schemes a reader can pick, and the attribute that carries one. */
export const colorSchemes = ['light', 'dark', 'system'] as const;

export type ColorScheme = (typeof colorSchemes)[number];

/** The cookie the server reads before it draws. `handlers/gate` names the same
 *  cookie, so the page and the stylesheet cannot disagree about it. */
export const colorSchemeCookie = 'tdmgo_scheme';

export const defaultColorScheme: ColorScheme = 'system';

/** knownColorScheme narrows a value out of a cookie or a prop, which is a
 *  string from outside and may name nothing at all. */
export function knownColorScheme(value: unknown): ColorScheme | null {
    return typeof value === 'string' && (colorSchemes as readonly string[]).includes(value)
        ? (value as ColorScheme)
        : null;
}

/** rememberColorScheme puts the choice where the next request reads it, and
 *  applies it at once: the switch must not wait for a page load to look right. */
export function rememberColorScheme(scheme: ColorScheme): void {
    document.cookie = `${colorSchemeCookie}=${scheme}; path=/; max-age=31536000; samesite=lax`;
    applyColorScheme(scheme);
}

/** applyColorScheme writes the attribute the stylesheet reads. */
export function applyColorScheme(scheme: ColorScheme): void {
    document.documentElement.dataset.colorScheme = scheme;
}
