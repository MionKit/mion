# diagnostics: Levels

Read before adding a diagnostic code or picking its Level.

## ⚠️ Every diagnostic declares its Level

- A code declares one of FIVE levels in [catalog.go](catalog.go). `Register` panics without one.
- `Severity` is derived from the Level, never written.
- Why three error levels: "no code produced", "your code is refused" and "output broken by something else"
  want different fixes from the user.
- Scope + `NestedExample` rules: [reflection/AGENTS.md](../reflection/AGENTS.md). Read before registering a code.

## Pick it: two questions, in order

1. If we let this through, does the build still produce the code for this? No → `LevelError`.
2. Is the fix a change to the code the user wrote at the reported site?
   - Yes → `LevelDevError`: a usage rule, a type mion cannot handle, or a flag refuses it.
     The refused part throws or falls back to defaults. E.g. a pure fn reading an outer variable,
     conflicting format params, a route without declared types.
   - No, output broken by setup, config, a dependency, a version or a mion bug → `LevelRuntimeError`.
     E.g. an unresolved import became `any`, Temporal lib missing, client/server version mismatch, internal-*.
   - Nothing to fix, expected behaviour to look at → `LevelWarning`. E.g. a non-serializable property skipped.
   - Nothing to fix, documented behaviour or advice → `LevelInfo`.
- Turning down a DevError or RuntimeError (`downgradeErrors`, `@mion-downgrade-error`, lint severity) is at the
  user's own risk: the emitted code may throw, break, or behave unexpectedly.

## What each Level means

- `LevelError`: no code produced for the thing (no cache entry, no injected id, no extracted body).
  - Consumer: stop. Never downgradeable, never silenceable.
  - A build halts. A dev server prints it + fails the transform of its file, so the overlay shows it.
- `LevelRuntimeError`: code IS written, and something outside the user's code breaks it.
  - Consumer: report it. Every build lane halts (emitting + exiting non-zero is legitimate).
  - A dev server reports it and keeps running: the reason this level exists.
  - Stand one down: `downgradeErrors`, `@mion-expect-error` (removes it), `@mion-downgrade-error` (keeps it, no halt).
- `LevelDevError`: same handling as `LevelRuntimeError` (halts builds, dev server keeps running, downgradeable,
  silenceable). Only its name, rule (`mion/dev-error`) and docs differ. Wire value 5, appended.
- `LevelWarning`: expected behaviour the user should look at (a skipped property, a clone sharing a value).
  - Consumer: report it.
- `LevelInfo`: the documented behaviour, or advice. Never halts.
  - Consumer: hide it unless asked.
  - Asked = `levels: 'all'` plugin option or tsconfig key in a build, `mion/info` rule in the editor.
  - A dev server never prints it.

## Gotchas

- Question 1 is per-SITE, not per-build. Only `config-tsconfig-not-loaded` stops a whole run.
  - Every other fatal code leaves ONE thing unbuilt; the rest of the build proceeds.
  - Still "no output" for that thing → standing it down is meaningless: not halting buys a call that throws anyway.
  - Exception: a dropped `rpc-batch-*` site still has output. `batch()` without its id is a documented, typed runtime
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
