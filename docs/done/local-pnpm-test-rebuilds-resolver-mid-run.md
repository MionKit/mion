---
type: fix
spec: guidelines
status: done
created: 2026-12-14
---

# Local `pnpm test` rebuilds the resolver mid-run, so the client lanes disagree

## Problem

`pnpm test` runs `packages/devtools/test/build-gate.test.ts` (project `devtools-core`) beside every other project.
Its `beforeAll` runs the authoritative build check (`scripts/core/build.mjs go extract digest`), which replaces
`mion-bin/mion` when its build ID differs from a reference build. `pretest` (`check:builds`) trusts a matching stamp
and keeps such a binary, e.g. one built by hand with `go -C ts-go-runtypes build -o ../mion-bin/mion ./cmd/mion`
(it carries `vcs.` state; build.mjs builds without it), the command `SETUP.md` gives.

The disk cache fingerprint folds in the binary's mtime and size (`diskcache/fingerprint.go`, `BinaryStamp`), so a
resolver started before the swap and one started after write different ids. The bundled client and its lane server
then disagree: 9 extra failures in `client`, `client-bundled` and `client-fixed-tuples` (api version mismatch,
`paramsJitHash` of `addToSet` differs, metadata fetched when the bundle should serve it). Each lane alone passes. Seen
2026-12-14, twice in a row; `pnpm run check:builds` after the hand build (stamp then rebuilt the binary) gave a clean
run.

CI is not affected: `ci.yml` runs `build-gate.test.ts` in `go-checks` and excludes it from the JS lanes.

## Fix

- Root `pnpm test` leaves `build-gate.test.ts` out, as CI's JS lanes do, and a package script runs it on its own
  (the command `go-checks` uses). Nothing in a JS run then replaces the binary under a live resolver.
- Test: a check over the root vitest config (or the `devtools-core` include) that `build-gate.test.ts` is not
  part of the default run.

## Plan: build-gate out of the root run (approved 2026-12-14)

- `packages/devtools/vitest.core.config.ts` excludes `test/build-gate.test.ts`.
- New `packages/devtools/vitest.build-gate.config.ts` runs only that file. It is not in the root `projects` list,
  like run-types' `vitest.converted.config.ts`, so `test:ci` batches stay as they are.
- Root `test:build-gate` + `pretest:build-gate` (`check:builds`), the `test:bun` pair's shape.
- CI keeps running the same tests: `ci.yml` go-checks and `release-gate.yml` (its full `pnpm test` included the file)
  call `pnpm run test:build-gate`. The JS lanes' `--exclude '**/build-gate.test.ts'` flags stay.
- Test: `test-batch-contracts.test.ts` checks that devtools-core excludes what the build-gate config includes, and
  that the root `projects` list does not name that config.
- Docs: `.agents/docs/testing.md` + `SETUP.md` name the script. No website page.
