import { useCallback, useEffect, useRef, useState } from 'react';
import { router } from '@inertiajs/react';
import { confirm } from '@ui-sdk/react/alert-dialog';
import { Avatar, AvatarFallback } from '@ui-sdk/react/avatar';
import { Button } from '@ui-sdk/react/button';
import { Field, FieldDescription, FieldLabel } from '@ui-sdk/react/field';
import { Collapsible, CollapsiblePanel, CollapsibleTrigger } from '@ui-sdk/react/collapsible';
import { FileInput, FileInputTrigger } from '@ui-sdk/react/file-input';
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
import AppShell, { Card } from '../components/AppShell';
import {
    ActionButton,
    Icon,
    Notice,
    SavedMark,
    Section,
    StateChip,
    cardBody,
    field,
    pageStack,
    rowTitle,
    secondaryButton,
    segmented,
    segmentedItem,
    stamp,
    textarea,
} from '../components/ui';
import { useAccess } from '../lib/access';
import { api, type DeviceLoginState, type Settings as SettingsValue } from '../lib/api';

interface Props {
    settings: SettingsValue;
    login: string;
    jar: { exists: boolean; bytes?: number; updated_at?: string | null };
    state: string;
}

type Mode = SettingsValue['priority_mode'];

type ModeEntry = { value: Mode; label: MessageKey; hint: MessageKey };

// The two ranking strategies. "Only priority" is a scope, not a ranking, so it
// is asked as its own switch; the stored mode still encodes both answers.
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
            <Switch
                checked={checked}
                onCheckedChange={onChange}
                disabled={readOnly}
                className="inline-flex h-5 w-9 shrink-0 items-center rounded-full bg-stone-300 px-0.5 transition-colors data-checked:bg-accent"
            >
                <SwitchThumb className="size-4 rounded-full bg-white shadow-xs transition-transform data-checked:translate-x-4" />
            </Switch>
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
                    className="grid w-9 shrink-0 place-items-center rounded-l-lg border border-line bg-canvas text-ink-soft hover:bg-stone-100 disabled:opacity-40"
                >
                    &minus;
                </NumberInputDecrement>
                <NumberInputControl className="min-w-0 flex-1 border-y border-line bg-surface px-2 py-2 text-center text-sm tabular-nums text-ink focus:border-accent/60" />
                <NumberInputIncrement
                    aria-label="+"
                    disabled={readOnly}
                    className="grid w-9 shrink-0 place-items-center rounded-r-lg border border-line bg-canvas text-ink-soft hover:bg-stone-100 disabled:opacity-40"
                >
                    +
                </NumberInputIncrement>
            </NumberInputGroup>
        </NumberInput>
    );
}

