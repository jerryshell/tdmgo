import { Progress, ProgressIndicator, ProgressTrack } from '@ui-sdk/react/progress';

import { useLanguage, useT } from '../i18n';
import { formatCount } from './ui';

interface Props {
    current: number;
    required: number;
    claimed?: boolean;
    compact?: boolean;
}

/** A drop progress bar with its minute count. */
export default function DropProgress({ current, required, claimed = false, compact = false }: Props) {
    const t = useT();
    const { language } = useLanguage();
    const percent = claimed ? 100 : required > 0 ? Math.min(100, Math.round((current / required) * 100)) : 0;

    return (
        <Progress value={percent} aria-label={t('drop.minutesAria', { current, required })} className="w-full">
            <div className="mb-1.5 flex items-baseline justify-between gap-2 font-mono text-xs tabular-nums">
                {/* The count grows a digit at a time; keeping it on one line
                    stops a wrap from moving the bar up and down as it does. */}
                <span className={`whitespace-nowrap ${claimed ? 'font-medium text-success-ink' : 'text-ink-soft'}`}>
                    {claimed
                        ? t('drop.claimed')
                        : t('drop.minutes', {
                              current: formatCount(Math.min(current, required), language),
                              required: formatCount(required, language),
                          })}
                </span>
                {!compact ? <span className="shrink-0 whitespace-nowrap text-ink-faint">{percent}%</span> : null}
            </div>
            <ProgressTrack className="h-1.5 w-full overflow-hidden rounded-full bg-line">
                <ProgressIndicator
                    className={`block h-full rounded-full motion-safe:transition-[width] motion-safe:duration-300 ${
                        claimed ? 'bg-success' : percent > 0 ? 'bg-accent' : 'bg-muted-dot'
                    }`}
                />
            </ProgressTrack>
        </Progress>
    );
}
