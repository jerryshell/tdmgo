import { fileURLToPath, URL } from 'node:url';

import inertia from '@inertiajs/vite';
import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import laravel from 'laravel-vite-plugin';
import { defineConfig, lazyPlugins } from 'vite-plus';

export default defineConfig({
    // The `@/` prefix tsconfig.json declares, so the type checker and the
    // bundler resolve an import to the same file.
    resolve: {
        alias: { '@': fileURLToPath(new URL('./resources/js', import.meta.url)) },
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
    plugins: lazyPlugins(() => [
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
