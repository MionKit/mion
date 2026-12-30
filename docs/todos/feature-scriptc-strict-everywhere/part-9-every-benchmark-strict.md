---
type: chore
spec: full-plan
size: complex
status: blocked
created: 2026-12-25
---

# scriptc part 9: every benchmark shard on the strict build, numbers re-run, pages updated

## Size

`complex`: one PR across the scriptc bench stage script, the bench harness, the bench-only fixtures, the bench contract
tests and four website pages, plus a measured re-run. No Go change is planned (a generator gap a bench finds is
fixed here, see Blockers). The shared parse samples get types written in the fixtures (owner, 2026-12-25, Blocker 5),
which touches the competitor-agnostic parse fixtures too.

## Problem

The scriptc benchmarks are meant to show the native fast path. Today almost all of them run on scriptc's dynamic tier
(scriptc's slower path for values it cannot type), so the published native numbers measure boxing (a value turned
into a slower runtime-typed object), not the generated code.

- Of every bench shard (one native binary per case group: about 16 serialization groups, 5 parse groups and 1 typed
  validation shard today; re-count), only the serialization `REALWORLD` shard builds with
  `scriptc build --strict --tier static-only`. Every other shard uses a plain `scriptc build`, which accepts dynamic
  code silently.
- The stage widens the serialization fixtures of every other group to `unknown` on purpose (their thunks are cast
  `as any`), so their encoders and decoders run dynamic by construction.
- `mion compile --target scriptc` is never passed in a full run, so the generated code is built without the scriptc
  workarounds (the target's capabilities).
- The 2026-12-14 measurement (every suite and every bench shard built `--target scriptc` + strict: 207 builds) found
  none strict-clean.
- What it costs, measured earlier on these benches: flat types ran at Node speed, nested ones 3x to 10x slower
  (before typed dependency lookups), because every nested function landed on the dynamic tier. On scriptc 0.5.1 an
  object held as `any` / `unknown` reads properties and runs `JSON.stringify` 3x to 5x slower than a typed struct;
  passing `any` objects to `validate` measured about 2M/s where V8 ran 68M/s.

Tiny example, the entry the stage writes for a non-`REALWORLD` serialization group today:

```ts
runSerializationCase<unknown, unknown>('ATOMIC.string', 'ATOMIC', 'string',
  () => ATOMIC['string'].getTestData().values,
  () => ATOMIC['string'].cloneEncoder() as any, () => ATOMIC['string'].cloneDecoder() as any, config);
```

After this part every group is written like `REALWORLD` today: typed values, the encoder and decoder at their own
types, no cast, and the shard builds strict with an empty pin.

## Context

### Preconditions (umbrella order)

- Parts 1a to 8 merged. Part 4 left no loose path in the generator, part 5 decided every generated function's input
  type, part 8 made every scriptc test suite strict with typed fixtures and ONE documented cast helper.
- The feature's prerequisites are merged. This plan was written before parts 1a to 8: the build session re-checks it
  against main first (see "What the earlier work will likely change" below).

### Owner rules that bind this part (from the umbrella and the seed)

- **Nothing stays on the dynamic tier by choice** (owner, 2026-12-15): every `any` / `unknown` slow path the strict
  build finds is removed, the bench harness and fixtures included. No limit is "parked" or "kept".
- **The only allowed pin**: a real scriptc bug with a repro in the scriptc workaround registry
  (`scriptc_workarounds.json`), naming the scriptc version, or a suite whose subject is untyped input.
- **Pins only go down** (owner, 2026-12-15): no shard moves to a plain build, no pin goes up, no case is skipped to
  make a build pass. New findings are typed in this PR, or the build session stops and asks.
- **Cast once, never in the measured call** (seed rule, owner direction): under scriptc a cast to `any` and the
  checked conversion back to a typed parameter are runtime work (boxing, a checked claim), not free as on Node. Do it
  ONCE per value, when the bench builds its fixtures (setup, module scope), never inside the measured call or a
  per-call thunk: the helper returns the already-converted value and the bench loop passes that same value on every
  call. Applies to every non-mutating function under test (validate, validation errors, encoders, formatters...).
  "Benchmarks must measure the function, not the cast."
- **Overall note** (owner, 2026-12-25): the goal stays no untyped / slow path; fix almost all types; exceptions are
  exceptions (a registered scriptc bug with a repro, an external spec forcing `unknown`, or one the owner listed).
- **9a, parse samples typed in the fixtures** (owner, 2026-12-25: "Ideally add types to the samples?"): Blocker 5.
- **9b, the 3x bar reports, it does not block** (owner, 2026-12-25). The owner asked why nested types would be 3x
  slower, since `--strict` should leave no slow code. Answer recorded: the 3x to 10x was measured when every nested
  function landed on the dynamic tier (untyped dependency lookups); with the strict build no generated function may
  stay dynamic, so a remaining gap can only come from an untyped intermediate operation inside generated code that
  the strict build does not refuse, a struct copy at a layout boundary, or scriptc's own lowering. Rule: the bench PR
  reports every nested / flat pair; a pair that misses is first chased to an untyped intermediate operation in the
  generated code and fixed; if all code is proven typed, the gap is flagged in the PR (and on the page) as a finding,
  and the PR merges.
- **Approved plan, PR 3 of the earlier strict tests and benchmarks work** (owner, 2026-12-14): benches strict, the
  stage tsconfig gets `customConditions: ['scriptc']`, numbers re-run, pages updated, and "the typed-validation untyped
  baseline keeps its pinned `SC6107`". In this feature that PR is this part; the spec move becomes this todo moving to
  `docs/done/feature-scriptc-strict-everywhere/` with its PR, ticking umbrella line 9.
- **User direction** (seed): fix general causes first, then single shards; a skip is the exception.
- `--strict` turns scriptc performance warnings (SC6101 hot dynamic function, SC6107 function value adaptation) into
  build errors; `--tier static-only` keeps constructs with no static lowering as build errors.

### How the scriptc benches work today

- **Where they run.** The scriptc benches run on the host with the repo's pinned scriptc (0.5.1, root
  `package.json`), driven by the bench stage script (`scripts/website/bench-data/scriptc-bench.mjs`), called by
  `pnpm miondevx bench typed-validation | parse | serialization` (and `website-bench`, `build mion-scriptc`). The Node
  competitor lanes of the parse and JSON round trip pages run inside the `tsrt-website` container
  (`container/AGENTS.md`: run `pnpm miondevx container login` once first). Typed validation runs its Node half on the
  host, from the same staged output.
