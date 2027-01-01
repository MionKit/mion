---
type: chore
spec: guidelines
size: small
status: ready
created: 2027-01-01
---

# Three small leftovers in how the compiler reads types

## Size

`small`: one wrong mark, one copy of TypeScript code that can go, and one rare setup where platform types are not
recognized. Only the last one changes what a user sees.

## Order

Any time after the breaking release.

## Intent

Fix it where it belongs, no dead work (owner, 2026-12-31).

## Context

Found while building the text types, 2027-01-01:

1. `Partial<string | null>` is marked `isCircular`, and it is not. Say first what the mark costs: a cycle check in the
   generated code, a wrong message, or nothing.
2. `mappedtype_shim.go` holds about 70 lines that copy what `checkerModifiersType` and `checkerHomomorphicVariable`
   (`typeid/checker_shim.go`) now give straight from TypeScript.
3. Found while fixing own types named as built-ins, 2027-01-01: with `libReplacement: true` and a package such as
   `@typescript/lib-dom`, `Blob` is read as plain data and not as a platform class. The question "does the platform
   declare this?" only knows TypeScript's own lib files. The built-in types already ask a question that also covers a
   replaced lib, and it may fit here.

## Direction

One commit each. Row 2 only if every id and every generated file stays the same. Row 3 changes only projects that
replace a lib.

## Docs

None.

## Done when

- `Partial<string | null>` carries no mark, pinned by a test.
- The copy is gone, and `output-compare` reports no difference.
- `Blob` gives the same id and the same result with the lib of TypeScript and with a replaced one.
- The simplify-comments pass ran on every touched source file, as its own commit.
