---
type: chore
spec: full-plan
size: complex
status: blocked
created: 2026-12-25
---

# scriptc part 8a: the strict lane for every suite, the one cast helper

## Size

`complex`: one PR across the scriptc suites lane script, a new Node config for the lane, the shared test helpers (the
one cast helper, the native rule for wrong-shaped values), a public run-types type (`RunType<T>` and its open members),
the agent testing doc, and a measured pin for every suite. It crosses areas (dev scripts, test harness, library) and may
change a public type. It types no table: pieces 8b to 8f2 do, 8g closes.

## Problem

The scriptc suites lane is meant to prove that mion's typed output runs natively with no slow path. Today most of it
does not check that:

- The lane runs three passes. The main pass (290 suites) and the fixed-tuples pass (7 suites) build with a plain
  `scriptc build`, which accepts dynamic code silently. Only the strict pass (20 suites) compiles with
  `mion compile --target scriptc`, and 17 of its suites build with `scriptc build --strict --tier static-only`; the
  other 3 are marked `plainBuild`.
- So a change that puts generated code, the library or the test harness back on scriptc's dynamic tier (its slower
  path for values it cannot type: boxing) fails nothing in 279 of the 290 suites.
- Test fixtures widen values to `any` / `unknown` on purpose, and the table harnesses erase the case's type, so even a
  strict build of them would mostly measure the harness.

Tiny example, how `validation/Atomic` is built today versus after this piece:

```text
today:  mion compile --emit-mode ts                      → scriptc build            (dynamic code accepted)
after:  mion compile --target scriptc  (ts, fixed tuples) → scriptc build --strict --tier static-only
        findings compared with the suite's exact pin; within the pin, a plain build of the same output runs
```

After this piece every suite builds strict, each with its measured pin. Pieces 8b to 8g type the suites and bring the
pins to zero.

## Context

### Order and status

- Blocked by the order of the feature. Its prerequisites (generated code optimisation, visitor contract test, generated
  mock functions) are merged. Parts 1a to 7d merge before this piece: part 4 leaves no loose path, part 5 makes typed
  inputs the only form (5b the compact value-level input), part 6 types the entry walker and the native test runner,
  part 7 makes mocking static, part 7b1 makes the runtime library static, part 7c makes generated code stop calling the
  untyped built-ins (the cycle walker `nav`, unique items, the key scan), part 7d makes pure function modules write no
  `any` (owner split, 2026-12-25).
- Part 8 is eight pieces, each its own PR, in this order (owner, 2026-12-25, "fewer, bigger pieces"): 8a (this one),
  8b atomic and formats, 8c arrays and tuples, 8d objects and recursive, 8e unions, 8f1 the rest of the tables, 8f2
  every mock suite, 8g feature files and close-out. Each piece is `complex` at most. The owner split 8f1 and 8f2
  (2026-12-30); 8b and 8d may each split in two (8b1 / 8b2, 8d1 / 8d2) if the plan review asks (owner, 2026-12-25).
- Part 9 (every benchmark shard strict) comes after part 8 and relies on part 8 for two things, owned here explicitly:
  the one cast helper (this piece) and typed serialization suite fixtures (pieces 8b to 8f1, each for its groups).
  The benchmark staging, harness, pages and numbers are part 9's.
- The build session re-checks this plan against main first: the prerequisites move code under it (last section of
  Context).

### Owner rules that bind part 8

- **Nothing stays on the dynamic tier by choice** (2026-12-15). Every `any` / `unknown` slow path the strict build
  finds is removed: generated code, library, test harness. No limit is "parked", "kept dynamic" or "by design".
- **The only allowed exceptions**: a real scriptc bug, i.e. an entry in the scriptc workaround registry
  (`scriptc_workarounds.json`) with a minimal repro and the scriptc version; or a suite (or case) whose subject is
  untyped input, pinned with its reason. A scriptc limit found here goes to the scriptc repo (delegate-finding) and
  the suite keeps a pinned reason naming the scriptc version.
- **Pins only go down** (2026-12-15): no part raises a strict pin, moves a suite or row to non-strict, or skips a
  strict row. New findings are typed in the same PR, or the session stops and asks.
- **Sites `--target scriptc` refuses are in scope** (2026-12-15): rest-not-last tuples and test-local classes get
  typed forms (parts 3a, 3f). Only a type the user wrote as `any` / `unknown` has no static form and stays refused,
  and `strategy: 'mutate'`, which the owner keeps refused under scriptc as an explicit exception (2026-12-25; part 3g
  types it on the plain typed build only).
- **Overall note** (owner, 2026-12-25): the goal stays no untyped / slow path; fix almost all types; exceptions are
  exceptions (a registered scriptc bug with a repro, an external spec forcing `unknown`, or one the owner listed).
- **Typing changes annotations and casts only**: JS behaviour, wire and errors stay the same on Node.
- The earlier spec let a suite pin an untyped emitter's findings, with a comment naming the generated-code typing work,
  until that work landed. In this feature that work (parts 1a to 7d) merges before part 8, so a pin comment names only a
  registry bug or an untyped-input subject.
