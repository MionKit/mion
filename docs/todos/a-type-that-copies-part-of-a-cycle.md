---
type: fix
spec: guidelines
size: medium
status: ready
created: 2026-12-25
---

# A type that copies only part of a cycle gets the id of the original

## Size

medium: the step that gives a loop of types its ids, plus its tests.

## Intent

Two spellings of one self-referencing type share an id only if each spelling refers to itself alone. A copy that also
refers to the original gets its own id, and merging the two then refuses every value.

## Context

No prior discussion: found by a review while shortening long type ids. Older than that change.

```ts
interface A {n: A; m: A}
interface B {n: B; m: A} // the same type as A, with its own id
type T = [A] & [B];      // never, must be [A]
```

- The order of a merge can show it too: with `interface B {t: [B]; u: B}`, `interface A {t: [A] & [B]; u: A}` gets B's id and
  `interface A {t: [B] & [A]; u: A}` does not.
- Cause: B's own loop closes after A's, and A's finished id is spelled inside it as if it were an unrelated type. The
  header of `typeid/canonicalize.go` describes it as a known gap.

## Direction

- When a loop closes, compare its types with the finished loops it points into, and reuse the id when they are the same.
- The implementer plans the details.

## Limits

- Ids of types that do not copy another one do not move.
- No walk order may decide an id.

## Tests

- The pairs above share an id, in both orders and both `getRunTypeId` call shapes.
- The random cycles test (`TestLongID_RandomCycles`) also draws copies that refer to the original.

## Docs

`typeid/AGENTS.md` and the header of `canonicalize.go`.

## Done when

- The tests above pass.
- The simplify-comments pass ran on every touched source file, committed on its own.