- **Staging.** Per bench, the script makes a stage folder, copies the harness (`container/benchmarks/scriptc/harness.ts`)
  and the case files, writes one entry file per shard (one `run…Case(...)` call per case), runs
  `mion compile --emit-mode ts --fixed-tuples` over the stage, then builds each shard with scriptc. Run: each binary
  prints one `@@scriptc-bench` JSON line per case; the script turns them into the result files the pages read.
- **The three benches.**
  - *Serialization* (the JSON round trip page and the scriptc page): stages the run-types serialization suite
    fixtures (one file per group, shared with the test suites), strips cases marked `factoryThrows` or carrying a
    `scriptc` skip that applies to clone, strips the thunks the bench never calls (mutate, compact, schema), and times
    the clone encoder and decoder (`runSerializationCase`).
  - *Parse* (the parse page and the scriptc page): stages the competitor-agnostic shared parse cases (zero library
    imports, samples typed `unknown[]` by their contract, used by zod, typebox, ajv and typia too) and lifts the case
    builders out of the Node mion competitor's clone list as text (`createParseFn<T>()`), timing valid and invalid
    samples (`runParseCase`). Two cases are skipped as scriptc limits: `Temporal` and `URL` "not supported in scriptc
    0.5.1". The `URL` half is no longer sure (Blocker 7).
  - *Typed validation* (its own page): six bench-only cases with `TF.*` formats and bounds, where valid and invalid
    samples both match `T` (invalid ones fail formats or bounds only). One shard times four validators per case: the
    typed-input validator and typed-input validation errors, and the default `unknown` validator and validation errors
    as the baseline (`runTypedValidationCase`). The Node half reruns the same staged entry on Node.
  - Mocks have no benchmark, native or not, and this part adds none (checked 2026-12-30). The word is only in the
    `mockSamples` param of some fixtures.