- **Fix general causes first, then suites; a skip is the exception** (owner direction in the earlier strict tests
  work).
- **A library fix that would change a public type or a runtime path is still made**: plan it, say so in the PR
  (approved plan of 2026-12-14, its PR 1).
- **Any issue found is fixed in the same PR** (repo rule): a generator gap a suite exposes is typed here with its own
  Go test, under the visitor contract check if it adds a switch over kinds; too big or needs a design choice → stop and
  ask the owner.

### The one cast helper and the cast-once rule (owner direction, 2026-12-14)

- A case that passes a value not matching the input type (bad input, wrong shape) passes it through `any` first,
  via ONE documented helper in `packages/run-types/test/util/`, never an ad hoc `as any` / `as unknown as T`.
- The same helper replaces every other ad hoc cast in the suites.
- What a wrong-shaped value passed through `any` does at scriptc's conversion is decided once, in the helper and the
  shared asserts, never per test. (scriptc checks the claim and may throw a `TypeError` where the Node validator
  returns `false`; if it throws, the case expects that on native.)
- Under scriptc a cast to `any`, and the checked conversion back to a typed parameter, is runtime work (boxing, a
  checked claim), not free as on Node. Do it ONCE per value, when the suite or benchmark builds its fixtures (setup,
  module scope), never inside the measured call or a per-call thunk: the helper returns the value and the loop passes
  that same value on every call. Applies to every non-mutating function under test (validate, validation errors,
  encoders, formatters...). "Benchmarks must measure the function, not the cast."
- A caller holding an untyped value passes it as `any`, not `as unknown as T` (owner rule recorded in part 5): under
  scriptc a cast to `T` can convert, or break, before the value reaches the function; `any` stays dynamic up to the
  call.

### How the lane works today (`pnpm miondevx core scriptc-suites`)

