import { useState } from 'react';
import { toast } from '@ui-sdk/react/toast';

import { Icon, SwapLabel, secondaryButton, type IconName } from './ui';

/** CopyButton copies a block of text and says that it did.
 *
 *  A press is the whole story: the label turns into its own past tense for a
 *  moment, and a browser that refuses the clipboard says so in a toast instead
 *  of leaving a control that looks dead. The Access panel and the Logs page
 *  both read this one control, so a copy button is the same thing wherever it
 *  appears: same shape, same words for "copied", same way of failing. */
export function CopyButton({
    text,
    label,
    copiedLabel,
    failedLabel,
    title,
    icon = 'copy',
    disabled = false,
    hideLabelOnPhone = false,
    className = '',
}: {
    text: string;
    label: string;
    /** The word the button shows after a copy lands. */
    copiedLabel: string;
    /** What the toast says when the browser refuses the clipboard. */
    failedLabel: string;
    /** Names the press on hover, and for a reader when the word is hidden. */
    title: string;
    icon?: IconName;
    disabled?: boolean;
    /** A page head on a phone has no room for the word; the title still names
     *  the press, so the control loses nothing but the label. */
    hideLabelOnPhone?: boolean;
    className?: string;
}) {
    const [copied, setCopied] = useState(false);

    const copy = async () => {
        try {
            await navigator.clipboard.writeText(text);
            setCopied(true);
            window.setTimeout(() => setCopied(false), 1500);
        } catch {
            toast.error(failedLabel);
        }
    };

    return (
        <button
            type="button"
            title={title}
            aria-label={copied ? copiedLabel : label}
            disabled={disabled}
            onClick={() => void copy()}
            className={`${secondaryButton} ${className}`}
        >
            <Icon name={icon} className="size-3.5" />
            {/* The wrapper is what waits for a wide screen. Hiding the grid
                itself would put two display utilities on one element, and which
                one wins would depend on the order the stylesheet was built. */}
            <span className={hideLabelOnPhone ? 'hidden sm:inline' : ''}>
                <SwapLabel current={copied ? copiedLabel : label} options={[copiedLabel, label]} />
            </span>
        </button>
    );
}
