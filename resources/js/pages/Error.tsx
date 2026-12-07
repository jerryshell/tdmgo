interface Props {
    error: {
        status: number;
        message: string;
    };
}

/** The error page keeps the app's paper, so a lost route still looks like home. */
export default function Error({ error }: Props) {
    return (
        <div className="flex min-h-dvh items-center justify-center bg-canvas px-6 text-ink">
            <main className="flex items-center gap-4">
                <span className="border-r border-line pr-4 text-lg font-semibold tabular-nums text-ink-faint">
                    {error.status}
                </span>
                <p className="max-w-sm text-sm text-ink-soft text-pretty">{error.message}</p>
            </main>
        </div>
    );
}
