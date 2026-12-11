---
type: feature
spec: full-plan
status: done
created: 2026-12-11
---

# Type served pure fns from a package's shipped `src` in a ts build

## Problem

Typed pure-fn text is built only under emit mode `ts`. `@mionjs/run-types` builds in js mode, so its
`mion-pure-fns/index.json` carries no `typedCode`, and a consumer's `ts` build typed every built-in it served
loosely. run-types now ships its `src/**/*.ts` (for scriptc), which holds the authors' types.

## As built

- `purefnindex` `typedCodeOf`: a served row takes the index's `typedCode`; failing that, in a typed session
  (`Host.Cache.Typed()`), the typed body from one typed extraction over the package's shipped `src`
  (`typedFromSource`, memoised per package index). A package shipping no `src` and a non-ts session stay loose.
- An id hashes its body, so a `src` that differs from the artifact names other ids and types none of the served ones.
- An extract error is reported as a `purefn-artifact-unreadable` warning and leaves the bodies loose.
- Found by review: `SetProgram` bound the index to the previous Program's per-file memo before resetting it; it now
  binds after the reset.
- Not done: building the typed program per demanded file instead of per package. One program per package per `ts`
  session, only when a served row lacks typed text, is the cost accepted here.

## Tests

- Go `purefnindex`: typed session types every built-in from the shipped `src` and reads it once; an untyped
  session never reads it; a changed `src` body stays loose.
- Go resolver: the isUUID module is typed in a `ts` build with `src`, loose in `ts` without it and in js.
  `SetProgram` binds the index to the fresh memo.
- JS `compile-cli-ts.test.ts`: `mion compile --emit-mode ts` over the in-repo run-types writes a typed isUUID module.
