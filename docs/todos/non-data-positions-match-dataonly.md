---
type: fix
spec: guidelines
status: ready
created: 2026-12-12
---

# Non-data types: skip where DataOnly skips, runtime error everywhere else

## Intent

One rule for every value that cannot be serialized (binary buffers and views, symbols, `RegExp`, functions,
promises): `DataOnly<T>` decides.

- Where `DataOnly<T>` drops it (a property, a union arm, a member that projects to `never`), the generated functions
  skip it and it is left out of the wire type `W_<id>` entirely, never written as `null` or anything else.
- Everywhere else (root, array / Set item, Map key or value, tuple slot, a member whose projection is not `never`
  but contains one), the compiler reports it at the runtime-error level, as today (the build reports it, the dev
  keeps working), and the generated function explicitly throws.

The current levels are right; do not raise them to `LevelError` (owner decision).

## Why (evidence)

Checked with a scriptc compile of `createJsonEncoderFn<...>()` (same diagnostics on the js target):

- Property `{a: number; b?: SharedArrayBuffer}`: `b` dropped (info). Union arm `number | SharedArrayBuffer`: arm dropped
  (info). Matches `DataOnly`.
- Root, `SharedArrayBuffer[]`, `Set<…>`, `Map<string, …>`, `[number, SharedArrayBuffer]`,
  `[number, SharedArrayBuffer?]`, `{b: SharedArrayBuffer[]}`, `{b: {c: Set<SharedArrayBuffer>}}`,
  `{b: Map<string, () => void>}`: `*-non-data-root` / `*-function-root` at runtime-error level. Matches `DataOnly`
  (these project to `never[]`, `Set<never>`, a `never` slot, not to `never`).
- Mismatch: `Record<string, SharedArrayBuffer>` errors in the emitter, while `DataOnly` drops the index signature
  (value projects to `never`) and gives `{}`. `isNonWireMember` (`json_wire_type.go`) only drops a function-valued or
  symbol-keyed index signature. Check the other non-data kinds as index values too.
- The always-throw functions are typed differently per target: under scriptc `CloneWireTypeGen.nonData` prints the
  non-data node as `null` (`nonDataNull: opts.Scriptc`); in the typed TS output of other targets the wire does not
  print and the function falls back to `v: any` (seen as `Set<SharedArrayBuffer>` in the typed-emit soak).

## Direction

- A parity test, non-data kind × position (property, optional property, index signature value, union arm, root,
  array / Set item, Map key / value, tuple slot, optional tuple slot, nested in a property), for every family
  (validate, errors, JSON encode / decode / parse, compact, unknown keys): the emitter's skip-or-throw decision
  must match what `DataOnly<T>` gives (the `dataonly.compile.test.ts` harness already compiles `DataOnly`).
- Fix every mismatch on the emitter side (start with index signatures); if `DataOnly` is the wrong one, ask the
  owner first.
- Skipped members never reach `W_<id>` or `T_<id>`-derived wire code. An always-throw function gets one typed
  signature in every target (for example `(v: never)` / returns `never`), no `any` fallback; drop `nonDataNull`.
- Docs: the DataOnly / non-data section of the run-types guide states the rule and the table above.

Coordinate with the wire-shape model todo (it owns the wire type; this todo owns the skip-or-throw decision).

## Done when

- The parity test passes for all kinds, positions and families; the index-signature mismatch is fixed.
- No target-specific printing of non-data nodes; no `any` signature on an always-throw function.
- Diagnostic levels unchanged.
- simplify-docs and simplify-comments passes, each its own commit.
