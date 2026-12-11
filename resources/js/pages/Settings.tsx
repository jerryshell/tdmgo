import { useCallback, useEffect, useRef, useState } from 'react';
import { router, usePage } from '@inertiajs/react';
import { confirm } from '@ui-sdk/react/alert-dialog';
import { Avatar, AvatarFallback } from '@ui-sdk/react/avatar';
import { Field, FieldDescription, FieldLabel } from '@ui-sdk/react/field';
import { Collapsible, CollapsiblePanel, CollapsibleTrigger } from '@ui-sdk/react/collapsible';
import { Input } from '@ui-sdk/react/input';
import {
    NumberInput,
    NumberInputControl,
    NumberInputDecrement,
    NumberInputGroup,
    NumberInputIncrement,
} from '@ui-sdk/react/number-input';
import { Switch, SwitchThumb } from '@ui-sdk/react/switch';
import { SegmentedControl, SegmentedControlItem } from '@ui-sdk/react/segmented-control';
import { toast } from '@ui-sdk/react/toast';

import { useT } from '../i18n';
import type { MessageKey } from '../lang';
import AccessPanel from '../components/AccessPanel';
import AccountPanel from '../components/AccountPanel';
import AppShell, { Card } from '../components/AppShell';
import {
    ActionButton,
    Badge,
    Icon,
    Notice,
    SavedMark,
    Section,
    StateChip,
    bodyText,
    cardBody,
    cardRow,
    cardTitle,
    field,
    pageStack,
    primaryButton,
    rowTitle,
    segmented,
    segmentedItem,
    stamp,
    textarea,
} from '../components/ui';
import { currentAccount } from '../lib/account';
import { useAccess } from '../lib/access';
import { api, type Settings as SettingsValue } from '../lib/api';
import { useLinks } from '../lib/links';
import { useSavedMark } from '../lib/saved';
import { viewHref, type SettingsView } from '../lib/settingsView';

interface Props {
    settings: SettingsValue;
    login: string;
    signIn: { signed_in: boolean; updated_at?: string | null };
    state: string;
    /** The view the address asked for; the server decides it. */
    view: SettingsView;
}

type Mode = SettingsValue['priority_mode'];

type ModeEntry = { value: Mode; label: MessageKey; hint: MessageKey };

// The two views of this page. The mining settings say how the miner works; the
// accounts view says who it mines for. A person comes to the second one when an
// account is added or signed in, which is why the everyday account switch is the
// header panel and not a page.
const views: { value: SettingsView; label: MessageKey }[] = [
    { value: 'settings', label: 'nav.settings' },
    { value: 'accounts', label: 'nav.accounts' },
];

// The two ranking strategies. "Only priority" is a scope, not a ranking, so it
// is asked as its own switch and stored as its own field; the mode names a
// strategy and nothing else.
const modes: ModeEntry[] = [
    { value: 'ending_soonest', label: 'settings.modeEndingSoonest', hint: 'settings.modeEndingSoonestHint' },
    { value: 'low_availability', label: 'settings.modeLowAvailability', hint: 'settings.modeLowAvailabilityHint' },
];

/** A labelled switch row: text on the left, the control on the right. */
function Toggle({
    checked,
    onChange,
    label,
    hint,
    readOnly = false,
}: {
    checked: boolean;
    onChange: (value: boolean) => void;
    label: string;
    hint: string;
    readOnly?: boolean;
}) {
    return (
        <label
            className={`flex items-center justify-between gap-6 py-3.5 ${readOnly ? 'cursor-default opacity-70' : 'cursor-pointer'}`}
        >
            <span className="min-w-0">
                <span className="block text-sm font-medium text-ink">{label}</span>
                <span className="mt-0.5 block text-xs leading-relaxed text-ink-soft">{hint}</span>
            </span>
            {/* The track is 20px tall. The wrapper makes the touch target a
                finger tall without moving the switch off the label's baseline;
                WebKit draws the box-shadow over the track, so it stays a ring
                only where it is wanted. */}
            <span className="-my-3 flex shrink-0 items-center py-3">
                <Switch
                    checked={checked}
                    onCheckedChange={onChange}
                    disabled={readOnly}
                    className="inline-flex h-5 w-9 shrink-0 items-center rounded-full bg-muted-dot px-0.5 transition-colors data-checked:bg-accent"
                >
                    <SwitchThumb className="size-4 rounded-full bg-surface shadow-xs transition-transform data-checked:translate-x-4" />
                </Switch>
            </span>
        </label>
    );
}

