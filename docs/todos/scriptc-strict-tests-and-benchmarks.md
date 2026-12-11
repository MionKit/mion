---
type: fix
spec: guidelines
status: blocked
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

**Blocked** until the generator emits statically typed code end to end (typed dep lookups, wire types for every
kind, typed parse, no `scriptc-allow` suppressions in generated code). Before that lands, the strict build fails on
generated code, not on the tests.

### Background the implementer needs

- `--strict` turns scriptc performance warnings (SC6101 hot dynamic function, SC6107 function value adaptation)
  into build errors; `--tier static-only` keeps constructs with no static lowering as build errors.
- `typedInput: true` is an existing compile option: validators (`createValidateFn`, `createGetValidationErrorsFn`
  and friends) take `T` instead of `unknown` and keep native structs. Plain validators take `unknown` and box.
- `createScriptcCastFn<T>()` converts an `unknown` value to `T` for scriptc; `createJsonParseFn<T>()` /
  `createParseFn<T>()` are the typed entry for JSON / wire input.
- Bench pipeline: `scripts/website/bench-data/scriptc-bench.mjs` stages suite fixtures into shard entry files and
  builds each shard; `container/benchmarks/scriptc/harness.ts` runs the cases (`runSerializationCase`, typed
  validation, parse, JSON round trip). `--target scriptc` is passed only when every shard of a suite is strict
  (`targetScriptc = shards.every(shard => shard.strict)`), so never in practice.

## Direction

The implementer plans the details. User direction: fix general causes first, then suites; a skip is the exception.

1. **Measure first** with strict forced on every suite and shard; group the failures by cause (generator, harness,
   fixture pattern, scriptc limit), plan per group, fix the general ones before touching individual suites.
2. **Tests** (`scripts/core/scriptc-suites.mjs`): strict (`--target scriptc` + `--strict --tier static-only`) becomes
   the default for every suite, including `FIXED_TUPLES_SUITES`; `STRICT_SCRIPTC_SUITES` goes away. Only a suite
   that really tests `unknown` / `any` input stays non-strict, with a pinned reason and count like the existing
   `noCompile` / `noRun` pins.
3. **Typed inputs in the scriptc lane.** Under scriptc, validate / getErrors suites compile their validators with
   `typedInput: true`: the input is typed `T`, which keeps validation of matching values on the fast path and
   makes passing a value that does not match the type impossible. `typedInput` is not only a type annotation: it
   checks `TF.*` formats and bounds and skips the structure checks (`createRTFunctions.ts`, `typedInput` doc;
   validation guide options table), so a `typedInput` validator returns `true` for a wrong-shaped value in Node.
   Hence:
   - Node lane: keeps the plain validators, so rejecting wrong shapes from `unknown` input stays tested. Do NOT
     switch every mode to `typedInput`.
   - scriptc lane: cases that check formats / bounds on values of the right shape run with `typedInput`. Cases
     that feed a wrong-shaped value to test structural rejection cannot apply (scriptc rejects the value at the
     type level, a cast is a checked claim that throws, and `typedInput` would not check structure anyway): they
     are skipped for scriptc under ONE shared pinned reason, and structural rejection under scriptc is covered by
     parse tests instead (`createJsonParseFn<T>()` / `createParseFn<T>()` check the shape through the typed wire).
     Decide the split by a property of the case (e.g. the suites' valid / invalid sample lists), not by hand per
     test.
   - Other suites that feed a value not matching the type pass it through ONE documented cast helper (e.g. in
     `packages/run-types/test/util/`) that explicitly casts to the target type, never ad hoc `as any` /
     `as unknown as T`. Today there are about 200 such casts across 67 run-types test files; heaviest:
   `test/suites/value-first-define/index.ts` (38), `test/types/structural.test.ts` (29),
   `test/types/typesafety.test.ts` (10), `test/features/countEnumKeys.test.ts` (8),
   `test/util/deserializeRTFunctions.ts` (6). Example: the fixedTuples null placeholder test calls its encoder
   through `(v: any)`. Type-level tests (`test/types/*`) that assert on TS types may keep their casts if they never
   build under scriptc; decide per file.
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
