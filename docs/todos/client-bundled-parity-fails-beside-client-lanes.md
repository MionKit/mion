---
type: fix
spec: guidelines
status: ready
created: 2026-12-11
---

# Bundled client parity test fails when every client lane runs in one vitest run

## Intent

`pnpm test` (one `vitest run` over every project) fails one test, on `main` too (seen at 1d2e3eb):

```
FAIL  |client-bundled| test/bundled/bundled.spec.ts > parity: what the bundle registers equals what the server
answers > every method of the test server: rows, route sync ids and compiled code
AssertionError: Xhuv_vIhEiGQ: expected { fnID: 'vuk', …(6) } to deeply equal { fnID: 'vuk', …(6) }
-                     "name": "ctxFn0",
+                     "name": "Xhuv_yW5Zu0X",
```

The bundle's compiled function references a shared helper by id (`Xhuv_yW5Zu0X`) where the lane server's copy has it
inline (`ctxFn0`), or the reverse. It reproduces every time with `pnpm exec vitest run --project 'client*'` and never
with the bundled lane alone (`cd packages/rpc-client && pnpm exec vitest run -c vitest.bundled.config.ts`). CI runs
`test:ci` (batched lanes), so CI stays green and a local `pnpm test` stays red.

## Direction

- Find what the `client`, `client-bundled` and `client-fixed-tuples` lanes share while running together: the lane
  server child (`packages/rpc-client/test/lib/laneServer.ts`, `laneServerChild.mjs`), the resolver session, a genDir
  or a process-wide cache. One lane's inline-vs-hoisted choice leaks into the other.
- Fix the leak so the compiled code does not depend on which lanes run beside it.

## More evidence (2026-12-12)

- Same failure and diff on branch `claude/target-capability-profile` (based on a07f4a1e5): the only failure of
  22177 in a full `pnpm test`; the bundled lane alone passes 3 of 3 runs.
- Still fails on `main` at 24ac6fe: 3 of 3 full `pnpm test` runs. The diff is the same: the lane server's
  `Xhuv_vIhEiGQ` declares `const ctxFn0 = function(…){…}` in its body (the hoisted prologue of disk cache format v7,
  `Walker.createFnInContext`), and the bundle's copy declares `Xhuv_yW5Zu0X` in its place.
- Suspect the Go disk cache: a body cached by one program (with its `ctxFn` prologue) is reused by another program
  that emits that block as its own type function, or the reverse. Look for a body-shaping input missing from the cache
  key, and fix the key, not the test.
- Test: a Go test that builds the same type in both contexts from one cache dir and expects the same body.
- Narrower pairing, 2026-12-12 at 0aa5f0a (clean `check:builds` on `main`, 4-core cloud host, Node 26.15):
  `pnpm exec vitest run --project client-bundled --project client` fails the same test every time, also with
  `--maxWorkers=1`. `client-bundled` alone, or beside `client-fixed-tuples` only, passes. CI's js suite was green on
  the same code.
- Same failure on the dev-error level branch (2026-12-12): 2 of 2 full `pnpm test` runs, the same `ctxFn0` /
  `Xhuv_yW5Zu0X` diff. `--project client-bundled` alone passes (3 files, 41 tests).

## Done when

- `pnpm exec vitest run --project 'client*'` and `pnpm test` pass, the bundled lane alone still passes.

## More evidence (2026-12-19)

- Still fails at b812f88, also inside `test:ci` (its mion-rest batch), so CI can turn red too.
- Fails beside `client` and beside `type-budget`, passes beside `client-fixed-tuples` or `drizzle-example-app`
  (each pair run as `pnpm exec vitest run --project client-bundled --project <other>`).
- Same failure with the old lockfile and Go 1.26.8, and with the newer ones.
- A second spec for this same failure exists (it saw it beside the devtools core lane): fold both into one fix.
