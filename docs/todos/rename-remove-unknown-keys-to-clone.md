---
type: chore
spec: guidelines
status: ready
created: 2026-12-09
---

# Rename `createRemoveUnknownKeysFn` to `createCloneFn`

## Intent

Rename `createRemoveUnknownKeysFn` (and its companion types, override helper, Go/JS operation names, tests, and
docs) to `createCloneFn`. The function always clones (never mutates): in Node/JS it clones an object while stripping
unknown keys, and in `scriptc` it builds a single-pass typed native struct (`const _r: T_<id> = { ... }`), turning a
validated dynamic `unknown` value into a fast native struct.

## Rules

- Follow the root `AGENTS.md` rule **A removed thing leaves NO trace**:
  - No alias, fallback, deprecation shim, or "renamed to `createCloneFn`" message.
  - No remaining doc, comment, skill, test, or website page naming the old function or type names (history stays in
    git, `docs/done/`, and `CHANGELOG.md` only).

## Direction

- **Public JS API (`packages/run-types/`):**
  - Rename `createRemoveUnknownKeysFn` -> `createCloneFn`, `RemoveUnknownKeysFn` -> `CloneFn`,
    `RemoveUnknownKeysOptions` -> `CloneOptions`, `overrideRemoveUnknownKeys` -> `overrideClone` (and any matching
    `RTFunctionByKey` / entryTuple / metadata keys).
  - Update all callers across `packages/` (including `packages/private-examples/` and `packages/run-types/test/`).
- **Go compiler (`ts-go-runtypes/`):**
  - Rename the operation, emitter, override registration, marker scanner names, diagnostics, and tests consistently.
  - Run `pnpm miondevx core codegen all` and rebuild `mion-bin/mion` + `@mionjs/devtools` dist.
- **Website & docs (`container/website/content/`):**
  - Update every website page and example referencing the function (including the compiled functions catalog).
  - Document `createCloneFn<T>()` on the RunTypes `scriptc` guide page
    (`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`) as the built-in way to turn a validated
    non-JSON `unknown` value into a fast native `T` struct in `scriptc` (and clone + strip unknown keys in JS).
  - Run `docs-simplifier` and `comments-simplifier` subagents in separate commits.
- **CI labels:** attach `website` and `pre-publish-e2e` (public API rename).

## Out of scope

- Changing runtime cloning semantics or adding a `mutate` strategy to `createCloneFn`.

## Done when

- `createCloneFn` replaces `createRemoveUnknownKeysFn` everywhere in Go, JS, tests, and docs with zero trace of the
  old name outside git history / `docs/done/` / `CHANGELOG.md`.
- `06.native-scriptc.md` documents `createCloneFn<T>()` for turning validated `unknown` values into fast native
  structs.
- `pnpm test`, Go tests, `scriptc-suites`, `website`, `pre-publish-e2e`, `pnpm run lint`, and
  `pnpm run check-format` are green.
