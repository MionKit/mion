---
type: chore
spec: full-plan
size: complex
status: blocked
created: 2026-12-30
---

# scriptc part 8f2: every mock suite strict, and no mock case on Node only without a reason

## Size

`complex`: all 56 mock suites with their one harness, about 100 Node-only mock cases to bring to the native build or to
give a reason, `scriptcMockGaps` off the plain build, and the skips and pins of all of them. Mostly tests; a mock
leftover may need a library or generator fix with its own test. It was one piece with the rest of the tables until the
owner split it (2026-12-30): part 8f1 has the tables, the class files and the deletion of the old case form. The two
share no harness.

## Problem

The mock suites came with the generated mock functions and build plain or at a pin. About 100 mock cases never reach a
native build, and the reason given names nothing anyone can check:

```js
{file: 'suites/mock-types/ClassNode.test.ts', reason: 'types scriptc refuses in a test file, and async cases'} // which?
```

A native mock can then break for a type nobody tried, and no lane says so.

## Context

### Order, owner rules (short; 8a holds the full context)

- Blocked by the order of the feature: parts 1a to 7d and pieces 8a to 8f1 merge first. 8g follows.
- **Mocks hold only data by then** (owner, 2026-12-30), see the umbrella's Follow-ups: built before part 1b. A mock
  follows `DataOnly<T>` like every other function: functions, symbols, promises, `RegExp` and buffers are never mocked,
  and the option `nonDataTypes` is gone. What that changes here: "What the prerequisites change".
- Nothing stays on the dynamic tier by choice (owner, 2026-12-15). Only exceptions: a registry-listed scriptc bug with
  a minimal repro and the scriptc version, a case whose subject is untyped input, or one the owner listed (`textOf`,
  Blocker 2). Pins only go down; no row moved to non-strict or skipped. Typing changes annotations and casts only.
  General causes first. Findings fixed here, or stop and ask.
- One cast helper, once per value at setup; wrong-shaped values judged by 8a's native rule.
- Owner on mocks (2026-12-29): what a native program cannot mock is a clear error there, and a native gap is a limit in
  the native guide or a scriptc bug.
- Mocking internals (`MockOptions`, `values`, the registry, `MockRandom`) are part 7's; library leftovers parts 7b1 and
  7c; the native runner part 6's. This piece types the suites that call them.

### The suites of this piece (counted 2026-12-30)

57 on main that day. One, `mocking/symbolIndexKeys`, goes when mocks hold only data, so it is not in the list.

They are all here, not split by kind over 8b to 8e: they share one harness (`mockCase.ts` and its native runner) and one
table of recorded results, and they compare text, so they need none of 8b's typed case form. Split by kind, six pieces
would edit the same three files.

- `mocking/` (18): `breakMock`, `containsClassItems`, `isMultipleOf`, `mockCreditCard`, `mockGeneratorNames`,
  `mockValues`, `mockValuesRecord`, `mockNoValue`, `mockNumberBounds`, `mockObjectKeys`, `mockOptionsCheck`,
  `mockRecursion`, `mockRegisteredFn`, `mockSeed`, `mockTuples`, `mockUnionFallback`, `perElementOptions`,
  `respectCollectionKeywords`.
- `mock-types/` (17): `ArrayNative`, `AtomicNative`, `ClassNative`, `ContainsNative`, `FormatNative`,
  `FormatDateNative`, `GeneratorNative`, `KeyRulesNative`, `ObjectNative`, `PromiseNative`, `RecordNative`,
  `RecursiveNative`, `RecursiveRequiredNative`, `StructuralNative`, `TransformNative`, `TupleNative`, `UnionNative`.
- Feature files (21): `mockInvalidNative`, `mockMarkerHelpers`, `mockDraws`, `mockContexts`, `mockCustomGenerators`,
  `mockFormatTransform`, `mockFormatTransformDemand`, `mockFormatTransformTwoFiles`, `mockGenerators`,
  `mockImpossible`, `mockIndexKeys`, `mockKeyRules`, `mockNestedCollections`, `mockNestedTransform`, `mockSoundness`,
  `mockRuleOverrides`, `mockTransformOverride`, `scriptcStrictMockClass`, `scriptcStrictMockRules`,
  `scriptcStrictMockInvalid`, `scriptcMockGaps`, and the strict suite part 7 adds.
- Casts: most are in `mock-types/Contains` (17), `mockKeyRules` (12), `mock-types/KeyRules` (11),
  `mockTransformOverride` (6) and `mock-types/Transform` (5).
- Strict pins today: `scriptcStrictMockClass` `{SC6001: 2, SC6107: 63}`, `scriptcStrictMockRules` the same,
  `scriptcStrictMockInvalid` `{SC6001: 2, SC6107: 56}`; part 7 lowers all three. `scriptcMockGaps` is marked
  `plainBuild`: it gets a pin here and loses the mark.

