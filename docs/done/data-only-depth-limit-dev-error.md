---
type: feature
spec: guidelines
status: done
created: 2026-12-13
---

# DataOnly depth limit: raise it to 12, make it configurable, and report a dev-error past it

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

- Default budget 12 (owner, 2026-12-13; first asked for 10), in one place on each side. On the TS side,
  `_DataOnlyDepth` and the default `Depth` move to 12.
  On the Go side, `dataOnlyDepth` reads the same value, passed in rather than a constant. This is an owner-approved
  change to `DataOnly`. Measure type-check cost before and after with the existing DataOnly budget harness
  (`test/types/dataonlyHarness.ts`) and put the numbers in the PR.
- Configurable per call: the type-function factories accept the comptime option `{dataOnlyDepth: N}`. The compiler
  reads it, and the factory's return type uses the same depth, through a literal number type parameter passed to
  `DataOnly<T, D>`. Range 1..20 (`_DataOnlyDepth` grows to 20 entries); out of range is a dev-error at the call.
  No project-wide tsconfig setting: the per-call option is the only override, and the default is 12.
- New dev-error (add-diagnostic skill), always on, independent of the `onlyDataTypes` flag (the owner rule: behaviour
  and errors must not change with that flag): a type-function site whose type holds non-data the budget does not
  reach. The message names the user's type, the path and the depth, and says how to raise the limit. The generated
  code stays the same (dev-error keeps output) and still skips or throws per the non-data rules.
- `onlyDataTypes` / `NonDataPositions` uses the same configurable budget, so the two never disagree.
- Lower the compiler's structural walk cap `maxWalkDepth` (`ts-go-runtypes/pkg/cachegen/runtype/typeid/typeid.go`)
  from 512 to 64 (owner, 2026-12-13). It only stops self-instantiating generics, whose static graph never closes
  (`marker-self-instantiating-generic` / `marker-type-too-deep`); recursive types close their cycle and never reach it.
  Run the full suites and the type corpora to show no working type hits 64; update the cap's comment and the docs
  that state the number.
- Docs: the DataOnly / non-data section of the run-types guide states the limit, the option and the error.

## Owner decisions (2026-12-13)

- Recursive types: the depth check counts distinct types along a path, so a recursive type is checked once, at its
  first level, where its non-data is already reported or skipped. The dev-error fires only for non-data first reached
  past the budget in a chain without recursion. Document the type gap below the budget on recursive types
  (`DataOnly` keeps members there that the runtime drops). Test it with a recursive class holding a method: no
  depth error.
- Methods: no special handling. They are non-data members like any other, so a methods-only object or class is
  all-skipped (root throws, property skipped), as in non-data-members-skipped-root-throws.

## Done when

- Default 12 on both sides; the per-call option changes both the compiler walk and the factory's return type.
- The dev-error fires past the budget whatever the `onlyDataTypes` setting, and is tested at depth 11/12/13, with the
  option set and unset.
- DataOnly compile tests (`dataonly.compile.test.ts`) pass at the new budget; type-check cost measured.
- Plain JS output byte-identical (diagnostics only).
- `maxWalkDepth` is 64; the existing too-deep and self-instantiating tests pass; no suite type hits it.
- Simplify-docs and simplify-comments passes, each its own commit.

## Plan: depth 12, per-call option, depth error (approved 2026-12-13)

- TS: `_DataOnlyDepth` grows to 20 entries; `DataOnly<T, Depth = DataOnlyDefaultDepth>` with `DataOnlyDefaultDepth = 12`
  and `DataOnlyDepth = 1 | ... | 20` exported. The factories returning `DataOnly<T, D>` (validate, parse, JSON parse,
  restore, JSON decode, `createStandardSchema`) take `<T, D extends DataOnlyDepth = DataOnlyDefaultDepth>` and
  `CompTimeFnArgs<Options & DataOnlyDepthOption<D>>`; the others take no depth. TypeScript has no partial inference, so
  a static call names the depth as the second type argument (`createValidateFn<User, 14>()`, with or without the
  option); a value-first call infers it from the option; an option that disagrees with `D` is a type error.
- Go: `reflection.NonDataPositions(root, refTable, depth)` returns the positions inside the budget and those past it
  from one walk, per path: a type repeating on its own path is recursion and stops, a type shared by two branches is
  checked on each, memoized by (type id, min(level, depth)). A platform class (`Error`, `Blob`) is never past the
  depth: `reflection.DataOnlyKeeps` reads `ClassRef.Binary`, set in memory only from `typeid.IsBinaryBuiltin`.
  `DefaultDataOnlyDepth = 12`, `MaxDataOnlyDepth = 20`.
- Scanner: `protocol.Site.DataOnlyDepth` (resolver-internal) is read from the resolved signature's options type, so
  the compiler and the return type always agree; 0 at a call returning no DataOnly. A written literal outside 1..20
  is `data-only-depth-out-of-range`.
- `data-only-depth-exceeded` (dev-error, ScopeGraph): always on, at calls returning DataOnly only.
  `data-only-types-non-data` keeps the onlyDataTypes gate, reads the same walk, and reports every depth at other calls.
- `maxWalkDepth` 512 → 64 (owner, after review): each named type and union in a cycle holds one frame, so a ring of
  65 `{next: C}` types or 33 `{next: C | null}` types hits it and gets marker-type-too-deep; the cap comment and
  error text say so, and paired tests pin a 60-type ring passing and a 66-type ring failing. No suite, corpus,
  drizzle schema or fuzz type hit it.
- Docs: validation guide "Deep Types" section + example; the configuration `onlyDataTypes` row links it.
