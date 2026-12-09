import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

/** Every file that draws a page or the chrome around it. `ui.tsx` is left
 *  out on purpose: it is where the numbers are declared. */
const roots = [
    'resources/js/pages',
    'resources/js/components/AppShell.tsx',
    'resources/js/components/AccessPanel.tsx',
    'resources/js/components/CommandPalette.tsx',
    'resources/js/components/DropProgress.tsx',
    'resources/js/app.tsx',
];

/** The measurements a page may not write itself. Each has a token in
 *  `components/ui.tsx`, and a second copy is how two screens start to drift. */
const declaredElsewhere: [RegExp, string][] = [
    [/text-\[13px\]/, 'bodyText'],
    [/text-\[15px\]/, 'cardTitle or wordmark'],
    [/[`"'\s]p-6[`"'\s]/, 'cardBody'],
];

function files(path: string): string[] {
    if (statSync(path).isFile()) {
        return [path];
    }

    return readdirSync(path).flatMap((name) => {
        const child = join(path, name);

        return statSync(child).isDirectory() ? files(child) : [child];
    });
}

describe('the interface keeps one look', () => {
    it('writes no measurement a token already declares', () => {
        const findings: string[] = [];

        for (const path of roots.flatMap(files)) {
            if (!path.endsWith('.tsx') && !path.endsWith('.ts')) {
                continue;
            }

            readFileSync(path, 'utf8')
                .split('\n')
                .forEach((line, index) => {
                    for (const [pattern, token] of declaredElsewhere) {
                        if (pattern.test(line)) {
                            findings.push(`${path}:${index + 1} writes it by hand, use ${token}`);
                        }
                    }
                });
        }

        expect(findings).toEqual([]);
    });
});
