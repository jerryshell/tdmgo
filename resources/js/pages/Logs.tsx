import { usePage } from '@inertiajs/react';
import { useEffect, useMemo, useRef, useState } from 'react';
import { SegmentedControl, SegmentedControlItem } from '@ui-sdk/react/segmented-control';
import { Switch, SwitchThumb } from '@ui-sdk/react/switch';
import { Button } from '@ui-sdk/react/button';

import { useT } from '../i18n';
import AppShell, { Card, accountId } from '../components/AppShell';
import { Icon, SearchField, cardHead, controlLabel, secondaryButton, segmented, segmentedItem } from '../components/ui';
import { currentAccount } from '../lib/account';
import { api, type AccountSummary, type LogEntry } from '../lib/api';

interface SharedProps {
    accounts: AccountSummary[];
}

interface Props {
    entries: LogEntry[];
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

export default function Logs({ entries: initial }: Props) {
    const { accounts } = usePage().props as unknown as SharedProps;
    const [entries, setEntries] = useState<LogEntry[]>(initial);
    const [level, setLevel] = useState<'all' | 'warn' | 'error'>('all');
    const [query, setQuery] = useState('');
    const [follow, setFollow] = useState(true);
    const [connected, setConnected] = useState(false);
    const scroller = useRef<HTMLDivElement>(null);
    const t = useT();

    useEffect(() => {
        let source: EventSource | null = null;
        let closed = false;

        const start = async () => {
            // Load what the ring buffer holds, then stream what comes after.
            try {
                const loaded = await api.logs(0);
                if (!closed) {
                    setEntries(loaded.entries);
                }
            } catch {
                /* the stream still works when the first load fails */
            }

            const lastID = (await api.logs(0).catch(() => ({ entries: [] as LogEntry[] }))).entries.at(-1)?.id ?? 0;

            // The stream follows the account the page is scoped to, so the
            // lines always come from the account the switcher shows.
            const account = currentAccount() ?? accountId(accounts);
            source = new EventSource(`/api/logs/stream?after=${lastID}&account=${encodeURIComponent(account)}`);

            source.onopen = () => setConnected(true);
            source.onerror = () => setConnected(false);
            source.onmessage = (event) => {
                try {
                    const entry = JSON.parse(event.data) as LogEntry;
                    setEntries((current) =>
                        (current.some((item) => item.id === entry.id) ? current : [...current, entry]).slice(-400),
                    );
                } catch {
                    /* ignore a malformed frame */
                }
            };
        };

        void start();

        return () => {
            closed = true;
            source?.close();
        };
    }, []);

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

    return (
        <AppShell title={t('logs.title')}>
            <Card className="overflow-hidden">
                <div className={`flex flex-wrap items-center gap-3 ${cardHead}`}>
                    <p className="flex items-center gap-2 text-xs text-ink-soft tabular-nums">
                        <span
                            className={`size-1.5 rounded-full ${connected ? 'bg-success' : 'bg-stone-300'}`}
                            aria-hidden
                        />
                        {connected ? t('logs.live') : t('logs.reconnecting')} ·{' '}
                        {t('logs.lines', { shown: visible.length, total: entries.length })}
                    </p>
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
                            className="w-full sm:w-56"
                        />
                    </div>

                    <div className="ml-auto flex flex-wrap items-center gap-3">
                        <label className={controlLabel}>
                            <Switch
                                checked={follow}
                                onCheckedChange={setFollow}
                                className="inline-flex h-5 w-9 items-center rounded-full bg-stone-300 px-0.5 transition-colors data-checked:bg-accent"
                            >
                                <SwitchThumb className="size-4 rounded-full bg-white shadow-xs transition-transform data-checked:translate-x-4" />
                            </Switch>
                            {t('logs.follow')}
                        </label>
                        <Button className={secondaryButton} onClick={() => setEntries([])}>
                            <Icon name="trash" className="mr-1.5 inline size-3.5 align-[-2px]" />
                            {t('logs.clear')}
                        </Button>
                    </div>
                </div>

                <div
                    ref={scroller}
                    className="h-[60vh] overflow-y-auto overscroll-contain bg-surface px-6 py-3 font-mono text-[12px] leading-relaxed"
                >
                    {visible.length === 0 ? (
                        <p className="text-ink-faint">{t('logs.emptyFiltered')}</p>
                    ) : (
                        visible.map((entry) => (
                            <div
                                key={entry.id}
                                className="flex gap-3 border-b border-line-soft/60 py-1 whitespace-pre-wrap last:border-b-0"
                            >
                                <span className="shrink-0 text-ink-faint tabular-nums">
                                    {new Date(entry.time).toLocaleTimeString()}
                                </span>
                                <span
                                    className={`w-9 shrink-0 font-medium ${levelTone[entry.level] ?? 'text-ink-soft'}`}
                                >
                                    {levelLabel[entry.level] ?? entry.level}
                                </span>
                                <span className="min-w-0 break-words text-ink">{entry.message}</span>
                            </div>
                        ))
                    )}
                </div>
            </Card>
        </AppShell>
    );
}
