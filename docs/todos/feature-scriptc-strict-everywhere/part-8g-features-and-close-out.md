---
type: chore
spec: full-plan
size: complex
status: blocked
created: 2026-12-25
---

# scriptc part 8g: the remaining feature files strict, part 8 closed

## Size

`complex`: the feature files no earlier piece took (about 45, cross-kind: entry points, markers, JSON schema, standard
schema, compiled function data, the strict fast path suites), the merge of the inline factory calls suite into the
strict fast path suite, the last non-strict build gone, every remaining ad hoc cast moved to the helper, and the
native scriptc guide page. Tests, lane script and one website page; a leftover generator or library finding is fixed
with its own test.

## Problem

After 8f every table is typed, but cross-kind feature files still carry ad hoc casts and pins, two suites exist only
because some factory families were not yet strict-clean, one suite still skips the strict build, and the guide page
still says the strict build does not pass for most programs and that RunTypes' own suites run without `--strict`.

Tiny example, the last plain build and its reason:

```js
// Its whole-value expects box, so a strict pin would grow with each case.
{name: 'features/scriptcTargetWire', noCompile: 0, noRun: 0, plainBuild: true},
```

## Context

### Order, owner rules (short; 8a holds the full context)

- Blocked by the order of the feature: parts 1a to 7d and pieces 8a to 8f merge first. Part 9 (benchmarks) follows part
  8; part 10 (the guide page's gotchas list) comes last.
- Nothing stays on the dynamic tier by choice (owner, 2026-12-15). Only exceptions: a registry-listed scriptc bug with
  a minimal repro and the scriptc version, or a suite whose subject is untyped input, pinned with its reason. Pins only
  go down; no row moved to non-strict or skipped. Typing changes annotations and casts only. General causes first.
  Findings fixed here, or stop and ask.
- One cast helper, once per value at setup; wrong-shaped values judged by 8a's native rule.

### The suites of this piece

- Every lane feature file no earlier piece claimed. To start from (confirm against 8b to 8f's PRs): `runtypes`,
  `getFnHash`, `rtUtils`, `knowsType`, `entryTupleModules`, `entryTupleReregister`, `entryTupleRunType`, `pureFn`,
  `compiledFnDataWire`, `jsonValueFactories`, `createStandardSchema`, `standardSchemaSuite`, `createValidate`,
  `validateOptionsDispatch`, `validationErrorPaths`, `verr-record-array-disagreement`, `issueMapping`, `encoderModes`,
  `encoderWireAgreement`, `jsonDecodeBadContent`, `jsonDecodeWireForm`, `jsonSchemaClosedness`, `jsonSchemaDocSuite`,
  `jsonSchemaOutput.proto`, `jsonMaxBytesOnRow`, `familyMetaCoverage`, `injectTypeFnArgs-arity`,
  `marker-call-position`, `nestedMarkerCalls`, `external-module`, `getRTFunctionRecovery`, `serializationNoop`,
  `bundleRelations`, `scriptcStrictFastPath`, `inlineFactoryCalls`, `scriptcTargetWire`, `wireTypesEveryNode`,
  `writtenAnyUnknown` (cut from the native build whole by 8a, owner 2026-12-25: it still runs on Node, nothing to
  type here), and `typedInput` (or the name part 5 folded it under).
- Mock suites are none of this piece: 8f has them all.
- Strict pins today (2026-12-30): `scriptcStrictFastPath` `{SC6107: 7}` ("the shared `checkUnknowns` key scan (for-in
  over `object`) and the native runner"); `inlineFactoryCalls` `{SC6001: 4, SC6107: 62}`, most of it the mock library
  and the validators' inputs, so parts 7 and 5; `bundleRelations` `{SC6001: 6, SC6107: 6}`; `wireTypesEveryNode`
  `{SC6101: 5, SC6107: 64}` ("6 in the native runner, 2 per decoded row (typed restore of untyped JSON), the `object`
  row's own values. Plus untyped emitter code: index signature by a Date prop; recursive array, index signature, union
  holding undefined"; 66 on main before the Date prop row stopped writing index pairs).
- Lane lists for these suites (8a re-measured under the target): `NO_RUN_TESTS` for `compiledFnDataWire`,
  `createValidate`, `encoderModes`, `entryTupleReregister`, `entryTupleRunType`, `external-module` (value-first over an
  imported schema; a whole imported option bag), `getRTFunctionRecovery`, `jsonMaxBytesOnRow`, `nestedMarkerCalls`,
  `rtUtils`, `runtypes`, `validateOptionsDispatch`; `NO_COMPILE_TESTS` for `encoderWireAgreement` ("middle-rest tuple
  values (SC2001), `Object.defineProperty` (SC2020), union value with a sibling key (SC2003)"),
  `jsonSchemaClosedness` ("tuple rest wire type conversion (SC2009)"), `rtUtils` ("`Function.prototype.toString` body
  derivation (SC1090)": JS-only by nature).

### Facts the merge and the close-out rest on

- **Why `inlineFactoryCalls` exists** (the earlier strict tests spec): factory families outside the strict fast path
  suite added findings from their generated code alone (scriptc 0.5.1, measured in `features/scriptcStrictFastPath`
  with a plain user type, both call shapes, inline calls static): `createGetValidationErrorsFn` +2 SC6107;
  `createPrepareForJsonFn`, `createRestoreFromJsonFn`, `createParseFn`, `createFormatTransformFn` +1 each; all five
  together +2; `createJsonParseFn` on a new type (default options) +1. So `inlineFactoryCalls` held these families'
  inline calls under its own strict pin, "until it can join `features/scriptcStrictFastPath` at a clean count". Parts 4
  and 5 should have removed every one of these findings.
- **Why `scriptcTargetWire` builds plain**: its whole-value expects boxed in the runner. Part 6 typed the runner's
  registration and `expect<T>` (its structural compare possibly left on `unknown` under bug 7, a registered bug).
- **`JS_ONLY_FILES`** (63 entries on main; 8f decides on the 34 under `suites/`, all mock files) are never built
  natively. Some reasons are Node-only APIs (`vi.spyOn`, fake timers, `node:fs`, subprocesses) and stay. Others are
  scriptc refusals parts have since removed or may have: `wireTypesEveryNodeJs` ("the scriptc target refuses `any`,
  `unknown`, a method, a record of `undefined`, a template key index and the mutate strategy; the binary refuses a
  serialized class through `PrepareForJsonFn`": parts 3a, 3d moved rows out of it; the mutate rows stay, since target
  scriptc keeps refusing mutate (owner, 2026-12-25), so the reason keeps "the mutate strategy" as the owner's
  exception), `classRebuild` (the rebuilt instance copied into the decoder's data-only return), `nonDataMembersSkipped`
  (symbols, functions, `Map<string, symbol>` samples), `uniqueItemsMockCallables`, `mockPromiseTimer` (a mock of `never`
  is a never-returning stub natively), `mockPromiseTransform` (async), `mockSharedValues` (which object a mock gives;
  natively a copy), `mockRegisteredClasses` (the same, and `scriptcStrictMockClass` covers it). Under the owner rule a
  file kept off the lane needs a reason that is not a choice.
- **The guide page today** (`06.native-scriptc.md`): "The strict build does not pass yet for most programs";
  "For a flat object type, `createJsonEncoderFn` and `{typedInput: true}` validators pass the strict build" (part 5
  edits the `typedInput` part); "Built without `--strict` (running `scriptc build` yourself), typed output passes
  RunTypes' validation, format, JSON, parse, cloning, override, builder, mocking, id-integrity, feature and
  fixed-tuples suites, with these limits", then the limits table (dynamic code, built-ins, index signatures, classes
  and methods, mocks, JSON and parse) and the section "Native Mock Limits".

### What the prerequisites will likely change (re-check here first)

- Parts 4, 5 (the factory family findings), 6 (runner, line-1 mark), 7 (the mock findings), 7b1 (runtime library), 7b2
  (generic wrappers), 7c (built-in helpers), 7d (pure function modules).
- 8a: the batch groups (their pins should be empty now: generated code is clean, the runner and library typed) and
  the cast budget test (its map should list only this piece's files).

## Blockers

**1. The merge needs both suites clean.** Solution: when `inlineFactoryCalls` builds with an empty pin, move its cases
into the strict fast path suite (one suite holds every family's inline calls, both call shapes, at an empty pin) and
delete the file and its list entry. A family that still adds a finding is a generator or library gap typed here with
its own test, or a registry bug. Rejected: keeping two suites with the same subject.

**2. `plainBuild` goes.** Three suites have it on main. 8b types `format-transform/Containers` and 8f
`scriptcMockGaps`, so one is left. Solution: `scriptcTargetWire` builds strict like every suite; its expects are typed
through the runner. The flag and its handling leave no trace in the lane.

**3. Batch group pins.** Solution: every batch pin empty; a finding left in a shared file is typed or names a
registry bug. If none is left, the batch pin field can go too.

**4. `JS_ONLY_FILES` reasons.** Solution: re-check each entry; one whose reason a part removed rejoins the lane at its
measured pin (8a's rules); one that stays says why in terms the owner allows (a Node-only API, a registered scriptc
bug with its version, untyped input as the subject).

## Design

### End state

- Every scriptc test suite builds with `--target scriptc` + `--strict --tier static-only`, pinned exceptions only:
  each non-empty pin names a registry bug (repro, scriptc version) or an untyped-input subject.
- No ad hoc `as any` / `as unknown as` / `as never` in any lane fixture or harness outside the one helper: the cast
  budget map is empty.
- `inlineFactoryCalls` merged into the strict fast path suite; `plainBuild` gone; batch pins empty.
- The guide page says the tests run strict, and its limits list only what the strict lanes still show.

### Stages, each leaving the lane green

1. Re-check against main; measure the remaining feature suites and the batch groups.
2. Type the remaining feature files; casts to the helper.
3. The merge, `plainBuild`, batch pins, `JS_ONLY_FILES` re-check.
4. The guide page; final `--recheck-flags`.

## Tests

The change is the tests: the full scriptc lane passes with every suite strict at its final pin, binary and Node
agreeing; Node `pnpm test` stays green; the cast budget test at an empty map.

## Docs

- `container/website/content/02.runtypes/02.guide/06.native-scriptc.md`, existing section "Native Fast Path": a
  sentence that RunTypes' own test suites build with `--strict --tier static-only` (part 9 adds the benchmarks to it).
  Existing section "Compiler Limits": the "built without `--strict`" paragraph and the limits table rewritten to what
  the strict lanes show (each limit removed that a part fixed; each kept one naming its scriptc version). Section
  "Native Mock Limits" stays, checked row by row against `scriptcMockGaps`. The gotchas list is part 10's.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

None: no runtime behaviour change.

## Out of scope

- Benchmark shards, staging, pages and numbers: part 9. The gotchas list on the guide page: part 10.

## Limits

- Pins and skips left naming registry bugs (template-keyed records, recursive tuples through arrays, Temporal, `URL` as
  a value or in a list or `Set`, and whatever the pieces registered) stay until scriptc fixes them.
- Cases the target refuses because the user wrote `any` / `unknown` stay out of the native build.

## Done when

- Every scriptc test suite builds with `--target scriptc` + `--strict --tier static-only` (pinned exceptions only),
  with no `as any` / `as unknown as` casts in fixtures or harness outside the one helper (cast budget empty).
- The strict pins are down to the measured value, none raised; `inlineFactoryCalls` merged, `plainBuild` gone, batch
  pins empty, every `JS_ONLY_FILES` reason re-checked.
- The guide page updated; CI green, the scriptc lane included.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
