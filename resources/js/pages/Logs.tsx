import { useEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react';
import { SegmentedControl, SegmentedControlItem } from '@ui-sdk/react/segmented-control';
import { Switch, SwitchThumb } from '@ui-sdk/react/switch';
import { Button } from '@ui-sdk/react/button';

import { useT } from '../i18n';
import AppShell, { Card } from '../components/AppShell';
import { CopyButton } from '../components/CopyButton';
import {
    Empty,
    Icon,
    SearchField,
    cardHead,
    controlLabel,
    logText,
    secondaryButton,
    segmented,
    segmentedItem,
} from '../components/ui';
import { type LogEntry } from '../lib/api';
import { formatLogLines } from '../lib/logs';

interface Props {
    entries: LogEntry[];
    account: string;
}

/** Level color and weight, tuned for a light console. */
const levelTone: Record<string, string> = {
    ERROR: 'text-danger-ink',
    WARNING: 'text-warn-ink',
    CALL: 'text-ink-faint',
    INFO: 'text-ink-soft',
};

const levelLabel: Record<string, string> = {
    ERROR: 'ERR',
    WARNING: 'WRN',
    CALL: 'CALL',
    INFO: 'INFO',
};

export default function Logs({ entries: initial, account }: Props) {
    const [entries, setEntries] = useState<LogEntry[]>(initial);
    const [loaded, setLoaded] = useState(account);

    const [level, setLevel] = useState<'all' | 'warn' | 'error'>('all');
    const [query, setQuery] = useState('');
    const [follow, setFollow] = useState(true);
    // A message that fits its line is the common case, and 200 of them that wrap
    // into three lines each are the page a phone cannot read. One line answers
    // most questions; the ones it cannot are one tap away.
    const [open, setOpen] = useState<ReadonlySet<number>>(new Set());
    const toggleOpen = (id: number) =>
        setOpen((current) => {
            const next = new Set(current);

            if (next.has(id)) {
                next.delete(id);
            } else {
                next.add(id);
            }

            return next;
        });
    // The page arrives with lines from the server, so it starts live: a slow
    // first connect must not flash "reconnecting" over a list that is there.
    const [connected, setConnected] = useState(true);
    const scroller = useRef<HTMLDivElement>(null);
    const t = useT();

    // Switching the account loads another list: an Inertia visit keeps this
    // component, so the lines follow the props instead of the old account.
    if (account !== loaded) {
        setLoaded(account);
        setEntries(initial);
    }

    useEffect(() => {
        // The server resolved the account and loaded the lines, so the stream
        // continues exactly where they stop. Nothing is fetched again here.
        const after = initial.at(-1)?.id ?? 0;
        const source = new EventSource(`/api/logs/stream?after=${after}&account=${encodeURIComponent(account)}`);

        let pending: LogEntry[] = [];
        let flush: ReturnType<typeof setTimeout> | null = null;
        let down: ReturnType<typeof setTimeout> | null = null;

        // A reconnect replays what the buffer holds, so frames arrive in a
        // burst: append them in one render instead of one render per line.
        const flushPending = () => {
            flush = null;
            if (pending.length === 0) {
                return;
            }

            const batch = pending;
            pending = [];
            setEntries((current) => {
                const seen = new Set(current.map((entry) => entry.id));
                const next = batch.filter((entry) => !seen.has(entry.id));

                return next.length === 0 ? current : [...current, ...next].slice(-400);
            });
        };

        source.onopen = () => {
            if (down) {
                clearTimeout(down);
                down = null;
            }

            setConnected(true);
        };

        // The browser retries by itself within a second or so. Waiting before
        // the label changes keeps a blip from looking like a disconnect.
        source.onerror = () => {
            down ??= setTimeout(() => setConnected(false), 2000);
        };

        source.onmessage = (event) => {
            try {
                pending.push(JSON.parse(event.data) as LogEntry);
            } catch {
                return;
            }

            flush ??= setTimeout(flushPending, 150);
        };

        return () => {
            source.close();
            if (flush) {
                clearTimeout(flush);
            }
            if (down) {
                clearTimeout(down);
            }
        };
    }, [initial, account]);

    const visible = useMemo(() => {
        const needle = query.trim().toLowerCase();

        return entries.filter((entry) => {
            if (level === 'error' && entry.level !== 'ERROR') {
                return false;
            }

            if (level === 'warn' && entry.level !== 'ERROR' && entry.level !== 'WARNING') {
                return false;
            }

            return needle === '' || entry.message.toLowerCase().includes(needle);
        });
    }, [entries, level, query]);

    useEffect(() => {
        if (follow && scroller.current) {
            scroller.current.scrollTop = scroller.current.scrollHeight;
        }
    }, [visible, follow]);

    // What the copy button hands over: the lines on screen, never the ones the
    // filter holds back.
    const copyText = formatLogLines(visible);

    return (
        <AppShell title={t('logs.title')}>
            <Card>
                {/* Two rows on a phone: the state and the two controls that
                    change nothing about the filter, then the filter and the
                    search. Wrapped into one block they took half the screen
                    before the first line of output. */}
                <div className={`space-y-3 ${cardHead}`}>
                    {/* The state and the controls share a line only when the line
                        holds both: at the narrowest phone the state read `live ·
                        4/4` squeezed to a few pixels, so the controls drop under
                        it instead. */}
                    <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
                        <p className="flex min-w-0 items-center gap-2 text-xs text-ink-soft tabular-nums">
                            <span
                                className={`size-1.5 shrink-0 rounded-full ${connected ? 'bg-success' : 'bg-muted-dot'}`}
                                aria-hidden
                            />
                            <span className="truncate">
                                {connected ? t('logs.live') : t('logs.reconnecting')} ·{' '}
                                {t('logs.lines', { shown: visible.length, total: entries.length })}
                            </span>
                        </p>

                        <div className="ml-auto flex shrink-0 items-center gap-2">
                            <label className={controlLabel}>
                                <Switch
                                    checked={follow}
                                    onCheckedChange={setFollow}
                                    className="inline-flex h-5 w-9 items-center rounded-full bg-muted-dot px-0.5 transition-colors data-checked:bg-accent"
                                >
                                    <SwitchThumb className="size-4 rounded-full bg-surface shadow-xs transition-transform data-checked:translate-x-4" />
                                </Switch>
                                {t('logs.follow')}
                            </label>
                            <CopyButton
                                text={copyText}
                                label={t('logs.copy')}
                                copiedLabel={t('common.copied')}
                                failedLabel={t('common.copyFailed')}
                                title={t('logs.copy')}
                                disabled={visible.length === 0}
                                hideLabelOnPhone
                            />
                            <Button
                                className={secondaryButton}
                                onClick={() => setEntries([])}
                                aria-label={t('logs.clear')}
                                title={t('logs.clear')}
                            >
                                <Icon name="trash" className="size-3.5" />
                                <span className="ml-1.5 hidden sm:inline">{t('logs.clear')}</span>
                            </Button>
                        </div>
                    </div>

                    <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
                        <SegmentedControl
                            value={level}
                            onValueChange={(value) => setLevel((value as 'all' | 'warn' | 'error') ?? 'all')}
                            className={`sm:w-auto ${segmented}`}
                            aria-label={t('logs.title')}
                        >
                            {(
                                [
                                    { value: 'all', label: t('logs.all') },
                                    { value: 'warn', label: t('logs.warnings') },
                                    { value: 'error', label: t('logs.errors') },
                                ] as const
                            ).map((item) => (
                                <SegmentedControlItem key={item.value} value={item.value} className={segmentedItem}>
                                    {item.label}
                                </SegmentedControlItem>
                            ))}
                        </SegmentedControl>

                        <SearchField
                            value={query}
                            onChange={setQuery}
                            label={t('logs.search')}
                            size="compact"
                            className="w-full sm:ml-auto sm:w-56"
                        />
                    </div>
                </div>

                <div
                    ref={scroller}
                    className={`h-[60vh] overflow-y-auto overscroll-contain bg-surface px-6 py-3 ${logText}`}
                >
                    {visible.length === 0 ? (
                        <Empty icon="logs" title={t('logs.emptyFiltered')} />
                    ) : (
                        // On a phone the stamp and the level take half the row,
                        // so the message wraps into a narrow column. The two of
                        // them move onto a line of their own and the message gets
                        // the full width. Only a line that ends in an ellipsis
                        // opens on a press; a search opens every line, because the
                        // words that matched may be the ones the line ends before.
                        visible.map((entry) => (
                            <LogLine
                                key={entry.id}
                                entry={entry}
                                expanded={open.has(entry.id) || query.trim() !== ''}
                                forced={query.trim() !== ''}
                                onToggle={toggleOpen}
                            />
                        ))
                    )}
                </div>
            </Card>
        </AppShell>
    );
}

/**
 * One log line. The text stays selectable, so a person can copy a line by
 * hand; only a line whose message is actually cut off at its ellipsis takes a
 * press to open, and the press that ends a text selection is ignored.
 */
function LogLine({
    entry,
    expanded,
    forced,
    onToggle,
}: {
    entry: LogEntry;
    /** The message is wrapped out to its whole length. */
    expanded: boolean;
    /** A search has opened every line, so this one has nothing to fold. */
    forced: boolean;
    onToggle: (id: number) => void;
}) {
    const message = useRef<HTMLSpanElement>(null);
    const [clipped, setClipped] = useState(false);

    // Measure only while the line is drawn as one truncated row: an open line
    // wraps and no longer overflows, so measuring it then would forget that it
    // still has a closed form to return to.
    useEffect(() => {
        if (expanded || forced) {
            return;
        }

        const node = message.current;
        if (!node) {
            return;
        }

        let alive = true;
        const measure = () => {
            if (alive) {
                setClipped(node.scrollWidth > node.clientWidth + 1);
            }
        };

        measure();

        const observer = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(measure);
        observer?.observe(node);
        window.addEventListener('resize', measure);
        // The web font arrives after the first paint and changes the widths.
        void document.fonts?.ready.then(measure);

        return () => {
            alive = false;
            observer?.disconnect();
            window.removeEventListener('resize', measure);
        };
    }, [expanded, forced, entry.message]);

    const interactive = clipped && !forced;

    const toggle = () => {
        // Dragging over the text is how a person copies it; the click that ends
        // the drag must not fold the line instead.
        if ((window.getSelection()?.toString() ?? '') !== '') {
            return;
        }

        onToggle(entry.id);
    };

    const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
        if (!interactive || (event.key !== 'Enter' && event.key !== ' ')) {
            return;
        }

        event.preventDefault();
        onToggle(entry.id);
    };

    const look =
        'flex w-full flex-col gap-y-0.5 border-b border-line-soft/60 py-1 text-left whitespace-pre-wrap select-text last:border-b-0 sm:flex-row sm:gap-x-3';
    const line = (
        <>
            <span className="flex shrink-0 items-center gap-2 sm:contents">
                <span className="text-ink-faint tabular-nums">{new Date(entry.time).toLocaleTimeString()}</span>
                <span
                    title={entry.level}
                    className={`w-9 shrink-0 truncate font-medium ${levelTone[entry.level] ?? 'text-ink-soft'}`}
                >
                    {levelLabel[entry.level] ?? entry.level}
                </span>
            </span>
            <span ref={message} className={`min-w-0 text-ink sm:flex-1 ${expanded ? 'break-words' : 'truncate'}`}>
                {entry.message}
            </span>
        </>
    );

    if (!interactive) {
        return <div className={look}>{line}</div>;
    }

    return (
        <div
            /* oxlint-disable-next-line jsx-a11y/prefer-tag-over-role --
               a button element makes its text unselectable, and selecting a
               line to copy it is half of why the line stays plain text. */
            role="button"
            tabIndex={0}
            aria-expanded={expanded}
            onClick={toggle}
            onKeyDown={onKeyDown}
            className={`${look} cursor-pointer transition-colors hover:bg-canvas/60`}
        >
            {line}
        </div>
    );
}
