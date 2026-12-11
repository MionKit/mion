---
type: fix
spec: guidelines
status: ready
created: 2026-12-11
---

# Recover RPC request throughput lost when the router moved to `parse`

## Intent

Moving mion RPC from decode + validate to RunTypes `parse` (with `parseFailFast`) made the full server
no faster, and slower on heavy validation. Measured on ONE Blacksmith 8-vCPU ARM machine,
before/after interleaved over 3 passes × 2 rounds × 10 s (wrk, 100 connections), median req/s:

| suite | app | before | after | Δ | before passes | after passes |
|---|---|---:|---:|---:|---|---|
| heavy-validation | mion (node) | 23,155 | 22,088 | −4.6% | 24.3k / 23.4k / 22.4k | 22.1k / 22.4k / 22.2k |
| heavy-validation | http-node (control) | 18,499 | 19,179 | +3.7% | | |
| light-validation | mion | 31,791 | 32,726 | +2.9% (noise) | | |
| hello-world | mion | 54,449 | 52,538 | −3.5% (noise) | | |
| hello-world | mion.uws | 88,630 | 84,799 | −4.3% (noise) | | |

Only heavy-validation on node clears the noise (the control moved the other way). The in-process
`dispatch.bench.ts`, same machine, before/after interleaved, shows routes with an object param
+6–9% faster, but these slower: keyed body with no params −4.7%, `alwaysAwait: false` all-sync chain
−5.0%, three async middlewares −2.7% (control +2.4%).

Do this after `parse` itself is fast on the slow shapes: heavy-validation's `User` has a
discriminated union and dates, shapes where `parse` currently trails restore + validate.

## Direction

The implementer profiles and plans the details. Starting points:

- `packages/rpc-router/src/dispatch.ts` `parseBodyParamsOrThrow` (~line 268): the `needsSplit` check,
  body write-back and try/catch now run per request; check what the no-params and all-sync paths pay
  that they did not before the switch to `parse` (extra branches, closures, `executable` lookups, try/catch deopts).
- Confirm which parse strategy (mutate/clone) the default router parser compiles, and that the bench
  app (`container/mion-bench/apps/mion/routes.ts`) hits the fused parse path, not the split one.
- Measure the `User` params type with the parse bench harness, parse vs restore+validate, to split
  the regression into "parse is slower on this type" vs "router overhead".
- Verify on the same machine, interleaved: `dispatch.bench.ts`
  (`pnpm exec vitest bench --run --project router dispatch`) and the server lanes
  (`miondevx bench servers one mion|mion.uws|http-node`), before vs after, alternating checkouts.
  Separate-machine runs drift ±5–10% and cannot show a 4% change.

## Docs

none, because this is a performance fix with no API or behavior change; the RPC benchmark pages
regenerate their numbers on the next deploy.

## Done when

- heavy-validation (node) and the slower `dispatch.bench.ts` cases are at or above the pre-switch numbers on
  an interleaved same-machine run, with the table in the PR description.
- The simplify-comments pass ran on every touched source file, committed on its own.
