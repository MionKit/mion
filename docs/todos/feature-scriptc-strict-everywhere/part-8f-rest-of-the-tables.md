---
type: chore
spec: full-plan
size: complex
status: blocked
created: 2026-12-25
---

# scriptc part 8f: the rest of the tables and every mock suite strict, the old untyped case form deleted

## Size

`complex`: every table group not taken by 8b to 8e (about 150 cases: iterables, native types, functions, extra
params, others, real world, strict validation), the parse plumbing suites, the overrides, id-integrity, value-first,
the class feature files, all 57 mock suites, then the deletion of every family's old untyped case form and the
transition shim. Mostly tests; class and mock leftovers may need a library or generator fix with its own test. The mock
suites came with the generated mock functions, after this piece was sized, and likely push it past `complex`: Owner
question 1 asks for a split.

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

- Blocked by the order of the feature: parts 1a to 7d and pieces 8a to 8e merge first. 8g follows.
- Nothing stays on the dynamic tier by choice (owner, 2026-12-15). Only exceptions: a registry-listed scriptc bug with
  a minimal repro and the scriptc version, or a case whose subject is untyped input. Pins only go down; no row moved to
  non-strict or skipped. Test-local classes are in scope (owner, 2026-12-15; typed by part 3f). Typing changes
  annotations and casts only. General causes first. Findings fixed here, or stop and ask.
- One cast helper, once per value at setup; wrong-shaped values judged by 8a's native rule.
- Part 9 relies on part 8 for typed serialization fixtures: this piece types `Iterables`, `Functions`, `ExtraParams`,
  `Others` and `Realworld` (the group the strict bench shard times today).
- Owner on mocks (2026-12-29): what a native program cannot mock is a clear error there, and a native gap is a limit in
  the native guide or a scriptc bug.
- Mocking internals (`MockOptions`, `values`, the registry, `MockRandom`) are part 7's; library leftovers (including the
  cycle walker) parts 7b1 (runtime library) and 7c (the cycle walker and the other built-in helpers); the native runner
  part 6's. This piece types the suites that call them.

### The suites of this piece (counted 2026-12-30)

- Tables: serialization `Iterables` (11 cases), `Functions` (12), `ExtraParams` (7), `Others` (5), `Realworld` (12);
  cloning `Iterables` (16), `Functions` (12), `ExtraParams` (5), `Others` (7), `Realworld` (9); validation `Native`
  (5), `Realworld` (11); `strict-validation/Strict` (7).
- Parse per-test files: `Iterables`, `Plumbing`, `Strategies`, `JsonParse`, `WrongShape` (the shared wrong-shape table
  through the JSON string families).
- `overrides/overrides` (7 cases; 13 `as never` and 2 casts in most group files), the id-integrity suites
  (`distinctness`, `dataonly`, `serializers`, `validators`, piggybacking on other binaries), `value-first-define`
  (20 cases, 38 `as unknown as`).