- **The strict gate today.** A shard marked strict builds with `--strict --tier static-only --print diagnostics`; its
  findings are compared with the shard's exact pin (`strictDiagnostics`; above or below both fail, below is allowed
  only on a filtered run). Within its pin it is rebuilt without `--strict` and run, so a native failure never hides
  behind a pin. Only `REALWORLD` is marked strict: pinned `{SC6101: 2, SC6107: 9}` on 2026-12-11, `{SC6107: 1}` since
  2026-12-12 ("the JSON decoders read typed, so only one dynamic function is left").
- **`--target scriptc` only when every shard is strict.** The compile passes `--target scriptc` only if every shard
  of the stage is strict (`targetScriptc = shards.every(shard => shard.strict)`), so never in a full run. Re-check:
  a filtered run that keeps only `REALWORLD` cases (the contract smoke test filters `REALWORLD.user`) has one strict
  shard, so it compiles WITH `--target scriptc`; the full run compiles without. Filtered and full runs build
  different code today.
- **Run-types resolution in the stage.** The stage writes its own `node_modules/@mionjs/run-types` package file and,
  for the scriptc build, a self-name package file in the output folder, both with the run-types `exports` and
  `imports` maps flattened by hand: `exports` to each subpath's `source` arm, `imports` to the `scriptc` arm (so
  `#collection-brand` resolves to the unbranded collection types). This was added 2026-12-12 ("stage the run-types
  package imports in playground and benches"), two days BEFORE the plan asked for `customConditions: ['scriptc']`.
  Fact: adding that condition to the stage tsconfig alone changes nothing today, since no condition map is left for it
  to pick from. Re-check: read the package files the stage writes.
- **The stage mixes the two worlds once part 6 lands.** It always takes the `scriptc` arm of `imports`, also in a full
  run, which compiles without the target. Harmless with one variant (`#collection-brand`). Parts 6, 7 and 7b1 add
  modules left out of the native build, and plain generated code may call into them. So their rule "variants resolve to
  the plain source in a pass without the target" must hold in this stage too, until this part always passes the target
  and deletes it here. Re-check what those parts did in `linkRunTypesPackage`.
- **CI.** The bench lane (label `bench`, `pr-heavy.yml`) runs `bench typed-validation --quick`,
  `bench parse --quick --only mion-scriptc` and `bench serialization --quick --only mion-scriptc` for the
  `mion-scriptc` item (path filter: the scriptc bench folder, the mion parse case list, the stage script, the shared
  scriptc helper script, `packages/`, the Go build). Publishable numbers: label `bench-report`
  (`pr-bench-report.yml`, the deploy's Blacksmith arm64 runner, posts a comparison with the live site; covers the
  scriptc, scriptc-parse and scriptc-serialization datasets). The website deploy runs `bench website-bench`, which
  builds these shards, so a strict pin mismatch also fails the deploy's benchmark job. Bench data is not committed:
  it is measured at deploy.
- **Contract tests** (devtools package): `scriptc-bench-contracts.test.ts` checks the columns and datasets, reads the
  serialization groups, strips skipped cases, and builds and runs one filtered case per bench end to end;
  `bench-fairness.test.ts`, `parse-bench-contracts.test.ts` and `repo-contracts.test.ts` (serialization columns,
  run-types `scriptc` conditions) also touch these benches.

### Findings while planning (no prior discussion; each re-checkable)

- **The `as never` → `as any` rewrite does nothing but corrupt a comment.** No serialization fixture holds an
  `as never` cast; the only match is inside a comment in the unions group ("because the symbol was never reachable"),
  which the staged copy turns into "was any reachable". Re-check: search the serialization suite folder for the
  text `as never`: one hit, in a comment.
- **The stage edits source code with text and regex in six places**, against the repo rule that code reading or
  changing source code uses the AST (`.agents/docs/code-style.md`): reading the serialization groups (regex over the
  index file's imports and spec object), the `as never` rewrite, the `REALWORLD` `// scriptc-allow SC6107` injection
  (regex over lines starting `cloneEncoder|cloneDecoder|getTestData: () =>`), the serialization `types.ts` patch
  (regex: the skip type import replaced by an inline copy, the mutate / compact / schema thunks made optional,
  `unknown[]` turned `readonly unknown[]`), and the parse header clean-up (module paths replaced as text, the
  competitor-cases type import and the `twoPass` helper removed by regex). Related to this part, so fixed here: each
  is either gone with the typed fixtures or rewritten on the AST.
- **The `REALWORLD` allow comment's reason**, from the code: "Cold startup object-property arrows (called once before
  timing) emit fn.adapt thunks in scriptc 0.5.1." No entry in the scriptc workaround registry covers it (47 entries,
  none about function adaptation of property arrows). Not yet known whether it is a scriptc bug or a shape the bench
  can avoid (see Blockers).
