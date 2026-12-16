import { Head, Link, router, usePage } from '@inertiajs/react';
import { useEffect, useState, type ReactNode } from 'react';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@ui-sdk/react/select';
import { Drawer, DrawerBackdrop, DrawerClose, DrawerContent, DrawerTitle, DrawerTrigger } from '@ui-sdk/react/drawer';

import CommandPalette from './CommandPalette';
import {
    AccessBadge,
    ColorSchemeSwitch,
    Icon,
    LanguageSwitch,
    SiteFooter,
    avatarMark,
    bodyText,
    drawerPanel,
    initialOf,
    tabBarInset,
    tabLabel,
    useSectionLabel,
    wordmark,
    type IconName,
} from './ui';
import { currentAccount } from '../lib/account';
import type { AccountSummary } from '../lib/api';
import { useT } from '../i18n';
import { pages, useLinks, type Page } from '../lib/links';

/** The sections a page can open, with the address the server resolved for each.
 *  Every page is scoped to an account and sends a visitor without one to the
 *  settings page, where an account is added, so offering the rest would be a row
 *  of links that all land in the same place. */
function sections(accounts: AccountSummary[], links: Record<Page['name'], string>) {
    const all = pages.map((page) => ({ ...page, href: links[page.name] }));

    return accounts.length === 0 ? all.filter((page) => page.name === 'settings') : all;
}

/** A destination of the chrome, in the two shapes it takes: a row in the header
 *  and a tab under the thumb. One component, so the active page cannot look
 *  like one thing on a desk and another on a phone. */
function NavItem({
    href,
    icon,
    label,
    active,
    stacked,
}: {
    href: string;
    icon: IconName;
    label: string;
    active: boolean;
    /** A tab: mark over name, no pill. */
    stacked: boolean;
}) {
    return (
        <Link
            href={href}
            // The label is not written beside the mark below lg, so the name of
            // the destination has to reach a screen reader on its own.
            aria-label={label}
            title={stacked ? undefined : label}
            aria-current={active ? 'page' : undefined}
            className={
                stacked
                    ? `flex min-w-0 flex-1 flex-col items-center gap-1 py-2 no-underline transition-colors ${
                          active ? 'text-ink' : 'text-ink-faint'
                      }`
                    : `flex items-center gap-1.5 rounded-lg px-2.5 py-1.5 ${bodyText} whitespace-nowrap no-underline transition-colors ${
                          active
                              ? 'bg-surface font-medium text-ink shadow-xs'
                              : 'text-ink-soft hover:bg-muted hover:text-ink'
                      }`
            }
        >
            <Icon
                name={icon}
                className={`${stacked ? 'size-5' : 'size-4'} ${active ? 'text-accent' : 'text-ink-faint'}`}
            />
            <span className={stacked ? `max-w-full truncate ${tabLabel}` : 'hidden lg:inline'}>{label}</span>
        </Link>
    );
}

interface Props {
    children: ReactNode;
    /** Names the page for screen readers and the document title; the nav
     *  already shows where you are, so it is not drawn again. */
    title: string;
}

/** Shared props the account switcher reads on every page. */
interface SharedProps {
    accounts: AccountSummary[];
    /** The application's name, from APP_NAME. */
    name: string;
}

/** accountId returns the account the URL selected, or the default account's ID. */
export function accountId(accounts: AccountSummary[]): string {
    const selected = currentAccount();
    if (selected) {
        return selected;
    }

    const fallback = accounts.find((account) => account.default) ?? accounts[0];

    return fallback ? String(fallback.id) : '';
}

/** The account switcher. It stands in the drawer, so the list of accounts has
 *  one place to change. */
function AccountSelect({
    accounts,
    selected,
    onSelect,
}: {
    accounts: AccountSummary[];
    selected: string;
    onSelect: (id: string) => void;
}) {
    const t = useT();

    return (
        <Select value={selected} onValueChange={(value) => value && onSelect(value)}>
            <SelectTrigger aria-label={t('nav.accounts')} className="w-full">
                <SelectValue />
            </SelectTrigger>
            <SelectContent>
                {accounts.map((account) => (
                    <SelectItem key={account.id} value={String(account.id)}>
                        <span className="min-w-0 truncate" title={account.name}>
                            {account.name}
                        </span>
                    </SelectItem>
                ))}
            </SelectContent>
        </Select>
    );
}

/** The one letter an account wears while its name has no room: the first
 *  character of its own name, so the mark is the account it switches. */
