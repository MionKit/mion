---
type: fix
spec: guidelines
size: medium
status: ready
created: 2026-12-24
---

# `--inline-mode allInternal` writes a 59 MB function for a three field class

## Size

`medium`: one rule in the Go resolver (when a child is written inline) plus tests; the hard part is picking the bound.

## Intent

Stop one tiny type from generating a function of tens of megabytes. Today it can fill the disk, slow the build and crash
the engine that loads it.

## Context

No prior discussion: found while building the same behaviour check, on `main`, not caused by it. Verified:

- `DataOnly<T>` has a depth limit (12 by default), so TypeScript can finish on types that hold themselves. For an
  interface or a type alias the result closes on itself: one small function. For a **class** it does not: every level is
  a type of its own, 12 in a row, and the last one falls back to the class itself.
- In the default inline mode each level is a function of its own: 13 files, about 4 KB. Fine.
- In `allInternal` every level is written into its parent. Each field that holds the class multiplies the text:

  ```ts
  declare class C {a: C; b: C}          // 2 fields: 0.5 MB
  declare class D {a: D; b: D; c: D}    // 3 fields: 59 MB, and 4 fields would be gigabytes
  createValidateFn<DataOnly<C>>();
  ```

- Running the 59 MB function crashes Node: `FATAL ERROR: Zone Allocation failed - process out of memory`, while V8
  optimises it.
- Re-check: compile each line above with `mion compile --emit-mode code --inline-mode allInternal` and add up the
  generated files; the interface version stays at 225 bytes.
- `allInternal` is an opt-in flag, so a default build is not affected.

## Direction

The implementer plans the details. Two ideas, not exclusive:

- a bound on what is written inline in `allInternal` (depth or size); past it the child stays a function of its own;
- the projection of a class closing on itself as an interface's does, which would also give the default mode one function
  in place of 13.

## Limits

A bound changes which functions a build ships in `allInternal`, not what they answer.

## Docs

None, unless the flag's help text states the bound.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- The two classes above compile to a few KB in every inline mode, and answer the same as before.
- The behaviour check's corpus, which stops `DataOnly` at depth 3 because of this, uses its default depth again.
- Go tests pin the size of the generated code for both.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
