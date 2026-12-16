import { router, usePage } from '@inertiajs/react';
import { Button } from '@ui-sdk/react/button';
import { toast } from '@ui-sdk/react/toast';
import { cloneElement, isValidElement, useState, type ReactElement, type ReactNode } from 'react';

import { useLanguage, useT, type Translate } from '../i18n';
import { coverUrl } from '../lib/cover';
import {
    colorSchemes,
    defaultColorScheme,
    knownColorScheme,
    rememberColorScheme,
    type ColorScheme,
} from '../lib/colorScheme';
import { languages, stateKey } from '../lang';
import { useAccess } from '../lib/access';
import { rememberLanguage } from '../lib/language';
import { useLinks } from '../lib/links';
import { api } from '../lib/api';

/** The stroke icon set the interface uses. Every glyph is 24x24, stroked. */
const icons: Record<string, ReactNode> = {
    dashboard: <path d="M22 12h-4l-3 9L9 3l-3 9H2" />,
    inventory: (
        <>
            <path d="M21 8l-9-5-9 5v8l9 5 9-5V8z" />
            <path d="M3 8l9 5 9-5" />
            <path d="M12 13v8" />
        </>
    ),
    games: (
        <>
            <rect x="2" y="7" width="20" height="12" rx="4" />
            <path d="M7 11v4M5 13h4" />
            <path d="M16.5 13.5h.01M19 11h.01" />
        </>
    ),
    logs: (
        <>
            <path d="M4 17l6-5-6-5" />
            <path d="M12 19h8" />
        </>
    ),
    settings: (
        <>
            <path d="M4 21v-7M4 10V3M12 21v-9M12 8V3M20 21v-5M20 12V3" />
            <path d="M1 14h6M9 8h6M17 16h6" />
        </>
    ),
    accounts: (
        <>
            <circle cx="9" cy="8" r="4" />
            <path d="M2 21c0-4 3-6 7-6s7 2 7 6" />
            <path d="M16 3.5a4 4 0 010 7" />
        </>
    ),
    logout: (
        <>
            <path d="M9 21H5a2 2 0 01-2-2V5a2 2 0 012-2h4" />
            <path d="M16 17l5-5-5-5M21 12H9" />
        </>
    ),
    clock: (
        <>
            <circle cx="12" cy="12" r="9" />
            <path d="M12 7v5l3 3" />
        </>
    ),
    plus: <path d="M12 5v14M5 12h14" />,
    edit: (
        <>
            <path d="M12 20h9" />
            <path d="M16.5 3.5a2.1 2.1 0 013 3L7 19l-4 1 1-4L16.5 3.5z" />
        </>
    ),
    trash: (
        <>
            <path d="M3 6h18" />
            <path d="M8 6V4h8v2" />
            <path d="M19 6l-1 14a2 2 0 01-2 2H8a2 2 0 01-2-2L5 6" />
            <path d="M10 11v6M14 11v6" />
        </>
    ),
    cpu: (
        <>
            <rect x="4" y="4" width="16" height="16" rx="2" />
            <path d="M9 9h6v6H9z" />
            <path d="M9 1v3M15 1v3M9 20v3M15 20v3M1 9h3M1 15h3M20 9h3M20 15h3" />
        </>
    ),
    arrowRight: <path d="M5 12h14M13 6l6 6-6 6" />,
    search: (
        <>
            <circle cx="11" cy="11" r="7" />
            <path d="M20 20l-4.2-4.2" />
        </>
    ),
    refresh: (
        <>
            <path d="M21 12a9 9 0 11-3.2-6.9" />
            <path d="M21 3v6h-6" />
        </>
    ),
    play: <path d="M7 4.5v15l13-7.5z" />,
    pause: (
        <>
            <path d="M9 4v16M15 4v16" strokeWidth={2.2} />
        </>
    ),
    swap: (
        <>
            <path d="M4 8h13M13 4l4 4-4 4" />
            <path d="M20 16H7M11 12l-4 4 4 4" />
        </>
    ),
    check: <path d="M20 6L9 17l-5-5" />,
    x: <path d="M18 6L6 18M6 6l12 12" />,
    arrowUp: <path d="M12 19V5M6 11l6-6 6 6" />,
    arrowDown: <path d="M12 5v14M6 13l6 6 6-6" />,
    chevronDown: <path d="M6 9l6 6 6-6" />,
    chevronRight: <path d="M9 6l6 6-6 6" />,
    chevronUp: <path d="M6 15l6-6 6 6" />,
    externalLink: (
        <>
            <path d="M14 4h6v6" />
            <path d="M20 4l-9 9" />
            <path d="M18 13v5a2 2 0 01-2 2H5a2 2 0 01-2-2V7a2 2 0 012-2h5" />
        </>
    ),
    save: (
        <>
            <path d="M19 21H5a2 2 0 01-2-2V5a2 2 0 012-2h11l5 5v11a2 2 0 01-2 2z" />
            <path d="M17 21v-8H7v8M7 3v5h8" />
        </>
    ),
    copy: (
        <>
            <rect x="9" y="9" width="11" height="11" rx="2" />
            <path d="M5 15V5a2 2 0 012-2h10" />
        </>
    ),
    key: (
        <>
            <circle cx="8" cy="15" r="4" />
            <path d="M10.8 12.2L20 3M17 6l2 2M14 9l2 2" />
        </>
    ),
    alert: (
        <>
            <path d="M10.3 3.9L2 18a2 2 0 001.7 3h16.6a2 2 0 001.7-3L13.7 3.9a2 2 0 00-3.4 0z" />
            <path d="M12 9v4M12 17h.01" />
        </>
    ),
    gift: (
        <>
            <path d="M20 12v9H4v-9M2 7h20v5H2zM12 22V7" />
            <path d="M12 7H7.5a2.5 2.5 0 010-5C11 2 12 7 12 7z" />
            <path d="M12 7h4.5a2.5 2.5 0 000-5C13 2 12 7 12 7z" />
        </>
    ),
    inbox: (
        <>
            <path d="M22 12h-6l-2 3h-4l-2-3H2" />
            <path d="M5.5 5.1L2 12v6a2 2 0 002 2h16a2 2 0 002-2v-6l-3.5-6.9A2 2 0 0016.8 4H7.2a2 2 0 00-1.7 1.1z" />
        </>
    ),
    sun: (
        <>
            <circle cx="12" cy="12" r="4" />
            <path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" />
        </>
    ),
    moon: <path d="M21 12.8A9 9 0 1111.2 3a7 7 0 009.8 9.8z" />,
    contrast: (
        <>
            <circle cx="12" cy="12" r="9" />
            <path d="M12 3v18" />
            <path d="M12 3a9 9 0 010 18z" fill="currentColor" stroke="none" />
        </>
    ),
    menu: <path d="M4 7h16M4 12h16M4 17h16" />,
    close: <path d="M18 6L6 18M6 6l12 12" />,
    github: (
        <path d="M9 19c-4.3 1.4-4.3-2.5-6-3m12 5v-3.5c0-1 .1-1.4-.5-2 2.8-.3 5.5-1.4 5.5-6a4.6 4.6 0 00-1.3-3.2 4.3 4.3 0 00-.1-3.2s-1-.3-3.4 1.3a11.6 11.6 0 00-6 0C6.7 2.8 5.7 3.1 5.7 3.1a4.3 4.3 0 00-.1 3.2A4.6 4.6 0 004.3 9.5c0 4.6 2.7 5.7 5.5 6-.5.4-.5.9-.5 1.5V21" />
    ),
};

