import '../css/app.css';
import { createRoot } from 'react-dom/client';
import { createInertiaApp, router } from '@inertiajs/react';
import { OverlayHost } from '@ui-sdk/react/overlays';
import { Component, StrictMode, useEffect, useState, type ErrorInfo, type ReactNode } from 'react';

import { bodyText } from './components/ui';
import { LanguageProvider, useT } from './i18n';
import { defaultLanguage, languageCodes } from './lang';

/** A render that throws would leave a blank page with no way back. The
 * boundary keeps the shell and offers the one action that helps. */
class Boundary extends Component<{ children: ReactNode }, { failed: boolean }> {
    state = { failed: false };

    static getDerivedStateFromError() {
        return { failed: true };
    }

    componentDidCatch(error: Error, info: ErrorInfo) {
        // The console is where a bug report starts; the page stays readable.
        console.error('page failed to render', error, info.componentStack);
    }

    render() {
        return this.state.failed ? <Crashed /> : this.props.children;
    }
}

function Crashed() {
    const t = useT();

    return (
        <div className="flex min-h-dvh items-center justify-center bg-canvas px-6 text-ink">
            <main className="max-w-sm text-center">
                <p className="text-sm leading-relaxed text-ink-soft">{t('common.crashed')}</p>
                <button
                    type="button"
                    onClick={() => window.location.reload()}
                    className={`mt-4 rounded-lg border border-line bg-surface px-3.5 py-2 ${bodyText} font-medium text-ink hover:bg-canvas`}
                >
                    {t('common.reload')}
                </button>
            </main>
        </div>
    );
}

/** Root keeps the shared language in step with every page the server sends,
 * so switching it updates the chrome without a full page load. */
function Root({ initial, children }: { initial: string; children: ReactNode }) {
    const [language, setLanguage] = useState(initial);

    useEffect(
        () =>
            router.on('success', (event) => {
                const next = (event.detail.page.props as { language?: unknown }).language;
                if (typeof next === 'string' && languageCodes.includes(next)) {
                    setLanguage(next);
                }
            }),
        [],
    );

    return (
        <LanguageProvider language={language} onLanguageChange={setLanguage}>
            {/* Development only: React runs each render and effect twice, so a
                missing cleanup shows up here rather than in a bug report. */}
            <StrictMode>
                <Boundary>{children}</Boundary>
            </StrictMode>
        </LanguageProvider>
    );
}

/** The progress bar's colour, read from the accent role the stylesheet declares
 * for the scheme this page loaded in. */
function accentColour(): string {
    const accent = getComputedStyle(document.documentElement).getPropertyValue('--color-accent').trim();

    return accent === '' ? 'currentColor' : accent;
}

void createInertiaApp({
    serverHead: true,
    progress: {
        // The bar takes a colour, not a class, so it reads the accent role from
        // the stylesheet. A hex typed here could not follow the reader's scheme:
        // it kept the light accent in the dark one. The colour is read once, at
        // the first load, so a scheme switched afterwards leaves the bar one load
        // behind, and a bar one load late is not worth a listener.
        color: accentColour(),
    },
    setup({ el, App, props }) {
        if (!el) {
            return;
        }

        // The server shares the picked language with every page. With a setup
        // function Inertia mounts nothing on its own, so the app is mounted here.
        // The setup props wrap the page, so shared props sit under initialPage.
        const page = props.initialPage as unknown as { props?: { language?: unknown } };
        const shared = page.props?.language;
        const language = typeof shared === 'string' && languageCodes.includes(shared) ? shared : defaultLanguage;

        createRoot(el).render(
            <Root initial={language}>
                <App {...props} />
                <OverlayHost />
            </Root>,
        );
    },
});
