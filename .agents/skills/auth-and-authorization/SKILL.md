---
name: auth-and-authorization
description: Implements authentication, login flows, session/request guards, policies, and permission checks in Laravel for Go. Use when working on login, registration, logout, protected routes, policies, email verification, password resets, or social login.
---

# Authentication & Authorization

`<docs>/authentication.md`, `authorization.md`, `passwords.md`, `verification.md`, and `social-login.md` hold the API: the guards, the session middleware, the policy type, and the email flows. `AGENTS.md` states how to print `<docs>`, under "External references".

## What this repository does

Access control is a token in the database, not a session. `AGENTS.md`, rule 10 under "How the miner works", is the only copy of that rule, and the code is in `internal/access/`: the cookie, the role split, the refusal lines, and the CSRF check in `internal/csrf`. Read the rule and the package before you change either. `handlers/gate/` serves the page a caller without a token lands on.

A session exists for `models.User` only. `bootstrap/app.go` appends `auth.Session[models.User]{}` to the `web` middleware group, and the page reads its user through the middleware, not through a handler.

## Rules that bite

- A secret field keeps `json:"-"`, so it cannot reach a page or a JSON response. `AGENTS.md`, section "Secrets", is the rule for a stored credential.
- Authentication is not authorization, and validation is not authorization. A protected action is checked on its own.
- Answer `404` rather than `403` when a caller must not learn that a row exists.
- A policy is a function that returns `auth.Ability`, placed below its model in `models/<model>.go`. `authorization.md` holds `auth.Allow`, `auth.Deny`, and `auth.Authorize`.