/** The name of a glyph in the set above. */
export type IconName = keyof typeof icons;

/** Icon renders one of the interface glyphs. Decorative by default. */
export function Icon({ name, className = 'size-4' }: { name: IconName; className?: string }) {
    return (
        <svg
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth={1.6}
            strokeLinecap="round"
            strokeLinejoin="round"
            aria-hidden
            className={`shrink-0 ${className}`}
        >
            {icons[name]}
        </svg>
    );
}

/* One set of measurements for every page, so no page drifts from the others. */
export const pageStack = 'space-y-8';
export const cardBody = 'p-6';
export const cardRow = 'px-6 py-3.5';
export const cardRowTight = 'px-6 py-2.5';
export const cardHead = 'border-b border-line-soft px-6 py-3.5';
export const cardFoot = 'border-t border-line-soft px-6 py-3.5';
export const emptyState = 'flex flex-col items-center gap-3 px-6 py-14 text-center';

/** Controls every page borrows. */
export const primaryButton =
    'inline-flex items-center justify-center gap-1.5 rounded-lg border border-transparent bg-ink px-3.5 py-2 text-[13px] font-medium whitespace-nowrap text-on-ink shadow-xs transition-colors hover:bg-ink/90 disabled:opacity-40 disabled:cursor-not-allowed aria-disabled:opacity-40 aria-disabled:cursor-not-allowed aria-disabled:hover:bg-ink';
export const secondaryButton =
    'inline-flex items-center justify-center gap-1.5 rounded-lg border border-line bg-surface px-3.5 py-2 text-[13px] font-medium whitespace-nowrap text-ink shadow-xs transition-colors hover:bg-canvas disabled:opacity-40 disabled:cursor-not-allowed aria-disabled:opacity-40 aria-disabled:cursor-not-allowed aria-disabled:hover:bg-surface';
export const iconButton =
    'inline-grid size-8 place-items-center rounded-lg text-ink-soft transition-colors hover:bg-muted hover:text-ink disabled:opacity-30 disabled:cursor-not-allowed disabled:hover:bg-transparent aria-disabled:opacity-30 aria-disabled:cursor-not-allowed aria-disabled:hover:bg-transparent';
