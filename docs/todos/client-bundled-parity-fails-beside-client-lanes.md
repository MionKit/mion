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

## Done when

- `pnpm exec vitest run --project 'client*'` and `pnpm test` pass, the bundled lane alone still passes.