- **The lists.** `SUITES` (main, 290 entries), `FIXED_TUPLES_SUITES` (7) and `STRICT_SCRIPTC_SUITES` (20), each
  entry with pinned `noCompile` / `noRun` counts; strict entries add `strictDiagnostics` (exact per-code finding
  counts), or `plainBuild: true`: `features/scriptcTargetWire` ("its whole-value expects box, so a strict pin would
  grow with each case"), `format-transform/Containers` and `features/scriptcMockGaps`. Six fixed-tuples suites and 13
  strict suites are also in the main list, so they build twice. Only in their own list: `features/tupleFixedLengthWire`,
  the five wire types suites, `scriptcMockGaps` and `scriptcStrictMockInvalid`. Distinct suites: 298. Every file under
  `test/suites/` and `test/features/` must be in a list or in `JS_ONLY_FILES` (63 files, each with a reason): a full
  run fails on an uncovered file.
- **Copy.** Each suite's test file and every test file it reaches are copied, `vitest` imports point at the native
  runner (`test/util/nativeRunner.ts`), and cases are cut or flagged from their metadata, read on the AST: a case
  object's `scriptc: {skip: 'no-compile' | 'no-run', forms?, reason, version}` (`ScriptcSkip`). `no-compile` cases are
  removed from the copy; `no-run` cases are built and skipped by the runner. Per-suite lists add more:
  `NO_COMPILE_TESTS` (16 suites, 32 tests) with `NO_COMPILE_REASONS`, `NO_RUN_TESTS` (62 suites, 157 tests:
  "Record<string, T> segfaults, recursive/Set/Map<Self> boundary stack overflow, closure wrapper identity on
  non-primitives, class/Date/mutate return layout conversion"), applied only in plain passes, and `NO_RUN_FORMS` (the
  four `deserialize` validation forms, no-run on every case: they rebuild a function with `new Function`, which builds
  but throws `EvalError` natively).
- **Compile.** One `mion compile` over all copies, with `MION_STRIP_METADATA=1` (brands and type metadata stripped
  from the written sources, #837). Plain passes use `--emit-mode ts` (plus `--fixed-tuples` in that pass); the strict
  pass adds `--target scriptc`.
- **Build and run.** Feature suites batch five per binary (`--no-batch`, `solo: true` and `shardBounds` opt out);
  `id-integrity` suites piggyback on existing binaries. The strict pass never batches ("Strict pins are per suite, so a
  strict build never shares a binary"). Strict builds use `--strict --tier static-only --print diagnostics`; the
  findings are counted per code (a finding saying "N functions" counts N) against the exact pin: above fails and lists
  every finding with file and line, below fails with "lower the pin". A strict build that fails within its pin is
  rebuilt with a plain `scriptc build` of the same output and run, so a native failure never hides behind a pin.
  The strict pass writes `// scriptc-allow SC6107` onto line 1 of each entry, where scriptc attaches synthetic runtime
  bridges for the runner's dynamic expect helpers (part 6 removes it if no bridge is left).
- **Compare.** Each binary prints one line per test; the lane compares per-test status with a Node vitest run of the
  same files: `vitest.ts-emit.config.ts` (`runtypes-ts`: emit mode `ts`, target js, no fixed tuples) for the main and
  the strict passes, `vitest.fixedTuples.config.ts` for the fixed-tuples pass. `--recheck-flags` lists flags a newer
  scriptc no longer needs.
- **CI.** Lane `scriptc`, four shards (`--shard i/4`); shard 1 also runs the fixed-tuples and the strict passes.
- **Flags** (devx registry help): `--suite`, `--fixed-tuples`, `--strict`, `--no-batch`, `--recheck-flags`, `--keep`.

### Background

- `--strict` turns scriptc performance warnings (SC6101 hot dynamic function, SC6107 function value adaptation) into
  build errors; `--tier static-only` keeps constructs with no static lowering as build errors. Both count in a pin.
- `createJsonParseFn<T>()` / `createParseFn<T>()` are the typed entry for JSON text / wire values; after part 5
  validators take `T` and restore / parse take the wire type.

### What `--target scriptc` changes (re-checked 2026-12-25 in the Go CLI and the target profile)

- It implies emit mode `ts` and `fixedTuples: true` (CLI defaults), and the target profile refuses `--target scriptc`
  without fixed tuples (scriptc's typed parse reads full-length tuples). So every suite in a strict lane builds the
  fixed tuple wire.
- It turns on the scriptc workarounds (the registry's capabilities: static class handlers, data-only values, typed
  union arms, typed unique items, ...), so the generated code differs from the `runtypes-ts` Node run.
- It refuses a marker type the user wrote as `any` or `unknown`, at the root or in a member (the `dynamic-roots`
  capability; the scan walks members). It also refuses every `strategy: 'mutate'` pick (`mutate-typed-structs`), and
  keeps doing so after part 3g (owner, 2026-12-25).

### Counts (2026-12-30, main `ce9995ede`; the build session re-counts)

- Suites: 290 in the main list, 7 fixed-tuples, 20 strict. 140 of the 317 rows have a non-zero skip count.
- `test/suites/`: about 825 table cases, plus 769 mock cases under `mock-types/`; about 58,000 lines.
  `test/features/`: 200 test files, 163 in the main list, 1 fixed-only, 7 strict-only, 29 JS-only.
- Per-case scriptc skips: 114. 75 `no-compile` (57 Temporal, 3 `URL`, the rest optional / rest / template-keyed
  tuple or record elements, `Set<void>`, `Object.defineProperty`, a Date inside a recursive union), 39 `no-run`
  (index-signature segfaults, `Object.create(proto)` refused as a class instance, class identity of mocks, `Int8Array`
  through generic object types, typed Set / Map constructors needing unaliased references, one "scriptc throws on a
  wrong shape at decode", five in `validation/Native` because the shared type bundle reads `globalThis.URL`, four
  `undefined` read as a RegExp or function). Re-check: read every `scriptc:` property on the AST.
- Ad hoc casts across `packages/run-types/test/`: 26 `as any`, 273 `as unknown as`, 125 `as never`. In the files the
  lane builds: 3 `as any` in 2 files, 190 `as unknown as` in 55 files, 64 `as never` in 23 files. The rest are in
  `types/` (tsc-only type tests), `fuzz/`, the playground and JS-only files, none built by the lane. Biggest lane
  files: `suites/value-first-define/index.ts` (38), `suites/mock-types/Contains.ts` (17), `features/mockKeyRules`
  (12), `features/objectRuleValues` (12), `suites/mock-types/KeyRules.ts` (11), `features/temporal` (9). Re-check with
  the AST (as-expressions whose type is `any`, `unknown` or `never`), not a text search.
- `typedInput`: about 70 uses, two in `fuzz/`, the rest in `features/`, none in a table suite. Part 5 removes the
  option.

### What the target refuses today in the lane's own test files (measured 2026-12-30)

`mion compile --target scriptc` over the 275 suites that are not cut whole, at `ce9995ede`. It takes 40 seconds, so
run it again at the start:

| Error | Sites | Files | What happens to them |
| --- | --- | --- | --- |
| `marker-scriptc-any-or-unknown` | 811 | 53 | cut (Blocker 3). Most in `unionRestoreDroppedKey` (123), `format-validation/StructuralFormat` (105), `objectRuleValues` (102) |
| `marker-scriptc-mutate-strategy` | 661 | 59 | cut (Blocker 3). Every serialization table, `unionNeedsDiscriminator`, `parse/Strategies`, `restoreInheritedNames` |
| `marker-tuple-rest-not-last` | 118 | 8 | gone after part 3a |
| `marker-scriptc-class-not-importable` | 24 | 7 | gone after part 3f. `serialization/Objects` has 12 |

### Every table family erases `T` on purpose

Strict needs a harness redesign, not casts. Facts (re-check each in the suite's `types.ts`):

- Validation: validators are stored as `(value: unknown) => boolean` ("`ValidateFn<T>` is a type guard whose asserted
  type TS checks invariantly", so `ValidateFn<never>` of the symbol cases fits no `ValidateFn<any>` field); Standard
  Schema thunks as `StandardSchemaV1<unknown>`, mocks as `=> unknown`, samples `unknown[]`. After part 5 the validator
  thunk becomes `(value: any) => boolean` (part 5's blocker 9), still erased.
- Cloning: "Erases `T` once: strictFunctionTypes rejects `RemoveUnknownKeysFn<T>` where the `<unknown>` form is
  expected"; samples `unknown[]`.
- Serialization: encoders stored as `JsonEncoderFn<any>`, decoders as `JsonDecoderFn`, `getTestData` returns
  `unknown[]`.
- `validation/Atomic.test.ts`: "One case type for the loop: scriptc cannot compile a value of the union of every
  case's literal type."
- So each case must be registered generically over its `T`, and the table holds closures of one type (`() => void`).
  Piece 8b designs that typed case form; 8b to 8f1 convert their tables; 8f1 deletes the old form.

### History

- **The earlier strict tests and benchmarks work.** Its plan, approved 2026-12-14, measured first: every suite and
  bench shard built `--target scriptc` + strict, 207 builds, none strict-clean. Three PRs, each branched fresh after
  the previous merged: (1) general generator, runtime and library fixes, typing only, a registry bug stays pinned with
  its repro; (2) suites strict one kind group at a time, each green before the next: atomic, arrays, objects,
  recursive types, unions, then the rest, each group with strict, typed inputs and its pins, a general cause found in a
  group fixed in that group; (3) benchmarks (now part 9). Part 8 is its PR 2, split into 8a to 8g.
- Unblocked 2026-12-14: typed bodies, typed clone and compact wire types and the typed parse path had landed.
- **PR 1 = mionkit/mion#798**, merged 2026-12-14 (`c0078fd`): nullable discriminated union arms read through a cast
  accessor (TS-only `!` on the tag read); typed encoders write `void v` for an undefined union arm (new scriptc bug 19,
  `undefined-arm-not-narrowed`: the undefined member of an enveloped union wrote `null`; the earlier spec said "no
  workaround", the registry now lists the `void v` workaround); `typeof` over a cast property read with several arms
  casts its operand to `object | null` (new bug 20, `typeof-cast-read-several-arms`); a mixed index signature or
  `patternProperties` object kept an untyped copy / body; `FN_HASHES` declares its entry type so `getFnHash` reads it in
  place (no SC6001). Kept limits: sub-wrapped discriminated union decoders, `TF.FormattedObject` decoders, format
  transforms (bug 2), the public `RunType<T>` marker, the open `MockOptions` record.
- **Typed inputs.** #729 (2026-12-11) chose `typedInput: true` in the scriptc lane only, Node keeping plain
  validators "because `typedInput` checks only formats and bounds and skips structure checks", wrong-shape cases
  skipped for scriptc under one pinned reason and covered by parse tests. Replaced 2026-12-14 by "typed inputs
  everywhere": validate / errors suites compile with `typedInput: true` in every mode, Node and scriptc, plus the one
  helper. Part 5 (planned 2026-12-25) removes `typedInput` entirely and makes typed input the only form, so part 8
  sets no option. #729's premise is not true: part 5 probed that the JS of a validator and its typed-input twin are
  byte for byte the same apart from names; `typedInput` only changes the accepted input type (`T` instead of `unknown`)
  plus TS-only `!` / `as` annotations (dependency and format reads, the union accessor cast), so Node behaviour and
  coverage do not change, and under scriptc the typed input keeps validation on the fast path.
- **Pins were raised before the rule**: `features/wireTypesClasses` from 9 and `features/wireTypesUnions` from 77,
  "with the owner's approval: its new union rows already fail the same way on main". Since 2026-12-15 no pin rises.
- **#837** (2026-12-18) strips format brands and type metadata from the sources scriptc builds. Bug 2
  (`tuple-branded-string-members`) now reads: "mion compile strips brands from the sources it writes, so only
  hand-written scriptc code or a type inferred from a value-first builder meets it."

### The earlier spec's "still untyped" list: where each item went

- Union props whose values carry a member index decode untyped: part 3d. A formatted object (`TF.FormattedObject`)
  decodes untyped: part 3b. Remove-unknown-keys of a mixed index signature object (bug 11 path) and
  `patternProperties` JSON / parse / unknown-keys functions: part 3c.
- Its generator fallback table (wire types suites, untyped functions per type): index signature next to a Date prop
  part 3c; recursive prop holding undefined, untagged object union, merged prop that sub-wraps, discriminated object
  union and object-or-null compact forms part 3d; recursive index signature and recursive array validators parts 4 and
  5; Map keyed by a union parts 4 (hoisted entry) and 3e (parse fallback).
- `MockOptions` and the mocking helpers: part 7. The cycle walker (`nav`): part 7c.
- Format transforms of a string format with a tuple param (`mockSamples`, bug 2) and `RunType<T>` of a recursive,
  callable, template or `never` `T`: this piece (Blockers 7, 8).

### Wrong shapes under scriptc: what is known

- The guide page: a typed encoder refuses a wrong-typed value passed through `any`, such as `null` in a `[bigint]`
  slot, where Node accepts it; decoding a wrong JSON shape with `createRestoreFromJsonFn` throws the parse error
  natively instead of returning unvalidated data.
- `serialization/Atomic` `number_not_supported` (Infinity → `null` on the wire) is `no-run`: "scriptc throws on a
  wrong shape at decode".
- Part 5's stage 1 probe records, per mismatch (missing field, wrong field type, extra field, wrong top-level kind,
  wrong Date) and per way in (`as any`, `as unknown as T`), whether a typed validator, errors validator, parse or
  restore returns, throws a catchable `TypeError` (scriptc's text `expected <type> at <$.path>, got <kind>`), aborts,
  or fills silently, and keeps it as a strict suite row. This piece reads that outcome; it does not re-probe it.

### What the prerequisites will likely change under this plan (re-check here first)

- **Already on main**: the generated code optimisation, the visitor contract test (the lane script and the shared
  asserts have no switch over kinds; only a generator fix made here needs a label and a row test) and the generated
  mock functions. The numbers above include them. Parts 1a to 7d move them again: re-measure, never copy.
- **Parts 1a to 7d**: generated code with no `any` / `unknown` (parts 1a to 4), typed inputs only (part 5: the validator
  thunks become `(value: any) => boolean`, call sites with wrong values cast `as any`), a typed runner (part 6: typed
  registration and `expect<T>`, the structural compare possibly left on `unknown` under bug 7, the line-1 mark gone if
  no bridge needs it), static mocking (part 7: `URL` members run natively; registry entries for Temporal and for `URL`
  as a value or in a list or `Set`), static library (part 7b1), no untyped built-ins called from generated code (part
  7c), pure function modules with no `any` (part 7d). Expect the findings left for part 8 to come from the harness
  (erased `T`), fixtures and ad hoc casts.
- Re-check: the lane script still has the three lists and passes; part 5's probe outcome and the wording of its
  strict row; whether part 6 dropped the line-1 mark; part 7's registry ids for Temporal and `URL`; the per-pass lane
  rule (variants resolve to the plain source in a pass without the target), which the first of parts 6, 7 and 7b1 to
  need it adds and this piece deletes.

## Blockers

**1. `--target scriptc` builds the fixed tuple wire, so the Node half must match.** The strict pass compares with
`runtypes-ts` (target js, no fixed tuples). It works today only because the 20 strict suites assert no tuple text. A
serialization suite that pins tuple JSON would differ.
Solution: the lane gets its own Node config, the same as the native compile: run-types plugin with `target: 'scriptc'`,
every lane suite included, `provide: {fixedTuples: true}`, brands stripped like the native compile. Tests whose
expectation depends on the tuple mode read the existing `fixedTuples` flag (seven lane files do today). Two more things
must match the binary:
- **The library.** The config resolves the run-types `scriptc` import condition, as the binary does. Else Node runs the
  plain variant of a module beside generated code written for the native one.
- **The target flag.** Mocks that a native program cannot hold throw from generated code, so a Node run built for the
  target throws the same text. `features/scriptcMockGaps` and `mocking/mockRecursion` ask `runsNatively()` today and
  would fail there. They read a provided flag instead, "built for scriptc", like `fixedTuples`. `mockRecursion` then
  expects mion's `Cannot mock ...` text on both sides, not scriptc's `expected map<...>, got Map`. The same goes for the
  mock of four validation cases that give `undefined` on Node (a bare RegExp or function in `Atomic`, `Array`, `Object`
  and `Tuple`, skipped natively today). `runsNatively` goes if nothing reads it any more.

`pnpm test` keeps its three run-types projects unchanged (default, `runtypes-ts`, fixed-tuples), so Node still covers
the js target and both tuple modes.
Rejected: comparing with `runtypes-ts` (different generated code: workarounds and tuple wire); switching `runtypes-ts`
itself to target scriptc (Node loses ts emit on the js target, a supported user mode); allowing the target without fixed
tuples (the profile refuses it). Consequence, a Limit: the six suites built both ways lose their native non-fixed build,
a mode no user can build natively.
Probe: run the new config once on Node over every suite; every failure is a target-only behaviour difference: a test
reading the target or tuple mode, or a bug fixed here (Node behaviour must be the same on both targets).

**2. Batching under strict.** Unbatched, the 171 feature suites become 171 binaries instead of about 45.
Solution (owner, 2026-12-25): keep batching; split findings back to suites by file. Each finding carries file and
line. A finding in a file only one suite reaches (its test files, a generated module only its markers use) counts on
that suite's pin; a finding in a shared file (the runner, `util/`, the library, a generated module several suites
reach) counts on a batch-level pin. Batches become fixed named groups (like the id-integrity groups), so a batch pin
does not move when an unrelated suite joins; each class in a build adds a branch to shared untyped functions (why
class rows live in their own wire types suite), another reason for fixed groups. Expect every batch pin empty by 8g.
Probe: a finding that counts several functions ("N functions ...") may name one file; if so, split with
`scriptc coverage --explain-dynamic` per function. Whether the lane can attribute a generated module to the suites
whose markers reach it (read the kept output's imports on the AST); if not, generated-module findings are batch-level.
Rejected: no batching (CI time); free batches of five by list order (batch pins drift with the list).

**3. First pins versus "pins only go down".** A suite built plain today has no strict pin. Solution: its first strict
pin is its measured count (a new pin, not a raise), with a comment naming the causes by group, like today's strict
comments. The 17 existing pins stay or drop. `noCompile` / `noRun` counts are re-measured under the target with
`--recheck-flags`: a count may rise only for cases the target refuses because the user wrote `any` / `unknown` (the
owner's exception), each cut with a reason naming the `dynamic-roots` registry entry; any other rise is fixed here or
the session stops and asks. `NO_RUN_TESTS` (applied today only to plain passes) is re-measured under the target: an
entry still needed stays with a reason naming a registry entry, the rest go.
The earlier spec said "only a suite that really tests `unknown` / `any` input stays non-strict, with a pinned reason and
count like the existing `noCompile` / `noRun` pins". Under the target such a case cannot compile at all (it is refused),
so "non-strict" would mean a second, non-target pass. Decided (owner, 2026-12-25, as recommended): cut those cases from
the native build (and `features/writtenAnyUnknown` whole, `noCompileReason`) with the `dynamic-roots` reason; they still
run on Node. A user's own scriptc build refuses them the same way, so the lane shows what users get. Cases that pick
`strategy: 'mutate'` (or a mutate router `parser`) are cut the same way, their reason naming `mutate-typed-structs` (the
refusal the owner kept, 2026-12-25). Rejected: a second pass without the target (a mode no user builds natively, and
more CI time).

Cut only what is refused, never the whole case for one form:
- Nearly every serialization case has a `mutateEncoder` and a `mutateDecoder`. The copy drops those two thunks and the
  three forms that use them (`mutate - mutate`, `mutate - clone`, `clone - mutate`). The clone, compact and schema
  forms stay native. Cutting the cases would empty every serialization table.
- So the lane learns `no-compile` with `forms`. Today it throws on it ("no-compile removes the whole case").
- Mock cases of `any` / `unknown` (ATOMIC `any` and `unknown`, ARRAY `any_array` and `unknown_array`, two objects with
  an open member) are cut one by one. `MockCase` has no `scriptc` field and the lane knows no mock titles: add both. A
  cut case drops out of the digest compare, the other digests stay. No case of the 17 native mock groups turns into a
  refused mock under the target (measured).

**4. The `deserialize` forms cannot run natively.** A binary has no `eval`; today the four forms are built and skipped
on every case, and their `new Function` sites are built too. Decided (owner, 2026-12-25, as recommended): the copy
cuts them like `no-compile`, with the reason "a native binary has no eval", the way `JS_ONLY_FILES` keep tests of
`new Function`; they still run on Node. Rejected: keeping them built and skipped (findings for code that never runs),
a registry entry (not a scriptc bug).

**5. Wrong shapes, decided once.** Solution, following part 5's recorded outcome:
- The helper (Design) is the only way a value leaves the type system. Wrong-shaped samples go through it at setup.
- The shared asserts hold the native rule, once: on Node a wrong-shaped sample must give what it gives today
  (`false`, the error list, the parse error). In a binary it must give the same, or throw scriptc's shape
  `TypeError` (recognised by the existing shape-error reader the parse error mapping uses, never by matching user
  data), if part 5 recorded a catchable throw for that mismatch. Any other throw or an abort fails. The asserts learn
  they run natively from a constant the native runner sets.
- The table form keeps wrong-shaped samples apart from right-shaped invalid ones (bad format, bound, literal), so the
  rule applies only where a conversion can refuse.
- If part 5 recorded an abort for a mismatch: that category is cut in binaries, naming the registry bug part 5 filed.
  If it recorded a silent fill: part 5 stopped and asked the owner; follow that answer.
Rejected: deciding per test; expecting the throw on Node too (Node behaviour must not change).

**6. CI time during the transition.** While a pin is not empty, its binary is built twice (strict, then plain).
Solution: measure the lane; spread suites evenly over shards (shard 1 no longer runs extra passes), a batch never split
across shards; raise the shard count (the lane's items and the workflow's `/4`) if a shard passes the lane's time
budget. Builds drop back to one per binary as pieces empty the pins.

**7. The public `RunType<T>` marker.** `RunType<T>` of a recursive, callable, template literal or `never` `T` (builders,
`getRunType`) does not compile or copies (the earlier spec; #798 kept it). The node carries a phantom
`__rtType?: {t: T}` slot so `InferType` recovers `T`; never set at runtime. Likely causes, to confirm: scriptc lays out
`T` inside every `RunType<T>` struct (a recursive layout, a function field, a template type, a `never` field), and
returning the cache node as `RunType<T>` copies it (SC6001), so tests that expect "the SAME node" (getRunType, compose
builders, live builder results, today in `NO_RUN_TESTS`) fail natively. It is a general cause: every table case has a
value-first `schema` form.
Solution: stage 1 probe, a strict build of `getRunType<T>()` and an `RT.*` builder result for each of the four `T` kinds
plus a plain object, recording compile error or copy. Then give the phantom slot one layout for every `T` that still
lets TypeScript recover `T` (for example a function type returning `T`, to probe), if needed only in the package's
`scriptc` export-condition arm (the way `#collection-brand` drops brands for scriptc); the public functions return the
node with no typed copy. A public type change is still made, and said in the PR.
Rejected: dropping `T` from `RunType` (breaks `InferType` for every user); stripping it in `mion compile` (the library
declaration is not user source; call sites still instantiate it); a `scriptc-allow` mark (banned).
It stays in this piece (owner, 2026-12-25): library work, but it blocks every table.

**The open members are here too, and in no other part**: `literal`, `defaultVal`, `values` and `typeMeta` are typed
`unknown` although the build writes only a few shapes into them. Measure their cost first, then type what it writes:

```ts
literal?: string | number | bigint | boolean | symbol | null;
defaultVal?: string | number | boolean | null;
values?: (string | number)[]; // the values of an enum
typeMeta?: RunType[];
```

Check each against the Go writer first: a kind missing here would be a wrong public type. Readers that narrow today
(`typeof node.literal === 'string'`, the drizzle and core packages, the reflection guide example) must still typecheck.
Type-only change on Node. A member that stays dynamic although it is typed is a scriptc bug with an entry and a repro.

**8. Bug 2, format transforms with a tuple param.** Probably fixed by #837. Solution: a strict build of a format
transform over a string format with a tuple param (`mockSamples`), both from a type and from a value-first builder.
Clean: the item is closed, say so in the PR. A value-first builder still meets it: the pin names bug 2 (entry exists).

**9. The line-1 allow mark.** If part 6 left the lane writing `// scriptc-allow SC6107` onto each entry, it must name
its cause (a registry entry) or go: no allow mark by choice.

**10. Removed things leave no trace.** The strict and fixed-tuples lists, `--strict`, `--fixed-tuples` and their help
lines, the testing doc's three-pass text: gone, no alias, no hint. An old flag fails like any unknown flag.

## Design

### End state

- **One pass.** Every suite (one list, 298 entries plus JS-only files) is copied, compiled once with
  `mion compile --target scriptc` (emit mode `ts` and fixed tuples follow, metadata stripped), and built with
  `scriptc build --strict --tier static-only --print diagnostics`. Findings are split to suite and batch pins
  (Blocker 2) and compared exactly. Within its pin a binary is rebuilt plain and run (kept for every suite). The Node
  half is the lane's scriptc-target config (Blocker 1).
- **One list entry shape**: name, `noCompile`, `noRun`, `strictDiagnostics` (measured, `{}` the goal), a comment
  naming each cause; named batch groups with their own `strictDiagnostics` for shared files. `plainBuild` stays only on
  the three suites that have it: 8b types `format-transform/Containers`, 8f2 `features/scriptcMockGaps`, 8g
  `features/scriptcTargetWire` and removes the flag.
- **Skips**: every `scriptc:` skip and list entry names its reason; a dynamic-roots cut names that entry; a scriptc
  limit names its registry entry and version.
- **The one cast helper**, in `test/util/`, documented in its file: why it exists, the cast-once rule, the native
  wrong-shape rule. Suggested shape: `untyped(value)` returning `any`. A wrong-shaped sample is `untyped(raw)` at
  setup and reaches the typed function as `any`, where scriptc's conversion is what the case tests. A loosely typed
  fixture that must become `T` is `const v: T = untyped(raw)` at setup: one conversion, and the loop passes `v`.
- **The shared asserts' native rule** (Blocker 5), in `test/util/`.
- **A cast budget test** (devtools contract tests): reads every lane-built test file on the TypeScript AST, counts
  as-expressions to `any`, `unknown` or `never` outside the helper, per file, against a pinned map. Only goes down;
  8b to 8f2 lower their files, 8g ends with an empty map.
- **`RunType<T>`** compiles for every `T` kind with no copy, and its four open members are typed (Blocker 7); bug 2
  closed or pinned (Blocker 8).
- **Docs**: the agent testing doc describes the one pass.

### Stages, each leaving the lane green

1. **Re-check and measure.** Part-check against main. Force strict and the target on every suite with batching off
   (local switch, not committed) and `--keep`; list every finding per suite with `scriptc coverage --explain-dynamic`,
   grouped by cause: generator, library, runner, harness, fixture, scriptc. Write the table in the PR. Run the
   Blocker 1 Node probe and the Blocker 2, 7 and 8 probes.
2. **General causes first**: `RunType<T>` and its open members; any generator or library gap the table shows across many
   suites (fixed here with its own test, or stop and ask if too big); bug 2.
3. **The lane**: one pass, one list, the Node config, batch groups and the finding split, `deserialize` and mutate forms
   cut, flags and lists removed, shards rebalanced. Delete the per-pass lane rule of parts 6, 7 and 7b1 (one pass that
   always uses `--target scriptc`, every runtime variant resolves to its `scriptc` arm); no trace of it stays.
4. **Helper and asserts**: the helper, the native rule, the cast budget test at today's counts.
5. **Pins**: every suite and batch measured and pinned with its cause comment; `--recheck-flags` clean.
6. **Docs**: the testing doc.

## Tests

- Lane unit tests (devtools, next to the existing compare and rewrite tests): the finding split puts a suite-only
  file on the suite pin and a shared file on the batch pin; a batch pin above or below fails; a suite with no pin and
  findings fails; the copy cuts the `deserialize` forms, the mutate thunks with their three forms, and a flagged mock
  case; one compile with `--target scriptc`.
- The asserts' native rule: a unit test feeding a thrown shape `TypeError` (scriptc's text) for a wrong-shaped sample
  passes natively and fails on Node; any other error fails both.
- The cast budget test, with a planted extra cast failing it.
- `RunType<T>`: a strict suite row per `T` kind (recursive, callable, template literal, `never`) asserting the node is
  the same object. One row that reads each open member, and a type test of what each may hold.
- The lane itself: every suite strict, within its pin, binary and Node agreeing; the Node `pnpm test` run green.

## Docs

- `.agents/docs/testing.md`, section "scriptc suites": one strict pass for every suite, the lane's Node config, batch
  groups and pins, the cast helper and its rules, the removed flags gone.
- Website: none in this piece; the guide page changes once, in 8g, when every suite is typed.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

None: no new runtime behaviour. The lane's Node against binary comparison is the oracle.

## Out of scope

- The typed case form and typing the tables and their feature files: 8b (atomic, formats), 8c (arrays, tuples), 8d
  (objects, recursive), 8e (unions), 8f1 (the rest; deletes the old form), 8f2 (every mock suite). Serialization
  suite fixtures are typed in 8b to 8f1, which part 9 relies on.
- `inlineFactoryCalls` joining the strict fast path suite, `plainBuild` going, the guide page: 8g.
- Benchmarks (staging, harness, shards, pages, numbers): part 9.
- Per-kind generator typing (parts 3a to 3g), the loose path (4), input types (5), runner and entry walker (6), mocking
  (7), runtime library (7b1), generic wrappers (7b2), built-in helpers including `nav` (7c), pure function modules (7d),
  gotchas list (10).

## Limits

- After this piece most pins are not empty: by design, pieces 8b to 8g empty them.
- No native build of the non-fixed tuple wire (Blocker 1); Node keeps it.
- These do not run natively: cases the target refuses because the user wrote `any` / `unknown`, the mutate forms,
  Temporal cases, and `URL` read as a value or held in a list or `Set` (part 7's registry entries). A `URL` member
  does run.
- A mock case stays on Node only for a registered scriptc bug or an owner decision (2026-12-29: what a native program
  cannot mock is a clear error there, listed in the native guide).

## Owner decisions (2026-12-25, each as recommended)

1. Cases whose type the user wrote as `any` / `unknown` (Blocker 3): cut from the native build with the
   `dynamic-roots` reason, root or member alike (the target refuses both); they still run on Node;
   `features/writtenAnyUnknown` is cut natively whole. Rejected: a second, non-target pass that keeps them built
   plain.
2. The four `deserialize` forms (Blocker 4): cut from the native build, reason "a native binary has no eval"; they
   still run on Node. Rejected: keeping them built and skipped.
3. `RunType<T>` compiling for recursive, callable, template literal and `never` `T` (Blocker 7) stays in this piece;
   8b and 8d may each split in two (8b1 / 8b2, 8d1 / 8d2) if the plan review asks.

## Done when

- One lane pass: every suite compiled with `--target scriptc` and built `--strict --tier static-only`, with its
  measured pin (and its batch group's), the within-pin plain rebuild kept; the strict and fixed-tuples lists and flags
  leave no trace.
- No pin raised; every new `noCompile` is a dynamic-roots cut or a mutate refusal cut naming its entry, or a
  `deserialize` form cut; no serialization table lost its clone, compact or schema forms; `--recheck-flags` clean.
- The one cast helper, the native wrong-shape rule and the cast budget test exist.
- `RunType<T>` compiles for recursive, callable, template literal and `never` `T` with no copy, or names a registry
  bug with its repro; its `literal`, `defaultVal`, `values` and `typeMeta` are typed; bug 2 closed or pinned.
- The testing doc updated; CI green, the scriptc lane included.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