/** A text field. The border answers the pointer; the ring for a keyboard reader
 * comes from the base `:focus-visible` rule in `app.css`. That rule is the one
 * home of the focus ring, so no field may take the outline away. */
export const field =
    'w-full min-w-0 rounded-lg border border-line bg-surface px-3 py-2 text-sm text-ink placeholder:text-ink-faint focus:border-accent/60';
export const fieldLabel = 'mb-1.5 block text-xs font-medium text-ink-soft';
/** Multi-line text. It grows with its content, then scrolls at the limit. */
export const textarea =
    'w-full min-w-0 rounded-lg border border-line bg-surface px-3 py-2.5 text-sm leading-relaxed text-ink placeholder:text-ink-faint focus:border-accent/60 [field-sizing:content] max-h-80 resize-none';
/** A control at the end of a list row. Smaller than a page action, so the name
 *  beside it keeps the room it needs on a phone. */
export const rowAction = 'shrink-0 px-2.5 py-1 text-xs';

/** The dot between two facts that wrap on a phone. Below sm it steps out of
 *  the line, so a wrapped row never ends with a separator that leads nowhere. */
export function Dot() {
    return (
        <span aria-hidden className="hidden sm:inline">
            ·
        </span>
    );
}

/** A caption that sits beside a checkbox or a switch, not above a field. The
 *  vertical padding makes the whole caption a finger target, because the label
 *  is what a tap actually lands on. */
export const controlLabel = '-my-1 flex cursor-pointer items-center gap-1.5 py-1 text-xs font-medium text-ink-soft';
/** A two- or three-way choice, drawn as a track with one raised item. */
export const segmented = 'flex w-full rounded-lg border border-line bg-muted p-1';
export const segmentedItem =
    'flex-1 justify-center rounded-md px-3 py-1.5 text-center text-[13px] text-ink-soft transition-colors data-checked:bg-surface data-checked:font-semibold data-checked:text-ink data-checked:shadow-sm data-checked:ring-1 data-checked:ring-ink/10';
/** The size of a sentence inside a card: a name, a game, a fact. A page adds
 *  the colour or the weight it needs and never the number. */
export const bodyText = 'text-[13px]';
/** The application's name, wherever the chrome writes it. */
export const wordmark = 'text-[15px] font-semibold tracking-[-0.01em] whitespace-nowrap';

/* The chrome's own measurements: the panel an account opens, the mark it wears,
   and the tab bar a phone reaches the pages with. Declared here like every
   other measurement, so the shell asks for a role and never for a number. */
export const drawerPanel = 'w-[19rem] max-w-[86vw]';
export const avatarMark = 'text-[11px] font-semibold leading-none';
export const tabLabel = 'text-[10px] font-medium';
/** The room a phone's own gesture bar needs under the tab bar. */
export const tabBarInset = 'pb-[env(safe-area-inset-bottom)]';
/** A card's own title, one step above `bodyText`. */
export const cardTitle = 'text-[15px] font-medium leading-snug text-ink';
/** What a section says beside its title: a count, a deadline, a total. */
export const asideText = 'text-xs text-ink-faint';
/** The name of a setting, with its explanation underneath. */
export const rowTitle = 'text-[13px] font-medium text-ink';
/** A row in a list: what it names, and the quiet line under it. Both cards
 *  that draw rows read these, so a row is the same height in either column and
 *  the two columns line up down the page. */
export const rowName = 'truncate text-[13px] leading-[19px] font-medium text-ink';
export const rowMeta = 'mt-0.5 truncate text-[11px] leading-4 text-ink-faint';
/** A row's quiet line as pieces: the name gives up room first, the fact beside
 *  it stays whole, so a count or a place never ends in an ellipsis. */
export const rowMetaSplit = 'mt-0.5 flex min-w-0 items-center gap-1 text-[11px] leading-4 text-ink-faint';
/** The quiet line under a row's name that wraps, for a sentence a reader must
 *  be able to finish, such as why the miner kept a campaign. */
export const rowNote = 'mt-0.5 text-[11px] leading-4 text-ink-faint';
/** A line of the log: a value read as data, so mono, one step under prose, and
 *  an integer line height so an expanded message keeps the rows on the grid. */
export const logText = 'font-mono text-[12px] leading-[18px]';

/* Box art: one box wherever a cover appears, and the pixels it asks Twitch's
   CDN for. The request is twice the box, so a phone with a 2x screen gets its
   own pixels and never the 600x800 original.

   The row's box is shorter than the two lines a row already draws (`rowName`
   over `rowMeta`, 37px), so a cover adds a picture and no height, and a phone
   shows the same 26px as a desktop. The request is a size Twitch serves for
   its own directory, and a hundred of them stay small. */
const coverBox = 'h-16 w-12';
const coverPixels = { width: 96, height: 128 };
const coverRowBox = 'h-9 w-[26px]';
const coverRowPixels = { width: 52, height: 72 };

