// What the dashboard prints about the miner's state and its tracked channels.
// The status carries a state code and a detail phrase; a fixed phrase is shown
// in the reader's language, and a phrase this version does not know is an
// error message and stays as the server wrote it.

import type { Translate } from '../i18n';
import type { MessageKey } from '../lang';
import type { Status } from './api';
import { parseStamp } from './time';

// statusDetails maps the fixed detail phrases the server sends to message keys.
// A phrase that names a game or a channel is matched by its beginning instead,
// and the name that follows the prefix fills the message.
const statusDetails: Record<string, MessageKey> = {
    ready: 'status.ready',
    starting: 'dashboard.starting',
    'fetching campaigns': 'status.fetching',
    'no campaign available': 'dashboard.queueEmpty',
    'no live channel found': 'dashboard.noLiveChannel',
    'waiting for a sign-in': 'status.waitingSignIn',
    'no Twitch token stored; sign in first': 'status.noToken',
    'Twitch rejected the token; sign in again': 'status.rejectedToken',
};

const statusDetailPrefixes: [string, MessageKey][] = [
    ['working on ', 'status.workingOn'],
    ['watching ', 'status.watching'],
];

/** statusLine is the line beside the state chip when no channel is watched: a
 *  fixed phrase in the reader's language, the error text the server wrote, or
 *  nothing when the chip says it all, so the page falls back to the account. */
export function statusLine(status: Status, t: Translate): string {
    const detail = status.detail ?? '';

    // The stopped chip already says stopped; the line falls back to the
    // signed-in account.
    if (detail === '' || detail === 'stopped') {
        return '';
    }

    const key = statusDetails[detail];
    if (key) {
        return t(key);
    }

    for (const [prefix, key] of statusDetailPrefixes) {
        if (detail.startsWith(prefix)) {
            return t(key, { name: detail.slice(prefix.length) });
        }
    }

    return detail;
}

/** channelsEmptyKey names why the tracked-channel card has no rows: the
 *  account is signed out, has not refreshed yet, has nothing to earn, or has
 *  earnable campaigns whose channels are all offline. */
export function channelsEmptyKey(status: Status): MessageKey {
    if (status.state === 'logged_out') {
        return 'dashboard.noAccount';
    }

    if (!parseStamp(status.last_refresh)) {
        return 'dashboard.noChannels';
    }

    if ((status.queue_total ?? 0) === 0) {
        return 'dashboard.queueEmpty';
    }

    return 'dashboard.noLiveChannel';
}
