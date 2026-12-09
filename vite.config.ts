import { fileURLToPath, URL } from 'node:url';

import inertia from '@inertiajs/vite';
import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import laravel from 'laravel-vite-plugin';
import { defineConfig, lazyPlugins } from 'vite-plus';

// The Laravel plugin refuses to run where CI is set, because it reads that as
// a request for the HMR server. A unit test needs none of the build plugins:
// Vite compiles the one component and the catalog a test imports itself.
const testing = process.env.VITEST === 'true';

export default defineConfig({
    // The `@/` prefix tsconfig.json declares, so the type checker and the
    // bundler resolve an import to the same file.
    resolve: {
        alias: { '@': fileURLToPath(new URL('./resources/js', import.meta.url)) },
    },
    build: {
        rolldownOptions: {
            output: {
                // React, Inertia and ui-sdk change once a dependency is
                // upgraded, and the pages change every release. One chunk for
                // each keeps the library half in the browser's cache across a
                // deploy instead of re-downloading it with the page code.
                codeSplitting: {
                    groups: [
                        { name: 'react', test: /node_modules[\\/](react|react-dom|scheduler)[\\/]/, priority: 30 },
                        { name: 'inertia', test: /node_modules[\\/]@inertiajs[\\/]/, priority: 20 },
                        { name: 'ui-sdk', test: /node_modules[\\/]@ui-sdk[\\/]/, priority: 20 },
                        { name: 'vendor', test: /node_modules/, priority: 10, maxSize: 250000 },
                    ],
                },
            },
        },
    },
    lint: {
        ignorePatterns: ['public/**', 'bootstrap/ssr/**', 'storage/**'],
        plugins: ['react', 'jsx-a11y', 'import'],
        options: { denyWarnings: true, typeAware: true, typeCheck: true },
    },
    fmt: {
        printWidth: 120,
        tabWidth: 4,
        singleQuote: true,
        ignorePatterns: ['**/*.md', 'resources/views/**'],
    },
    plugins: testing
        ? []
        : lazyPlugins(() => [
              laravel({
                  input: ['resources/css/app.css', 'resources/js/app.tsx'],
                  refresh: false,
                  detectTls: false,
              }),
              inertia(),
              react({ compiler: true }),
              tailwindcss(),
          ]),
    // `vp test` reads these. The suite covers the pure helpers the interface
    // leans on, so a wrong word or a wrong minute is a failed test rather than
    // a screenshot someone has to read.
    test: {
        include: ['resources/js/**/*.test.ts'],
        environment: 'node',
    },
    server: {
        host: 'localhost',
        watch: { ignored: ['**/storage/**'] },
    },
});