/** GameCover draws the art of the game a card or a row belongs to, at the size
 *  the thing it sits in draws. It is decorative: the name beside it is the
 *  fact, so a screen reader reads that and not the picture. A game with no
 *  art, or one the CDN cannot answer for, keeps the box as an empty mark, so
 *  no row loses its shape. */
export function GameCover({ url, size = 'card' }: { url?: string; size?: 'card' | 'row' }) {
    const [broken, setBroken] = useState(false);
    const box = size === 'row' ? coverRowBox : coverBox;
    const pixels = size === 'row' ? coverRowPixels : coverPixels;
    const source = broken ? '' : coverUrl(url ?? '', pixels.width, pixels.height);

    if (source === '') {
        return <span aria-hidden className={`${box} shrink-0 rounded-md bg-canvas`} />;
    }

    return (
        <img
            src={source}
            alt=""
            loading="lazy"
            decoding="async"
            onError={() => setBroken(true)}
            className={`${box} shrink-0 rounded-md object-cover`}
        />
    );
}

/** Who you are, when the miner asks for a token: the role, and the way out of
 * this browser. Hidden while access control is off, because there is nothing to
 * say and nothing to sign out of. */
export function AccessBadge({ className = '' }: { className?: string }) {
    const t = useT();
    const links = useLinks();
    const { role, name, enabled } = useAccess();
    const [busy, setBusy] = useState(false);

    if (!enabled) {
        return null;
    }

    const leave = async () => {
        setBusy(true);

        try {
            await api.signOut();
            router.visit(links.access);
        } catch {
            // A failed request used to leave the page exactly as it was, which
            // reads as a dead control. Say so instead.
            toast.error(t('access.signOutFailed'));
        } finally {
            setBusy(false);
        }
    };

    return (
        <div className={`flex items-center gap-2 ${className}`}>
            <RoleBadge role={role} title={name} />

            {/* The text is 16px tall, which is half a finger. Padding carries
                the target and the negative margin keeps the row's height. */}
            <button
                type="button"
                onClick={() => void leave()}
                disabled={busy}
                title={t('access.signOutHint')}
                className="-my-2 shrink-0 py-2 text-xs whitespace-nowrap text-ink-faint underline-offset-2 transition-colors hover:text-ink hover:underline disabled:opacity-60"
            >
                {t('access.signOut')}
            </button>
        </div>
    );
}

/** The interface language. Every account shares it, so it sits in the chrome,
 * not on a page that belongs to one account. */
export function LanguageSwitch({ className = '' }: { className?: string }) {
    const { language, t, setLanguage } = useLanguage();

    /** The page redraws at once, and the choice is kept in a cookie, which is
     * where every later page reads it. A guest can choose a language too: this
     * is a preference of the reader, not an operation on the miner, so it needs
     * no permission and cannot fail on one.
     *
     * There is no busy flag on purpose. Writing a cookie is immediate, and a
     * flag that is set without a path back leaves both buttons dead after the
     * first press, which is how this one broke once. */
    const choose = (code: string) => {
        if (code === language) {
            return;
        }

        setLanguage(code);
        rememberLanguage(code);
    };

    return (
        <div
            /* oxlint-disable-next-line jsx-a11y/prefer-tag-over-role --
               a row of buttons has no semantic element of its own, and a
               fieldset would draw a frame around the language switch. */
            role="group"
            aria-label={t('common.language')}
            title={t('common.languageHint')}
            className={`flex shrink-0 items-center gap-0.5 rounded-lg border border-line bg-surface p-0.5 ${className}`}
        >
            {languages.map((item) => {
                const active = item.code === language;

                return (
                    <button
                        key={item.code}
                        type="button"
                        lang={item.code}
                        aria-pressed={active}
                        onClick={() => choose(item.code)}
                        className={`rounded-md px-2 py-1 text-xs transition-colors ${
                            active ? 'bg-canvas font-medium text-ink' : 'text-ink-faint hover:bg-canvas hover:text-ink'
                        }`}
                    >
                        {item.short}
                    </button>
                );
            })}
        </div>
    );
}

/** The reader's choice of colour scheme: a row of three, the same shape as the
 *  language switch beside it. The choice goes into a cookie the server reads,
 *  so the next page arrives already painted, and the attribute is set here at
 *  once so the current page turns without waiting for a load. A guest may pick
 *  one: it is a preference of the reader, not an operation on the miner. */
