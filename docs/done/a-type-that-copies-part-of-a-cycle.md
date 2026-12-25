---
type: fix
spec: guidelines
size: medium
final-size: medium
status: done
created: 2026-12-25
---

# A type that copies only part of a cycle gets the id of the original

## Size

medium: the step that gives a loop of types its ids, plus its tests.

Final size: medium, as sized. A second cause in how a tuple merge compares its slots came with it.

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

## Plan: compare a closing loop with the loops it points into (approved 2026-12-25)

A. Copies (`canonicalize.go`).
- A loop that points into its original is the same as it whole or not at all, because each of its types reaches all the
  others. So it takes the original's ids, or goes on exactly as before.
- Its text marks a finished loop's id as a slot, not as plain text. The refinement step then runs once over both loops.
- A check on the shape of the first type skips the refinement of a loop that cannot match.

B. Merges (`equaltypes.go`). The random test found a second cause:

```ts
interface A {f: [A | Least<3>] & [A | Least<5>]}  // Least<N>: a number with a minimum
interface B {f: [B | Least<3>] & [A | Least<5>]}  // the same type as A
```

- A merge asks "is B the same as Least<5>?" and first assumes yes. The wrong guess made "is B the same as A?" come out no.
- A merge can only give a tuple or never. An id that writes `?` for each of those is the same for equal types whatever the
  merges decide, so two such ids that differ tell two types apart before anything is assumed.

C. The disk cache format goes up by one.

Ids that move, with every type that holds one:
- a. A type that copies part of a loop and points into the original.
- b. A tuple merge that compares such copies, or wrongly dropped an arm or became `never`.

Side effects: such a merge validates instead of refusing every value, and an override of `A` reaches its copy `B`.

Limit that stays: two types that are the same only because another pair of the same loop differs inside a tuple are still
called different. That refuses too much, never too little, and is the same everywhere.

### What shipped

As planned, with two changes to B from the review:
- Only a merge of real tuples or arrays is written `?`. A tuple merged with an object, `[A] & {x: string}`, keeps its text.
- A tuple and `never` are still told apart by the older check, which runs before the new one.

The review also added a test for a copy that points into two loops.
