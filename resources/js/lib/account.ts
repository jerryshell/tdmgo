// Which Twitch account the interface is working with. The ?account= query
// parameter is the source of truth on screen; localStorage remembers it for
// the next visit.

const STORAGE_KEY = 'tdmgo.account';

/** currentAccount returns the account the URL selected, or null when the calls should use the default account. */
export function currentAccount(): string | null {
    return new URLSearchParams(window.location.search).get('account');
}

/** rememberAccount stores the selection for the next visit. */
export function rememberAccount(account: string | null): void {
    if (account) {
        localStorage.setItem(STORAGE_KEY, account);
    } else {
        localStorage.removeItem(STORAGE_KEY);
    }
}

/** rememberedAccount returns the selection stored by rememberAccount. */
export function rememberedAccount(): string | null {
    return localStorage.getItem(STORAGE_KEY);
}
