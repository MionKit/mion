---
type: fix
spec: guidelines
size: medium
status: ready
created: 2026-12-20
---

# TypeScript-Go file loader: a file's "project source" flag depends on a race

## Intent

`mion compile` is not deterministic on `packages/rpc-client`. The owner approved a fix inside the vendored
TypeScript-Go (`third_party/tsgolint/typescript-go`) as a new tsgolint patch, on 2026-12-20. Follow the patch
workflow in [ts-go-runtypes/AGENTS.md](../../ts-go-runtypes/AGENTS.md): the change is a new numbered patch file,
never an edit committed inside the submodule.

## Evidence

- `mion compile --emit-mode ts` on rpc-client, 12 runs, 3 at a time: 3 runs list 2 `config-output-outside-out-dir`
  refusals in `compile.log`, 9 runs list 3. Same in `scriptc` mode.
- The file that comes and goes: `packages/private-test-server/src/csrf.middleware.ts`.
- Only the log changes; every written file is the same.
- Found by the output comparison tool (`pnpm miondevx core output-compare`, see `.agents/docs/output-compare.md`):
  a full run once printed `DIFFERENT` on `warm rpc-client/ts` and `rpc-client/scriptc`, `compile.log` line 1.

## Likely cause (read, not yet proven by a test)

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
