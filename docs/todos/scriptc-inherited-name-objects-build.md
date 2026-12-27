---
type: fix
spec: guidelines
size: small
status: blocked
created: 2026-12-27
---

# scriptc builds objects with an inherited-name optional and a key rule

## Size

`small`: two exact types to make build under `scriptc`, most likely solved by the scriptc strict feature's object
parts; what is left after them is a few lines in the restore emitters.

## Intent

An object with an optional property named like an `Object.prototype` member (`toString`, `valueOf`, `constructor`)
now gets extra restore code after a JSON decode, so the property holds `undefined` or its declared type, never the
inherited function. Two such types no longer build, or never built, under `scriptc` (the native compiler):

```ts
// 1. key count rule: built before the inherited-name restore, fails now
TF.FormattedObject<{a?: number; toString?: string}, {maxProperties: 1}>   // typed parse
// error SC1090: assignment to non-variables are not supported yet

// 2. patternProperties: failed before too
TF.FormattedObject<{a: number; toString?: string}, {patternProperties: {'^to': string}}>   // clone parse / decoder
// error SC0001: Element implicitly has an 'any' type ...
```

Case 1 is the same refusal main already gives for a count rule on ordinary names (`{b: number; a?: number}` with
`maxProperties`): the inherited-name restore just made this type reach it too.

## Context

- The scriptc strict feature covers both shapes: its part 3b types formatted objects (count rules), its part 3c
  types `patternProperties` objects (`docs/todos/feature-scriptc-strict-everywhere/`).
- Re-check: build each type above with `target: 'scriptc'` and run the parse and the decoder.

## Direction

Blocked on scriptc parts 3b and 3c. When each lands, build the matching type above. Still refused → the smallest fix
in the inherited-name restore code for that shape, emitted only for types with such a name. The implementer plans
the details.

## Done when

- Both types build under `scriptc`, and their parse and decoder give the same result as the Node build.
- A scriptc test row for each type.
- Both simplification passes run.
