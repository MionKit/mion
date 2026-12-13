---
type: fix
spec: guidelines
status: ready
created: 2026-12-13
---

# Non-data: kind × position × family parity test, and a `never` signature for always-throw functions

## Intent

The non-data rule shipped: a property, index signature value or union arm whose value holds no data (a symbol, a
function, a `Promise`, a binary buffer, or a value made only of those, like `symbol[]` or `{s: symbol}`) is dropped;
an object, record, class or union with nothing left is dropped as a member and throws at the root with
`*-all-members-skipped-root`. The deep check is `reflection.ValueNonData`. Three parts are still open:

1. **Parity test.** One test over non-data kind × position × family. Positions: property, optional property, index
   signature value, union arm, root, array / Set item, Map key / value, tuple slot, optional tuple slot, nested in a
   property. Families: validate, validationErrors, JSON encode (mutate, clone), JSON decode, parse, compact,
   removeUnknownKeys. For each cell: does the emitter drop the member or throw, and does the generated function do
   that on empty and non-empty data. `DataOnly<T>` must give the same shape except the documented gaps
   (`private` / `protected` members are data; `b: never[]`, `b: {}`, `Record<string, never>` are kept by
   `DataOnly<T>` where the functions drop `b`). Today `TestNestedDiagCorpus` covers the diagnostics of every cell,
   `nonDataMembersSkipped.test.ts` runs validate and JSON encode / decode only.
2. **Always-throw signature.** An always-throw function is typed with `null` for its non-data node on every target
   (`nonDataWire` in `json_wire_type.go`), and some typed outputs fall back to `v: any`. Wanted: one signature in
   every target, `(v: never)` returning `never`, no `any`. Blocked on scriptc 0.5.1 not lowering `never[]`
   (SC2009); the `null` stays until then.
3. **Depth.** `NonDataPositions` stops at `dataOnlyDepth = 8`, DataOnly's own recursion budget, while
   `ValueNonData` has no limit. Owner question: keep the limit (it mirrors DataOnly) or lift it.

## Done when

- The parity test passes for every kind, position and family above.
- No `any` and no `null` stand-in on an always-throw function's signature on any target.
- The owner answered the depth question and the code follows it.
