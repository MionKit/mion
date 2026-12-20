---
type: chore
spec: full-plan
size: medium
final-size: medium
status: done
created: 2026-12-19
---

# Output comparison tool: same inputs, base generator vs head generator

## Size

medium: one dev command in the scripts area, a pure-logic helper with unit tests, one testing doc section. No Go
change, no new binary flag, no CI lane (the owner's call, see Context). Re-judged after the plan review: no base
result cache, the pool is a plain memory semaphore, so it stays one area with no new abstraction.

Final: medium. As planned: one command, one helper library, one doc section, no Go change.

## Todo check (2026-12-20, a0d09fb..fdd3530)

- Part 0 landed (#853): the reference output is the right one. Its Out of scope hands nothing to this part.
- The pinned Go moved to 1.26.12 (95a8cf1): the base binary key reads the pinned version, nothing else changes.
- Every compile flag, `RESOLVER_INPUTS`, `goVersionLdflags()`, the vitest sweep and `MION_CACHE_DIR` work as below.
- run-types `code` now writes 8,936 files (part 0 added test cases), 14 s.
- Plan review changes, folded into the sections below: a file-count floor per run, a lock, no base result cache,
  a warm pass on three runs only, a wiring test on a Go fixture.

## Status

Part 1 of the `feature-generated-code-ast` umbrella ([feature.md](feature.md)). Waits for part 0 (the `Finalize`
squeeze goes, emitters stop writing `;;`): part 0 changes output on purpose, and its output is the reference every
later part is compared against. Parts 2 to 8 each prove "byte for byte the same" with this tool, at every PR.

## Problem

Phase A moves every emitter from strings to nodes (about 23,000 lines, about 570 `RTCode{` literals). The output
must stay byte for byte the same. Nothing proves that today: no golden corpus of emitted output exists, and the Go
and JS tests check behavior and fragments, not every byte. A faithful-looking conversion that drops one space in one
arm of one family passes every test.

Wanted: one command that renders everything mion generates for a fixed set of inputs, with the base generator (main)
and the head generator (the working tree), in every emit mode and target, and says plainly SAME or DIFFERENT, with
the first changed bytes of each changed file.

```text
$ pnpm miondevx core output-compare
output-compare: base 4b9c4b8 (merge-base with origin/main), head = working tree
  run-types/code          8908 files  same
  run-types/ts           11098 files  2 differ
  ...
  warm run-types/ts       same as cold
DIFFERENT: 2 files in 1 of 31 runs. Full diff: node_modules/.cache/mion-compare/report.diff
  run-types/ts  gen/types/Eq2V_IoyvAuC.ts  line 1, col 273
    base: …if ((k0.length === 9 && k0 === …
    head: …if ((k0.length === 9&& k0 === …
```

## Context

### How output is produced today

- The Go resolver (`mion` binary, built to `mion-bin/mion`) is the only generator. Three operations make all output:
  a whole-program dump renders every entry module, a generate step writes them to the gen dir (relative import
  paths spelled in), and a transform rewrites each developer file (call sites plus one injected import line).
- `mion compile` (tsc-like batch build) runs exactly those three operations, then writes everything to disk: the
  generated modules under `--gen-dir` (`types/` with `rt/`, `t/`, `w/`, `c/`, `pf/`, plus `rpc/` and `api/` when the
  program has routes or a client), and the rewritten developer files under the tsconfig `outDir`. In emit modes
  `code`, `functions`, `both` the developer files go through tsgo's JS emit (`.js` + `.js.map`); in `ts` mode they
  are written as TypeScript, unprinted, so the injected import line is the exact bytes mion wrote (one physical
  line). The pure-fn artifact (`mion-pure-fns/`) lands in `outDir` too.
- The vite plugin (go-daemon) runs the same three operations; it only differs in serving modules virtually with
  `rtmod:` specifiers and, in `transformMode: 'edits'`, in sending edits instead of text. Edits and text are pinned
  byte-identical by the existing mode-parity corpus.
- Emit modes: `code` (default), `functions`, `both`, `ts` (`both` plus types). Targets: `js` (default) and `scriptc`
  (implies `ts`, `fixedTuples` and the scriptc profile workarounds). Other options that change emitter output:
  `--fixed-tuples`, `--inline-mode allInternal`, `--number-mode typeof|notNaN`, `--module-mode allSingle|allModules`,
  `--client-routes fetch`. Each was measured to change hundreds to thousands of generated files on the run-types
  program (inline 1,081, number mode 3,332, all modules 7,281 of about 8,900).
- The run-types suites run through vitest with the vite plugin: `vitest.config.ts` (`emitMode: 'both'`),
  `vitest.ts-emit.config.ts` (`ts`), `vitest.fixedTuples.config.ts` (`both` + fixed tuples), all with
  `onlyDataTypes: false`; the scriptc lane compiles them with `mion compile --emit-mode ts` and `--target scriptc`.
  One program (`packages/run-types/tsconfig.json`, src + test) holds every suite and feature file.
- The Go fixture programs: on-disk TypeScript projects the Go tests load (`ts-go-runtypes/pkg/testfixtures/` root,
  `atomic/`, `tuplelabels/`, `unresolvedimport/`), each with its own tsconfig mapping `@mionjs/run-types` to the
  built marker dist. Tiny (about 825 lines, 10 cache modules). Most Go tests instead build sessions from TypeScript
  written inline in the test function (see Blockers).

### Facts measured for this plan (host: 4 cores, 15 GB RAM; HEAD b812f88, 2026-12-19)

Re-check each with `mion compile --cwd <pkg> --tsconfig <generated config> --gen-dir <dir> <flags>`.

| Run (run-types program) | Wall | Peak memory | Files written |
| --- | --- | --- | --- |
| `--emit-mode code` | 15-19 s | 2.6 GB | 8,908 |
| `--emit-mode functions` | 15 s | similar to code | 8,908 |
| `--emit-mode both` | 19 s | similar to code | 8,908 |
| `--emit-mode ts` | 40-47 s | 6.6 GB | 11,098 |
| `--target scriptc` | 49-56 s | 6.4 GB | 9,989 |
| `--emit-mode both --fixed-tuples` | 22 s | not measured | 8,845 |
| `code` + inline / number mode / all modules | 16-18 s each | not measured | 8,479 / 9,016 / 16,047 |

- Each compile is mostly single-threaded: user time is about equal to wall time (`code`: 28 s user, 25 s wall). So
  running variants side by side scales with cores, and memory, not CPU, is the limit.
- About 45-50 MB of output per run-types variant.
- rpc-router and rpc-client compile in 5-7 s per mode; rpc-client is the one with `rpc/` and `api/` modules (it
  pulls the test-server routes in). The Go fixture programs compile in 0.2 s.
- **Deterministic run to run.** `both` twice into two roots at the same depth: zero files differ. `ts` twice: gen
  dirs identical. `code` and `both` run at the same time: identical to the sequential runs, logs included. Logs
  (diagnostics) were identical run to run.
- **One random input: pattern samples.** Format patterns without `mockSamples` get a pool generated by the JS
  engine, random per build unless a call site pins a seed. Two default runs differed in 6 generated files, all in
  `formatAnnotation.mockSamples`. With `--pattern-sample-count 0` the runs are identical. The cost: the 25 call
  sites in `test/features/generatedPatternSamples.test.ts` report `format-sample-generation-failed` (an error), and
  their code is still emitted. Both sides see the same.
- **Exit code 1 is normal.** The suites hold deliberate error cases; `mion compile` exits 1 on main in every mode.
  The tool compares exit codes and logs, it never requires 0.
- **Paths in output.** Generated modules and rewritten files hold relative paths between the out dir, the gen dir
  and the sources; source maps hold a relative path from the map to the source. The log holds absolute paths (for
  example the `config-output-outside-out-dir` refusals in `ts` mode). Two runs at different locations differ on all
  of these; two runs at the same location do not.
- **Where the generated tsconfig sits matters.** TypeScript resolves `types` entries from the config's own folder
  upward. With the generated config in a scratch folder, run-types failed `TS2688 Cannot find type definition file
  for 'node'` and rpc-router failed for `@types/node`, and the run-types output changed (types missing). With the
  config inside the package's own `node_modules/.cache/...` both compile clean. A config that does not set
  `rootDir` (the Go fixtures) fails `TS5011` once `outDir` is set: the generated config must set `rootDir` to the
  original config's folder then.
- **A base generator can be built from an archive.** `git archive <ref>` of the resolver inputs (`cmd/mion`, `pkg`,
  `go.mod`, `go.sum`, `go.work`, `go.work.sum`), plus a symlink to this checkout's patched `third_party/tsgolint`,
  builds with `go build -buildvcs=false -ldflags <same as build.mjs>`. First build in a new folder: 184 s (every
  package, typescript-go included, because Go's build cache keys on the folder). Same folder, base 7 commits later:
  67 s. Same folder, one emitter file changed: 11 s.
- **End-to-end proof, no change.** Base binary from HEAD~3 (no Go change since) vs `mion-bin/mion`: `code` and `ts`
  outputs identical.
- **End-to-end proof, one planted change.** A doubled space in the boolean check of the validate emitter
  (`typeof v  === 'boolean'`): only 4 of 8,908 files changed in `code` mode, all hoisted context functions, because
  `Finalize`'s squeeze erased the doubled space everywhere else (the part 0 bug). The change sat at char 273 of a
  single very long line: a plain line diff prints the whole line, so the report must show a window around the first
  changed byte.
- The type ids fold the binary's version string (`constants.Version`, set by `-ldflags`); local builds use the repo
  version from `version.json`. Base and head must be built with the same ldflags or every id differs.
- Vitest's shared global setup deletes every `.mion-*` folder up to depth 5 after a run, from any project in the
  checkout. It never enters `node_modules`.
- Sessions can share one checkout (sibling agents rebuild `mion-bin/mion` while another job runs).

### Decisions taken for this plan

- **Same inputs, two generators.** Both sides read the working tree's TypeScript (sources, tests, fixtures); only
  the `mion` binary differs. The question the tool answers is "does the generator produce the same bytes from the
  same inputs". A PR that adds a test file does not show up as a difference.
- **`mion compile` is the renderer.** It already writes every kind of output the umbrella names (whole modules,
  rewritten developer files, import lines, rpc and api modules, pure-fn artifacts, diagnostics). The tool writes no
  Go and adds no flag to the binary.
- **Whole files compared as bytes.** No normalising, no stripping, no regex over output (owner rule,
  [code-style.md](../../../.agents/docs/code-style.md)): the runs are made deterministic instead (sample count 0,
  same location, disk cache controlled).
- **Local only, no CI lane** (the owner's call, 2026-12-19). Each PR of parts 2 to 8 runs the full comparison
  after its final rebase and pastes the summary in the PR description. Rejected: a CI lane gated on an
  `output-compare` label, which every PR of parts 2 to 8 would carry. It would have re-proved the result after each
  rebase, but it made this part `complex` (workflow job, lane table, label docs) and the owner chose local only.
- **Inline TypeScript in Go test functions is not covered** (the owner's call, 2026-12-19). Rejected: capturing it.
  The reasons are in Blockers, "Inline TypeScript inside Go tests".

## Blockers

- **Pattern samples are random.** Solution: every run passes `--pattern-sample-count 0`. Rejected: a fixed-seed
  flag or env var in the binary (a product knob for a dev tool, and samples are engine data, not emitter text);
  stripping `mockSamples` from the output (text surgery on generated code, hides bytes).
- **Output location leaks into the bytes.** Solution: each program renders at one fixed location for every side
  (`<package>/node_modules/.cache/mion-compare/run/<variant>/{gen,out}` plus log and exit code), then the result
  folder is renamed into the side's result tree. Same filesystem, so the rename is free. Rejected: per-side output
  folders (relative paths and logs differ), rewriting paths after the fact (text surgery).
- **Type resolution depends on where the generated tsconfig sits.** Solution: the generated config, which extends
  the program's real tsconfig and only adds `noEmit: false`, `outDir` and, when the original has none, `rootDir`,
  sits inside the `node_modules` folder the original config's lookup reaches first: the package's own
  `node_modules/.cache/mion-compare/`, or the repo root's for the Go fixtures (they have no `node_modules` and set
  `types: []`). Mode and option flags go on the command line, never in a `plugins` block, so a program's own plugin
  settings stay in force. Rejected: a scratch folder plus `typeRoots` (fails on `types: ["@types/node"]`); committing
  a `tsconfig.compare.json` per package (files that exist only for a dev tool).
- **The vitest sweep deletes `.mion-*` folders.** Solution: every folder the tool writes lives under a
  `node_modules/.cache/` (gitignored, never swept, never in a TypeScript `include`). Rejected: `.mion-compare/`
  (a concurrent vitest run deletes it mid-compare).
- **Memory, not CPU, bounds parallel runs.** `ts` and `scriptc` peak at about 6.5 GB, the others at about 2.6 GB;
  on a 15 GB host two heavy runs at once risk an out-of-memory kill. Solution: each variant carries a memory weight
  (heavy or light, from the measurements above); a pool starts runs while the weights fit in about 75% of total
  memory and the count fits the cores; `--jobs` caps it further. A run killed by a signal is a tool error that names
  the likely cause ("lower `--jobs`"), never a reported difference. Rejected: a fixed job count (wastes a large host,
  kills a small one).
- **Base binary build time.** 184 s cold. Solution: the archive is extracted into one stable folder
  (`node_modules/.cache/mion-compare/base-src/`) so Go's build cache carries over between bases (67 s, 11 s
  measured above), and built binaries are kept by key: the git tree ids of the resolver inputs at the base ref
  (`git rev-parse <ref>:<path>` needs no checkout), the tsgolint gitlink, the ldflags, the Go version and platform.
  A repeat run on the same base builds nothing. Old binaries beyond the last three are pruned. Base outputs are
  never cached: a key over the working tree misses gitignored inputs (built marker and devtools dists, the Node
  version), and a stale base would hide a difference. Rejected:
  `git worktree add` (needs the submodule initialised and patched or the same symlink, and leaves a registration to
  clean after an interrupted run; only the Go inputs are needed); rebuilding every run.
- **The submodule must match.** The base binary links this checkout's patched `third_party/tsgolint`. Correct only
  when the base pins the same tsgolint commit (`git rev-parse <ref>:ts-go-runtypes/third_party/tsgolint` equals
  HEAD's; the gitlink also pins its patches). Solution: check it, and refuse with a clear message when they differ
  ("base pins tsgolint X, this checkout Y: pick a base after the bump"). Rejected: checking out and patching a
  second submodule copy (minutes, network, a second patch flow) for a case no part of this feature meets.
- **Same version string on both sides.** Solution: build the base with the ldflags `scripts/core/build.mjs` gives
  the head build (`goVersionLdflags()`), so a `version.json` bump between base and head moves no id.
- **The head binary can change mid-run** (a sibling session rebuilds `mion-bin/mion`). Solution: run through the
  `miondevx` build gate (registry row without `build: false`), which makes `mion-bin/mion` match the working tree,
  then copy it once into the tool's cache and use the copy for every head run.
- **The disk cache could hide or cause a difference.** The resolver reads cached rendered entries when its disk
  cache is on. Solution: every run sets `MION_CACHE_DIR` itself, which forces the disk cache on
  (`pkg/cli/cli.go`): base and head cold runs each get a fresh empty cache folder (same setting on both sides,
  nothing warm), and a warm pass re-runs head on the cache its cold run filled and must match the cold output byte
  for byte. The warm pass covers run-types `code`, run-types `ts` and rpc-client `ts` only. This also covers the
  umbrella's "a warm build imports what a cold one does" (it matters from part 3j, cached JSON composites, and part
  5c, imports stored in the cache). Measured today: warm
  equals cold in `code` and `ts`, and warm is no faster (compile time is type checking and emit).
- **Time for the whole matrix.** About 290 s of single-thread compile per side (run-types variants plus the small
  programs), plus the three warm runs. Solution: the memory-aware pool (about 5 to 6 minutes on the measured host);
  `--quick` for the edit loop.
- **A broken run can look like SAME.** `mion compile` exits 1 on main, so a broken generated config (TS2688,
  TS5011, a missing marker dist) could write next to nothing on both sides. Solution: each matrix row carries a
  file-count floor (about 80% of its measured count); an empty gen dir, an empty out dir or a count under the floor
  is a tool error, never SAME.
- **Sessions share one checkout.** Two comparisons at once would render into the same folders. Solution: a lock
  file under the repo root's `node_modules/.cache/mion-compare/` holding the pid; a second run refuses while that
  pid lives, and a lock left by a dead process is cleared.
- **A local run goes stale after a rebase.** `typefunctions` changes almost daily, and a rebase after the run can
  bring new string code into a converted family. Solution (local only, the owner's call): each PR of parts 2 to 8
  runs the full comparison after its final rebase, against the new merge-base, and pastes the summary (base sha,
  head state, verdict line) in the PR description; a narrowed run prints "partial" and does not count. Rejected: a
  label-gated CI lane (see Context, decisions).
- **Inline TypeScript inside Go tests is not captured.** Most Go tests build sessions from source strings written
  in the test, through dozens of helpers and about 400 direct dispatch calls. Rejected capturing it: no single place
  knows the test name, tests write to `t.TempDir()` so paths in output are random, it needs a hook and env var in
  the binary, and Go's test cache skips re-runs. Those tests already assert on their own output. Instead the matrix
  runs the option variants those tests exercise (inline mode, number mode, module modes, fixed tuples, client
  routes) over the much larger suite corpus. Accepted by the owner (2026-12-19).
- **`ts` mode refuses files outside the project root.** In run-types `ts` and `scriptc`, 27 devtools and script
  sources pulled in by `test/fuzz` are refused (`config-output-outside-out-dir`); they hold no generated code. Same
  on both sides; accepted, no workaround.

## Design

### End state

One dev command, `pnpm miondevx core output-compare`, a pure-logic library beside it, unit tests, and a short
section in the testing doc. Local only.

**The corpus: programs times variants.** One table in the library, the only place to extend.

| Program | Fixed flags | Variants |
| --- | --- | --- |
| run-types (src + every suite and feature) | `--only-data-types=false` | `code`, `functions`, `both`, `ts`, `scriptc`, `both` + fixed tuples, `ts` + fixed tuples, `code` + inline allInternal, `code` + number mode typeof, `code` + module mode allModules, `code` + module mode allSingle |
| rpc-router | none | `code`, `functions`, `both`, `ts`, `scriptc` |
| rpc-client (routes, `rpc/` + `api/`) | `--client-routes fetch` | `code`, `functions`, `both`, `ts`, `scriptc` |
| Go fixtures: testfixtures, atomic, tuplelabels, unresolvedimport | none | `code`, `ts` |

Every run adds `--pattern-sample-count 0` and `--js-runtime` set to the running Node. Each variant carries its
memory weight and a file-count floor. The four emit modes and the `scriptc` target are mandatory rows: a unit test
fails if one is missing.

**A run** = one `mion compile` of one program in one variant with one binary. It writes, at the program's fixed
render location: the gen dir, the out dir, `compile.log` (stdout then stderr) and `exit-code`. A signal or a missing
output folder, or a count under the floor, is a tool error. The result folder is then renamed to `results/<side>/<program>/<variant>/`.

**Sides.**
- base: the base binary, fresh empty disk cache.
- head: the head binary copy, fresh empty disk cache, kept for the warm pass.
- warm: the head binary again, on head's filled cache (run-types `code` and `ts`, rpc-client `ts`).

**Compare.** For each program and variant: base vs head, and head vs warm. Walk both trees, compare sizes then
bytes. A difference is: a file only in base, only in head, or changed. For a changed file the report gives the
path, line and column of the first changed byte and a window of about 60 characters each side, for base and head.
A full unified diff of every changed file goes to `report.diff` (`git diff --no-index`, whole files). The console
summary is one line per run plus the verdict, short enough for a PR body.

**Verdict and exit code.** 0 = SAME (every run compared, zero differences); 1 = DIFFERENT; 2 = tool error (build
failure, run killed, output under its floor, tsgolint mismatch, unknown base, lock held). A narrowed run (`--quick`, `--variant`, `--no-warm`) that
finds nothing prints `SAME (partial: N of M runs)` and exits 0; only a full run prints plain SAME, which is what a
PR quotes.

**Flags.**
- `--base <ref>`: compare against the merge-base of `<ref>` and HEAD (default `origin/main`, like `core test-pr`).
- `--quick`: run-types `code` and `ts` only, no warm pass.
- `--variant <program/variant>` (repeatable), `--no-warm`: narrow.
- `--jobs <n>`: cap the pool.
- `--self-check`: head against head (two head runs), proves determinism.
- `--keep`: keep the results after SAME (always kept after DIFFERENT).
- `--list`: print the matrix and stop (no build).

**Cache layout**, all under the repo root's `node_modules/.cache/mion-compare/`: `base-src/` (the extracted base
Go tree, stable path), `bin/<key>/mion` (base binaries, last three kept), `bin/head/mion` (the head copy),
`results/base/`, `results/head/`, `results/warm/`, `results/again/` (the second head run of `--self-check`),
`report.diff`, `lock`. Each run renders in its program's own `node_modules/.cache/mion-compare/` (so `types`
resolve) and a finished row removes that scratch. A full run holds about 1.5 GB while it runs; after SAME, the
results go unless `--keep`.

**Timings.** Each run's wall time is printed per side. Under the pool this is not a benchmark; part 2 measures the
suite build its own way (it may use `--jobs 1` and repeats).

### Stages

1. The library: corpus table, generated config, run, tree compare with first-change excerpts, keys, verdict. Unit
   tests with it.
2. The command and its `miondevx` registry row: lock, base build and cache, head copy, pool, sides, report. Prove it
   locally: `--self-check` full matrix gives zero; `--base HEAD` with no Go change gives zero; a planted emitter
   change on a throwaway local edit is found in the expected variants, then reverted.
3. The testing doc section, saying when to run it: the full run after the final rebase of every PR that must keep
   output byte for byte the same, summary pasted in the PR description.

## Tests

JS unit tests in `packages/devtools/test/` (beside the scriptc compare tests), over the pure library, no process
spawned:

- Identical trees give no difference; one changed byte gives `changed` with the right line, column and windows; a
  file only in base and one only in head are reported; empty trees and nested folders work.
- A change deep in a 10 KB single-line file reports a short window, never the whole line.
- Exit code and log files are compared like any other file.
- The default matrix holds the four emit modes and the `scriptc` target for run-types (removing one fails).
- The generated tsconfig extends the original, sets `noEmit: false` and `outDir`, adds `rootDir` only when the
  original has none, and carries no `plugins` block.
- The base binary key moves when a resolver-input tree id, the gitlink or the ldflags move, and only then.
- The pool never exceeds the memory budget or the job cap, and still runs a heavy variant alone on a small host.
- Verdict: SAME, SAME (partial), DIFFERENT, tool error map to exit 0, 0, 1, 2.
- A run under its file-count floor, or with an empty gen or out dir, is a tool error.
- The lock: held by a live pid refuses, left by a dead pid is cleared.
- The warm pass runs exactly run-types `code` and `ts` and rpc-client `ts`.

One wiring test runs the real command on a Go fixture (`--self-check --variant <fixture>/code --keep`): SAME with a
file count above zero; then one byte flipped in a kept result is found by the tree compare at the right line and
column (the test calls the compare directly, not a second command run). A few seconds.

The full run is the integration test: the stage 2 proofs go into the PR body. Not a vitest file: it spawns minutes
of compiles.

## Docs

- `.agents/docs/output-compare.md` (new, linked from `.agents/docs/testing.md`, which sits at the 100-line limit):
  what it compares, the command, `--quick` for the edit loop, the full run after the final rebase, the verdict lines,
  the summary pasted in the PR description.
- Website: none, a dev tool with no user-facing change.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

None: the tool is itself the oracle (base vs head, cold vs warm, `--self-check` for determinism).

## Out of scope

- Converting any emitter, any output change: parts 2 to 8.
- How part 2 measures speed: part 2 (this tool only prints per-run wall times).
- Seeded pattern samples or any new binary flag: nobody; not needed.
- Capturing the inline TypeScript in Go tests: nobody (the owner accepted it as not covered).
- A CI lane: nobody (the owner chose local only).

## Limits

- Generated pattern-sample pools are not compared (sample generation is off); the code around them is.
- The vite path's virtual `rtmod:` specifiers and the `edits` transform wire are not rendered; the mode-parity
  corpus and the plugin tests pin them against the text path this tool covers.
- In JS emit modes, rewritten developer files pass through tsgo's printer, which can reformat a rewrite; the `ts`
  variants show the exact bytes, so a spacing change in a rewrite is caught there only.
- Options left out of the matrix: `--json-max-bytes`, `--hash-length`, `--strip-metadata` outside `scriptc`,
  `--number-mode notNaN`, the `api-types` command, the playground WASM build.
- Inputs come from the working tree for both sides: a PR that changes the marker package or test sources is
  compared only on its new inputs.
- A base that pins another tsgolint commit is refused.
- The rpc-client compile log is not always the same between two runs of one binary. typescript-go's file loader
  (`internal/compiler/filesparser.go`, `start()`) does not restart a file's imports when it reaches the file again at
  a lower depth, so whether `packages/private-test-server/src/csrf.middleware.ts` counts as a library file depends
  on which import path wins the race. The `config-output-outside-out-dir` warning then lists 2 or 3 refused files.
  The written files never differ, only the log line. Seen in 3 of 12 plain runs of rpc-client `ts`.

## Done when

- `pnpm miondevx core output-compare` exists with the flags above, `--list` prints the matrix, and the registry row
  builds the engine first (never for `--list`).
- On this part's PR: a full run against `origin/main` prints SAME (no Go change), `--self-check` prints SAME, and a
  planted emitter change was reported in the expected variants with its first-change window. All three outputs are
  quoted in the PR body. Shipped: `--self-check` and the planted change as planned; the full run after the final rebase
  printed `SAME: 32 runs`. An earlier full run found 2 rpc-client logs different, from the typescript-go race in
  Limits (the written files were the same). The owner decides how that race is handled.
- The unit tests above pass.
- The testing doc describes the tool and when a PR runs it.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.