export function ColorSchemeSwitch({ className = '' }: { className?: string }) {
    const t = useT();
    const { color_scheme: initial } = usePage().props as unknown as { color_scheme?: string };

    // The server's answer is the truth, and the reader's press is the newer
    // truth until the next page arrives. The press is kept beside it instead of
    // copied into it, so nothing has to run after a render to stay in step.
    const fromServer = knownColorScheme(initial) ?? defaultColorScheme;
    const [pressed, setPressed] = useState<ColorScheme | null>(null);
    const [lastServer, setLastServer] = useState(fromServer);

    if (lastServer !== fromServer) {
        // A navigation replaced the page's own answer, so the press is spent.
        setLastServer(fromServer);
        setPressed(null);
    }

    const scheme = pressed ?? fromServer;

    const choose = (next: ColorScheme) => {
        if (next === scheme) {
            return;
        }

        setPressed(next);
        rememberColorScheme(next);
    };

    return (
        <div
            /* oxlint-disable-next-line jsx-a11y/prefer-tag-over-role --
               a row of buttons has no semantic element of its own, and a
               fieldset would draw a frame around the switch. */
            role="group"
            aria-label={t('common.colorScheme')}
            title={t('common.colorSchemeHint')}
            className={`flex shrink-0 items-center gap-0.5 rounded-lg border border-line bg-surface p-0.5 ${className}`}
        >
            {colorSchemes.map((item) => {
                const active = item === scheme;

                return (
                    <button
                        key={item}
                        type="button"
                        aria-pressed={active}
                        title={t(`common.scheme_${item}`)}
                        onClick={() => choose(item)}
                        className={`rounded-md px-2 py-1 text-xs transition-colors ${
                            active ? 'bg-canvas font-medium text-ink' : 'text-ink-faint hover:bg-canvas hover:text-ink'
                        }`}
                    >
                        <Icon name={schemeIcon[item]} className="size-3.5" />
                        <span className="sr-only">{t(`common.scheme_${item}`)}</span>
                    </button>
                );
            })}
        </div>
    );
}

/** The mark each scheme wears. A sun, a moon, and a half-filled disc for the
 *  device's own choice. */
const schemeIcon: Record<ColorScheme, IconName> = {
    light: 'sun',
    dark: 'moon',
    system: 'contrast',
};

/** A ring that turns while something is running. */
export function Spinner({ className = '' }: { className?: string }) {
    return (
        <svg className={`animate-spin ${className}`} viewBox="0 0 24 24" fill="none" aria-hidden>
            <circle cx="12" cy="12" r="9" stroke="currentColor" strokeOpacity="0.25" strokeWidth="3" />
            <path d="M21 12a9 9 0 0 0-9-9" stroke="currentColor" strokeWidth="3" strokeLinecap="round" />
        </svg>
    );
}

/** A button that runs one action. Returning a Promise from the press keeps it
 * pending: it ignores further presses, keeps focus, and tells screen readers it
 * is busy, which a disabled button cannot do. */
export function ActionButton({
    variant = 'secondary',
    icon,
    label,
    busyLabel,
    className = '',
    ...props
}: Omit<React.ComponentProps<typeof Button>, 'children' | 'className'> & {
    variant?: 'primary' | 'secondary';
    icon?: string;
    label: string;
    busyLabel?: string;
    className?: string;
}) {
    const t = useT();
    const look = variant === 'primary' ? primaryButton : secondaryButton;

    return (
        <Button {...props} className={`${look} ${className}`} pendingAnnouncement={t('common.working')}>
            {(state) => {
                if (state.pending) {
                    return (
                        <>
                            <Spinner className="mr-1.5 size-3.5" />
                            {busyLabel ?? label}
                        </>
                    );
                }

                return (
                    <>
                        {icon ? <Icon name={icon} className="mr-1.5 inline size-3.5 align-[-2px]" /> : null}
                        {label}
                    </>
                );
            }}
        </Button>
    );
}

/** A search field: the mark says what it does, the clear button undoes it.
 * Three pages had grown their own copy of this markup. */
export function SearchField({
    value,
    onChange,
    label,
    className = '',
    size = 'normal',
}: {
    value: string;
    onChange: (value: string) => void;
    label: string;
    className?: string;
    size?: 'normal' | 'compact';
}) {
    const t = useT();
    const inset = size === 'compact' ? 'left-2.5' : 'left-3';
    const mark = size === 'compact' ? 'size-3.5' : 'size-4';

    return (
        <div className={`relative ${className}`}>
            <Icon
                name="search"
                className={`pointer-events-none absolute top-1/2 ${inset} ${mark} -translate-y-1/2 text-ink-faint`}
            />
            <input
                type="search"
                value={value}
                onChange={(event) => onChange(event.target.value)}
                placeholder={label}
                aria-label={label}
                autoComplete="off"
                spellCheck={false}
                className={`${field} ${size === 'compact' ? 'pl-8 text-xs' : 'pl-9'} [&::-webkit-search-cancel-button]:appearance-none`}
            />
            {value ? (
                <button
                    type="button"
                    onClick={() => onChange('')}
                    aria-label={t('common.clear')}
                    className={`absolute top-1/2 ${size === 'compact' ? 'right-1.5' : 'right-2'} grid size-5 -translate-y-1/2 place-items-center rounded-full text-ink-faint transition-colors hover:bg-canvas hover:text-ink`}
                >
                    <Icon name="x" className="size-3.5" />
                </button>
            ) : null}
        </div>
    );
}

