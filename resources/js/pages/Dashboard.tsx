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
    cardBody,
    cardRow,
    Badge,
    cardHead,
    cardRowTight,
    duration,
    pageStack,
    stamp,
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

export default function Dashboard({ status: initial }: Props) {
    const { accounts } = usePage().props as unknown as SharedProps;
    const [status, setStatus] = useState<Status>(initial);
    // null means the list has not arrived yet: the block stays out of the page
    // until it has something true to say.
    const [games, setGames] = useState<Game[] | null>(null);
    const [claims, setClaims] = useState<Claim[]>([]);
    const [claimsLoaded, setClaimsLoaded] = useState(false);
    const [error, setError] = useState('');
    const t = useT();
    const { canWrite } = useAccess();

    // A poll and a pressed button can answer out of order. The newest request
    // owns the screen, so an older snapshot never paints over a newer one.
    const snapshot = useRef(0);

    useEffect(() => {
        let alive = true;

        // The game list rarely changes, so it is fetched once instead of with
        // every status poll.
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

    return (
        <AppShell title={t('dashboard.title')}>
            <div className={pageStack}>
                {error ? <Notice tone="error">{error}</Notice> : null}

                {/* The hero: everything that is true right now, in one place. */}
                <Card className="overflow-hidden">
                    <div className={`flex flex-wrap items-center justify-between gap-3 ${cardHead}`}>
                        <p className="text-[13px] text-ink-soft">
                            {status.login
                                ? t('settings.signedInAs', { login: status.login })
                                : t('dashboard.noAccount')}
                        </p>
                        <div className="flex flex-wrap gap-2">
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
                    <div className="grid grid-cols-1 gap-px bg-line-soft sm:grid-cols-5">
                        <div className="min-w-0 bg-surface p-6 sm:col-span-2">
                            <p className="text-[11px] font-semibold tracking-[0.14em] text-ink-faint uppercase">
                                {t('common.state')}
                            </p>
                            <div className="mt-3 flex items-center gap-2">
                                <StateChip state={status.state} />
                            </div>
                            <p className="mt-4 line-clamp-2 text-[15px] leading-snug font-medium text-ink">
                                {status.channel
                                    ? t('dashboard.watchingChannel', { name: status.channel.display_name })
                                    : status.detail}
                            </p>

                            <dl className="mt-6 grid grid-cols-2 gap-4 border-t border-line-soft pt-5">
                                <div>
                                    <dt className="text-[11px] tracking-[0.1em] text-ink-faint uppercase">
                                        {t('dashboard.claimedToday')}
                                    </dt>
                                    <dd className="mt-1 text-2xl font-semibold tracking-tight tabular-nums">
                                        {status.claimed_today}
                                    </dd>
                                </div>
                                <div>
                                    <dt className="text-[11px] tracking-[0.1em] text-ink-faint uppercase">
                                        {t('dashboard.claimedAll')}
                                    </dt>
                                    <dd className="mt-1 text-2xl font-semibold tracking-tight text-ink-soft tabular-nums">
                                        {status.claimed_total}
                                    </dd>
                                </div>
                            </dl>
                        </div>

                        <div className="min-w-0 bg-surface p-6 sm:col-span-3">
                            <p className="flex items-center gap-1.5 text-[11px] font-semibold tracking-[0.14em] text-ink-faint uppercase">
                                <Icon name="gift" className="size-3.5" />
                                {t('dashboard.currentDrop')}
                            </p>

                            {watching || drop ? (
                                <div className="mt-3">
                                    <div className="flex items-start gap-3">
                                        {watching?.game?.box_art_url ? (
                                            <img
                                                src={watching.game.box_art_url}
                                                alt=""
                                                className="h-14 w-10 shrink-0 rounded-md object-cover"
                                            />
                                        ) : drop?.name ? (
                                            <span className="grid h-14 w-10 shrink-0 place-items-center rounded-md bg-stone-100 text-ink-faint">
                                                <Icon name="inventory" className="size-4" />
                                            </span>
                                        ) : null}
                                        <div className="min-w-0">
                                            <p className="truncate text-[15px] font-medium text-ink">
                                                {drop?.name ?? t('dashboard.noDrop')}
                                            </p>
                                            <p className="truncate text-[13px] text-ink-soft">
                                                {drop?.game ?? watching?.game?.name ?? t('dashboard.notWatching')}
                                            </p>
                                        </div>
                                    </div>

                                    {drop ? (
                                        <div className="mt-5">
                                            {/* A new drop starts at its own value
                                                instead of the previous drop's bar
                                                sliding to it. */}
                                            <DropProgress
                                                key={drop.id}
                                                current={drop.current_minutes}
                                                required={drop.required_minutes}
                                                claimed={drop.claimed}
                                            />
                                        </div>
                                    ) : null}

                                    <p className="mt-4 flex items-center gap-1.5 text-xs text-ink-faint tabular-nums">
                                        <Icon name="clock" className="size-3.5" />
                                        {status.last_heartbeat
                                            ? t('dashboard.lastHeartbeat') + ': ' + stamp(status.last_heartbeat)
                                            : t('dashboard.noRefresh')}
                                    </p>
                                </div>
                            ) : (
                                <p className="mt-4 text-sm text-ink-soft">{t('dashboard.notWatching')}</p>
                            )}
                        </div>
                    </div>
                </Card>

                {/* The line is the reason for the error state, so it is shown
                    while the miner is in it. One failed beat recovers by itself,
                    and a banner that outlives the failure reports one that is
                    over. */}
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

                <div className="grid grid-cols-1 gap-8 lg:grid-cols-2">
                    <Section
                        className="min-w-0"
                        title={t('dashboard.channels')}
                        aside={<span className="text-xs text-ink-faint tabular-nums">{channels.length}</span>}
                    >
                        <Card>
                            {channels.length === 0 ? (
                                <p className={`${cardBody} text-sm text-ink-soft`}>{t('dashboard.noChannels')}</p>
                            ) : (
                                <ul className="divide-y divide-line-soft">
                                    {channels.map((channel) => (
                                        <li
                                            key={channel.id}
                                            className={`flex items-center justify-between gap-3 ${cardRow} first:rounded-t-2xl last:rounded-b-2xl`}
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
                                                    className="px-2.5 py-1 text-xs"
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
                        </Card>
                    </Section>

                    <div className="min-w-0 space-y-8">
                        <Section
                            title={t('common.campaign')}
                            aside={
                                campaign ? (
                                    <span className="text-xs text-ink-faint tabular-nums">
                                        {t('common.timeLeft', {
                                            time: duration(
                                                campaign.drops.reduce(
                                                    (sum, item) =>
                                                        sum + Math.max(0, item.required_minutes - item.current_minutes),
                                                    0,
                                                ),
                                                t,
                                            ),
                                        })}
                                    </span>
                                ) : null
                            }
                        >
                            <Card>
                                {campaign ? (
                                    <div className={cardBody}>
                                        <div className="flex items-start gap-3">
                                            {campaign.game?.box_art_url ? (
                                                <img
                                                    src={campaign.game.box_art_url}
                                                    alt=""
                                                    className="h-14 w-10 shrink-0 rounded-md object-cover"
                                                />
                                            ) : null}
                                            <div className="min-w-0">
                                                <p className="truncate text-sm font-medium">{campaign.name}</p>
                                                <p className="truncate text-[13px] text-ink-soft">
                                                    {campaign.game?.name}
                                                </p>
                                                <p className="mt-0.5 text-xs text-ink-faint tabular-nums">
                                                    {t('inventory.ends', { time: stamp(campaign.ends_at) })}
                                                </p>
                                            </div>
                                        </div>

                                        <ul className="mt-5 space-y-4">
                                            {campaign.drops.map((item) => (
                                                <li key={item.id}>
                                                    <p className="mb-1.5 truncate text-[13px] font-medium text-ink">
                                                        {item.name ||
                                                            item.benefits.map((benefit) => benefit.name).join(', ')}
                                                    </p>
                                                    <DropProgress
                                                        current={item.current_minutes}
                                                        required={item.required_minutes}
                                                        claimed={item.claimed}
                                                        compact
                                                    />
                                                </li>
                                            ))}
                                        </ul>
                                    </div>
                                ) : (
                                    <p className={`${cardBody} text-sm text-ink-soft`}>{t('dashboard.noCampaign')}</p>
                                )}
                            </Card>
                        </Section>

                        <Section title={t('dashboard.recentClaims')}>
                            <Card>
                                {!claimsLoaded ? (
                                    <SkeletonRows rows={3} className={cardBody} />
                                ) : claims.length === 0 ? (
                                    <p className={`${cardBody} text-sm text-ink-soft`}>{t('dashboard.noClaims')}</p>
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
                                    <div className={`flex flex-wrap gap-1.5 ${cardBody}`}>
                                        {games.length === 0 ? (
                                            <p className="text-sm text-ink-soft">{t('dashboard.noGames')}</p>
                                        ) : (
                                            games.map((game) => (
                                                <span
                                                    key={game.id}
                                                    className="rounded-md bg-canvas px-2 py-1 text-xs text-ink-soft"
                                                >
                                                    {game.name}
                                                </span>
                                            ))
                                        )}
                                    </div>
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
