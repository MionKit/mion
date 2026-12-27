---
type: fix
spec: guidelines
size: complex
final-size: complex
status: done
created: 2026-12-26
---

# The mock generator returns wrong values for some types

## Size

`complex`: many small fixes in one area (the runtime mock generator of run-types), but they change mock values, seeded
ones included, for the types listed below. One commit and one test per bug.

Final: `complex`. As planned: 28 rows, plus a review round that closed gaps the rows themselves had left.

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
| 17 | Object with a buffer member and `nonDataTypes` off: `{a: string; b: Uint8Array}`. The same for `Error`, `Blob`, `WeakMap` and a union with one of them and no data arm | the whole mock throws | the member is left out, as the guide says. An optional one keeps its presence draw and is always absent, like row 4 |
| 18 | Union arm whose members are all non-data: `{a: symbol} \| string` | the arm can be picked, giving `{a: Symbol()}` | that arm is never picked |
| 19 | Union arm that can never exist: `{a: never} \| string` | throws half the seeds | that arm is never picked |
| 20 | Union option that is not a whole number: `unionIndex: 0.5` | crashes inside the generator | the same clear range error as an index outside the union |
| 21 | Fixed slots with no repeats: `FormattedArray<[1 \| 2 \| 3, 1 \| 2 \| 3], {uniqueItems: true}>` | `[3]`, invalid 244 of 800. With `[string?, string?, number?]` a number can land in a text slot, 52 of 800 | a repeat is dropped only if it is a rest item or an optional slot at the very end; any other repeat makes the attempt fail and draw again |
| 22 | Nested record with a minimum size: `R[][]` with `type R = FormattedObject<Record<string, number>, {minProperties: 5}>` | throws for 197 of 200 seeds; `R` alone with `maxRandomItemsLength: 3` throws 200 of 200 | a top-up draw may make at least `minProperties` keys (not only the missing ones: each draw names its keys from `key0` again). The values keep the node's own cap |
| 23 | Renamed key that lands on a declared name: `{b?: number; [k: string]: string \| number \| undefined}`, `maxProperties: 1`, names `'b' \| 'c'` | `{b: 'A65UPpY6…'}`, invalid 17 of 200 | declared names are skipped when renaming |
| 24 | List of `never`: `never[]`, `[number, ...never[]]` | throws "Cannot mock never type." for 197 and 196 of 200 seeds; `never[]` with `arrayLength: 3` throws 200 of 200 | the list always has length 0, `arrayLength` or not. The length is still drawn, so later draws do not move |
| 25 | `maxItems` on a tuple: `FormattedArray<[boolean, ...string[], number], {maxItems: 3}>` | the end is cut, whatever sits there. `[string, string, string]` with `maxItems: 2` gives `['a', 'b']`, invalid 200 of 200. The first type is hidden by row 1 today (invalid 200 of 200); with only row 1 fixed it gives `[true, 'a', 'b']`, the number is gone, 775 of 800 | rest items are cut first, then optional slots at the end, never a required slot. Still too long → the attempt fails and draws again. The same for `maxProperties` on a tuple |
| 26 | Probability outside 0..1: `optionalProbability: 2`, or an entry as in `optionalPropertyProbability: {a: -1}` | throws only when a property picks that number: `{a: number}` 200 of 200, `{a?: number} \| string` 103 of 200. Accepted 200 of 200 by `string`, `number[]`, `[number, string?]` (also in its slot bag), and by `{a?: number}` for an entry of another name | always throws `optionalProbability must be between 0 and 1` when it is passed, for every type, used or not. `invalidLeafProbability` too, never checked today (2 acts like 1, -1 like 0), with its own name in the message |
| 27 | Empty collections of `never`: `Set<never>`, `Map<string, never>`, `Record<string, never>`, `{a: never}[]` | throws "Cannot mock never type." for 197 of 200 seeds | always empty. The size is still drawn, so later draws do not move, like row 24 |
| 28 | Absent optional property that `validate` wants missing, not `undefined`: `class E extends Error {}` through `stack`. (`{n: number; toString?: string}` was wrong too, #928 fixed it) | written as `{…, stack: undefined}`, which `validate` refuses: 106 of 200 seeds. The same mark sits on `cause` and on any optional member tagged `@nonEnumerable` | the key is left out, same draws |

### Decided with the owner

- 7: 0 counts as 1, at the root and in a slot. With a seed, slots drawn after such a slot change too. Rejected: throwing
  below 1, and counting only re-entries (every seeded recursive mock would change).
- 18 to 28: added on the owner's yes, 2026-12-26.
- 26: "if param is passed should be validated, whether it is later used or not is irrelevant".
- 14 and 15: recommended to the owner and covered by "fix the found bugs first".
- An absent optional property keeps its key holding `undefined`, as today. Not a bug to fix here, except row 28.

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
- 24: `never[]` with a minimum (`minItems: 1`) has no valid value: it still throws, now after 32 failed attempts, so a union
  tries its next arm.
- 27: the element can never exist, so there is nothing to put in. Use the same rule as 19 and 24 for "can never exist", one copy. A
  minimum above 0 (`minItems`, `minProperties`) still throws, like 24.
- 28: only names for which `validate` wants the key missing. Every other absent optional keeps its key with `undefined`.
- 21 and 25 meet in the same tuple code: repeats are dropped first, then the maximum is applied. In
  `[boolean, ...string[], number]` with a maximum of 3, `[true, 'a', 'b', 'c', 5]` becomes `[true, 'a', 5]`.
- 26: one check, where the options are read (`mergeMockOptions` in `createMockData.ts`), over the options that were passed:
  - at the factory and at the call. Wrong factory options throw from `createMockDataFn(…)` itself, not from the first
    mock, also when the call passes a good value over them;
  - `optionalProbability` and every own entry of `optionalPropertyProbability`, whether the type has that property or not;
  - every slot bag of `tupleOptions` and `paramsOptions`, at any depth, whether the slot exists or not. Remember the bags
    already seen: a bag may hold itself. The slot list may have empty places;
  - **`undefined` means "not passed": it never throws**, and keeps today's value. In the table it falls back to
    `optionalProbability`. As `optionalProbability` itself it replaces the default 0.5, so an optional is always present
    (200 of 200). A slot bag that does not name the option, `tupleOptions: [{}]`, reads as `undefined` too, so it must
    not throw;
  - `invalidLeafProbability` follows the same rules, root and slot bags;
  - `NaN` is not between 0 and 1, so it throws (today: always present, 200 of 200);
  - the check in the property arm goes away: the nesting only divides a checked number, so it stays in range.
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
- An explicit `optionalProbability: undefined` keeps meaning "always present" instead of the default 0.5, and so does a slot
  bag that does not name it. Reported only.
- A seeded Temporal `min: 'now'` starts at the seeded clock (November 2023), as the text and `Date` formats do, so
  `validate`, which reads the live clock, refuses it. The price of a value that repeats.
- A hook that answers only for one arm of a member that is a union of buffers (`ArrayBufferLike`) is not asked for that
  arm: only the member's own node is.
- Decided by the owner, 2026-12-27: `Record<string, Uint8Array>`, `Uint8Array[]` and `[string, Uint8Array?]` keep throwing
  with `nonDataTypes` off, and the mocking guide says so.
- Decided by the owner, 2026-12-27, fixed after this: `TF.Number<{min: 200000}>`, `TF.Number<{gt: 5; lt: 5.5}>`, and a bigint
  whose `gt` replaces a higher `min`. `integer: true` with `multipleOf: 1.5` needs no fix: the build refuses it.
- Found while building, reported only: `type A = string | FormattedArray<A[], {minItems: 5}>` runs away (over 3 million draws), on the
  code before this fix too.

## Docs

The mocking guide page (`container/website/content/02.runtypes/02.guide/07.mocking.md`), existing sections: what
`maxMockRecursion` 0 and 1 mean, that a probability outside 0 to 1 always
throws, and any line that the fixes make true or false. Nothing if every line already holds.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- Every row above gives the "should be" value, each with its own test and commit, or is reported as not reproducible.
- Seeded output changed only for the listed types and options, with the proof in the PR.
- Every mocking, validation and fuzz test passes.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Plan: fix the 28 rows (approved 2026-12-27)

Tried on main first: 25 rows seen failing as written. Differences: row 4 as written and half of row 28 do not fail (Q1, Q2).

### 1. Goal
`createMockDataFn<T>()` gives a value `validate<T>` accepts, same seed = same value, for the 28 rows. Done when: every row has its value, test and commit (or is reported as not reproducible); seeded output moved only for listed types, proof in the PR; mock, validation and fuzz tests pass; both simplify passes ran.

### 2. Size
Stays `complex`: many small fixes in TS plus one small Go rule. Not a feature part.

### 3. Change, in build order
All TS paths are in `packages/run-types/src/mocking/`. One commit per row unless said. "Draws" = random numbers taken from the seed. "Same" = none moves.

| Step | Row | Change | Draws |
| --- | --- | --- | --- |
| 0 | - | Before/after compare test tool and its record from main (see 7) | same |
| 1 | 19 | Go: new rule "can never exist" and a mark `noValue` on the node's row; union (`mockType.ts`) and `mockInvalid.ts` share one arm list | fewer arms, so these unions change |
| 2 | 18 | Go: mark `nonDataValue` from the EXISTING `reflection.ValueNonData`; same arm list | these unions change |
| 3 | 4 | optional property or slot whose child has `noValue`: presence still drawn, then absent | same where it did not throw |
| 4 | 24 | array and rest of `noValue`: length drawn, then 0 | same up to there; those types threw before |
| 5 | 27 | same for Set, Map (key or value), index signature, `{a: never}[]` | like 24 |
| 6 | 1 | tuple: each rest flattened where it sits. One helper "value index -> slot", also used by `childMatch.ts` and `mockInvalid.elemNodeAt` | same |
| 7 | 21 | repeats dropped only from rest items or optional slots at the very end, else the attempt fails | same per attempt, more attempts when one fails |
| 8 | 25 | then the maximum: rest items first, then optional end slots, never a required one, else the attempt fails. Also `maxProperties` | like 21 |
| 9 | 2 | statics skipped in `buildObjectLiteral` | change: the static is no longer drawn |
| 10 | 3 | index keys never overwrite a declared name, top-up included | same |
| 11 | 5 | table lookup by own key only | same |
| 12 | 6 | symbol-keyed property left out, its child still drawn | same |
| 13 | 14 | `__proto__` value drawn, never written (validate ignores that name), `invalid: true` copies too | same |
| 14 | 28 | absent optional with the `nonEnumerable` mark (`stack`): key left out | same |
| 15 | 17 | buffer member with `nonDataTypes` off left out; optional keeps its presence draw | same where it did not throw |
| 16 | 23 | rename skips declared names | change only when a rename hit one |
| 17 | 22 | a top-up draw may make up to `minProperties` keys; values keep the node's cap. A record inside itself keeps the shrunk size and fails at once when that is too small | only top-up draws |
| 18 | 7 | `Math.max(1, maxMockRecursion)`, root and slot | only for 0 or less |
| 19 | 8 | last level rules also at level 1, only for a node on a loop (`isRecursive`, follows only what a mock follows, remembered per node) | only looping types with maximum 0 or 1 |
| 20 | 9 | table entry counts as 0 at the last level (`nestLevel >= max`) | same count at that property, fewer below it |
| 21 | 10 | Promise timer carries only the nodes the mock was inside, for the recursion count, not the stack | same at the first level; from the second visit on the usual recursion shrinking applies |
| 22 | 11 | one helper `samplingError(message)`: plain `Error`, `name = 'MockSamplingError'`, messages unchanged; replaces class + prefix test | same, then the next arm is drawn instead of a throw |
| 23 | 12 | number, integer, bigint: value outside the bounds after snapping moves to the nearest multiple inside | same, values already inside do not move |
| 24 | 13 | bigint: one draw, spread over the real range | same; a range inside the safe numbers keeps its value. A one-sided bound past ±99999 gets a range as wide as the default one |
| 25 | 15 | registry keeps the built-in beside the user function; `undefined` runs the built-in | same without a user function |
| 26 | 16 | Temporal `now` from `random.now()`, in UTC under a seed, in the host's zone without one, as validate | the count can change next to a fixed date |
| 27 | 20 | also needs `Number.isInteger(unionIndex)`, same message | same |
| 28 | 26 | one check in `mergeMockOptions`, at factory and call, tables, slot bags at any depth, seen-set; check in the property arm goes | same |
| 29 | - | docs page | - |

**"Can never exist", one copy.** Needed by rows 4, 19, 24, 27. Lives in Go, `pkg/reflection/no_value.go`:
- `never` -> yes. Object or plain class -> yes if one required property (not static, method, symbol-keyed or `__proto__`) is yes. Union -> all arms yes. Tuple -> one required slot yes.
- Everything that can be empty -> no: array, rest, Set, Map, index signature, optional.
- A loop counts as "can exist".
- TS only reads the mark, with the existing `hasFlag`. Generated code can call the same Go function later.

**Row 6 answer.** A unique symbol cannot be reached at run time: the type data holds only its name (`'\xFE@tag'`), not the symbol value. So it is left out. `Symbol.iterator` could be reached, but validate and the encoders skip symbol keys too, so one rule for all.

**Go change and disk cache.** Rows 4, 18, 19, 24, 27 need Go. No cache version bump: only the type rows change, and those are always rendered fresh. The disk store is handed only to the type functions renderer (`resolver/render.go`, `Store: sess.rtStore`), and no validator or encoder text changes. If the build shows a cached entry changed, I bump to 51 and tell you.

**Shared commits.** None planned. 24 and 27 share the rule but touch different places.

### 4. Reuse and new
Reused: `ValueNonData`, the `flags` slot (as `encoderOnly` does), `hasFlag`, `structuralFormat` checks, `random.now()`, the walk pattern of `value_nondata.go`.

New:
- `no_value.go`, one kind walk with every kind listed and its row test. `ValueNonData` cannot answer it: it treats `{a: never}` as data on purpose.
- Two marks in the existing flags slot. No new slot in the wire.
- `samplingError.ts`: today recognition is a class plus a message prefix, which misses 3 kinds of failure.
- `isRecursive(node)` in TS: the row's `isCircular` counts loops through a method too, so it cannot answer. Not a kind
  switch: the question is the same for every kind.
- Small helpers: slot of a value index, options check, union arm list.
- No new public API, option or diagnostic.

### 5. History
- #935: mock sites keep their format transform. #928: validate treats an `undefined` own `toString` as absent, which is why half of row 28 is gone. eb9d853: `contains` over class items, same file as 11.
- These were one-type fixes. No earlier fix of any of the 28 rows was found, so none "did not hold".

### 6. Risks
- Seeded mocks change for listed types: on purpose, `behaviour-change` label, listed in the PR.
- Something unlisted moves: caught by the before/after compare.
- Type rows grow by a mark, only on rare nodes. Go tests that pin rows show it; I check that no other type's row changes.
- Build speed: the two rules run per node. Measured on the biggest suite before and after; if it shows, one shared walk per render.
- Row 26 throws where bad options were silently taken: breaking only for wrong options, owner decided. Release note line.
- Row 11 must not hide real errors: an empty schema, missing generator, user error and explicit `unionIndex` each get a test that still throws at once.
- scriptc (native build): plain `Error` with a name, no class; the scriptc lanes run it.
- No wire, validator or encoder change. No source read as text.

### 7. Tests
- `packages/run-types/test/suites/mocking/`, one file per topic (`mockNoValue`, `mockTuples`, `mockObjectKeys`, `mockRecursion`, `mockUnionFallback`, `mockNumberBounds`, `mockSeededNow`, `mockRegisteredFn`, `mockOptionsCheck`), and `features/mockPromiseTimer.test.ts` for delayed promises, registered in the scriptc lists. One block per row, seen failing first: 200 seeds checked with the generated validator, or the exact value or message.
- Both call shapes (`createMockDataFn<T>()` and value-first) wherever the value-first builders can write the type.
- `invalid: true` checks for 1, 2, 3, 6, 14, 18, 19.
- Go: row test for the new rule, loop cases, mark present and absent in the rendered row, both `getRunTypeId` shapes.
- No existing test moved, skipped or loosened. `mockSeed.test.ts` stays untouched.
- **Proof the rest did not move:** the same script on main and on the branch, over about 150 unlisted types (every kind, formats, recursion, Promise, options), 50 seeds each, recording the value AND the number of draws. Must be equal. Run locally, result in the PR, script not kept: it needs two versions of the code. The `behaviour-compare` CI job runs as well.

### 8. Docs
`07.mocking.md`, existing sections: `maxMockRecursion` 0 means 1 and what 1 does; probabilities outside 0..1 always throw; `invalidLeafProbability` too. I run the site and look at the page. The docs commit is not breaking, row 26 is.

### 9. Fuzzing
No new test: the type fuzz lanes already check "mock passes validate" over random types, and the seed lane checks "same seed, same value". The rows are exact cases, pinned one by one. I run both lanes longer once locally.

### 10. Questions
1. **Row 4** as written does not fail: `{a: number; b?: never}` gives `{a: 2011, b: undefined}` 200 of 200. Under this tsconfig TypeScript turns `b?: never` into `undefined`; `RT.optional(RT.never())` is fine too. `{a: number; b?: {x: never}}` does throw, 110 of 200. Recommended: fix and test that form.
2. **Row 28**: `{n: number; toString?: string}` is now valid 200 of 200, only `class E extends Error {}` fails (106). Recommended: fix `stack` only, by the `nonEnumerable` mark. That also leaves out an absent `cause` of an Error, whose `undefined` is accepted today. OK?
3. **Row 18, wider than its example**: the existing rule also drops `symbol[] | string`, `{p: Promise<number>} | string`. Validate drops those arms too, and `symbol[] | string` gives an invalid mock 103 of 200. Recommended: yes, one rule for all.
4. **Found, not listed**: number bounds beyond the default range. `TF.Number<{min: 200000}>` is invalid 200 of 200, `{max: -200000; integer: true}` too. Same cause as the one-sided bigint in row 13. Recommended: include, in its own commit.
5. **Found, not listed**: `TF.Number<{gt: 5; lt: 5.5}>` invalid 118 of 200 (gives 5.69): without `float` the bounds move by 1 and cross. Recommended: report only.
6. **Row 12, no multiple fits** (`min: 5; max: 9; multipleOf: 10`): no valid value exists. Recommended: keep today's value, no new error.
7. **Row 17 stays partial**: `Record<string, Uint8Array>` and `Uint8Array[]` still throw. The first is already a build error for validate. Recommended: report only.

### 11. Finish
Gate: `pnpm test`, Go tests, `pnpm run lint`, `pnpm run format`. Then review-pr, both simplify passes as own commits, `final-size`, `git mv` the todo into `docs/done/`, PR with `pre-publish-e2e`, `behaviour-change` and `website`, CI green, report with the time log.

### Approval notes

The supervising session approved the plan with these points:

- Row 4: fix `b?: {x: never}`, and test `b?: never` too, also with `exactOptionalPropertyTypes: true`.
- Row 28: only `stack` (and an absent `cause`). `toString` was fixed by #928, a test keeps it valid.
- Row 18: one rule, the arms validate drops. `nonDataTypes` on keeps what works today.
- Row 12, no multiple fits: keep today's value.
- Row 26: slot bags are checked for `invalidLeafProbability` too, `undefined` never throws, breaking for wrong options.
- Row 12 with a fraction (`0.1`, `0.25`): the moved value passes validate's own rounding.
- Row 14: the mock passes validate and its prototype is `Object.prototype`.
- A type held only by its own loop (`interface A {a: A}`) counts as "can exist": today's result is pinned.
- No cache version bump, proven: a warm cache from main and a cold build give the same output.
- The before and after compare covers every option, hooks, `invalid: true` and formats.
- Q4, Q5 and Q7 went to the owner, see Limits.

What shipped differently:

- `b?: never` keeps its `never` only with `strict: false`; in a strict project TypeScript hands over `undefined`, with
  `exactOptionalPropertyTypes` or not. The fix covers both.
- Row 11 covers every draw that can fail, the length draw of a text format and `contains` over a tuple included.
- A fractional `maxMockRecursion` counts its whole levels.
- Proof: 0 of 31,816 seeded values and draw counts differ for 194 unlisted types.
