---
type: feature
spec: guidelines
status: ready
created: 2026-12-08
---

# `scriptc` compile mode preset and guardrails

## Intent

Compiling a Mion project to a native binary with `scriptc` currently requires combining several flags and remembering
a set of informal rules (`--emit-mode ts`, `--fixed-tuples`, avoiding `strategy: 'mutate'`, avoiding `any` / `unknown`
in user data types, and preferring `createParseFn` / `createJsonParseFn` over `createRestoreFromJsonFn` on untrusted
input). A single `scriptc` compile mode (CLI flag + config option, e.g. `--target scriptc` / `target: 'scriptc'` or
`compileMode: 'scriptc'`) should configure Mion ideally for `scriptc` in one step and fail fast at compile time when
a project uses patterns that break native typing or force `scriptc` onto its slow dynamic path.

## Why

- **`strategy: 'mutate'` is useless in `scriptc`:** transforming a wire value in place (for example `string` to `Date`)
  is forbidden on typed objects in `scriptc`. Using union wire types (`string | Date`) triggers `SC6001` and copies
  the object on layout conversion anyway, while falling back to `any` loses native speed and type safety. Under
  `scriptc` mode, `clone` is the native fast-path strategy and `mutate` should be rejected at compile time.
- **`any` and `unknown` in user data types defeat native optimization:** `scriptc` compiles typed structs and typed
  `JSON.parse(s) as W_<id>` / `JSON.stringify(v)` to fast native code, but any `any` or `unknown` member in a user's
  schema drops that value onto the dynamic slow path. Catching `any` / `unknown` in user types at Mion compile time
  prevents silent performance regressions without touching generated `.mion/` internals (which still need `unknown`
  for untrusted inputs like `validate(v: unknown)` and `parse(v: unknown)`).
- **One knob instead of many:** setting `emitMode: 'ts'`, `fixedTuples: true`, and `clone` defaults together avoids
  misconfigured native builds.

## Direction

- **Preset option:** add a `scriptc` compile mode in `ts-go-runtypes/pkg/cli/config.go` and `cli.go` (and mirror it
  in JS config types in `packages/devtools/` / `packages/run-types/` if exposed). Turning it on enables:
  - `emitMode: 'ts'`
  - `fixedTuples: true`
  - `clone` as the default/required strategy for JSON and parse functions
  - Explicit conflicting flags (such as `--emit-mode js` alongside `scriptc` mode) should report a clear config error.
- **Compile-time diagnostics under `scriptc` mode** (follow `add-diagnostic` skill and `ts-go-runtypes/AGENTS.md`):
  - **Reject `strategy: 'mutate'`:** error at every call site (`createParseFn`, `createJsonParseFn`,
    `createJsonEncoderFn`, `createJsonDecoderFn`, `createPrepareForJsonFn`, `createRestoreFromJsonFn`) that requests
    `strategy: 'mutate'` when `scriptc` mode is active.
  - **Reject `any` and `unknown` in user data types:** emit a compile diagnostic when a type passed to a RunTypes
    factory contains `any` or `unknown` (check inside the Go resolver / reflection walk, never via a global `tsconfig`
    ban on generated `.mion/` files, which must still accept `unknown` inputs and emit valid strict TS). Decide in
    planning whether top-level `createValidateFn<unknown>()` / `Record<string, unknown>` needs an explicit opt-out or
    stays rejected under `scriptc` mode.
  - **`createRestoreFromJsonFn`:** decide in planning whether `scriptc` mode should emit a warning or error on
    `createRestoreFromJsonFn` (pointing users to `createParseFn` / `createJsonParseFn` for untrusted wire data) or
    keep it allowed for trusted internal JSON.
- **Tests:**
  - Go unit/integration tests for config resolution, conflicting flags, `mutate` diagnostic, `any`/`unknown`
    diagnostic on user types, and verifying generated `.mion/` modules still compile cleanly with `tsc` and `scriptc`.
  - JS CLI/devtools tests exercising the new flag/config option.
- **Docs:**
  - Update `container/website/content/02.runtypes/01.introduction/04.configuration.md` and
    `container/website/content/01.rpc/07.devtools/03.cli.md` with the new preset and its compile-time checks.
  - Run `docs-simplifier` and `comments-simplifier` subagents, committed separately.

## Out of scope

- Removing `strategy: 'mutate'` or `createRestoreFromJsonFn` outside `scriptc` mode (Node/Bun/Deno keep them).
- Changing `scriptc` compiler internals or router/client native compilation.

## Done when

- A single `scriptc` compile mode flag/config enables `emitMode: 'ts'` and `fixedTuples: true` together.
- Requesting `strategy: 'mutate'` or `any`/`unknown` in user data types under `scriptc` mode produces a clear
  compile-time diagnostic with tests.
- Docs are updated and simplified, `pnpm test`, Go tests, `pnpm run lint`, and `pnpm run check-format` are green.

## Plan: target scriptc preset and guardrails (approved 2026-12-09)

- **Option**: `target` (`'js' | 'scriptc'`, default `'js'`), exposed as CLI `--target`, tsconfig `plugins[].target`, and JS plugin option `target` in `@mionjs/devtools`.
- **Preset + conflicts**:
  - `target: 'scriptc'` defaults `emitMode` to `'ts'` and `fixedTuples` to `true` (`clone` is already Mion's default strategy).
  - Explicit conflicting settings alongside `target: 'scriptc'` (explicit `emitMode` other than `'ts'`, or explicit `fixedTuples: false`) fail fast with a clear config error.
- **Diagnostics** (under `FamilyMarker`, `LevelError`, refusing the site so no code is emitted):
  - `marker-scriptc-mutate-strategy` (`ScopeRoot`): rejects any call site requesting `strategy: 'mutate'` (or a mutate `fnKey`) when `target == 'scriptc'`.
  - `marker-scriptc-any-or-unknown` (`ScopeGraph`, with `Example` and `NestedExample`): rejects `any` and `unknown` anywhere in a user marker type (root or nested data positions, including `Record<string, unknown>`), while leaving generated `.mion/` internals untouched. Skipped if an unresolved-import/name/Temporal guard already fired on the site.
- **`createRestoreFromJsonFn`**: stays allowed under `target: 'scriptc'` for trusted internal JSON (with `clone` / `compact`; `mutate` rejected); docs recommend `createParseFn` / `createJsonParseFn` for untrusted wire data.
- **Tests**: Go CLI config + conflict tests, Go resolver paired static/reflect tests for both diagnostics + hash equivalence + strict TS / `scriptc` compilation check, `TestDiagExamples_*`, and JS devtools tests. No fuzzing (no cheap oracle / pure config + type-flag checks).
- **Docs**: update `04.configuration.md` and `03.cli.md`, inspect with `website-browser`, run `docs-simplifier` and `comments-simplifier`, reconcile and `git mv` to `docs/done/`.

