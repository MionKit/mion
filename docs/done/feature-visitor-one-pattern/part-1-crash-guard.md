---
type: fix
spec: full-plan
size: small
final-size: small
status: done
created: 2026-12-17
---

# Visitor one pattern, part 1: stop the stack overflow on a self-nesting array in a union

Part 1 of the `feature-visitor-one-pattern` umbrella.

## Size

`small`: one cycle guard in one function, plus tests. Final: as sized.

## Problem

`atomicMemberExtraProof` (`tf/union_flat_layout.go:461`) followed `Array` / `TupleMember` children and `Tuple`
members with no guard, so `type T = T[]; type U = T | number`, `T[][]` and `[T, number?]` overflowed the stack in
every family that lays out the union (`buildFlatLayoutOnce`, and the noop predicates through
`unionMemberHidesKey`). It now calls `atomicExtraProofRecursive` with a path-scoped `onPath` set: a node already
on the path answers `false`, the safe answer `extraProofRecursive` gives on re-entry. Path-scoped, not
walk-scoped, so a repeated sibling (`[string[], string[]]`) still answers `true`.

## Plan

Done in #818: `atomicMemberExtraProof` became a wrapper over `atomicExtraProofRecursive(resolved, ctx, onPath)`,
which adds the node's id to `onPath` on entry, deletes it on return, and answers `false` for an id already there.

## Tests

Part 1 (in `tf/union_flat_layout_test.go`): `TestFamilies_RecursiveArrayUnionCompiles` runs the three shapes
through `Collect` for every `Families` row; `TestAtomicMemberExtraProof_CycleTerminates` calls the function
directly; `TestAtomicMemberExtraProof_RepeatedSiblingStaysTrue` pins `[string[], string[]]`. Gate: generated
output identical.

## Docs

None, because no user-facing behaviour changes.

## Out of scope

Every other walk's move onto the visitor pattern: parts 2-6.

## Done when

- The three shapes compile in every family; the repeated sibling still answers `true`.
- Generated output byte-identical to `main` otherwise.
- The simplify-comments pass ran on every touched source file, committed on its own.
