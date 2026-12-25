---
type: fix
spec: guidelines
size: medium
final-size: medium
status: done
created: 2026-12-25
---

# A union with `null` on an optional property is the same as a written one

## Size

medium: the checker builds the union itself, so the hand-built path goes away on both sides (id and projection), plus the
depth count and the optional parameter.

Final size: medium, as planned.

## Intent

`overrideValidate<string | null>` works on a required property and is silently ignored on an optional one. And a type that
refers to itself can get two ids: one through the written union, one through the optional spelling.

## Context

No prior discussion: found while shortening long type ids. Older than that change.

```ts
overrideValidate<string | null>((v) => v !== 'no');
createValidateFn<{x: string | null}>();  // runs the override
createValidateFn<{x?: string | null}>(); // does not: checks `v.x === null || typeof v.x === 'string'`
```

- TypeScript types an optional property as `string | null | undefined`. The walk drops `undefined` and builds the union of
  what is left by hand (`SyntheticUnionStructural`, `serializeSyntheticUnion`).
- A hand-built union skips two steps a written one gets: its id takes no override suffix, and its node no override.
- Optional parameters and optional tuple slots go through the same helpers. A tuple slot folded from two formats
  (`SlotFold`) has the same gap.
- The ids part once a type refers to itself. Each pair is one type and gets two ids:

```ts
interface A {t: [A | Least<3>] & [A | Least<5>]}  // Least<N>: a number with a minimum
interface B {t: [B | Least<5>]}
interface C {t: [unknown?] & (C | null)[]}
interface D {t: [(D | null)?]}
interface E {x: E | null}                         // [unknown?] & (E | null)[] and [(E | null)?], from outside too
```

- `interface T {y?: E | null; z: E | null}` holds two union nodes with the same members.
- `[(string | null)?] & [(string | null)?, ...unknown[]]` becomes `never`: the tuple merge cannot compare hand-built unions.

## Direction

- Best: the checker hands back a real union type for the members, and the hand-built path goes away. Check first if the
  compiler shim can export one.
- Else give the hand-built union both steps. Hard part: one inside a type that refers to itself
  (`interface A {next?: A | null}` with `overrideValidate<A | null>`), where the id has no final text yet.
- The implementer plans the details.

## Limits

- Ids do not move, except the groups listed under "Ids that move".

## Tests

- The override applies on an optional property, parameter and tuple slot, plain and inside a self-referencing type.
  Both call shapes.
- The required and the optional spelling share one union node, inside a self-referencing type too.
- Every pair above has one id, and the tuple merge above is `[(string | null)?]`.

## Docs

The overrides guide only if it says where an override applies.

## Done when

- The tests above pass.
- The simplify-comments pass ran on every touched source file, committed on its own.

## Plan: ask the checker for the type (approved 2026-12-25)

Three parts, one commit each, tests with each.

A. No type composed by hand.
- Two checker methods linked from our own file (`typeid/checker_shim.go`): `filterType` (drops `undefined` from an optional
  child, keeps the union's own name) and `getIntersectionType` (one tuple slot two tuples constrain).
- `SyntheticUnionStructural`, `serializeSyntheticUnion`, `SlotFold`, `boundedText` and the group bytes of the cycle ids go.
- A folded tuple slot is a checker type: the union of its arms, or the intersection of both sides.

B. A union is not a level of the depth limit.
- With A alone `{next?: C | null}` costs two levels per step, so a chain that builds at 63 today stops at 32.
- Only a node that is not a union counts, in the walk and in the emitted cycle text. All three spellings build at 64.

C. `(a?: string) => void` and `(a: string | undefined) => void` are two nodes and get two ids.
- They share one id today, so the first one seen wins. Same for `(...args: [a?: A])` against `(a?: A)`, which are one node.

Conditions set with the approval:
- Bump the disk cache format version: ids move.
- A test that fails loudly when a typescript-go bump renames or changes a linked method, and a line in the bump notes.
- The PR body lists every group of moved ids, from output-compare, and the `overrideValidate<boolean>` side effect.

Ids that move:
- a. A type that reaches itself through an optional nullable union or a folded slot.
- b. An optional `boolean | null`: takes the id of the written one.
- c. A tuple merge that was wrongly `never`, `[boolean]` with a formatted boolean included.
- d. A function type with an optional parameter.
- e. An optional union holding `void`: keeps `void`.
- f. An optional union with `null`, or a folded slot, that has an override: its id now carries the override.

Side effect: `overrideValidate<boolean>` no longer reaches `x?: boolean | null`. It never reached the written
`x: boolean | null` or `x?: boolean | string`.

Tests:
- Overrides on an optional property, parameter, tuple slot and folded slot, plain and in a loop, both call shapes.
- One union node for `{next?: N | null; other: N | null}`.
- Every pair above in `longTwins`, the tuple merge, optional `boolean | null` against the written one.
- Depth 64 builds and 65 is refused, for the three spellings of a chain.
- Two ids for the two function types, one for the rest spelling. A folded slot in the random cycles test.
- A Vitest override case on an optional property. The scriptc build takes the tuple cases by type only.

### What shipped

As planned, with these details:

- The depth change landed first, so no commit in between refuses a type that built before.
- The guard test pins the signature of each linked method in the checker's source: a rename fails the link, a changed
  signature would not. The bump notes are in `SETUP.md`, with a line in `ts-go-runtypes/AGENTS.md`.
- The id and the node read a parameter through the same functions, `typeid.IsOptionalParameter` and
  `typeid.RestTupleParameters`. A union of functions has parameters the checker builds itself: they keep their optional flag.
- With real checker unions the tuple fold needs no special case for `boolean`, so that went too.
- The random cycle test and the test on the first type walked used id limits of 0 and 60. A digest is 65 characters, so below that a digest is digested again and
  two copies of one type part. The new merge cases showed it. The lowest limit is now 65, as in the test beside it.
