# Validation benchmarks — per-competitor isolated builds (podman)

Compares **RunTypes** validators against **zod**, **typebox**, **ajv**
and **typia**, over the **full** `validation` + `format-validation` + `realworld`
suites (the exact cases the package tests itself with, plus a
real-world DTO group). All heavy tooling (the validator libraries, vite, typia's
tsgo transform) lives **only inside a podman image** — the host never installs it.

## Architecture — every competitor is its own isolated build

Each competitor is a **standalone pnpm project**: its own `package.json` (under
[`_deps/competitors/<name>/`](_deps/competitors/)) → its own `node_modules`, with
its source under [`competitors/<name>/`](competitors/), its own build and its own
`dist/run.mjs`, run as its own process
writing `results/<name>.json`. [`aggregate.mjs`](aggregate.mjs) then
joins those per-competitor results by case key into one comparison table.

```
competitors/<name>/  cases.ts ── (the validators) ─┐
shared/cases/    ────  the shared cases (samples + metadata, ZERO library deps)
shared/harness/  ────  runCompetitor() + writeResult()  ──> results/<name>.json
                                                             aggregate.mjs ──> table
```

This isolation is the whole point:

- **One competitor can never break another.** typia's heavier / more fragile
  tree (its tsgo transform: `ttsc` + `@ttsc/unplugin` + `@typescript/native-preview`)
  installs into *its own* `node_modules`; a fresh, supply-chain-blocked, or broken
  dep there can't abort zod/typebox/ajv/ts-go. Each competitor installs in its own
  `Containerfile` layer with its own pnpm store cache.
- **RunTypes is just another competitor.** Its `cases.ts` is a
  `CompetitorCases` map like everyone else's; the runner has no ts-go branch. The
  only thing special about it is *build* mechanics — its validators are generated
  at build time by `@mionjs/devtools` spawning the **Go binary**, so that
  binary + the first-party packages are bind-mounted into its `node_modules` at run
  time (see [`scripts/website/bench-data/bench.mjs`](../../scripts/website/bench-data/bench.mjs) `mount_args`).

## Totality — a validator **or** an explicit not-supported, for every case

The shared cases (`shared/cases`) carry only **samples + metadata** — no library
imports. Each competitor's [`cases.ts`](competitors/zod/cases.ts) is a **total**
`Record<CaseKey, CaseEntry>`: every case key maps either to a lazy validator
builder `() => (v) => boolean` **or** to the `NOT_SUPPORTED` sentinel. The
`CaseKey` union is derived from the suite objects
([`shared/cases/index.ts`](shared/cases/index.ts)), so a competitor that omits a
case does not compile — that is the "function or explicit not-supported, for
every case" guarantee.

**That guarantee is enforced by `pnpm miondevx bench typecheck`, not by the type
annotation on its own.** The competitor builds are `vite build` / esbuild, which
strip types without checking them, so for a long time nothing ever compiled these
files and a dropped key was a silently absent column rather than an error (it
happened: the whole `CIRCULAR_REFS` group went missing from
`competitors/mion/schemaCases.ts`). The verb runs each competitor's
`tsconfig.json` through the compiler in its own baked `node_modules` inside the
image, and CI runs it on every PR that touches `container/**` or `scripts/**`.
`shared/` is checked along with them: every competitor project `include`s
`../../shared`. If you add a first-party file to a competitor dir, add it to that
project's `include` too — the gate only covers what the project compiles.

The runner ([`shared/harness/runner.ts`](shared/harness/runner.ts)) builds each
validator, then checks correctness against the case's valid/invalid samples and
measures throughput. A builder that **throws** is a hard `errored` (a broken
plugin rewrite for ts-go, a broken schema for the rest) — surfaced loudly, never
hidden as not-supported.

