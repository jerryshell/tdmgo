---
name: database-and-models
description: Builds models, relationships, queries, migrations, schema changes, and factories in Laravel for Go. Use when creating or modifying models under models/, writing migrations under database/migrations/, querying the database, or defining factories.
---

# Database, Models & Migrations

`<docs>/models.md`, `model-relationships.md`, `queries.md`, `migrations.md`, `schema.md`, `pagination.md`, `factories.md`, and `database.md` hold the API: the struct tags, the query builders, and the schema helpers. `AGENTS.md` states how to print `<docs>`, under "External references".

## Models

- A model is a plain struct in `models/`. No base type.
- Every field carries a `json` tag. A nullable column is a pointer. A column with a database default carries `db:",default"`.
- Pass a `context.Context` to every call that reads or writes, and to the method that runs a `model.Query[T]()`. `model.Query[T]()` itself takes no context. A handler passes `r`; a job passes `ctx`; a test passes `client.Context()`.
- A relationship is never lazy. Load what a page shows with `With`, or query it through `model.Related`. The tags and the query API are in `models.md`.
- `AGENTS.md` states the rest of the model rules, and it is their only copy.

## Migrations

- `go run . make:migration` writes the file and adds it to `migrations.All` in `database/migrations/migrations.go`. A migration written by hand must be added to that list, or it never runs.
- The framework runs a migration inside a transaction, so pass `ctx` to every `schema.*`, `db.*`, and `model.*` call.
- A migration is forward. There is no `down` function and no rollback command, so a schema change is a new file beside the old one, never an edit to it.
- `AGENTS.md`, section "Releasing", states which file the migration history starts from.
- A framework-managed table uses its own helper in the list: `cache.CreateTables`, `feature.CreateTable`, `queue.CreateTables`, `session.CreateTable`, `workflow.CreateTables`.

## Queries

- A list page eager loads what it draws, counts with `WithCount`, chunks what it walks, and orders by a deterministic key, with a unique tie-breaker such as `id`.
- Never put untrusted input into raw SQL. Bind the parameters, and allow-list a user-chosen sort column.

## Factories

`database/factories/` gains a factory beside every new model, and a test builds its rows through it. `testing-laravel-go-apps` covers how a test uses one.