/** A stepper control: minus, a numeric field, plus. */
function Stepper({
    value,
    min,
    max,
    onChange,
    readOnly = false,
}: {
    value: number;
    min: number;
    max: number;
    onChange: (value: number) => void;
    readOnly?: boolean;
}) {
    return (
        <NumberInput
            value={value}
            min={min}
            max={max}
            readOnly={readOnly}
            onValueChange={(next) => !readOnly && onChange(next ?? min)}
        >
            <NumberInputGroup className="flex items-stretch">
                <NumberInputDecrement
                    aria-label="-"
                    disabled={readOnly}
                    className="grid w-9 shrink-0 place-items-center rounded-l-lg border border-line bg-canvas text-ink-soft hover:bg-muted disabled:opacity-40"
                >
                    &minus;
                </NumberInputDecrement>
                <NumberInputControl className="min-w-0 flex-1 border-y border-line bg-surface px-2 py-2 text-center font-mono text-sm tabular-nums text-ink focus:border-accent/60" />
                <NumberInputIncrement
                    aria-label="+"
                    disabled={readOnly}
                    className="grid w-9 shrink-0 place-items-center rounded-r-lg border border-line bg-canvas text-ink-soft hover:bg-muted disabled:opacity-40"
                >
                    +
                </NumberInputIncrement>
            </NumberInputGroup>
        </NumberInput>
    );
}

/** The name of a setting every account shares, with the badge that says so. The
 *  badge ends the row's first line, so the three rows of the section line up
 *  without a badge of its own pushing a name onto a second line. */
function SharedSettingLabel({ text }: { text: string }) {
    const t = useT();

    return (
        <FieldLabel className={`${rowTitle} flex flex-wrap items-center justify-between gap-x-2 gap-y-1`}>
            <span>{text}</span>
            <Badge className="whitespace-nowrap">{t('settings.sharedEveryAccount')}</Badge>
        </FieldLabel>
    );
}

/** The field a sign-in lands in. It takes the address Twitch redirected to, or
 * the token on its own, and the button says what it will do. */
function PasteField({
    value,
    onChange,
    onSubmit,
    disabled,
}: {
    value: string;
    onChange: (next: string) => void;
    onSubmit: () => void;
    disabled: boolean;
}) {
    const t = useT();

    return (
        <>
            <textarea
                value={value}
                onChange={(event) => onChange(event.target.value)}
                rows={3}
                spellCheck={false}
                autoComplete="off"
                autoCapitalize="off"
                autoCorrect="off"
                aria-label={t('settings.tokenPaste')}
                placeholder="https://www.twitch.tv/#access_token=…"
                className={`${textarea} font-mono text-xs`}
            />

            <div className="flex flex-wrap items-center justify-end gap-2">
                <ActionButton
                    variant="primary"
                    icon="key"
                    label={t('settings.signInWithToken')}
                    busyLabel={t('settings.validating')}
                    disabled={disabled}
                    focusableWhenDisabled
                    onClick={onSubmit}
                />
            </div>
        </>
    );
}

