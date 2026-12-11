import { useEffect, useMemo, useState } from 'react';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@ui-sdk/react/select';

import AppShell, { Card } from '../components/AppShell';
import DropProgress from '../components/DropProgress';
import {
    Badge,
    Empty,
    GameCover,
    Icon,
    SearchField,
    bodyText,
    cardBody,
    cardFoot,
    cardTitle,
    duration,
    stamp,
} from '../components/ui';
import { useT } from '../i18n';
import { api, type CampaignView } from '../lib/api';
import { twitchGameURL } from '../lib/twitch';

interface Props {
    campaigns: CampaignView[];
}

type Filter = 'active' | 'upcoming' | 'unlinked' | 'excluded' | 'ended' | 'finished' | 'all';

export default function Inventory({ campaigns: initial }: Props) {
    const [campaigns, setCampaigns] = useState<CampaignView[]>(initial);
    const [filter, setFilter] = useState<Filter>('active');
    const [query, setQuery] = useState('');
    const t = useT();

    useEffect(() => {
        const load = async () => {
            try {
                const next = await api.campaigns();
                setCampaigns(next.campaigns);
            } catch {
                /* keep the last good list */
            }
        };

        const timer = window.setInterval(load, 30000);

        return () => window.clearInterval(timer);
    }, []);

    // The list keeps the order the server gives it: a campaign that runs now
    // first, then the one that ends first, and the campaign's ID when two end
    // together. Filtering keeps that order, so the page does not sort again: a
    // second copy of the rule is a second place for it to change.
    const visible = useMemo(() => {
        const needle = query.trim().toLowerCase();

        return campaigns.filter((campaign) => {
            if (filter === 'active' && !campaign.active) {
                return false;
            }

            if (filter === 'upcoming' && !campaign.upcoming) {
                return false;
            }

            if (filter === 'unlinked' && (campaign.linked || campaign.has_badge_or_emote)) {
                return false;
            }

            if (filter === 'excluded' && !campaign.excluded) {
                return false;
            }

            if (filter === 'ended' && (campaign.active || campaign.upcoming)) {
                return false;
            }

            const finished = campaign.total_drops > 0 && campaign.claimed_drops >= campaign.total_drops;

            if (filter === 'finished' && !finished) {
                return false;
            }

            if (needle === '') {
                return true;
            }

            return campaign.name.toLowerCase().includes(needle) || campaign.game?.name?.toLowerCase().includes(needle);
        });
    }, [campaigns, filter, query]);

    return (
        <AppShell title={t('inventory.title')}>
            <div className="mb-6 flex flex-col gap-3 sm:flex-row sm:items-center">
                <div className="w-full sm:w-44">
                    <Select value={filter} onValueChange={(value) => setFilter((value as Filter) ?? 'active')}>
                        <SelectTrigger aria-label={t('inventory.filter')} className="w-full">
                            <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                            <SelectItem value="active">{t('inventory.filterActive')}</SelectItem>
                            <SelectItem value="upcoming">{t('inventory.filterUpcoming')}</SelectItem>
                            <SelectItem value="unlinked">{t('inventory.filterUnlinked')}</SelectItem>
                            <SelectItem value="excluded">{t('inventory.filterExcluded')}</SelectItem>
                            <SelectItem value="ended">{t('inventory.filterEnded')}</SelectItem>
                            <SelectItem value="finished">{t('inventory.filterFinished')}</SelectItem>
                            <SelectItem value="all">{t('inventory.filterAll')}</SelectItem>
                        </SelectContent>
                    </Select>
                </div>

                <p className="text-xs text-ink-faint tabular-nums">
                    {t('inventory.tracked', { count: campaigns.length })}
                </p>

                <SearchField
                    value={query}
                    onChange={setQuery}
                    label={t('inventory.search')}
                    className="w-full sm:ml-auto sm:w-72"
                />
            </div>

            {visible.length === 0 ? (
                <Card>
                    <Empty icon="inventory" title={t('inventory.noneMatch')} />
                </Card>
            ) : (
                <ul className="grid grid-cols-1 gap-4 lg:grid-cols-2">
                    {visible.map((campaign) => (
                        <li key={campaign.id} className="min-w-0">
                            <CampaignCard campaign={campaign} />
                        </li>
                    ))}
                </ul>
            )}
        </AppShell>
    );
}

