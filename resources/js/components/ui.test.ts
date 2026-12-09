import { afterEach, describe, expect, it, vi } from 'vitest';

import { duration, elapsed, stamp } from './ui';
import { translate } from '../lang';

const t = (key: Parameters<typeof translate>[1], vars?: Record<string, string | number>) => translate('en', key, vars);

describe('duration', () => {
    it('reads in the units the language uses', () => {
        expect(duration(135, t)).toBe('2h 15m');
        expect(duration(59, t)).toBe('59m');
        expect(duration(60, t)).toBe('1h 0m');
        expect(duration(135, (key, vars) => translate('zh-CN', key, vars))).toBe('2 小时 15 分钟');
    });

    it('answers a minute for a value it cannot use', () => {
        expect(duration(0, t)).toBe('0m');
        expect(duration(-5, t)).toBe('0m');
        expect(duration(Number.NaN, t)).toBe('0m');
    });
});

describe('stamp', () => {
    it('draws a dash for a missing or impossible time', () => {
        expect(stamp(null)).toBe('—');
        expect(stamp('')).toBe('—');
        expect(stamp('not a date')).toBe('—');
        expect(stamp('0001-01-01T00:00:00Z')).toBe('—');
    });

    it('draws a date and a time', () => {
        expect(stamp('2026-12-09T12:30:00Z')).toMatch(/Dec/);
    });
});

describe('elapsed', () => {
    afterEach(() => {
        vi.useRealTimers();
    });

    it('says nothing about a time that never happened', () => {
        expect(elapsed(null, t)).toBe('');
        expect(elapsed('0001-01-01T00:00:00Z', t)).toBe('');
    });

    it('counts the minutes and then the hours since', () => {
        vi.useFakeTimers({ now: new Date('2026-12-09T12:00:00Z') });

        expect(elapsed('2026-12-09T11:59:30Z', t)).toBe('just now');
        expect(elapsed('2026-12-09T11:40:00Z', t)).toBe('20 min ago');
        expect(elapsed('2026-12-09T09:00:00Z', t)).toBe('3 h ago');
    });

    it('falls back to the date once a day has passed', () => {
        vi.useFakeTimers({ now: new Date('2026-12-09T12:00:00Z') });

        expect(elapsed('2026-12-01T12:00:00Z', t)).toMatch(/Dec/);
    });
});