- Feature files to start from (confirm by reading each file's types). Class features: `classAccessors`,
  `classSerializer`, `classSerializerGenerics`, `classSerializerNoGraph`, `classSerializerPrintedClass`,
  `classSerializerSubclass`, `classSerializerUnion`, `privateClassFields`, `errorSubclassWire`,
  `scriptcStrictClassSerializer`, `scriptcStrictClassRebuild`, `wireTypesClasses`. Iterables: `cloneDecodeInsideMapSet`,
  `wireTypesOthers`. Value-first: `composeBuilders`, `getRunType`, `valueFirstRuntime`,
  `narrowedValueFirst`, `callableBuilder`, `builderStandIn`, `unusedBuilderElision`. Not data: `platformTypesNotData`,
  `regexpNotData`.
- **Every mock suite.** They are all here, not split by kind over 8b to 8e: they share one harness (`mockCase.ts` and
  its native runner) and one table of recorded results, and they compare text, so they need none of 8b's typed case
  form. Split by kind, six pieces would edit the same three files.
  - `mocking/` (19): `breakMock`, `containsClassItems`, `isMultipleOf`, `mockCreditCard`, `mockGeneratorNames`,
    `mockValues`, `mockValuesRecord`, `mockNoValue`, `mockNumberBounds`, `mockObjectKeys`, `mockOptionsCheck`,
    `mockRecursion`, `mockRegisteredFn`, `mockSeed`, `mockTuples`, `mockUnionFallback`, `perElementOptions`,
    `respectCollectionKeywords`, `symbolIndexKeys`.
  - `mock-types/` (17): `ArrayNative`, `AtomicNative`, `ClassNative`, `ContainsNative`, `FormatNative`,
    `FormatDateNative`, `GeneratorNative`, `KeyRulesNative`, `ObjectNative`, `PromiseNative`, `RecordNative`,
    `RecursiveNative`, `RecursiveRequiredNative`, `StructuralNative`, `TransformNative`, `TupleNative`, `UnionNative`.
  - Feature files (21): `mockInvalidNative`, `mockMarkerHelpers`, `mockDraws`, `mockContexts`, `mockCustomGenerators`,
    `mockFormatTransform`, `mockFormatTransformDemand`, `mockFormatTransformTwoFiles`, `mockGenerators`,
    `mockImpossible`, `mockIndexKeys`, `mockKeyRules`, `mockNestedCollections`, `mockNestedTransform`, `mockSoundness`,
    `mockRuleOverrides`, `mockTransformOverride`, `scriptcStrictMockClass`, `scriptcStrictMockRules`,
    `scriptcStrictMockInvalid`, `scriptcMockGaps`, and the strict suite part 7 adds.
- Strict pins of the mock suites today: `scriptcStrictMockClass` `{SC6001: 2, SC6107: 63}`, `scriptcStrictMockRules`
  the same, `scriptcStrictMockInvalid` `{SC6001: 2, SC6107: 56}`; part 7 lowers all three. `scriptcMockGaps` is marked
  `plainBuild`: it gets a pin here and loses the mark.
- Other strict pins today: `scriptcStrictClassSerializer` `{SC6107: 6}` ("its class instances reach untyped code
  (reflection forms, the runner), so scriptc adds per-class dynamic functions"); `scriptcStrictClassRebuild`
  `{SC6107: 8}` (above); `wireTypesClasses` `{SC6101: 4, SC6107: 41}` ("the native runner's expects and the class
  registry's error path; each class adds a branch to untyped code, so class rows stay out of wireTypesEveryNode. +2 per
  object-wire class row: the generated restore entry's `(v: unknown)` cast into an object wire (dyn.adoptable)";
  raised from 9 with the owner's approval before the 2026-12-15 rule); `wireTypesOthers` `{SC6107: 28}` ("the native
  runner and the round trip over unknown values; the untyped entry the encoders still take for a Map keyed by a
  union"). Parts 3f (class serializer wire, Map / Set), 4 (hoisted entry functions), 5 (restore entry), 6 (runner)
  should have removed most of each.
- Lane lists (8a re-measured under the target): `NO_RUN_TESTS` for `scriptcStrictClassSerializer` ("without
  `--target scriptc` the runtime registry hands `serialize` a data copy, which its typed class param refuses": under the
  target it should pass), `parse/Strategies`, `overrides/overrides`, `cloneDecodeInsideMapSet`, `composeBuilders`,
  `getRunType`, `valueFirstRuntime` (the three "SAME node" groups, 8a's `RunType<T>` work), `platformTypesNotData`,
  `regexpNotData`.
- The same lists for mock suites:
  - `NO_RUN_TESTS`: 31 tests in `mockValues` (2), `mockNoValue` (2), `mockCreditCard`, `mockObjectKeys` (5),
    `mockOptionsCheck` (4), `mockRecursion`, `symbolIndexKeys` ("a native object holds string and number keys only, so a
    mocked symbol key never lands"), `mockImpossible`, `mockContexts` (3), `mockCustomGenerators`,
    `mockNestedCollections` (3), `ArrayNative`, `AtomicNative`, `FormatNative` and `PromiseNative` (4: a promise, or a
    `symbol`, whose data form is `never`).
  - `NO_COMPILE_TESTS`: `mockGeneratorNames` (reads repo files with `node:fs`: JS-only by nature), `mockSeed`
    (Temporal), `containsClassItems` (`URL[]` and Temporal: part 7's registry entries), `mockNoValue` and
    `mockObjectKeys` (an `Error` class value), `mockOptionsCheck` (`undefined` in an unknown record),
    `mockCustomGenerators` ("non-string argument to typed generator", SC1090: a wrong-shaped argument, now a helper
    value under the native rule).

### Mock cases that run on Node only

`JS_ONLY_FILES` keeps these mock files off the lane. Only a registered scriptc bug or an owner decision may stay:

| Files | Reason given | In this piece |
| --- | --- | --- |
| 17 groups with a `...Native` twin, `coverage`, `digests` | async cases; writes the recorded results | stay: the twin runs the same cases |
| `Invalid`, `features/mockInvalid` | a program cannot hold a wrong value | stay (owner, 2026-12-29); `mockInvalidNative` covers the error |
| `FormatNode`, `FormatRegistered`, `GeneratorNode` | a `URL` run type | part 7 fixes it: what is left here gets a native group |
| `FormatTemporal`, `FormatDateLimits` | Temporal | stay, naming part 7's registry entry |
| `ClassNode` (32 cases), `ObjectNode` (15), `RulesNode` (28), `StructuralNode` (26), `StructuralRegistered` | "types scriptc refuses in a test file" | **no entry named**: Blocker 5 |
| `RecursiveNode` (1), `UnionNode` (1) | a cast or a bag a native build refuses | **no entry named**: Blocker 5 |
| `mockDispatch`, `mockFormatSideEffects`, `mockDateBoundKeys`, `mockSeededNow` | wraps the cache, runs Vite, fake timers | stay: Node-only APIs |
| `mockPromiseTimer`, `mockPromiseTransform`, `mockSharedValues`, `mockRegisteredClasses`, `uniqueItemsMockCallables` | async, callables, identity of a copy | 8g checks each reason |

### Skips and scriptc facts in this group

- Per-case skips to re-check in these groups: "the mock is a plain object, and the binary checks it against the class
  type by identity" (and the callable twin), "scriptc enforces nominal class identity across inline thunk class
  declarations", "scriptc rejects `Int8Array` values passed through generic object types", "scriptc typed Set / Map
  constructor requires unaliased nested object/array references during mutate/compact restore", `Set<void>` (SC2009 /
  SC2020), `Object.defineProperty`. The five skips of validation `Native` ("cannot read `globalThis.URL`") go with part
  7. Read every `scriptc:` property of these groups on the AST.
- The guide page's limits table: classes registered with `registerClassSerializer` must be exported, non-generic,
  top-level class statements (`marker-scriptc-class-not-importable`); JSON decoders and mocks return a data copy, not an
  instance; `Error` subclasses, auto-accessor fields, private fields and class cloning are limits; `Int8Array`,
  `Set<void>`. The types whose mock throws are in the section "Native Mock Limits". Part 3f typed the class side; this
  piece measures what remains.
- Registry: `static-class-handlers`, `data-only-values`, 7 (`recursive-union-set-map-arm`), 9
  (`typed-set-recursive-union-from-untyped`), 12 (`stringify-function-tainted-data`), 14 (`typed-set-as-unknown`),
  `typed-entry-copy`; for mocks 33 (`collection-behind-two-types`), 34 (`promise-rejects-an-error-only`), 35
  (`undefined-or-regexp-collection-key`), 36 (`value-of-another-collection-type`), 37 (`added-index-key-order`), 38
  (`narrowed-union-keeps-its-type`), `mock-holds-no-wrong-value`, `mock-arm-its-type-lacks`,
  `mock-count-of-a-dropped-key`.
- Each class in a batched build adds a branch to shared untyped functions (why class rows live in their own wire
  suite): class suites stay in fixed batch groups (8a), or solo.

### What the prerequisites will likely change (re-check here first)

- Parts 3f, 3g, 4, 5, 6, 7, 7b1, 7b2, 7c, 7d and 8a (`RunType<T>`, the native rule, the skip field of a mock case, the
  "built for scriptc" flag).
- 8b: the typed case form and the shim this piece deletes.

## Blockers

**1. Deleting the old form must leave nothing untyped behind.** Solution: after every table here is converted, remove
each family's old case type, the runners' old-form branch and the transition shim; the cast budget test reaches zero
for every table file. A table still on the old form fails typecheck, never silently boxes.

**2. Value-first casts.** The 38 `as unknown as` in `value-first-define` exist because value-first schemas infer types
the test compares against hand-written ones. Solution: compare through the public inference (`InferType`) and the
typed case form; a value that must be built loosely goes through the helper at setup.

**3. Mocks of classes and callables.** Under the target, a mock of a class is its data copy, and a bare function or
RegExp throws a clear error; both are on the guide page. Four validation cases still skip because the mock is checked
against the class by identity. Solution: decide per case: the subject is the data shape (compare as data, no class
parameter) or the instance (then the skip names its registry entry, a new one with a repro if missing). Never an ad hoc
cast.

**4. The overrides suite casts `as never`** to pass user overrides through generic slots. Solution: the override
functions are typed by part 5's fn types (`T` / the wire); the suite's helpers take them typed; a deliberately wrong
override goes through the helper.

**5. Node-only mock cases with no reason the owner allows.** About 100 cases in the `...Node` groups say only that
scriptc refuses the type in a test file. Solution: build each one alone, strict, under the target.
- It runs: move it to its native group and record its Node result there.
- It throws the "Cannot mock ..." error: `scriptcMockGaps` has that kind or gets it. The guide's table must name it.
- scriptc refuses it: the group's reason names the registry entry, a new one with a repro if missing.

Cases of `any` / `unknown` are cut like in every table (8a).

**6. The mock runner turns any value into text.** `textOf` in `mockCaseNativeAsserts.ts` walks an `unknown`, so the pin
of every `mock-types/` suite holds it. Measured on a copy in a small program (scriptc 0.5.1): 2 `SC6107`, the same for
one type and for three, and the program's own class methods stay static. Everything else can be typed: a case gives
`() => string` closures made where its type is known, so `unknown` stays inside this one function. Owner question 2
decides on the function.

## Design

### End state

- Every suite and feature file of this piece uses the typed case form (or typed calls); no ad hoc cast in them.
- No old untyped case form, no transition shim, in any family: every table in `test/suites/` is typed.
- Every mock suite builds strict: `scriptcMockGaps` has no `plainBuild`, no mock file is off the lane for a reason that
  names nothing, and the recorded results are unchanged.
- Every skip and lane list entry of these suites gone or naming a registry bug with its version; class, wire and mock
  pins lowered to the measured value, `{}` the goal.

### Stages, each leaving the lane green

1. Re-check against main; measure the class and wire suites and each skipped case.
2. Convert the tables, parse files, overrides, id-integrity, value-first suites and feature files.
3. Delete the old form and the shim.
4. The mock suites: the harness, then the Node-only groups, `scriptcMockGaps` last.
5. Skips, `--recheck-flags`, pins, cast budget.

## Tests

The change is the tests: each suite builds strict at its lowered pin, binary and Node agreeing; Node `pnpm test` stays
green. The 632 recorded mock digests do not change: that is the seed check. A type-level test: an old-form case no
longer typechecks.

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

- The types in "Native Mock Limits" on the guide page keep throwing in a native program.
- Async mock cases run on Node only, with a native twin: the native runner does not wait for a promise.

## Done when

- Every table in `test/suites/` uses the typed case form; the old form and the shim leave no trace.
- Every suite of this piece has no ad hoc cast; wrong-shaped values only through the helper.
- Every Node-only mock case has a native twin, a Node-only API, a registry entry or an owner decision behind it.
- Pins lowered to the measured value, none raised; every remaining finding or skip names a registry bug with repro
  and version.
- CI green, the scriptc lane included.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.

## Owner questions (open)

1. **Split this piece in two, as 8b and 8d may be?** It was sized before the generated mocks landed. Now it also holds
   57 mock suites, and about 100 mock cases to bring to the native build.
   - 8f1: the rest of the tables, the class files, and deleting the old case form.
   - 8f2: every mock suite, the Node-only mock groups and `scriptcMockGaps`.

   Recommendation: yes. The two halves share no harness, and either one alone is a full `complex` PR.
2. **May the mock runner keep one untyped function, as the native runner's deep compare may?** It is test code, never
   shipped:

   ```ts
   textOf({a: 1, at: new Date(0)}) // "{a: number 1, at: Date 1970-01-01T00:00:00.000Z}", for any type
   ```

   Recommendation: yes. It costs 2 dynamic functions per binary, however many types a suite has, and slows nothing
   else. The alternative is a text function written by hand for each of about 630 types.
