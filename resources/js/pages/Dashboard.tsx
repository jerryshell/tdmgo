import { router, usePage } from '@inertiajs/react';
import { useEffect, useRef, useState } from 'react';

import AppShell, { Card } from '../components/AppShell';
import DropProgress from '../components/DropProgress';
import {
    ActionButton,
    Badge,
    Icon,
    Notice,
    Section,
    SkeletonRows,
    StateChip,
    cardHead,
    cardRowTight,
    cardFoot,
    duration,
    elapsed,
    metricCell,
    metricLabel,
    metricValue,
    pageStack,
    stamp,
    statusBar,
} from '../components/ui';
import { useT } from '../i18n';
import { useAccess } from '../lib/access';
import { useLinks } from '../lib/links';
import { api, type AccountSummary, type Claim, type Status } from '../lib/api';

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
    const [claimsOpen, setClaimsOpen] = useState(false);
    const [channelsOpen, setChannelsOpen] = useState(false);
    const [claimsLoaded, setClaimsLoaded] = useState(false);
    const [error, setError] = useState('');
    const t = useT();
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

    // The drop being earned says how long is left, and the bar it draws already
    // carries those minutes. No second sum is kept here: two views of one number
    // drift apart the moment a beat lands between them.
    const active = drops.find((item) => item.id === drop?.id) ?? null;
    const remaining = active ? Math.max(0, active.required_minutes - active.current_minutes) : 0;

    return (
        <AppShell title={t('dashboard.title')}>
            <div className={pageStack}>
                {error ? <Notice tone="error">{error}</Notice> : null}

                {/* What the miner is doing right now, and the one control that
                    changes it. The block is a status line, not a dashboard: the
                    data it summarises has a card of its own below. */}
                <Card className={statusBar}>
                    <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-3">
                        <div className="flex min-w-0 flex-wrap items-center gap-x-2.5 gap-y-1">
                            <StateChip state={status.state} />
                            <p className="min-w-0 truncate text-[13px] text-ink">
                                {/* The chip already says what the miner is doing,
                                    so the line adds only the name it is doing it
                                    on: "Watching · watching X" reads the state
                                    twice. */}
                                {watching
                                    ? watching.display_name
                                    : status.detail ||
                                      (status.login
                                          ? t('settings.signedInAs', { login: status.login })
                                          : t('dashboard.noAccount'))}
                            </p>
                            {/* The exact time stays in the title: a reader who
                                wants it can ask, and the line keeps one width as
                                the clock moves. A beat that never happened says
                                nothing rather than a dash. */}
                            {elapsed(status.last_heartbeat, t) !== '' ? (
                                <span
                                    className="text-xs text-ink-faint tabular-nums"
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
                                const selected = String(account.id) === accountIdOf(accounts);

                                return (
                                    <button
                                        key={account.id}
                                        type="button"
                                        onClick={() => {
                                            router.visit(`${links.dashboard}?account=${account.id}`);
                                        }}
                                        className={`rounded-xl border p-5 text-left transition-colors ${
                                            selected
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
                    line above says what is watched, not how far it got. The
                    counters close the same card, so they read as the campaign's
                    own tally instead of as a card with one line in it. */}
                <Section
                    title={t('dashboard.currentCampaign')}
                    aside={
                        active ? (
                            <span className="text-xs text-ink-faint tabular-nums">
                                {t('common.toWatch', { time: duration(remaining, t) })}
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

                                <ClaimMetrics today={status.claimed_today} total={status.claimed_total} />
                            </>
                        ) : (
                            <div>
                                <p className="p-6 text-sm text-ink-soft">{t('dashboard.noCampaign')}</p>
                                <ClaimMetrics today={status.claimed_today} total={status.claimed_total} />
                            </div>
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
                                    {channels
                                        .slice(0, channelsOpen ? channels.length : CHANNELS_PREVIEW)
                                        .map((channel) => (
                                            <li key={channel.id}>
                                                {/* The whole row is the control. A
                                                button of its own in every row
                                                doubled the tap target and pushed
                                                the label into an ellipsis on a
                                                phone. The row a reader cannot
                                                switch stays a plain row. */}
                                                {channel.watching ? (
                                                    <div
                                                        className={`flex items-center justify-between gap-3 ${cardRowTight}`}
                                                    >
                                                        <ChannelName channel={channel} />
                                                        <Badge tone="success">{t('dashboard.watchingBadge')}</Badge>
                                                    </div>
                                                ) : (
                                                    <button
                                                        type="button"
                                                        onClick={() => switchTo(channel.id)}
                                                        disabled={!channel.online || !canWrite}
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
                                                        className={`flex w-full items-center justify-between gap-3 text-left transition-colors ${cardRowTight} hover:bg-canvas disabled:hover:bg-transparent disabled:cursor-not-allowed`}
                                                    >
                                                        <ChannelName channel={channel} />
                                                        <span className="flex shrink-0 items-center gap-1.5 text-xs font-medium text-ink-faint">
                                                            <Icon name="swap" className="size-3.5" />
                                                            {t('dashboard.switch')}
                                                        </span>
                                                    </button>
                                                )}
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
                                    <SkeletonRows rows={3} className="p-6" />
                                ) : claims.length === 0 ? (
                                    <p className="p-6 text-sm text-ink-soft">{t('dashboard.noClaims')}</p>
                                ) : (
                                    <ul className="divide-y divide-line-soft">
                                        {(claimsOpen ? claims : claims.slice(0, CLAIMS_PREVIEW)).map((claim) => (
                                            <li
                                                key={claim.drop_id}
                                                className={`flex items-center gap-3 ${cardRowTight}`}
                                            >
                                                <Icon name="check" className="size-3.5 shrink-0 text-success" />
                                                {/* The reward keeps the line and
                                                    the game sits under it. One
                                                    row has room for a name and
                                                    a date; a third column only fits
                                                    when the name is short, and it
                                                    cut the long game titles in
                                                    half. */}
                                                <div className="min-w-0 flex-1">
                                                    <p className="truncate text-[13px] text-ink">
                                                        {claim.drop_name || claim.rewards}
                                                    </p>
                                                    <p className="truncate text-[11px] text-ink-faint">{claim.game}</p>
                                                </div>
                                                <span
                                                    className="w-16 shrink-0 text-right text-[11px] text-ink-faint tabular-nums"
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

    return (
        <dl className="grid grid-cols-2 gap-px border-t border-line-soft bg-line-soft">
            <div className={metricCell}>
                <dt className={metricLabel}>{t('dashboard.claimedToday')}</dt>
                <dd className={metricValue}>{today}</dd>
            </div>
            <div className={metricCell}>
                <dt className={metricLabel}>{t('dashboard.claimedAll')}</dt>
                <dd className={`${metricValue} text-ink-soft`}>{total}</dd>
            </div>
        </dl>
    );
}

/** One channel line: the live mark, the name, and the game with its audience. */
function ChannelName({ channel }: { channel: Status['channels'][number] }) {
    const t = useT();

    return (
        <div className="min-w-0">
            <div className="flex items-center gap-2">
                <span
                    className={`size-1.5 shrink-0 rounded-full ${channel.online ? 'bg-success' : 'bg-stone-300'}`}
                    aria-hidden
                />
                <p className="truncate text-sm font-medium">{channel.display_name}</p>
                {channel.acl ? <Badge tone="accent">{t('dashboard.acl')}</Badge> : null}
            </div>
            <p className="mt-0.5 truncate text-xs text-ink-faint tabular-nums">
                {channel.game?.name || t('dashboard.unknownGame')} ·{' '}
                {t('dashboard.viewers', { count: channel.viewers })}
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