function initial(accounts: AccountSummary[], selected: string): string {
    const account = accounts.find((item) => String(item.id) === selected) ?? accounts[0];

    return account ? initialOf(account.name) : '';
}

/** The panel the mark in the row opens: which account, the reader's language
 *  and colour scheme, the way out, and the search. Keeping it here means the
 *  row carries one control instead of five, and a phone gets the same panel
 *  under the same mark. */
function AccountMenu({
    accounts,
    selected,
    onSelect,
    onSearch,
}: {
    accounts: AccountSummary[];
    selected: string;
    onSelect: (id: string) => void;
    onSearch: () => void;
}) {
    const t = useT();
    const sectionLabel = useSectionLabel();
    const [open, setOpen] = useState(false);
    const account = accounts.find((item) => String(item.id) === selected) ?? accounts[0];
    const label = account ? account.name : t('nav.accounts');

    return (
        <Drawer open={open} onOpenChange={setOpen} side="end">
            <DrawerTrigger
                // The name is not written beside the mark below lg, so it
                // travels in the label instead.
                aria-label={account ? `${t('nav.menu')}: ${label}` : t('nav.menu')}
                title={t('nav.menu')}
                className="flex items-center gap-2 rounded-lg py-1 pr-2 pl-1 text-ink-soft transition-colors hover:bg-muted hover:text-ink"
            >
                <span
                    aria-hidden
                    className={`grid size-6 place-items-center rounded-full bg-accent-soft ${avatarMark} text-accent-ink`}
                >
                    {initial(accounts, selected) || <Icon name="accounts" className="size-3.5" />}
                </span>
                <span className={`hidden max-w-32 truncate ${bodyText} font-medium lg:inline`}>{label}</span>
                <Icon name="chevronDown" className="hidden size-3.5 text-ink-faint lg:block" />
            </DrawerTrigger>
            <DrawerBackdrop />
            <DrawerContent className={`${drawerPanel} border-l border-line bg-surface p-5`}>
                <div className="mb-5 flex items-start justify-between gap-3">
                    <div className="min-w-0">
                        <p className={`mb-1 ${sectionLabel}`}>{t('nav.accounts')}</p>
                        <DrawerTitle className={`${wordmark} truncate text-ink`}>{label}</DrawerTitle>
                    </div>
                    <DrawerClose
                        aria-label={t('common.close')}
                        className="-mt-1 grid size-8 shrink-0 place-items-center rounded-lg text-ink-faint hover:bg-canvas hover:text-ink"
                    >
                        <Icon name="close" className="size-4" />
                    </DrawerClose>
                </div>

                {accounts.length > 1 ? (
                    <AccountSelect
                        accounts={accounts}
                        selected={selected}
                        onSelect={(id) => {
                            setOpen(false);
                            onSelect(id);
                        }}
                    />
                ) : null}

                <div className="mt-5 space-y-4 border-t border-line-soft pt-4">
                    <div>
                        <p className={`mb-1.5 ${sectionLabel}`}>{t('common.language')}</p>
                        <LanguageSwitch className="w-fit" />
                    </div>
                    <div>
                        <p className={`mb-1.5 ${sectionLabel}`}>{t('common.colorScheme')}</p>
                        <ColorSchemeSwitch className="w-fit" />
                    </div>
                    <AccessBadge className="w-fit" />
                </div>

                <div className="mt-4 border-t border-line-soft pt-4">
                    <button
                        type="button"
                        onClick={() => {
                            setOpen(false);
                            onSearch();
                        }}
                        className="flex w-full items-center gap-2 rounded-lg border border-line bg-surface px-3 py-2.5 text-sm text-ink-soft"
                    >
                        <Icon name="search" className="size-4 text-ink-faint" />
                        {t('command.search')}
                    </button>
                </div>
            </DrawerContent>
        </Drawer>
    );
}

/** Page frame: one row of chrome - mark, destinations, the two controls that
 *  are not a destination - then the page column. On a phone the destinations
 *  move under the thumb and the row keeps only the mark and the two controls. */
