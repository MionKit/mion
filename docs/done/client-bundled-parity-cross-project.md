---
type: fix
spec: guidelines
size: small
final-size: small
status: done
created: 2026-12-15
---

# Client bundled parity test fails when run with devtools tests

## Intent

`pnpm test` is red on `origin/main`: the client bundled lane's parity test fails whenever the same vitest run also
holds the `devtools-core` project. Alone it passes. `pnpm test` must be green with every project in one run.

Repro on `origin/main` (bootstrapped host, `pnpm run check:builds` done):

```bash
pnpm exec vitest run --project devtools-core --project client-bundled   # 1 failed, every time
pnpm exec vitest run --project client-bundled                           # 41 passed
```

Failing test: `packages/rpc-client` `test/bundled/bundled.spec.ts`, "parity: what the bundle registers equals what the
server answers > every method of the test server: rows, route sync ids and compiled code".

```
AssertionError: Xhuv_vIhEiGQ: expected { fnID: 'vuk', …(6) } to deeply equal { fnID: 'vuk', …(6) }
```

In the same full run, every `devtools-core` file once failed with
`packages/run-types/dist is missing: devtools tests read the built marker package, run pnpm run check:builds first`,
after a scriptc lane run; `check:builds` then found the dist present. Possibly the same shared-state cause.

## Direction

- Find what the two projects share (the generated types dir, `packages/run-types/dist`, a compile cache, env set by
  a devtools test) and which side changes it mid-run. Print the full diff of the failing row first.
- Fix the leak at its source so the lanes stay independent; never reorder or split projects to hide it.

## Done when

- The repro's combined command passes, and full `pnpm test` is green on a bootstrapped host.
- A test or check fails if the cross-project leak comes back.

## Outcome

Same failure as the bundled-parity-beside-client-lanes spec, fixed there in one change: a resolver child respawned
after its idle shutdown now replays the whole-program generate first, so it names a two-spelling type the same
way. The leak guard is the paired respawn test in `packages/devtools/test/resolver-lifecycle.test.ts`.

## Size

As sized.
