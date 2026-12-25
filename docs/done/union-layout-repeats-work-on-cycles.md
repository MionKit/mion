---
type: fix
spec: full-plan
size: medium
final-size: complex
status: done
created: 2026-12-25
---

# A group of models that link to each other hangs the build

## Size

medium: one algorithm in the shared union layout and its tests.

Final: `complex`. The wire changes for one rare shape of union, where main wrote data it could not read back. The search
for walks of the same kind found several more to fix, and the new tests found three older bugs: a crash in
`rejectCircularRefs` and two type errors in the TypeScript output.

## Problem

Models that all refer to each other through `| null` make the build take longer and longer as the group grows. It
happens in default mode, as soon as the group reaches any runtype function.

```ts
interface M1 { id: string; r2: M2 | null; r3: M3 | null; r4: M4 | null; r5: M5 | null }
// M2 to M5 alike, each linked to the other four
createJsonEncoderFn<M1>(undefined, { strategy: 'compact' });
```

| Linked models | compact encoder alone | `getRunTypeId` alone |
| --- | --- | --- |
| 3 | 7 ms | |
| 4 | 120 ms | 121 ms |
| 5 | 1.7 s | 2.7 s |
| 6 | does not finish in 9 s | does not finish in 9 s |

`getRunTypeId` hangs too, as every type is asked whether only an encoder can report on it, which lays out every union.
A real schema of five tables with nullable relations both ways is enough. No warning says what is slow.

Counting type lookups instead of time, one layout of one union costs 532, 10,393 and 184,642 for 2, 3 and 4 models:
about 18 times more per model.

## Context

- A union is written to JSON bare, or as `[index, value]` when two of its members would be read back differently from
  the same JSON kind. So laying out a union needs the JSON kinds of its members, and of the values of the properties
  its object members share.
- Such a value can itself be a union. The layout asks for that union's kinds by laying it out in full, which asks for the
  unions inside it, and so on. A union that comes back to itself starts from "no kinds" and repeats, up to 8 times.
- An answer is remembered only when no guess about an outer union went into it. In a group where all link to all, nearly
  every answer has one, so nearly nothing is remembered and each path through the group is walked again, 8 times over at
  each level. A CPU profile puts 75% of the build there.
- The kinds decide the bytes on the wire. A wrong answer breaks clients built before the change.
- Two other walks repeat work the same way, though they are far cheaper per step: the check that union members in arrays
  and tuples hold nothing undeclared (doubles per level of `[T, T]`), and the check that a value is not plain data
  (about 8 times more per tuple in a group of linked tuples, 1.2 million steps at 9).

## Blockers

None.

## Design

**Unions that hold each other are settled as one group.** A union's kinds are worked out once per walker, which builds
one function. The first question collects the unions its merged props ask about, and the ones those ask about, and splits
them into groups that lead back to each other. Each group starts from "no kinds" and goes in rounds: every union is laid
out with the kinds of the round before, until a round changes nothing. A group that goes round in circles (8 rounds plus
one per union) then only adds kinds, which always ends. Reading a kind that is never written is safe.

- The answer no longer depends on which union is asked first, nor on the type ids. A server type with methods and its
  `DataOnly` twin on the client have different ids and must still agree.
- A merged prop with one candidate type, or with a discriminant that names the member, never needs a pair, so the unions
  it holds are not asked while kinds are worked out. An ordinary `Model | null` group has no such question at all.

**The two smaller walks remember what they finished.** The undeclared-keys check stops at the first "no", so every type
that finished stays "yes". The plain-data check reads each type once, and walks again only while a guess about a loop was
wrong.

**The encoder-only check** is made once per build and shared by all its types, so its answers are kept.

**The typed body probes** of the scriptc and TypeScript output share the yes/no answers about each type of the walker that
asks. Each still works out the kinds for itself. The printers of the wire types keep those answers for one text.

**The scriptc `uniqueItems` check** wrote the key of an item in place along every path: 5.8 MB for `L14[]`, where each `L`
holds the one below twice. It calls the shared function for such an item now, as it already did for items it cannot key.

**`rejectCircularRefs` finds every loop.** A union with no type of its own in the program (`b?: B | null`) was never
flagged circular. When a loop went back to such a union and not to the root type, no type in it was flagged, so the check
passed a cyclic value on and the validator or encoder ran out of stack. It is flagged now, by the same code for both
places that make such a union. Such a union is now a function of its own instead of being written in place, and
`printdecl` prints it as a named alias, as `b: B | null` already did.

**The TypeScript output of linked models type checks.** The first linked models in the scriptc suites
met two older gaps:

- A union arm that moves to a function of its own lost what its guard proved, so `v.file.id` failed on a `File | null`. It
  reads through the type of the member now, as the other members do: `(v.file as T_File).id`.
- A guard on a list narrowed the value to `any[]`, which the wire type of another union refused. It uses the helper that
  already prevents that (`untypedKindsGuard`).

## The wire

The behaviour corpus, the fixtures and the benchmark code write the same bytes. It changes only for compact, and only for
unions where all of this holds:

- several object members share an optional prop, with different types, one of them a union that leads back
- no discriminant names the member
- the types of that prop can together be a number, a boolean and null, so no value is left to stand for "absent"

There main laid out the same union in two ways, depending on which union was asked first, and could lose data:

```ts
type Tree = {a: Leaf} | {a?: Tree}
type Leaf = {a?: Leaf} | number | {a?: Leaf; b?: Date[]} | null | boolean | {a?: Tree}
// main, compact: the dates in `b` do not come back
```

Of 20,000 random groups made of that shape, 177 are laid out another way in compact. In 120 of them main's layouts
contradicted each other, and 22 of those lost data; the new way loses none. In the other 57 main was sound and the new
layout is another sound one. Of 20,000 ordinary random groups 1 differs, and it has that shape too. The keyed formats are
the same in all 40,000.

## Tests

- Step counts, never time: every union of a group of 2 to 20 linked models, both wire forms, and the contrived worst case
  where the kinds of each union decide all the others. Also shared tuples, linked tuples, the three typed
  body probes and the wire type printers.
- One encoder-only check asked about several roots, in every order.
- Random groups (the fuzz test): each is asked in every order in one shared build and gives the same layouts, and no prop
  is written bare when two of its types share a JSON kind and are read back differently, unless a discriminant names the
  member. The exact JSON of one linked pair is pinned, so a pair is never written without need. A wrong guess in the
  plain-data check is walked again.
- `circular_flag_test.go`: every loop has a flagged type, with both `getRunTypeId` call shapes.
- `repeated_types_test.go`: linked models, chains through unions and unique items stay small in every function,
  both inline modes, js and scriptc, both call shapes.
- `linkedUnions.test.ts`: linked models round trip in the three JSON strategies and `Tree` keeps its dates, in JS and in a
  scriptc binary. The two `CircularGuard` tables have a loop that never goes back to the root.

## Docs

None, because no public option or message changes.

## Out of scope

- The size of generated code and JSON Schema for types that repeat, and the type id computation: built in the fix this
  one sits on.

## Limits

- Groups of many unions without a discriminant, all optional and all sharing property names, still cost more than linear:
  1 million lookups for 10.
- A straight chain of more than about 30 linked models is refused with `marker-type-too-deep`, as before.

## Done when

- [x] The repro with 10 models builds, and its cost is held by step count tests.
- [x] The layout does not depend on the order of the questions.
- [x] behaviour-compare reports SAME, and every output-compare difference is explained in the PR.
- [x] Every other walk that follows paths was looked at and fixed.
- [x] Every Go and JS suite passes, lint and format clean.
- [x] The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
      committed on its own.
