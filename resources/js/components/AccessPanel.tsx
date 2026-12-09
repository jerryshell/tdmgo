import { useCallback, useEffect, useState } from 'react';
import {
    AlertDialog,
    AlertDialogBackdrop,
    AlertDialogClose,
    AlertDialogContent,
    AlertDialogTitle,
    confirm,
} from '@ui-sdk/react/alert-dialog';
import { toast } from '@ui-sdk/react/toast';

import {
    ActionButton,
    Dot,
    Empty,
    FormField,
    bodyText,
    Icon,
    RoleBadge,
    cardBody,
    cardHead,
    cardRow,
    field,
    iconButton,
    secondaryButton,
    stamp,
} from './ui';
import { SwapLabel } from './ui';
import { useT } from '../i18n';
import { api, type AccessToken } from '../lib/api';

/** The label of a copy button. Every word it can show shares one cell, so the
 * button keeps its width and the buttons beside it never move. */
function CopyLabel({ done, label }: { done: boolean; label?: string }) {
    const t = useT();
    const idle = label ?? t('access.copy');

    return <SwapLabel current={done ? t('access.copied') : idle} options={[t('access.copied'), idle]} />;
}

/** Access turns the miner from an open page into one that asks for a token.
 *
 * A token's text is kept encrypted beside its digest, so an administrator can
 * read it and copy it later instead of being shown it once. The digest is what
 * a request is checked against; the text only answers "what did I give out". */