- **One cast in the typed validation cases**: an empty tag list in an invalid `BatchPayload` sample is written
  `[] as unknown as BatchPayload['tags']` (a branded `TF.FormattedArray`). Every other sample uses brand casts of
  literals (`'x' as TF.UUID`), which are not `any` / `unknown` casts.
- **The harness has twin helpers per input kind** (a typed and an `unknown` correctness check and timing loop): the
  `unknown` twins exist only for the baseline.
- Factory families that were outside the strict suite added findings from their generated code alone (scriptc 0.5.1,
  measured in the strict fast path suite with a plain user type, both call shapes): validation errors +2 SC6107;
  prepare for JSON, restore from JSON, parse, format transform +1 each; all five together +2; JSON parse on a new type
  (default options) +1. These are the families the bench shards call (validation errors in typed validation, parse in
  the parse shards), so they are where leftover findings would show first. Parts 4 and 5 should have removed them.

### What the earlier work will likely change under this plan (re-check here first)

- **Already on main**: the generated code optimisation (the `REALWORLD` pin is still `{SC6107: 1}` after it) and the
  visitor contract test. Nothing in the bench scripts or harness walks type kinds; only a generator fix this part makes
  (Blockers) that adds a switch over kinds lands under that check.
- **Parts 1a to 8.** Part 4 should leave the generated code with no `any`; part 5 sets the input types the shards
  call with (the typed validation baseline and the parse inputs depend on it); part 8 types the serialization suite
  fixtures and adds the one cast helper, and may have moved or retyped the fixtures' `scriptc` skip metadata and
  the serialization case type. Re-check each before planning the edits.

## Blockers

**1. The serialization fixtures are shared with the test suites.** The bench stages the run-types serialization
fixtures as they are; the test lane makes them strict in part 8.
Solution: part 8 owns typing them (thunks returning the encoder and decoder at the case's type, values at that type,
wrong-shaped values through the one helper). This part only stops the stage from undoing that: no `unknown`
instantiation, no `as any` on thunks, no allow comment. If part 8 left a serialization group untyped, that group is
typed here, in the fixture, as a related finding (same PR).
Rejected: a bench-only copy of the fixtures (two sources drift; the fixtures are the "single source of truth" the
REALWORLD file promises the bench); keeping the `<unknown, unknown>` path for "legacy" groups (it is the dynamic tier
by choice, banned).

**2. The stage strips thunks, which breaks the fixtures' `satisfies` check.** Each group ends
`as const satisfies Record<string, SerializationCase>`; removing the mutate / compact / schema thunks (the bench times
clone only) fails that check, which is why the stage patches `types.ts` by regex today.
Solution: keep stripping the unused thunks (fewer generated functions per binary, faster builds, and a form the
bench never times cannot fail its build), and when the stage strips them it also drops the group's `satisfies` clause
at its AST node. `types.ts` and the validation suite's `types.ts` (which holds the scriptc skip type) are staged
unchanged at their relative paths, with any file part 8's helper lives in, so every import resolves as written.
Check after the change: the entry type-checks, so the values and the encoder still agree on one type (dropping
`satisfies` can change contextual typing; a mismatch shows as a type error, not silently).
Rejected: the regex patch of `types.ts` (text edit of source, banned); not stripping the unused thunks (pulls every
mutate, compact and schema function of every case into each binary: slower builds, more surface for findings the
bench does not measure).

