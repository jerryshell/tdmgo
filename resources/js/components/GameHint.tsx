import { HoverCard, HoverCardContent, HoverCardTrigger } from '@ui-sdk/react/hover-card';

import DropProgress from './DropProgress';
import { Icon, asideText, bodyText, cardTitle, duration, rowName } from './ui';
import { useT } from '../i18n';
import type { CampaignView } from '../lib/api';
import { CAMPAIGNS_PER_GAME } from '../lib/campaigns';
import { twitchGameLink } from '../lib/twitch';

/** The game name as the one link to its Twitch page. Twitch addresses a game
 *  by its slug, and a name with no slug yet opens Twitch's search for that
 *  name. Every name that opens Twitch reads this, so the hint, the address and
 *  the look cannot drift apart. */
export function GameLink({ name, slug, className = '' }: { name: string; slug: string; className?: string }) {
    const t = useT();
    const href = twitchGameLink(slug, name);

    if (href === null) {
        return <span className={className}>{name}</span>;
    }

    return (
        <a
            href={href}
            target="_blank"
            rel="noreferrer"
            title={t('common.openGame', { name })}
            className={`${className} underline-offset-2 hover:text-ink hover:underline`}
        >
            {name}
        </a>
    );
}

/** The game name of a channel row, with a preview of what that game is worth
 *  watching for.
 *
 *  The name is the trigger, so the card answers a question about the row it
 *  points at instead of covering it. It stays a link: Twitch's own game page is
 *  where the same campaigns are listed, so a touch screen and a screen reader
 *  lose nothing when the card never opens. A name with no slug yet opens
 *  Twitch's search for it, so no real game name is dead text. */
export default function GameHint({
    name,
    slug,
    campaigns,
    className = '',
}: {
    name: string;
    slug: string;
    campaigns: CampaignView[];
    className?: string;
}) {
    const t = useT();
    const href = twitchGameLink(slug, name);

    if (href === null) {
        return <span className={className}>{name}</span>;
    }

    return (
        <HoverCard>
            <HoverCardTrigger
                href={href}
                target="_blank"
                rel="noreferrer"
                title={t('common.openGame', { name })}
                className={`${className} underline-offset-2 hover:text-ink hover:underline`}
            >
                {name}
            </HoverCardTrigger>
            <HoverCardContent side="bottom" align="start" sideOffset={6} collisionPadding={12}>
                <CampaignPreview name={name} slug={slug} campaigns={campaigns} />
            </HoverCardContent>
        </HoverCard>
    );
}

/** What the card says: the game, and the campaigns of it that still pay out. */
function CampaignPreview({ name, slug, campaigns }: { name: string; slug: string; campaigns: CampaignView[] }) {
    const t = useT();
    const shown = campaigns.slice(0, CAMPAIGNS_PER_GAME);

    return (
        <div className="space-y-3">
            <div className="flex items-baseline justify-between gap-3">
                <p className={`min-w-0 truncate ${cardTitle}`}>
                    <GameLink name={name} slug={slug} />
                </p>
                {campaigns.length > 0 ? (
                    <span className={`shrink-0 ${asideText} tabular-nums`}>{campaigns.length}</span>
                ) : null}
            </div>

            {shown.length === 0 ? (
                <p className={`${bodyText} text-ink-soft`}>{t('dashboard.noGameCampaign')}</p>
            ) : (
                <ul className="space-y-2.5">
                    {shown.map((campaign) => {
                        // What is left to earn, or, when nothing is, the drop the
                        // campaign finished on. A finished campaign's minutes are
                        // zero, and the bar drawn from zero reads as an empty one.
                        const drop = campaign.active_drop ?? campaign.next_drop;

                        return (
                            <li key={campaign.id} className="min-w-0">
                                <div className="flex items-baseline justify-between gap-3">
                                    <p className={`min-w-0 truncate ${rowName}`}>{campaign.name}</p>
                                    <span className={`shrink-0 ${asideText} tabular-nums`}>
                                        {t('inventory.drops', {
                                            claimed: campaign.claimed_drops,
                                            total: campaign.total_drops,
                                        })}
                                    </span>
                                </div>
                                <p className={`mt-0.5 truncate ${asideText}`}>
                                    {campaign.remaining_minutes > 0
                                        ? t('common.toWatch', { time: duration(campaign.remaining_minutes, t) })
                                        : drop && drop.current_minutes < drop.required_minutes
                                          ? t('common.toWatch', { time: duration(drop.required_minutes, t) })
                                          : t('dashboard.earned')}
                                </p>
                                {drop ? (
                                    <DropProgress
                                        current={drop.current_minutes}
                                        required={drop.required_minutes}
                                        claimed={drop.claimed || drop.required_minutes <= 0}
                                        compact
                                    />
                                ) : null}
                            </li>
                        );
                    })}
                </ul>
            )}

            {campaigns.length > CAMPAIGNS_PER_GAME ? (
                <p className={`flex items-center gap-1 ${asideText}`}>
                    <Icon name="inventory" className="size-3.5" />
                    {t('dashboard.moreCampaigns', { count: campaigns.length - CAMPAIGNS_PER_GAME })}
                </p>
            ) : null}
        </div>
    );
}
