---
name: upgrading-laravel-go
description: Upgrades a Laravel for Go application to the latest (or a specified) go.laravel.com release, reads the new version's bundled upgrade guide, applies all applicable breaking-change migrations, and verifies the build and test suite. Use when asked to upgrade, update, or bump Laravel for Go / go.laravel.com.
---

# Upgrading Laravel for Go

Follow these steps in order. Read `<docs>/upgrade.md` after step 2 and never before it, because that page is the new release's, and `AGENTS.md` states how to print `<docs>`, under "External references".

## 1. Record the current version

```sh
go list -m -f '{{.Version}}{{if .Replace}} (replaced by {{.Replace.Path}}){{end}}' go.laravel.com
```

Keep that version. It decides which sections of the guide apply.

## 2. Move `go.laravel.com`

```sh
go get go.laravel.com@latest   # or the version the user asked for
go mod tidy
```

A local `replace go.laravel.com => ...` in `go.mod` stays. Do not drop it unless the user asks to. With a replace, the guide to read is that checkout's `docs/upgrade.md`.

## 3. Apply the sections that changed

- Take every section of `<docs>/upgrade.md` newer than the version from step 1, oldest first, so a multi-version jump applies cleanly.
- Search the code with the pattern each item names, and change the code that uses the old API. Skip the item that does not apply.
- Check a changed default against `bootstrap/app.go` and the deployment settings, and tell the user what to review.
- Search `.agents/skills/` for an example of a changed API and fix it in the same change.

## 4. Verify

Run the checks `README.md`, section "Develop it", lists, and run `./tdmgo llmstxt` as a smoke check of the commands. Fix what fails before you report.

## 5. Report

State the version before and after, each item that applied and the files it changed, each default that wants a review, and the result of each check.
