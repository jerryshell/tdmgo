import { api } from './api';

/** Every page reads this before it draws, so the reader's choice follows them
 * through the interface without saving anything a guest is not allowed to
 * save. The server names the same cookie in `handlers/gate`. */
export const languageCookie = 'tdmgo_lang';

/** Remembers a language choice for this browser. The stored setting is updated
 * too when the caller may write it; a refusal is not an error here, because the
 * cookie already decided what this reader sees. */
export function rememberLanguage(code: string): void {
    document.cookie = `${languageCookie}=${code}; path=/; max-age=31536000; samesite=lax`;
    void api.updateSettings({ language: code }).catch(() => undefined);
}
