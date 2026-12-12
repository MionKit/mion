---
type: refactor
spec: guidelines
status: ready
created: 2026-12-12
---

# A `dev-error` diagnostic level, separate from runtime-error

## Intent

`LevelRuntimeError` (`ts-go-runtypes/pkg/diagnostics/catalog.go`) is used for two different things:

1. The generated code is broken when it runs: an always-throw factory, a type that silently became `any` (the
   unresolved-import / unresolved-name markers, a missing lib).
2. The compiler does not allow the type or usage (a rule or a flag refuses it), but still emits code so the dev
   keeps working.

The name only fits the first. Add a `dev-error` level for the second: it behaves exactly like runtime-error inside
(code is emitted, the build exits non-zero, same downgrade and silence rules), and only its name, docs and printed
word differ.

## Definition (owner-approved, 2026-12-12)

Deciding question: is the fix a change to the code the user wrote at the reported site?

- `error`: mion produced no code for this. Build fails; cannot be turned down.
- `dev-error`: yes. The user wrote something mion does not allow (a usage rule, a type it cannot handle, a flag such
  as `onlyDataTypes`). Code is still emitted so the dev keeps working; the refused part throws or falls back.
- `runtime-error`: no. What the user wrote is fine, but the emitted code is broken by something else: setup, config,
  dependencies, versions, or a mion bug.
- `warning`: not an error, but not "nothing is wrong" either: expected behaviour the dev should know about and look
  at, for example a non-serializable property skipped by a JSON function.
- `info`: documented behaviour or advice; hidden by default.

Turning down a dev-error or runtime-error is at the user's own risk: the emitted code may throw, break, or behave
unexpectedly. The docs say so.

## Direction

- Inventory every `LevelRuntimeError` code (about 113 references on 2026-12-12) and sort each into runtime-error or
  dev-error with a one-line reason. Send the table to the orchestrator for the owner before moving any code.
- Add the level in Go (`Level`, `severityOf`, the printed word; the level is numeric on the wire, so append a value,
  do not renumber) and on the JS side: `diagnosticCatalog.generated.ts` (`level` union), the lint routing
  (`packages/devtools/src/lint/diagnosticRouting.ts`, `RuleName`), the config validators that refuse downgrades, and
  anything that switches on the level. Check the docs site's diagnostics pages.
- Move the codes per the approved table. Behaviour (exit code, emitted code, downgrade, silence) unchanged; only
  the level name changes.
- Users who configured levels or silenced codes by level name: decide with the owner whether `runtime-error` rules
  also match `dev-error` for one release, or the change is listed as breaking.
- Docs: the diagnostics page explains both levels with an example each.

## Done when

- The level exists end to end (Go, generated catalog, lint routing, config validation, docs).
- Every former runtime-error code is classified per the approved table; behaviour unchanged.
- simplify-docs and simplify-comments passes, each its own commit.

## Plan: dev-error level (approved 2026-12-12)

- Go: `LevelDevError Level = 5` (appended), severity `error`, label `devError`. `Level.KeepsOutput()` (RuntimeError or
  DevError) drives `Downgradeable`, `Suppressible` and `downgradeErrors`, so behaviour is unchanged.
- JS: `Level.DevError = 5`, `keepsOutput(level)` in the halt rule, dev reporter and downgrade; lint rule `mion/dev-error`
  (default `error`); generated catalog union gets `devError`.
- Rule: a usage a mion rule or flag refuses, with code still produced, is a DevError, even when that function may throw.
  RuntimeError = broken output nothing refused (always-throw roots, a type that became `any`, a missing registration).
- Codes moved (21, owner approved): drizzle-mixed-types, format-no-js-runtime, format-pattern-timeout,
  format-pattern-unsafe, format-sample-conflict, format-sample-mismatch, format-sample-out-of-bounds,
  format-sample-generation-failed, format-generator-invalid, purefn-forbidden-construct, purefn-uses-dynamic-import,
  purefn-uses-yield, purefn-src-untyped, purefn-too-many-copied-types, rpc-client-imports-server-value,
  rpc-client-types-not-built-by-mion, rpc-handler-throws, rpc-handler-returns-non-rpc-error,
  rpc-handler-missing-param-type, rpc-handler-missing-return-type, unknown-keys-shared-value-refused.
- Config: breaking, no alias. Lint config or disable comments naming `mion/runtime-error` no longer cover the moved
  codes; they report under `mion/dev-error`. `downgradeErrors` and the directive comments name codes, so they keep working.
- Docs: error-levels page (DevError column + one example each), both lint pages, level cards and catalog badges.
