---
type: feature
spec: full-plan
status: done
created: 2026-12-11
---

# scriptc: `mion compile --target scriptc` runs the strict scriptc build itself

## Problem

Today a native build is two steps the user runs by hand
(`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`, "Building a Native Binary"):

```bash
mion compile --tsconfig tsconfig.json --target scriptc --gen-dir dist/.mion
scriptc build --strict --tier static-only dist/index.ts -o app
```

and mion duplicates part of scriptc's job with its own checks (`marker-scriptc-mutate-strategy`,
`marker-scriptc-any-or-unknown`), while silencing the rest with generated `// scriptc-allow SC6101 SC6107`
comments. The owner decided:

- Under `--target scriptc`, anything that forces scriptc onto its dynamic tier (runtime-typed objects, `unknown`
  values) must fail the build.
- mion must not duplicate scriptc's checks: `mion compile --target scriptc` drives the scriptc build with the flags
  that make scriptc report those cases, and scriptc is the one emitting the errors. mion keeps only checks scriptc
  cannot see before emit.
- This change is about reporting: every scriptc compiler error (dynamic tier, boxing, unsupported construct)
  reaches the user. It does NOT make the generated code build clean. Errors that show up once the allow comments
  are gone are expected; typing the generator (dep lookups, wire types, inner fallbacks, compact, wrong-shape
  JSON, pure functions) is separate work that removes them.

Measured at `72e2319` (all 224 entries of `scripts/core/scriptc-suites.mjs` plus the 17 bench shards of
`scripts/website/bench-data/scriptc-bench.mjs`, `--target scriptc`, about 4,100 unique generated modules):
2,401 generated modules carry the allow comment, plus 54 of 73 pure-function modules. Entries whose input is
`unknown` by contract: 1,048 plain-validator modules (`val`/`vst`/`vuk`/`verr`/`vest`/`veuk`), the plain
`createParseFn` / `createRestoreFromJsonFn` entries, and 4 `createScriptcCastFn` (`sck`) modules.

### scriptc facts (0.5.1, `scriptc build --help`)

- `--strict` (build, run, coverage): "fail on the findings that measure distance from optimal code (SC6001/SC6007
  conversions that copy, every SC61xx performance hint including SC6107 dynamic-tier functions, cold code
  included) and on any Node island use. A `// scriptc-allow <code>` comment on the finding's line opts that line
  out." `"scriptc": {"strict": true}` in `package.json` turns it on too.
- `--tier static-only`: "keeps every construct without a static lowering a compile error, so the program has no
  dynamic-tier demotions".
- `--print diagnostics`: prints a versioned JSON envelope on stdout (`schema: "scriptc-diagnostics"`,
  `schemaVersion: 1`, `success`, `phase`, `groups[]`, `diagnostics[]`, each with `code`, `severity`, `message`,
  `hint`, `file`, `line`, `column`, `endLine`, `endColumn`).
- A function with a parameter typed `any` / `unknown` is on the dynamic tier even when its body only casts:
  `function f(v: unknown): T { return v as T }` fails strict. Only `JSON.parse(s) as T` inside a typed function
  stays static.
- Verify each fact against `scriptc build --help` of the pinned version before relying on it.

## Plan

1. **CLI and config** (`ts-go-runtypes/pkg/cli`):
   - New compile options, flag and tsconfig plugin key: the scriptc entry (a source file, mapped to its emitted `.ts` in
     `outDir`) and the output binary path; the scriptc binary (`--scriptc PATH`, default `node_modules/.bin/scriptc`
     searched upward from `--cwd`, then `PATH`). Wire them in `SharedFlags` (`cli.go:122`) / `RegisterSharedFlags`
     (`cli.go:153`), the plugin config struct (`cli/config.go`), `buildconfig.go` merge and validation (entry without
     `target: 'scriptc'` is a config error), and the usage text (`cli.go:36-75`).
   - `runCompile` (`cli.go:616-664`): after `batchcompile.Run` succeeds with no errors and `--no-emit` is off, when
     an entry is set run `scriptc build --strict --tier static-only --print diagnostics <emitted entry> -o <out>`.
     Without an entry, compile only (the scriptc test and bench scripts keep their own scriptc call until every
     suite builds strict; moving them is separate work). A missing scriptc binary is a config error naming the
     search path.
