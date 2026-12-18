---
type: fix
spec: guidelines
size: small
final-size: small
status: done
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

- Find who deletes or rewrites `packages/private-drizzle-example-app/.mion/types` while the suite still loads it.
- Fix that writer so a live run's genDir survives, with a test that fails before the fix.

## Done when

- The race is named and fixed, with a test that fails before the fix.
- 3 full `pnpm test` runs in a row show no `Cannot find module …/.mion/types/` error.

## Plan: run leases for the genDir sweep (approved 2026-12-18, automatic mode)

Investigation (3 clean full runs, write/delete logs on the plugin and the sweep):

- One writer per genDir inside a run: the project's own plugin. Its regenerates only add modules, never prune live ones.
- `packages/core/src/errors.ts` is transformed once per project, in that project's own vite server and module graph,
  so no project can get another's import path.
- The deleter is `scripts/lib/vitest-clean-gendir.ts`: every `vitest run` ended by sweeping every `.mion` under the
  repo root (root config) and its projects, including genDirs a second vitest process in the same checkout was still
  reading. Reproduced: sweeping during `vitest run --project drizzle-example-app` gives the exact
  `Cannot find module '../../private-drizzle-example-app/.mion/types/fGyS_gUCfYGS.js'` error.

What shipped:

- Each vitest process holds a lease file, `node_modules/.cache/mion-vitest-runs/<pid>`. Every config that lists the
  sweep takes it while loading (`globalSetup: [genDirSweep()]`), since project servers write their genDirs at
  creation, before any globalSetup runs.
- Teardown drops its own lease, removes dead ones, and sweeps only when no other live process holds one. It checks
  again before each genDir, so a run starting mid-walk keeps its dirs.
- Left as is: a stale lease whose pid an unrelated process reuses skips sweeps until that process exits. Only
  gitignored files stay behind, never a live one deleted.
- Test (`packages/devtools/test/vitest-clean-gendir.test.ts`): a child process holding a lease keeps a genDir written
  after its lease alive through another run's teardown; once it exits the sweep runs. Fails with the lease check off.

## Results

- 3 full `pnpm test` runs in a row on the fixed branch: no `Cannot find module …/.mion/types/` error, drizzle example
  app 7/7 files each time. Each run had the one known `client-bundled` parity failure, tracked in its own todos.
- A drizzle-only run with 3 short vitest runs ending mid-way kept its genDir (574 modules) and passed 150/150; the
  sweep ran once it ended.

## Size

small: one test-infra script, its test, and a one-line change in each vitest config that lists the sweep.