export default function Settings({ settings: initial, login, signIn, state, view }: Props) {
    // The sign-in link the server builds: the browser opens it, and the address
    // it lands on carries the token this page asks for.
    const { twitch_login_url: loginURL } = usePage().props as unknown as { twitch_login_url: string };
    const [settings, setSettings] = useState<SettingsValue>(initial);
    const [failure, setFailure] = useState('');
    const [tokenText, setTokenText] = useState('');
    const [tokenOpen, setTokenOpen] = useState(false);
    // The server normalizes what it stores, and an address that is still being
    // typed is not a URL. Following that echo would wipe the field under the
    // person typing it, so the field keeps its own text while it has focus.
    const [proxy, setProxy] = useState(initial.proxy ?? '');
    const proxyFocused = useRef(false);
    const t = useT();
    const { canWrite } = useAccess();
    const links = useLinks();

    // A view is a visit: the address says which one is open, so a reload and a
    // bookmark both land on the same view. The account the page shows travels
    // along, because both views read it.
    const openView = (next: SettingsView) => {
        if (next !== view) {
            router.visit(viewHref(links.settings, next, currentAccount()));
        }
    };

    // The scope and the strategy are two facts, so one switch never overwrites
    // the other: turning the scope on keeps the strategy a person picked.
    const priorityOnly = settings.priority_only;
    const ranking: Mode = settings.priority_mode;

    const setRanking = (next: Mode) => {
        apply({ ...settings, priority_mode: next });
    };

    const setPriorityOnly = (next: boolean) => {
        apply({ ...settings, priority_only: next });
    };

    // Every control applies at once. Discrete choices save immediately; text
    // and numbers wait for a pause in the typing, so a proxy address costs one
    // request instead of one per keystroke.
    const pending = useRef<number | null>(null);
    const { saved, markSaved } = useSavedMark();

    useEffect(() => {
        if (!proxyFocused.current) {
            setProxy(settings.proxy ?? '');
        }
    }, [settings.proxy]);

    const persist = useCallback(
        async (next: SettingsValue) => {
            try {
                // Games owns the two lists; sending them from here would put a
                // copy read at page load over whatever was chosen on that page.
                const { priority: _priority, exclude: _exclude, ...owned } = next;
                const stored = await api.updateSettings(owned);
                setSettings(stored);
                markSaved();
            } catch (problem) {
                setFailure(
                    problem instanceof Error && problem.message !== '' ? problem.message : t('games.saveFailed'),
                );

                // The control already showed the new value. Put back what the
                // server still holds, so the page cannot claim a setting it lost.
                try {
                    setSettings(await api.settings());
                } catch {
                    /* the message above already says the save failed */
                }
            }
        },
        [t, markSaved],
    );

    const apply = (next: SettingsValue, { debounce = false } = {}) => {
        setSettings(next);
        setFailure('');

        if (pending.current !== null) {
            window.clearTimeout(pending.current);
        }

        if (!debounce) {
            void persist(next);

            return;
        }

        pending.current = window.setTimeout(() => void persist(next), 600);
    };

    // Each action owns its own wait: the pressed button stays pending until the
    // promise settles, so no page-wide flag is needed.
    const upload = async (payload: string) => {
        setFailure('');

        try {
            const result = await api.signInWithToken(payload);
            if (result.ok) {
                toast.success(t('settings.signedInAs', { login: result.login ?? t('common.none') }));
                setTokenText('');
                setTokenOpen(false);
                // The name, the state and the sign-in facts come from the page
                // props. Asking for them again shows the new sign-in at once
                // instead of leaving "not signed in" on screen.
                router.reload();
            } else {
                setFailure(result.error ?? t('settings.tokenRejected'));
            }
        } catch (problem) {
            setFailure(
                problem instanceof Error && problem.message !== '' ? problem.message : t('settings.uploadFailed'),
            );
        }
    };

    const signOut = async () => {
        if (
            !(await confirm({
                title: t('settings.signOutConfirm'),
                description: t('settings.signOutDescription'),
                confirmLabel: t('settings.signOut'),
                cancelLabel: t('common.cancel'),
            }))
        ) {
            return;
        }

        setFailure('');

        try {
            await api.logout();
            toast.success(t('settings.signedOut'));
            router.reload();
        } catch (problem) {
            setFailure(
                problem instanceof Error && problem.message !== '' ? problem.message : t('settings.loginFailed'),
            );
        }
    };

    return (
        <AppShell title={view === 'accounts' ? t('accounts.title') : t('settings.title')}>
            {/* What the miner does, and who it mines for: one page with two
                views, so a phone carries five destinations instead of six. */}
            <div className="mb-6 max-w-sm">
                <SegmentedControl
                    value={view}
                    onValueChange={(value) => value && openView(value as SettingsView)}
                    className={segmented}
                    aria-label={t('nav.pages')}
                >
                    {views.map((item) => (
                        <SegmentedControlItem key={item.value} value={item.value} className={segmentedItem}>
                            {t(item.label)}
                        </SegmentedControlItem>
                    ))}
                </SegmentedControl>
            </div>

            {failure ? <Notice tone="error">{failure}</Notice> : null}

            <div className={pageStack}>
                {view === 'accounts' ? (
                    <>
                        <Section title={t('settings.sectionAccount')} aside={<SavedMark saved={saved} />}>
                            <Card>
                                <div className={cardBody}>
                                    {/* Who this is, and the one action the state allows. */}
                                    <div className="flex flex-wrap items-start gap-x-4 gap-y-3">
                                        <div className="flex min-w-0 flex-1 items-start gap-4">
                                            <Avatar className="grid size-11 shrink-0 place-items-center rounded-full bg-accent-soft font-mono text-lg font-semibold text-accent-ink">
                                                <AvatarFallback>
                                                    {(login || '?').slice(0, 1).toUpperCase()}
                                                </AvatarFallback>
                                            </Avatar>

                                            <div className="min-w-0 flex-1">
                                                <p className={`truncate ${cardTitle}`}>
                                                    {login || (
                                                        <span className="font-normal text-ink-soft">
                                                            {t('settings.notSignedIn')}
                                                        </span>
                                                    )}
                                                </p>
                                                <div className="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs">
                                                    <StateChip state={state} />
                                                    <span className="text-ink-faint">
                                                        {signIn?.signed_in
                                                            ? t('settings.tokenMeta', {
                                                                  time: stamp(signIn.updated_at),
                                                              })
                                                            : t('settings.tokenNone')}
                                                    </span>
                                                </div>
                                            </div>
                                        </div>

                                        {login ? (
                                            <ActionButton
                                                className="w-full sm:w-auto"
                                                icon="logout"
                                                label={t('settings.signOut')}
                                                busyLabel={t('settings.signingOut')}
                                                title={canWrite ? undefined : t('common.readOnly')}
                                                disabled={!canWrite}
                                                focusableWhenDisabled
                                                onClick={() => signOut()}
                                            />
                                        ) : (
                                            <a
                                                href={loginURL}
                                                target="_blank"
                                                rel="noreferrer"
                                                className={`${primaryButton} w-full sm:w-auto`}
                                                title={canWrite ? undefined : t('common.readOnly')}
                                            >
                                                <Icon
                                                    name="externalLink"
                                                    className="mr-1.5 inline size-3.5 align-[-2px]"
                                                />
                                                {t('settings.loginWithTwitch')}
                                            </a>
                                        )}
                                    </div>

                                    {/* Signed out, the two steps stand open: the sign-in
                                is the only thing this card is for. Signed in,
                                replacing it is a rare errand behind one click. */}
                                    {canWrite && !login ? (
                                        <div className="mt-4 border-t border-line-soft pt-4">
                                            <ol className="space-y-1.5 text-xs leading-relaxed text-ink-soft">
                                                {[
                                                    'settings.loginStep1',
                                                    'settings.loginStep2',
                                                    'settings.loginStep3',
                                                ].map((step, index) => (
                                                    <li key={step} className="flex gap-2.5">
                                                        <span className="grid size-5 shrink-0 place-items-center rounded-full bg-canvas text-[11px] font-semibold text-ink-faint tabular-nums">
                                                            {index + 1}
                                                        </span>
                                                        <span className="pt-0.5">{t(step as MessageKey)}</span>
                                                    </li>
                                                ))}
                                            </ol>
                                            <div className="mt-3 space-y-3">
                                                <PasteField
                                                    value={tokenText}
                                                    onChange={setTokenText}
                                                    onSubmit={() => upload(tokenText)}
                                                    disabled={tokenText.trim() === ''}
                                                />
                                            </div>
                                        </div>
                                    ) : null}

                                    {canWrite && login ? (
                                        <Collapsible className="mt-3" open={tokenOpen} onOpenChange={setTokenOpen}>
                                            <CollapsibleTrigger
                                                title={canWrite ? undefined : t('common.readOnly')}
                                                className={`group flex items-center gap-1.5 ${bodyText} font-medium text-ink-soft transition-colors hover:text-ink`}
                                            >
                                                <Icon
                                                    name="chevronRight"
                                                    className="size-4 text-ink-faint transition-transform group-data-open:rotate-90"
                                                />
                                                {t('settings.tokenReplace')}
                                            </CollapsibleTrigger>

                                            <CollapsiblePanel>
                                                <div className="mt-3 space-y-3">
                                                    <PasteField
                                                        value={tokenText}
                                                        onChange={setTokenText}
                                                        onSubmit={() => upload(tokenText)}
                                                        disabled={tokenText.trim() === ''}
                                                    />
                                                </div>
                                            </CollapsiblePanel>
                                        </Collapsible>
                                    ) : null}
                                </div>
                            </Card>
                        </Section>

                        {/* Running more than one account multiplies the traffic one
                            connection sends to Twitch, so the warning stands over
                            the list, where the second account is added. */}
                        <Notice tone="warning">{t('accounts.banRisk')}</Notice>

                        <Section title={t('accounts.title')}>
                            <Card>
                                <AccountPanel />
                            </Card>
                        </Section>
                    </>
                ) : (
                    <>
                        <Section title={t('settings.sectionMining')} hint={t('settings.sectionMiningHint')}>
                            <Card>
                                <div className={cardBody}>
                                    <Field>
                                        <FieldLabel className={rowTitle}>{t('settings.sectionRanking')}</FieldLabel>
                                        <SegmentedControl
                                            value={ranking}
                                            onValueChange={(value) =>
                                                canWrite && setRanking((value as Mode) ?? 'low_availability')
                                            }
                                            disabled={!canWrite}
                                            className={`mt-3 ${segmented}`}
                                            aria-label={t('settings.sectionRanking')}
                                        >
                                            {modes.map((mode) => (
                                                <SegmentedControlItem
                                                    key={mode.value}
                                                    value={mode.value}
                                                    className={segmentedItem}
                                                >
                                                    {t(mode.label)}
                                                </SegmentedControlItem>
                                            ))}
                                        </SegmentedControl>
                                        <FieldDescription className="mt-2.5 text-xs leading-relaxed text-ink-soft">
                                            {t(
                                                modes.find((mode) => mode.value === ranking)?.hint ??
                                                    'settings.modeLowAvailabilityHint',
                                            )}
                                        </FieldDescription>
                                    </Field>
                                </div>

                                <div className="divide-y divide-line-soft border-t border-line-soft px-6">
                                    <Toggle
                                        readOnly={!canWrite}
                                        checked={priorityOnly}
                                        onChange={setPriorityOnly}
                                        label={t('settings.priorityOnly')}
                                        hint={t('settings.priorityOnlyHint')}
                                    />
                                    <Toggle
                                        readOnly={!canWrite}
                                        checked={settings.enable_badges_emotes}
                                        onChange={(value) => apply({ ...settings, enable_badges_emotes: value })}
                                        label={t('settings.badgesEmotes')}
                                        hint={t('settings.badgesHint')}
                                    />
                                    <Toggle
                                        readOnly={!canWrite}
                                        checked={settings.available_drops_check}
                                        onChange={(value) => apply({ ...settings, available_drops_check: value })}
                                        label={t('settings.availableDrops')}
                                        hint={t('settings.availableDropsHint')}
                                    />
                                    {/* The warning belongs to the choice, not to the state:
                                a person reads it before flipping the switch, which
                                is the moment it can save a drop. */}
                                    <div className={cardRow}>
                                        <Notice tone="warning">{t('settings.availableDropsWarning')}</Notice>
                                    </div>
                                </div>
                            </Card>
                        </Section>

                        {canWrite ? (
                            <Section title={t('access.section')} hint={t('access.sectionHint')}>
                                <Card>
                                    <AccessPanel />
                                </Card>
                            </Section>
                        ) : null}

                        <Section title={t('settings.sectionMachine')} hint={t('settings.sectionMachineHint')}>
                            <Card>
                                <div className={`grid grid-cols-1 gap-6 sm:grid-cols-2 ${cardBody}`}>
                                    <Field>
                                        <SharedSettingLabel text={t('settings.refreshInterval')} />
                                        <Stepper
                                            readOnly={!canWrite}
                                            value={settings.refresh_interval}
                                            min={15}
                                            max={3600}
                                            onChange={(value) =>
                                                apply({ ...settings, refresh_interval: value }, { debounce: true })
                                            }
                                        />
                                        <FieldDescription className="text-xs text-ink-soft">
                                            {t('settings.refreshHint')}
                                        </FieldDescription>
                                    </Field>

                                    <Field>
                                        <SharedSettingLabel text={t('settings.connectionQuality')} />
                                        <Stepper
                                            readOnly={!canWrite}
                                            value={settings.connection_quality}
                                            min={1}
                                            max={6}
                                            onChange={(value) =>
                                                apply({ ...settings, connection_quality: value }, { debounce: true })
                                            }
                                        />
                                        <FieldDescription className="text-xs text-ink-soft">
                                            {t('settings.qualityHint')}
                                        </FieldDescription>
                                    </Field>

                                    <Field>
                                        <SharedSettingLabel text={t('settings.proxy')} />
                                        <Input
                                            type="url"
                                            value={proxy}
                                            placeholder="http://127.0.0.1:7890"
                                            onChange={(event) => {
                                                setProxy(event.target.value);
                                                apply({ ...settings, proxy: event.target.value }, { debounce: true });
                                            }}
                                            onFocus={() => {
                                                proxyFocused.current = true;
                                            }}
                                            onBlur={() => {
                                                proxyFocused.current = false;
                                                setProxy(settings.proxy ?? '');
                                            }}
                                            readOnly={!canWrite}
                                            className={field}
                                        />
                                        <FieldDescription className="text-xs text-ink-soft">
                                            {t('settings.proxyHint')}
                                        </FieldDescription>
                                    </Field>
                                </div>
                            </Card>
                        </Section>
                    </>
                )}
            </div>
        </AppShell>
    );
}
