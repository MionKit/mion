# Same behaviour check

Do the functions the head generator writes answer exactly as the base's do? Read before running it, before a change to
what a generated function does, or when the CI job `same behaviour as the base` is red.

- `pnpm miondevx core behaviour-compare` ([behaviour-compare.mjs](../../scripts/core/behaviour-compare.mjs)): draws
  random types from a seed, compiles them with the `mion` built from the merge-base with `origin/main` (`--base <ref>`)
  and with `mion-bin/mion`, calls every generated function on the same values and compares every answer.
- Text may change, answers may not. Byte for byte output: [output-compare.md](output-compare.md).
- An answer = the result, the error (class, message, path), what the call did to its input (values, key order, which
  object is shared or new). A plain engine `TypeError` or stack overflow counts by class only: its text is V8's.
- Values: mocks, broken and hidden data, hostile JSON texts, one object at two places, cycles, the side's own JSON.
  A cycle goes only to functions built with `rejectCircularRefs`: any other fills the stack, and when it does is timing.
- Both sides run on the head's run-types source, so a runtime change alone is never found here. The base binary is built
  with the head's pure fn ids, so it finds the changed bodies. A base that uses a removed pure fn cannot be built.
- Runs every emit mode and option Node can run (`--list`), not scriptc.
- `SAME` (exit 0), `DIFFERENT` (exit 1): type, function, variants, first value, both answers, and the command that runs
  one type again. `TOOL ERROR` (exit 2): a build, compile or run failed, or too few calls to prove anything.
- `--self-check`: head against head. Different there = something random in the check, fix that first.
- Types and values: [test/fuzz/behaviour/](../../packages/run-types/test/fuzz/behaviour/). A new `create*Fn` factory
  joins `ALL_SITES` in [fnSites.ts](../../packages/run-types/test/fuzz/core/fnSites.ts), else nothing calls it.

## CI

- Runs on every PR that changes the Go generator or the check. Seed = the lane's input hash: a new commit draws other
  types, a re-run draws the same.
- Red → replay with the seed the job printed. Not meant → fix it.
- Meant → label the PR `behaviour-change` (the owner's call, never yours to add for a red job you did not explain).
  The job then writes every difference to its summary and passes. Read that list: each line must be the change meant.
- Same label lets a base that cannot be built or run here pass (another tsgolint pin, other
  `ts-go-runtypes/patches`), once the head ran alone. A failure on the head's side always fails.
