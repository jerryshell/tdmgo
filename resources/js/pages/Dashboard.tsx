import { router, usePage } from '@inertiajs/react';
import { useEffect, useRef, useState } from 'react';

import AppShell, { Card } from '../components/AppShell';
import DropProgress from '../components/DropProgress';
import {
    ActionButton,
    SkeletonRows,
    Icon,
    Notice,
    Section,
    StateChip,
    cardHead,
    cardRowTight,
    Badge,
    duration,
    pageStack,
    stamp,
    useSectionLabel,
} from '../components/ui';
import { useT } from '../i18n';
import { useAccess } from '../lib/access';
import { api, type AccountSummary, type Claim, type Game, type Status } from '../lib/api';

interface Props {
    status: Status;
}

/** Shared props the overview strip reads. */
interface SharedProps {
    accounts: AccountSummary[];
}

/** The number of game chips the card shows before it asks to be opened. The
 *  list runs to a hundred names on a real account, and a card that tall pushes
 *  everything under it off the screen. */
const GAMES_PREVIEW = 24;

/** The channels the card lists before it asks to be opened. A full set runs to
 *  a hundred, and the list would otherwise stand head and shoulders over the
 *  column beside it. */
const CHANNELS_PREVIEW = 8;

/** What the page needs from Twitch, in the order it arrives. The games list and
 *  the claims do not change with every beat, so they are fetched once and on a
 *  claim, never on the five-second poll. */
