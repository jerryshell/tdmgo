import { usePage } from '@inertiajs/react';

/** What the guard told the page about the caller. */
export interface Access {
    /** "admin", "guest", or "open" when access control is off. */
    role: string;
    /** The token's label, empty in the open state. */
    name: string;
    /** False until the first token exists. */
    enabled: boolean;
}

const fallback: Access = { role: 'open', name: '', enabled: false };

/** useAccess reads the caller's role from the shared props. */
export function useAccess(): Access & { canWrite: boolean } {
    const shared = (usePage().props as unknown as { access?: Access }).access ?? fallback;

    return { ...shared, canWrite: shared.role === 'admin' || shared.role === 'open' };
}