export default function AppShell({ children, title }: Props) {
    const { url } = usePage();
    const { accounts, name } = usePage().props as unknown as SharedProps;
    const t = useT();
    const links = useLinks();
    const current = url.split('?')[0];
    const selected = accountId(accounts);
    const destinations = sections(accounts, links);
    const [paletteOpen, setPaletteOpen] = useState(false);

    // ⌘K, or Control+K on a keyboard that has no command key.
    useEffect(() => {
        const onKey = (event: KeyboardEvent) => {
            if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
                event.preventDefault();
                setPaletteOpen((open) => !open);
            }
        };

        window.addEventListener('keydown', onKey);

        return () => window.removeEventListener('keydown', onKey);
    }, []);

    // The address is the only source of the account: `?account=` is what the
    // links here and `api.ts` both read. Nothing is redirected on mount, so a
    // page never draws twice, remounts, or loses its state to a second visit.
    const withAccount = (href: string) => (selected ? `${href}?account=${selected}` : href);

    const switchTo = (id: string) => {
        router.visit(`${current}?account=${id}`);
    };

    return (
        <div className="min-h-dvh bg-canvas text-ink">
            {/* The tab, the history entry and a bookmark carry the page's name.
                The words come from the same catalog the heading does, so the
                two cannot disagree and a language switch changes both. */}
            <Head title={name ? `${title} · ${name}` : title} />
            <header className="sticky top-0 z-30 border-b border-line bg-canvas/85 backdrop-blur-md">
                <div className="mx-auto flex h-14 max-w-6xl items-center gap-2 px-4 sm:px-5">
                    <Link
                        href={withAccount(links.dashboard)}
                        className="flex shrink-0 items-center gap-2 no-underline"
                        aria-label="TDM Go"
                    >
                        <img src="/pickaxe.png" alt="" className="size-7 rounded-lg" />
                        <span className={`${wordmark} text-ink`}>TDM Go</span>
                    </Link>

                    {/* From md up the destinations stand in the row: their mark
                        alone between md and lg, where six labels do not fit,
                        and their name from lg, where they do. */}
                    <nav
                        className="ml-1 hidden min-w-0 flex-1 items-center gap-0.5 md:flex"
                        aria-label={t('nav.pages')}
                    >
                        {destinations.map((link) => (
                            <NavItem
                                key={link.href}
                                href={withAccount(link.href)}
                                icon={link.icon}
                                label={t(link.key)}
                                active={current === link.href}
                                stacked={false}
                            />
                        ))}
                    </nav>

                    <div className="ml-auto flex shrink-0 items-center gap-1 md:ml-2">
                        <button
                            type="button"
                            onClick={() => setPaletteOpen(true)}
                            title={t('command.open')}
                            aria-label={t('command.open')}
                            className="flex items-center gap-2 rounded-lg border border-line bg-surface px-2 py-1.5 text-xs whitespace-nowrap text-ink-faint transition-colors hover:bg-canvas hover:text-ink lg:px-2.5"
                        >
                            <Icon name="search" className="size-3.5" />
                            <span className="hidden lg:inline">{t('command.searchShort')}</span>
                            <kbd className="hidden rounded border border-line bg-canvas px-1 font-sans text-[10px] 2xl:inline">
                                ⌘K
                            </kbd>
                        </button>

                        <AccountMenu
                            accounts={accounts}
                            selected={selected}
                            onSelect={switchTo}
                            onSearch={() => setPaletteOpen(true)}
                        />
                    </div>
                </div>
            </header>

            {/* The page column matches the header, so the brand and the cards
                share one left edge. The room under it on a phone is the bar's. */}
            <main className="mx-auto max-w-6xl px-5 pt-5 pb-28 md:pb-16">
                <h1 className="sr-only">{title}</h1>

                {children}

                <CommandPalette open={paletteOpen} onClose={() => setPaletteOpen(false)} withAccount={withAccount} />

                <SiteFooter className="mt-16" />
            </main>

            {/* Below md the destinations move under the thumb, where a phone can
                reach them without a menu. The header keeps the mark and the two
                controls that are not places. */}
            <nav
                aria-label={t('nav.pages')}
                className={`fixed inset-x-0 bottom-0 z-30 border-t border-line bg-canvas/85 ${tabBarInset} backdrop-blur-md md:hidden`}
            >
                <div className="mx-auto flex max-w-md items-stretch px-1">
                    {destinations.map((link) => (
                        <NavItem
                            key={link.href}
                            href={withAccount(link.href)}
                            icon={link.icon}
                            label={t(link.key)}
                            active={current === link.href}
                            stacked
                        />
                    ))}
                </div>
            </nav>
        </div>
    );
}

/** A white surface on paper. The card clips its own children, because a row or
 * a footer that paints a background to the edge is square and would cover the
 * corner the card draws. The logs page carried the clip on its own card before
 * it lived here. */
export function Card({ children, className = '' }: { children: ReactNode; className?: string }) {
    return (
        <section
            className={`overflow-hidden rounded-2xl border border-line bg-surface shadow-(--shadow-card) ${className}`}
        >
            {children}
        </section>
    );
}
