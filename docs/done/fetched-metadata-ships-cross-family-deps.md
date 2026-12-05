---
type: fix
spec: full-plan
status: done
created: 2026-12-04
---

# Fetched route metadata ships every function a shipped function looks up

## Problem

A client that fetches route metadata at runtime gets each route's compiled checks from the server. For a route
whose params hold a union, a wrong value gives `unexpected-validation-error` instead of `validation-error`:

```
Could not validate params for Route or Middleware '<route>': Cannot read properties of undefined (reading 'fn')
```

The params `typeErrors` function looks up the union's validator with `utl.getRT('<id>')`. That validator is never
sent to the client. Found while building fixed-length tuples (a `bigint | string` param behind csrf).

Why (verified on main, pointers are hints, recheck before editing):

- Go records every lookup of a function from another family (`validate` looked up from `typeErrors`) only in
  `walker.CrossFamilyDeps`: `typefunctions/emitter.go:253-264` `registerRTLookup`, prefix gate in
  `walker.go:199-204,475-485`. Callers: `emitDepCall` (`emitter.go:278`), `validationerrors.go:870-873`
  (hard `<hash>.fn(v)` call: throws), `json_prepare.go:413-415` (`?.fn(v) ?? true`: on a fetched client the union
  silently picks the wrong member and encodes wrong).
- `cachegen/module.go:605-613`: the runtime tuple carries only `walker.RTDependencies`. Cross-family deps become
  build-time imports (`SoftDeps`, `:186-187,617`) and disk-cache `CrossFamilyRefs` (`diskcache/format.go:106-108`,
  rebuilt `module.go:679-687`). Bundled client modules load them through imports; the wire never sees them.
- Server: `rpc-router/src/lib/remoteMethods.ts:128-138` `serializeJitFn` and `:173-191`
  `getSerializableJitCompiler` follow only `rtDependencies` and `pureFnDependencies` (called from
  `middlewares/fetchMetadata.ts:72-86`).
- Client: `rpc-client/src/lib/clientMethodsMetadata.ts:332,444` → `addSerializedJitCaches`
  (`core/src/runtypes/mionAdapter.ts:121-151`). A never-shipped id stays missing.

## Plan

### 1. Cross-family lookups go into the runtime `rtDependencies` slot (user decision)

Anything a shipped function needs on the client is a dependency, whatever its family. So the emitted
`rtDependencies` slot lists same-family deps AND cross-family lookups. Nothing at runtime depends on the slot
holding one family only: it is never walked for init order or noop (`module.go:995`); its readers are the server
serializer, client eviction, the client restore and a test helper, and all of them want the full list.

What the merge must keep working:

- **Go build graph stays split.** Only the emitted tuple slot merges. `entry.Deps` (hard: a missing one drops the
  entry, `module.go:186-187`) keeps same-family deps only; cross-family stay `SoftDeps`. Merging there would make
  a cross-family miss cascade.
- **The server's `Jit function not found` guard stays strict** (`remoteMethods.ts:131`). A cross-family target can
  be absent at runtime: an unsupported member's validate entry is never rendered, and the json-prepare lookup
  (`?.fn(v) ?? true`) expects that. So Go lists a cross-family id in the slot only when its target entry is
  rendered (check how the graph knows: unsupported / pruned entries). Then every listed id exists on the server
  and the guard needs no exception. If that check cannot be made reliably in Go, stop and report.
- **Disk cache.** The stored tuple tail bakes the slot; cross-family ids are already drift-checked through `CrossFamilyRefs`
  on a hit (`module.go:679-687`). Update the `ChildRefs` comment (`diskcache/format.go:102`), which says the slot
  holds exactly `ChildRefs`.
- **Order and dedup**: same-family deps first, then cross-family, no duplicates.

### 2. Go (as built)

