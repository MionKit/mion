---
type: fix
spec: guidelines
status: done
created: 2026-12-08
---

# Cap concurrent Go compiler daemons and rename `mion serve` to `mion go-daemon`

## Intent

During a monorepo `pnpm run lint`, the Mion oxlint/eslint plugin spawns one `mion serve` Go compiler process per
`tsconfig.json` (27+ at once, ~200 to 400 MB each) and keeps all of them alive until the lint run finishes. On an
8 GB VM this uses 8 to 14 GB of RAM + swap, causing heavy swap thrashing and multi-minute stalls.

The subcommand name `mion serve` is also misleading: it sounds like an HTTP/RPC server, when it is actually a
long-lived Go compiler worker talking over stdin/stdout.

## Direction

- **Cap active daemons (LRU eviction)**: In `packages/devtools/src/` (lint client pool / `resolver-client.ts`), keep
  at most a small number (e.g. 2 or 3, configurable via env var) of `mion go-daemon` processes open at once. When a
  new `tsconfig` is needed past the cap, close the least-recently-used idle daemon cleanly so peak RAM stays under
  ~1 GB during monorepo lint.
- **Optional idle timeout**: Close an idle Go daemon automatically after a short idle window so stray daemons never
  linger in RAM.
- **Rename `mion serve` to `mion go-daemon`**: Update `ts-go-runtypes/cmd/mion/`, `packages/devtools/src/`, tests,
  and internal docs so nobody confuses the Go compiler daemon with the RPC server. Keep changes minimal; a removed
  or renamed subcommand leaves no trace of the old name (no alias, no fallback).
- The implementer plans the details.

## Docs

Update only internal docs / `AGENTS.md` / CLI help that mention `mion serve`. No website page change unless a docs
page names the internal subcommand.

## Done when

- Monorepo `pnpm run lint` stays under the daemon cap (max 2 to 3 `mion go-daemon` processes live at once) with no
  swap thrashing on an 8 GB VM.
- Unit test verifies LRU eviction closes older daemons when the cap is exceeded.
- The Go compiler subcommand is `mion go-daemon` everywhere with no leftover `mion serve` references.
- Go tests, JS tests, `pnpm run lint`, and CI are green.

## Plan (approved 2026-12-09)

1. Rename `mion serve` to `mion go-daemon` across Go CLI (`ts-go-runtypes/pkg/cli/`), JS client (`packages/devtools/src/core/resolver-client.ts`), tests, CLI snapshot, and internal docs/comments (`SETUP.md`, `docs/FUZZING.md`, `AGENTS.md`) with no alias or fallback.
2. Add an LRU active-daemon cap (`MION_MAX_DAEMONS`, default `3`, `0` = unlimited) and idle timeout (`MION_DAEMON_IDLE_MS`, default `30000`, `0` = disabled) in `packages/devtools/src/core/resolver-client.ts`. Evict only idle stateless clients (never `serverMode` clients, though they count toward the cap); transparently respawn evicted clients on their next request without logging a crash warning or burning `respawnsLeft`.
3. Register `MION_MAX_DAEMONS` and `MION_DAEMON_IDLE_MS` in `scripts/lib/env.mjs` and `.env.sample`.
4. Add unit/integration tests in `packages/devtools/test/resolver-lifecycle.test.ts` covering LRU eviction, transparent respawn (both `getRunTypeId<T>()` and `getRunTypeId(v)`), idle timeout, and `serverMode` protection.

