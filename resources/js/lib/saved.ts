import { useCallback, useEffect, useRef, useState } from 'react';

/** How long the tick stays on screen after a write lands. */
const VISIBLE_MS = 1600;

/** useSavedMark owns the "Saved" tick two pages show after a write. One timer
 *  lives here, so a second save does not cut the first one short, and neither
 *  page grows another copy of the same three lines. */
export function useSavedMark(): { saved: boolean; markSaved: () => void } {
    const [saved, setSaved] = useState(false);
    const timer = useRef<number | null>(null);

    const markSaved = useCallback(() => {
        setSaved(true);

        if (timer.current !== null) {
            window.clearTimeout(timer.current);
        }

        timer.current = window.setTimeout(() => setSaved(false), VISIBLE_MS);
    }, []);

    // A page that closes mid-tick leaves no timer behind.
    useEffect(
        () => () => {
            if (timer.current !== null) {
                window.clearTimeout(timer.current);
            }
        },
        [],
    );

    return { saved, markSaved };
}
