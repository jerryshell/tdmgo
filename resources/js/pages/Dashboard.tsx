import { Link, router, usePage } from '@inertiajs/react';
import { useEffect, useMemo, useRef, useState } from 'react';

import AppShell, { Card } from '../components/AppShell';
import DropProgress from '../components/DropProgress';
import GameHint, { GameLink } from '../components/GameHint';
import {
    ActionButton,
    Badge,
    Empty,
    Icon,
    Notice,
    Section,
    SkeletonRows,
    StateChip,
    GameCover,
    asideText,
    bodyText,
    cardBody,
    cardHead,
    cardRowTight,
    cardTitle,
    cardFoot,
    cardLead,
    duration,
    elapsed,
    exactCount,
    formatCount,
    metricCell,
    metricLabel,
    metricValue,
    pageStack,
    rowMeta,
    rowMetaSplit,
    rowNote,
    rowAction,
    rowName,
    stamp,
} from '../components/ui';
import { useLanguage, useT } from '../i18n';
import { pluralKey, type MessageKey } from '../lang';
import { useAccess } from '../lib/access';
import { campaignsForGame } from '../lib/campaigns';
import { useLinks } from '../lib/links';
import { channelsEmptyKey, statusLine } from '../lib/statusView';
import { twitchChannelURL } from '../lib/twitch';
import { api, type AccountSummary, type CampaignView, type Claim, type QueueEntry, type Status } from '../lib/api';

interface Props {
    status: Status;
}

/** Shared props the overview strip reads. */
interface SharedProps {
    accounts: AccountSummary[];
}

/** The channels the card lists before it links to the inventory. A full set runs
 *  to a hundred, and the dashboard's job is the drop in progress, not the
 *  directory. The inventory is where the whole list lives. */
const CHANNELS_PREVIEW = 4;

/** The claims the card lists before it asks to be opened. A phone screen ends
 *  before a dozen of them, and the rest sit one click away. */
const CLAIMS_PREVIEW = 4;

/** What the page needs from Twitch, in the order it arrives. The claims do not
 *  change with every beat, so they are fetched once and on a claim, never on the
 *  five-second poll. */
