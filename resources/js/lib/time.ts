// Timestamps travel as ISO text. A time the server never set is Go's zero
// time, "0001-01-01T00:00:00Z", and nothing the interface draws has a year
// before 2000, so that bound tells a missing moment from a real one.

const earliestYear = 2000;

/** parseStamp returns the moment an ISO timestamp names, or null when the
 *  value is missing, unreadable, or the server's zero time. */
export function parseStamp(value: string | null | undefined): Date | null {
    if (!value) {
        return null;
    }

    const date = new Date(value);
    if (Number.isNaN(date.getTime()) || date.getUTCFullYear() < earliestYear) {
        return null;
    }

    return date;
}