/** A labelled control: the name above, an explanation under it, and an error
 * where the reader is looking. The ids tie them together for a screen reader,
 * which is the part a hand-written label keeps forgetting. */
export function FormField({
    id,
    label,
    hint,
    error,
    children,
    className = '',
}: {
    id: string;
    label: string;
    hint?: string;
    error?: string;
    children: ReactNode;
    className?: string;
}) {
    // The control has to point at the sentence that explains it, or a screen
    // reader reads the field alone and the error goes unheard.
    const describedBy = error ? `${id}-error` : hint ? `${id}-hint` : undefined;
    const control =
        isValidElement(children) && describedBy
            ? cloneElement(children as ReactElement<Record<string, unknown>>, {
                  'aria-describedby': describedBy,
                  'aria-invalid': error ? true : undefined,
              })
            : children;

    return (
        <div className={className}>
            <label htmlFor={id} className={fieldLabel}>
                {label}
            </label>
            {control}
            {error ? (
                <p
                    id={`${id}-error`}
                    aria-live="polite"
                    className="mt-1.5 flex items-center gap-1.5 text-xs text-danger-ink"
                >
                    <Icon name="alert" className="size-3.5" />
                    {error}
                </p>
            ) : hint ? (
                <p id={`${id}-hint`} className="mt-1.5 text-xs text-ink-faint">
                    {hint}
                </p>
            ) : null}
        </div>
    );
}

/** A short label. The tone carries the meaning, the shape stays the same. */
export function Badge({
    tone = 'neutral',
    children,
    className = '',
    title,
}: {
    tone?: 'neutral' | 'accent' | 'success' | 'warn' | 'danger';
    children: ReactNode;
    className?: string;
    title?: string;
}) {
    const tones = {
        neutral: 'bg-muted text-ink-soft',
        accent: 'bg-accent-soft text-accent-ink',
        success: 'bg-success-soft text-success-ink',
        warn: 'bg-warn-soft text-warn-ink',
        danger: 'bg-danger-soft text-danger-ink',
    };

    return (
        <span
            title={title}
            // leading-none keeps a badge shorter than the line it sits on: a
            // 16.5px line-height made the row it shared one pixel taller than
            // the row beside it.
            className={`inline-flex shrink-0 items-center gap-1 rounded-full px-2 py-0.5 text-[11px] leading-none font-medium tabular-nums ${tones[tone]} ${className}`}
        >
            {children}
        </span>
    );
}

/** A label that swaps between two words. Every word it can show shares one
 * cell, so the control keeps its width and the neighbours never move. */
export function SwapLabel({ current, options }: { current: string; options: string[] }) {
    return (
        <span className="inline-grid">
            {options.map((option) => (
                <span key={option} className="invisible col-start-1 row-start-1">
                    {option}
                </span>
            ))}
            <span className="col-start-1 row-start-1">{current}</span>
        </span>
    );
}

/** A placeholder that keeps the shape of what is coming. It is used where a
 * page waits on a request it did not make before it drew. */
export function Skeleton({ className = '' }: { className?: string }) {
    return <span aria-hidden className={`block rounded-md bg-line-soft motion-safe:animate-pulse ${className}`} />;
}

/** Rows of text, waiting for the data that will fill them. */
export function SkeletonRows({ rows = 3, className = '' }: { rows?: number; className?: string }) {
    return (
        <div className={`space-y-3 ${className}`} aria-hidden>
            {Array.from({ length: rows }, (_, index) => (
                <Skeleton key={index} className={`h-4 ${index === rows - 1 ? 'w-2/3' : 'w-full'}`} />
            ))}
        </div>
    );
}

/** The role, in a tag whose width does not change with the word in it. */
export function RoleBadge({ role, title }: { role: string; title?: string }) {
    const t = useT();

    return (
        <Badge tone={role === 'admin' ? 'accent' : 'neutral'} title={title} className="min-w-14 justify-center">
            {role === 'admin' ? t('access.roleAdmin') : t('access.roleGuest')}
        </Badge>
    );
}

/** Nothing to show: a mark, a name for the state, and optionally what to do. */
export function Empty({
    icon,
    title,
    hint,
    action,
    className = '',
}: {
    icon?: string;
    title: string;
    hint?: string;
    action?: ReactNode;
    className?: string;
}) {
    return (
        <div className={`${emptyState} ${className}`}>
            {icon ? (
                <span className="grid size-12 place-items-center rounded-2xl bg-canvas text-ink-faint">
                    <Icon name={icon} className="size-6" />
                </span>
            ) : null}
            <p className="text-sm font-medium text-balance text-ink">{title}</p>
            {hint ? <p className="max-w-sm text-xs leading-relaxed text-pretty text-ink-soft">{hint}</p> : null}
            {action}
        </div>
    );
}

/** A quiet tick that appears after a write lands. It keeps its space, so the
 * line it sits on never moves. */
