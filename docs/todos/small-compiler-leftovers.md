---
type: chore
spec: guidelines
size: small
status: ready
created: 2027-01-01
---

# Two small leftovers in how the compiler reads types

## Size

`small`: one wrong mark and one copy of TypeScript code that can go. No change a user can see.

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

## Direction

One commit each. Row 2 only if every id and every generated file stays the same.

## Docs

None.

## Done when

- `Partial<string | null>` carries no mark, pinned by a test.
- The copy is gone, and `output-compare` reports no difference.
- The simplify-comments pass ran on every touched source file, as its own commit.