2. **Errors surface as mion diagnostics.** Parse the JSON envelope; each scriptc diagnostic becomes a mion
   diagnostic of a new code family (one code, e.g. `scriptc-build`, carrying the scriptc code `SCxxxx`, message and
   hint), severity from scriptc, printed through `printBuildDiagnostics` (`cli.go:698+`) so `--log-style`, grouping
   and the exit code work as for every other finding. Location mapping:
   - In an emitted user file: map through the source map batchcompile composes (`composeEmittedMap`,
     `batchcompile/compile.go:390`) back to the source `.ts`.
   - In a generated module (`<genDir>/types/<fnHash>_<typeId>.ts`): report at every marker call site that
     demanded that entry (the provenance map, `resolver/render.go:160-175` `inheritProvenanceToDescendants`), naming
     the type and the function family. For a dynamic-tier finding on an unknown-input family, add mion's hint: use
     `{typedInput: true}` for validators, `createJsonParseFn<T>()` / `createJsonDecoderFn<T>()` for JSON input.
     This is a better message on scriptc's error, not a second check.
   - In a `@mionjs/*` runtime file: report as is, as an internal error (a mion bug).
   - A non-JSON envelope (scriptc crash, old version): one error with scriptc's stderr verbatim.
3. **Delete the generated allow comments**: the `strictAllow` in `Walker.Compile`
   (`ts-go-runtypes/pkg/cachegen/typefunctions/walker.go:523-524`), `tsannotate.FunctionAllowDynamic` and
   `dynamicAllowBlockInsertion` (`ts-go-runtypes/pkg/cachegen/tsannotate/tsannotate.go:74-93`). `createPureFnTS`
   (`purefunctions/typedcode.go:10`) calls `tsannotate.FunctionAllowDynamic` today: switch it to `tsannotate.Function`
   so pure functions keep their parameter annotations without the allow. Hand-written allows in `packages/run-types/src`
   (runtime glue and the built-in pure functions) stay. The generated functions scriptc then reports are expected (see
   Problem); do not fix them here. `features/scriptcStrictFastPath`, the one suite `scripts/core/scriptc-suites.mjs`
   builds strict (`STRICT_SCRIPTC_SUITES`, `scriptc-suites.mjs:295`; build at `:1296-1313`), will fail on them. The
   script has no pin for a failing build today (`noCompile` / `noRun` count skipped test cases): add one to the strict
   row, the expected scriptc diagnostics counted by code (read from `--print diagnostics`). The pass fails when the
   build reports a code or count above the pin, and asks for the pin to be lowered when it reports fewer, so CI stays
   green and each generator change shrinks the pin toward an empty one (a clean build, then run as today).
4. **`createScriptcCastFn` is removed.** Its only job is turning an `unknown` value into `T` (`ScriptcCastFn<T> =
   (value: unknown) => T`), which by the decision above must fail under scriptc; on Node it only strips unknown
   keys, which `createRemoveUnknownKeysFn` already does. Remove, leaving no trace (root AGENTS.md rule): the
   factory and `ScriptcCastFn` (`packages/run-types/src/createRTFunctions.ts`, export in `src/index.ts`), the
   `scriptcCast` operation row (`ts-go-runtypes/pkg/cachegen/operations/operations.go:98`), its `CacheModules`
   entry (`constants/constants.go:108-111`), its family (`typefunctions/families.go:46`), the `sck` tag
   (`tsmark.go:204` signature row, `tsmark.go:340` `KeyLookupType` case, `json_prepare_clone.go:309,327`), the
   runtime entry (`packages/run-types/src/runtypes/entryTuple.ts:526`, `sck: valueShaped('sck', noopIdentity)`),
   the suite row (`scripts/core/scriptc-suites.mjs:251`, `features/scriptcCast`), the Go tests
   (`compiler/resolver/scriptc_mode_test.go:216-240`, `nested_diag_corpus_test.go:95`,
   `typefunctions/tsmark_test.go:137,213,319-320`, `operations/fnhash_test.go:19`),
   `packages/run-types/test/features/scriptcCast.test.ts`, the uses in `features/scriptcStrictFastPath.test.ts`,
   the examples (`packages/private-examples/src/guide/native-scriptc.ts` boundary block, `all-factories.ts`), the
   docs, and any open todo spec that names it; then regenerate every generated artifact that lists functions
   (`fnHashes.generated.ts`, `jitFunctionIds.generated.ts`, `runtypes-constants.generated.ts`, diagnostics
   catalogs). Re-run the grep for `scriptcCast` / `ScriptcCast` / `'sck'` at the end: nothing left. A cast-free
   path for non-JSON input is the user's own typed code.
