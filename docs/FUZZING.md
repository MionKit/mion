# Fuzzing & hardening

Autonomous, reproducible fuzzing of the runtime validation and JSON round trip
functions. The harness reuses the reflection graph the library already builds:
because every `RunType` is walkable at runtime, the same visitor (giant switch) design as
the mock walker drives both _valid_ and _invalid_ data generation, and a small
oracle layer decides when a function misbehaves.

> Status: **Phase 1 (data fuzzing) AND Phase 2 (random type generation)
> implemented.** Phase 1 fuzzes values against a fixed set of types; Phase 2
> fuzzes the types themselves. See [Phase 2](#phase-2--random-typescript-type-generation-implemented).

## Why it exists

The validate/serialize functions are exercised by ~3k example-based suite
tests, but those use small, hand-written values. Fuzzing feeds _thousands_ of
randomized values per type into every function and checks invariants that must
hold for **all** inputs. The first run already found and fixed a real bug — see
[Findings](#findings).

## Layout

All under [`packages/run-types/test/fuzz/`](../packages/run-types/test/fuzz/):

| File | Role |
| ---- | ---- |
| `core/seededRng.ts` | Deterministic PRNG (`mulberry32`) + `withSeededRandom(seed, fn)` — scopes a seeded `Math.random` so a whole run replays from one number. |
| `core/typeGen.ts` | The third generator (after the mock and invalid-value visitors): seeded random types across the WIDEST space (classes, functions, symbols, index sigs, labeled tuples, native builtins, intersections, circular interfaces, any/unknown/never/void, format leaves) + named decls + a renderer to `.ts`. |
| `core/runTypeGen.ts` | Seeded generator of `RunType` graphs directly, for the offline lanes that need a schema without compiling a type. |
| `core/runTypeNodes.ts` | RunType node helpers the oracles share: `unwrap`, `isRestMember`, `isOpaqueValueType`, `hasIndexSignature`, `FUNCTION_LIKE_KINDS`. |
| `core/soakBudget.ts` | `laneBudget` (a lane's round count or soak wall clock), the soak clock that never starts an iteration the remaining budget cannot pay for, and each budgeted test's vitest timeout. |
| `value/invalidValue.ts` | The metamorphic visitor, `invalidValueVisitor`: the inverse of `mockType.ts`. Per-kind wrong-value generation + the tandem tree walk that corrupts one provably-invalid position. |
| `value/shapeValue.ts` | Type→value: a conforming value for the serialisable subset, a strict `valueOracleSafe` gate, and a sound one-position corruption (mirrors invalidValue.ts's contract). |
| `value/fuzzOracle.ts` | The value oracle layer: the `FuzzTarget` shape and the O1–O7 / O12 checks. (The TR1–TR4 resolver/emit checks live in `type/typeFuzzRunner.ts`; this file only declares their ids.) |
| `value/fuzzRunner.ts` | The Phase-1 driver: `runFuzz` (fixed iterations) and `runFuzzForDuration` (autonomous soak). Type-blind junk generator. |
| `value/fuzz.integration.test.ts` | Phase-1 end-to-end sweep over REAL compiled functions (needs the plugin + binary). |
| `type/typeFuzzHarness.ts` | Drives generated source through the resolver (`go-daemon --sources ops`) → entry modules → REAL runtime factories; records diagnostics + per-factory wire outcome. Owns `SRC_OVERLAY` — the real `src/` tree handed to the resolver's virtual filesystem so fixtures import the shipped declarations instead of stand-ins (a workaround for the virtual FS, not a mechanism). |
| `type/typeFuzzRunner.ts` | The Phase-2 driver: `runTypeFuzz` / `runTypeFuzzForDuration` — owns the resolver (restarts it on a hang), Tier-A (resolver/emit) on every type + Tier-B (value/robustness) per type. Hosts TR1–TR4 and the non-data O10 / O12 / O14 checks. |
| `type/typeFuzz.integration.test.ts` | Phase-2 end-to-end sweep over generated TYPES, values from `shapeValue.ts` (needs the binary). |
| `type/nonDataTypeFuzz.integration.test.ts` | The DataOnly non-data lane: same driver, values from the REAL `createMockDataFn`, serialize-or-fail contract. |
| `type/mockSeedFuzz.ts`, `type/tsValidate.ts` | The mock-determinism driver, and the in-process TypeScript validity gate that filters false positives on non-compilable generated types. |
| `type/*.smoke.test.ts`, `type/bugReprosValidTs.test.ts` | Pinned minimal repros for findings already fixed. |
| `convert/convertRoundtrip.ts` + `convertFuzz.integration.test.ts` | The convert roundtrip lane — the FE, real-CLI twin of the Go atom sweep, run over the FULL generated type space (`CONVERT_GEN_OPTIONS` = the wild space + `structuralFormats`). Each iteration renders a declarations file with `getRunTypeId` probes (both call shapes for the root, asserted id-equal every draw), spawns the real `mion convert` binary over a real temp project (the shipped dist package on disk), walks TWO independently randomized form chains (builders middles closed by the type form), asserts every declaration's id after EVERY leg via the resolver's go-daemon ops, requires the two chains' final type forms to be BYTE-EQUAL, and re-converts that fixpoint once more asserting a byte no-op (C5 at the CLI level) — the canonical-fixpoint oracle that caught the path-dependent union order, dropped user import bindings, preset-vs-params id splits, and the RT.circular payload loss. Designed loud refusals reroll or count against a ceiling (`EXPECTED_REFUSALS`) so the allowlist can never swallow the lane. |
| `roundtrip/roundtripOracle.ts` + `roundtripRunner.ts` | The all-strategy round-trip lane (`RT-*` oracles): every codec strategy for one generated serialisable type. |
| `cloning/referenceClone.ts` | The clone ORACLE MODEL — a naive reference interpreter of `createRemoveUnknownKeysFn<T>` over the reflected RunType graph; what the compiled clone is compared against (O15). |
| `cloning/extrasValue.ts` | The extras mutator — injects undeclared `__fz_extra_<n>` keys at provably-sound plain-object positions (validate stays true, a correct clone must strip them). Same one-directional soundness contract as `invalidValue.ts`. |
| `cloning/cloneOracle.ts` | The cloning oracle layer: `CloneFuzzTarget` + the O15–O17 checks, a local Temporal-aware `deepEqual`, and the shared-mutable-reference walker. |
| `cloning/cloneFuzzRunner.ts` | The cloning driver: `runCloneFuzz` / `runCloneFuzzForDuration` — valid / extras / junk streams per seed. |
| `cloning/cloneFuzz.integration.test.ts` | The cloning end-to-end sweep over REAL compiled `createRemoveUnknownKeysFn` factories, plus the unknown-keys-object-union throw-corpus and the cyclic-value pin. |
| `**/*.unit.test.ts` | Offline unit tests (no Go binary) over hand-built `RunType` graphs + the generator / value / budget layers. |

## Data generation — three streams

Everything draws from a seeded `Math.random`, so each iteration is reproducible
from its `seed`.

1. **Valid** — `createMockDataFn<T>()`. Valid by construction; the strong oracles
   expect acceptance / round-trip equality.
2. **Invalid** — `mutateToInvalid(schema, validMock)`. Takes a valid mock and
   corrupts exactly one position to a wrong type. Invalid by construction; the
   oracle expects rejection.
3. **Junk** — `randomJunk()`. Type-blind random values (bounded depth, acyclic).
   Validity is unknown, so only the robustness/consistency oracles apply.

### The invalid-value visitor (`invalidValueVisitor`)

Mirrors `mockVisitor` in `mockType.ts`: one `case` per `RunTypeKind`. What counts
as "wrong" depends entirely on the node, so each case returns a value of a
**disjoint** type (a `'123'` string for `number` probes loose coercion) plus a
`proven` flag.

`proven` is `false` exactly where a value _can't_ be shown invalid in isolation:
`any` / `unknown` (accept everything) and bare `union` (a sibling branch may
re-accept). Those are never used as corruption sites.

### Soundness contract (one-directional)

> When `mutateToInvalid` returns a value, `validate<T>` on it MUST be `false`.

The tandem walker is deliberately conservative — it never descends through
`union`, `any`, `unknown`, index signatures, or Map/Set internals, where a
sibling or catch-all could re-accept the corruption. A false **negative**
(returning `null` when a deeper mutation was possible) only costs coverage; a
false **positive** would produce a spurious oracle failure. Same shape as the
noop-predicate contract in the serializer.

## The oracle layer

Fuzzing is only as good as its oracle. We derive invariants from properties the
library must uphold, never from hand-written expected outputs:

| Id     | Class       | Invariant                                                     |
| ------ | ----------- | ------------------------------------------------------------- |
| **O1** | strong      | `validate(mock)` is `true`                                    |
| **O2** | strong      | `validate(corrupted-mock)` is `false`                         |
| **O3** | robustness  | `validate(anything)` returns a boolean, never throws          |
| **O4** | consistency | `validate(x)` ⇔ `getValidationErrors(x).length === 0`         |
| **O5** | strong      | JSON wire is stable: `encode(decode(encode v)) === encode(v)` |
| **O7** | robustness  | `encode(valid)` does not throw and yields a wire value        |
| **O10** | consistency | a type whose encoders ALL `alwaysThrow` carries an Error-severity diagnostic (fail ⇒ error) |
| **O12** | consistency | the clone and compact wires agree on the value: `jsonEncode(compactDecode(compactEncode v))` equals `jsonEncode(v)` |
| **O14** | consistency | the clone and compact encoders agree on serialize-vs-`alwaysThrow` — the rule is the same for every strategy |
| **O15** | strong      | `clone(v)` deep-equals `referenceClone(schema, v)`           |
| **O16** | strong      | clone never mutates its input, shares no mutable reference with it, and keeps the root prototype |
| **O17** | consistency | `validate(clone(v))` is true, `clone∘clone` is stable, and extras-injected inputs come out `hasUnknownKeys`-clean |

O10 / O12 / O14 are the non-data lane's additions
([`type/typeFuzzRunner.ts`](../packages/run-types/test/fuzz/type/typeFuzzRunner.ts)),
where values come from the REAL `createMockDataFn` and the serialize-vs-fail
tier is read off the ACTUAL encoder behaviour.

One more lane carries its own catalogue, on the same principle:

| Ids | Lane | Where |
| --- | --- | --- |
| **RT-VALIDATE / RT-AGREE / RT-STABLE / RT-FAILAGREE / RT-NATIVE / RT-THROW** | all-strategy round-trip: every codec strategy for one generated type agrees | [`roundtrip/roundtripOracle.ts`](../packages/run-types/test/fuzz/roundtrip/roundtripOracle.ts) |

O5 compares the **wire image** (`encode∘decode∘encode === encode`) rather than
value equality, which sidesteps the optional-`undefined`-key vs dropped-key
mismatch the mock produces. O4 is a cheap, powerful cross-check: the two
validation functions disagreeing is almost always a bug.

### The cloning oracles — a reference interpreter as the model

`createRemoveUnknownKeysFn<T>()` has no wire to round-trip, so its strong oracle
is a **model**: [`cloning/referenceClone.ts`](../packages/run-types/test/fuzz/cloning/referenceClone.ts)
is a naive, obviously-correct interpreter of the clone contract over the same
reflected RunType graph the mock walker reads — declared members rebuild,
undeclared keys drop, opaque values (functions, symbols, promises,
non-serializable handles) pass by reference, Date/RegExp/Map/Set/Temporal
re-materialize, class instances keep their prototype. O15 asserts the
compiled clone and the interpreter agree on every conforming value; when they
diverge, one of them is wrong and the interpreter is short enough to eyeball.

The value streams add a fourth flavour next to valid/invalid/junk: the
**extras** stream ([`cloning/extrasValue.ts`](../packages/run-types/test/fuzz/cloning/extrasValue.ts))
deep-copies a valid mock and injects `__fz_extra_<n>` keys at plain-object
positions where the injection provably keeps `validate` true AND a correct
clone must strip it — the same conservative, one-directional soundness
contract as `mutateToInvalid` (the walker never descends unions, Map/Set
internals, or index-signature objects). O17 then checks the clone comes out
`hasUnknownKeys`-clean.

Two contract edges ride along as pinned tests rather than fuzz streams:
object-bearing unions are a **throw-corpus** (the factory must be a unknown-keys-object-union
alwaysThrow — there is no sound way to pick which declared shape to rebuild),
and a cyclic VALUE is pinned to its accepted failure mode (RangeError stack
overflow — values are trees by contract; there is deliberately no cycle
detection). Circular TYPES fuzz normally with tree-shaped mock values. The
one corpus exclusion is template-literal-keyed index signatures: the compiled
sig arm gates keys behind the pattern regex, which the reference interpreter
does not model yet — teaching it the same regex builder is the natural
follow-up.

## Running

All suites run through the internal CLI: `pnpm miondevx core fuzz <lane…>
[--quick|--soak]`. It builds the binary + plugin first and sets each lane's
`MION_FUZZ_*` env for you from the `FUZZ` registry in
[scripts/miondevx.mjs](../scripts/miondevx.mjs), which is the single source of truth for the
lane list and every budget. Lanes: `unit | value | types | nondata | roundtrip |
jsonsize | typedemit | cloning | elision | sidecar | patterngen | convert |
convertcli | apiids | apitypes | drizzletypes | all`, plus the `sec*` security
lanes.

Name several lanes in one invocation (`pnpm miondevx core fuzz types value --quick`)
to pay vitest's startup once. See the scheduling rule below before doing that.

### Budget tiers

Every lane runs at one of three budgets:

| Tier | Set by | Where it runs | Rough size |
| --- | --- | --- | --- |
| default | nothing — the value baked into each test | `pnpm test`, `go test ./pkg/...` | a handful of iterations: proof the harness runs, not coverage |
| quick | `--quick` | **every PR and main push**, in ci.yml | a fixed count per lane, sized to what fit in 10 s on a CI runner |
| soak | `--soak` | release-gate.yml, and on demand via fuzz-soak.yml | one runner per lane under a 45-min cap; ~96 runner-minutes for a full round |

Giving a lane a `soak` block in the registry IS the opt-in to the release tier:
a soak budget is a real wall-clock commitment, but once made, both soak
workflows pick the lane up automatically (they derive their matrices from
`pnpm miondevx core fuzz-lanes`).

### Scheduling: counts vs wall clocks

The quick tier (PR and main) is ALWAYS a count: same seed + same count = same
result on any runner.

- **Per-lane counts**: `MION_FUZZ_<LANE>_ROUNDS` sets the round count of the
  budgeted test in value, types, nondata, roundtrip, cloning, elision, jsonsize,
  typedemit and the `sec*` lanes. A count run is the first N rounds of a soak on
  the same seed.
- **`MION_FUZZ_ITER`** sets the fixed count of convert, convertcli, apiids,
  apitypes and drizzletypes.
- **Resolver compiles**: a soak flags a compile slower than 10 s; a count run
  only guards against a hang (240 s) and then fails with the seed, never skips
  the type.

Only a `--soak` run is time-boxed (`MION_FUZZ_*_SOAK_MS`). CPU contention
silently gives it LESS coverage in the same time, so two soaks must never run at
once. `miondevx` runs a multi-lane `--soak` one file at a time
(`--no-file-parallelism`) and says so; the soak workflows give every lane its own
runner.

A soak asserts no coverage floor that depends on how much fit in its time.

Note that `MION_FUZZ_ITER` drives BOTH convert lanes, so exporting it in a shell
widens the two at once; asking one invocation for different budgets on both
(`fuzz convert convertcli --quick`) is a hard error rather than a silent pick.

The `convert` suite is the format-conversion sweep and lives Go-side
(`ts-go-runtypes/pkg/convert/fuzz_atoms_test.go`, where the printers
live): each iteration generates a random declaration file (atoms, literals,
formats, containers, functions — named and optional-param arms — labeled and
unlabeled tuples, Temporal leaves nested anywhere (all 8 unbranded
`Temporal.*` types plus branded `TFT.*` bound forms over the 6 orderable
families, riding the shared ambient), brands, readonly members, self-cycles,
mutual cycles, cross-declaration references),
converts it type → builders → type, and asserts per leg that
conversion is total (C1), every declaration keeps its structural id (C2),
the chain converges (C4), re-conversion is a byte no-op (C5) and the
canonical reflection graph loses no information the id ignores (C6). `MION_FUZZ_SEED` replays a failure;
`MION_FUZZ_ITER` (the `--soak` knob) widens the sweep.

The `convertcli` suite is its FE twin (`convert/` in the fuzz tree, see the
layout table): the same C2 oracle per leg but through the REAL CLI binary over
a real on-disk project, the full `typeGen` space instead of the atom grammar,
RANDOMIZED chains instead of the fixed one, and the byte-equal type-form
fixpoint across two independent chains as the convergence oracle. Same knobs:
`MION_FUZZ_SEED` replays, `MION_FUZZ_ITER` widens.

Its fixtures also carry marker CALL SITES in all three shapes: one naming its
type, one reflecting a runtime value (both must survive every leg untouched) and
one writing its type INLINE, which every leg rewrites into that form's value
spelling and back. The inline probe is the only one exercising call-site
conversion — the other two exercise the paths that skip it.

Every lane also runs under the ordinary test commands — `go test
./pkg/...` picks up the Go `convert` sweep, `vitest run test/fuzz` picks up
the rest — at its DEFAULT budget. `miondevx core fuzz` is the tier / replay front
door over those same commands, not a gate.

Every lane runs on EVERY PR and main push at its quick budget, in
[ci.yml](../.github/workflows/ci.yml): the `MION_FUZZ_ITER` lanes in the
`js fuzz sweep` job, the per-lane counts in the `js fuzz lanes` job, and the Go
sweeps widen via `MION_FUZZ_ITER`. Seeds stay
version-derived there (no `MION_FUZZ_SEED`), so a red lane belongs to that PR and
replays locally with the command the failing step names. The point is that a
finding lands while the change that caused it is still in review, instead of
arriving at the next release with its cause long out of context.

The soak budgets run in CI in the `fuzz-soak` job of
[release-gate.yml](../.github/workflows/release-gate.yml): one runner per lane,
on release PRs, on the push to `prod`, and on demand with `gh workflow run
release-gate.yml --ref <branch>`. Each lane is seeded from the run id and the
seed is echoed, so a CI finding replays verbatim with `MION_FUZZ_SEED=<printed>
pnpm miondevx core fuzz <lane> --soak`. A round can also be run off the release path
with [fuzz-soak.yml](../.github/workflows/fuzz-soak.yml) (`gh workflow run
fuzz-soak.yml -f lane=<lane|all>`), so findings get drained between releases
rather than piling up against one.

A `--soak` run is bounded by its own wall clock: the runner refuses to start an
iteration the remaining budget cannot pay for
([`core/soakBudget.ts`](../packages/run-types/test/fuzz/core/soakBudget.ts)).
Every budgeted test takes its vitest timeout from `budgetTestTimeout(budget)` in
the same module; a count run gets a fixed hang guard, never a time assertion. Before that, the runners only bounded when an iteration could
START, so a compile-bound lane overshot its budget and vitest reported a CLEAN
soak as a timeout failure.

```bash
# offline unit tests — pure logic, no Go binary needed
pnpm miondevx core fuzz unit

# EVERY lane at its default budget: the whole fuzz tree, both sidecar lanes
# and both Go sweeps (builds binary + plugin first)
pnpm miondevx core fuzz all

# what the CI `js fuzz lanes` job runs: every per-lane count
pnpm miondevx core fuzz cloning elision jsonsize nondata roundtrip secformat secgen sechttp secjson typedemit types value --quick

# autonomous soak: fuzz for 60s, log every finding (set MION_FUZZ_SEED to replay)
pnpm miondevx core fuzz value --soak

# Phase 2 — generate random TYPES and sweep both oracle tiers (builds binary first)
pnpm miondevx core fuzz types

# Phase 2 autonomous soak (set MION_FUZZ_SEED to replay)
pnpm miondevx core fuzz types --soak
```

Reproducing a reported violation: every `Violation` carries the `seed` that
produced it. `withSeededRandom(seed, …)` (or `runFuzz(targets, {seed})`) replays
the exact same data.

Adding a target: in `value/fuzz.integration.test.ts`, build a concretely-typed
`const schema = RT.…` and wire the `createX(schema)` factories into a
`FuzzTarget`. The plugin resolves each `createX` **statically from its argument
type**, so the schema must be a concrete `const` — never a generic `RunType`
parameter passed through a helper (that injects the `unknown` runtype). The
cloning corpus shows the other supported spelling: a type argument
(`createRemoveUnknownKeysFn<T>()` + `getRunType<T>()`), which needs no `const` at
all and is the more common form now.

## Findings

- **Negated pattern-formats mocked unsoundly** (fixed). The mock walker's
  negation rejection sampling tested `url` / `domain` with a loose stand-in
  instead of their params, so `new URL()` rejected the relative references
  `UriReference` / `IriReference` exist to accept and the loose domain test
  demanded a dot a single-label `Hostname` does not have — an UNDER-match, the
  one direction that ships a value `validate` rejects. Pattern-bearing named
  formats now test their params, which is exactly what they compile to. Pinned
  by `test/features/negatedFormatMockSoundness.test.ts`.

Findings are fixed by the session that finds them and pinned by a regression
test. Anything that genuinely cannot land inline gets a [`docs/todos/`](todos/)
spec, which is work still owed rather than a parking space.

## Phase 2 — random TypeScript type generation (implemented)

Phase 1 fuzzes _values_ against a fixed set of types. Phase 2 fuzzes the _types_
themselves: it generates random but valid TypeScript source (type declarations + `createX<T>()` call
sites) with the third generator, runs the whole pipeline
(Go resolver → plugin → runtime), and checks both the resolver/emit behaviour
and the same value oracles, catching resolver/emitter bugs hand-written fixtures
miss.

### The third generator: the widest space we can throw

[`typeGen.ts`](../packages/run-types/test/fuzz/core/typeGen.ts) generates a
`GeneratedType` = `{decls, root}` (named declarations + a root type) seeded from
`Math.random`, then renders it to real `.ts`. The point is to stress the
pipeline with **arbitrary weird types**, not just clean DTOs:

- scalars + literals + `Date` / `RegExp` / `bigint`,
- arrays, tuples, objects (optional / `readonly` / **method** / non-identifier
  keys), **index signatures** + `Record<…>`, unions, **intersections**,
- native builtins **`Map`** / **`Set`** / **`Promise`**,
- non-serialisable kinds — **`function`**, **`symbol`**, **`any`** / `unknown` /
  `never` / `void` / `undefined`,
- named declarations — **`interface`** (incl. **recursive / circular**),
  **`declare class`** (with methods), **`enum`** (string- or auto-numbered).

Whether a type is serialisable is **not** a generation concern: the generator
emits anything that type-checks, and the oracle tier is chosen per type at run
time. The behaviour the fuzzer asserts is the **documented contract** — a
non-serialisable type is _supposed_ to emit Error-severity diagnostics and
degrade its factories to `alwaysThrow`; that's the contract working, not a bug.

### Two oracle tiers, chosen from the resolver's own signals

[`typeFuzzRunner.ts`](../packages/run-types/test/fuzz/type/typeFuzzRunner.ts)
checks, per generated type:

| Tier  | Id      | Applies to       | Invariant                                                                                                                 |
| ----- | ------- | ---------------- | ------------------------------------------------------------------------------------------------------------------------- |
| **A** | **TR1** | every type       | resolver doesn't crash / hang (a per-type timeout restarts a wedged resolver and flags it)                                |
| **A** | **TR2** | every type       | every `createX<T>()` resolved to a site (6 fn + 1 reflection)                                                             |
| **A** | **TR3** | every type       | every emitted module is valid JS (evaluates) + the reflection graph knots (no dangling ref)                               |
| **A** | **TR4** | every type       | each factory either wires OR throws a **controlled** `[CODE]` alwaysThrow (an _uncontrolled_ wire failure is the bug)     |
| **B** | O1–O7   | serialisable     | the Phase-1 value oracles hold (valid accepted, corruption rejected, JSON wire-stable, junk total)                        |
| **B** | O3/O4'  | non-serialisable | robustness probe: `validate` / `getValidationErrors` return sanely or throw an **Error** — never a non-Error, never crash |
| **B** | O7/O10/O12/O14 | non-data lane | the DataOnly serialize-or-fail contract (see below) |

Tier A (every type) catches resolver panics, hangs, malformed emit (invalid JS),
and dangling refs — the highest-value bugs. Tier B routes by a strict
`valueOracleSafe` gate: types whose value-generation provably matches the
validator get the full strong oracles (reusing the Phase-1 `fuzzOracle.ts` checks
verbatim); everything else gets the robustness probe. The value streams come
straight from the abstract type (`validValue` / `corruptValue` in
[`shapeValue.ts`](../packages/run-types/test/fuzz/value/shapeValue.ts)), so no
dependency on `createMockDataFn`.

That holds for the WILD lane (`valueSource: 'shape'`, the default). The DataOnly
non-data lane sets `valueSource: 'mock'` and draws from the REAL
`createMockDataFn` with `nonDataTypes` on instead — and there the
serialize-vs-fail tier is read from the ACTUAL encoder behaviour, not from the
resolver's diagnostics: the resolver over-reports Error severity for
non-serialisable positions inside DROPPED subtrees, so a type can carry an Error
and still serialize. The encoder either works or `alwaysThrow`s; that is the
ground truth O10 / O14 are checked against.

The fixture's first reflection site is `createMockDataFn<T>()`, so the build also
serves the generated mock function of a type that has one. Both lanes compare that
function with the mock walker, draw by draw (**GM2**), and the non-data lane checks
that the drawn mock ran it (**GM1**). Every type's `invalid: true` mocks must fail its own
validator and repeat for one seed (**GM4**). A floor on both counts (`GENERATED_MOCK_FLOOR`)
fails a run where the generated functions went missing.

The harness ([`typeFuzzHarness.ts`](../packages/run-types/test/fuzz/type/typeFuzzHarness.ts))
reuses the vite-plugin test helpers
([`helpers/inline.ts`](../packages/devtools/test/helpers/inline.ts)):
render the fixture → `go-daemon --sources ops` `ResolverClient.setSources` (atop
`MARKER_PACKAGE_OVERLAY` — the REAL `@mionjs/run-types` package.json + dist
.d.ts tree served as virtual node_modules, so the marker module resolves the
way a consumer install does) →
`scanFiles` → `evalEntryModules` executes the emitted virtual modules into their
tuples → each fn tuple is passed as the injected id to the REAL factory
(`createValidateFn(undefined, undefined, tuple)` → `initFromTuple` links the whole
dependency closure into the live `rtUtils`, exactly as a rewritten call site
would). Each iteration seeds the type AND its value stream from one number, so a
reported violation replays exactly.

### Known limitations

- **Recursive types run Tier A only** (in the type lanes — the cloning lane DOES
  fuzz circular types end-to-end with tree-shaped mock values, see above).** The in-process `evalEntryModules` linker
  can't materialise a cyclic function graph the way Vite's real module graph
  does (it recurses depth-first and overflows), so recursive types are policed
  by the resolver/emit oracles (TR1–TR3) and **not** executed in-process — their
  runtime is covered by the real
  [`serialization/CircularRefs.test.ts`](../packages/run-types/test/suites/serialization/CircularRefs.test.ts)
  suite.
- **The strong value oracles cover a conservative subset.** `valueOracleSafe`
  deliberately excludes `any` / `unknown`, primitive-bearing intersections
  (which collapse to a branded primitive), class refs, and anything else whose
  value-gen can't provably match the validator — those are robustness-probed
  instead. Widening the subset means teaching `shapeValue.ts` the exact
  validator semantics for each kind.
- The live `rtUtils` registry accumulates across a long soak (every distinct
  type registers its closure once). Per-iteration cost stays stationary now
  that `findRTForType` is memoized (it used to scan the whole registry once
  per format-annotated mock node, which turned one iteration into 300+
  seconds), and every soak
  fails loudly with a replayable round if a future iteration exceeds
  `SOAK_ITERATION_CEILING_MS`.
- Not yet generated: generics / conditional / mapped types, template-literal
  types, and Temporal members (their VALUES need the runtime Temporal object,
  which the value lanes cannot assume — the Go-side convert sweep covers
  Temporal types instead). Each is a natural new arm of `typeGen.ts`. (Branded `TypeFormat`
  primitives ARE generated now — the `FormatLeafName` roster in every lane's
  leaf pool, plus the structural decorations behind
  `GenOptions.structuralFormats`, which only the convert lane turns on.)