Not-supported is rare: every competitor runs 263 or more of the 272 cases. What is left is the
cases mion itself refuses as non-data (a bare `symbol`, a `RegExp`, a `Promise`, a function root, …:
`factoryThrows` in the shared case) and two cases with no samples. Where a library has no dedicated
feature, its entry uses a leaf custom check doing the same work (see
[Fair comparison rules](#fair-comparison-rules)).

## typia — wired via the tsgo transform

typia, like RunTypes, derives validators from TypeScript **types** at
build time, so it is the most apt comparison. This project runs on tsgo
(typescript-go / `@typescript/native-preview`), and typia's tsgo path is the
`samchon/ttsc` toolchain — typia ships a **Go-native transform** that plugs into
`ttsc`. (The older `@ryoppippi/unplugin-typia` is archived and has no tsgo
support.) Because bundlers bypass the `ttsc` CLI, the typia competitor drives the
same transform through `@ttsc/unplugin`'s esbuild adapter and bundles to one
`dist/run.mjs` — see [`competitors/typia/esbuild.config.mjs`](competitors/typia/esbuild.config.mjs)
(it also documents the one esbuild quirk it works around: stripping typia's
`: input is T =>` return-predicate annotations before esbuild parses).

typia's native plugin is compiled ONCE, at image build: the Containerfile warms it
with a trivial probe (the plugin's cache key is the typia + ttsc + Go toolchain
versions, not the caller's types) and bakes the result under
`competitors/typia/node_modules/.cache/ttsc/plugins`, so a bench build reuses it and
never pays the multi-minute compile. The warm is fatal: an image whose typia lane
cannot build is not published. The lane's four pins (`typia`, `ttsc`,
`@ttsc/unplugin`, `typescript`) move together (typia declares the ttsc range it
works with, `@ttsc/unplugin` peers its exact ttsc line, ttsc resolves the
`typescript` package for the native compiler), and the bench workspace refuses
releases younger than 30 days (`minimumReleaseAge` in
[`_deps/pnpm-workspace.yaml`](_deps/pnpm-workspace.yaml)), so bump all four to a
set at least that old.

typia entries copy the per-case literal `T` verbatim from the ts-go competitor
(the type must be written at the `createIs<T>()` call site, like ts-go's
`createValidateFn<T>()`). The plugin entry in
[`competitors/typia/tsconfig.json`](competitors/typia/tsconfig.json) sets `finite: true`, so every
`number` rejects `NaN`/`Infinity` like mion's. Checks typia has no tag for (a valid `Date`, a plain
object, a cycle) are custom tags declared once at the top of
[`competitors/typia/cases.ts`](competitors/typia/cases.ts).

## What runs where

The image is **deps-only**: it bakes per-competitor `node_modules` (from the
manifests in [`_deps/`](_deps/)) and nothing first-party. ALL benchmark source —
the shared suite, every competitor's source files, `typecost/`, `aggregate.mjs` —
is bind-mounted at run time (`scripts/website/bench-data/bench.mjs:mount_args`), so an image is
invalidated only when a dependency manifest changes.

| Inside the image (deps only)                           | Bind-mounted from the repo at run time                     |
| ------------------------------------------------------ | ---------------------------------------------------------- |
| zod · typebox · ajv · typia · vite · esbuild | every competitor's source files + `shared/` + `typecost/` source |
| each competitor's `node_modules` + `package.json`      | `mion-bin/mion` + `packages/*` (ts-go competitor only) |
| typia's compiled ttsc plugin (`node_modules/.cache/ttsc`, warmed at image build) | writable `results/` (so each `<name>.json` survives `--rm`) |

## Usage

From the repo root:

```bash
pnpm miondevx bench prep            # build the Go binaries (host + Linux cross) + first-party JS packages on the host (one-time)
pnpm miondevx bench                 # build + validate + throughput for EVERY competitor + aggregate
pnpm miondevx bench --one zod         # the same for a SINGLE competitor (fastest verification loop)
pnpm miondevx bench typecost        # compile-time: per-competitor TS type-instantiation cost
pnpm miondevx bench serialization   # mion round-trip serialization bench, IN-CONTAINER
pnpm miondevx bench parse           # wire-object parse (decode + validate) bench across mion + competitors
pnpm miondevx bench --website       # ONE command: ALL website benchmark data (validation + parse + typecost + serialization)
pnpm miondevx bench smoke           # quick: build every competitor's dist (no run)
pnpm miondevx bench typecheck       # quickest: compile every competitor project (the totality gate; also what CI runs)
# --- image publishing (maintainer); all delegate to scripts/container/image.mjs ---
pnpm miondevx container build-image     # build the shared website+benchmark image locally
pnpm miondevx container login           # log in to GHCR (needs a PAT; see SETUP.md)
pnpm miondevx container push            # build + push the multi-arch image to GHCR
pnpm miondevx container pull            # pull the published image and tag it locally
```

The benchmarks run in the **single shared image** built from
[`container/website/Containerfile`](../website/Containerfile) (`FROM node:26.15.1-bookworm`): the
website deps live at `/app`, the benchmark deps at `/bench` (`/bench/competitors/<name>`
+ `/bench/typecost`), each its own isolated pnpm project. `scripts/container/image.mjs` owns
the image (build/push/pull) and `scripts/website/bench-data/bench.mjs` delegates to it, then runs
the bench half under `/bench`. Node 26 unflags the global `Temporal` API, so every
timing runs on native Temporal, the same runtime the published library targets, with
**no `temporal-polyfill`**. Override the base with `MION_WEBSITE_BASE_IMAGE` (or
`MION_VALIDATION_BENCH_BASE_IMAGE`, forwarded to the build).

**`bench:serialization`** runs the mion-only round-trip bench
([`scripts/website/bench-data/gen-serialization.mjs`](../../scripts/website/bench-data/gen-serialization.mjs))
**inside** the Node 26 container — previously it ran on the host (wrong Node /
polyfilled Temporal). It reuses the mion competitor context (baked vite +
the bind-mounted marker package, plugin and Go binary) plus a bind-mounted Linux
build of the source-body extractor (`mion-bin/extract-fn-bodies-linux-<arch>`, so no Go
toolchain is needed in-container), and writes `serialization` straight into
`container/website/site-layers/mion-io/public/bench-data`.

Two things this stage needs that the other lanes don't, because it loads the
**marker package's own test program** rather than a competitor project:

- **The repo-root tsconfig is mounted too.** The marker package is bound at
  `<competitor>/node_modules/@mionjs/run-types` — a segment deeper than
  `packages/run-types` sits in the repo — while its `tsconfig.json` extends the
  repo-root one, so `../../tsconfig.json` lands on `node_modules/` and finds
  nothing. `bench.mjs` mounts the real root config at that path (not a copy, so
  it can't drift), and the suite compiles under exactly the options it does on
  the host. If the `extends` chain ever grows a link, that mount stops being
  enough — the contract test walks the chain and says so.
- **`downgradeErrors: '*'`.** `buildStart` scans everything the tsconfig includes,
  alwaysThrow suites included, and those deliberately hold Error-severity types.
  Same opt-out, same reason, as `packages/run-types/vitest.config.ts`: too many
  codes across too many files to name, which is what the wildcard is for.

Both are pinned by `packages/devtools/test/repo-contracts.test.ts`;
each broke a website deploy after landing green in every other lane.

**`bench:website`** is the single command that regenerates **all** benchmark data
the docs site renders — runtime validation + typecost + `capture-env` +
serialization, every measurement taken inside the Node 26 container,
then the `gen-bench-docs` host transform. (Suite-doc panels — schema / generated
code — are a separate `pnpm miondevx website build`.)

The run commands **pull the latest published `ghcr.io/mionkit/tsrt-website:latest`
(the shared image) by default** (cheap no-op when current), falling back to a local
build when the registry is unreachable. Set `MION_VALIDATION_BENCH_USE_LOCAL=1` to build/use a local image
(offline, or to test a dep bump before pushing). typia's native plugin is
pre-compiled into `node_modules/.cache/ttsc` at image build time (baked into the
image), so the bench build reuses it with no runtime compile.

`bench` runs each competitor in its **own `--rm` container** (strongest
isolation), in **interleaved rounds**: every competitor runs once per round before the next
round starts (the start rotates), and each case publishes the **median** of its rounds, with
each round's numbers and their spread kept in `results/<name>.json`. A short slowdown on the
machine then costs one round of one competitor instead of its whole run. `--quick` is one
short round. Then `aggregate.mjs` prints the table + coverage. It exits non-zero if
any competitor has a `fail`/`errored` case, so the run doubles as a cross-library
conformance test. Each run also **publishes** the per-competitor JSON into
`<repo>/.docdata/benchmarks/`. Env knobs: `MION_VALIDATION_BENCH_NO_TIMING=1` (correctness only, fast),
`MION_VALIDATION_BENCH_TIME_MS=50` (per-cell window, per round), `MION_VALIDATION_BENCH_ROUNDS=3`
(or `--rounds <n>`). typia runs **by default**, in
every lane including `--quick`; a typia build that fails FAILS the run like any other
lane. Set `MION_VALIDATION_BENCH_NO_TYPIA=1` to skip it for a shorter local loop.
The typia runtime build caches `dist/` by input and `typia`/`ttsc` version hash; set
`MION_VALIDATION_BENCH_NO_CACHE=1` (or pass `--force` to `esbuild.config.mjs`) to force a rebuild.

## Type-checking cost (`bench:typecost`)

A second, orthogonal axis: how expensive each form is for the **TypeScript
compiler** to type-check. Every schema library that recovers a static type
(`Static<typeof schema>` / `z.infer<typeof schema>`) makes the checker *evaluate*
that type at every use site; a plain `type T = …` definition is essentially free.

[`typecost/typecost.mjs`](typecost/typecost.mjs) assembles, per case, a tiny
self-contained `.ts` probe per **form**, compiles each in isolation through the
TypeScript compiler API, and reads `program.getInstantiationCount()`
(baseline-subtracted, so the number is the marginal cost for that case). Each
probe **assigns a real value** — `const x: <type> = <the case's first valid
sample>` — so TypeScript fully resolves the type **and** structurally checks the
value against it (the cost you pay on every `const x: T = {…}`). Forms, extracted
per-competitor from each competitor's own files:

- **ts-go (type)** — `competitors/mion/cases.ts` `createValidateFn<TYPE>()` type arg.
- **typia** — `competitors/typia/cases.ts` `typia.createIs<TYPE>()` type arg (format suites use typia tag intersections, e.g. `string & tags.MaxLength<5>`).
- **ts-go (builder)** — `competitors/mion/schemaCases.ts` `createValidateFn(EXPR)` arg.
- **zod / typebox** — `competitors/<name>/cases.ts` schema expressions.
- **ajv** — none (JSON Schema has no static type inference).

ts-go(type) and typia are both **pure-type** forms — the cost is just resolving
the literal `T` the developer writes (no schema object, no runtime transform
involved in type-checking). They diverge only where typia expresses a constraint
as a tag intersection rather than a `Format*` brand, and over the differing
subset of cases each supports.

```
ts-go(type)      ~4 instantiations/case     # writing the type is ~free
typebox        ~219 /case
ts-go(builder) ~546 /case
zod            ~619 /case
```
(apples-to-apples averages over the cases all forms support; run `bench:typecost`
for the live typia column.)

i.e. the type-definition form is ~55–155× cheaper for `tsc` to resolve than any
schema→type form — including ts-go's own value-first schema form. Adding a
competitor automatically extends typecost; it is a separate command, never gating
the runtime benches.

**Value forcing vs. broader accepted sets.** Some forms intentionally accept a
wider value set than their *static* type: the serializable-only validate contract
drops a function/method member, so the data sample omits it. For those the
chosen sample need not satisfy `T`, so the probe falls back to **declare-only**
(`let x!: T`) and measures pure type-resolution cost. A genuine type error (a
name the type can't resolve, an excessively-deep instantiation —
e.g. typebox on a circular tuple) still fails and reports `err`, excluded from
totals; the full `err` detail (case · form · first TS message) prints after the
table.

**Inspection knobs.** `MION_VALIDATION_BENCH_CASE=<substr>` restricts **both** the runtime bench
and typecost to cases whose dotted key contains the (case-insensitive) substring —
run **one case across every library** to compare/diagnose it. A filtered run prints
to the console and does **not** rewrite the results JSON (nor aggregate or publish
to `.docdata`), so a per-case iteration loop never clobbers the published full-suite
results. `MION_VALIDATION_BENCH_DUMP=<exact.key>` is typecost-only: it prints the assembled probe
sources for one case and exits. All are forwarded into the container:

```bash
MION_VALIDATION_BENCH_CASE=atomic_union pnpm bench           # runtime throughput, every competitor, one case
MION_VALIDATION_BENCH_CASE=atomic_union pnpm bench:typecost  # type-instantiation cost, every form, one case
MION_VALIDATION_BENCH_DUMP=UNION.atomic_union pnpm bench:typecost
```

After a filtered iteration loop, run the **full** `pnpm bench` / `pnpm
bench:typecost` (no `MION_VALIDATION_BENCH_CASE`) once to refresh the canonical results JSON.

## Compile-time cost (`bench:compiletime`)

A third axis: the build-time cost of the two transform-based libraries — **mion**
and **typia** — measured on **tsgo** (the Go TypeScript both transform on), over the
**whole suite as one file** (one build, not per case), in three tiers:

- **strip** — `tsgo` transpile only, types stripped, NO type-checking. The floor.
- **typecheck** — `tsgo --noEmit`, a full type-check, no transform. A "normal" compile
  that produces no validators.
- **full** — type-check + transform + emit the generated validators:
  - typia — `ttsc` (tsgo + the typia transform, emitting the inlined validators).
  - mion — `vite` + the `@mionjs/devtools` plugin (the Go resolver, itself
    tsgo, generates the validators; the bundler emits them). RT's transform is not a
    tsgo plugin, so this is its real build path rather than a `tsgo` CLI call.

The deltas read the story: **typecheck − strip** = the cost of type-checking;
**full − typecheck** = the cost of the transform + emitting the functions.

[`compiletime/compiletime.mjs`](compiletime/compiletime.mjs) reuses the typecost AST
extractors ([`_lib/extract-cases.mjs`](_lib/extract-cases.mjs) — one source of truth)
to assemble every supported call site into one file (each case in its own block), then
spawns `tsgo`/`ttsc` (or runs vite) per tier. A warm-up build runs first so the cold
process-start — and typia's one-time ~200s `ttsc` plugin compile, cached in the `.ttsc`
volume — never lands in a measured tier; each number is the **median of N** (default 5).

```bash
pnpm miondevx bench compiletime                              # mion + typia, three tiers
MION_COMPILETIME_COMPETITORS="mion" pnpm miondevx bench compiletime   # one library
MION_COMPILETIME_N=10 pnpm miondevx bench compiletime             # more repeats
```

Results land in `results/{mion,typia}.compiletime.json` (`strip_ms`,
`typecheck_ms`, `full_ms`, `types`) and join the website as a per-library breakdown (the
two libraries as columns; the three tiers plus the two derived costs as rows) via
`gen-docs.mjs` → `bench-data/compiletime/`, on the **Compile Time** page (shared
with the `typecost` type-checking table).

> **What the numbers show.** tsgo type-checks the whole suite fast, so **typecheck −
> strip** is small; the meat is **full − typecheck**, the transform + emit. mion'
> full build (one resolver spawn + generate + bundle) and typia's `ttsc` are directly
> comparable, both on tsgo. mion needs `@typescript/native-preview` (tsgo) in its
> competitor deps for the strip/typecheck tiers; typia already ships it.

## Layout

```
shared/
  cases/{validation,format-validation,realworld}/  the shared cases (samples + metadata, no library deps)
  cases/index.ts                                    the CaseKey union (drives totality) + iterateCases()
  harness/{types,measure,runner,result}.ts          the generic, competitor-agnostic run loop
competitors/<name>/        (source only on the host — bind-mounted at run time)
  cases.ts          total Record<CaseKey, CaseEntry> — a builder or NOT_SUPPORTED per case
  main.ts           runCompetitor({name, cases}) → writeResult() → results/<name>.json
  tsconfig.json     extends ../../tsconfig.base.json
  vite.config.ts    per-competitor build (typia uses esbuild.config.mjs instead)
  (ts-go also: schemaCases.ts for the typecost schema column; setup.ts registers format patterns)
_deps/                     (package-manager files only — kept out of the source dirs so
  pnpm-workspace.yaml      no one can `pnpm install` at a competitor dir; COPYed into the image)
  .npmrc
  competitors/<name>/package.json   ONLY that competitor's deps (isolation)
  typecost/package.json
typecost/typecost.mjs   per-competitor type-instantiation cost
compiletime/compiletime.mjs  tsgo build cost: strip / typecheck / full, whole suite (mion, typia)
_lib/extract-cases.mjs  shared AST extractors (typecost + compiletime consume it)
aggregate.mjs           results/*.json → comparison table + coverage; sets the exit code
```

## Fair comparison rules

mion is the reference: each competitor entry does the SAME work as mion's validator for that case, with the
library's own features. Check every new or changed entry against these rules, reading the library source or its
generated code when in doubt:

1. **Same answer.** Accept and reject exactly the shared samples.
2. **Same work.** The same checks mion runs, no more, no less: types, unknown keys (ignored outside STRICT,
   never stripped or copied when the library offers a way not to), NaN / Infinity, Invalid Date, format rules,
   bounds, cycle detection (only the CIRCULAR_REFS cases). A check the library's own type always does is its
   built-in cost, not a violation.
3. **Real features.** The dedicated feature when the library has one (`z.email()`, not a regex refine). A custom
   hook (`z.custom`, `.refine`, `Type.Refine`, an ajv keyword, a typia custom tag) is fine when none fits, placed
   at the leaf that needs it, never one hook that re-implements the whole validator.
4. **Best real path.** Compile once inside the builder (`z.compile`, `Compile`, `ajv.compile`, `typia.createIs`);
   the returned function only calls it and turns the result into a boolean.
5. **All errors.** `buildErrors` collects every error, like mion: no early stop, no default error cap.
6. **Options.** Library defaults, unless a one-line comment says why. Library-wide settings that make the
   library match mion (TypeBox `maxErrors`, typia `finite`) are set once per competitor.
7. **No feature, no case.** If neither a feature nor a hook can do the same work, the entry is `NOT_SUPPORTED`
   with a one-line reason. A `NOT_SUPPORTED` the library can do is a bug.
8. **Overrides are a last resort.** A `samples` override is kept only when the library treats a value
   differently by design, no hook can fix it, and the kept samples are as hard to check as the shared ones.
9. **Relative bounds stay live.** A fixed date bound may be parsed once; "now" is read on every call.

How the numbers stay fair once the entries are:

- **Timing.** `benchOps` reads the clock once per 1000+ calls (a clock read costs more than most validators),
  keeps every result so the call cannot be optimized away, and compiles a fresh loop per measured stream so one
  shared call site never slows later cases.
- **Scores.** Every average is a geometric mean over every case at least one library runs. A library that skips
  or fails a case scores it at the WORST result among the libraries that ran it (lowest ops, highest count), so
  supporting a slow case only one library runs never lowers that library's score, and skipping a case never
  helps (`container/website/site-layers/shared/app/utils/benchAggregate.js`).

## Adding competitor coverage for a case

Edit the relevant `competitors/<name>/cases.ts`: change a `NOT_SUPPORTED` entry to
a builder `() => { const s = <schema>; return (v) => <validate>(v, s); }` (the
`CaseKey` union catches typo'd keys, and `pnpm miondevx bench typecheck` is what
compiles it). Run `pnpm miondevx bench --one
<name>` with `MION_VALIDATION_BENCH_NO_TIMING=1` and fix any reported mismatch — or downgrade it
back to `NOT_SUPPORTED` (with a one-line reason) when the library genuinely
diverges from RunTypes' semantics. To add a whole new competitor, copy a
`competitors/<name>/` source folder, add its `package.json` under
`_deps/competitors/<name>/`, write a total `cases.ts`, add a COPY+install layer
to [`container/website/Containerfile`](../website/Containerfile), and add it to `competitor_list()` in
`scripts/website/bench-data/bench.mjs`.

## Cross-library validation alignment audit

The benchmark stays green by design: a competitor can hide a value it treats
differently behind a `SampleOverride`, or opt out with `NOT_SUPPORTED`. The
alignment audit looks behind both, running each competitor's real validator
against the SHARED samples (never its override) to surface and explain every
cross-library divergence. It is analysis only and changes no case file.

```bash
pnpm miondevx bench audit        # build + audit-run every competitor, then aggregate + classify
```

Tooling lives in [`_audit/`](_audit/); the committed write-up is
[`docs/cross-library-validation-alignment-report.md`](../../docs/cross-library-validation-alignment-report.md).
The audit also feeds the website's **Correctness** benchmark page (an `alignment` bench
in `scripts/website/bench-data/gen-docs.mjs`); `pnpm miondevx bench --website` runs the audit so that page's
data regenerates with the rest.

## Behind a corporate / MITM proxy

The image build must trust the proxy CA to install deps over TLS. When
`MION_VALIDATION_BENCH_CA_CERT` is unset, the script auto-detects host CA certs in
`/usr/local/share/ca-certificates` and trusts them in the image; pass it
explicitly (file or dir) to override, and point the build at the proxy network:

```bash
MION_VALIDATION_BENCH_CA_CERT=/usr/local/share/ca-certificates \
MION_VALIDATION_BENCH_BUILD_NETWORK=host \
  pnpm miondevx container build-image
```

The Go binary + first-party packages are built on the host by `bench:prep` and
mounted in, so the benchmark **run** itself needs no network.
```