export default function Dashboard({ status: initial }: Props) {
    const { accounts } = usePage().props as unknown as SharedProps;
    const [status, setStatus] = useState<Status>(initial);
    const [claims, setClaims] = useState<Claim[]>([]);
    // Every campaign of the account, so a channel row can say what its game is
    // still worth. The status carries the one campaign being mined; the rest
    // live here, and the inventory page reads the same list.
    const [campaigns, setCampaigns] = useState<CampaignView[]>([]);
    const [claimsOpen, setClaimsOpen] = useState(false);
    const [channelsOpen, setChannelsOpen] = useState(false);
    const [claimsLoaded, setClaimsLoaded] = useState(false);
    const [error, setError] = useState('');
    const t = useT();
    const { language } = useLanguage();
    const { canWrite } = useAccess();
    const links = useLinks();

    // A poll and a pressed button can answer out of order. The newest request
    // owns the screen, so an older snapshot never paints over a newer one.
    const snapshot = useRef(0);

    useEffect(() => {
        let alive = true;

        // Claims change when a drop completes, so the list follows the counter
        // instead of polling on its own. A refused request keeps the rows on
        // screen: the count did not change, the request did.
        api.claims()
            .then(({ claims: recent }) => {
                if (alive) {
                    setClaims(recent);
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

    // The campaign list follows the screen on its own schedule: a claim adds a
    // drop to the count, and a refresh can bring a campaign that was not there
    // when the page loaded. Five seconds is the status poll, and the hint must
    // not be older than the row it hangs on.
    useEffect(() => {
        let alive = true;

        const load = async () => {
            try {
                const next = await api.campaigns();
                if (alive) {
                    setCampaigns(next.campaigns);
                }
            } catch {
                /* the hints keep the last good list */
            }
        };

        void load();
        const timer = window.setInterval(load, 30000);

        return () => {
            alive = false;
            window.clearInterval(timer);
        };
    }, []);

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

    // One cover per game, read off the campaign list this page already polls.
    // A channel row and a claim row carry a game's name and no art, so the name
    // is the whole key: it is trimmed and lowered once here, and a game that
    // has left the inventory simply has no entry. The first campaign of a game
    // wins, because every campaign of one game wears the same box art.
    const artByGame = useMemo(() => {
        const art = new Map<string, string>();

        for (const item of campaigns) {
            const name = item.game?.name?.trim().toLowerCase() ?? '';
            const url = item.game?.box_art_url?.trim() ?? '';

            if (name !== '' && url !== '' && !art.has(name)) {
                art.set(name, url);
            }
        }

        return art;
    }, [campaigns]);

    /** The art of a game by its name. A game no longer in the inventory passes
     *  an empty address, and `GameCover` draws its empty mark. */
    const artOf = (game: string) => artByGame.get(game.trim().toLowerCase()) ?? '';

    const watching = status.channel;
    const campaign = status.campaign;
    const drop = status.drop;
    const channels = status.channels ?? [];
    // The queue rides the status poll. Its order is the server's ranking, so
    // the page draws the list as it arrives and never sorts it again.
    const queue = status.queue ?? [];
    const queueTotal = status.queue_total ?? 0;
    const holdReason = status.hold_reason ?? '';

    // One campaign can carry several drops, and the engine works one of them.
    // The page shows the whole list, so the same drop is never drawn twice.
    const drops = campaign?.drops ?? [];
    const earned = drops.filter((item) => item.claimed).length;

    // The drop being earned says how long is left, and the bar it draws already
    // carries those minutes. No second sum is kept here: two views of one number
    // drift apart the moment a beat lands between them.
    const active = drops.find((item) => item.id === drop?.id) ?? null;
    const remaining = active ? Math.max(0, active.required_minutes - active.current_minutes) : 0;

    return (
        <AppShell title={t('dashboard.title')}>
            <div className={pageStack}>
                {error ? <Notice tone="error">{error}</Notice> : null}

                {/* What the miner is earning right now, in one card: the state
                    and its two controls, the campaign, its drops, and the tally
                    that closes it. They describe one thing, and as two boxes
                    they were two screens on a phone. */}
                <Card>
                    <div className={`flex flex-wrap items-center justify-between gap-x-4 gap-y-3 ${cardLead}`}>
                        <div className="flex min-w-0 flex-wrap items-center gap-x-2.5 gap-y-1">
                            <StateChip state={status.state} />
                            <p className={`min-w-0 truncate ${bodyText} text-ink`}>
                                {/* The chip already says what the miner is doing,
                                    so the line adds only the name it is doing it
                                    on: "Watching · watching X" reads the state
                                    twice. */}
                                {watching ? (
                                    <a
                                        href={twitchChannelURL(watching.login)}
                                        target="_blank"
                                        rel="noreferrer"
                                        title={t('dashboard.openOnTwitch', { name: watching.display_name })}
                                        className="underline-offset-2 hover:underline"
                                    >
                                        {watching.display_name}
                                    </a>
                                ) : (
                                    statusLine(status, t) ||
                                    (status.login
                                        ? t('settings.signedInAs', { login: status.login })
                                        : t('dashboard.noAccount'))
                                )}
                            </p>
                            {/* The exact time stays in the title: a reader who
                                wants it can ask, and the line keeps one width as
                                the clock moves. A beat that never happened says
                                nothing rather than a dash. */}
                            {elapsed(status.last_heartbeat, t) !== '' ? (
                                <span
                                    className={`${asideText} tabular-nums`}
                                    title={`${t('dashboard.lastHeartbeat')}: ${stamp(status.last_heartbeat)}`}
                                >
                                    · {elapsed(status.last_heartbeat, t)}
                                </span>
                            ) : null}
                        </div>

                        <div className="flex shrink-0 gap-2">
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

                    {/* One body, held apart by a line. The empty state wears the
                        same line, so a card with nothing to mine keeps its shape
                        and the two controls stay where the reader last saw them. */}
                    <div className="border-t border-line-soft">
                        {campaign ? (
                            <>
                                <div className={`flex flex-wrap items-start gap-x-4 gap-y-2 ${cardHead}`}>
                                    <div className="flex min-w-0 flex-1 basis-52 items-start gap-4">
                                        <GameCover url={campaign.game?.box_art_url} />
                                        <div className="min-w-0 flex-1">
                                            <div className="flex items-center gap-2">
                                                <p className={`min-w-0 truncate ${cardTitle}`}>{campaign.name}</p>
                                                {/* The server says whether the
                                                minutes left still fit: a
                                                campaign that cannot finish is
                                                marked, and the page never works
                                                it out again. */}
                                                {campaign.finishable ? null : (
                                                    <Badge tone="warn">{t('common.cannotFinish')}</Badge>
                                                )}
                                            </div>
                                            <p className={`truncate ${bodyText} text-ink-soft`}>
                                                {campaign.game?.name ? (
                                                    <GameLink
                                                        name={campaign.game.name}
                                                        slug={campaign.game.slug ?? ''}
                                                    />
                                                ) : null}
                                            </p>
                                            <p className={`mt-0.5 ${asideText} tabular-nums`}>
                                                {t('inventory.ends', { time: stamp(campaign.ends_at) })}
                                            </p>
                                        </div>
                                    </div>
                                    {/* The campaign's own two facts stand at
                                        its end: how far its drops got, and the
                                        minutes the current one still owes. */}
                                    <div className="ml-auto shrink-0 text-right">
                                        <p className={`${asideText} tabular-nums`}>
                                            {t('inventory.drops', { claimed: earned, total: drops.length })}
                                        </p>
                                        {active ? (
                                            <p className={`mt-0.5 ${asideText} tabular-nums`}>
                                                {t('common.toWatch', { time: duration(remaining, t) })}
                                            </p>
                                        ) : null}
                                    </div>
                                </div>

                                <ul className="divide-y divide-line-soft">
                                    {drops.map((item) => {
                                        const current = item.id === drop?.id;

                                        return (
                                            <li
                                                key={item.id}
                                                className={`flex items-center gap-3 ${cardRowTight} ${
                                                    current ? 'bg-accent-soft/40' : ''
                                                }`}
                                            >
                                                {/* The reward's own image. A drop
                                                    can carry several, and the
                                                    first one stands for the
                                                    row. */}
                                                <GameCover size="row" url={item.benefits[0]?.image_url} />
                                                <div className="min-w-0 flex-1">
                                                    <div className="mb-1.5 flex items-center gap-2">
                                                        <p
                                                            className={`min-w-0 truncate ${bodyText} ${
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
                            <Empty icon="inventory" title={t('dashboard.noCampaign')} />
                        )}
                    </div>

                    <ClaimMetrics today={status.claimed_today} total={status.claimed_total} />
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

                <QueueSection queue={queue} total={queueTotal} hold={holdReason} artOf={artOf} />

                {accounts.length > 1 ? (
                    <Section title={t('dashboard.overview')}>
                        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
                            {accounts.map((account) => {
                                const selected = String(account.id) === accountIdOf(accounts);

                                return (
                                    <div
                                        key={account.id}
                                        className={`relative rounded-xl border p-5 transition-colors ${
                                            selected
                                                ? 'border-accent/40 bg-accent-soft/60'
                                                : 'border-line bg-surface hover:border-muted-line'
                                        }`}
                                    >
                                        {/* The button's overlay answers a press
                                            anywhere on the card, while the game
                                            link above it opens Twitch instead. */}
                                        <button
                                            type="button"
                                            onClick={() => {
                                                router.visit(`${links.dashboard}?account=${account.id}`);
                                            }}
                                            className="flex w-full items-center justify-between gap-2 text-left after:absolute after:inset-0 after:content-['']"
                                        >
                                            <span className="truncate text-sm font-medium">{account.name}</span>
                                            <StateChip state={account.state} />
                                        </button>
                                        <p className={`mt-2 truncate ${bodyText} text-ink-soft`}>
                                            {account.game ? (
                                                <GameLink
                                                    name={account.game}
                                                    slug={account.game_slug ?? ''}
                                                    className="relative z-10"
                                                />
                                            ) : (
                                                account.campaign || t('common.none')
                                            )}
                                        </p>
                                        <p
                                            className={`mt-1 ${asideText} tabular-nums`}
                                            title={exactCount(account.claimed_today, language)}
                                        >
                                            {t('dashboard.claimedToday')}:{' '}
                                            {formatCount(account.claimed_today, language)}
                                        </p>
                                    </div>
                                );
                            })}
                        </div>
                    </Section>
                ) : null}

                <div className="grid grid-cols-1 gap-8 lg:grid-cols-2">
                    <Section
                        className="min-w-0"
                        title={t('dashboard.channels')}
                        aside={<span className={`${asideText} tabular-nums`}>{channels.length}</span>}
                    >
                        <Card>
                            {channels.length === 0 ? (
                                <Empty icon="swap" title={t(channelsEmptyKey(status))} />
                            ) : (
                                <ul className="divide-y divide-line-soft">
                                    {channels
                                        .slice(0, channelsOpen ? channels.length : CHANNELS_PREVIEW)
                                        .map((channel) => (
                                            <li key={channel.id}>
                                                {/* The name says which channel;
                                                the control beside it changes
                                                it. The whole row used to be
                                                the button, and a name that then
                                                opened Twitch in one row and
                                                switched the channel in the next
                                                read as two different things. */}
                                                <div
                                                    className={`flex items-center justify-between gap-3 ${cardRowTight}`}
                                                >
                                                    {/* The cover comes first and
                                                        keeps its box, so every
                                                        name and every badge
                                                        starts on one line down
                                                        the column. */}
                                                    <div className="flex min-w-0 items-center gap-3">
                                                        <GameCover size="row" url={artOf(channel.game?.name ?? '')} />
                                                        <ChannelName channel={channel} campaigns={campaigns} />
                                                    </div>
                                                    {channel.watching ? (
                                                        <Badge tone="success">{t('dashboard.watchingBadge')}</Badge>
                                                    ) : (
                                                        <ActionButton
                                                            className={rowAction}
                                                            icon="swap"
                                                            label={t('dashboard.switch')}
                                                            busyLabel={t('dashboard.switching')}
                                                            aria-label={t('dashboard.switchTo', {
                                                                name: channel.display_name,
                                                            })}
                                                            title={
                                                                canWrite
                                                                    ? channel.online
                                                                        ? t('dashboard.switchHint', {
                                                                              name: channel.display_name,
                                                                          })
                                                                        : t('dashboard.switchOffline')
                                                                    : t('common.readOnly')
                                                            }
                                                            disabled={!channel.online || !canWrite}
                                                            focusableWhenDisabled
                                                            onClick={() => switchTo(channel.id)}
                                                        />
                                                    )}
                                                </div>
                                            </li>
                                        ))}
                                </ul>
                            )}

                            {channels.length > CHANNELS_PREVIEW ? (
                                <ShowMore
                                    open={channelsOpen}
                                    count={channels.length - CHANNELS_PREVIEW}
                                    onToggle={() => setChannelsOpen(!channelsOpen)}
                                />
                            ) : null}
                        </Card>
                    </Section>

                    <div className="min-w-0 space-y-8">
                        <Section title={t('dashboard.recentClaims')}>
                            <Card>
                                {!claimsLoaded ? (
                                    <SkeletonRows rows={3} className={cardBody} />
                                ) : claims.length === 0 ? (
                                    <Empty icon="gift" title={t('dashboard.noClaims')} />
                                ) : (
                                    <ul className="divide-y divide-line-soft">
                                        {(claimsOpen ? claims : claims.slice(0, CLAIMS_PREVIEW)).map((claim) => (
                                            <li
                                                key={claim.drop_id}
                                                className={`flex items-center gap-3 ${cardRowTight}`}
                                            >
                                                {/* The reward wears its own
                                                    image; a reward the
                                                    inventory does not name
                                                    falls back to the cover of
                                                    its game. */}
                                                <GameCover size="row" url={claim.image_url || artOf(claim.game)} />
                                                <Icon name="check" className="size-3.5 shrink-0 text-success" />
                                                {/* The reward keeps the line and
                                                    the game sits under it. One
                                                    row has room for a name and
                                                    a date; a third column only fits
                                                    when the name is short, and it
                                                    cut the long game titles in
                                                    half. */}
                                                <div className="min-w-0 flex-1">
                                                    <p className={rowName}>{claim.drop_name || claim.rewards}</p>
                                                    <p className={rowMeta}>
                                                        <GameLink name={claim.game} slug={claim.game_slug ?? ''} />
                                                    </p>
                                                </div>
                                                <span
                                                    className="min-w-16 shrink-0 text-right text-[11px] text-ink-faint whitespace-nowrap tabular-nums"
                                                    title={stamp(claim.claimed_at)}
                                                >
                                                    {elapsed(claim.claimed_at, t)}
                                                </span>
                                            </li>
                                        ))}
                                    </ul>
                                )}

                                {claims.length > CLAIMS_PREVIEW ? (
                                    <ShowMore
                                        open={claimsOpen}
                                        count={claims.length - CLAIMS_PREVIEW}
                                        onToggle={() => setClaimsOpen(!claimsOpen)}
                                    />
                                ) : null}
                            </Card>
                        </Section>
                    </div>
                </div>
            </div>
        </AppShell>
    );
}

/** The ranking the miner works through, as the last refresh left it. The mined
 *  campaign keeps its place when another ranks above it but cannot take over,
 *  so the badge says which row is worked on and the hold reason says why it is
 *  not the first. */
function QueueSection({
    queue,
    total,
    hold,
    artOf,
}: {
    queue: QueueEntry[];
    total: number;
    hold: string;
    artOf: (game: string) => string;
}) {
    const t = useT();
    const links = useLinks();

    return (
        <Section
            title={t('dashboard.queue')}
            hint={t('dashboard.queueHint')}
            aside={<span className={`${asideText} tabular-nums`}>{total}</span>}
        >
            <Card>
                {queue.length === 0 ? (
                    <Empty icon="inventory" title={t('dashboard.queueEmpty')} />
                ) : (
                    <ol className="divide-y divide-line-soft">
                        {queue.map((entry, index) => {
                            const reason = entry.mining ? holdKeyOf(hold) : null;

                            return (
                                <li
                                    key={entry.id}
                                    title={t('inventory.ends', { time: stamp(entry.ends_at) })}
                                    className={`flex flex-wrap items-center gap-x-3 gap-y-2 ${cardRowTight} ${
                                        entry.mining ? 'bg-accent-soft/40' : ''
                                    }`}
                                >
                                    {/* The position stays out of the reading order:
                                        the ordered list already carries it to a
                                        screen reader. */}
                                    <span aria-hidden className={`w-5 shrink-0 text-right ${asideText} tabular-nums`}>
                                        {index + 1}
                                    </span>
                                    <GameCover size="row" url={artOf(entry.game)} />
                                    <div className="min-w-0 flex-1 basis-32">
                                        <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5">
                                            <p className={rowName}>{entry.name}</p>
                                            {entry.mining ? <Badge tone="accent">{t('dashboard.mining')}</Badge> : null}
                                            {entry.manual ? (
                                                <Badge tone="neutral">{t('dashboard.queueManual')}</Badge>
                                            ) : null}
                                        </div>
                                        <div className={rowMetaSplit}>
                                            <GameLink
                                                name={entry.game}
                                                slug={entry.game_slug ?? ''}
                                                className="truncate"
                                            />
                                            {entry.priority_rank > 0 ? (
                                                <span className="shrink-0">
                                                    · {t('dashboard.queuePriority', { rank: entry.priority_rank })}
                                                </span>
                                            ) : null}
                                        </div>
                                        {reason ? <p className={rowNote}>{t(reason)}</p> : null}
                                    </div>
                                    {/* The two measures the engine ranks and holds by:
                                        what the campaign still costs, and how much
                                        grace its tightest drop has left. The exact
                                        deadline stays in the title, like the
                                        heartbeat's. */}
                                    <div className="ml-auto shrink-0 text-right">
                                        <p className={`${asideText} tabular-nums`}>
                                            {t('common.toWatch', {
                                                time: duration(entry.remaining_minutes, t),
                                            })}
                                        </p>
                                        {entry.slack_minutes !== null ? (
                                            <p className={`mt-0.5 ${asideText} tabular-nums`}>
                                                {entry.slack_minutes < 0
                                                    ? t('dashboard.queueSlackShort', {
                                                          time: duration(-entry.slack_minutes, t),
                                                      })
                                                    : t('dashboard.queueSlack', {
                                                          time: duration(entry.slack_minutes, t),
                                                      })}
                                            </p>
                                        ) : null}
                                    </div>
                                </li>
                            );
                        })}
                    </ol>
                )}

                {total > queue.length ? (
                    <Link
                        href={links.inventory}
                        className={`flex items-center justify-between gap-2 text-xs font-medium text-accent-ink transition-colors hover:bg-canvas ${cardFoot}`}
                    >
                        <span>{t('dashboard.moreCampaigns', { count: total - queue.length })}</span>
                        <Icon name="arrowRight" className="size-3.5" />
                    </Link>
                ) : null}
            </Card>
        </Section>
    );
}

/** The words for the reason a pick kept a campaign below the ranking's first.
 *  A reason this version does not know prints nothing. */
function holdKeyOf(reason: string): MessageKey | null {
    switch (reason) {
        case 'manual':
            return 'dashboard.holdManual';
        case 'no_channel':
            return 'dashboard.holdNoChannel';
        case 'slack_margin':
            return 'dashboard.holdSlack';
        case 'deadline':
            return 'dashboard.holdDeadline';
        default:
            return null;
    }
}

/** The control under a card that holds more rows than it draws. */
function ShowMore({ open, count, onToggle }: { open: boolean; count: number; onToggle: () => void }) {
    const t = useT();

    return (
        <button
            type="button"
            onClick={onToggle}
            className={`flex w-full items-center justify-between gap-2 text-xs font-medium text-accent-ink transition-colors hover:bg-canvas ${cardFoot}`}
        >
            <span>{open ? t('dashboard.showLess') : t('dashboard.showMore', { count })}</span>
            <Icon name={open ? 'chevronUp' : 'chevronDown'} className="size-3.5" />
        </button>
    );
}

/** The two counters that close the campaign card. They count the account, not
 *  the campaign, so they stand there whether or not one is running. */
function ClaimMetrics({ today, total }: { today: number; total: number }) {
    const t = useT();
    const { language } = useLanguage();

    return (
        <dl className="grid grid-cols-2 gap-px border-t border-line-soft bg-line-soft">
            <div className={metricCell}>
                <dt className={metricLabel}>{t('dashboard.claimedToday')}</dt>
                <dd className={metricValue} title={exactCount(today, language)}>
                    {formatCount(today, language)}
                </dd>
            </div>
            <div className={metricCell}>
                <dt className={metricLabel}>{t('dashboard.claimedAll')}</dt>
                <dd className={`${metricValue} text-ink-soft`} title={exactCount(total, language)}>
                    {formatCount(total, language)}
                </dd>
            </div>
        </dl>
    );
}

/** One channel line: the live mark, the name, and the game with its audience.
 *  The name opens the stream in a new tab in every row. The control that
 *  switches to a channel sits beside the name rather than around it, so the two
 *  are separate targets: a tap on the name watches on Twitch, a tap on the
 *  control moves the miner. */
function ChannelName({ channel, campaigns }: { channel: Status['channels'][number]; campaigns: CampaignView[] }) {
    const t = useT();
    const { language } = useLanguage();
    const gameName = channel.game?.name ?? '';
    const game = gameName || t('dashboard.unknownGame');
    const hint = campaignsForGame(campaigns, game);

    return (
        <div className="min-w-0">
            <div className="flex items-center gap-2">
                <span
                    className={`size-1.5 shrink-0 rounded-full ${channel.online ? 'bg-success' : 'bg-muted-dot'}`}
                    aria-hidden
                />
                <a
                    href={twitchChannelURL(channel.login)}
                    target="_blank"
                    rel="noreferrer"
                    title={t('dashboard.openOnTwitch', { name: channel.display_name })}
                    className={`${rowName} underline-offset-2 hover:underline`}
                >
                    {channel.display_name}
                </a>
                {channel.acl ? <Badge tone="accent">{t('dashboard.acl')}</Badge> : null}
            </div>
            <p className={`mt-0.5 flex min-w-0 items-baseline gap-1.5 ${asideText} tabular-nums`}>
                {gameName === '' ? (
                    <span className="truncate">{game}</span>
                ) : (
                    <GameHint name={gameName} slug={channel.game?.slug ?? ''} campaigns={hint} className="truncate" />
                )}
                <span aria-hidden className="shrink-0">
                    ·
                </span>
                <span className="shrink-0" title={exactCount(channel.viewers, language)}>
                    {t(pluralKey(language, 'dashboard.viewers', channel.viewers), {
                        count: formatCount(channel.viewers, language),
                    })}
                </span>
            </p>
        </div>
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
