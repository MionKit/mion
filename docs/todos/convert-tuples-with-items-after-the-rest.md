---
type: docs
spec: guidelines
size: trivial
status: ready
created: 2026-12-27
---

# The docs do not say that `mion convert` refuses a tuple with items after the rest

## Size

`trivial`: one row in a table.

## Intent

`mion convert` rewrites types as builders and back. It refuses a tuple whose rest is not last, although mion supports
the type everywhere else. The list of shapes that do not convert has no row for it.

## Context

Run on `main`, 2026-12-27, with `mion convert --to builders`:

```ts
type Two = [boolean, string]; // RT.tuple({required: [RT.boolean(), TF.string()]})
type Last = [boolean, ...string[]]; // RT.tuple({required: [RT.boolean()], rest: TF.string()})
type Mid = [boolean, ...string[], number]; // convert-unsupported-kind: a tuple is not convertible yet
```

- `Mid` stays as written, the rest of the file converts, and the command exits with an error code. So nothing is lost.
- The cause: the builder has `required`, `optional` and `rest`. Nothing says which items come after the rest.
- `RT.tuple` cannot build this type by hand either, so the builders miss a type that the type form has.
- Owner, 2026-12-31: **option c** now, the docs row. The builder option (a) only when a user asks for it.

## Direction

| option                                                                    | for                           | against                    |
| ------------------------------------------------------------------------- | ----------------------------- | -------------------------- |
| a. A new builder option for the items after the rest, for example `after` | both forms say the same types | a new public option        |
| b. Convert it with the `getRunType<Mid>()` escape                         | no new option                 | the type stays in the file |
| c. Only add the missing row to the docs                                   | smallest                      | the gap stays              |

Decided: **c**. The row says the type stays as written, the rest of the file converts, and the command exits with an
error.

## Limits

`mion convert` still refuses the type, and `RT.tuple` still cannot build it.

## Docs

The page on source conversion, existing section "Shapes That Do Not Convert".

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- The section has the row.
- The simplify-docs pass ran on every touched page, committed on its own. No source file is touched.
