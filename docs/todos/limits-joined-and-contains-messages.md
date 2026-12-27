---
type: fix
spec: guidelines
size: medium
status: ready
created: 2026-12-27
---

# A format joined with `gt` is refused, and a `contains` message names an unwritten option

## Size

`medium`: one rule removed in two format families, one message, and their tests.

## Intent

A type that has valid values must build, and a message must name what the user wrote.

## Context

Run on `main`, 2026-12-27.

**1. `min` and `gt` together.** Joining a preset with one more limit is normal TypeScript, but it is refused when the
preset uses the other spelling of that limit:

| type                               | result                                                                               |
| ---------------------------------- | ------------------------------------------------------------------------------------ |
| `TF.Int8 & TF.Number<{gt: 5}>`     | **refused**: "cannot specify more than one of `min` or `gt`"                         |
| `TF.Int8 & TF.Number<{lt: 5}>`     | **refused**: "cannot specify more than one of `max` or `lt`"                         |
| `TF.Int8 & TF.Number<{min: 5}>`    | builds                                                                               |
| `TF.Positive & TF.Number<{gt: 5}>` | builds, because the preset's limit is 0. `validate` is right: 5 is refused, 6 passes |

- The rule is meant and documented (`01.overview.md`: "Use one or the other per edge: the build rejects a type with both").
  It was made for limits written by hand, where one of the two is useless. It also hits joins, where nobody wrote both.
- Its reason, "one silently dominates", does not hold for 0: there both limits are checked today.
- The rule is in `numberformat.go` and `bigintformat.go`. Dates have their own.

**2. The `contains` message.** `TF.FormattedArray<string[], {contains: string; maxContains: 0}>` says "`minContains` cannot
be greater than `maxContains`", though only `maxContains` was written. Refusing is right: `minContains` is 1 when it is
left out, so nothing fits. `{minContains: 0; maxContains: 0}` builds, and is the way to say "none".

Owner, 2026-12-27: yes to this todo.

## Direction

1. Drop the pair rule for numbers and bigints, after the owner's word (below). Every limit written is checked. Limits that no value fits are still
   refused, by the rules of the number and length params fix (built before this one, `docs/done/`).
2. Check that the readers of these limits take the stricter of the two: validators, mocks (they do since #947), the JSON
   schema (`minimum` next to `exclusiveMinimum` is legal there).
3. The message says that `minContains` is 1 by default and to write `minContains: 0` for none.
4. Dates and Temporal: look if the same join is refused there, and tell the owner with an example before changing it.

The implementer plans the details.

## Question for the owner, with the plan

Drop the documented pair rule? Recommended: yes. The build sees `{min: 5; gt: 5}` written by hand and a join as the same
type, so it cannot refuse only the first. The other way is to keep the rule and only word its message for joins: "use
`min` in the joined limit".

## Limits

`TF.Number<{min: 5; gt: 5}>` written by hand builds as well, since the build cannot tell it from a join.

## Tests

Shared validation cases for the table's rows, bigint included, at the limits themselves. The Go test of the format
params loses the pair rows and gains the message. Mocks of the joined types are valid.

## Docs

`03.type-formats/01.overview.md` and `05.date-time.md`, the line "Use one or the other per edge". The diagnostics page,
for the message.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- The four rows build and check both limits.
- The `contains` message names only what the user wrote, or says what the default is.
- No type that builds today is refused.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
