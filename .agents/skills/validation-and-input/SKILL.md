---
name: validation-and-input
description: Validates request bodies, query strings, forms, uploads, and custom rules in Laravel for Go. Use when defining input or query structs, validating requests, handling PATCH updates, or writing custom validation rules.
---

# Validation & Typed Request Input

`<docs>/validation.md` holds the rule catalog, the nested and list rules, the messages, and the custom rule API. `<docs>/requests.md` holds the readers. `AGENTS.md` states how to print `<docs>`, under "External references".

## The rules this repository adds

- Read input through a typed struct, never as a loose value. The framework has no untyped field reader.
- A body and a query string are separate. `r.Validate[T]()` and `r.Bind[T]()` read the body only, and `r.Query[T]()` and `r.QueryInto(&filters)` read the query string only.
- Write the rules on a pointer receiver, `func (f *StoreAccount) Rules() validation.Rules`, with `validation.For` and `rule.Field`, so a misspelled field fails the build instead of the request.
- A Go field type already enforces the type rule. Do not add one.
- Never validate into a model. Validate into an input struct and copy the allowed fields, so a caller cannot set a field the form does not offer.
- A nullable field is a pointer. An empty text input becomes `null`, so the model must expect that.
- A `PATCH` uses `validation.Sometimes[T]`, where an absent field keeps its value and `null` clears it.
- Money is `numeric.Decimal`, never `float64`.
- A rule used once lives beside its handler, as `rule.Func`. A rule used twice lives in `rules/`.

## Failures

Pass the error from `r.Validate[T]()` to `web.Fail(err)`. The framework then redirects a web or Inertia form back with the errors on the fields, and answers a JSON client with `422`. `AGENTS.md`, section "Logging", states what a refused request writes to the log.

## Outside a request

A command or a job validates with `validation.Validate(ctx, &input)`, which runs the same rules without a request.
