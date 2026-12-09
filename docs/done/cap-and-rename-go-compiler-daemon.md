---
type: fix
spec: guidelines
status: done
created: 2026-12-08
---

# Cap concurrent Go compiler daemons and rename `mion serve` to `mion go-daemon`

## Intent

The Go compiler daemon subcommand name `mion serve` was misleading: it sounded like an HTTP/RPC server, when it is
actually a long-lived Go compiler worker talking over stdin/stdout. In addition, a single Node process holding many
stateless `ResolverClient` instances (each ~200 to 400 MB) kept every child alive until explicitly closed.

## What shipped

- **Renamed `mion serve` to `mion go-daemon`**: Updated `ts-go-runtypes/pkg/cli/`, `packages/devtools/src/` (including
  `MionExtension.daemonArgs`), tests, CLI help snapshot, and internal docs with no alias or fallback.
- **LRU active-daemon cap and idle timeout in `ResolverClient`**: Added `MION_MAX_DAEMONS` (default `3`, `0` =
  unlimited) and `MION_DAEMON_IDLE_MS` (default `30000`, `0` = disabled) in
  `packages/devtools/src/core/resolver-client.ts`, registered in `scripts/lib/env.mjs` and `.env.sample`.
  Idle stateless clients are evicted on overflow or idle timeout and transparently respawned on reuse without logging
  a crash warning or consuming `respawnsLeft`. Stateful `serverMode` clients are never evicted.
- **Tests**: Added lifecycle tests in `packages/devtools/test/resolver-lifecycle.test.ts` covering LRU eviction,
  transparent respawn across >3 cycles (preserving `respawnsLeft`), idle timeout, `MION_MAX_DAEMONS=0`, invalid env
  fallback, `serverMode` exemption, and paired static/value `getRunTypeId` hash equivalence.