**3. The `REALWORLD` property-arrow finding.** The injected allow comment hides one SC6107 per thunk line.
Solution, in order: build `REALWORLD` strict without the comment and read each finding with
`scriptc coverage --explain-dynamic`. Likely cause, to confirm: a function value crossing into a slot of a different
function type (the harness types its slots `(value: V) => string | undefined` and `(text: string) => V` itself).
Fix the shape so no adaptation is needed: the harness takes the library's own function types for its slots
(`JsonEncoderFn<T>`, `JsonDecoderFn<T>`, the validator and parse function types; type-only imports), and the entry
builds each function once at setup and passes it, so no fresh arrow wraps a thunk. If the finding remains in
scriptc's own handling of calling a property arrow, it is a scriptc bug: add a registry entry with a minimal repro
and the scriptc version, pin it on the shard naming that entry, and hand the upstream report to the flat upstream bug
reports todo's list (delegate-finding if it needs its own session). Never a `// scriptc-allow` line.
Rejected: keeping the injected comment (silences the finding and its count; banned with the plan).

**4. Typed validation's untyped baseline is dynamic on purpose.** The page exists to show typed input against the
`unknown` (or untyped) path; that path is a dynamic conversion by definition.
Solution (owner, 2026-12-14: "keeps its pinned `SC6107`"): the baseline moves to its own shard
(`typed-validation-untyped`), built strict with an exact pin whose comment says why: its subject is untyped input.
The typed shard keeps an empty pin, so any finding in the typed half fails the build. For the baseline only, the
conversion at the call is the subject, so it stays in the timed call (the cast-once rule's exception, stated in the
shard's comment): its values are made untyped once at setup through the one helper, and the generated validator's
own conversion is what it times. Its form follows part 5: if part 5 drops `unknown` inputs, the baseline is a typed
validator called with a value held untyped (the cast at the call site, pinned), and its column label says so.
Rejected: one shard with one shared pin (a new typed finding and a dropped baseline finding cancel out); a
`// scriptc-allow` on the baseline call (hides the count); dropping the baseline (the page loses its point; the owner
kept it).

**5. Parse input is untrusted by nature. Decided (owner, 2026-12-25, 9a): samples typed in the fixtures.** The shared
parse samples are wire values, typed `unknown[]` by their contract, and the invalid ones are often of the wrong kind
(a number where a date string goes, `null` for an object). Under the owner's rule no generated input is `unknown`;
part 5 decides what `createParseFn` takes. A value of the wrong kind cannot become a typed struct: on scriptc the
conversion of a wrong-shaped `any` checks the claim and may throw a `TypeError` before the parser runs (part 8
settled once, in the helper, what it does).
Decision (owner, 2026-12-25: "Ideally add types to the samples?"): each parse sample is written typed in the
fixtures, as the parse function's input type, with no conversion step. Only deliberately invalid samples (the wrong
kind, which no typed value can hold) go through the one cast helper, once at setup. A bad sample the native conversion
rejects stays out of the timed invalid loop and is counted in the case's `detail`; invalid samples that fit the layout
(bad format, bound, literal) are timed. The parse page and the scriptc page get one sentence on it; column name and
meaning unchanged, shard strict with an empty pin.
How, given the shared parse cases have zero library imports and serve zod, typebox, ajv and typia too: each case
declares its input type in the fixture as a plain TypeScript type (the JSON wire shape of its `T`, no library import),
and its valid samples are typed as it; the competitors keep taking them (a typed value fits their `unknown`). The
stage checks at type level that the fixture's type is assignable both ways to the parse function's input, and the
strict build (empty pin) proves the call converts nothing. Risk: scriptc may copy a value whose declared type is a
different but structurally equal type at the call (SC6001); probe it at stage 1, and if so, the bench entry declares
the samples with the parse function's own input type (inferred from its parameter, so the bench never names a
generated wire type), still with no conversion step.
Options considered before the decision:
- (a) Typed at setup (the planner's recommendation, superseded by the decision): each sample is converted once at
  setup, through the one helper, into the input type of the parse function (inferred from the function's parameter, so
  the bench never names a generated wire type). Valid samples are timed from typed structs, like Node times parse from
  objects already in memory (neither times getting the value in memory). An invalid sample whose conversion fails at
  setup is rejected at the boundary: it is left out of the timed invalid loop and counted in the case's `detail`;
  invalid samples that fit the layout (bad format, bound, literal) are timed. The parse page and the scriptc page get
  one sentence on it. Column name and meaning unchanged, shard strict with an empty pin.
- (b) Rejected: JSON text for the scriptc column: the stage turns each sample into JSON text and times
  `createJsonParseFn<T>()` (string in, fully typed, no cast anywhere), with a Node run of the same staged entry as its
  baseline (as typed validation does). Truest to a real scriptc program reading a request body, but the column then
  includes the JSON text read: it leaves the parse page (not comparable with competitors parsing objects), stays on
  the scriptc page with its own Node baseline, and needs new dataset wiring.
- (c) Rejected: keep parsing untyped values, pinned as "subject is untyped input", the conversion timed in the call.
  Smallest change, but the parse column stays on the dynamic tier, against the seed ("typed-validation and parse
  shards typed the same way") and the umbrella's intent (benchmarks measure the native fast path).
Risk for the cast invalid samples (also under (a)): if a wrong-shaped conversion does NOT throw on native (it fills or
reinterprets), the invalid sample reaches the parser as a wrong struct; the harness then reports `invalid[i] was
accepted`. That is a real safety finding of part 5's typed inputs, fixed there (reopen) or here as a related finding,
never skipped.

**6. Run-types resolution and `customConditions: ['scriptc']`.** See the fact above: the condition alone is a no-op.
Solution: give the plan item its job. The stage copies the run-types `exports` and `imports` maps with their
conditions intact and the stage tsconfig sets `customConditions: ['scriptc']`, so the TypeScript side picks the
`scriptc` arm itself, as the package file says, instead of a second hand-written resolver (today `exports` is
flattened to the `source` arm, right only because a repo contract keeps `scriptc` equal to `source` there). Check
with one shard that scriptc's own resolution of the self-name package file follows the `scriptc` condition; if it
does not, keep the flattened maps for the scriptc output folder only and say why in a comment.
Rejected: adding the line and leaving the flattening (a setting that does nothing); dropping the plan item silently
(it was approved; if the check shows it cannot work, say so in the PR).

**7. `--target scriptc` changes what the stage compiles.** With every shard strict, the compile always passes
`--target scriptc` (it sets the typed emit mode and fixed tuples itself; check the CLI accepts dropping the two explicit
flags, else keep them). The target refuses some cases (a root typed `any` / `unknown` by the user stays refused; the
umbrella keeps that) and turns on the scriptc workarounds.
Solution: the stage drops refused cases through the same per-case metadata the test lane uses (the fixtures' `scriptc`
skip, as read today, or whatever channel part 8 moved it to), never a bench-only list. The `Temporal` parse skip stays:
scriptc 0.5.1 has no such built-in. The `URL` one is built again: `new URL(text)`, `instanceof URL` and a `URL` member
compile strict and run (part 7 measured it), so the case likely works and its skip goes. If it still fails, it names
part 7's registry entry. A skipped case shows as "not supported" with its reason. Filtered and full runs then compile
the same way.

**8. A generator gap the strict bench build finds.** Parts 1a to 8 should leave none, but bench types differ from
test rows (typed validation formats, parse unions, large class unions).
Solution: measure first (Design stage 1). A gap in generated code is a related finding: typed here, in the generator,
following the umbrella's typing contract, with its own Go test, under the visitor contract check if it adds a kind
switch. Too big for this PR, or it needs a design choice → stop and ask the owner. A scriptc limit → registry entry
with repro + delegate-finding to the scriptc upstream list, the shard pinned naming the scriptc version.

**9. A strict regression breaks the deploy's benchmark job.** Exact pins on every shard mean a change that adds a
finding and never ran the bench lane fails the next `website-bench`.
Solution: none extra. The same generated families are gated on every PR by the scriptc suites lane (strict
everywhere after part 8), and the `bench` label is required for changes under the benchmarks folder. The risk exists
today for `REALWORLD`.
Rejected: building the bench shards in the default scriptc suites lane (more CI time for coverage the test lane
already gives).

## Design

### End state

- **Every shard strict.** The stage has no notion of a non-strict shard: every shard builds with
  `--strict --tier static-only` and an exact pin, empty by default. The only non-empty pins: the typed validation
  untyped baseline shard (subject: untyped input) and any registry-listed scriptc bug, each with a comment naming its
  reason and the scriptc version. The "within its pin, rebuild without `--strict` and run" step stays, so a pinned
  shard still runs.
- **One compile per stage, always `--target scriptc`**, and run-types resolved through its package conditions with
  `customConditions: ['scriptc']` (Blocker 6). The stage's own rule for plain passes is gone.
- **No text edits of source.** The stage copies fixtures as they are and changes them only at AST nodes: removing a
  stripped case or thunk, removing the `satisfies` clause of a stripped group, rewriting a module path at its import
  node. Group discovery reads the serialization index with the TypeScript parser. The parse builders are lifted from
  the Node mion competitor's clone list on the AST, keeping the declarations the used builders reference (imports,
  interfaces, type aliases) and dropping the rest (the `twoPass` helper), so the case list stays single-sourced.
- **One cast helper, the test suites' one** (part 8's), staged into the bench like the harness. Benches use it only at
  setup. The harness and the bench-only fixtures hold no `as any` / `as unknown as` outside it.
