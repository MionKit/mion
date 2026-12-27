---
type: feature
spec: guidelines
size: medium
status: ready
created: 2026-12-27
---

# `mion convert` cannot write a tuple with items after the rest

## Size

`medium`: the tuple builder gets one more option, and the converter reads and writes it.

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
- No prior discussion.

## Direction

| option                                                                    | for                           | against                    |
| ------------------------------------------------------------------------- | ----------------------------- | -------------------------- |
| a. A new builder option for the items after the rest, for example `after` | both forms say the same types | a new public option        |
| b. Convert it with the `getRunType<Mid>()` escape                         | no new option                 | the type stays in the file |
| c. Only add the missing row to the docs                                   | smallest                      | the gap stays              |

Recommended: **a**, the name for the owner to pick. Do c at once if a waits. TypeScript allows no optional item after a
rest, so the new option holds required items only. The implementer plans the details.

## Limits

A tuple that loops back through its own slot still converts only through the escape.

## Docs

The page on source conversion, existing section "Shapes That Do Not Convert", and with option a the page on builders,
existing section on tuples.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- `Mid` converts to builders and back to the same type, with the same type id.
- With option a, the builder form and the type form give the same id through both call shapes.
- Readonly and labelled tuples of this shape are covered.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
