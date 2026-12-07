import { Link, router, usePage } from '@inertiajs/react';
import { useEffect, useState, type ReactNode } from 'react';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@ui-sdk/react/select';
import { Drawer, DrawerBackdrop, DrawerClose, DrawerContent, DrawerTitle, DrawerTrigger } from '@ui-sdk/react/drawer';

import CommandPalette from './CommandPalette';
import { AccessBadge, Icon, LanguageSwitch, SiteFooter } from './ui';
import { currentAccount } from '../lib/account';
import type { AccountSummary } from '../lib/api';
import { useT } from '../i18n';

// The project home, shown in the footer so a running instance always
// points at its source and its licence.

const links = [
    { href: '/', key: 'nav.dashboard', icon: 'dashboard' },
    { href: '/inventory', key: 'nav.inventory', icon: 'inventory' },
    { href: '/games', key: 'nav.games', icon: 'games' },
    { href: '/logs', key: 'nav.logs', icon: 'logs' },
    { href: '/settings', key: 'nav.settings', icon: 'settings' },
    { href: '/accounts', key: 'nav.accounts', icon: 'accounts' },
] as const;

/** The sections a page can open. Every page is scoped to an account and sends a
 *  visitor without one to the account page, so offering them would be a row of
 *  links that all land in the same place. */
function sections(accounts: AccountSummary[]) {
    return accounts.length === 0 ? links.filter((link) => link.href === '/accounts') : links;
}

interface Props {
    children: ReactNode;
    /** Names the page for screen readers and the document title; the nav
     *  already shows where you are, so it is not drawn again. */
    title: string;
    /** One line of live context, shown only when it carries information. */
}