- **Typed entries.** Every serialization group is written the way `REALWORLD` is: the case's values at the case's
  type, the encoder and decoder at their own types, functions built once at setup. The harness slots use the
  library's function types. The typed validation shard calls the typed validators only; the baseline lives in its own
  shard. The parse shards follow Blocker 5's decision: samples typed in the fixtures, only invalid ones cast once.
- **Typed validation fixture fix.** The empty branded tag list is built as a typed empty list and brand-cast like the
  other samples, with no `unknown` step (check what scriptc's empty array literal issue needs; if only the helper
  works, it goes through the helper).
- **Harness simplified.** With the baseline in its own shard, the twin helpers stay only if the baseline still needs
  an untyped signature after part 5; otherwise one generic set.

### Stages (each leaves the benches working)

1. **Measure.** Force strict and `--target scriptc` on every shard of the three benches (a local switch, not
   committed), build, and list every finding per shard with `scriptc coverage --explain-dynamic`. Group by cause:
   stage, harness, fixture, generator, scriptc. Write the table in the PR. Expectation after parts 1a to 8: harness
   and stage causes only.
2. **Stage on the AST, one compile mode.** Replace the six text edits (Findings), always pass `--target scriptc`,
   stage the type files unchanged, resolve run-types through its conditions. Results must be the same cases and the
   same statuses as before on a `--no-timing` run.
