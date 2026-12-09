---
type: fix
spec: guidelines
status: done
created: 2026-12-09
---

# Cap and idle-expire Go compiler daemons on the lint lane

## Intent

`ResolverClient`'s LRU daemon cap (`MION_MAX_DAEMONS`) and idle timeout (`MION_DAEMON_IDLE_MS`) only cover stateless
`ResolverClient` instances inside one Node isolate. The lint lane (`packages/devtools/src/lint/lint-worker.ts`)
bypasses both:

- With `MION_LINT_PRESPAWN !== '0'` (the default), `lint-worker.ts` pre-spawns `spawn-shim.js` at plugin load and
  wraps its pipes in `ResolverStreamClient`, which is not tracked in `activeDaemons` and has no idle timer.
- With `MION_LINT_PRESPAWN=0` (or shim fallback), `lint-worker.ts` constructs `ResolverClient` with
  `LINT_RESOLVER_OPTIONS` (`serverMode: true`), which `ResolverClient` exempts from eviction and idle timeout.
- Each `LintSession` worker holds one connection in its own worker thread, so a per-isolate `Set` cannot bound
  concurrent `mion go-daemon` processes across multiple lint workers or multi-tsconfig monorepo lint runs.

On Linux under `oxlint`, the host reserves tens of GB of virtual address space after plugin load, so `fork()` fails
with `ENOMEM` if the worker tries to spawn a replacement daemon directly; `spawn-shim.js` exists specifically to
pre-fork before that point.

## Direction

- Design a lint-lane daemon cap / idle-expiration strategy that respects `oxlint`'s post-load `fork()` constraint on
  Linux (for example, turning `spawn-shim.js` into a reusable pre-forked launcher/supervisor or coordinating across
  lint workers) while keeping `MION_MAX_DAEMONS` and `MION_DAEMON_IDLE_MS` consistent with `ResolverClient`.
- Keep per-file lint semantics intact: `lint-worker.ts` sends `setSources` + `scanFiles` per file, so an evicted
  lint daemon can be re-created cleanly on the next file without losing state.
- The implementer plans the details.

## Docs

Update only internal docs / `packages/devtools/src/lint/AGENTS.md` if architecture notes change. No website page
change needed.

## Done when

- Monorepo `pnpm run lint` stays under `MION_MAX_DAEMONS` live `mion go-daemon` processes with no swap thrashing on an
  8 GB VM.
- Idle lint daemons close after `MION_DAEMON_IDLE_MS` and recover transparently on the next linted file (including
  under `oxlint` on Linux).
- Unit/integration tests cover lint-worker daemon eviction and recovery.
- Go tests, JS tests, `pnpm run lint`, and CI are green.

## Plan (approved 2026-12-09)

1. Turn `packages/devtools/src/lint/spawn-shim.ts` into a reusable pre-forked supervisor with a FIFO stdin line protocol (`start`/`stop`), per-child stdout forwarding, and generation-tagged `exit`/`error` control lines so replacement `mion go-daemon` processes can be forked under `oxlint` on Linux after eviction.
2. Export `readMaxDaemons()` and `readDaemonIdleMs()` from `packages/devtools/src/core/resolver-client.ts` so `lint-worker.ts` shares the exact `MION_MAX_DAEMONS` / `MION_DAEMON_IDLE_MS` parsing while keeping `ResolverClient`'s `serverMode` exemption intact.
3. Update `packages/devtools/src/lint/lint-worker.ts`, `session-protocol.ts`, and `session.ts` to enforce `MION_DAEMON_IDLE_MS` idle eviction (on both `spawn-shim` and `MION_LINT_PRESPAWN=0` paths) and cross-worker `MION_MAX_DAEMONS` LRU eviction via an unref'd `BroadcastChannel`, with transparent daemon recovery on the next linted file.
4. Update `packages/devtools/src/lint/AGENTS.md` and `scripts/lib/env.mjs` descriptions.
5. Add `packages/devtools/test/eslint/daemon-lifecycle.test.ts` covering idle eviction, cross-worker LRU cap, `MION_MAX_DAEMONS=0`, both prespawn and `MION_LINT_PRESPAWN=0` paths, and real `mion` binary recovery.