Lane lists (8a re-measured them under the target):

- `NO_RUN_TESTS`: 31 tests on main, 20 of them left once mocks hold only data: `mockValues` (2), `mockCreditCard`,
  `mockObjectKeys` (4), `mockOptionsCheck` (4), `mockRecursion`, `mockImpossible`, `mockContexts` (3),
  `mockCustomGenerators`, `mockNestedCollections` (3). The 11 that go test a symbol, a promise or `nonDataTypes`:
  `symbolIndexKeys`, `mockNoValue` (2), one of `mockObjectKeys`, `ArrayNative`, `AtomicNative`, `FormatNative` and
  `PromiseNative` (4).
- `NO_COMPILE_TESTS`: `mockGeneratorNames` (reads repo files with `node:fs`: JS-only by nature), `mockSeed`
  (Temporal), `containsClassItems` (`URL[]` and Temporal: part 7's registry entries), `mockNoValue` and
  `mockObjectKeys` (an `Error` class value), `mockOptionsCheck` (`undefined` in an unknown record),
  `mockCustomGenerators` ("non-string argument to typed generator", SC1090: a wrong-shaped argument, now a helper
  value under the native rule).

### Mock cases that run on Node only

`JS_ONLY_FILES` keeps these mock files off the lane. Only a registered scriptc bug, a Node-only API or an owner decision
may stay:

| Files | Reason given | In this piece |
| --- | --- | --- |
| 17 groups with a `...Native` twin, `coverage`, `digests` | async cases; writes the recorded results | stay: the twin runs the same cases |
| `Invalid`, `features/mockInvalid` | a program cannot hold a wrong value | stay (owner, 2026-12-29); `mockInvalidNative` covers the error |
| `FormatNode`, `FormatRegistered`, `GeneratorNode` | a `URL` run type | part 7 fixes it: what is left here gets a native group |
| `FormatTemporal`, `FormatDateLimits` | Temporal | stay, naming part 7's registry entry |
| `ClassNode` (32 cases), `ObjectNode` (15), `RulesNode` (28), `StructuralNode` (26), `StructuralRegistered` | "types scriptc refuses in a test file" | **no entry named**: Blocker 1 |
| `RecursiveNode` (1), `UnionNode` (1) | a cast or a bag a native build refuses | **no entry named**: Blocker 1 |
| `mockDispatch`, `mockFormatSideEffects`, `mockDateBoundKeys`, `mockSeededNow` | wraps the cache, runs Vite, fake timers | stay: Node-only APIs |
| `mockSharedValues`, `mockRegisteredClasses` | identity of a copy | 8g checks each reason |

### scriptc facts in this group

- Native guide, section "Native Mock Limits": the types whose mock throws in a native program. A class mock is a data
  copy, not an instance.
- Registry entries of mocks: 33 (`collection-behind-two-types`), 35 (`undefined` as a collection key),
  36 (`value-of-another-collection-type`), 37 (`added-index-key-order`), 38 (`narrowed-union-keeps-its-type`),
  `mock-holds-no-wrong-value`.

### What the prerequisites change (re-check here first)

**Mocks hold only data.** Main shows less than on 2026-12-30:

| Gone | Why |
| --- | --- |
| Suite `symbolIndexKeys`; JS-only files `uniqueItemsMockCallables`, `mockPromiseTimer`, `mockPromiseTransform` | symbol keys, callables and promises are never mocked |
| The cases of `PromiseNative` but the two with a promise member, whose key is left out | a type that is a promise, or a list of them, is a build error |
| Many cases of `ClassNode`, `ObjectNode`, `RulesNode`, `StructuralNode`, some of `mockNoValue`, `mockObjectKeys` | functions, symbols, `RegExp`, buffers, `nonDataTypes` |
| Some cases of `mockSharedValues` | they share a function or a symbol |
| `scriptcMockGaps`: `RegExp`, function, promise, a member its value type loses, `nonDataTypes` | no native difference is left to test |
| Registry entries 34 (`promise-rejects-an-error-only`), `mock-arm-its-type-lacks`, `mock-count-of-a-dropped-key`, `undefined-cast-to-a-member-type` | only non-data used them |
| `RegExp` in entry 35 (`undefined-or-regexp-collection-key` until then, renamed) | it keeps `undefined` only |
| 5 of the 11 rows of "Native Mock Limits" | `RegExp` and functions, a union or list of non-data, key rules beside a method, buffers |

Count the cases of the tables above again. The cases that changed have new recorded results, and the seed check below
starts from those.

**The other parts.** 7 (the option merge, `values`, `URL` members, its registry entries), 6 (the runner), 7b1, 7c (the
unique keys of mocks) and 8a (the skip field of a mock case, the native rule, the "built for scriptc" flag, the cast
helper).

## Blockers

**1. Node-only mock cases with no reason the owner allows.** About 100 cases in the `...Node` groups say only that
scriptc refuses the type in a test file. Solution: build each one alone, strict, under the target.

- It runs: move it to its native group. Its recorded Node result moves with it, unchanged.
- It throws the "Cannot mock ..." error: `scriptcMockGaps` has that kind or gets it. The guide's table must name it.
- scriptc refuses it: the group's reason names the registry entry, a new one with a repro if missing.

Cases of `any` / `unknown` are cut like in every table (8a).

**2. The mock runner turns any value into text.** `textOf` in `mockCaseNativeAsserts.ts` walks an `unknown`, so the pin
of every `mock-types/` suite holds it. Measured on a copy in a small program (scriptc 0.5.1): 2 `SC6107`, the same for
one type and for three, and the program's own class methods stay static. Solution: `textOf` stays untyped, a listed
exception (owner, 2026-12-30): test code, never shipped. Everything else is typed: a case gives `() => string` closures
made where its type is known, so `unknown` stays inside this one function. The pin of a suite that uses it is
`{SC6107: 2}`, its comment naming `textOf`. Rejected: a text function written by hand for each of about 630 types.

## Design

### End state

- Every mock suite builds strict, `scriptcMockGaps` included: it has no `plainBuild`.
- No mock file is off the lane for a reason that names nothing.
- No ad hoc cast in a mock suite. `textOf` is the only untyped function of the harness.
- Every skip and lane list entry of these suites is gone, or names a registry bug with its version, a Node-only API or
  an owner decision. Pins are `{}`, or `{SC6107: 2}` with `textOf`, unless a registered bug is named.

### Stages, each leaving the lane green

1. Re-check against main: count the suites, the Node-only cases and the pins again after part 7, with
   mocks that hold only data.
2. The harness: typed closures around `textOf`, then the native groups and the feature files.
3. The Node-only groups (Blocker 1), one file at a time.
4. `scriptcMockGaps`, last: it shows every kind stage 3 found.
5. Skips, `--recheck-flags`, pins, the cast budget at zero for every mock file.

## Tests

The change is the tests: each suite builds strict at its lowered pin, binary and Node agreeing; Node `pnpm test` stays
green. The recorded mock digests (632 today) do not change in this piece: that is the seed check.

## Docs

- Agent docs: the run-types test folder's guide says that `textOf` is the one untyped function of the mock harness.
- Website: none here. If Blocker 1 finds a type that "Native Mock Limits" does not name, the PR lists it and 8g adds
  the row, because the guide page changes once, in 8g.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

None: no runtime behaviour change.

## Out of scope


- The rest of the tables, the class feature files, the four validation cases that check a mock against its class, the
  old case form: part 8f1.
- Mocking internals: part 7. Runtime library: part 7b1. Unique items: part 7c. Runner: part 6.
- Remaining feature files, `inlineFactoryCalls`, the `plainBuild` flag itself, the reasons of
  `mockSharedValues` and `mockRegisteredClasses`, the guide page: 8g. Benchmarks: part 9.

## Limits

- The types in "Native Mock Limits" on the guide page keep throwing in a native program.
- Async mock cases run on Node only, with a native twin: the native runner does not wait for a promise.

## Done when

- Every mock suite builds strict, with no `plainBuild` and no ad hoc cast; wrong-shaped values only through the helper.
- Every Node-only mock case has a native twin, a Node-only API, a registry entry or an owner decision behind it.
- Every native mock error has a case in `scriptcMockGaps`.
- Pins lowered to the measured value, none raised; every remaining finding or skip is `textOf`'s or names a registry
  bug with repro and version.
- No recorded mock digest changed.
- CI green, the scriptc lane included.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.

## Owner questions (decided 2026-12-30)

1. **Its own piece.** Recommendation: split the mock suites from the rest of the tables; the two halves share no harness
   and either one alone is a full `complex` PR. Decided as recommended (owner, 2026-12-30): order 8f1, then 8f2.
2. **May the mock runner keep one untyped function, as the native runner's deep compare may?** It is test code, never
   shipped:

   ```ts
   textOf({a: 1, at: new Date(0)}) // "{a: number 1, at: Date 1970-01-01T00:00:00.000Z}", for any type
   ```

   Recommendation: yes. It costs 2 dynamic functions per binary, however many types a suite has, and slows nothing
   else. Decided as recommended (owner, 2026-12-30): `textOf` stays untyped, a listed exception (Blocker 2).
