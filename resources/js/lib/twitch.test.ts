import { describe, expect, it } from 'vitest';

import { twitchChannelURL, twitchGameLink, twitchGameSearchURL, twitchGameURL } from './twitch';

describe('twitch addresses', () => {
    it('addresses a channel by its login', () => {
        expect(twitchChannelURL('some login')).toBe('https://www.twitch.tv/some%20login');
    });

    it('addresses a game by its slug and encodes it', () => {
        expect(twitchGameURL('counter-strike-2')).toBe('https://www.twitch.tv/directory/category/counter-strike-2');
        expect(twitchGameURL('a/b')).toBe('https://www.twitch.tv/directory/category/a%2Fb');
    });

    it('prefers the game directory when a slug exists', () => {
        expect(twitchGameLink('fortnite', 'Fortnite')).toBe('https://www.twitch.tv/directory/category/fortnite');
    });

    it('falls back to Twitch search when a game has no slug yet', () => {
        expect(twitchGameLink('', 'Counter-Strike 2')).toBe(twitchGameSearchURL('Counter-Strike 2'));
        expect(twitchGameSearchURL('Counter-Strike 2')).toBe('https://www.twitch.tv/search?term=Counter-Strike%202');
    });

    it('has no link when the game has neither a name nor a slug', () => {
        expect(twitchGameLink('', '   ')).toBeNull();
    });
});