export default function Dashboard({ status: initial }: Props) {
    const { accounts } = usePage().props as unknown as SharedProps;
    const [status, setStatus] = useState<Status>(initial);
    const [games, setGames] = useState<Game[] | null>(null);
    const [gamesOpen, setGamesOpen] = useState(false);
    const [channelsOpen, setChannelsOpen] = useState(false);
    const [claims, setClaims] = useState<Claim[]>([]);
    const [claimsLoaded, setClaimsLoaded] = useState(false);
    const [error, setError] = useState('');
    const t = useT();
    const { canWrite } = useAccess();
    const sectionLabel = useSectionLabel();

    // A poll and a pressed button can answer out of order. The newest request
    // owns the screen, so an older snapshot never paints over a newer one.
    const snapshot = useRef(0);

    useEffect(() => {
        let alive = true;

        api.games()
            .then(({ games: known }) => {
                if (alive) {
                    setGames(known);
                }
            })
            .catch(() => {
                /* the block stays out of the page rather than claiming none */
            });

        return () => {
            alive = false;
        };
    }, []);

    useEffect(() => {
        let alive = true;

        // Claims change when a drop completes, so the list follows the counter
        // instead of polling on its own. A refused request keeps the rows on
        // screen: the count did not change, the request did.
        api.claims()
            .then(({ claims: recent }) => {
                if (alive) {
                    setClaims(recent.slice(0, 5));
                }
            })
            .catch(() => {
                /* the rows that are already there are still true */
            })
            .finally(() => {
                if (alive) {
                    setClaimsLoaded(true);
                }
            });

        return () => {
            alive = false;
        };
    }, [status.claimed_total]);

    useEffect(() => {
        let alive = true;

        const load = async () => {
            const mine = ++snapshot.current;

            try {
                const next = await api.status();
                if (alive && mine === snapshot.current) {
                    setStatus(next);
                }
            } catch {
                /* a failed poll keeps the last good state on screen */
            }
        };

        const timer = window.setInterval(load, 5000);

        return () => {
            alive = false;
            window.clearInterval(timer);
        };
    }, []);

    // The button that was pressed owns the wait, so no page-wide busy flag is
    // needed: its own pending state dims it and blocks a second press.
    const act = async (run: () => Promise<unknown>) => {
        setError('');

        try {
            await run();

            // The press outranks a poll that started before it.
            const mine = ++snapshot.current;
            const next = await api.status();
            if (mine === snapshot.current) {
                setStatus(next);
            }
        } catch (problem) {
            setError(problem instanceof Error && problem.message !== '' ? problem.message : t('dashboard.noAccount'));
        }
    };

    const switchTo = (id: string) =>
        act(async () => {
            const result = await api.watchChannel(id);
            if (!result.ok) {
                throw new Error(result.error ?? t('dashboard.switchFailed'));
            }
        });

    const watching = status.channel;
    const campaign = status.campaign;
    const drop = status.drop;
    const channels = status.channels ?? [];

    // One campaign can carry several drops, and the engine works one of them.
    // The page shows the whole list, so the same drop is never drawn twice.
    const drops = campaign?.drops ?? [];
    const earned = drops.filter((item) => item.claimed).length;
    const minutesLeft = drops.reduce((sum, item) => sum + Math.max(0, item.required_minutes - item.current_minutes), 0);

    return (
        <AppShell title={t('dashboard.title')}>
            <div className={pageStack}>
                {error ? <Notice tone="error">{error}</Notice> : null}

                {/* What the miner is doing right now, and the one control that
                    changes it. The block is a status line, not a dashboard: the
                    data it summarises has a card of its own below. */}
                <Card className={cardHead}>
                    <div className="flex flex-wrap items-center justify-between gap-3">
                        <div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1">
                            <StateChip state={status.state} />
                            <p className="min-w-0 truncate text-[13px] text-ink-soft">
                                {watching
                                    ? t('dashboard.watchingChannel', { name: watching.display_name })
                                    : status.detail ||
                                      (status.login
                                          ? t('settings.signedInAs', { login: status.login })
                                          : t('dashboard.noAccount'))}
                            </p>
                            {status.last_heartbeat ? (
                                <span className="text-xs text-ink-faint tabular-nums">
                                    {t('dashboard.lastHeartbeat')}: {stamp(status.last_heartbeat)}
                                </span>
                            ) : null}
                        </div>

                        <div className="flex shrink-0 flex-wrap gap-2">
                            {/* One control for one decision: the miner is
                                running or stopped, and the button says which
                                way it goes. A stopped account stays stopped
                                after a restart. */}
                            <ActionButton
                                variant={status.stopped ? 'primary' : 'secondary'}
                                icon={status.stopped ? 'play' : 'pause'}
                                label={status.stopped ? t('dashboard.startMining') : t('dashboard.stopMining')}
                                busyLabel={status.stopped ? t('dashboard.starting') : t('dashboard.stopping')}
                                title={
                                    canWrite
                                        ? status.stopped
                                            ? t('dashboard.startHint')
                                            : t('dashboard.stopHint')
                                        : t('common.readOnly')
                                }
                                disabled={!canWrite}
                                focusableWhenDisabled
                                onClick={() => act(status.stopped ? api.start : api.stop)}
                            />
                            <ActionButton
                                icon="refresh"
                                label={t('dashboard.reload')}
                                busyLabel={t('dashboard.reloading')}
                                title={canWrite ? t('dashboard.reloadHint') : t('common.readOnly')}
                                disabled={!canWrite}
                                focusableWhenDisabled
                                onClick={() => act(api.refresh)}
                            />
                        </div>
                    </div>
                </Card>

                {/* The analysis line is the reason for the error state, so it is
                    shown while the miner is in it. One failed beat recovers by
                    itself, and a banner that outlives the failure reports one
                    that is over. */}
                {status.state === 'error' && status.last_error ? (
                    <Notice tone="error">
                        {t('common.lastError')}: {status.last_error}
                    </Notice>
                ) : null}

                {accounts.length > 1 ? (
                    <Section title={t('dashboard.overview')}>
                        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
                            {accounts.map((account) => {
                                const active = String(account.id) === accountIdOf(accounts);

                                return (
                                    <button
                                        key={account.id}
                                        onClick={() => {
                                            router.visit(`/?account=${account.id}`);
                                        }}
                                        className={`rounded-xl border p-5 text-left transition-colors ${
                                            active
                                                ? 'border-accent/40 bg-accent-soft/60'
                                                : 'border-line bg-surface hover:border-stone-300'
                                        }`}
                                    >
                                        <div className="flex items-center justify-between gap-2">
                                            <p className="truncate text-sm font-medium">{account.name}</p>
                                            <StateChip state={account.state} />
                                        </div>
                                        <p className="mt-2 truncate text-[13px] text-ink-soft">
                                            {account.game || account.campaign || t('common.none')}
                                        </p>
                                        <p className="mt-1 text-xs text-ink-faint tabular-nums">
                                            {t('dashboard.claimedToday')}: {account.claimed_today}
                                        </p>
                                    </button>
                                );
                            })}
                        </div>
                    </Section>
                ) : null}

                {/* The campaign the miner is earning, with every drop it holds.
                    This is the one place a drop's minutes appear: the status
                    line above says what is watched, not how far it got. */}
                <Section
                    title={t('dashboard.currentCampaign')}
                    aside={
                        campaign ? (
                            <span className="text-xs text-ink-faint tabular-nums">
                                {t('common.toWatch', { time: duration(minutesLeft, t) })}
                            </span>
                        ) : null
                    }
                >
                    <Card>
                        {campaign ? (
                            <>
                                <div className={`flex items-start gap-4 ${cardHead}`}>
                                    {campaign.game?.box_art_url ? (
                                        <img
                                            src={campaign.game.box_art_url}
                                            alt=""
                                            className="h-16 w-12 shrink-0 rounded-md object-cover"
                                        />
                                    ) : null}
                                    <div className="min-w-0 flex-1">
                                        <p className="truncate text-[15px] leading-snug font-medium text-ink">
                                            {campaign.name}
                                        </p>
                                        <p className="truncate text-[13px] text-ink-soft">{campaign.game?.name}</p>
                                        <p className="mt-0.5 text-xs text-ink-faint tabular-nums">
                                            {t('inventory.ends', { time: stamp(campaign.ends_at) })}
                                        </p>
                                    </div>
                                    <span className="shrink-0 text-xs text-ink-faint tabular-nums">
                                        {t('inventory.drops', { claimed: earned, total: drops.length })}
                                    </span>
                                </div>

                                <ul className="divide-y divide-line-soft">
                                    {drops.map((item) => {
                                        const current = item.id === drop?.id;

                                        return (
                                            <li
                                                key={item.id}
                                                className={`flex items-start gap-3 ${cardRowTight} ${
                                                    current ? 'bg-accent-soft/40' : ''
                                                }`}
                                            >
                                                <div className="min-w-0 flex-1">
                                                    <div className="mb-1.5 flex items-baseline gap-2">
                                                        <p
                                                            className={`min-w-0 truncate text-[13px] ${
                                                                current ? 'font-medium text-ink' : 'text-ink-soft'
                                                            }`}
                                                        >
                                                            {item.name ||
                                                                item.benefits.map((benefit) => benefit.name).join(', ')}
                                                        </p>
                                                        {current ? (
                                                            <Badge tone="accent">{t('dashboard.mining')}</Badge>
                                                        ) : null}
                                                    </div>
                                                    <DropProgress
                                                        current={item.current_minutes}
                                                        required={item.required_minutes}
                                                        claimed={item.claimed}
                                                        compact
                                                    />
                                                </div>
                                            </li>
                                        );
                                    })}
                                </ul>
                            </>
                        ) : (
                            <p className="p-6 text-sm text-ink-soft">{t('dashboard.noCampaign')}</p>
                        )}
                    </Card>
                </Section>

                <div className="grid grid-cols-1 gap-8 lg:grid-cols-2">
                    <Section
                        className="min-w-0"
                        title={t('dashboard.channels')}
                        aside={<span className="text-xs text-ink-faint tabular-nums">{channels.length}</span>}
                    >
                        <Card>
                            {channels.length === 0 ? (
                                <p className="p-6 text-sm text-ink-soft">{t('dashboard.noChannels')}</p>
                            ) : (
                                <ul className="divide-y divide-line-soft">
                                    {(channelsOpen ? channels : channels.slice(0, CHANNELS_PREVIEW)).map((channel) => (
                                        <li
                                            key={channel.id}
                                            className={`flex items-center justify-between gap-3 ${cardRowTight} first:rounded-t-2xl last:rounded-b-2xl`}
                                        >
                                            <div className="min-w-0">
                                                <div className="flex items-center gap-2">
                                                    <span
                                                        className={`size-1.5 shrink-0 rounded-full ${channel.online ? 'bg-success' : 'bg-stone-300'}`}
                                                        aria-hidden
                                                    />
                                                    <p className="truncate text-sm font-medium">
                                                        {channel.display_name}
                                                    </p>
                                                    {channel.acl ? (
                                                        <Badge tone="accent">{t('dashboard.acl')}</Badge>
                                                    ) : null}
                                                </div>
                                                <p className="mt-0.5 truncate text-xs text-ink-faint tabular-nums">
                                                    {channel.game?.name || t('dashboard.unknownGame')} ·{' '}
                                                    {t('dashboard.viewers', { count: channel.viewers })}
                                                </p>
                                            </div>

                                            {channel.watching ? (
                                                <Badge tone="success">{t('dashboard.watchingBadge')}</Badge>
                                            ) : (
                                                <ActionButton
                                                    className="shrink-0 px-2.5 py-1 text-xs"
                                                    icon="swap"
                                                    label={t('dashboard.switch')}
                                                    busyLabel={t('dashboard.switching')}
                                                    disabled={!channel.online || !canWrite}
                                                    title={canWrite ? undefined : t('common.readOnly')}
                                                    focusableWhenDisabled
                                                    onClick={() => switchTo(channel.id)}
                                                />
                                            )}
                                        </li>
                                    ))}
                                </ul>
                            )}
                            {channels.length > CHANNELS_PREVIEW ? (
                                <button
                                    type="button"
                                    onClick={() => setChannelsOpen(!channelsOpen)}
                                    className="inline-flex items-center px-6 pb-5 text-xs font-medium text-accent-ink"
                                >
                                    <Icon name={channelsOpen ? 'chevronUp' : 'chevronDown'} className="mr-1 size-3.5" />
                                    {channelsOpen
                                        ? t('dashboard.channelsLess')
                                        : t('dashboard.channelsMore', { count: channels.length - CHANNELS_PREVIEW })}
                                </button>
                            ) : null}
                        </Card>
                    </Section>

                    <div className="min-w-0 space-y-8">
                        {/* The two counters, where they were, but in their own
                            card instead of inside the status block: they are
                            history, not a live state. */}
                        <Section title={t('dashboard.claimed')}>
                            <Card>
                                <dl className="grid grid-cols-2 gap-px bg-line-soft">
                                    <div className="bg-surface p-6">
                                        <dt className={`${sectionLabel} mb-1.5`}>{t('dashboard.claimedToday')}</dt>
                                        <dd className="text-2xl font-semibold tracking-tight tabular-nums">
                                            {status.claimed_today}
                                        </dd>
                                    </div>
                                    <div className="bg-surface p-6">
                                        <dt className={`${sectionLabel} mb-1.5`}>{t('dashboard.claimedAll')}</dt>
                                        <dd className="text-2xl font-semibold tracking-tight text-ink-soft tabular-nums">
                                            {status.claimed_total}
                                        </dd>
                                    </div>
                                </dl>
                            </Card>
                        </Section>

                        <Section title={t('dashboard.recentClaims')}>
                            <Card>
                                {!claimsLoaded ? (
                                    <SkeletonRows rows={3} className="p-6" />
                                ) : claims.length === 0 ? (
                                    <p className="p-6 text-sm text-ink-soft">{t('dashboard.noClaims')}</p>
                                ) : (
                                    <ul className="divide-y divide-line-soft">
                                        {claims.map((claim) => (
                                            <li
                                                key={claim.drop_id}
                                                className={`flex items-center gap-3 ${cardRowTight}`}
                                            >
                                                <Icon name="check" className="size-3.5 shrink-0 text-success" />
                                                <span className="min-w-0 flex-1 truncate text-[13px] text-ink">
                                                    {claim.drop_name || claim.rewards}
                                                </span>
                                                <span className="shrink-0 text-[11px] text-ink-faint tabular-nums">
                                                    {claim.game}
                                                </span>
                                                <span className="shrink-0 text-[11px] text-ink-faint tabular-nums">
                                                    {stamp(claim.claimed_at)}
                                                </span>
                                            </li>
                                        ))}
                                    </ul>
                                )}
                            </Card>
                        </Section>

                        {games === null ? null : (
                            <Section title={t('dashboard.knownGames')}>
                                <Card>
                                    <div className="flex flex-wrap gap-1.5 p-6">
                                        {games.length === 0 ? (
                                            <p className="text-sm text-ink-soft">{t('dashboard.noGames')}</p>
                                        ) : (
                                            (gamesOpen ? games : games.slice(0, GAMES_PREVIEW)).map((game) => (
                                                <span
                                                    key={game.id}
                                                    className="rounded-md bg-canvas px-2 py-1 text-xs text-ink-soft"
                                                >
                                                    {game.name}
                                                </span>
                                            ))
                                        )}
                                    </div>
                                    {games.length > GAMES_PREVIEW ? (
                                        <button
                                            type="button"
                                            onClick={() => setGamesOpen(!gamesOpen)}
                                            className="inline-flex items-center px-6 pb-5 text-xs font-medium text-accent-ink"
                                        >
                                            <Icon
                                                name={gamesOpen ? 'chevronUp' : 'chevronDown'}
                                                className="mr-1 size-3.5"
                                            />
                                            {gamesOpen
                                                ? t('dashboard.gamesLess')
                                                : t('dashboard.gamesMore', { count: games.length - GAMES_PREVIEW })}
                                        </button>
                                    ) : null}
                                </Card>
                            </Section>
                        )}
                    </div>
                </div>
            </div>
        </AppShell>
    );
}

/** accountIdOf names the account the page is scoped to. */
function accountIdOf(accounts: AccountSummary[]): string {
    const fromURL = new URLSearchParams(window.location.search).get('account');
    if (fromURL) {
        return fromURL;
    }

    const fallback = accounts.find((account) => account.default) ?? accounts[0];

    return fallback ? String(fallback.id) : '';
}
