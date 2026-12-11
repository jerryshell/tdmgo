// The two views the settings page renders, and the address that opens one.
// `?view=` is the only place a view is chosen: the page switches by visiting
// the other address, and the server decides the default, so a link and the
// server cannot disagree about what a view is called.

export type SettingsView = 'settings' | 'accounts';

/** viewHref returns the settings page on one view. `account` is the account the
 *  address keeps, or nothing: an explicit value, so asking for the bare list
 *  does not quietly carry the account the page happens to show. */
export function viewHref(base: string, view: SettingsView, account?: string | null): string {
    const params = new URLSearchParams();

    params.set('view', view);

    if (account) {
        params.set('account', account);
    }

    return `${base}?${params.toString()}`;
}
