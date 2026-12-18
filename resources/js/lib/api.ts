// Typed access to the miner's JSON API.
import { currentAccount } from './account';

export interface Game {
    id: string;
    name: string;
    slug: string;
    box_art_url: string;
}

export interface Benefit {
    id: string;
    name: string;
    type: string;
    image_url: string;
}

export interface Drop {
    id: string;
    name: string;
    campaign_id: string;
    game: string;
    starts_at: string;
    ends_at: string;
    required_minutes: number;
    current_minutes: number;
    claimed: boolean;
    benefits: Benefit[];
}

export interface Channel {
    id: string;
    login: string;
    display_name: string;
    game: Game;
    viewers: number;
    online: boolean;
    acl: boolean;
}

/** The game a tracked channel carries: the name its row prints and the slug its
 *  hint links to. The payload sends no more, because two hundred channels travel
 *  every five seconds. */
export interface ChannelGame {
    name: string;
    slug: string;
}

export interface ChannelView extends Omit<Channel, 'game'> {
    game: ChannelGame;
    watching: boolean;
}

export interface Campaign {
    id: string;
    name: string;
    game: Game;
    status: string;
    starts_at: string;
    ends_at: string;
    linked: boolean;
    link_url: string;
    has_badge_or_emote: boolean;
    allow_channels: Channel[];
    /** The server's answer to one question: do the minutes this campaign has
     *  left still fit before the windows of its drops close? A page reads it and
     *  never works it out again from the minutes and the deadline. */
    finishable: boolean;
    drops: Drop[];
}

export interface CampaignView extends Omit<Campaign, 'allow_channels'> {
    /** The allow list as names: the card prints one truncated line, and a
     *  campaign can name hundreds of channels. */
    allowed_channels: string[];
    claimed_drops: number;
    total_drops: number;
    remaining_minutes: number;
    progress: number;
    active: boolean;
    upcoming: boolean;
    excluded: boolean;
    active_drop: Drop | null;
    next_drop: Drop | null;
}

export interface Settings {
    priority_mode: 'ending_soonest' | 'low_availability';
    /** Mine only the games in the priority list. A scope, not a ranking. */
    priority_only: boolean;
    priority: string[];
    exclude: string[];
    enable_badges_emotes: boolean;
    available_drops_check: boolean;
    language: string;
    proxy: string;
    connection_quality: number;
    refresh_interval: number;
}

/** One campaign of the ranking, in the order the miner works through them. The
 *  order is the server's: the page draws the list as it arrives and never sorts
 *  it again. */
export interface QueueEntry {
    id: string;
    name: string;
    game: string;
    game_slug: string;
    ends_at: string;
    remaining_minutes: number;
    /** The campaign's tightest slack as of the last refresh, in minutes: the
     *  window left less the minutes still needed. Negative means a drop is
     *  already short; null when nothing is left to earn. */
    slack_minutes: number | null;
    /** The game's place in the priority list, counting from 1, or 0 when the
     *  list does not name the game. */
    priority_rank: number;
    /** The campaign being mined now. It is not always the first row: a refresh
     *  holds the current campaign until another can take over. */
    mining: boolean;
    /** The campaign a person picked, which outranks the ranking while it can
     *  still be earned. */
    manual: boolean;
}

export interface Status {
    state: string;
    detail: string;
    login: string;
    user_id: string;
    channel: Channel | null;
    campaign: Campaign | null;
    drop: Drop | null;
    /** The ranked preview the status poll carries, and how many campaigns the
     *  ranking holds in all. */
    queue: QueueEntry[];
    queue_total: number;
    /** Why the campaign being mined is not the first of the queue, when the
     *  last pick kept it: manual, no_channel, slack_margin or deadline. */
    hold_reason: string;
    stopped: boolean;
    running: boolean;
    signed_in: boolean;
    claimed_total: number;
    claimed_today: number;
    last_heartbeat: string;
    last_refresh: string;
    last_error: string;
    settings: Settings;
    channels: ChannelView[];
}

export interface Claim {
    drop_id: string;
    drop_name: string;
    game: string;
    game_slug: string;
    rewards: string;
    claimed_at: string;
    /** The image of the reward the claim names, joined from the inventory as
     *  the row is read. Empty when the inventory does not name that reward. */
    image_url?: string;
}

export interface AccountSummary {
    id: number;
    name: string;
    default: boolean;
    login: string;
    state: string;
    detail: string;
    running: boolean;
    stopped: boolean;
    game: string;
    game_slug: string;
    campaign: string;
    claimed_today: number;
    claimed_total: number;
}

export interface Account {
    id: number;
    name: string;
}

export interface LogEntry {
    id: number;
    time: string;
    level: string;
    message: string;
}

