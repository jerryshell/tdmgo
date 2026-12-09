// The one place the stream's address is built. Twitch serves a channel at its
// login, which the API returns beside the display name.

/** The live page of a channel, by its login rather than its display name. */
export function twitchChannelURL(login: string): string {
    return `https://www.twitch.tv/${encodeURIComponent(login)}`;
}