- Which cross-family target renders is only known once the graph is final (`resolver/dispatch.go`
  `collectEntryModules`: cross-family fixpoint, `Cascade`, `AddMissingStubs`, prune), after the tuple text is
  rendered and disk-cached. So the walk lists EVERY cross-family id (`typefunctions/module.go`
  `rtDependenciesSlot`), and a post-pass `typefunctions.DropUnrenderedLookups`, run right after the prune, drops the
  ones whose target is not a live `KindTypeFn`.
- The post-pass is structural, not a text rewrite: a live fn entry keeps its tuple tail before holes are cut
  (`Entry.FnArgs`); its cross-family ids are the SoftDeps that are fn entries (the rest are pure fns). The pass
  replaces the slot and re-renders through
  the same `renderFnArgs` a walk uses, so the bytes equal a walk that listed only the live targets (holes and the
  trimmed tail included).
- Disk cache: every entry, JSON composites included, stores that tail (`RTEntry.Args`) instead of the joined text. `FormatVersion` 27 -> 28; `packages/devtools/test/cache-disk.test.ts` pin updated.

### 3. JS

- No new field. `rpc-router/src/lib/remoteMethods.ts` `serializeJitFn` / `getSerializableJitCompiler`,
  `core/src/runtypes/mionAdapter.ts`, `rpc-client/src/lib/metadataEviction.ts` already follow `rtDependencies`:
  check each now ships, restores and keeps the cross-family entries. No cycle forms: only typeErrors and
  prepareForJson look up a validate family, and validate looks up nothing outside its own.
- Persisted client metadata (`rpc-client/src/lib/metadataStore.ts`): a server build change does not clear it (a
  stored row is reused while its `syncId`, which covers types only, matches), so `DB_VERSION` 1 -> 2; the upgrade
  handler drops the old store.

## Tests

- **Router** (`rpc-router/test/middlewares/fetchMetadata.spec.ts`, near the existing deps tests): a route
  `(ctx, value: {a: {n: bigint}} | {a: {s: string}})` (object members, so the JSON encoder looks up a validator
  too, not only the error function); fetch its metadata; for every served function, every
  `utl\.getRT(?:<[^>]*>)?\('([^']+)'\)` id of another family in its code is in `deps` or not registered on the
  server, and `rtDependencies` lists those ids; at least two families look one up. Must fail on main.
- **Client** (`rpc-client/test/client.spec.ts`, "Route validation errors"): `routes.echoStringOrDate(42 as any)`
  (`private-test-server/src/test-server.ts`) gives `validation-error` with its type errors. Before the call, assert
  the validate entry is not in the worker's RT cache (`getRTUtils().hasRTFn`), so a shared cache cannot hide the
  bug. Run it on main first: it must fail.
- A `mionAdapter` restore test and a `metadataEviction.spec.ts` case keeping a cross-family entry.
- `metadataStore.spec.ts`: a version-1 store is dropped on open.
- `cross_family_deps_test.go` `TestDropUnrenderedLookups`: an unrendered cross-family target is not listed; the post-pass output equals a
  walk listing only the live targets, empty slot included.
- **Go**: `union_verr_variant_test.go`, `cross_family_deps_test.go`: the rendered `rtDependencies` slot lists the
  validate hash; `entry.Deps` stays same-family only.
  `module_disk_crossfamily_test.go`: a disk-cache hit gives back the same slot, before and after the post-pass. Run the generated-code parity lanes.
- Marker API not touched: the marker test coverage rule does not apply.

## Docs

None, because nothing documented changes: fetched metadata just becomes complete.

## Out of scope

- JSON composite `getRT` lookups (`json_composite.go:181,238`): never on the wire (`core/src/routerUtils.ts:110-121`
  `getJitFnHashes` ships only validate, typeErrors, prepare/restore, formatTransform).
- Bundled client modules: they already import the cross-family deps.

## Done when

- Every function a shipped function looks up is shipped; a wrong union param on a fetched-metadata client gives
  `validation-error`; the json-prepare union lookup finds its validator.
- Router and client regression tests fail on main, pass after. Go slot, disk-cache and eviction tests pass.
- `pnpm test`, `pnpm run lint` green.
- The simplify-comments pass ran on every touched source file, committed on its own.
