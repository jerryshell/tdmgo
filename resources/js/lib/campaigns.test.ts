import { describe, expect, it } from 'vitest';

import { campaignsForGame } from './campaigns';
import type { CampaignView, Game } from './api';

const game = (name: string, slug = ''): Game => ({ id: `id-${name}`, name, slug, box_art_url: '' });

const campaign = (
    id: string,
    gameName: string,
    { claimed = 0, total = 2, active = true, upcoming = false, slug = '' } = {},
): CampaignView => ({
    id,
    name: `Campaign ${id}`,
    game: game(gameName, slug),
    status: active ? 'ACTIVE' : upcoming ? 'UPCOMING' : 'EXPIRED',
    starts_at: '2026-12-01T00:00:00Z',
    ends_at: '2026-12-20T00:00:00Z',
    linked: true,
    link_url: '',
    has_badge_or_emote: false,
    finishable: true,
    allowed_channels: [],
    drops: [],
    claimed_drops: claimed,
    total_drops: total,
    remaining_minutes: 60,
    progress: 0,
    active,
    upcoming,
    excluded: false,
    active_drop: null,
    next_drop: null,
});

describe('campaignsForGame', () => {
    it('answers an empty list for a channel with no game', () => {
        expect(campaignsForGame([campaign('1', 'Fortnite')], '')).toEqual([]);
        expect(campaignsForGame([campaign('1', 'Fortnite')], '   ')).toEqual([]);
    });

    it('names only the campaigns of that game, and keeps the inventory order', () => {
        const found = campaignsForGame(
            [campaign('a', 'Fortnite'), campaign('b', 'Overwatch'), campaign('c', 'Fortnite')],
            'Fortnite',
        );

        expect(found.map((item) => item.id)).toEqual(['a', 'c']);
    });

    it('matches the name regardless of case and padding', () => {
        expect(campaignsForGame([campaign('a', 'Fortnite')], ' fortnite ')).toHaveLength(1);
    });

    it('matches by name when the channel carries no slug, which a game change clears', () => {
        const found = campaignsForGame([campaign('a', 'Fortnite', { slug: '' })], 'Fortnite');

        expect(found.map((item) => item.id)).toEqual(['a']);
    });

    it('leaves out a campaign that has ended', () => {
        expect(campaignsForGame([campaign('a', 'Fortnite', { active: false, upcoming: false })], 'Fortnite')).toEqual(
            [],
        );
    });

    it('keeps a campaign that has not started yet', () => {
        expect(
            campaignsForGame([campaign('a', 'Fortnite', { active: false, upcoming: true })], 'Fortnite'),
        ).toHaveLength(1);
    });

    it('leaves out a campaign whose drops are all claimed', () => {
        expect(campaignsForGame([campaign('a', 'Fortnite', { claimed: 2, total: 2 })], 'Fortnite')).toEqual([]);
    });

    it('leaves out a campaign with no drops at all', () => {
        expect(campaignsForGame([campaign('a', 'Fortnite', { claimed: 0, total: 0 })], 'Fortnite')).toEqual([]);
    });
});
