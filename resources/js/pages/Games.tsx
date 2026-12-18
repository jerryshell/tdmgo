import { useMemo, useRef, useState } from 'react';
import { Checkbox, CheckboxIndicator } from '@ui-sdk/react/checkbox';
import { Button } from '@ui-sdk/react/button';

import { useT } from '../i18n';
import { useAccess } from '../lib/access';
import { priorityModeKey } from '../lang';
import AppShell, { Card } from '../components/AppShell';
import {
    Icon,
    SearchField,
    Section,
    SavedMark,
    cardBody,
    cardFoot,
    cardHead,
    cardRow,
    controlLabel,
    Empty,
    GameCover,
    field,
    iconButton,
    secondaryButton,
} from '../components/ui';
import { GameLink } from '../components/GameHint';
import { api, type Game, type Settings } from '../lib/api';
import { useSavedMark } from '../lib/saved';

interface GameEntry extends Game {
    priority: boolean;
    excluded: boolean;
}

interface Props {
    games: GameEntry[];
    settings: Settings;
}

/** Games keeps the priority list ordered and the excluded games marked. */
export default function Games({ games: initial, settings: initialSettings }: Props) {
    const [games, setGames] = useState<GameEntry[]>(initial);
    const [settings, setSettings] = useState<Settings>(initialSettings);
    const [priority, setPriority] = useState<string[]>(initialSettings.priority);
    const [query, setQuery] = useState('');
    const [custom, setCustom] = useState('');
    const [failure, setFailure] = useState('');
    const t = useT();
    const { canWrite } = useAccess();

    const exclude = useMemo(() => games.filter((game) => game.excluded).map((game) => game.name), [games]);

    // The priority list holds names, and a category is addressed by its slug. A
    // name this inventory never saw has no slug yet, and GameLink opens Twitch's
    // search for it.
    const slugOf = useMemo(() => {
        const byName = new Map(games.map((game) => [game.name, game.slug]));

        return (name: string) => byName.get(name) ?? '';
    }, [games]);

    // No save button here either: a change to the list is the change. Writes
    // are debounced so dragging a game up three places costs one request.
    const pending = useRef<number | null>(null);
    const { saved, markSaved } = useSavedMark();

    /** Reads the lists back from the server after a write it refused. */
    const restore = async () => {
        try {
            const fresh = await api.games();
            setGames(fresh.games.map((game) => ({ ...game, priority: game.priority, excluded: game.excluded })));
            setPriority(fresh.settings.priority);
            setSettings(fresh.settings);
        } catch {
            /* a reload would show the same thing; the message is enough */
        }
    };

    const commit = (nextPriority: string[], nextExclude: string[]) => {
        setPriority(nextPriority);
        setGames((current) =>
            current.map((game) => ({
                ...game,
                priority: nextPriority.includes(game.name),
                excluded: nextExclude.includes(game.name),
            })),
        );
        setFailure('');

        if (pending.current !== null) {
            window.clearTimeout(pending.current);
        }

        pending.current = window.setTimeout(async () => {
            try {
                // Only the two lists this page owns. Sending the whole object
                // would carry every other field back as a stale copy.
                setSettings(await api.updateSettings({ priority: nextPriority, exclude: nextExclude }));
                markSaved();
            } catch (problem) {
                setFailure(
                    problem instanceof Error && problem.message !== '' ? problem.message : t('games.saveFailed'),
                );

                // The page moved before the server agreed. Show what the server
                // holds, not what was hoped for.
                await restore();
            }
        }, 450);
    };

    const togglePriority = (name: string) => {
        const nextPriority = priority.includes(name) ? priority.filter((value) => value !== name) : [...priority, name];

        // A game cannot be both wanted and excluded.
        commit(
            nextPriority,
            exclude.filter((value) => value !== name),
        );
    };

    const toggleExcluded = (name: string) => {
        const nextExclude = exclude.includes(name) ? exclude.filter((value) => value !== name) : [...exclude, name];

        commit(nextExclude.includes(name) ? priority.filter((value) => value !== name) : priority, nextExclude);
    };

    const movePriority = (index: number, step: number) => {
        const target = index + step;
        if (target < 0 || target >= priority.length) {
            return;
        }

        const next = [...priority];
        [next[index], next[target]] = [next[target], next[index]];
        commit(next, exclude);
    };

    const addPriority = () => {
        const name = custom.trim();
        if (name === '') {
            return;
        }

        commit(
            priority.includes(name) ? priority : [...priority, name],
            exclude.filter((value) => value !== name),
        );
        setCustom('');
    };

    const visible = games.filter((game) => game.name.toLowerCase().includes(query.trim().toLowerCase()));

    return (
        <AppShell title={t('games.title')}>
            {failure ? (
                <p
                    aria-live="polite"
                    className="mb-5 rounded-xl border border-danger/25 bg-danger-soft px-4 py-3 text-sm text-danger-ink"
                >
                    {failure}
                </p>
            ) : null}

            <div className="space-y-8">
                <Section title={t('games.priority')} aside={<SavedMark saved={saved} />}>
                    <Card>
                        <p className={`text-xs leading-relaxed text-ink-soft ${cardHead}`}>{t('games.priorityHint')}</p>

                        {priority.length === 0 ? (
                            <p className="flex items-center gap-2 px-6 py-6 text-sm text-ink-soft">
                                <Icon name="games" className="size-4 shrink-0 text-ink-faint" />
                                <span>
                                    {t('games.nonePriority', {
                                        mode: t(
                                            settings.priority_only
                                                ? 'settings.priorityOnly'
                                                : priorityModeKey(settings.priority_mode),
                                        ),
                                    })}
                                </span>
                            </p>
                        ) : (
                            <ol className="divide-y divide-line-soft">
                                {priority.map((name, index) => (
                                    <li key={name} className={`flex flex-wrap items-center gap-x-3 gap-y-2 ${cardRow}`}>
                                        <span className="min-w-5 shrink-0 text-right text-xs tabular-nums text-ink-faint">
                                            {index + 1}
                                        </span>
                                        {/* The name keeps a line of its own on a
                                            narrow phone: three move buttons took
                                            the room it needs, and the row read
                                            `Counter-Strik…`. */}
                                        <span className="min-w-0 flex-1 basis-32 truncate text-sm">
                                            <GameLink name={name} slug={slugOf(name)} />
                                        </span>

                                        <div className="ml-auto flex shrink-0 items-center gap-0.5">
                                            <button
                                                type="button"
                                                onClick={() => movePriority(index, -1)}
                                                aria-label={t('games.moveUp', { name })}
                                                disabled={!canWrite || index === 0}
                                                className={`${iconButton} text-ink-faint hover:bg-canvas hover:text-ink`}
                                            >
                                                <Icon name="arrowUp" className="size-3.5" />
                                            </button>
                                            <button
                                                type="button"
                                                onClick={() => movePriority(index, 1)}
                                                aria-label={t('games.moveDown', { name })}
                                                disabled={!canWrite || index === priority.length - 1}
                                                className={`${iconButton} text-ink-faint hover:bg-canvas hover:text-ink`}
                                            >
                                                <Icon name="arrowDown" className="size-3.5" />
                                            </button>
                                            <button
                                                type="button"
                                                onClick={() => togglePriority(name)}
                                                aria-label={t('games.removePriority', { name })}
                                                disabled={!canWrite}
                                                className={`${iconButton} text-ink-faint hover:bg-danger-soft hover:text-danger`}
                                            >
                                                <Icon name="x" className="size-3.5" />
                                            </button>
                                        </div>
                                    </li>
                                ))}
                            </ol>
                        )}

                        <form
                            className={`flex gap-2 bg-canvas/60 ${cardFoot}`}
                            onSubmit={(event) => {
                                event.preventDefault();
                                addPriority();
                            }}
                        >
                            <input
                                value={custom}
                                readOnly={!canWrite}
                                onChange={(event) => setCustom(event.target.value)}
                                placeholder={t('games.addPriorityPlaceholder')}
                                aria-label={t('games.addPriorityPlaceholder')}
                                className={`min-w-0 flex-1 ${field}`}
                            />
                            <Button
                                type="submit"
                                className={secondaryButton}
                                disabled={!canWrite || custom.trim() === ''}
                                title={canWrite ? undefined : t('common.readOnly')}
                            >
                                <Icon name="plus" className="mr-1.5 inline size-3.5 align-[-2px]" />
                                {t('games.addPriority')}
                            </Button>
                        </form>
                    </Card>
                </Section>

                <Section title={t('games.excluded')}>
                    <Card>
                        <div className={`flex flex-wrap items-center gap-2 ${cardBody}`}>
                            {exclude.length === 0 ? (
                                <p className="text-sm text-ink-soft">{t('games.noneExcluded')}</p>
                            ) : (
                                exclude.map((name) => (
                                    <span
                                        key={name}
                                        className="inline-flex max-w-full min-w-0 items-center gap-1.5 rounded-full border border-danger/20 bg-danger-soft px-2.5 py-1 text-left text-xs font-medium text-danger-ink"
                                    >
                                        <GameLink
                                            name={name}
                                            slug={slugOf(name)}
                                            className="min-w-0 [overflow-wrap:anywhere]"
                                        />
                                        <button
                                            type="button"
                                            onClick={() => toggleExcluded(name)}
                                            aria-label={t('games.includeAgain', { name })}
                                            title={canWrite ? t('games.includeAgain', { name }) : t('common.readOnly')}
                                            disabled={!canWrite}
                                            className="shrink-0 rounded-full p-1 text-danger-ink transition-colors hover:bg-danger/10 disabled:cursor-not-allowed disabled:opacity-50"
                                        >
                                            <Icon name="x" className="size-3" />
                                        </button>
                                    </span>
                                ))
                            )}
                        </div>
                    </Card>
                </Section>

                <Section
                    title={t('games.title')}
                    aside={<span className="text-xs text-ink-faint tabular-nums">{visible.length}</span>}
                >
                    <SearchField value={query} onChange={setQuery} label={t('games.search')} className="mb-3" />

                    {visible.length === 0 ? (
                        <Card>
                            <Empty icon="games" title={t('games.noneMatch')} />
                        </Card>
                    ) : (
                        <ul className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                            {visible.map((game) => {
                                const wanted = priority.includes(game.name);
                                const rank = wanted ? priority.indexOf(game.name) + 1 : 0;

                                return (
                                    <li
                                        key={game.id || game.name}
                                        className={`flex min-w-0 flex-wrap items-center justify-between gap-x-3 gap-y-2 rounded-xl border px-3.5 py-2.5 transition-colors ${
                                            wanted ? 'border-accent/30 bg-accent-soft/50' : 'border-line bg-surface'
                                        }`}
                                    >
                                        {/* A basis the two controls cannot squeeze:
                                            with the cover beside it the name read
                                            `C.` on a 320 pixel phone, and the
                                            controls move to the line under it
                                            instead. */}
                                        <div className="flex min-w-0 flex-1 basis-52 items-center gap-3">
                                            <GameCover url={game.box_art_url} />

                                            <div className="min-w-0 flex-1">
                                                <div className="flex min-w-0 items-center gap-2 text-sm font-medium">
                                                    <p className="min-w-0 truncate">
                                                        <GameLink name={game.name} slug={game.slug} />
                                                    </p>
                                                    {rank > 0 ? (
                                                        <span className="shrink-0 text-xs font-normal text-accent-ink tabular-nums">
                                                            #{rank}
                                                        </span>
                                                    ) : null}
                                                </div>
                                                <p className="truncate font-mono text-xs text-ink-faint">{game.slug}</p>
                                            </div>
                                        </div>

                                        <div className="flex shrink-0 items-center gap-3 text-xs text-ink-soft">
                                            <label className={`${controlLabel} ${canWrite ? '' : 'opacity-60'}`}>
                                                <Checkbox
                                                    checked={wanted}
                                                    disabled={!canWrite}
                                                    onCheckedChange={() => togglePriority(game.name)}
                                                    className="grid size-4 place-items-center rounded border border-muted-line bg-surface data-checked:border-accent data-checked:bg-accent"
                                                    aria-label={t('games.priorityFor', { name: game.name })}
                                                >
                                                    <CheckboxIndicator className="text-[10px] leading-none text-on-ink">
                                                        ✓
                                                    </CheckboxIndicator>
                                                </Checkbox>
                                                {t('games.priority')}
                                            </label>

                                            <label className={`${controlLabel} ${canWrite ? '' : 'opacity-60'}`}>
                                                <Checkbox
                                                    checked={game.excluded}
                                                    disabled={!canWrite}
                                                    onCheckedChange={() => toggleExcluded(game.name)}
                                                    className="grid size-4 place-items-center rounded border border-muted-line bg-surface data-checked:border-danger data-checked:bg-danger"
                                                    aria-label={t('games.excludeFor', { name: game.name })}
                                                >
                                                    <CheckboxIndicator className="text-[10px] leading-none text-on-ink">
                                                        ✓
                                                    </CheckboxIndicator>
                                                </Checkbox>
                                                {t('games.excluded')}
                                            </label>
                                        </div>
                                    </li>
                                );
                            })}
                        </ul>
                    )}
                </Section>
            </div>
        </AppShell>
    );
}