export function SavedMark({ saved }: { saved: boolean }) {
    const t = useT();

    return (
        <span
            aria-live="polite"
            className={`flex items-center gap-1.5 text-xs font-medium text-success-ink transition-opacity ${saved ? 'opacity-100' : 'opacity-0'}`}
        >
            <Icon name="check" className="size-3.5" />
            {t('common.saved')}
        </span>
    );
}

/** Section groups a titled block, so every page spaces and labels it the same
 *  way. */
export function Section({
    title,
    hint,
    aside,
    children,
    className = '',
}: {
    title: ReactNode;
    /** One line under the title that says what the block covers. */
    hint?: ReactNode;
    aside?: ReactNode;
    children: ReactNode;
    className?: string;
}) {
    return (
        <section className={className}>
            <SectionTitle aside={aside}>{title}</SectionTitle>
            {hint ? <p className="-mt-1 mb-3 text-xs text-ink-faint">{hint}</p> : null}
            {children}
        </section>
    );
}

/** The small all-caps label above a block, and the one place its treatment is
 *  written. Letter spacing and capitals are how Latin text reads as a label;
 *  Chinese has neither, so there the same classes only pull the two characters
 *  of 频道 apart. The reader's language picks which one applies. */
export function useSectionLabel(): string {
    const { language } = useLanguage();

    return language === 'en'
        ? 'text-[11px] font-semibold tracking-[0.12em] text-ink-faint uppercase'
        : 'text-[11px] font-semibold text-ink-faint';
}

/** SectionTitle is the label above a surface with room for an aside. */
export function SectionTitle({ children, aside }: { children: ReactNode; aside?: ReactNode }) {
    return (
        <div className="mb-3 flex items-baseline justify-between gap-3">
            <h2 className={useSectionLabel()}>{children}</h2>
            {aside}
        </div>
    );
}

/** A banner for async results and standing warnings. Announces itself to
 *  screen readers. */
export function Notice({ tone, children }: { tone: 'success' | 'warning' | 'error'; children: ReactNode }) {
    const looks = {
        success: { look: 'border-success/25 bg-success-soft text-success-ink', mark: '✓' },
        warning: { look: 'border-warn-ink/20 bg-warn-soft text-warn-ink', mark: '!' },
        error: { look: 'border-danger/25 bg-danger-soft text-danger-ink', mark: '!' },
    }[tone];

    return (
        <p
            aria-live="polite"
            className={`mb-5 flex items-start gap-2 rounded-xl border px-4 py-3 text-sm ${looks.look}`}
        >
            <span aria-hidden className="mt-px font-semibold">
                {looks.mark}
            </span>
            <span className="min-w-0">{children}</span>
        </p>
    );
}

/** LED color per miner state, tuned for paper. */
const stateDot: Record<string, string> = {
    watching: 'bg-success',
    fetching: 'bg-accent',
    idle: 'bg-muted-dot',
    stopped: 'bg-warn-ink',
    error: 'bg-danger',
    logged_out: 'bg-muted-dot',
};

/** StateDot is the LED for a miner state. The watching state pulses. */
export function StateDot({ state, className = '' }: { state: string; className?: string }) {
    return (
        <span
            aria-hidden
            className={`size-1.5 shrink-0 rounded-full ${stateDot[state] ?? 'bg-muted-dot'} ${
                state === 'watching' ? 'motion-safe:animate-pulse' : ''
            } ${className}`}
        />
    );
}

/** StateChip is the LED plus the translated state, in one pill. */
export function StateChip({ state }: { state: string }) {
    const t = useT();
    const live = state === 'watching';

    return (
        <span
            className={`inline-flex items-center gap-1.5 rounded-full px-2 py-0.5 text-xs font-medium ${
                live ? 'bg-success-soft text-success-ink' : 'bg-muted text-ink-soft'
            }`}
        >
            <StateDot state={state} />
            {t(stateKey(state))}
        </span>
    );
}

/** The repository, the licence and the disclaimer. It ends every page,
 * including the one a caller sees before they have an identity. */
export const repository = 'https://github.com/jerryshell/tdmgo';

export function SiteFooter({ className = '' }: { className?: string }) {
    const t = useT();
    // The build names itself, so the footer reports the binary that is running
    // instead of a number the interface would have to keep in step by hand.
    const version = usePage<{ version: string }>().props.version;

    return (
        <footer
            className={`flex flex-col gap-3 border-t border-line pt-6 text-xs text-ink-faint sm:flex-row sm:items-center sm:justify-between ${className}`}
        >
            <p className="flex flex-wrap items-center gap-x-3 gap-y-1">
                {/* A footer link is still a finger target: -my-2 with py-2
                    keeps the line as short as the text while giving the tap a
                    full size. The negative margin cancels the padding's
                    height, so the page does not move. */}
                <a
                    href={repository}
                    target="_blank"
                    rel="noreferrer"
                    className="-my-2 inline-flex items-center gap-1.5 py-2 underline-offset-2 hover:text-ink hover:underline"
                >
                    <Icon name="github" className="size-3.5" />
                    {repository.replace('https://github.com/', '')}
                </a>
                <a
                    href={`${repository}/blob/main/LICENSE`}
                    target="_blank"
                    rel="noreferrer"
                    className="-my-2 py-2 underline-offset-2 hover:text-ink hover:underline"
                >
                    {t('app.license')}
                </a>
                <span className="font-mono">{version}</span>
            </p>
            <p>{t('app.disclaimer')}</p>
        </footer>
    );
}

