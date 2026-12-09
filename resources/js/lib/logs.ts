import { type LogEntry } from './api';

/** formatLogLines turns the lines a person is looking at into one block of text
 *  they can paste into a bug report, an issue or a chat.
 *
 *  The level is the whole name (`WARNING`), not the three-letter tag the page
 *  draws (`WRN`), because the pasted text is read beside the server's own log
 *  lines and those spell the level out. The stamp is the one the list draws, so
 *  a pasted line says the same time as the row it came from. The list arrives
 *  oldest first and keeps that order. The last line ends the text, so a paste
 *  adds no empty line of its own. */
export function formatLogLines(entries: LogEntry[]): string {
    return entries
        .map((entry) => `${new Date(entry.time).toLocaleTimeString()} ${entry.level} ${entry.message}`)
        .join('\n');
}
