---
type: fix
spec: guidelines
size: complex
status: ready
created: 2026-12-26
---

# The mock generator returns wrong values for some types

## Size

`complex`: many small fixes in one area (the runtime mock generator of run-types), but they change mock values, seeded
ones included, for the types listed below. One commit and one test per bug.

## Intent

`createMockDataFn<T>()` promises a value that `validate<T>` accepts, the same one for the same seed. For the types below
it does not. Fix each in the current runtime generator (the mock walker), with the smallest fix for that bug.

Why now: the walker will be replaced by generated mock functions, and each of them is checked against the walker, value by
value, for the same seed. Owner, 2026-12-26: "fix the found bugs first, then start other parts". A correct walker makes
that check exact, with no list of known wrong values.

## Context

- Every bug was found on 2026-12-26 while planning the generated functions. Reproduced on the walker unless noted.
  Reproduce each one first. One that does not reproduce → report it, do not force a change.
- Owner rules: "A bug fix found on the way is only the smallest fix for that bug." Anything else found is described to the
  owner with a tiny example, not built.
- Seeded output may change **only for the types and options listed here**. For every other type the draws, their order and
  the values stay exactly as they are (`mockSeed.test.ts` pins some of them).
- Prefer a fix that keeps the draws and changes only the resulting value. Where the draws must change, say so in the PR.

### The bugs

| #  | Type or option | Today | Should be |
| -- | --- | --- | --- |
| 1  | Tuple with items after its rest: `[boolean, ...string[], number]` | `[true, [], 81]` | the rest flattened where it sits, `[true, 81]`, same draws |
| 2  | Class with a static member: `class A {static n = 1; n = 'x'}` | `{n: 274}`, statics written as fields | statics left out |
| 3  | Index key equal to a declared name: `{key0: 'lit'; [k: string]: string}` | `{key0: 'a'}` | the declared property wins (also `{0: 'x'; [n: number]: string}`) |
| 4  | Optional `never`: `{a: number; b?: never}` | throws "Cannot mock never type." about half the time | `b` is always absent (written like any other absent optional), the presence draw is kept |
| 5  | `{toString?: string}` with any `optionalPropertyProbability` table, even `{other: 1}` | always present: the lookup finds the inherited `toString` | only the table's own keys count |
| 6  | Property named by a unique symbol: `{[tag]: string}` | written under an internal text key (`'þ@tag'`) | written under the symbol, or left out if the symbol cannot be reached at run time: settle it in the plan |
| 7  | `maxMockRecursion: 0` | `undefined` for any type, also per tuple slot through `tupleOptions` | 0 means the same as 1 |
| 8  | `maxMockRecursion: 1` on `interface Tree {kids: Tree[]}` | `{kids: [undefined, ...]}`, 195 of 200 invalid | the last level's rules apply at level 1 too: `{kids: []}` |
| 9  | `optionalPropertyProbability` at the last level: `interface X {a?: {b: X}}`, maximum 2, `{a: 1}` | never set to zero (its check cannot be reached), 512 of 2000 invalid | zero at the last level, like `optionalProbability` |
| 10 | Self-referencing Promise: `interface Loop {p: Promise<Loop>; n: number}` | a new timer each time one fires, 420 in 500 ms, never ends | the recursion count survives the timer, so it ends at `maxMockRecursion` |
| 11 | Union with an arm whose sampling failed: `FormattedArray<(1 \| 2)[], {minItems: 5; uniqueItems: true}> \| string` | throws 103 of 200 seeds | the next arm is tried after every kind of sampling failure: 32 failed attempts, too few distinct values, contradictory `contains` |
| 12 | `multipleOf` or whole-number bounds: `TF.Number<{min: 5; max: 12; multipleOf: 10}>` | `0`, invalid 142 of 200 | inside the bounds. Also the integer and bigint forms |
| 13 | Bigint bounds above the safe number range: `{min: 9100000000000000000n}` | always below the minimum | inside the bounds |
| 14 | Property named `__proto__` holding an object: `{['__proto__']: {x: number}; a: number}` | the mock's prototype is swapped, `mock.x` is a number | the prototype is left alone, same draws |
| 15 | Function from `registerMockingFunction` that returns `undefined` | random text, although the guide says it defers to the built-in mock | the built-in mock of that format runs |
| 16 | Temporal with a `now` bound and a seed | reads the live clock, so seed 1 gives two different values | uses the seeded clock, as the text and `Date` formats do |
| 17 | Object with a buffer member and `nonDataTypes` off: `{a: string; b: Uint8Array}` | the whole mock throws | the member is left out, as the guide says. An optional one keeps its presence draw and is always absent, like row 4 |
| 18 | Union arm whose members are all non-data: `{a: symbol} \| string` | the arm can be picked, giving `{a: Symbol()}` | that arm is never picked |
| 19 | Union arm that can never exist: `{a: never} \| string` | throws half the seeds | that arm is never picked |
| 20 | Union option that is not a whole number: `unionIndex: 0.5` | crashes inside the generator | the same clear range error as an index outside the union |
| 21 | Fixed slots with no repeats: `FormattedArray<[1 \| 2 \| 3, 1 \| 2 \| 3], {uniqueItems: true}>` | `[3]`, invalid 244 of 800. With `[string?, string?, number?]` a number can land in a text slot, 52 of 800 | a repeat is dropped only if it is a rest item or an optional slot at the very end; any other repeat makes the attempt fail and draw again |
| 22 | Nested record with a minimum size: `R[][]` with `type R = FormattedObject<Record<string, number>, {minProperties: 5}>` | throws for 197 of 200 seeds; `R` alone with `maxRandomItemsLength: 3` throws 200 of 200 | a top-up draw may make at least `minProperties` keys (not only the missing ones: each draw names its keys from `key0` again). The values keep the node's own cap |
| 23 | Renamed key that lands on a declared name: `{b?: number; [k: string]: string \| number \| undefined}`, `maxProperties: 1`, names `'b' \| 'c'` | `{b: 'A65UPpY6…'}`, invalid 17 of 200 | declared names are skipped when renaming |