5. **mion-side scriptc checks: keep only what scriptc cannot see.** For each, build a fixture with the check
   disabled and the allow comments gone, run the strict build through step 1, and record the result here:
   - `marker-scriptc-any-or-unknown` (`resolver/scriptc_walk.go`, `scan.go`): expected redundant, since a `T_<id>`
     with an `any` / `unknown` member puts the functions touching it on the dynamic tier. If scriptc reports it at a
     generated site that step 2 maps to the call site, delete the check, its walk, its catalog row and its docs row.
   - `marker-scriptc-mutate-strategy` (`scan.go:1065`, `isMutateOperation` in `scriptc_walk.go`): same test; a
     mutate body types its value `any`, so scriptc should report it. Delete if so; step 2's hint names
     `strategy: 'clone'` for mutate families.
   - Stay, because scriptc never sees them: the config checks in `buildconfig.go:178-186` (`emitMode`,
     `fixedTuples`), and any check that guards emission itself (a type or handler mion cannot emit typed code for,
     where the generated code would silently not do the work).
6. **Record what surfaces**: run the measurement entries (the two scripts' suites and shards, `--target scriptc`)
   through the new mion-driven build and record in this spec the scriptc errors now reported, counted by scriptc
   code and generated family, before moving it to `docs/done/`. That table is the generator work's checklist.

## Results

Recorded while implementing, with `scriptc 0.5.1`.

### Shipped differently from the plan

- Flags `--scriptc-entry FILE`, `--scriptc-out PATH`, `--scriptc PATH`; tsconfig keys `scriptcEntry`, `scriptcOut`
  (tsconfig-only: a bundler never runs scriptc). The scriptc call lives in `pkg/scriptcbuild`.
- Five codes, not one (`pkg/diagnostics/codes_scriptc.go`): a finding in user code, in a generated module at its
  calls, in the runtime (internal), in generated code no call reaches (internal), and a crash without an envelope.
  Only scriptc's errors are reported, all at error level: its warnings never fail its build. scriptc's hint follows a
  user-code finding as `scriptc hint: ...`; a generated-code finding carries mion's hint only (scriptc's asks for
  edits to a file the next compile rewrites).
- The module → entries table is kept only for `mion compile` (`resolver.Options.RecordGeneratedModules`), not on
  every scan of a `target: 'scriptc'` project. A bundled module (`allSingle`) is matched entry by entry on its
  `export const __rt_` lines.
- `typefunctions.EntryTypeID` wraps the unexported `entryTypeID` instead of renaming it, to keep this change out of
  `json_composite.go` (another change works there).
- A grouped scriptc finding ("N functions ...") is split into one finding per listed function, each at its own
  location; the functions scriptc does not name are counted on the first one.
- A call that roots several entries (`createJsonParseFn` roots its parse entry too) is reported once, at the outer one.
- `isMutateOperation` became `Operation.Mutates`. No mutate hint: the mutate check stops the compile first.
- The pin check is shared by the strict suite and the strict bench shard (`scripts/lib/scriptc.mjs`).
- The runtime is read as untyped JavaScript when installed from npm; the strict build is clean only with its source
  linked as the scripts do. Tracked in `docs/todos/scriptc-runtime-builds-typed.md`.

