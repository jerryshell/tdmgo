---
name: testing-laravel-go-apps
description: Writes straightforward, high-signal tests for Laravel for Go applications using HTTP feature tests, subsystem fakes, and direct tests for jobs, listeners, and scheduled logic. Use when adding or updating tests under tests/.
---

# Testing Laravel for Go Applications

`<docs>/testing.md` holds the assertion methods, the fakes, and the request helpers. The `# Testing` section of a subsystem guide (`queues.md`, `mail.md`, `events.md`, `notifications.md`, `http-client.md`) holds the fakes of that subsystem. `AGENTS.md` states how to print `<docs>`, under "External references".

`README.md`, section "Develop it", holds the commands to run before a commit. Run one file alone with `go test ./tests/feature -run TestName`.

## Write the test for the application, not the framework

- Test what this repository decides: a response, a stored row, a dispatched event. Assume routing, validation rules, middleware, and the queue worker work.
- Lead with an HTTP feature test. Send the real request, fake the side effects, assert the response and the database.
- Test a job, a listener, or a scheduled task directly in its own file, so the scheduler is not part of the test.
- Never write a test that runs a command the framework already tests, and never replace a real test with a throwaway script.

## Feature tests

- Put them in `tests/feature/`, in `package feature_test`, one file per resource, such as `accounts_test.go`.
- Build the client with `tests.New(t)` from `tests/tests.go`. That helper sets `APP_ENV=testing` and `laraveltest.RefreshDatabase`, so every test gets its own database and a rollback.
- Create the rows a test needs with a factory, in the test body, so the test shows its own data.
- Never hardcode an ID such as `1`. The sequence does not reset on rollback, so assert the ID of the model the test created.
- Move the clock, never sleep. `client.Travel(...)` is how this suite moves a day.

### What each endpoint covers

For every endpoint you add or change, cover the boundaries that apply:

- A caller without a token: the page redirects, and the API answers `401`.
- A guest or a cross-tenant caller: `403`, or `404` when the caller must not learn that a row exists.
- Invalid input: the validation error on the expected field.
- The valid path: the response, the redirect, and the stored row.

## Database

Never write cleanup code and never create a table in a test. A schema change is a migration; `database-and-models` covers them. Use a factory for the rows, and `database/factories/` gains one whenever a model gains one.
