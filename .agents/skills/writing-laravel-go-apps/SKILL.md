---
name: writing-laravel-go-apps
description: Builds and refactors Laravel for Go application code using the installed framework's Markdown documentation, resource-oriented handlers, and idiomatic Laravel for Go patterns. Use when adding features, routes, handlers, models, migrations, validation, jobs, mail, events, scheduling, or any backend application code.
---

# Writing Laravel for Go Applications

## Read the installed documentation first

The `go.laravel.com` module in `go.mod` bundles the Markdown documentation of the version this application uses. `AGENTS.md` states how to print its directory, under "External references". `.agents/skills/writing-laravel-go-apps/scripts/docs-path.sh` prints the same directory. `<docs>/documentation.md` is the table of contents.

Read the page for the API you change before you change it. Never guess from Laravel PHP or from another Go framework. A page wins over a memory, and the installed copy wins over the website.

| Area | Page |
| --- | --- |
| Handlers, routing, requests, responses | `handlers.md`, `routing.md`, `requests.md`, `responses.md` |
| Models, queries, migrations | `models.md`, `queries.md`, `migrations.md` |
| Validation, authorization | `validation.md`, `authentication.md`, `authorization.md` |
| Jobs, events, scheduling | `queues.md`, `events.md`, `scheduling.md` |
| Inertia, tests | `inertia.md`, `testing.md` |

## Where code lives in this repository

| Thing | Path |
| --- | --- |
| Page routes and rate limiters | `routes/web.go`, `bootstrap/app.go` |
| JSON routes | `routes/api.go` |
| Page handlers | `handlers/<resource>/`, one package per page |
| JSON handlers | `handlers/api/` |
| Models | `models/` |
| Jobs, listeners, events | `jobs/jobs.go`, `listeners/listeners.go`, `events/` |
| Console commands and the schedule | `commands/commands.go` |
| Service wiring | `services/services.go` |
| Migrations | `database/migrations/`, listed in `migrations.All` |
| Factories | `database/factories/` |
| Feature tests | `tests/feature/` |

The framework discovers nothing. A job, listener, or command that is not in its `All` list never runs. `queues-and-workflows` covers the lists.

## Handlers

`handlers.md` holds the shape of a handler. `AGENTS.md`, section "Conventions", holds the rules this repository adds: the standard actions, the sub-resource package for an operation that fits none of them, and a lean body.

A handler reads its typed input, authorizes, does the work, and returns a response. Work that does not fit goes to the domain package that owns it, or to `jobs/`, `services/`, or `internal/`, never into a longer handler body.

## Style

`AGENTS.md`, section "Conventions", is the only copy of the style rules: names, file size, comments, and the grouping of code by domain. Read it before you add a package, because it wins over a habit from another project.