function CampaignCard({ campaign }: { campaign: CampaignView }) {
    const [open, setOpen] = useState(false);
    const t = useT();
    const drops = open ? campaign.drops : campaign.drops.slice(0, 3);
    const finished = campaign.total_drops > 0 && campaign.claimed_drops >= campaign.total_drops;

    // The payload names the channels already: the card prints them as one line,
    // so the server sends names and no channel objects.
    const allowed = campaign.allowed_channels ?? [];

    // Twitch's own game page lists the same campaigns. A game without a slug has
    // no page to open, so its name stays text that goes nowhere.
    const gameSlug = campaign.game?.slug ?? '';

    return (
        <Card className="flex h-full flex-col">
            <div className={`flex flex-1 flex-col ${cardBody}`}>
                <div className="flex items-start gap-3">
                    <GameCover url={campaign.game?.box_art_url} />

                    <div className="min-w-0 flex-1">
                        <div className="flex items-start justify-between gap-2">
                            <p className={`truncate ${cardTitle}`}>{campaign.name}</p>
                            <Badge
                                tone={
                                    finished
                                        ? 'neutral'
                                        : campaign.active
                                          ? 'success'
                                          : campaign.upcoming
                                            ? 'accent'
                                            : 'neutral'
                                }
                            >
                                {t(
                                    finished
                                        ? 'inventory.filterFinished'
                                        : campaign.active
                                          ? 'inventory.filterActive'
                                          : campaign.upcoming
                                            ? 'inventory.filterUpcoming'
                                            : 'inventory.filterEnded',
                                )}
                            </Badge>
                        </div>
                        <p className={`mt-0.5 truncate ${bodyText} text-ink-soft`}>
                            {gameSlug !== '' ? (
                                <a
                                    href={twitchGameURL(gameSlug)}
                                    target="_blank"
                                    rel="noreferrer"
                                    title={t('common.openGame', { name: campaign.game?.name ?? '' })}
                                    className="underline-offset-2 hover:text-ink hover:underline"
                                >
                                    {campaign.game?.name}
                                </a>
                            ) : (
                                campaign.game?.name
                            )}
                        </p>

                        <div className="mt-1.5 flex flex-wrap gap-1">
                            {/* The server's answer, drawn as it comes: a
                                campaign whose minutes no longer fit is marked
                                here before the miner looks elsewhere. */}
                            {campaign.finishable ? null : <Badge tone="warn">{t('common.cannotFinish')}</Badge>}
                            {campaign.excluded ? <Badge tone="danger">{t('inventory.filterExcluded')}</Badge> : null}
                            {!campaign.linked && !campaign.has_badge_or_emote ? (
                                <Badge tone="warn">{t('inventory.filterUnlinked')}</Badge>
                            ) : null}
                            {campaign.has_badge_or_emote ? (
                                <Badge tone="accent">{t('inventory.badgeOrEmote')}</Badge>
                            ) : null}
                        </div>
                    </div>
                </div>

                {!campaign.linked && !campaign.has_badge_or_emote ? (
                    <p className="mt-3 text-xs text-warn-ink">
                        <Icon name="alert" className="mr-1 inline size-3.5 align-[-2px]" />
                        {t('inventory.notLinked')}
                        {campaign.link_url ? (
                            <a
                                href={campaign.link_url}
                                target="_blank"
                                rel="noreferrer"
                                className="ml-1 font-medium underline underline-offset-2 hover:text-warn-ink"
                            >
                                {t('inventory.linkAccount')}
                            </a>
                        ) : null}
                    </p>
                ) : null}

                {campaign.has_badge_or_emote ? (
                    <p className="mt-3 flex items-center gap-1.5 text-xs text-accent-ink">
                        <Icon name="gift" className="size-3.5" />
                        {t('inventory.badgeReward')}
                    </p>
                ) : null}

                {campaign.excluded ? (
                    <p className="mt-3 text-xs text-danger-ink">{t('inventory.excludedHint')}</p>
                ) : null}

                {allowed.length > 0 ? (
                    <p className="mt-3 truncate text-xs text-ink-faint">
                        {t('inventory.allowedChannels', { channels: allowed.join(', ') })}
                    </p>
                ) : null}

                {/* The drop's own ID, so a poll that reorders the list moves each
                    bar with its drop instead of animating it to another value. */}
                <ul className="mt-4 space-y-3">
                    {drops.map((drop, index) => (
                        <li
                            key={drop.id !== '' ? drop.id : `${drop.name}-${index}`}
                            className="flex items-center gap-3"
                        >
                            {/* The reward's own image. A drop can carry several,
                                and the first one stands for the row. */}
                            <GameCover size="row" url={drop.benefits[0]?.image_url} />
                            <div className="min-w-0 flex-1">
                                <p className="mb-1 truncate text-xs text-ink-soft">
                                    {drop.benefits.map((benefit) => benefit.name).join(', ') || drop.name}
                                </p>
                                <DropProgress
                                    current={drop.current_minutes}
                                    required={drop.required_minutes}
                                    claimed={drop.claimed}
                                    compact
                                />
                            </div>
                        </li>
                    ))}
                </ul>

                {campaign.drops.length > 3 ? (
                    <button
                        type="button"
                        onClick={() => setOpen(!open)}
                        className="mt-3 inline-flex items-center self-start text-xs font-medium text-accent-ink underline-offset-2 hover:underline"
                    >
                        <Icon name={open ? 'chevronUp' : 'chevronDown'} className="mr-1 size-3.5" />
                        {open ? t('inventory.showLess') : t('inventory.showMore', { count: campaign.drops.length - 3 })}
                    </button>
                ) : null}
            </div>

            <div className={`flex items-center justify-between gap-3 text-xs text-ink-faint tabular-nums ${cardFoot}`}>
                <span>
                    {t('inventory.drops', { claimed: campaign.claimed_drops, total: campaign.total_drops })}
                    {` · ${t('common.toWatch', { time: duration(campaign.remaining_minutes, t) })}`}
                </span>
                <span className="shrink-0">{t('inventory.ends', { time: stamp(campaign.ends_at) })}</span>
            </div>
        </Card>
    );
}
