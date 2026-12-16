import { router, usePage } from '@inertiajs/react';
import {
    Command,
    CommandEmpty,
    CommandGroup,
    CommandGroupLabel,
    CommandInput,
    CommandItem,
    CommandList,
} from '@ui-sdk/react/command';
import { useEffect, useRef } from 'react';

import { Icon, useSectionLabel } from './ui';
import { useLanguage } from '../i18n';
import { useAccess } from '../lib/access';
import { languages } from '../lang';
import { api, type AccountSummary } from '../lib/api';
import { rememberLanguage } from '../lib/language';
import { pages, useLinks } from '../lib/links';

/** A command palette: one field over every destination and every action, so a
 * keyboard reaches anything without a tour of the page. */
export default function CommandPalette({
    open,
    onClose,
    withAccount,
}: {
    open: boolean;
    onClose: () => void;
    /** Adds the account the page shows, so a jump made here does not move the
     *  person to another account and start a second visit. */
    withAccount: (href: string) => string;
}) {
    const { t, language, setLanguage } = useLanguage();
    const sectionLabel = useSectionLabel();
    const { canWrite, enabled: accessOn } = useAccess();
    const { accounts } = usePage().props as unknown as { accounts?: AccountSummary[] };
    const links = useLinks();

    // A page without an account sends the visitor to the settings page, where
    // one is added, so the palette offers only what can open. The three mining
    // actions have nothing to act on either.
    const hasAccount = (accounts?.length ?? 0) > 0;
    const destinations = pages.map((page) => ({ ...page, href: links[page.name] }));
    const places = hasAccount ? destinations : destinations.filter((item) => item.name === 'settings');
    const input = useRef<HTMLDivElement>(null);

    // Escape closes, and focus starts in the field.
    useEffect(() => {
        if (!open) {
            return;
        }

        const onKey = (event: KeyboardEvent) => {
            if (event.key === 'Escape') {
                onClose();
            }
        };

        window.addEventListener('keydown', onKey);
        const timer = window.setTimeout(() => {
            input.current?.querySelector('input')?.focus();
        }, 30);

        return () => {
            window.removeEventListener('keydown', onKey);
            window.clearTimeout(timer);
        };
    }, [open, onClose]);

    if (!open) {
        return null;
    }

    const run = (value: string) => {
        const [kind, rest] = value.split(':');

        switch (kind) {
            case 'go':
                // Picking the page you are on would rebuild it for nothing: the
                // content, the scroll position and the state would all be lost.
                if (rest.split('?')[0] !== window.location.pathname) {
                    router.visit(rest);
                }
                break;
            case 'account': {
                const href = `${links.dashboard}?account=${rest}`;
                if (new URLSearchParams(window.location.search).get('account') !== rest) {
                    router.visit(href);
                }
                break;
            }
            case 'stop':
                void api.stop();
                break;
            case 'start':
                void api.start();
                break;
            case 'reload':
                void api.refresh();
                break;
            case 'language':
                rememberLanguage(rest);
                setLanguage(rest);
                break;
            case 'signout':
                void api.signOut().then(() => router.visit(links.access));
                break;
        }

        onClose();
    };

    return (
        <div className="fixed inset-0 z-50 flex items-start justify-center px-4 pt-[12vh]">
            <button
                type="button"
                aria-label={t('common.close')}
                onClick={onClose}
                className="fixed inset-0 bg-ink/25 backdrop-blur-[2px]"
            />

            <div
                ref={input}
                className="relative w-full max-w-lg overflow-hidden rounded-2xl border border-line bg-surface shadow-[var(--shadow-pop)]"
            >
                <Command onAction={run} autoHighlight className="block">
                    {/* The field is the whole row, so the row says it has focus:
                        a ring around the input itself would sit inside the
                        palette and fight its own edge. */}
                    <div className="flex items-center gap-2 border-b border-line-soft px-3.5 transition-colors focus-within:border-accent/50">
                        <Icon name="search" className="size-4 shrink-0 text-ink-faint" />
                        <CommandInput
                            aria-label={t('command.search')}
                            placeholder={t('command.search')}
                            className="h-12 w-full border-0 bg-transparent text-sm text-ink placeholder:text-ink-faint focus-visible:shadow-none focus-visible:outline-none"
                        />
                    </div>

                    <CommandList className="max-h-[min(60vh,26rem)] overflow-y-auto p-2">
                        <CommandEmpty className="px-3.5 py-6 text-center text-sm text-ink-soft">
                            {t('command.empty')}
                        </CommandEmpty>

                        <CommandGroup>
                            <CommandGroupLabel className={`px-2.5 py-1.5 ${sectionLabel}`}>
                                {t('command.go')}
                            </CommandGroupLabel>
                            {places.map((item) => (
                                <CommandItem
                                    key={item.href}
                                    value={`go:${withAccount(item.href)}`}
                                    label={t(item.key)}
                                    keywords={[item.href]}
                                    className="flex cursor-pointer items-center gap-2.5 rounded-lg px-2.5 py-2 text-sm text-ink data-active:bg-canvas"
                                >
                                    <Icon name={item.icon} className="size-4 text-ink-faint" />
                                    {t(item.key)}
                                </CommandItem>
                            ))}
                        </CommandGroup>

                        {canWrite && hasAccount ? (
                            <>
                                <CommandGroup>
                                    <CommandGroupLabel className={`px-2.5 py-1.5 ${sectionLabel}`}>
                                        {t('command.actions')}
                                    </CommandGroupLabel>
                                    <CommandItem
                                        value="stop"
                                        label={t('dashboard.stopMining')}
                                        className="flex cursor-pointer items-center gap-2.5 rounded-lg px-2.5 py-2 text-sm text-ink data-active:bg-canvas"
                                    >
                                        <Icon name="pause" className="size-4 text-ink-faint" />
                                        {t('dashboard.stopMining')}
                                    </CommandItem>
                                    <CommandItem
                                        value="start"
                                        label={t('dashboard.startMining')}
                                        className="flex cursor-pointer items-center gap-2.5 rounded-lg px-2.5 py-2 text-sm text-ink data-active:bg-canvas"
                                    >
                                        <Icon name="play" className="size-4 text-ink-faint" />
                                        {t('dashboard.startMining')}
                                    </CommandItem>
                                    <CommandItem
                                        value="reload"
                                        label={t('dashboard.reload')}
                                        className="flex cursor-pointer items-center gap-2.5 rounded-lg px-2.5 py-2 text-sm text-ink data-active:bg-canvas"
                                    >
                                        <Icon name="refresh" className="size-4 text-ink-faint" />
                                        {t('dashboard.reload')}
                                    </CommandItem>
                                </CommandGroup>
                            </>
                        ) : null}

                        {accounts && accounts.length > 1 ? (
                            <CommandGroup>
                                <CommandGroupLabel className={`px-2.5 py-1.5 ${sectionLabel}`}>
                                    {t('command.accounts')}
                                </CommandGroupLabel>
                                {accounts.map((account) => (
                                    <CommandItem
                                        key={account.id}
                                        value={`account:${account.id}`}
                                        label={account.name}
                                        className="flex cursor-pointer items-center gap-2.5 rounded-lg px-2.5 py-2 text-sm text-ink data-active:bg-canvas"
                                    >
                                        <Icon name="accounts" className="size-4 text-ink-faint" />
                                        <span className="min-w-0 flex-1 truncate">{account.name}</span>
                                    </CommandItem>
                                ))}
                            </CommandGroup>
                        ) : null}

                        <CommandGroup>
                            <CommandGroupLabel className={`px-2.5 py-1.5 ${sectionLabel}`}>
                                {t('common.language')}
                            </CommandGroupLabel>
                            {languages.map((item) => (
                                <CommandItem
                                    key={item.code}
                                    value={`language:${item.code}`}
                                    label={item.name}
                                    className="flex cursor-pointer items-center gap-2.5 rounded-lg px-2.5 py-2 text-sm text-ink data-active:bg-canvas"
                                >
                                    <Icon name="settings" className="size-4 text-ink-faint" />
                                    {item.name}
                                    {item.code === language ? (
                                        <Icon name="check" className="ml-auto size-4 text-accent" />
                                    ) : null}
                                </CommandItem>
                            ))}
                        </CommandGroup>

                        {accessOn ? (
                            <CommandGroup>
                                <CommandItem
                                    value="signout"
                                    label={t('access.signOut')}
                                    className="flex cursor-pointer items-center gap-2.5 rounded-lg px-2.5 py-2 text-sm text-ink data-active:bg-canvas"
                                >
                                    <Icon name="logout" className="size-4 text-ink-faint" />
                                    {t('access.signOut')}
                                </CommandItem>
                            </CommandGroup>
                        ) : null}
                    </CommandList>
                </Command>
            </div>
        </div>
    );
}
