---
type: fix
spec: guidelines
size: small
status: ready
created: 2026-12-31
---

# `mion convert` loses the pattern of a template joined to a format

## Size

`small`: one more shape the converter refuses.

## Order

First: before the update to scriptc 0.6.1 and before the breaking release (owner, 2026-12-31).

## Intent

`mion convert` must never change what a type accepts without a word.

## Context

Each example was run on `main`, 2026-12-30.

```ts
type Id = `id-${string}` & TF.String<{maxLength: 6}>;
// mion convert --to builders
const Id = TF.string({maxLength: 6}); // 'zz' passes now, the pattern is gone, no message
```

- Owner rule, 2026-12-31: what mion cannot honour is an error, never ignored in silence. This is built apart and first.
- Out of scope: a builder that can hold both rules.

## Direction

Refuse the type with the message the converter has for shapes it cannot write. The type stays as written, the rest of
the file converts, the command exits with an error. Check a template joined to each string format, and with a brand
too. The implementer plans the details.

## Docs

The page on source conversion, existing section "Shapes That Do Not Convert": one row.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- The example stays as written, with the message, and the command exits with an error.
- A template alone, and a format alone, convert as before.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