3. **Serialization strict.** Drop the `<unknown, unknown>` path, the thunk casts and the allow comment; every group
   gets the typed entry and an empty pin. Fix the property-arrow finding (Blocker 3).
4. **Typed validation strict.** Split the baseline shard, pin it with its reason, fix the empty-list cast, run both
   shards natively and on Node, merge their results into the same four result files (columns unchanged unless part 5
   renamed them).
5. **Parse strict**: the parse samples written typed in the fixtures, the invalid ones through the helper at setup
   (Blocker 5).
6. **Contract tests** (Tests), then the full re-run and the pages (Docs).

## Tests

All in the devtools package's bench contract tests (Vitest), plus the bench lane:

- Every shard the stage writes is built strict: the manifest records, per shard, the build it took and its pin; the
  test fails on a shard with no strict build, and on a non-empty pin without a reason.
- The staged serialization group files hold no `as any`, no `scriptc-allow`, and differ from the source only by
  removed nodes (compare the parsed source minus the stripped cases, thunks and `satisfies` clause against the staged
  file's AST, never as text).
- Group discovery reads the serialization index on the AST: a fixture with a commented-out import or a group name in
  a string is not picked up.
- The parse header lift keeps the builders' declarations and drops unreferenced ones; module paths are rewritten at
  their nodes.
- The end-to-end smoke (one filtered case per bench) still passes, now strict, plus one filtered case of the untyped
  baseline shard showing its pin, and (Blocker 5) one parse case whose wrong-kind invalid sample is counted as
  rejected at the boundary.
- The shared parse fixtures typecheck with their typed samples in every competitor lane (zod, typebox, ajv, typia).
- Filtered and full runs compile with the same flags (one compile mode).
- The bench lane (`bench` label) green for `mion-scriptc`; the Node competitor lanes unchanged.

## Docs

- `container/website/content/03.benchmarks/03.runtypes/08.scriptc.md`: the build line says
  `scriptc build --strict --tier static-only`; the parse sentence of Blocker 5; any nested / flat gap flagged as a
  finding (9b); charts refreshed by the re-run.
- `09.typed-validation.md`: the baseline is the untyped input path, in its own strict build with its one pinned
  dynamic conversion; wording follows what part 5 left of `typedInput` (part 5 edits this page's option text first).
- `06.parse.md`: the `mion (scriptc · parse · clone)` sentence says it is the strict native build; Blocker 5's
  sentence on invalid samples rejected at the boundary.
- `05.json-round-trip.md`: `scriptc (clone)` is the strict native build.
- `container/website/content/02.runtypes/02.guide/06.native-scriptc.md`, existing section "Native Fast Path": the
  sentence part 8 writes about tests running strict also names the benchmarks. The limits table is not this part's
  (part 8 updates it from the test lanes, part 10 lists the gotchas).
- Numbers: the pages show deploy-measured data; the PR posts the `bench-report` comparison.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

None: no new runtime behaviour. The benches already check correctness before timing (valid samples round trip or
decode, invalid samples rejected, `verifyDecoded`), which is the oracle that a strict build did not change results.

## Out of scope

- Typing the serialization suite fixtures and the cast helper itself: part 8 (Blocker 1 takes only leftovers).
- The input type of generated functions and what `typedInput` becomes: part 5 (this part follows it).
- The scriptc guide page's limits table and gotchas: part 8 and part 10.
- The scriptc-free competitor lanes and the playground's own run-types staging: nobody (unchanged).
- Benchmarking `compact` on scriptc: nobody (the benches time clone, as before). `strategy: 'mutate'` cannot be built
  under target scriptc at all (owner, 2026-12-25), so the stage's stripping of the mutate thunks becomes required, not
  just a saving: a kept mutate thunk fails the compile with the mutate refusal.
- Filing scriptc bugs upstream: the flat upstream bug reports todo (this part adds registry entries and repros only).

## Limits

- The typed validation untyped baseline stays on the dynamic tier by design of its subject, pinned; its numbers show
  the cost of untyped input, not a gap.
- The `Temporal` parse case stays "not supported" on scriptc 0.5.1 (no built-in), and `URL` too if it does not build
  (Blocker 7); they get the slower result in the geometric mean, as the scriptc page already says.
- Cases the fixtures mark as a scriptc skip, and roots the user typed `any` / `unknown`, stay out of the native
  columns.
- Under Blocker 5's decision, scriptc's invalid parse timing covers only invalid samples that fit the input layout;
  the rest are rejected before the parser, reported per case.
- A nested / flat pair can still miss the 3x bar once all code is proven typed: flagged as a finding, not fixed here
  (owner, 2026-12-25).

## Done when

- Every bench shard (serialization, parse, typed validation) builds with `--target scriptc` +
  `--strict --tier static-only`, pins empty except the untyped baseline shard and registry-listed scriptc bugs, each
  with its reason; the `REALWORLD` pin is gone.
- No `as any` / `as unknown as` cast in the bench fixtures, entries or harness outside the one helper; no
  `scriptc-allow` comment; no text or regex edit of source in the stage.
- The stage tsconfig resolves run-types through `customConditions: ['scriptc']` (or the PR shows why the scriptc side
  cannot, Blocker 6).
- Serialization, parse and typed validation benchmarks re-run (`bench-report`): each nested / flat pair reported
  against the 3x bar relative to Node. Checked per pair, scriptc ops/s ÷ Node ops/s of the flat case divided by the
  same ratio of the nested case stays under 3: serialization `REALWORLD.user` vs `REALWORLD.order`, parse
  `OBJECTS.simple` vs `OBJECTS.nested` and `REALWORLD.user` vs `REALWORLD.order`, typed validation `user_profile` vs
  `nested_order`, plus the large objects group against the flat atomic cases. Numbers and the table reported in the PR
  for every pair. A pair that misses is first chased to an untyped intermediate operation in the generated code and
  fixed; if all code is proven typed (the explain output in the PR), the gap is flagged in the PR and on the page as a
  finding and the PR merges (owner, 2026-12-25). Superseded: "the PR stops and reports to the owner". No pin or skip
  is added for it.
- The four benchmark pages and the guide sentence updated; CI green, the `bench` lane included.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
