---
type: fix
spec: guidelines
size: complex
status: ready
created: 2026-12-27
---

# The build accepts number limits that no value fits

## Size

`complex`: small code, but new build errors, which can stop a build that passes today.

## Intent

`TF.Number<{min: 5; max: 3}>` is a build error, because no value can pass. Some limits with the same fault build with
no message, and then `validate` refuses every value.

## Context

Run on `main`, 2026-12-27:

| limits                                              | today  | should be |
| --------------------------------------------------- | ------ | --------- |
| `{min: 5; max: 3}`                                  | error  | error     |
| `{min: 1; gt: 1}` (only one of the two may be used) | error  | error     |
| `{min: 5; max: 0}`, `{gt: 5; lt: 0}`                | builds | error     |
| `{min: 0; gt: 0}`                                   | builds | error     |
| `{min: 5; lt: 3}`, `{gt: 5; max: 3}`                | builds | error     |
| bigint, `{min: 5n; max: 0n}`, `{min: 5n; gt: 0n}`   | builds | error     |

- Two causes. The check takes a limit of `0` for "not set". And it compares `min` with `max` and `gt` with `lt`, never
  the mixed pairs.
- Lists and texts are right: `{minItems: 5; maxItems: 0}` and `{minLength: 5; maxLength: 0}` are errors.
- `{min: 5n; gt: 0n}` has values that fit. It is refused for every other number because only one of the two may be used.
- Mocks of such a type are always invalid, which is how it was found. No prior discussion.

## Direction

1. "Not set" means the limit is absent, not `0`.
2. Compare the stricter lower limit with the stricter upper one, exclusive or not. `{gt: 5; lt: 5}` and
   `{min: 5; lt: 5}` hold no value either.
3. `integer: true` with no whole number between the limits, `{gt: 5; lt: 5.5}`, and a `multipleOf` with no multiple
   between them: also no value. Leave them out unless the check is simple.

This stops builds that pass today, on purpose: such a type accepts nothing. The owner confirms it first, and the
release notes name it. The implementer plans the details.

## Limits

Limits that hold a value only in theory, such as two numbers so large that nothing lies between them, still build.

## Docs

The page on number formats, only if it lists the limit errors.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- Every row gives the right column, for number and bigint, as a type and as a builder.
- Limits of `0` that make sense, `{min: 0}`, `{min: 0; max: 5}`, `{max: 0}`, build as before.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
