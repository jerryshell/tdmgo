// Which campaigns a channel's game is running. A channel row names a game, and a
// person hovering it asks what that game is worth watching for: the campaigns
// with drops still to earn. The inventory page is where the full list lives, so
// the answer here is a preview and never the only place a campaign appears.

import type { CampaignView } from './api';

/** How many campaigns a preview names before it stops. A game running three is
 *  already rare; the card is a glance, not the inventory. */
export const CAMPAIGNS_PER_GAME = 3;

/** campaignsForGame returns the campaigns of one game that still have a drop to
 *  earn, in the inventory's own order.
 *
 *  The game is matched by name, not by slug: an event that carries a channel
 *  switching games sets the name and the ID and leaves the slug empty, so a
 *  channel whose game just changed would match nothing until the next refresh.
 *  A name is what both sides always carry. */
export function campaignsForGame(campaigns: CampaignView[], game: string): CampaignView[] {
    const wanted = game.trim().toLowerCase();
    if (wanted === '') {
        return [];
    }

    return campaigns
        .filter((campaign) => (campaign.game?.name ?? '').trim().toLowerCase() === wanted)
        .filter((campaign) => campaign.active || campaign.upcoming)
        .filter((campaign) => campaign.claimed_drops < campaign.total_drops);
}
