import { Head, router } from '@inertiajs/react';
import { useState } from 'react';

import {
    ColorSchemeSwitch,
    FormField,
    Icon,
    LanguageSwitch,
    SiteFooter,
    SwapLabel,
    cardBody,
    field,
    primaryButton,
    wordmark,
} from '../components/ui';
import { LanguageProvider, useT } from '../i18n';
import { defaultLanguage, languageCodes } from '../lang';
import { api } from '../lib/api';
import { rememberLanguage } from '../lib/language';

interface Props {
    /** Where to go once the token is accepted. */
    next: string;
    /** True while no token exists, so the miner is open and this page is advice. */
    setup: boolean;
    /** A token carried in by a link, already taken out of the address. */
    token?: string;
    /** The language this page was drawn in, when it differs from the app's. */
    language?: string;
}

/** The way in: one field, one button. It stays outside the app shell, because
 * there is no role yet to draw a header for. */
export default function Access(props: Props) {
    // The chosen language is held here, not read back from the server: asking
    // for the page again would print the whole card once more and lose the
    // token someone is in the middle of typing.
    const [language, setLanguage] = useState(props.language ?? defaultLanguage);

    return (
        <LanguageProvider
            language={language}
            onLanguageChange={(code) => {
                // No identity yet, so the choice goes in its own cookie, which
                // the server reads on the next page.
                if (!languageCodes.includes(code)) {
                    return;
                }

                rememberLanguage(code);
                setLanguage(code);
            }}
        >
            <AccessForm {...props} />
        </LanguageProvider>
    );
}

function AccessForm({ next, setup, token: shared }: Props) {
    const t = useT();
    const [token, setToken] = useState(shared ?? '');
    const [failure, setFailure] = useState('');
    const [busy, setBusy] = useState(false);

    const submit = async () => {
        setBusy(true);
        setFailure('');

        try {
            const result = await api.signIn(token.trim(), next);
            router.visit(result.next || '/');
        } catch {
            setFailure(t('access.rejected'));
            setBusy(false);
        }
    };

    return (
        <div className="flex min-h-dvh items-center justify-center bg-canvas px-4 py-10 text-ink">
            <Head title={t('access.title')} />

            <main className="w-full max-w-md">
                <div className="mb-6 flex flex-wrap items-center gap-2">
                    <img src="/pickaxe.png" alt="" className="size-8 shrink-0 rounded-lg" />
                    <span className={wordmark}>TDM Go</span>
                    <div className="ml-auto flex shrink-0 items-center gap-2">
                        <ColorSchemeSwitch />
                        <LanguageSwitch />
                    </div>
                </div>

                <div className="rounded-2xl border border-line bg-surface shadow-[var(--shadow-card)]">
                    <div className={cardBody}>
                        <h1 className="text-lg font-semibold text-ink">{t('access.title')}</h1>
                        {setup ? (
                            <p className="mt-2 text-sm leading-relaxed text-ink-soft">{t('access.openHint')}</p>
                        ) : null}

                        <FormField id="token" label={t('access.token')} error={failure} className="mt-5">
                            <input
                                id="token"
                                type="password"
                                value={token}
                                onChange={(event) => setToken(event.target.value)}
                                spellCheck={false}
                                autoComplete="off"
                                autoCapitalize="off"
                                autoCorrect="off"
                                onKeyDown={(event) => {
                                    if (event.key === 'Enter') {
                                        event.preventDefault();
                                        void submit();
                                    }
                                }}
                                aria-invalid={failure ? true : undefined}
                                className={`${field} font-mono text-xs`}
                            />
                        </FormField>
                    </div>

                    <div className="flex items-center justify-end gap-3 border-t border-line-soft bg-canvas/60 px-6 py-3.5">
                        <button
                            type="button"
                            className={primaryButton}
                            disabled={busy || token.trim() === ''}
                            onClick={() => void submit()}
                        >
                            <Icon name="key" className="mr-1.5 inline size-3.5 align-[-2px]" />
                            <SwapLabel
                                current={busy ? t('access.checking') : t('access.enter')}
                                options={[t('access.checking'), t('access.enter')]}
                            />
                        </button>
                    </div>
                </div>

                <SiteFooter className="mt-8" />
            </main>
        </div>
    );
}
