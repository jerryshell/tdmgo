---
name: inertia-frontend
description: Builds Inertia v3, React, TypeScript, and Tailwind frontend pages and forms in a Laravel for Go application. Use when creating or editing files under resources/js/, resources/css/, resources/views/, or wiring Inertia responses and shared props.
---

# Inertia Frontend (React + TypeScript + Vite Plus)

`<docs>/inertia.md` holds the server half: render, shared props, flash data, deferred props, the error page, and page tests. `AGENTS.md` states how to print `<docs>`, under "External references". The client half of Inertia v3 (`@inertiajs/react`, `useForm`, persistent layouts) is at https://inertiajs.com/docs/v3; its server examples are Laravel PHP, so take a server fact from `<docs>/inertia.md` and never from there.

## Layout

| Thing | Path |
| --- | --- |
| Client entry | `resources/js/app.tsx` |
| Page components | `resources/js/pages/`, named as `inertia.Render` names them |
| Shared components | `resources/js/components/` |
| Message catalog | `resources/js/lang/index.ts` |
| Root template | `resources/views/app.html` |
| Tailwind entry | `resources/css/app.css` |
| Middleware, shared props, error page | `bootstrap/app.go` |

Keep a type that one page uses in that page's file. Keep a component that two pages draw in `resources/js/components/`.

## The rules this repository adds

`AGENTS.md` holds them, and it is their only copy: section "One look for one thing" for a measurement, a component, a colour role, and a font; section "Conventions" for the message catalog and the React Compiler. Read both before you write a component.

Two consequences, because they fail the build rather than the review:

- Every word comes from `resources/js/lang/index.ts`, in every language, in the same commit. A missing key fails TypeScript.
- `npm test` runs `resources/js/consistency.test.ts`, which fails a page that writes one of the measurements `resources/js/components/ui.tsx` already declares. A row, a card, or an empty state drawn by hand is left to a review.

## Wiring a page

- Render from a `web` route with `inertia.Render`, and run `inertia.Middleware` on that route group.
- Pass only what the page draws. A secret field carries `json:"-"`.
- Return `web.Redirect` or `web.RedirectRoute` after a write, so Inertia follows the redirect and the validation errors arrive with it.
- A one-time message goes through `inertia.Flash` and is read from `usePage()`. `<docs>/inertia.md` holds both.

## Commands

`README.md`, section "Develop it", holds the build, the type check, and the lint. A page that changed is checked by `npm run check`, and a change a screenshot shows is followed by `npm run screenshots`, which `AGENTS.md` covers under "Screenshots".
