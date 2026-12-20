---
type: fix
spec: guidelines
size: medium
final-size: complex
status: done
created: 2026-12-20
---

# TypeScript-Go file loader: a file's "project source" flag depends on a race

## Intent

`mion compile` is not deterministic on `packages/rpc-client`. The owner approved a fix inside the vendored
TypeScript-Go (`third_party/tsgolint/typescript-go`) on 2026-12-20. The change ships as a mion patch file in
`ts-go-runtypes/patches/`, never an edit committed inside the submodule.

## Evidence

- `mion compile --emit-mode ts` on rpc-client, 12 runs, 3 at a time: 3 runs list 2 `config-output-outside-out-dir`
  refusals in `compile.log`, 9 runs list 3. Same in `scriptc` mode.
- The file that comes and goes: `packages/private-test-server/src/csrf.middleware.ts`.
- Only the log changes; every written file is the same.
- Found by the output comparison tool (`pnpm miondevx core output-compare`, see `.agents/docs/output-compare.md`):
  a full run once printed `DIFFERENT` on `warm rpc-client/ts` and `rpc-client/scriptc`, `compile.log` line 1.

## Cause (proven by `loader_depth_test.go`)

TypeScript-Go's parallel file loader, `internal/compiler/filesparser.go`, `start()`:

- A file first reached through a package import (`@mionjs/test-server` → `index.ts`, depth 1) starts its own
  imports at depth 1.
- When the same file is reached later at depth 0, `lowestDepth` drops to 0, but its imports are not restarted
  (the `!taskByFileName.startedSubTasks` guard).
- So `csrf.middleware.ts` keeps depth 1 ("external library") or gets depth 0 (project source), depending on
  which path wins.
- mion's `writeTypeScriptTree` (`batchcompile/tstree.go`) refuses only project sources outside `rootDir`, so the
  refusal list moves. `IsSourceFileFromExternalLibrary` decides "project source" elsewhere too, so other
  outputs may move as well.

## Direction

- Prove the cause first with a Go test that loads the rpc-client shape many times (20 or more, in parallel) and
  checks the set of project sources is the same every time. It must fail before the fix.
- Fix: when a file's depth drops, its imports get the lower depth too (restart or re-walk them).
- Check the upstream TypeScript-Go repository: if it already fixed this, port that fix as the patch.
- Proof: the 12-run repro above gives the same count every time; a full output comparison run prints `SAME`.

## Done when

- New patch applies with the others; the Go test passes many runs in a row and failed before the patch.
- rpc-client refusal count is stable across repeated parallel runs.

## Plan: loader depth fix (approved 2026-12-20)

- Cause proven with a probe: a symlinked workspace package reached once by name and once by a direct path left a
  shared file "external" in a few percent of parallel builds.
- Fix in `internal/compiler/filesparser.go` `start()`: a file whose depth drops restarts its imports even when they
  already started, so the lower depth reaches them (tsc re-walks imports the same way).
- tsgolint's own `patches/` folder lives in the upstream submodule, so mion cannot commit to it. New mion-owned
  folder `ts-go-runtypes/patches/` (`mion-` prefix), applied after tsgolint's by every apply site; the folder joins
  every build cache key and digest so CI never reuses a binary built without it.
- Test: Go, `pkg/compiler/program`, an on-disk fixture with a `node_modules` symlink, many parallel builds, the
  project-source set must be the same and right every run.
- Upstream check: no fix found by web search, and upstream TypeScript-Go `main` still has the old guard.

## Size

- final-size `complex`: the loader fix is a few lines, but it crosses areas: a new mion-owned patch folder that
  every setup script, the CI apply step and every build cache key had to learn.

## What shipped

- `ts-go-runtypes/patches/mion-0001-fix-compiler-restart-imports-when-depth-drops.patch`: a file whose depth drops
  restarts its imports. One race guard: `task.path` is written only when empty, since a restart queues the same
  tasks again while their first run may still read it. A second guard from the prototype (never point
  `loadedTask` at itself) was dropped: the self-pointer is harmless and 1000 runs plus `-race` stayed clean.
- Test: `pkg/compiler/program/loader_depth_test.go`, 8 shared file pairs, 64 parallel builds. Before the patch a
  build lost in ~86% of cases (172 of 200 measured) and the test failed 10 of 10 runs; after, 10 of 10 pass.
- Patch folder wired into `scripts/lib/tsgolint.mjs`, two setup scripts, the Claude and Codex session hooks, the
  CI resolver action, the resolver / extractor / code-digest / wasm digests and the CI Go build and wasm cache
  keys. The Antigravity setup now leaves patching to `ensure-tsgolint`. A contract test checks every site lists the
  same patches.
- `output-compare` refuses a base whose `ts-go-runtypes/patches` differs from this checkout's (the base binary links
  this checkout's applied patches), and its base-binary key holds the patch bytes.
- rpc-client repro, 12 runs 3 at a time: unpatched binary 3 runs `(2)`, 9 runs `(3)`; patched binary
  `config-output-outside-out-dir (3)` every run, again after the final rebase.
- Full output comparison after the final rebase, `--base` the fix commit (main has no patch, so the default base is
  refused): `SAME: 32 runs`, warm rpc-client and run-types runs same as cold.