### Decided with the owner

- 7: 0 counts as 1, at the root and in a slot. With a seed, slots drawn after such a slot change too. Rejected: throwing
  below 1, and counting only re-entries (every seeded recursive mock would change).
- 18 to 23: added on the owner's yes, 2026-12-26.
- 14 and 15: recommended to the owner and covered by "fix the found bugs first".
- An absent optional property keeps its key holding `undefined`, as today. Not a bug to fix here.

## Direction

- One commit per bug, each with a test that fails before it. Where the bug is an invalid mock, the test mocks 200 seeds
  and checks each value with the generated validator.
- 11: the walker recognises a sampling failure by an error class or a message prefix. Give every sampling failure one
  way to be recognised, and keep the messages (tests match them). A provably empty schema, a missing generator or a user
  error is not a sampling failure and still throws at once. An explicit `unionIndex` keeps its no-fallback rule.
- 10 and 7 to 9 meet in the same recursion code: do them together, in separate commits.
- 7 and 8: only types that recurse change. `number[]` with a maximum of 0 or 1 keeps the value it has today with 1
  (`[1943]`), it does not become `[]`.
  "Recurses" counts only what a mock follows, so not a method's own types: `interface F {clone(): F; tags: string[]}` does
  not recurse and its `tags` stay as they are.
- 10: only the recursion count goes through the timer, never the whole stack: the stack also shrinks nested lists, so
  carrying it would change seeded values of types that do not recurse (`Promise<number[][]>[]`).
- 18 and 19: one list, with such arms removed, as `string | symbol` already does today. `unionIndex` counts in that list:
  for `{a: never} | string | number`, 1 is `number`. When every arm is such an arm, keep today's behaviour and report it.
  Recommended for 19: the build marks an arm that can never exist, beside the mark for non-data arms, so there is one
  copy of the rule.
- 1, 2, 3, 6 and 14 may also change `invalid: true` mocks, which start from a valid one: check them.
- Prove the rest did not move: compare seeded output before and after over a wide set of types not listed here, and use
  the job that compares behaviour with the base (it needs its label when values change on purpose).
- The implementer plans the details.

## Limits

- A union that recurses through required members (`type Expr = {k: 'lit'; v: number} | {k: 'add'; l: Expr; r: Expr}`)
  still gives an invalid mock when it reaches the last level, 267 of 2000 with default options. It needs its own design.
- A format transform is still not applied to a nested value, `contains` and key rules still use the loose check, and
  `invalid: true` can still return a valid value. All three are fixed with the generated mock functions.
- Not decided by the owner, so not touched, reported only: a hook whose `root` is `undefined` never runs; an index
  signature node asks the hook for a value; `Blob`, `Error` and `WeakMap` mock as a `Uint8Array` with `nonDataTypes` on;
  Promise and symbol members are written with `nonDataTypes` off; open-ended Temporal bounds stay within microseconds of
  the bound.

## Docs

The mocking guide page (`container/website/content/02.runtypes/02.guide/07.mocking.md`), existing sections: what
`maxMockRecursion` 0 and 1 mean, and any line that the fixes make true or false. Nothing if every line already holds.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- Every row above gives the "should be" value, each with its own test and commit, or is reported as not reproducible.
- Seeded output changed only for the listed types and options, with the proof in the PR.
- Every mocking, validation and fuzz test passes.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
