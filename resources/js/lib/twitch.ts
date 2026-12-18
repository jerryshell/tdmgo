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

/** Twitch's search for a game whose slug is not known yet, such as a name typed
 *  into the priority list before any campaign of it arrived. */
export function twitchGameSearchURL(name: string): string {
    return `https://www.twitch.tv/search?term=${encodeURIComponent(name)}`;
}

/** The Twitch address for a game name: its directory page when the slug is
 *  known, otherwise the search for its name. Null means there is nothing to
 *  open, so the name stays plain text. */
export function twitchGameLink(slug: string, name: string): string | null {
    const cleanSlug = slug.trim();
    if (cleanSlug !== '') {
        return twitchGameURL(cleanSlug);
    }

    const cleanName = name.trim();
    if (cleanName !== '') {
        return twitchGameSearchURL(cleanName);
    }

    return null;
}
