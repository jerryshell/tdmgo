import { router } from '@inertiajs/react';
import { useState } from 'react';
import {
    AlertDialog,
    AlertDialogBackdrop,
    AlertDialogClose,
    AlertDialogContent,
    AlertDialogDescription,
    AlertDialogTitle,
    confirm,
} from '@ui-sdk/react/alert-dialog';
import { Button } from '@ui-sdk/react/button';
import { Input } from '@ui-sdk/react/input';
import { toast } from '@ui-sdk/react/toast';

import AppShell, { Card } from '../components/AppShell';
import {
    ActionButton,
    Dot,
    Icon,
    bodyText,
    cardTitle,
    StateChip,
    cardBody,
    cardHead,
    Badge,
    FormField,
    Notice,
    cardRow,
    Empty,
    field,
    iconButton,
    pageStack,
    useSectionLabel,
} from '../components/ui';
import { useT } from '../i18n';
import { useAccess } from '../lib/access';
import { useLinks } from '../lib/links';
import { api, type AccountSummary } from '../lib/api';

interface Props {
    accounts: AccountSummary[];
}

export default function Accounts({ accounts: initial }: Props) {
    const [accounts, setAccounts] = useState<AccountSummary[]>(initial);
    const [name, setName] = useState('');
    const [failure, setFailure] = useState('');
    const [renaming, setRenaming] = useState<AccountSummary | null>(null);
    const [renameValue, setRenameValue] = useState('');
    const t = useT();
    const { canWrite } = useAccess();
    const links = useLinks();
    const sectionLabel = useSectionLabel();

    // A reload hands the page a new list. Adjusting it while rendering keeps
    // the state in step without an effect that renders twice.
    const [seen, setSeen] = useState(initial);
    if (seen !== initial) {
        setSeen(initial);
        setAccounts(initial);
    }

    // Each action owns its own wait: the pressed button stays pending until the
    // promise settles, so no page-wide flag is needed.
    const create = async () => {
        setFailure('');

        try {
            await api.createAccount(name.trim());
            setName('');
            // The list comes with the shared props, so one reload adds the row
            // and teaches the header switcher the new account in one render.
            router.reload();
            toast.success(t('accounts.created'));
        } catch (problem) {
            setFailure(problem instanceof Error && problem.message !== '' ? problem.message : t('games.saveFailed'));
        }
    };

    // Renaming happens in a small dialog with a real input, so the name is
    // edited in place instead of through the browser's prompt.
    const openRename = (account: AccountSummary) => {
        setRenaming(account);
        setRenameValue(account.name);
        setFailure('');
    };

    const submitRename = async () => {
        const account = renaming;
        const next = renameValue.trim();

        if (!account || next === '' || next === account.name) {
            setRenaming(null);

            return;
        }

        try {
            const updated = await api.renameAccount(account.id, next);
            setRenaming(null);
            // The row keeps its key, so the name changes in its own line and
            // the rest of the list is not built again.
            setAccounts((current) =>
                current.map((item) => (item.id === updated.id ? { ...item, name: updated.name } : item)),
            );
            router.reload();
        } catch (problem) {
            setFailure(problem instanceof Error && problem.message !== '' ? problem.message : t('games.saveFailed'));
            setRenaming(null);
        }
    };

    const destroy = async (account: AccountSummary) => {
        // The last account leaves nothing behind to promote, and a sign-in
        // belongs to an account, so the confirm says what actually happens
        // instead of promising a default that will not exist.
        const last = accounts.length === 1;
        const title = last
            ? t('accounts.deleteLastConfirm', { name: account.name })
            : account.default
              ? t('accounts.deleteDefaultConfirm', { name: account.name })
              : t('accounts.deleteConfirm', { name: account.name });
        if (
            !(await confirm({
                title,
                description: t('accounts.deleteDescription'),
                confirmLabel: t('accounts.delete'),
                cancelLabel: t('common.cancel'),
            }))
        ) {
            return;
        }

        setFailure('');

        try {
            await api.deleteAccount(account.id);
            // The row leaves at once, in place: the list keeps its keys and the
            // page keeps its scroll position.
            setAccounts((current) => current.filter((item) => item.id !== account.id));

            if (new URLSearchParams(window.location.search).get('account') === String(account.id)) {
                // The address names the account that is gone, so every call
                // would be refused. Go back to the bare list, without building
                // the page again.
                router.visit(links.accounts, { preserveScroll: true, preserveState: true });
            } else {
                router.reload();
            }
        } catch (problem) {
            setFailure(problem instanceof Error && problem.message !== '' ? problem.message : t('games.saveFailed'));
        }
    };

    const mining = accounts.filter((account) => account.state === 'watching').length;

    return (
        <AppShell title={t('accounts.title')}>
            <Notice tone="warning">{t('accounts.banRisk')}</Notice>

            {failure ? (
                <p
                    aria-live="polite"
                    className="mb-5 rounded-xl border border-danger/25 bg-danger-soft px-4 py-3 text-sm text-danger-ink"
                >
                    {failure}
                </p>
            ) : null}

            <div className={pageStack}>
                <Card>
                    <form
                        className={`flex flex-col gap-3 border-b border-line-soft sm:flex-row sm:items-end ${cardHead}`}
                        onSubmit={(event) => {
                            event.preventDefault();
                            void create();
                        }}
                    >
                        <FormField id="account-name" label={t('accounts.name')} className="min-w-0 flex-1">
                            <Input
                                id="account-name"
                                value={name}
                                readOnly={!canWrite}
                                onChange={(event) => setName(event.target.value)}
                                placeholder={t('accounts.namePlaceholder')}
                                className={field}
                            />
                        </FormField>
                        <ActionButton
                            variant="primary"
                            className="shrink-0"
                            icon="plus"
                            label={t('accounts.add')}
                            busyLabel={t('accounts.adding')}
                            disabled={!canWrite || name.trim() === ''}
                            title={canWrite ? undefined : t('common.readOnly')}
                            focusableWhenDisabled
                            onClick={() => create()}
                        />
                    </form>

                    <p className={`flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-ink-faint ${cardBody}`}>
                        <span className="tabular-nums text-ink-soft">
                            {t('accounts.summary', { total: accounts.length, mining })}
                        </span>
                        <Dot />
                        {t('accounts.addHint')}
                    </p>
                </Card>

                {accounts.length === 0 ? (
                    <Card>
                        <Empty icon="accounts" title={t('accounts.empty')} />
                    </Card>
                ) : (
                    <Card>
                        <ul className="divide-y divide-line-soft">
                            {accounts.map((account) => (
                                <li
                                    key={account.id}
                                    className={`flex flex-wrap items-center gap-x-4 gap-y-3 ${cardRow}`}
                                >
                                    <StateChip state={account.state} />

                                    {/* A basis the three controls cannot squeeze:
                                        on a phone the name took what was left and
                                        a row read `Second a…` beside its own
                                        actions. It now keeps room and the actions
                                        move to the line under it. */}
                                    <div className="min-w-0 flex-1 basis-32">
                                        <div className="flex items-center gap-2">
                                            <p className={`truncate ${cardTitle}`}>{account.name}</p>
                                            {account.default ? (
                                                <Badge tone="accent">{t('accounts.default')}</Badge>
                                            ) : null}
                                        </div>
                                        <p className="mt-0.5 truncate font-mono text-xs text-ink-faint">
                                            {account.login ? `@${account.login}` : t('common.none')}
                                        </p>
                                    </div>

                                    <dl className="hidden shrink-0 items-baseline gap-6 sm:flex">
                                        <div className="text-right">
                                            <dt className={sectionLabel}>{t('accounts.now')}</dt>
                                            <dd className={`mt-0.5 max-w-32 truncate ${bodyText} text-ink`}>
                                                {account.game || account.campaign || t('common.none')}
                                            </dd>
                                        </div>
                                        <div className="text-right">
                                            <dt className={sectionLabel}>{t('accounts.claimsToday')}</dt>
                                            <dd className={`mt-0.5 ${bodyText} tabular-nums text-ink`}>
                                                {account.claimed_today}
                                            </dd>
                                        </div>
                                    </dl>

                                    <div className="ml-auto flex shrink-0 items-center gap-0.5">
                                        <Button
                                            aria-label={t('accounts.manage')}
                                            title={t('accounts.manage')}
                                            className={iconButton}
                                            onClick={() => router.visit(`${links.settings}?account=${account.id}`)}
                                        >
                                            <Icon name="settings" className="size-4" />
                                        </Button>
                                        <Button
                                            aria-label={t('accounts.rename')}
                                            title={canWrite ? t('accounts.rename') : t('common.readOnly')}
                                            className={iconButton}
                                            disabled={!canWrite}
                                            onClick={() => openRename(account)}
                                        >
                                            <Icon name="edit" className="size-4" />
                                        </Button>
                                        <Button
                                            aria-label={t('accounts.delete')}
                                            title={canWrite ? t('accounts.delete') : t('common.readOnly')}
                                            className={`${iconButton} hover:bg-danger-soft hover:text-danger`}
                                            disabled={!canWrite}
                                            onClick={() => destroy(account)}
                                        >
                                            <Icon name="trash" className="size-4" />
                                        </Button>
                                    </div>
                                </li>
                            ))}
                        </ul>
                    </Card>
                )}
            </div>

            <AlertDialog
                open={renaming !== null}
                onOpenChange={(open) => {
                    if (!open) {
                        setRenaming(null);
                    }
                }}
            >
                <AlertDialogBackdrop />
                <AlertDialogContent>
                    <div className="flex flex-col gap-3">
                        <AlertDialogTitle>{t('accounts.renameTitle')}</AlertDialogTitle>
                        <AlertDialogDescription>{t('accounts.renameHint')}</AlertDialogDescription>
                        <Input
                            value={renameValue}
                            onChange={(event) => setRenameValue(event.target.value)}
                            onKeyDown={(event) => {
                                if (event.key === 'Enter') {
                                    event.preventDefault();
                                    void submitRename();
                                }
                            }}
                            className={`${field} w-full`}
                        />
                    </div>
                    <div className="flex justify-end gap-2">
                        <AlertDialogClose
                            className={`rounded-lg border border-line bg-surface px-3.5 py-2 ${bodyText} font-medium text-ink hover:bg-canvas`}
                        >
                            {t('common.cancel')}
                        </AlertDialogClose>
                        <ActionButton
                            variant="primary"
                            label={t('accounts.rename')}
                            busyLabel={t('accounts.renaming')}
                            disabled={renameValue.trim() === ''}
                            focusableWhenDisabled
                            onClick={() => submitRename()}
                        />
                    </div>
                </AlertDialogContent>
            </AlertDialog>
        </AppShell>
    );
}
