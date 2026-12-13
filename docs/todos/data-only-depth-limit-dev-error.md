---
type: feature
spec: guidelines
status: ready
created: 2026-12-13
---

# DataOnly depth limit: raise it to 10, make it configurable, and report a dev-error past it

## Intent

`DataOnly<T, Depth = 8>` (`packages/run-types/src/runtypes/dataOnly.ts`, `_DataOnlyDepth`, since 2026-06) strips
non-data for 8 levels. Below that it keeps the type as written. The budget is what lets recursive types resolve
without TS2589. The generated code has no depth limit: it skips non-data or throws at any depth. So below the budget,
the `DataOnly<T>` that factories return (`ValidateFn`, `JsonParseFn`, `JsonDecoderFn`... in `createRTFunctions.ts`)
can list members the value will not have, and nothing reports it. The `onlyDataTypes` walk
(`ts-go-runtypes/pkg/reflection/nondata_positions.go`, `dataOnlyDepth = 8`) stops at the same level, so it doesn't
report it either.

Owner (2026-12-13): "safer to throw when we pass dataonly type level, lets increase it a bit maybe to 10, and lets make
sure is configurable by passing a flag to generateXfn. but lets throw a dev error instead silently skipping".

## Direction

- Default budget 10, in one place on each side. On the TS side, `_DataOnlyDepth` and the default `Depth` move to 10.
  On the Go side, `dataOnlyDepth` reads the same value, passed in rather than a constant. This is an owner-approved
  change to `DataOnly`. Measure type-check cost before and after with the existing DataOnly budget harness
  (`test/types/dataonlyHarness.ts`) and put the numbers in the PR.
- Configurable per call: the type-function factories accept a comptime option (name decided in the plan, e.g.
  `{dataOnlyDepth: 12}`). The compiler reads it, and the factory's return type uses the same depth, through a literal
  number type parameter passed to `DataOnly<T, D>`. Bound it (e.g. 1..20); out of range is a dev-error at the call.
  A project-wide default in the `mion` tsconfig entry is optional; decide in the plan.
- New dev-error (add-diagnostic skill), always on, independent of the `onlyDataTypes` flag (the owner rule: behaviour
  and errors must not change with that flag): a type-function site whose type holds non-data the budget does not
  reach. The message names the user's type, the path and the depth, and says how to raise the limit. The generated
  code stays the same (dev-error keeps output) and still skips or throws per the non-data rules.
- Recursive types (open, see below).
- `onlyDataTypes` / `NonDataPositions` uses the same configurable budget, so the two never disagree.
- Docs: the DataOnly / non-data section of the run-types guide states the limit, the option and the error.

## Open owner questions (proposed default in brackets)

1. Recursive types. `DataOnly` stops at the budget on every recursive type. Should a recursive type holding non-data
   (e.g. `class Node {children: Node[]; toString(): string}`) get the dev-error?
   [No for members `DataOnly` strips on every level it walks: the walk counts distinct types on a path, a recursive
   type is reported once at its first level, and the type gap below the budget is documented. Yes only for non-data
   first reached past the budget in a non-recursive chain.]
- Methods (owner, 2026-12-13): no special handling. They are non-data members like any other, so a methods-only
  object or class is all-skipped (root throws, property skipped), as in non-data-members-skipped-root-throws.

## Done when

- Default 10 on both sides; the per-call option changes both the compiler walk and the factory's return type.
- The dev-error fires past the budget whatever the `onlyDataTypes` setting, and is tested at depth 9/10/11, with the
  option set and unset.
- DataOnly compile tests (`dataonly.compile.test.ts`) pass at the new budget; type-check cost measured.
- Plain JS output byte-identical (diagnostics only).
- Simplify-docs and simplify-comments passes, each its own commit.
