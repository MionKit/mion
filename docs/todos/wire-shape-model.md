---
type: chore
spec: guidelines
status: ready
created: 2026-12-12
---

# One wire-shape model per type

## Intent

Work out each type's JSON wire shape once, in one Go model, and derive everything that depends on it from that
model: the typed wire type `W_<id>`, the encoders (`clone`, `mutate`, `compact`) and the decoders / parse. Today each
of them works out the shape on its own, so they can disagree, and every disagreement is a bug that only a scriptc
build or a long fuzz run finds.

This is an architectural refactor, the same kind as the type printer refactor (one TS type generator per output).
Plain JS output stays byte-identical except where a disagreement was a real bug; each such change is named.

## Why (evidence)

Recent bugs were the wire type and the encoder/decoder disagreeing:

- A root `undefined` / `void` is typed `W = undefined` while its wire is `[null]`; scriptc checks the cast natively
  and the decoder rejects valid JSON (root undefined wire type todo).
  Patched narrowly: `typedDelegateOptions` (`typed_delegate.go`) skips the typed delegate for a root `undefined` /
  `void` restore. The `[null]` wrap still lives in the JSON composite, outside `W_<id>`, so the restore's real input is
  the wrapped wire; the model should own that envelope and drop the special case.
- A batch `null` placeholder in a required root tuple slot: the encoder passes it, the typed `[bigint]` wire refused
  it, fixed by typing only those slots `null | T` / `null | W` (`placeholderRefs`, `json_shared.go`).
- Optional tuple slots: the absent marker (`absent_marker.go`, `firstFreeAbsentMarker`: `0`, then `null`, then
  `false`) is chosen in one place, but each emitter and `CloneWireTypeGen.TupleMember` (`json_wire_type.go`) apply it
  separately.
- A required `unknown` key holding `undefined`: the encoder drops it, the parser refuses `{}` (JSON required unknown
  key round trip todo).
- Non-data nodes (binary buffers and views, symbols, `RegExp`, functions, promises): `CloneWireTypeGen.nonData`
  (`json_wire_type.go`) prints them `null` only under scriptc (`nonDataNull: opts.Scriptc`). In the typed TS output of
  every other target their wire is unprintable, so `addTypeModules` (`resolver/typemodules.go`) strips `W_<id>` and
  the function falls back to `v: any` (seen as `Set<SharedArrayBuffer>` in the typed-emit soak). The wire type must
  not depend on the target.

## Where the shape is worked out today (starting points, not a complete list)

`json_wire_type.go`, `typed_wire.go`, `typed_wire_union.go`, `json_prepare.go`, `json_prepare_clone.go`,
`json_restore.go`, `json_restore_clone.go`, `json_compact.go`, `json_compact_restore.go`, `parse.go`,
`absent_marker.go`, `bigint_wire.go`, `union_flat.go`, `union_flat_layout.go`, `union_flat_compact.go`,
all under `ts-go-runtypes/pkg/cachegen/typefunctions/`. Plus the `fixedTuples` and strategy switches they read.

## Direction

- Inventory first: per type kind (atoms, literals, bigint, Date, objects, optional and required members, `unknown` /
  `any`, arrays, tuples with optional and rest elements, Set, Map, records, unions flat and discriminated, classes
  with serializers, void / undefined, branded formats), what the wire is in each strategy and with `fixedTuples` on
  and off, and which file decides it. Note every place two files decide the same thing.
- Design the model: a Go value per type (or per node) that says its wire form, per slot its absent marker or
  placeholder, what may be dropped, and how compact lays it out. Emitters and the wire type printer read it; none
  decides the shape itself.
- Migrate emitter family by emitter family, wire type printer first. After each step: plain JS byte-identical on the
  full suites (diff the generated modules of main vs branch), typed output differs only where a bug is fixed.
- A consistency test that cannot drift: for fuzzed types, every encoder's output is checked against the `W_` type
  (natively under `--target scriptc`, and with a type-level or runtime shape check on Node).
- Every wire type prints in every typed mode: no `StripWireTypeRef` fallback to `any`, and
  `internal-wire-type-unprintable` reported for all typed targets, not only scriptc. A non-data node prints the same
  in every target (`never` if the model can carry it, else `null` as today under scriptc). The same for value types:
  `TypeModuleText` failing degrades `T_<id>` to `unknown` silently today; report it, and list what still cannot print.
- Coordinate with the capability profile todo (scriptc-only wire choices become capabilities, not `ctx.Scriptc()`
  checks inside the model).

## Architectural decisions

Every design decision (model shape, where it lives, what it replaces, what it leaves) is sent to the orchestrator as
it is taken, for the owner, and recorded in this spec.

## Done when

- One model decides the wire shape; no emitter or wire type printer decides it on its own.
- Plain JS output byte-identical except the named bug fixes; typed output differences listed.
- The consistency test runs in CI.
- No typed function falls back to `any` / `unknown` because a wire or value type did not print, in any typed target.
- Strict pins only go down.
- simplify-docs and simplify-comments passes, each its own commit.
