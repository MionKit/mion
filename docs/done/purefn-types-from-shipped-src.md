---
type: feature
spec: full-plan
status: done
created: 2026-12-11
---

# Type served pure fns from a package's shipped `src` in a ts build

## Problem

Typed pure-fn text is built only under emit mode `ts`. `@mionjs/run-types` builds in js mode, so its
`mion-pure-fns/index.json` carries no `typedCode`, and a consumer's `ts` build (the scriptc target included) types
every built-in it serves loosely:

```ts
// served today: loose
function _isUUID(value, params) { ... }
// wanted: the author's types
function _isUUID(value: string, params: UUIDParams): boolean { ... }
```

run-types now ships its `src/**/*.ts` (for scriptc), which holds those types. Any other package shipping `src`
benefits the same way.

## Plan

1. `ts-go-runtypes/pkg/cachegen/purefnindex/purefnindex.go`, `PackageIndex.Row`: set `entry.TypedCode` from a new
   `typedCodeOf(id)` instead of `idx.typedCode[id]`.
   - The index's `typedCode` wins when present.
   - Else, only in a typed session (`store.host.Cache.Typed()`, i.e. emit mode ts), the typed body from one typed
     extraction over the package's shipped `src`: `ScanRegistrations(idx.Root, store.fs)` then `store.extract`
     (which already builds a typed side program when the session's cache is typed). Memoise the id -> typed body
     map on the `PackageIndex` (nil until first needed, empty non-nil when no `src`).
   - No `src`, or a non-ts session: loose, and the `src` is never read.
   - No body comparison is needed: an id hashes its body, so a `src` differing from the artifact names other ids.
   - An extract error: append an `ArtifactProblem` (surfaces as the `purefn-artifact-unreadable` warning), stay loose.
2. Bug found while prototyping, fix in the same PR: `resolver.go` `SetProgram` calls `sess.bindPureFnIndex()`
   before `sess.resetProgramMemos()`, which replaces `sess.pureFnFileCache`. The index then extracts through the
   previous Program's per-file memo. Bind after the reset. A test needs a way to read the bound host (for example
   `Store.Bound() Host`).
3. Cost accepted: one typed program per package per `ts` session, only when a served row lacks typed text. A
   per-file program (from `idx.rowFile[id]`) is a possible later saving, not needed now.

## Tests

- Go `purefnindex`, over `testfixtures.ShippedMarkerPackage()` behind a `recordingFS`:
  - first assert the fixture index has no `typedCode` (else the test proves nothing);
  - typed session: every built-in served typed, and no `src` read after the first `Row`;
  - untyped session: no file under `<root>/src` read, every row loose;
  - a `src` body edited (for example `isUUID`'s `value.length !== 36`): that row loose, the others typed.
- Go resolver, in `builtin_purefns_delivery_test.go` (share its uuid validator source): the isUUID module is typed
  in a `ts` build with the shipped `src` overlaid, loose in `ts` without it and in a js build.
- Go resolver internal: after `SetProgram`, the index is bound to the session's fresh `pureFnFileCache`.
- JS `packages/devtools/test/compile-cli-ts.test.ts`: `mion compile --emit-mode ts` over a `TF.UUIDv4` validator
  writes a module containing `_isUUID(value: string, params: UUIDParams): boolean`.
- Each test must fail with its guard removed.

## Docs

No page: the typed output just gets more precise. Record the behaviour in the done spec.

## Done when

- A consumer `ts` build types run-types' built-ins from its shipped `src`; js builds never read it.
- The `SetProgram` binding order is fixed and pinned.
- Go tests, `pnpm test`, CI green; the simplify-comments pass ran on every touched source file, committed alone.

## As built

- `purefnindex` `typedCodeOf`: a served row takes the index's `typedCode`; failing that, in a typed session
  (`Host.Cache.Typed()`), the typed body from one typed extraction over the package's shipped `src`
  (`typedFromSource`, memoised per package index). A package shipping no `src` and a non-ts session stay loose.
- An id hashes its body, so a `src` that differs from the artifact names other ids and types none of the served ones.
- An extract error leaves the bodies loose and is reported as a new runtime error, `purefn-src-untyped` (package +
  side program error; untyped rows can fail the typed module's type check), not `purefn-artifact-unreadable` as planned: that code says the artifact could not be read, while
  here it read fine and its rows are served. Pinned in `purefnindex` and by a resolver internal test.
- Found while prototyping: `SetProgram` bound the index to the previous Program's per-file memo before resetting it; it now
  binds after the reset.
- Not done: building the typed program per demanded file instead of per package. One program per package per `ts`
  session, only when a served row lacks typed text, is the cost accepted here.
