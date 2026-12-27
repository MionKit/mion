---
type: fix
spec: full-plan
size: complex
final-size: medium
status: done
created: 2026-12-27
---

# The build accepts number, length and count params that no value fits

## Size

`complex`: small code, but new build errors, which can stop a build that passes today.

## Intent

`TF.Number<{min: 5; max: 3}>` is a build error, because no value can pass. Other params with the same fault, or that
silently check nothing, build with no message. The build refuses them too, for every format with a number limit, a
length, a count or a set of values. The owner approved the list on 2026-12-27.

## Context

Run on `main`, 2026-12-27. All of these build with no message:

| params                                                                             | today                 |
| ---------------------------------------------------------------------------------- | --------------------- |
| `{min: 5; max: 0}`, `{gt: 5; lt: 0}`, `{min: 5; lt: 3}`, `{gt: 5; max: 5}`         | accepts nothing       |
| `{gt: 5; lt: 6; integer: true}`, bigint `{gt: 5n; lt: 6n}`                         | accepts nothing       |
| `{min: 11; max: 19; multipleOf: 10}`                                               | accepts nothing       |
| `{maxLength: -1}`, `{length: 1.5}`, `{maxItems: -1}`, `{maxProperties: -1}`        | accepts nothing       |
| `EmailAddress`, `EmailParts`, `Hostname`, `DomainParts`: `minLength` over `maxLength`; `DomainParts`: `minParts` over `maxParts` | accepts nothing |
| `{allowedValues: {val: []}}`, `{allowedChars: {val: ''}}`, the `disallowed` twins  | the rule checks nothing |
| `{minLength: -1}`, `{minItems: -1}`, `{minContains: -1}`, `{maxContains: -1}`      | the limit does nothing |
| `{maxLength: 2.5}`, `{minItems: 1.5}`, `{maxParts: 2.5}`                           | works as if rounded   |

- The number check takes a limit of `0` for "not set", and compares `min` with `max` and `gt` with `lt`, never the
  mixed pairs.
- The same params come from joined types (`TF.Number<{min: 5}> & TF.Number<{max: 0}>`), builders and the JSON Schema
  names (`minimum`). They are merged before the check, so one check covers all.

## Plan

1. `formats/numeric`: one helper for number and bigint. It takes the stricter lower and the stricter upper limit, `0`
   included, and reports when no value fits, when no whole number fits, and when no multiple of a whole `multipleOf`
   fits. Exact numbers, no rounding.
2. `formats/params.go`: one helper for lengths and counts: a whole number, 0 or more, the minimum not above the maximum.
   Used by text, email, domain, URL, array, set, map and object, the halves of an email and the parts of a domain, and
   `minContains` / `maxContains`.
3. `formats/string`: an empty set of values or characters is reported.
4. Same diagnostic, `format-invalid-params`. One message per mistake, and it shows the values that clash, since a preset or a joined type may hold one.

What keeps building, with a test:

- Two limits of one side when one is `0`: `TF.Positive & TF.Number<{gt: 5}>`, `{min: 5n; gt: 0n}`. The stricter one
  counts.
- `{min: 0}`, `{max: 0}`, `{min: 0; max: 0}`, `{min: -5; max: 0}`, `{min: 5; max: 5}`, `{length: 0}`, `{maxLength: 2.0}`.
- A limit typed as plain `number`, `{min: number; max: 3}`.

## Limits

- An arm of a union that a joined limit makes impossible is refused, though the other arm fits:
  `(TF.Positive | TF.Negative) & TF.Number<{gt: 5}>`. The build already did this for limits other than `0`.
- A fractional `multipleOf` is not checked against the limits: its rounding is not exact.
- `gt` and `lt` so close that JavaScript has no number between them still build.
- Limits that clash with the shape of the type still build: `[string, string]` with `minItems: 3`, `{a: string}` with
  `maxProperties: 0`.
- A type used only in a JSON encode or decode function, or in a format transform, is not checked.
- `minContains` and `maxContains` are read only next to `contains`; alone they do nothing and still build.

## Docs

The tip on the type formats overview says the build rejects `{min: 0, gt: 0}`. It names `{min: 1, gt: 1}` instead, and
the new errors.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- Every row of the table is a build error, as a type and as a builder, also inside a union, an optional property and a
  list.
- What keeps building does, with a test.
- The full test run and the docs examples build, and every existing type that is refused is reported to the owner.
- The release notes name the new errors: the commit is a breaking one, and the changelog is written from commits.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
