---
type: fix
spec: full-plan
size: medium
status: ready
created: 2026-12-25
---

# A group of models that link to each other hangs the build

## Size

`medium`: one algorithm in the shared union layout, two small walks of the same kind, and their tests. No output changes.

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

**Ask only when it matters.** The kinds a union writes come from its own members: `Model | null` writes an object, or an
array in compact, and null. The kinds of the unions held in its properties can change that in two cases only:

1. Compact, an optional shared property has several candidate types, no discriminant names the member, and the types use
   up every marker for "absent". Then whether the property is written as a pair decides if the object can travel as an
   array.
2. Every object member is written as is, so whether a shared property is a pair decides if the object is read back as is.

So the layout is split in two steps:

- Settle the union's own kinds. First work out, from its members alone, what it could write in each way its object can
  travel. All the same: done, no other union is looked at. Otherwise look at the shared properties, one at a time, and
  stop at the first that decides.
- A nested union is first asked what it surely writes and what it could write, both from its own members. Only if that
  leaves the question open are its exact kinds worked out.
- Then build the full layout once, with the own kinds known. No repeat of the whole layout.

The rule for a union that comes back to itself stays: start from no kinds, repeat, give up at 8 and read as every kind.

The separate question "can this union reach itself" is no longer needed and goes, with its memo.

**The two smaller walks** remember what they finished. The undeclared-keys check stops at the first "no", so every type
that finished as "yes" stays "yes" for that walk. For the plain-data check, an answer reached inside a loop is remembered
only when it does not lean on the loop guess.

**Why the wire stays the same.** The old way is kept as a frozen copy in the tests, and random groups of types are laid out
both ways and compared field by field. Prototype: 220,000 layouts, no difference. A few contrived groups of
several unions without a discriminant gave the old way a different answer depending on which union was asked first (5 in
80,000 random ones). There the test asks both ways from a fresh start, where they agree.

Expected cost, same count: 159, 636, 1,781 and 4,047 lookups for 2 to 5 models, 56,447 for 10.

## Tests

- Step counts, never time: one layout and one kinds question for groups of 2 to 20 models, both wire forms, each under a
  fixed bound. Same for a group of 5 unions without a discriminant, the worst case of the new way.
- Step counts for the two smaller walks: nested `[T, T]` and linked tuples.
- Old way against new on random groups, every field of the layout compared, both forms. Fixed seed, short by default, a
  longer run through the fuzz lane.
- End to end in the resolver: 8 linked models compile every encoder, decoder and parser, with both `getRunTypeId` call
  shapes, counted in steps.
- JS: 6 linked models round trip through each JSON strategy.
- `output-compare` and `behaviour-compare`: no difference.

## Docs

None, because no public behaviour, option or message changes.

## Fuzzing

The comparison test above is the fuzz test: random groups of objects, unions, arrays, tuples, classes and records, linked
at random, laid out the old way and the new.

## Out of scope

- The generated code of some groups grows with the number of paths too: a union with several object members, or a chain of
  `{a: T | null; b?: T | null}`, writes the nested body again on each path (14 levels: 10 MB). Same on main before this
  fix. Fixing it changes the output.
- `createJsonSchemaFn` writes a shared model again on each path, and `rejectCircularRefs` lists every path of a loop.
  Same reason.
- The type id computation, which has its own fix.

## Limits

- Groups of many unions without a discriminant, all optional and all sharing property names, still cost more than linear.

## Done when

- [ ] The repro with 10 models builds, and its cost is held by step count tests.
- [ ] The random comparison finds no difference with the old way.
- [ ] Both compare tools report the same output and the same behaviour.
- [ ] Every other walk that follows paths was looked at: fixed here, or written down.
- [ ] Every Go and JS suite passes, lint and format clean.
- [ ] The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
      committed on its own.
