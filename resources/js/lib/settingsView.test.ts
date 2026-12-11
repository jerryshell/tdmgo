import { describe, expect, it } from 'vitest';

import { viewHref } from './settingsView';

describe('the settings view address', () => {
    it('names the view it opens', () => {
        expect(viewHref('/settings', 'settings')).toBe('/settings?view=settings');
        expect(viewHref('/settings', 'accounts')).toBe('/settings?view=accounts');
    });

    it('keeps the account the page shows', () => {
        expect(viewHref('/settings', 'accounts', '7')).toBe('/settings?view=accounts&account=7');
    });

    it('leaves the account out when none is named', () => {
        expect(viewHref('/settings', 'settings', '')).toBe('/settings?view=settings');
        expect(viewHref('/settings', 'accounts', null)).toBe('/settings?view=accounts');
    });
});
