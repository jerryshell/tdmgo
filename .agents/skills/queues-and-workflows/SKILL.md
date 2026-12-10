---
name: queues-and-workflows
description: Builds queued jobs, durable workflows, events, listeners, scheduled tasks, and background work in Laravel for Go. Use when adding jobs, workflows, events, listeners, or scheduled tasks.
---

# Queues, Workflows, Events & Scheduling

`<docs>/queues.md`, `workflows.md`, `events.md`, `scheduling.md`, and `tasks.md` hold the API, the retry rules, and the replay rules of a workflow. `AGENTS.md` states how to print `<docs>`, under "External references".

## Which one to use

- A job, for work that leaves the request goroutine and needs a retry: a webhook, an export, a slow call.
- A workflow, for a process that spans hours or days, sleeps between steps, or waits for a callback.
- An event and a listener, for a side effect of an action that already happened.
- A goroutine of the running process, for work that needs no durability.

## The lists this repository keeps

The framework discovers nothing. A job that is not in `jobs.All` never runs, and a listener that is not in `listeners.All` does nothing, silently.

| Thing | List | Path |
| --- | --- | --- |
| Jobs | `jobs.All` | `jobs/jobs.go` |
| Listeners | `listeners.All` | `listeners/listeners.go` |
| Events | — | `events/` |
| Commands | `commands.All` | `commands/commands.go` |

A workflow needs its own list and its wiring in `bootstrap.Options`; `workflows.md` holds both. `go run . make:job` writes the file and adds it to the list.

## Rules that bite

- A job carries a value that survives encoding: an ID, or a plain struct. Never a connection and never a `*web.Request`.
- A scheduled callback stays thin. It dispatches a job or calls a function, so a test calls that job or function directly and never runs the scheduler.
- A test builds its client with `tests.New(t)`, which sets `QUEUE_CONNECTION=sync`. A job a handler dispatches therefore runs inside the test unless the test fakes the queue; `testing-laravel-go-apps` and `<docs>/testing.md` cover the fake.
