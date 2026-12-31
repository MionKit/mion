---
type: fix
spec: guidelines
size: small
final-size: small
status: done
created: 2026-12-31
---

# `mion convert` loses the pattern of a template joined to a format

## Size

`small`: one more shape the converter refuses.

Final: as sized. Literals joined to a format were added, one more kind in the same check.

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

Shipped as below, for a literal joined to a format too (orchestrator, 2026-12-31).

Refuse the type with the message the converter has for shapes it cannot write. The type stays as written, the rest of
the file converts, the command exits with an error. Check a template joined to each string format, and with a brand
too. The implementer plans the details.

## Docs

The page on source conversion, existing section "Shapes That Do Not Convert": one row.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- The example stays as written, with the message, and the command exits with an error.
- A literal, a union of literals, an enum and a template with fixed parts, joined to a format, are refused too.
- A template alone, and a format alone, convert as before.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Plan: the refusal (approved 2026-12-31)

- One check in the converter: a template or a literal that carries a format is refused with `convert-unsupported-kind`
  and "a template or a literal joined to a format is not convertible yet". No new diagnostic, flag or option.
- It runs in both directions, and for the text inside `getRunType<…>()`:

  ```ts
  type Lit = 'abc' & TF.String<{maxLength: 6}>; // was TF.string({maxLength: 6}): 'zz' passed
  type Un = ('a' | 'b') & TF.String<{maxLength: 6}>; // was a union of two TF.string({maxLength: 6})
  ```

- A template with fixed parts (`` `id-${'a' | 'b'}` ``) is a union of literals for TypeScript, so literals had to be in.
- Not in the text shared with the copies of library types in `mion api-types`: refusing there is another decision.
- Tests: each string format, brand, metadata, object member, record key, method parameter, call, `--to type`; the text
  alone and the format alone convert as before. Two rows in the list of shapes that do not convert, run on the real
  command. The converted suites keep their 44 refusals.
