---
type: feature
spec: full-plan
status: done
created: 2026-12-11
---

# Report a pure function that copies too many types into its typed module

## Problem

A typed pure-function module copies every `type` / `interface` the pure function names from outside its body,
and every type those name in turn (`ts-go-runtypes/pkg/cachegen/purefunctions/typedtext.go`, `localName` /
`renderDeclaration`). Nothing bounds it. A parameter typed with a large project model or a package type
(a web framework's `Request`) can pull in hundreds of declarations, copied again into each pure function that
uses it, and the user never sees it. Built-ins top out at 6 copies (`matchesCardNetwork`).

## Plan

1. Count: `typeCopier.copied` lists each copied symbol's local name in copy order; `typedPureFnCode` returns it
   next to the text. Nothing is kept on `Entry`: `buildPureFnEntry` checks it in place.
2. Code: `purefn-too-many-copied-types` in `pkg/diagnostics/codes_purefn.go`, `Family: FamilyPureFn`,
   `Scope: ScopeNotSource`, `Level: LevelRuntimeError`. Headline names the pure fn, the count, the limit and the
   first copied names. Limit: one constant, 20, more than 20 copied types reports.
3. Level: the generated code works, so the two-question rule gives a warning. The project owner chose
   `LevelRuntimeError` so a build fails while dev keeps running. Add it to the documented exceptions in
   `pkg/diagnostics/AGENTS.md` (Gotchas, next to the `rpc-batch-*` exception). Standing it down works as for any
   runtime error (`@mion-downgrade-error`, `downgradeErrors`).
4. Emit at the registration call site from `buildPureFnEntry` (`walker.go`), like the purity codes. Built-in
   pure fns (`purefnids.Has`) never report.
5. Typed text exists only under emit mode ts. `purefunctions.NewFileCache(typed)` decides: the session passes
   `EmitMode.EmitsTypes()`, so a js build computes no `TypedCode`, copies no type and cannot report the code. The
   pure-fn artifact of a js build carries no `typedCode` either; how published packages ship types is a separate
   todo. A side program opening an installed package's sources follows the session (`SideProgram.Typed`).
6. A stand-down comment in a js build is not judged unused: the row is `Raised: RaisedTypedEmit`, which a non-ts
   session lists in its `PassScope.Lacks`.

## Tests

- Go, purefunctions: 21 copied types (a chain, every link counted) reports with the count and names; 20 does not;
  an untyped cache builds no typed text and never reports.
- Go, purefnindex: a typed pass over the built-ins' sources types every one and reports nothing.
- Go, resolver: js emit (nameless or named package) neither reports nor ships `typedCode`; ts does both; dev scan
  and build agree. Both stand-down comments work under ts and are not reported unused under js.
- No catalog Example: it needs 21 types and a typed build, which the example scan does not run.
- JS (`compile-cli-ts.test.ts`): a pure fn over the limit fails `mion compile --emit-mode ts` with the code,
  builds under `--emit-mode both`, and builds once stood down with either comment.

## Docs

- `container/website/content/02.runtypes/02.guide/09.pure-functions.md`, existing section "Pure Function Rules":
  one line on the limit and what to do (declare a small local type with the fields the function reads).
- The diagnostics catalog page regenerates from the code row (`pnpm miondevx core codegen all`).

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Out of scope

- A configurable limit.
- Treating `node_modules` types differently from project types.
- A new diagnostic level for "fails the build, not dev".

## Done when

- A pure fn copying more than 20 types fails a typed build with `purefn-too-many-copied-types`; dev keeps running.
- Go tests and `pnpm test` pass; CI green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
