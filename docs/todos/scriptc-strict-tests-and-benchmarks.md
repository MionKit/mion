---
type: fix
spec: guidelines
status: ready
created: 2026-12-11
---

# scriptc: every test suite and benchmark shard on the strict build

## Intent

Overall goal: full strict typing and the scriptc native fast path everywhere. Every scriptc test suite and benchmark
shard must build with `mion compile --target scriptc` and `scriptc build --strict --tier static-only`. Then the
strict build is the gate: any boxing (a value falling back to scriptc's slower runtime-typed objects) fails the
build, so regressions cannot slip back in, and the benchmarks measure the fast path instead of the dynamic tier.

Today only the `features/scriptcStrictFastPath` suite (`STRICT_SCRIPTC_SUITES` in `scripts/core/scriptc-suites.mjs`)
and the serialization REALWORLD bench shard build strict. The other suites (224 entries in that script) and shards
use a plain `scriptc build`, and fixtures widen values to `any` / `unknown`.

Unblocked (2026-12-14): typed bodies, typed clone and compact wire types and the typed parse path have landed. Gaps
left in generated code show up in step 1 (measure) and get typed, following the existing emitters.

**Rule (owner, 2026-12-15): nothing stays on the dynamic tier by choice.** This todo removes every `any` /
`unknown` slow path the strict build finds, in generated code, the library and the test harness. No limit is
"parked" or "kept". The only allowed pin is a real scriptc bug with a repro in the upstream bug reports list, or a
suite whose subject is untyped input. The untyped generator emitters already known (object unions, sub-wrapped
props, formatted objects, the fallbacks listed below) are typed by the generated-code typing todo; until a part of
it lands, its suites pin the count with a comment naming that work, and the pin drops when it lands.

### Background the implementer needs

- `--strict` turns scriptc performance warnings (SC6101 hot dynamic function, SC6107 function value adaptation)
  into build errors; `--tier static-only` keeps constructs with no static lowering as build errors.
- `typedInput: true` is an existing compile option: validators (`createValidateFn`, `createGetValidationErrorsFn`
  and friends) take `T` instead of `unknown` and keep native structs. Plain validators take `unknown` and box.
- `createJsonParseFn<T>()` / `createParseFn<T>()` are the typed entry for JSON / wire input.
- Bench pipeline: `scripts/website/bench-data/scriptc-bench.mjs` stages suite fixtures into shard entry files and
  builds each shard; `container/benchmarks/scriptc/harness.ts` runs the cases (`runSerializationCase`, typed
  validation, parse, JSON round trip). `--target scriptc` is passed only when every shard of a suite is strict
  (`targetScriptc = shards.every(shard => shard.strict)`), so never in practice.
- Factory families still outside the strict suite add findings from their generated code alone (scriptc 0.5.1,
  measured in `features/scriptcStrictFastPath` with `PlainUser`, both call shapes, inline calls static):
  `createGetValidationErrorsFn` +2 SC6107; `createPrepareForJsonFn`, `createRestoreFromJsonFn`, `createParseFn`,
  `createFormatTransformFn` +1 each; all five together +2. `createJsonParseFn` on a new type (default options) +1.
  `features/inlineFactoryCalls` holds these families' inline calls under its own strict pin, until it can join
  `features/scriptcStrictFastPath` at a clean count.

## Direction

The implementer plans the details. User direction: fix general causes first, then suites; a skip is the exception.

1. **Measure first** with strict forced on every suite and shard; group the failures by cause (generator, harness,
   fixture pattern, scriptc limit), plan per group, fix the general ones before touching individual suites.
2. **Tests** (`scripts/core/scriptc-suites.mjs`): strict (`--target scriptc` + `--strict --tier static-only`) becomes
   the default for every suite, including `FIXED_TUPLES_SUITES`; `STRICT_SCRIPTC_SUITES` goes away. Only a suite
   that really tests `unknown` / `any` input stays non-strict, with a pinned reason and count like the existing
   `noCompile` / `noRun` pins.
   A strict build that fails within its pin already rebuilds the same `--target scriptc` output without `--strict` and
   runs it; keep that for every suite, so a native failure never hides behind a pin.
3. **Typed inputs everywhere.** Validate / getErrors suites compile their validators with `typedInput: true` in
   every mode (Node and scriptc). For validators `typedInput` only changes the accepted input type (`T` instead of
   `unknown`, plus TS-only `!` / `as` annotations, `emitter.go` `depValExpr` / `formatValExpr`, `validate.go`
   `castUnionAccessor`); the generated JS checks are the same, so Node behaviour and coverage do not change. Under
   scriptc the typed input keeps validation on the fast path.
   - A case that passes a value not matching the input type (bad input, wrong shape) passes it through `any` first,
     via ONE documented helper (e.g. in `packages/run-types/test/util/`), never ad hoc `as any` /
     `as unknown as T`. Verify under scriptc what a wrong-shaped value passed through `any` does at the conversion
     (scriptc checks the claim and may throw `TypeError` instead of the validator returning `false`); if it throws,
     the case expects that on native, decided once in the helper / runner, not per test.
   - The same helper replaces the other suites' ad hoc casts.
   - Under scriptc a cast to `any` (and the checked conversion back to a typed param) is a runtime operation
     (boxing / a checked claim), not free as on Node. Do it ONCE per value, when the suite or bench builds its
     fixtures (setup / module scope), never inside the measured call or a per-call thunk: the helper returns the
     already-converted value and the test or bench loop passes that same value on every call. Applies to every
     non-mutating function under test (validate, getValidationErrors, encoders, formatters...). Benchmarks must
     measure the function, not the cast.
4. **Benchmarks.** Every shard builds with `--target scriptc` + `--strict --tier static-only`. In
   `stageSerializationGroupFile` / `buildScriptcSerialization` (`scriptc-bench.mjs`) drop the
   `replaceAll('as never', 'as any')` rewrite, the `runSerializationCase<unknown, unknown>(…, () => … as any, …)`
   path for non-REALWORLD groups, and the injected `// scriptc-allow SC6107` on REALWORLD thunks; make the
   serialization suite fixtures (`packages/run-types/test/suites/serialization/*`) typed instead. Typed-validation
   (`container/benchmarks/scriptc/typed-validation-cases`) and parse shards typed the same way.
5. **Remaining failures:** fix in the generator when general, in the fixture when local. A scriptc limit goes to the
   scriptc repo (delegate-finding) and the suite keeps a pinned reason naming the scriptc version.

## Tests

The change is the tests: the scriptc suites lane passes with every suite strict (pinned exceptions only), and the
node Vitest run stays green with the same fixtures.

## Docs

- `container/website/content/02.runtypes/02.guide/06.native-scriptc.md`, existing sections "Native Fast Path" and
  "Compiler Limits": say tests and benchmarks run strict; update the limits table to what the strict lanes show.
- Benchmark pages `container/website/content/03.benchmarks/03.runtypes/` (`08.scriptc.md`, `09.typed-validation.md`,
  `06.parse.md`, `05.json-round-trip.md`): refresh the charts with the re-measured numbers.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- Every scriptc test suite and benchmark shard builds with `--target scriptc` + `--strict --tier static-only`
  (pinned exceptions only), with no `as any` / `as unknown as` casts in fixtures or harness outside the one helper.
- Re-run serialization, parse and typed-validation benchmarks: nested types no longer 3x+ slower than flat ones
  relative to Node; numbers reported in the PR.
- CI green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.

## Plan: three PRs (approved 2026-12-14)

Measured first: every suite and bench shard built with `--target scriptc` + `--strict --tier static-only`
(207 builds, none strict-clean). Each PR branches fresh from `origin/main` after the previous one merges.

1. **General generator, runtime and library fixes.** Typing only: the JS code slot, the wire and the errors stay
   the same on Node. A `scriptc_workarounds.json` bug stays pinned with its repro. A library fix that would change a
   public type or a runtime path is still made: plan it, and say so in the PR.
2. **Suites strict**, one kind group at a time, each green in the scriptc suites lane before the next: atomic,
   arrays, objects, recursive types, unions, then the rest. Each group gets strict, typedInput and its pins.
   Sites `--target scriptc` refuses today (`strategy: 'mutate'`, rest-not-last tuples, test-local classes) are not
   exempt (owner, 2026-12-15): a generator gap goes to the generated-code typing todo, a harness cause is fixed
   here. Until then they run as today, pinned with a comment naming that work. Only a root typed `any` / `unknown`
   by the user stays refused, since the user's own type has no static form.
   A general cause found in a group is fixed in that group.
3. **Benches** strict, the stage tsconfig gets `customConditions: ['scriptc']`, numbers re-run, pages updated,
   this spec moves to `docs/done/`. The typed-validation untyped baseline keeps its pinned `SC6107`.

### PR 1 progress

- Typed union encoders: a cast property read casts its `typeof` operand to `object | null` and asserts its tag read
  (`!`), both TS-only.
- New scriptc bug 19 `undefined-arm-not-narrowed`, no workaround: the undefined member of an enveloped union writes
  `null`.
- Remove-unknown-keys of a mixed index signature object keeps an untyped copy (the bug 11 path).
- A `patternProperties` object keeps its JSON, parse and unknown-keys functions untyped: its `T` and `W` print no
  index signature, so a keyed write never type checks.
- `FN_HASHES` declares its entry type, so `getFnHash` reads the table in place instead of copying it.
- Still untyped after PR 1, to type (pinned meanwhile, each pin names the work that removes it):
  - union props whose values carry a member index decode untyped;
  - a formatted object (`TF.FormattedObject`) decodes untyped: a typed result through its brand runs dynamic;
  - format transforms of a string format with a tuple param (`mockSamples`) hit bug 2;
  - `RunType<T>` of a recursive, callable, template or `never` `T` (builders, `getRunType`) does not compile or
    copies: its type marker is public;
  - `MockOptions` and the mocking helpers take open records and run dynamic;
  - the cycle walker (`nav`) walks values of any shape.

### PR 2 group 1 progress

- Case files declare each case with `defineXCase<T>(c)`, which binds the typed run functions at definition; tables
  hold the uniform run objects. Every serialization and format-serialization file moved, not only Atomic.
- A `class`, `enum` or `unique symbol` used as `T` lives at module scope: scriptc types them nominally, so a
  per-thunk declaration is a new type each time. This unpins the two registered class cases of serialization/Objects.
- New scriptc bugs: 23 `generic-walk-narrowed-member` (test helpers that walk any value carry `scriptc-allow SC6107`
  marks naming it), 24 `generic-object-method-dynamic` (no workaround needed), 25
  `structured-clone-typed-collection` (the no-mutation snapshot copies collections member by member) and 26
  `object-create-class-instance` (the cloning class cases skip running).
- Mutate forms writing wire values into typed slots (`Set` / `Map` of objects with a `bigint`, a `bigint` rest tuple)
  skip running, pinned to the generated-code typing todo.
- The test-harness deep equal can move to per-type generated equality once the generated-code typing todo has it.
- Audit every existing `scriptc-allow` mark: each names a scriptc bug with a repro, or the code gets typed and the
  mark is removed. Counts at group 1: `test/util/nativeRunner.ts` 63, `src/runtypes/entryTuple.ts` 40,
  `src/runtypes/rtUtils.ts` 15, `src/createRTFunctions.ts` 13, `test/util/equalsHelpers.ts` 11 (bug 23),
  `src/runtypes/pure-fns-utils.ts` 10, `src/runtypes/classSerializerRegistry.ts` 9, `src/standard/jsonSchemaDoc.ts` 5,
  `src/runtypes/builderCore.ts` 4, `test/util/serializationAsserts.ts` 2 (bug 23), `test/util/cloningAsserts.ts` 2
  (bug 23), `src/runtypes/pureFn.ts` 2, and 1 each in `test/features/scriptcStrictFastPath.test.ts`,
  `src/standard/issueMapping.ts`, `src/standard/createStandardSchema.ts`, `src/runtypes/circular.ts`,
  `src/markers.ts`, `src/formats/string/string-formats-pure-fns.ts` (paths under `packages/run-types/`).

### Generator fallbacks still untyped (found by the wire types suite; typed by the generated-code typing todo)

Counted in the strict `--target scriptc` output of the `features/wireTypes*` suites, untyped functions (`v: any`) per type:

| Type | Emitter | Untyped functions |
| --- | --- | --- |
| index signature next to a Date prop, `{id: Date; [key: string]: Date \| number}` | clone and compact encoders (`pjs`, `cj`), clone and compact restores (`rjs`, `cjr`) | 10 |
| recursive prop holding undefined in a union, `{n: number; next: MaybeNode \| undefined}` | compact encoder and restore of the type and of its inner union | 6 |
| recursive index signature, `{[key: string]: Dict \| string}` | validator (`val`) | 2 |
| recursive array, `(number \| NestedList)[]` | validator (`val`) | 1 |
| untagged object union, `{a: string} \| {b: Date}` | clone and compact encoders and restores | 5 |
| merged prop that sub-wraps, `{v: string} \| {v: Date}` | clone and compact encoders and restores | 6 |
| discriminated object union, `{kind: 'circle'; r: number} \| {kind: 'square'; side: bigint}` | compact encoder and restore | 2 |
| object or null, `{a: bigint} \| null` | compact encoder and restore | 2 |
| Map keyed by a union, `Map<string \| undefined, number>` | clone and compact encoders, the key entry (`e0?: any`) | 2 |

Each new class in a build adds one branch to these untyped functions, which is why class rows live in their own suite.
