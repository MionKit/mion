---
type: fix
spec: guidelines
size: small
status: ready
created: 2026-12-25
---

# A union with `null` on an optional property is the same as a written one

## Size

small: one helper on each side, id and projection, unless the checker can build the union itself (see Direction).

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

- Ids do not move, except those of a pair above that must become one.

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