### Step 5: both mion checks stay

Each was switched off and its case built strict through `mion compile --scriptc-entry`:

- `marker-scriptc-any-or-unknown`: a type with `meta: unknown` and `extra: any`, encoded with `createJsonEncoderFn`
  and checked with a `{typedInput: true}` validator. scriptc reports nothing for the members (the boxed value
  compiles statically) and the binary prints the right output. scriptc cannot see the case, so the check stays.
- `marker-scriptc-mutate-strategy`: `createPrepareForJsonFn` and `createRestoreFromJsonFn` with `strategy: 'mutate'`.
  scriptc reports the restore (SC6107, `v` is `any`) but builds the prepare clean, and the binary then throws
  `TypeError: expected string at $.at, got Date`: the generated code silently does not do its work. The check stays.
  Since it stops the compile first, the reporter carries no mutate hint.

### Step 6: what the strict build reports

Run: every entry of `scripts/core/scriptc-suites.mjs` (223 suites over all 26 family tags, `--no-batch`) except
`features/tupleRestNotLastShortWire` (its tuples fail `marker-tuple-rest-not-last` under `fixedTuples`), compiled
with `--target scriptc` with both checks above switched off, each built with `scriptc build --strict --tier
static-only --print diagnostics`: 191 builds (sharded suites share one), all failing in phase `compile`. The 17 bench
shards were not run: they stage the same suite fixtures.

Functions reported, by scriptc code (a grouped finding counts its functions):

| Code | Functions | What |
| --- | --- | --- |
| SC6107 | 3,746 | dynamic-tier functions (`v` is `any`, untyped values) |
| SC2009 | 567 | values of a type scriptc cannot compile (`EntryTuple` in 120 builds, `RunType<Recursive<…>>` 22, `ClassSerializerHandler<T> \| undefined` 17, a branded `TypeFormat` member such as `email: Email` 8) |
| SC6001 | 533 | conversions that copy |
| SC2004 | 234 | uses inheriting a blocker on their declaration |
| SC6101 | 178 | likely-hot functions on untyped values |
| SC2001 | 84 | `DataOnly<T>` values (71 builds) |
| SC2008 | 51 | branded collection formats (`FormattedArrayFrom`, `FormattedSetFrom`) |
| SC2006 | 46 | index signatures outside the supported shape (`EmailAddress<{}>`, mixed records) |
| SC2020 | 21 | `Object.values` has no lowering |
| SC2011 | 19 | `any` with no native representation |
| SC1090 | 5 | generated parse code |

scriptc names at most five functions per grouped finding, so 3,382 of the SC6107 functions and 62 of the SC6101
ones are counted but not named. The named ones, by where they live:

| Family / file | SC6107 | SC6101 | Other |
| --- | --- | --- | --- |
| runtime (`packages/run-types/src`) | 90 | 20 | SC6001 77, SC2009 38 |
| test harness | 86 | 11 | most SC2xxx |
| `validate` (`val`) | 78 | 22 | |
| `removeUnknownKeys` | 20 | 21 | |
| pure functions | 16 | 8 | SC2009 13 |
| `restoreFromJsonClone` | 10 | 8 | |
| `prepareForJsonMutate` / `restoreFromJsonMutate` | 9 / 8 | 0 / 1 | |
| `jsonSchema` | 8 | | |
| `jsonEncoder` | 7 | | |
| `validationErrors` | 7 | 5 | |
| `compactForJson` / `compactFromJson` | 6 / 5 | 5 / 4 | |
| `prepareForJsonClone` | 6 | 8 | |
| `parseClone` (+ `parseCloneUnionKeys`) | 3 | 1 | SC2004 10, SC2011 5, SC1090 5 |
| `validateStrict` / `validateUnionKeys` | 1 / 0 | 1 / 1 | |
| `formatTransform` | | | SC2009 5 |

The mion-driven build of a real project adds the installed runtime: scriptc reads `@mionjs/run-types` as untyped
JavaScript (SC6107 on 104 functions, SC6101 on 16). Filed as its own todo in this PR. From TypeScript source the
runtime had one error, fixed with a hand-written allow (`classSerializerRegistry.ts:239`).

