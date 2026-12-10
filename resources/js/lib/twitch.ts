// The one place the stream's address is built. Twitch serves a channel at its
// login, which the API returns beside the display name.

/** The live page of a channel, by its login rather than its display name. */
export function twitchChannelURL(login: string): string {
    return `https://www.twitch.tv/${encodeURIComponent(login)}`;
}

/** The directory of a game, by its slug. A channel names the game it plays, and
 *  the slug is how Twitch addresses that game's own page. */
export function twitchGameURL(slug: string): string {
    return `https://www.twitch.tv/directory/category/${encodeURIComponent(slug)}`;
}
