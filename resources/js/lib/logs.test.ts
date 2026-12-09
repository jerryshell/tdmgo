import { describe, expect, it } from 'vitest';

import { formatLogLines } from './logs';
import { type LogEntry } from './api';

/** The stamp the list draws, read the same way the helper reads it, so the test
 *  does not depend on the machine's time zone or locale. */
const at = (time: string) => new Date(time).toLocaleTimeString();

const line = (id: number, time: string, level: string, message: string): LogEntry => ({
    id,
    time,
    level,
    message,
});

describe('formatLogLines', () => {
    it('answers an empty string when nothing is on screen', () => {
        expect(formatLogLines([])).toBe('');
    });

    it('writes the whole level name, not the tag the page draws', () => {
        expect(formatLogLines([line(1, '2026-12-09T10:00:00Z', 'WARNING', 'drop overran its minutes')])).toBe(
            `${at('2026-12-09T10:00:00Z')} WARNING drop overran its minutes`,
        );
        expect(formatLogLines([line(2, '2026-12-09T10:00:01Z', 'ERROR', 'claim refused')])).not.toContain('ERR ');
    });

    it('keeps the oldest line first', () => {
        const text = formatLogLines([
            line(1, '2026-12-09T10:00:00Z', 'INFO', 'first'),
            line(2, '2026-12-09T10:00:01Z', 'CALL', 'second'),
            line(3, '2026-12-09T10:00:02Z', 'INFO', 'third'),
        ]);

        expect(text.split('\n').map((row) => row.split(' ').at(-1))).toEqual(['first', 'second', 'third']);
    });

    it('ends on the last line, with no trailing newline', () => {
        const text = formatLogLines([
            line(1, '2026-12-09T10:00:00Z', 'INFO', 'first'),
            line(2, '2026-12-09T10:00:01Z', 'INFO', 'second'),
        ]);

        expect(text.endsWith('\n')).toBe(false);
        expect(text.split('\n')).toHaveLength(2);
    });
});
