---
type: chore
spec: full-plan
size: complex
status: blocked
created: 2026-12-25
---

# scriptc part 8f: the rest of the tables strict, the old untyped case form deleted

## Size

`complex`: every table group not taken by 8b to 8e (about 150 cases: iterables, native types, functions, extra
params, others, real world, strict validation), the parse plumbing suites, the overrides, id-integrity, value-first,
mocking suites, the class feature files, then the deletion of every family's old untyped case form and the transition
shim. Mostly tests; class and mock leftovers may need a library or generator fix with its own test.

## Problem

After 8e the remaining tables still use the old untyped case form, the value-first suite alone holds 38 ad hoc
`as unknown as` casts, the class suites carry pins whose causes are untyped code reached by class instances, and the
old form plus 8b's transition shim (an `unknown`-typed adapter) still exist. Until both go, a new case can still be
written untyped.

Tiny example, a pin cause that parts 5 and 6 should have removed and this piece re-checks:

```js
// Its SC6107s: the native runner plus each class's handler, whose instance the decode entry returns through untyped code.
{name: 'features/scriptcStrictClassRebuild', strictDiagnostics: {SC6107: 8}},
```

## Context

### Order, owner rules (short; 8a holds the full context)

- Blocked like the whole feature; parts 1a to 7d and pieces 8a to 8e merge first. 8g follows.
- Nothing stays on the dynamic tier by choice (owner, 2026-12-15). Only exceptions: a registry-listed scriptc bug with
  a minimal repro and the scriptc version, or a case whose subject is untyped input. Pins only go down; no row moved to
  non-strict or skipped. Test-local classes are in scope (owner, 2026-12-15; typed by part 3f). Typing changes
  annotations and casts only. General causes first. Findings fixed here, or stop and ask.
- One cast helper, once per value at setup; wrong-shaped values judged by 8a's native rule.
- Part 9 relies on part 8 for typed serialization fixtures: this piece types `Iterables`, `Functions`, `ExtraParams`,
  `Others` and `Realworld` (the group the strict bench shard times today).
- Mocking internals (`MockOptions`, the walkers, `MockRandom`) are part 7's; library leftovers (including the cycle
  walker) parts 7b1 (runtime library) and 7c (the cycle walker and the other built-in helpers); the native runner part
  6's. This piece types the suites that call them.

### The suites of this piece (counted 2026-12-25)

- Tables: serialization `Iterables` (11 cases), `Functions` (12), `ExtraParams` (7), `Others` (5), `Realworld` (12);
  cloning `Iterables` (16), `Functions` (12), `ExtraParams` (5), `Others` (7), `Realworld` (9); validation `Native`
  (5), `Realworld` (11); `strict-validation/Strict` (7).
- Parse per-test files: `Iterables`, `Plumbing`, `Strategies`, `JsonParse`, `WrongShape` (the shared wrong-shape table
  through the JSON string families).
- `overrides/overrides` (7 cases; 13 `as never` and 2 casts in most group files), the id-integrity suites
  (`distinctness`, `dataonly`, `serializers`, `validators`, piggybacking on other binaries), `value-first-define`
  (20 cases, 38 `as unknown as`), the eleven mocking suites (`isMultipleOf`, `mockCreditCard`, `mockGeneratorNames`,
  `mockValues`, `mockValuesRecord`, `mockInvalid`, `mockInvalidDistribution`, `mockSeed`, `perElementOptions`,
  `respectCollectionKeywords`, `symbolIndexKeys`).