// withAccount scopes a call to the account the URL selected, so every page
// passes ?account= to the API without repeating it at each call site.
function withAccount(path: string): string {
    const account = currentAccount();
    if (!account) {
        return path;
    }

    const join = path.includes('?') ? '&' : '?';

    return `${path}${join}account=${encodeURIComponent(account)}`;
}

/** What a person reads when a request fails. The endpoint and the status stay
 * in the console and in the server's log, where they help; the sentence only
 * says what happened. */
export class RequestError extends Error {
    constructor(
        message: string,
        readonly status: number,
        readonly detail: string,
    ) {
        super(message);
    }
}

async function failure(path: string, response: Response): Promise<RequestError> {
    const detail = `${path}: HTTP ${response.status}`;
    let message = '';

    try {
        const body = (await response.json()) as { message?: string };
        message = body.message ?? '';
    } catch {
        /* a response without JSON says nothing useful */
    }

    console.error(detail);

    return new RequestError(message, response.status, detail);
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
    const headers = new Headers(init?.headers);
    headers.set('Accept', 'application/json');
    headers.set('Content-Type', 'application/json');
    headers.set('X-Requested-With', 'XMLHttpRequest');

    const response = await fetch(withAccount(path), {
        ...init,
        headers,
        credentials: 'same-origin',
    });

    if (!response.ok) {
        throw await failure(path, response);
    }

    return (await response.json()) as T;
}

export interface AccessToken {
    id: number;
    name: string;
    role: 'admin' | 'guest';
    created_at: string;
    last_used_at: string | null;
    /** The token's text, kept encrypted so it can be read again. Absent for a
     * token minted before the text was stored. */
    text?: string;
}

export const api = {
    signIn: (token: string, next: string) =>
        request<{ ok: boolean; next: string; role: string }>('/access', {
            method: 'POST',
            body: JSON.stringify({ token, next }),
        }),
    signOut: () => request<{ ok: boolean }>('/access/logout', { method: 'POST', body: JSON.stringify({}) }),
    tokens: () => request<{ tokens: AccessToken[]; enabled: boolean }>('/api/tokens'),
    createToken: (name: string, role: 'admin' | 'guest') =>
        request<{ token: AccessToken; text: string }>('/api/tokens', {
            method: 'POST',
            body: JSON.stringify({ name, role }),
        }),
    renameToken: (id: number, name: string) =>
        request<AccessToken>(`/api/tokens/${id}`, { method: 'PUT', body: JSON.stringify({ name }) }),
    // The row keeps its ID, name and role; only the text is replaced, so a
    // copy that went somewhere else stops working.
    regenerateToken: (id: number) =>
        request<{ token: AccessToken; text: string }>(`/api/tokens/${id}/regenerate`, {
            method: 'POST',
            body: JSON.stringify({}),
        }),
    revokeToken: (id: number) => request<{ ok: boolean }>(`/api/tokens/${id}`, { method: 'DELETE' }),
    status: () => request<Status>('/api/status'),
    accounts: () => request<{ accounts: AccountSummary[] }>('/api/accounts'),
    createAccount: (name: string) =>
        request<Account>('/api/accounts', { method: 'POST', body: JSON.stringify({ name }) }),
    renameAccount: (id: number, name: string) =>
        request<Account>(`/api/accounts/${id}`, { method: 'PUT', body: JSON.stringify({ name }) }),
    deleteAccount: (id: number) => request<{ ok: boolean }>(`/api/accounts/${id}`, { method: 'DELETE' }),
    campaigns: () => request<{ campaigns: CampaignView[]; updated_at: string }>('/api/campaigns'),
    claims: () => request<{ claims: Claim[] }>('/api/claims'),
    games: () =>
        request<{ games: (Game & { priority: boolean; excluded: boolean })[]; settings: Settings }>('/api/games'),
    channels: () => request<{ channels: ChannelView[] }>('/api/channels'),
    watchChannel: (id: string) =>
        request<{ ok: boolean; error?: string }>('/api/channels/watch', {
            method: 'POST',
            body: JSON.stringify({ id }),
        }),
    settings: () => request<Settings>('/api/settings'),
    // A partial write: the server merges it, so a page sends only the fields
    // it owns and never puts a stale copy of the others back.
    updateSettings: (settings: Partial<Settings>) =>
        request<Settings>('/api/settings', { method: 'PUT', body: JSON.stringify(settings) }),
    start: () => request<{ state: string }>('/api/miner/start', { method: 'POST' }),
    stop: () => request<{ state: string }>('/api/miner/stop', { method: 'POST' }),
    refresh: () => request<{ ok: boolean; error?: string }>('/api/miner/refresh', { method: 'POST' }),
    signInWithToken: (token: string) =>
        request<{ ok: boolean; login?: string; error?: string }>('/api/sign-in', {
            method: 'POST',
            body: JSON.stringify({ token }),
        }),
    logout: () => request<{ ok: boolean }>('/api/logout', { method: 'POST', body: JSON.stringify({}) }),
};