/** Formats a whole count for the reader. Counts below a million keep their
 *  digits with the language's grouping; larger ones are compact ("1.2B",
 *  "12.3亿") so a huge total still fits the cell it owns on a phone. */
export function formatCount(value: number, language: string): string {
    if (!Number.isFinite(value)) {
        return '0';
    }

    if (Math.abs(value) >= 1_000_000) {
        return new Intl.NumberFormat(language, { notation: 'compact', maximumFractionDigits: 1 }).format(value);
    }

    return new Intl.NumberFormat(language, { maximumFractionDigits: 0 }).format(value);
}

/** The exact digits of a count, grouped for the language. A compact count keeps
 *  this in its title, so the full value is still one hover away. */
export function exactCount(value: number, language: string): string {
    if (!Number.isFinite(value)) {
        return '0';
    }

    return new Intl.NumberFormat(language, { maximumFractionDigits: 0 }).format(value);
}

/** The first visible character of a name, kept whole: slicing a string at one
 *  UTF-16 unit splits an emoji in half and leaves a lone surrogate on screen. */
export function initialOf(name: string): string {
    const trimmed = name.trim();
    if (trimmed === '') {
        return '';
    }

    if (typeof Intl !== 'undefined' && 'Segmenter' in Intl) {
        const first = new Intl.Segmenter(undefined, { granularity: 'grapheme' })
            .segment(trimmed)
            [Symbol.iterator]()
            .next();
        if (first && !first.done) {
            return first.value.segment;
        }
    }

    return Array.from(trimmed)[0] ?? '';
}

/** Formats minutes as "2h 15m", in the language's own units. The unit is a
 *  word, so it comes from the catalog like every other word: a Chinese reader
 *  gets 2 小时 15 分钟, not Latin letters in the middle of a sentence. */
export function duration(minutes: number, t: Translate): string {
    const unit = (key: 'common.hoursShort' | 'common.minutesShort', value: number) => t(key, { value });

    if (!Number.isFinite(minutes) || minutes <= 0) {
        return unit('common.minutesShort', 0);
    }

    const hours = Math.floor(minutes / 60);
    const rest = Math.round(minutes % 60);

    return hours > 0
        ? `${unit('common.hoursShort', hours)} ${unit('common.minutesShort', rest)}`
        : unit('common.minutesShort', rest);
}

/** A caption above a number, in a row of them: the pair reads as one cell, so
 *  the label keeps its own treatment and the page never writes it again. */
export const metricCell = 'bg-surface px-5 py-4';
export const metricLabel = 'text-[11px] font-medium text-ink-faint';
export const metricValue = 'mt-0.5 font-mono text-xl font-semibold tracking-tight tabular-nums text-ink';

/** The lead row of a card: one live line and the controls that change it. It
 *  carries less room than a card body, so it reads as a status bar and not as
 *  content, and the same side inset as the rows under it, so the state above
 *  and the campaign below start on one edge. */
export const cardLead = 'px-6 py-4';

/** Formats an ISO timestamp for display in the local time zone. */
export function stamp(value: string | null | undefined): string {
    if (!value) {
        return '—';
    }

    const date = new Date(value);
    if (Number.isNaN(date.getTime()) || date.getUTCFullYear() < 2000) {
        return '—';
    }

    return date.toLocaleString(undefined, { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' });
}

/** How long ago a timestamp was, in the reader's units. A stamp that is older
 *  than a day, or ahead of the clock, falls back to the date: "3 天前" in a row
 *  of a dozen claims says less than the day it happened. The caller keeps the
 *  exact time in the title, so nothing is lost.
 *
 * A missing or zero stamp answers with an empty string, not a dash: the caller
 * draws nothing for it, and a status line ending in "· —" reports a heartbeat
 * that never happened. */
export function elapsed(value: string | null | undefined, t: Translate): string {
    if (!value) {
        return '';
    }

    const at = new Date(value).getTime();
    if (Number.isNaN(at) || new Date(at).getUTCFullYear() < 2000) {
        return '';
    }

    const minutes = Math.floor((Date.now() - at) / 60_000);

    if (minutes < 1) {
        return t('common.justNow');
    }

    if (minutes < 60) {
        return t('common.minutesAgo', { count: minutes });
    }

    if (minutes < 24 * 60) {
        return t('common.hoursAgo', { count: Math.floor(minutes / 60) });
    }

    return stamp(value);
}