export default function Settings({ settings: initial, login, jar, state }: Props) {
    const [settings, setSettings] = useState<SettingsValue>(initial);
    const [failure, setFailure] = useState('');
    const [jarText, setJarText] = useState('');
    const [jarOpen, setJarOpen] = useState(false);
    const [deviceLogin, setDeviceLogin] = useState<DeviceLoginState | null>(null);
    // The server normalizes what it stores, and an address that is still being
    // typed is not a URL. Following that echo would wipe the field under the
    // person typing it, so the field keeps its own text while it has focus.
    const [proxy, setProxy] = useState(initial.proxy ?? '');
    const proxyFocused = useRef(false);
    const t = useT();
    const { canWrite } = useAccess();

    const priorityOnly = settings.priority_mode === 'priority_only';
    const ranking: Mode = priorityOnly ? 'low_availability' : settings.priority_mode;

    const setRanking = (next: Mode) => {
        apply({ ...settings, priority_mode: priorityOnly ? 'priority_only' : next });
    };

    const setPriorityOnly = (next: boolean) => {
        apply({ ...settings, priority_mode: next ? 'priority_only' : ranking });
    };

    // Every control applies at once. Discrete choices save immediately; text
    // and numbers wait for a pause in the typing, so a proxy address costs one
    // request instead of one per keystroke.
    const pending = useRef<number | null>(null);
    const savedTimer = useRef<number | null>(null);
    const [saved, setSaved] = useState(false);

    /** One tick at a time, so a second save does not clear the first one. */
    const markSaved = () => {
        setSaved(true);

        if (savedTimer.current !== null) {
            window.clearTimeout(savedTimer.current);
        }

        savedTimer.current = window.setTimeout(() => setSaved(false), 1600);
    };

    useEffect(() => {
        if (!proxyFocused.current) {
            setProxy(settings.proxy ?? '');
        }
    }, [settings.proxy]);

    const persist = useCallback(async (next: SettingsValue) => {
        try {
            // Games owns the two lists; sending them from here would put a
            // copy read at page load over whatever was chosen on that page.
            const { priority: _priority, exclude: _exclude, ...owned } = next;
            const stored = await api.updateSettings(owned);
            setSettings(stored);
            markSaved();
        } catch (problem) {
            setFailure(problem instanceof Error && problem.message !== '' ? problem.message : t('games.saveFailed'));

            // The control already showed the new value. Put back what the
            // server still holds, so the page cannot claim a setting it lost.
            try {
                setSettings(await api.settings());
            } catch {
                /* the message above already says the save failed */
            }
        }
    }, []);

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
            const result = await api.cookies(payload);
            if (result.ok) {
                toast.success(t('settings.signedInAs', { login: result.login ?? t('common.none') }));
                setJarText('');
                setJarOpen(false);
                // The name, the state and the jar facts come from the page
                // props. Asking for them again shows the new sign-in at once
                // instead of leaving "not signed in" on screen.
                router.reload();
            } else {
                setFailure(result.error ?? t('settings.cookieRejected'));
            }
        } catch (problem) {
            setFailure(
                problem instanceof Error && problem.message !== '' ? problem.message : t('settings.uploadFailed'),
            );
        }
    };

    const onFile = async (file: File | undefined) => {
        if (!file) {
            return;
        }

        await upload(await file.text());
    };

    const startLogin = async () => {
        setFailure('');

        try {
            setDeviceLogin(await api.startDeviceLogin());
        } catch (problem) {
            setFailure(
                problem instanceof Error && problem.message !== '' ? problem.message : t('settings.loginFailed'),
            );
        }
    };

    const cancelLogin = async () => {
        try {
            await api.cancelDeviceLogin();
        } finally {
            setDeviceLogin(null);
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

    // While the code is waiting on Twitch, follow the flow until it settles.
    useEffect(() => {
        if (!deviceLogin || deviceLogin.status === 'idle') {
            return;
        }

        if (deviceLogin.status === 'done') {
            toast.success(t('settings.signedInAs', { login: deviceLogin.login ?? t('common.none') }));
            setDeviceLogin(null);
            router.reload();

            return;
        }

        // A refusal stays on screen next to the button that caused it, so the
        // reason and the way around it are in the same place.
        if (deviceLogin.status === 'error') {
            return;
        }

        const timer = window.setInterval(async () => {
            try {
                setDeviceLogin(await api.deviceLogin());
            } catch {
                /* a failed poll keeps the flow on screen */
            }
        }, 2000);

        return () => window.clearInterval(timer);
    }, [deviceLogin, t]);

    return (
        <AppShell title={t('settings.title')}>
            {failure ? <Notice tone="error">{failure}</Notice> : null}

            <div className={pageStack}>
                <Section title={t('settings.sectionAccount')} aside={<SavedMark saved={saved} />}>
                    <Card>
                        <div className={cardBody}>
                            {/* Who this is, and the one action the state allows. */}
                            <div className="flex flex-wrap items-start gap-x-4 gap-y-3">
                                <div className="flex min-w-0 flex-1 items-start gap-4">
                                    <Avatar className="grid size-11 shrink-0 place-items-center rounded-full bg-accent-soft font-mono text-lg font-semibold text-accent-ink">
                                        <AvatarFallback>{(login || '?').slice(0, 1).toUpperCase()}</AvatarFallback>
                                    </Avatar>

                                    <div className="min-w-0 flex-1">
                                        <p className="truncate text-[15px] font-medium">
                                            {login || (
                                                <span className="font-normal text-ink-soft">
                                                    {t('settings.notSignedIn')}
                                                </span>
                                            )}
                                        </p>
                                        <div className="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs">
                                            <StateChip state={state} />
                                            <span className="text-ink-faint">
                                                {jar?.exists
                                                    ? t('settings.jarMeta', {
                                                          size: `${Math.max(1, Math.round((jar.bytes ?? 0) / 1024))} KB`,
                                                          time: stamp(jar.updated_at),
                                                      })
                                                    : t('settings.jarNone')}
                                            </span>
                                        </div>

                                        {login ? null : (
                                            <p className="mt-2 max-w-prose text-xs leading-relaxed text-ink-soft">
                                                {t('settings.loginHint')}
                                            </p>
                                        )}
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
                                    <ActionButton
                                        variant="primary"
                                        className="w-full sm:w-auto"
                                        icon="externalLink"
                                        label={t('settings.loginWithTwitch')}
                                        busyLabel={t('settings.loginStarting')}
                                        title={canWrite ? undefined : t('common.readOnly')}
                                        disabled={!canWrite}
                                        focusableWhenDisabled
                                        onClick={() => startLogin()}
                                    />
                                )}
                            </div>

                            {/* The jar is the second way in, so it waits behind one
                                click and takes no room until it is asked for. */}
                            {canWrite ? (
                                <Collapsible className="mt-3" open={jarOpen} onOpenChange={setJarOpen}>
                                    <CollapsibleTrigger
                                        title={canWrite ? undefined : t('common.readOnly')}
                                        className="group flex items-center gap-1.5 text-[13px] font-medium text-ink-soft transition-colors hover:text-ink"
                                    >
                                        <Icon
                                            name="chevronRight"
                                            className="size-4 text-ink-faint transition-transform group-data-open:rotate-90"
                                        />
                                        {login ? t('settings.jarReplace') : t('settings.jarOpen')}
                                    </CollapsibleTrigger>

                                    <CollapsiblePanel>
                                        <div className="mt-3 space-y-3">
                                            <textarea
                                                value={jarText}
                                                onChange={(event) => setJarText(event.target.value)}
                                                rows={3}
                                                spellCheck={false}
                                                autoComplete="off"
                                                autoCapitalize="off"
                                                autoCorrect="off"
                                                aria-label={t('settings.jarPaste')}
                                                placeholder='{"www.twitch.tv|": {"auth-token": {"value": "…"}}}'
                                                className={`${textarea} font-mono text-xs`}
                                            />

                                            <div className="flex flex-wrap items-center justify-between gap-2">
                                                <FileInput
                                                    accept="application/json,.jar,.txt"
                                                    onValueChange={(files) => {
                                                        const file = files?.[0];
                                                        if (file) {
                                                            void onFile(file);
                                                        }
                                                    }}
                                                >
                                                    <FileInputTrigger className={secondaryButton}>
                                                        {t('settings.cookieChoose')}
                                                    </FileInputTrigger>
                                                </FileInput>

                                                <ActionButton
                                                    variant="primary"
                                                    icon="key"
                                                    label={t('settings.signInWithJar')}
                                                    busyLabel={t('settings.validating')}
                                                    disabled={jarText.trim() === ''}
                                                    focusableWhenDisabled
                                                    onClick={() => upload(jarText)}
                                                />
                                            </div>
                                        </div>
                                    </CollapsiblePanel>
                                </Collapsible>
                            ) : null}
                        </div>

                        {/* Twitch refused the flow: say so, and point at the jar. */}
                        {deviceLogin?.status === 'error' ? (
                            <div className={`border-t border-line-soft ${cardBody}`}>
                                {/* The reason travels with the state, so a code
                                    that expired and a refusal read apart. */}
                                <Notice tone="error">
                                    {deviceLogin.error
                                        ? `${t('settings.loginRefused')} ${deviceLogin.error}`
                                        : t('settings.loginRefused')}
                                </Notice>
                            </div>
                        ) : null}

                        {/* The code is the whole answer while Twitch waits for it. */}
                        {deviceLogin?.status === 'pending' ? (
                            <div className={`border-t border-line-soft ${cardBody}`}>
                                <p className="text-[11px] font-semibold tracking-[0.14em] text-ink-faint uppercase">
                                    {t('settings.loginCodeLabel')}
                                </p>
                                <p className="mt-2 font-mono text-2xl font-semibold tracking-[0.2em] text-ink">
                                    {deviceLogin.user_code}
                                </p>
                                <p className="mt-2 text-xs text-ink-soft">{t('settings.loginCodeHint')}</p>

                                <div className="mt-4 flex flex-wrap gap-2">
                                    <a
                                        href={deviceLogin.verification_uri}
                                        target="_blank"
                                        rel="noreferrer"
                                        className={secondaryButton}
                                    >
                                        <Icon name="externalLink" className="mr-1.5 inline size-3.5 align-[-2px]" />
                                        {t('settings.loginOpen')}
                                    </a>
                                    <Button className={secondaryButton} onClick={cancelLogin}>
                                        {t('settings.cancelLogin')}
                                    </Button>
                                </div>
                            </div>
                        ) : null}
                    </Card>
                </Section>

                <Section title={t('settings.sectionMining')} hint={t('settings.sectionMiningHint')}>
                    <Card>
                        <div className="p-6">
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

                <Section title={t('settings.sectionAdvanced')} hint={t('settings.sectionAdvancedHint')}>
                    <Card>
                        <div className={`grid grid-cols-1 gap-6 sm:grid-cols-2 ${cardBody}`}>
                            <Field>
                                <FieldLabel className={rowTitle}>{t('settings.refreshInterval')}</FieldLabel>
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
                                <FieldLabel className={rowTitle}>{t('settings.connectionQuality')}</FieldLabel>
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
                                <FieldLabel className={rowTitle}>{t('settings.proxy')}</FieldLabel>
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
            </div>
        </AppShell>
    );
}
