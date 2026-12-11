// Where each page lives. The server names every route in routes/web.go and
// sends the address back as a shared prop, so a path is written once, on the
// server, and no component repeats it.

import { usePage } from '@inertiajs/react';

import type { MessageKey } from '../lang';
import type { IconName } from '../components/ui';

/** The pages the interface can open, by the name their route carries. */
export type PageName = 'dashboard' | 'inventory' | 'games' | 'logs' | 'settings' | 'accounts' | 'access';

export type Page = { name: PageName; key: MessageKey; icon: IconName };

/** The pages the chrome offers, in the order it offers them. The header and the
 *  command palette both read this list, so a page is added in one place. The
 *  account list is not here: it is the settings page's second view, and the
 *  chrome reaches it by opening that page. */
export const pages: Page[] = [
    { name: 'dashboard', key: 'nav.dashboard', icon: 'dashboard' },
    { name: 'inventory', key: 'nav.inventory', icon: 'inventory' },
    { name: 'games', key: 'nav.games', icon: 'games' },
    { name: 'logs', key: 'nav.logs', icon: 'logs' },
    { name: 'settings', key: 'nav.settings', icon: 'settings' },
];

/** The path of every page, as the server resolved it for this request. */
export function useLinks(): Record<PageName, string> {
    const { links } = usePage().props as unknown as { links?: Record<PageName, string> };

    if (!links) {
        throw new Error('the page is missing its links prop: every page is rendered with it');
    }

    return links;
}
