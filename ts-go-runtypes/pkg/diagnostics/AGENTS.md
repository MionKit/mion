# diagnostics: Levels

Read before adding a diagnostic code or picking its Level.

## ⚠️ Every diagnostic declares its Level

- A code declares one of FIVE levels in [catalog.go](catalog.go). `Register` panics without one.
- `Severity` is derived from the Level, never written.
- Why two error levels: "no code produced" and "code produced but broken" want opposite things from a consumer.
- Scope + `NestedExample` rules: [reflection/AGENTS.md](../reflection/AGENTS.md). Read before registering a code.

## Pick it: two questions, in order

1. If we let this through, does the build still produce the code for this?
2. If it does, is that code broken when it runs?

- No → `LevelError`.
- Yes and yes → `LevelRuntimeError`.
- Yes and no → `LevelWarning`.
- Yes and no, but the finding is documented behaviour or pure advice → `LevelInfo`.
  Documented behaviour, e.g.: a member with no data form left out.
- Yes, and a mion rule or flag refuses the usage (a purity rule, a format setting, a handler rule) → `LevelDevError`,
  even if the emitted function may throw. The dev keeps working. RuntimeError = broken output nothing refused
  (an always-throw root, a type that silently became `any`, a missing registration).

## What each Level means

- `LevelError`: no code produced for the thing (no cache entry, no injected id, no extracted body).
  - Consumer: stop. Never downgradeable, never silenceable.
  - A build halts. A dev server prints it + fails the transform of its file, so the overlay shows it.
- `LevelRuntimeError`: code IS written and it throws, or no longer checks what was asked for.
  - Consumer: report it. Every build lane halts (emitting + exiting non-zero is legitimate).
  - A dev server reports it and keeps running: the reason this level exists.
  - Stand one down: `downgradeErrors`, `@mion-expect-error` (removes it), `@mion-downgrade-error` (keeps it, no halt).
- `LevelDevError`: same handling as `LevelRuntimeError` (halts builds, dev server keeps running, downgradeable,
  silenceable). Only its name, rule (`mion/dev-error`) and docs differ. Wire value 5, appended.
- `LevelWarning`: worth knowing, nothing wrong, output may surprise (a clone sharing a value, a tag doing nothing).
  - Consumer: report it.
- `LevelInfo`: the documented behaviour, or advice. Never halts.
  - Consumer: hide it unless asked.
  - Asked = `levels: 'all'` plugin option or tsconfig key in a build, `mion/info` rule in the editor.
  - A dev server never prints it.

## Gotchas

- Question 1 is per-SITE, not per-build. Only `config-tsconfig-not-loaded` stops a whole run.
  - Every other fatal code leaves ONE thing unbuilt; the rest of the build proceeds.
  - Still "no output" for that thing → standing it down is meaningless: not halting buys a call that throws anyway.
  - Exception: `rpc-batch-*` codes are `LevelRuntimeError`. `batch()` without its id is a documented, typed runtime
    answer (`batch-missing-id`), the same one a client built without the plugin gets, not a broken call: the rest of
    the app and its single route calls run. Lowering one keeps a build going while a batch is being written.
  - `purefn-too-many-copied-types` is `LevelDevError`: over 20 types copied into one typed pure-fn module.
    A build fails so the size gets seen; dev keeps running.
  - Exception: `purefn-untyped-signature` + `purefn-signature-type-not-exported` are `LevelError` though the entry
    still ships, untyped. The owner rule: every pure fn has a written, importable signature, on every target.
- Read the emit path, not the intent. Answer question 1 from what the code does.
  - Pure-fn family was documented as fatal as a block and mostly is not.
  - Only `purefn-destructured-param` withholds output; a purity violation compiles + ships the offending body.
- Client middleware never set up = `LevelRuntimeError`, optional params included:
  `rpc-client-middleware-not-set-up`, `rpc-client-optional-middleware-not-set-up`.
  - Call still sends, but the middleware never gets its client half. One like route sync refuses every call without it.
  - Middleware with no params and no headers: never reported (client picks up its answer without a hook).
  - Exception: mion's own metadata middleware.
  - Recognised by its `@mionjs/router` declaration (`apimeta.routerDeclares`).
  - In a published API's `.d.ts` (inlines its type): by its handler naming `@mionjs/core`'s `FetchMetadataHandler`
    (`publishedFetchMetadata`).
  - `useFetchMetadata` sets it up; the fetching check owns it instead.
  - `rpc-client-no-metadata-route`: the API places none.
  - `rpc-client-fetch-not-set-up`: a fetching client never calls `useFetchMetadata`.
- Permissive validator is wrong only when the type was not actually `any`.
  - Author wrote `any` → accept-everything validator, as asked.
    `validate-any-accepts-all` / `validation-errors-any-accepts-all` are Info.
  - Type BECAME `any` (a name, import or lib failed to resolve) → `LevelRuntimeError`:
    `marker-any-from-unresolved-import`, `marker-any-from-unresolved-name`, `marker-temporal-lib-missing`,
    `config-lib-missing-base`.
  - `detectSilentAnyInGraph` tells the two apart.
- `Completeness` is deliberately NOT a level.
  - An unfinished-content code is a warning, and a gate that fails on unfinished content promotes this bit.
  - A gate keying on the level instead silently stops working.