export default function AccessPanel() {
    const t = useT();
    // Null until the list is known: the panel is drawn inside the settings
    // page, and "no token yet" is a claim it cannot make before the answer.
    const [tokens, setTokens] = useState<AccessToken[] | null>(null);
    const [name, setName] = useState('');
    const [role, setRole] = useState<'admin' | 'guest'>('guest');
    const [revealed, setRevealed] = useState<number | null>(null);
    const [copied, setCopied] = useState<string | null>(null);
    const [renaming, setRenaming] = useState<AccessToken | null>(null);
    const [renameValue, setRenameValue] = useState('');
    const [failure, setFailure] = useState('');

    const known = tokens !== null;
    const list = tokens ?? [];

    const load = useCallback(async () => {
        try {
            const { tokens: fresh } = await api.tokens();
            setTokens(fresh);
        } catch (problem) {
            setFailure(problem instanceof Error && problem.message !== '' ? problem.message : t('games.saveFailed'));
        }
    }, [t]);

    useEffect(() => {
        let alive = true;

        api.tokens()
            .then(({ tokens: fresh }) => {
                if (alive) {
                    setTokens(fresh);
                }
            })
            .catch((problem) => {
                if (alive) {
                    setFailure(
                        problem instanceof Error && problem.message !== '' ? problem.message : t('games.saveFailed'),
                    );
                }
            });

        return () => {
            alive = false;
        };
    }, [t]);

    const create = async () => {
        setFailure('');

        try {
            await api.createToken(name.trim() || t('access.roleGuest'), role);
            setName('');
            toast.success(t('access.created'));
            await load();
        } catch (problem) {
            setFailure(problem instanceof Error && problem.message !== '' ? problem.message : t('games.saveFailed'));
        }
    };

    const applyRename = async () => {
        const target = renaming;
        const next = renameValue.trim();

        if (!target || next === '' || next === target.name) {
            setRenaming(null);

            return;
        }

        try {
            await api.renameToken(target.id, next);
            setRenaming(null);
            toast.success(t('access.renamed'));
            await load();
        } catch (problem) {
            setFailure(problem instanceof Error && problem.message !== '' ? problem.message : t('games.saveFailed'));
            setRenaming(null);
        }
    };

    const revoke = async (token: AccessToken) => {
        const sure = await confirm({
            title: t('access.revokeConfirm', { name: token.name }),
            description: t('access.sectionHint'),
            confirmLabel: t('access.revoke'),
            cancelLabel: t('common.cancel'),
        });

        if (!sure) {
            return;
        }

        try {
            await api.revokeToken(token.id);
            toast.success(t('access.revoked'));
            await load();
        } catch (problem) {
            setFailure(problem instanceof Error && problem.message !== '' ? problem.message : t('games.saveFailed'));
        }
    };

    /** A press copies what the button says; the tick answers the press. The
     * key names the token and the button, so one press lights one control. */
    const copy = async (key: string, text: string) => {
        try {
            await navigator.clipboard.writeText(text);
            setCopied(key);
            window.setTimeout(() => setCopied((current) => (current === key ? null : current)), 1500);
        } catch {
            setFailure(t('access.copyFailed'));
        }
    };

    return (
        <div>
            {/* The state is said once, and only when it is worth saying. A
                badge repeating "sign-in required" sits above a list that is
                the proof of it; the case a reader has to be told about is an
                open page, and that is a sentence, not a label. */}
            {known && list.length === 0 ? (
                <p className={`flex items-start gap-2 border-b border-line-soft text-sm text-warn-ink ${cardHead}`}>
                    <Icon name="alert" className="mt-0.5 size-4 shrink-0" />
                    {t('access.open')}
                </p>
            ) : null}

            <div className={`grid grid-cols-1 gap-4 sm:grid-cols-[1fr_auto_auto] sm:items-end ${cardBody}`}>
                <FormField id="token-name" label={t('access.name')} className="min-w-0">
                    <input
                        id="token-name"
                        value={name}
                        onChange={(event) => setName(event.target.value)}
                        placeholder={t('access.namePlaceholder')}
                        className={field}
                    />
                </FormField>

                <div>
                    <span className="mb-1.5 block text-xs font-medium text-ink-soft">{t('access.role')}</span>
                    <div className="flex gap-2">
                        {(['admin', 'guest'] as const).map((value) => (
                            <button
                                key={value}
                                type="button"
                                disabled={known && list.length === 0 && value === 'guest'}
                                onClick={() => setRole(value)}
                                aria-pressed={role === value}
                                className={`rounded-lg border px-3 py-2 ${bodyText} transition-colors ${
                                    role === value
                                        ? 'border-accent/40 bg-accent-soft font-medium text-accent-ink'
                                        : 'border-line bg-surface text-ink-soft hover:bg-canvas'
                                }`}
                            >
                                {value === 'admin' ? t('access.roleAdmin') : t('access.roleGuest')}
                            </button>
                        ))}
                    </div>
                </div>

                <ActionButton
                    variant="primary"
                    icon="key"
                    label={t('access.create')}
                    busyLabel={t('access.creating')}
                    onClick={() => create()}
                />
            </div>

            <p className="px-6 pb-4 text-xs text-ink-faint">
                {known && list.length === 0
                    ? t('access.firstIsAdmin')
                    : role === 'admin'
                      ? t('access.roleAdminHint')
                      : t('access.roleGuestHint')}
            </p>

            {failure ? <p className="border-t border-line-soft px-6 py-3 text-xs text-danger-ink">{failure}</p> : null}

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
                        <AlertDialogTitle>{t('access.renameTitle')}</AlertDialogTitle>
                        <input
                            value={renameValue}
                            onChange={(event) => setRenameValue(event.target.value)}
                            onKeyDown={(event) => {
                                if (event.key === 'Enter') {
                                    event.preventDefault();
                                    void applyRename();
                                }
                            }}
                            className={field}
                        />
                    </div>
                    <div className="flex justify-end gap-2">
                        <AlertDialogClose className={secondaryButton}>{t('common.cancel')}</AlertDialogClose>
                        <ActionButton
                            variant="primary"
                            label={t('access.rename')}
                            busyLabel={t('access.renaming')}
                            disabled={renameValue.trim() === ''}
                            focusableWhenDisabled
                            onClick={() => applyRename()}
                        />
                    </div>
                </AlertDialogContent>
            </AlertDialog>

            {!known ? null : list.length === 0 ? (
                <div className="border-t border-line-soft">
                    <Empty icon="key" title={t('access.none')} />
                </div>
            ) : (
                <ul className="divide-y divide-line-soft border-t border-line-soft">
                    {list.map((token) => (
                        // A phone stacks the row: the name and its two dates
                        // take the full width, and the buttons follow underneath.
                        // Side by side, the buttons leave the text a narrow
                        // column and every date wraps into three lines.
                        <li
                            key={token.id}
                            className={`flex flex-col gap-2 ${cardRow} sm:flex-row sm:flex-wrap sm:items-center`}
                        >
                            <div className="flex min-w-0 items-center gap-2 sm:contents">
                                <RoleBadge role={token.role} />

                                <div className="min-w-0 flex-1">
                                    <p className="truncate text-sm font-medium text-ink">{token.name}</p>
                                    {revealed === token.id && token.text ? (
                                        <code className="mt-1.5 block truncate rounded-md border border-line bg-canvas px-2 py-1 font-mono text-[11px] text-ink-soft select-all">
                                            {token.text}
                                        </code>
                                    ) : null}
                                    <p className="mt-0.5 flex flex-wrap gap-x-1.5 text-xs text-ink-faint tabular-nums">
                                        <span>
                                            {t('access.created_at')} {stamp(token.created_at)}
                                        </span>
                                        <Dot />
                                        <span>
                                            {t('access.last_used')}{' '}
                                            {token.last_used_at ? stamp(token.last_used_at) : t('access.never')}
                                        </span>
                                    </p>
                                </div>

                                <button
                                    type="button"
                                    onClick={() => setRevealed(revealed === token.id ? null : token.id)}
                                    aria-expanded={revealed === token.id}
                                    title={t('access.reveal')}
                                    className={`${iconButton} shrink-0 text-ink-faint`}
                                >
                                    <Icon name="key" className="size-4" />
                                </button>
                            </div>

                            {/* The actions share a row and wrap among themselves.
                                sm:contents puts them back beside the name. */}
                            <div className="flex flex-wrap gap-2 sm:contents">
                                <button
                                    type="button"
                                    title={t('access.copy')}
                                    onClick={() => void copy(`${token.id}:text`, token.text ?? '')}
                                    className={`${secondaryButton} px-2.5 py-1.5 text-xs whitespace-nowrap disabled:opacity-40`}
                                >
                                    <Icon name="copy" className="mr-1 inline size-3.5 align-[-2px]" />
                                    <CopyLabel done={copied === `${token.id}:text`} />
                                </button>

                                <button
                                    type="button"
                                    title={t('access.copyLinkHint')}
                                    onClick={() =>
                                        void copy(
                                            `${token.id}:link`,
                                            `${window.location.origin}/access?token=${token.text ?? ''}`,
                                        )
                                    }
                                    className={`${secondaryButton} px-2.5 py-1.5 text-xs whitespace-nowrap disabled:opacity-40`}
                                >
                                    <Icon name="externalLink" className="mr-1 inline size-3.5 align-[-2px]" />
                                    <CopyLabel done={copied === `${token.id}:link`} label={t('access.copyLink')} />
                                </button>

                                <ActionButton
                                    className="px-2.5 py-1.5 text-xs whitespace-nowrap"
                                    icon="edit"
                                    label={t('access.rename')}
                                    onClick={() => {
                                        setRenaming(token);
                                        setRenameValue(token.name);
                                    }}
                                />
                                <ActionButton
                                    className="px-2.5 py-1.5 text-xs whitespace-nowrap"
                                    icon="trash"
                                    label={t('access.revoke')}
                                    onClick={() => revoke(token)}
                                />
                            </div>
                        </li>
                    ))}
                </ul>
            )}
        </div>
    );
}
