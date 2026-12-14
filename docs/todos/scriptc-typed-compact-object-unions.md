---
type: feature
spec: guidelines
status: ready
created: 2026-12-14
---

# scriptc: typed compact functions for unions with object members

## Problem

Under `target: 'scriptc'` the `compact` JSON functions are typed against their `C_<id>` wire type, except for a type
that reaches a union with object members: the compact form writes all of the union's object members into one merged
positional array, so the per-member typed bodies the clone side uses do not apply, and those functions keep the loose
body (`any` input, scriptc's dynamic tier). The walker sends them loose on purpose (`compactObjectUnion`,
`ts-go-runtypes/pkg/cachegen/typefunctions/walker.go`; `typedWireUnionLayout` in `typed_wire_union.go`).

Measured 2026-12-14 (`mion compile --emit-mode ts --fixed-tuples --target scriptc` over `@mionjs/run-types`'s `src`,
`test/suites`, `test/features`): 28 `cj`, 22 `cjr`, 5 `prc` and 2 `prck` modules stay loose for this reason alone.

```ts
type Shape = {kind: 'a'; at: Date} | {kind: 'b'; n: number};
createJsonEncoderFn<Shape>(undefined, {strategy: 'compact'}); // cj body still takes `v: any` under scriptc
```

The printed wire type already exists: `CompactWireTypeGen` prints the merged array (or the envelope) from the same
layout the encoder uses (`buildCompactFlatLayout`, `compactPositionalNeedsEnvelope`, `union_flat_compact.go`).

## Fix

Type the bodies against that printed `C_<id>`, without changing the wire:

- `cj`: pick the member with the checks the loose body already runs, in the same order, then build the merged array
  as a typed literal (`const r: C_<id> = [...]`), each slot the member lacks written as its absent marker
  (`mergedSlotAbsentMarker`).
- `cjr` / `prc` / `prck` typed-input: read the merged slots as typed locals, narrow on the discriminant or the checks
  the loose body runs today, and build the member's `T_<id>` literal with the single-literal build
  (`emitTypedCompactObjectBuild`, `typed_wire_compact.go`); throw the same parse errors the loose body throws.
- Drop the `compactObjectUnion` exit once both directions are typed.

Undiscriminated object unions on the keyed wire are a separate, parked decision with its own todo; this one changes
no wire and adds no member tag.

## Tests

- Go: printer-vs-body test per arm (flat merged union, envelope union, union nested in an object, array and Map).
- scriptc: a compact round trip of a discriminated object union in `scriptcStrictFastPath.test.ts`, at the existing
  strict pin or lower.
- The typed-emit fuzz lane (TE7) stays clean.