The strict suite `features/scriptcStrictFastPath` is pinned at `strictDiagnostics: {SC6101: 4, SC6107: 27}`.
The one strict bench shard, `ser-realworld` in `scriptc-bench.mjs`, is pinned the same way at `{SC6101: 2, SC6107: 9}`
(its JSON decoders take `v: any`). Within its pin it builds without `--strict` so the benchmark still runs: those
functions ran on the dynamic tier under the old allow comments too. The pin check moved to `scripts/lib/scriptc.mjs`.

## Tests

- Go, `ts-go-runtypes/pkg/cli`: flag and tsconfig key parsing, merge, validation (entry without the scriptc
  target, missing binary), and `runCompile` with a fake scriptc binary (a script printing a recorded envelope):
  diagnostics mapped to the source file, to the marker call site for a generated module, and the crash path.
- Go, an end-to-end compile test gated on a real scriptc binary (skipped with a reason when absent, like other
  toolchain-gated tests): a typed project builds; a plain `createValidateFn<T>()` call fails with the mapped error
  and the `typedInput` hint at its call site; both `getRunTypeId` call shapes as paired tests (Marker test coverage
  rule, `ts-go-runtypes/AGENTS.md`).
- Go: no rendered module under `target: 'scriptc'` contains `scriptc-allow` (sweep over the render tests' output).
- Removed checks: their tests go with them; kept checks keep theirs.
- `features/scriptcStrictFastPath` (built strict by `scripts/core/scriptc-suites.mjs`): its build now reports the
  expected generated-code errors, pinned as in Plan step 3.

## Docs

- `container/website/content/02.runtypes/02.guide/06.native-scriptc.md`: section "Building a Native Binary" (one
  `mion compile` command with the entry, the new tsconfig keys, the tip on `--strict` / `scriptc-allow` rewritten),
  "Native Fast Path" ("Typed boundaries" row), "Compile Checks" (removed rows, the scriptc errors and how they map
  to call sites), section "Converting Untrusted Input" rewritten without `createScriptcCastFn`.
- `container/website/content/01.rpc/07.devtools/03.cli.md`, section "Compiling a Project" and "Shared Options":
  the new options.
- `container/website/content/02.runtypes/01.introduction/04.configuration.md`: the `target` row (no more "stops the
  build if you use `strategy: 'mutate'`, or `any` or `unknown`" if those checks go) and the "Building with scriptc"
  section.
- `06.native-scriptc.md`, section "Compiler Limits": state the current state honestly. Until the generator work
  lands, nested types, unions, compact, plain validators and the other families in step 6's table make the
  scriptc build fail; list them from that table, so a user following "Building a Native Binary" knows what to
  expect and which typed entry (`typedInput`, `createJsonParseFn`) avoids it.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

None. This change adds no data transform: it runs an external build and maps its diagnostics. The mapping is
covered by fixed fake-binary envelopes and the gated end-to-end test; the generated code it reports on is fuzzed
by the typed-emit fuzz lane, unchanged here.

## Out of scope

- Fixing the generated-code errors this change surfaces: separate work (typing the generator).
- Moving every test suite and bench shard to the strict build and typed inputs: separate work.
- `@mionjs/devtools` (bundler plugin) builds: they do not produce native binaries.
- Hand-written `scriptc-allow` comments in runtime glue.

## Done when

- `mion compile --target scriptc` with an entry runs `scriptc build --strict --tier static-only` and reports every
  scriptc error (dynamic tier, boxing, unsupported) as a mion diagnostic at its source / call-site location; exit
  code follows them. A clean build is NOT required: remaining errors are the generator work's.
- No generated `scriptc-allow`; `createScriptcCastFn` and the `sck` family are gone with no trace; each redundant
  mion check is removed and each kept one has its recorded reason.
- Tests above pass (the error surfacing and mapping, not a clean build); the strict suite's new failures pinned;
  CI green; the table of surfaced errors is recorded in this spec.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