/** Shared props the account switcher reads on every page. */
interface SharedProps {
    accounts: AccountSummary[];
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

/** Page frame: one header row - mark, menu, account - then the page column. */
export default function AppShell({ children, title }: Props) {
    const { url } = usePage();
    const { accounts } = usePage().props as unknown as SharedProps;
    const t = useT();
    const current = url.split('?')[0];
    const selected = accountId(accounts);
    const [menuOpen, setMenuOpen] = useState(false);
    const section = links.find((link) => link.href === current) ?? links[0];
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
            <header className="sticky top-0 z-30 border-b border-line bg-canvas/85 backdrop-blur-md">
                <div className="mx-auto flex h-14 max-w-6xl items-center gap-1 px-4 sm:gap-2 sm:px-5">
                    <Link
                        href={withAccount('/')}
                        className="mr-1 flex shrink-0 items-center gap-2 no-underline"
                        aria-label="TDM Go"
                    >
                        <img src="/pickaxe.png" alt="" className="size-7 rounded-lg" />
                        <span className="text-[15px] font-semibold tracking-[-0.01em] text-ink">TDM Go</span>
                    </Link>

                    <nav className="hidden flex-1 items-center gap-0.5 xl:flex" aria-label={t('nav.menu')}>
                        {sections(accounts).map((link) => {
                            const active = current === link.href;

                            return (
                                <Link
                                    key={link.href}
                                    href={withAccount(link.href)}
                                    aria-current={active ? 'page' : undefined}
                                    className={`flex items-center gap-1.5 rounded-lg px-2 py-1.5 text-[13px] whitespace-nowrap no-underline transition-colors lg:px-2.5 ${
                                        active
                                            ? 'bg-surface font-medium text-ink shadow-xs'
                                            : 'text-ink-soft hover:bg-stone-100 hover:text-ink'
                                    }`}
                                >
                                    {/* The icon returns once the header has room
                                        for it: below lg the labels alone fit. */}
                                    <Icon
                                        name={link.icon}
                                        className={`hidden size-4 lg:block ${active ? 'text-accent' : 'text-ink-faint'}`}
                                    />
                                    {t(link.key)}
                                </Link>
                            );
                        })}
                    </nav>

                    {/* Below xl: brand on the left, the section you are in and
                        the drawer trigger on the right. */}
                    <div className="ml-auto flex items-center gap-1 xl:hidden">
                        <span className="max-w-[9rem] truncate text-[13px] font-medium text-ink-soft">
                            {t(section.key)}
                        </span>
                        <Drawer open={menuOpen} onOpenChange={setMenuOpen} side="end">
                            <DrawerTrigger
                                aria-label={t('nav.menu')}
                                className="grid size-9 place-items-center rounded-lg text-ink-soft hover:bg-stone-100 hover:text-ink"
                            >
                                <Icon name="menu" className="size-5" />
                            </DrawerTrigger>
                            <DrawerBackdrop />
                            <DrawerContent className="w-[17rem] max-w-[82vw] border-l border-line bg-surface p-4">
                                <div className="mb-4 flex items-center justify-between">
                                    <DrawerTitle className="flex items-center gap-2 text-[15px] font-semibold text-ink">
                                        <img src="/pickaxe.png" alt="" className="size-6 rounded-md" />
                                        TDM Go
                                    </DrawerTitle>
                                    <DrawerClose
                                        aria-label={t('common.close')}
                                        className="grid size-8 place-items-center rounded-lg text-ink-faint hover:bg-canvas hover:text-ink"
                                    >
                                        <Icon name="close" className="size-4" />
                                    </DrawerClose>
                                </div>

                                <ul className="space-y-0.5">
                                    {sections(accounts).map((link) => {
                                        const active = current === link.href;

                                        return (
                                            <li key={link.href}>
                                                <Link
                                                    href={withAccount(link.href)}
                                                    aria-current={active ? 'page' : undefined}
                                                    onClick={() => setMenuOpen(false)}
                                                    className={`flex items-center gap-3 rounded-lg px-3 py-2.5 text-sm no-underline transition-colors ${
                                                        active
                                                            ? 'bg-accent-soft font-medium text-accent-ink'
                                                            : 'text-ink-soft hover:bg-canvas hover:text-ink'
                                                    }`}
                                                >
                                                    <Icon
                                                        name={link.icon}
                                                        className={`size-4 ${active ? 'text-accent' : 'text-ink-faint'}`}
                                                    />
                                                    {t(link.key)}
                                                </Link>
                                            </li>
                                        );
                                    })}
                                </ul>

                                {accounts.length > 1 ? (
                                    <div className="mt-4 border-t border-line-soft pt-4">
                                        <p className="mb-1.5 text-[11px] font-semibold tracking-[0.14em] text-ink-faint uppercase">
                                            {t('nav.accounts')}
                                        </p>
                                        <Select value={selected} onValueChange={(value) => value && switchTo(value)}>
                                            <SelectTrigger aria-label={t('nav.accounts')} className="w-full">
                                                <SelectValue />
                                            </SelectTrigger>
                                            <SelectContent>
                                                {accounts.map((account) => (
                                                    <SelectItem key={account.id} value={String(account.id)}>
                                                        {account.name}
                                                    </SelectItem>
                                                ))}
                                            </SelectContent>
                                        </Select>
                                    </div>
                                ) : null}

                                <div className="mt-4 space-y-4 border-t border-line-soft pt-4">
                                    <div>
                                        <p className="mb-1.5 text-[11px] font-semibold tracking-[0.14em] text-ink-faint uppercase">
                                            {t('common.language')}
                                        </p>
                                        <LanguageSwitch className="w-fit" />
                                    </div>
                                    <AccessBadge className="w-fit" />
                                </div>

                                <div className="mt-4 border-t border-line-soft pt-4">
                                    <button
                                        type="button"
                                        onClick={() => {
                                            setMenuOpen(false);
                                            setPaletteOpen(true);
                                        }}
                                        className="flex w-full items-center gap-2 rounded-lg border border-line bg-surface px-3 py-2.5 text-sm text-ink-soft"
                                    >
                                        <Icon name="search" className="size-4 text-ink-faint" />
                                        {t('command.search')}
                                    </button>
                                </div>
                            </DrawerContent>
                        </Drawer>
                    </div>

                    <button
                        type="button"
                        onClick={() => setPaletteOpen(true)}
                        title={t('command.open')}
                        aria-label={t('command.open')}
                        className="ml-auto hidden shrink-0 items-center gap-2 rounded-lg border border-line bg-surface px-2.5 py-1.5 text-xs whitespace-nowrap text-ink-faint transition-colors hover:bg-canvas hover:text-ink xl:flex"
                    >
                        <Icon name="search" className="size-3.5 shrink-0" />
                        <span className="hidden 2xl:inline">{t('command.searchShort')}</span>
                        {/* The shortcut is a hint, not a control: it comes back
                            once the header has room for the whole row. */}
                        <kbd className="hidden rounded border border-line bg-canvas px-1 font-sans text-[10px] text-ink-faint 2xl:inline">
                            ⌘K
                        </kbd>
                    </button>

                    <AccessBadge className="hidden xl:flex" />

                    <LanguageSwitch className="hidden xl:flex" />

                    {accounts.length > 1 ? (
                        <div className="hidden w-28 min-w-0 shrink-0 xl:block 2xl:w-40">
                            <Select
                                value={selected}
                                onValueChange={(value) => {
                                    if (value) {
                                        switchTo(value);
                                    }
                                }}
                            >
                                <SelectTrigger
                                    aria-label={t('nav.accounts')}
                                    className="w-full min-w-0 py-1.5 [&_[data-slot='select-value']]:truncate"
                                >
                                    <SelectValue />
                                </SelectTrigger>
                                <SelectContent>
                                    {accounts.map((account) => (
                                        <SelectItem key={account.id} value={String(account.id)}>
                                            {account.name}
                                        </SelectItem>
                                    ))}
                                </SelectContent>
                            </Select>
                        </div>
                    ) : null}
                </div>
            </header>

            {/* The page column matches the header, so the brand and the cards
                share one left edge. */}
            <main className="mx-auto max-w-6xl px-5 pt-5 pb-16">
                <h1 className="sr-only">{title}</h1>

                {children}

                <CommandPalette open={paletteOpen} onClose={() => setPaletteOpen(false)} withAccount={withAccount} />

                <SiteFooter className="mt-16" />
            </main>
        </div>
    );
}

/** A white surface on paper. */
export function Card({ children, className = '' }: { children: ReactNode; className?: string }) {
    return (
        <section className={`rounded-2xl border border-line bg-surface shadow-(--shadow-card) ${className}`}>
            {children}
        </section>
    );
}
