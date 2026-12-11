---
type: feature
spec: full-plan
status: ready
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

1. Count: `typeCopier.copies` holds one rendered text per copied declaration. Expose the count of copied symbols
   (`len(copier.names)`) from `typedPureFnCode` and keep it on `Entry` (`walker.go`, next to `TypedCode`).
2. Code: `purefn-too-many-copied-types` in `pkg/diagnostics/codes_purefn.go`, `Family: FamilyPureFn`,
   `Scope: ScopeNotSource`, `Level: LevelRuntimeError`. Headline names the pure fn, the count, the limit and the
   first copied names. Limit: one constant, 20, more than 20 copied types reports.
3. Level: the generated code works, so the two-question rule gives a warning. The project owner chose
   `LevelRuntimeError` so a build fails while dev keeps running. Add it to the documented exceptions in
   `pkg/diagnostics/AGENTS.md` (Gotchas, next to the `rpc-batch-*` exception). Standing it down works as for any
   runtime error (`@mion-downgrade-error`, `downgradeErrors`).
4. Emit at the registration call site from `buildPureFnEntry` (`walker.go`), like the purity codes. Built-in
   pure fns (`purefnids.Has`) never report.
5. Report only where typed text is used: the session writes typed modules (`EmitMode.EmitsTypes()`) or renders the
   pure-fn artifact (`renderPureFnArtifact`, which ships `typedCode`). A JS-only dev server or build drops it.
   Filter in the resolver where the pure-fn diagnostics leave `extractProgramPureFns` / `extractPureFnsForScan`.

## Tests

- Go, purefunctions: 21 copied types reports with the count and names; 20 does not; a chain (A uses B uses C ...)
  counts every link; a built-in never reports.
- Go, resolver: JS-only emit drops the code, `emitMode: 'ts'` keeps it; dev scan and build agree.
- Diagnostic example and nested example run through `TestDiagExamples_*`.
- JS: one vite plugin / compile test that a pure fn over the limit fails `mion compile --emit-mode ts` with the
  code, and builds once stood down with `@mion-downgrade-error`.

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
