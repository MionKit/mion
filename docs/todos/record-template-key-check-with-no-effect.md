---
type: fix
spec: guidelines
size: small
status: ready
created: 2026-12-31
---

# JSON functions of a record with template keys run a check that changes nothing

## Size

`small`: the same condition the format keys already have. No result changes, only speed.

## Order

After `record-key-formats-are-never-checked`, which adds that condition for formats.

## Intent

No dead work in generated code.

## Context

Seen in the generated code of ``Record<`id-${number}`, T>`` on 2026-12-31, when `T` needs no conversion:

```js
if (rx.test(k)) {r[k] = v[k]; continue} r[k] = v[k];
```

Both sides do the same, so the pattern runs for each key and decides nothing.

## Direction

Ask the pattern only when two signatures do different work, as the format keys do. `validate`, errors, parse and the
removal of unknown keys need the check and keep it.

## Docs

None.

## Done when

- The generated JSON code of such a record has no pattern test, and its results are the same.
- The disk cache version went up.
- The simplify-comments pass ran on every touched source file, as its own commit.
