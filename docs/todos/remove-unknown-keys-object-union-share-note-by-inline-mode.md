---
type: fix
spec: guidelines
status: ready
created: 2026-12-13
---

# removeUnknownKeys: the object-union refusal's "value shared" note depends on the inline mode

## Intent

`createRemoveUnknownKeysFn` refuses a union with object members (`unknown-keys-object-union`, the function always
throws). When such a union sits in a Set item, a Map key or a Map value and its object arms hold a non-data property
(a symbol, a `Promise`, a function), the build reports a different set of codes depending on the inline mode: with
every internal type inlined, the site also gets `unknown-keys-non-data-shared` per property (or
`unknown-keys-value-shared` under `sharedValues: 'share'`); with the default inlining it does not.

Repro (resolver test helpers, `nested_diag_corpus_test.go`):

```ts
export const fn = createRemoveUnknownKeysFn<{w: Set<{s: symbol} | {t: symbol}>}>();
// allInternal=false: unknown-keys-object-union
// allInternal=true:  unknown-keys-non-data-shared [s], unknown-keys-non-data-shared [t], unknown-keys-object-union
```

Same on `origin/main` before the non-data-members change. Both modes must report the same codes. The function
always throws, so a "shared" note about a copy that never runs is noise: the likely fix is to drop it in the inline
mode, not to add it in the other.

## Done when

- Both inline modes report the same codes for the repro, under all three `sharedValues` modes.
- A `corpusTriggers` row for an all-skipped object union (`({s: symbol} | {f: Promise<string>})`) passes
  `TestNestedDiagCorpus`. Today's `allSkippedUnion` row is a union of arrays, which does not hit this.