- Feature files to start from (confirm by reading each file's types). Class features: `classAccessors`,
  `classSerializer`, `classSerializerGenerics`, `classSerializerNoGraph`, `classSerializerPrintedClass`,
  `classSerializerSubclass`, `classSerializerUnion`, `privateClassFields`, `errorSubclassWire`,
  `scriptcStrictClassSerializer`, `scriptcStrictClassRebuild`, `wireTypesClasses`. Iterables: `cloneDecodeInsideMapSet`,
  `mockNestedCollections`, `wireTypesOthers`. Value-first: `composeBuilders`, `getRunType`, `valueFirstRuntime`,
  `narrowedValueFirst`, `callableBuilder`, `builderStandIn`, `unusedBuilderElision`. Mocking: `mockGenerators`,
  `mockSoundness`, `mockCustomGenerators`, `mockFormatTransformDemand`. Not data: `platformTypesNotData`,
  `regexpNotData`.
- Strict pins today: `scriptcStrictClassSerializer` `{SC6107: 6}` ("its class instances reach untyped code
  (reflection forms, the runner), so scriptc adds per-class dynamic functions"); `scriptcStrictClassRebuild`
  `{SC6107: 8}` (above); `wireTypesClasses` `{SC6101: 4, SC6107: 41}` ("the native runner's expects and the class
  registry's error path; each class adds a branch to untyped code, so class rows stay out of wireTypesEveryNode. +2 per
  object-wire class row: the generated restore entry's `(v: unknown)` cast into an object wire (dyn.adoptable)";
  raised from 9 with the owner's approval before the 2026-12-15 rule); `wireTypesOthers` `{SC6107: 28}` ("the native
  runner and the round trip over unknown values; the untyped entry the encoders still take for a Map keyed by a
  union"). Parts 3f (class serializer wire, Map / Set), 4 (hoisted entry functions), 5 (restore entry), 6 (runner)
  should have removed most of each.
- Lane lists (8a re-measured under the target): `NO_RUN_TESTS` for `scriptcStrictClassSerializer` ("without
  `--target scriptc` the runtime registry hands `serialize` a data copy, which its typed class param refuses": under
  the target it should pass), `parse/Strategies`, `overrides/overrides`, `mocking/mockCreditCard`,
  `mocking/symbolIndexKeys` ("a native object holds string and number keys only, so a mocked symbol key never lands"),
  `cloneDecodeInsideMapSet`, `composeBuilders`, `getRunType`, `valueFirstRuntime` (the three "SAME node" groups, 8a's
  `RunType<T>` work), `mockCustomGenerators`, `mockNestedCollections`, `platformTypesNotData`, `regexpNotData`.
  `NO_COMPILE_TESTS`: `mocking/mockGeneratorNames` (reads repo files with `node:fs`: JS-only by nature),
  `mocking/mockSeed` (Temporal, SC2020), `features/mockCustomGenerators` ("non-string argument to typed generator",
  SC1090: a wrong-shaped argument, now a helper value under the native rule).

### Skips and scriptc facts in this group

- Per-case skips to re-check in these groups: "the mock is a plain object, and the binary checks it against the class
  type by identity" (and the callable twin), "scriptc enforces nominal class identity across inline thunk class
  declarations", "scriptc rejects `Int8Array` values passed through generic object types", "scriptc typed Set / Map
  constructor requires unaliased nested object/array references during mutate/compact restore", `Set<void>` (SC2009 /
  SC2020), `Object.defineProperty`. Read every `scriptc:` property of these groups on the AST.
- The guide page's limits table: classes registered with `registerClassSerializer` must be exported, non-generic,
  top-level class statements (`marker-scriptc-class-not-importable`); JSON decoders return a data copy, not an
  instance; `Error` subclasses, auto-accessor fields, private fields, class cloning and mocks of classes, callables or
  types with methods are limits; `Int8Array`, `Set<void>`. Part 3f typed the class side; this piece measures what
  remains.
- Registry: `static-class-handlers`, `data-only-values`, 7 (`recursive-union-set-map-arm`), 9
  (`typed-set-recursive-union-from-untyped`), 12 (`stringify-function-tainted-data`), 14 (`typed-set-as-unknown`),
  `typed-entry-copy`.
- Each class in a batched build adds a branch to shared untyped functions (why class rows live in their own wire
  suite): class suites stay in fixed batch groups (8a), or solo.

### What the prerequisites will likely change (re-check here first)

- Parts 3f, 3g, 4, 5, 6, 7, 7b1, 7b2, 7c, 7d and 8a (`RunType<T>`, the native rule). Optimise feature: the class handler
  module is built from nodes (its part 7), counts move. Visitor contract test: nothing in the harness to label.
- 8b: the typed case form and the shim this piece deletes.

## Blockers

**1. Deleting the old form must leave nothing untyped behind.** Solution: after every table here is converted, remove
each family's old case type, the runners' old-form branch and the transition shim; the cast budget test reaches zero
for every table file. A table still on the old form fails typecheck, never silently boxes.

**2. Value-first casts.** The 38 `as unknown as` in `value-first-define` exist because value-first schemas infer types
the test compares against hand-written ones. Solution: compare through the public inference (`InferType`) and the
typed case form; a value that must be built loosely goes through the helper at setup.

**3. Mocks of classes and callables.** A mock is a plain object, so a typed class parameter checks it by identity and
refuses it. Solution: after part 7 decide per case: the mock's subject is the data shape (compare as data, no class
parameter) or the instance (then mocking a class is a registered limit: name its registry entry, add one with a repro
if missing). Never an ad hoc cast.

**4. The overrides suite casts `as never`** to pass user overrides through generic slots. Solution: the override
functions are typed by part 5's fn types (`T` / the wire); the suite's helpers take them typed; a deliberately wrong
override goes through the helper.

## Design

### End state

- Every suite and feature file of this piece uses the typed case form (or typed calls); no ad hoc cast in them.
- No old untyped case form, no transition shim, in any family: every table in `test/suites/` is typed.
- Every skip and lane list entry of these suites gone or naming a registry bug with its version; class and wire pins
  lowered to the measured value, `{}` the goal.

### Stages, each leaving the lane green

1. Re-check against main; measure the class and wire suites and each skipped case.
2. Convert the tables, parse files, overrides, id-integrity, value-first, mocking suites and feature files.
3. Delete the old form and the shim; skips, `--recheck-flags`, pins, cast budget.

## Tests

The change is the tests: each suite builds strict at its lowered pin, binary and Node agreeing; Node `pnpm test` stays
green; `mockSeed` and the invalid mock distribution test keep their seeded output. A type-level test: an old-form case
no longer typechecks.

## Docs

- Agent docs: the run-types test folder's guide and the serialization suite's authoring doc lose any mention of the
  old form.
- Website: none, because the guide page changes once, in 8g.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

None: no runtime behaviour change.

## Out of scope

- Mocking internals: part 7. Runtime library: part 7b1. Cycle walker and the other built-in helpers: part 7c. Pure
  function modules: part 7d. Runner: part 6. Remaining feature files,
  `inlineFactoryCalls`, `plainBuild`, the guide page: 8g. Benchmarks: part 9.

## Limits

- Mocks of classes and callables, if scriptc's class identity keeps refusing them, stay out of the native build
  naming their registry entry.

## Done when

- Every table in `test/suites/` uses the typed case form; the old form and the shim leave no trace.
- Every suite of this piece has no ad hoc cast; wrong-shaped values only through the helper.
- Pins lowered to the measured value, none raised; every remaining finding or skip names a registry bug with repro
  and version.
- CI green, the scriptc lane included.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
