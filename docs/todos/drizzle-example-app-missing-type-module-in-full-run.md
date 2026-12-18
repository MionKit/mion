---
type: fix
spec: guidelines
size: small
status: ready
created: 2026-12-18
---

# drizzle example app suite sometimes fails to load inside a full `pnpm test`

## Intent

One full `pnpm test` run (1 of 2, branch with byte-identical generated code to `main`) failed to load a whole suite:

```
FAIL  |drizzle-example-app| test/fullStack.spec.ts [ packages/private-drizzle-example-app/test/fullStack.spec.ts ]
Error: Cannot find module '../../private-drizzle-example-app/.mion/types/fGyS_gUCfYGS.js' imported from /home/user/mion/packages/core/src/errors.ts
 ❯ ../core/src/errors.ts:10:31
```

The same project alone (`pnpm exec vitest run --project drizzle-example-app`) passes 150/150, and the other full run
passed it. A type module the rewritten `packages/core/src/errors.ts` imports was missing from the app's `.mion/types`
gen dir while the suite loaded: something deletes or rewrites that dir while another project still reads it.

## Direction

- Find who writes `packages/private-drizzle-example-app/.mion/types` during a full run: the app's own vitest plugin
  instance, a second project sharing the dir, or a cache clean at plugin start.
- A shared source file (`packages/core/src/errors.ts`) is rewritten per project, each pointing at its own gen dir:
  check that two projects transforming it at once cannot hand one of them the other's import path.
- Make the write atomic or per-project so a reader never sees a half-written dir; add a test that runs two projects
  over the same gen dir at once.

## Done when

- The race is named and fixed, with a test that fails before the fix.
- 3 full `pnpm test` runs in a row show no `Cannot find module …/.mion/types/` error.

## Plan: run leases for the genDir sweep (approved 2026-12-18, automatic mode)

Investigation (3 clean full runs, write/delete logs on the plugin and the sweep):

- One writer per genDir inside a run: the project's own plugin. Its regenerates only add modules, never prune live ones.
- `packages/core/src/errors.ts` is transformed once per project, in that project's own vite server and module graph,
  so no project can get another's import path.
- The deleter is `scripts/lib/vitest-clean-gendir.ts`: every `vitest run` ends by sweeping every `.mion` under the
  repo root (root config) and its projects, including genDirs a second vitest process in the same checkout is still
  reading. Reproduced: sweeping during `vitest run --project drizzle-example-app` gives the exact
  `Cannot find module '../../private-drizzle-example-app/.mion/types/fGyS_gUCfYGS.js'` error.

Fix:

- Each vitest process leaves a lease (`node_modules/.cache/mion-vitest-runs/<pid>`) at globalSetup.
- Teardown drops its own lease, then sweeps only when no other live process holds one. Dead leases are removed.
  The last run to finish sweeps; a lost race leaves gitignored files behind, never deletes live ones.
- Test: a child process holding a lease keeps the genDir alive through another run's teardown; once it exits the
  sweep runs. Fails before the fix.
