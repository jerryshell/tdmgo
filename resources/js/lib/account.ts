// Which Twitch account the interface is working with. The `?account=` query
// parameter is the only source: every link in the shell carries it, and the
// API client reads it. Nothing is remembered between visits.

/** currentAccount returns the account the URL selected, or null when the calls should use the default account. */
export function currentAccount(): string | null {
    return new URLSearchParams(window.location.search).get('account');
}
