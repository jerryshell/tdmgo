import { describe, expect, it } from 'vitest';

import type { Translate } from '../i18n';
import { translate } from '../lang';
import type { Status } from './api';
import { channelsEmptyKey, statusLine } from './statusView';

const english: Translate = (key, vars) => translate('en', key, vars);
const chinese: Translate = (key, vars) => translate('zh-CN', key, vars);

const base: Status = {
    state: 'idle',
    detail: 'ready',
    login: '',
    user_id: '',
    channel: null,
    campaign: null,
    drop: null,
    queue: [],
    queue_total: 0,
    hold_reason: '',
    stopped: false,
    running: true,
    signed_in: true,
    claimed_total: 0,
    claimed_today: 0,
    last_heartbeat: '',
    last_refresh: '',
    last_error: '',
    settings: {
        priority_mode: 'ending_soonest',
        priority_only: false,
        priority: [],
        exclude: [],
        enable_badges_emotes: false,
        available_drops_check: false,
        language: 'en',
        proxy: '',
        connection_quality: 0,
        refresh_interval: 60,
    },
    channels: [],
};

const status = (patch: Partial<Status>): Status => ({ ...base, ...patch });

describe('statusLine', () => {
    it('says a fixed detail in the reader’s language', () => {
        expect(statusLine(status({ detail: 'ready' }), chinese)).toBe('准备就绪');
        expect(statusLine(status({ detail: 'starting' }), chinese)).toBe('启动中…');
        expect(statusLine(status({ detail: 'fetching campaigns' }), chinese)).toBe('正在拉取活动');
        expect(statusLine(status({ detail: 'no campaign available' }), chinese)).toBe('当前没有可挂机的活动。');
        expect(statusLine(status({ detail: 'no live channel found' }), english)).toBe(
            'No live channel can earn a campaign right now.',
        );
        expect(statusLine(status({ detail: 'no live channel found' }), chinese)).toBe('当前没有可挂机的直播频道。');
        expect(statusLine(status({ detail: 'waiting for a sign-in' }), chinese)).toBe('等待登录');
        expect(statusLine(status({ detail: 'no Twitch token stored; sign in first' }), chinese)).toBe(
            '还没有保存 Twitch 令牌，请先登录。',
        );
        expect(statusLine(status({ detail: 'Twitch rejected the token; sign in again' }), chinese)).toBe(
            'Twitch 拒绝了这个令牌，请重新登录。',
        );
    });

    it('fills the name a detail carries', () => {
        expect(statusLine(status({ detail: 'working on World of Tanks' }), chinese)).toBe('正在挂机 World of Tanks');
        expect(statusLine(status({ detail: 'watching SomeChannel' }), english)).toBe('Watching SomeChannel');
    });

    it('keeps an error message as the server wrote it', () => {
        expect(statusLine(status({ state: 'error', detail: 'login failed: HTTP 500' }), chinese)).toBe(
            'login failed: HTTP 500',
        );
    });

    it('says nothing when the state chip already says it', () => {
        expect(statusLine(status({ state: 'stopped', detail: 'stopped' }), chinese)).toBe('');
        expect(statusLine(status({ detail: '' }), chinese)).toBe('');
    });
});

describe('channelsEmptyKey', () => {
    it('names the signed-out account first', () => {
        expect(
            channelsEmptyKey(status({ state: 'logged_out', last_refresh: '2026-12-28T03:29:04Z', queue_total: 8 })),
        ).toBe('dashboard.noAccount');
    });

    it('asks for a refresh only before the first one', () => {
        expect(channelsEmptyKey(status({ last_refresh: '' }))).toBe('dashboard.noChannels');
        expect(channelsEmptyKey(status({ last_refresh: '0001-01-01T00:00:00Z' }))).toBe('dashboard.noChannels');
    });

    it('says there is nothing to earn when the ranking is empty', () => {
        expect(channelsEmptyKey(status({ last_refresh: '2026-12-28T03:29:04Z', queue_total: 0 }))).toBe(
            'dashboard.queueEmpty',
        );
    });

    it('says no channel is live when campaigns wait for one', () => {
        expect(channelsEmptyKey(status({ last_refresh: '2026-12-28T03:29:04Z', queue_total: 8 }))).toBe(
            'dashboard.noLiveChannel',
        );
    });
});
