---
type: feature
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-26
---

# Generated mocks part 7d: count bounds, `uniqueItems` and `closed`, with the 32 attempts

## Size

`complex`: one PR across Go and TS. It adds the attempt loop around a node, reshapes five arms (array, tuple, object,
bare `object`, Map / Set), and adds two small pure helpers. No new diagnostic, option or public name. It does not split:
the loop and the shaping are only correct together, and all five arms share the loop, the check and the tests.

Final size: as sized, one PR, about 700 source lines.

## What was built (2026-12-28), where it differs from the plan below

- **The accept test is the walker's own rule, not the validator's check** (blockers 1, 2 and 5 no longer hold). Three
  reasons: since #928 the validator does not count an optional `toString: undefined`, it counts inherited keys, and its
  typed form reads only the keys of the type. The test counts `Object.keys`, in one Go function (`mockMeets`), after the
  kind test.
- **A drawn list, Set or Map skips the repeat test**: it already passed `mockIsNew` item by item. A drawn tuple and any
  value a registered function supplied are tested whole.
- **A supplied value gets the node's rewrite, a drawn one does not**: `UserMocks.rewrite`, called at run time by id.
- **Trim and top-up**: one trim to the maximum, after the top-up. The walker's own trim was made shorter, with the same
  deletions in the same order, to stay under the strict native limits.
- **Three pure functions**, not two: `mockAttemptContext`, `mockRecordFits` (both called by the walker too) and `mockIsNew`.
- **Left to the walker**, each a row in part 10's table: a minimum above its maximum, a param of the wrong type, a brand
  of another kind; a type that holds a part with its own `overrideFormatTransform`; in TypeScript output, key rules next
  to a member a native program drops (a method, a symbol, a name like `''`).
- **Native limit, there before**: scriptc refuses a tuple with an optional slot before a rest, `[number, string?,
...boolean[]]`, with or without a count, and a case record that holds the mock of
  any tuple with optional slots, so those cases are in `StructuralNode.ts`. A plain mock of the second kind builds.
- **A fixed tuple's keys are read as `object`**: scriptc does not build `Object.keys` of a tuple of required slots.
- **Bare `object` and `{}`** start from a copy, typed `Record<string, unknown>`, with plain writes and `delete`: the one
  `unknown` this part prints. The last step is part 3's merge, `{...record, ...indexed}`, for every object with index keys.
- **Fuzzing.** The `countRules` lane is its own test in the `types` lane: the `nondata` lane compares with `DataOnly<T>`,
  which leaves a counted list as it is, so its floor is unchanged (row 61 of `small-finds-of-the-generated-mocks.md`). The fuzz check GM3 now
  takes a rejected promise for a throw, which was row 26.
- **Pins.** Each value and draw count was recorded on main before a draw moved: `mockBoundPins.ts`.

## Problem

After part 7c a type with a count rule still has no generated mock, and neither has any type around it:

```ts
type Tags = FormattedArray<string[], {minItems: 1; maxItems: 3; uniqueItems: true}>;
type Patch = FormattedObject<{name?: string; age?: number}, {minProperties: 1}>;
createMockDataFn<{tags: Tags; patch: Patch}>()(); // runs on the runtime walker
```

When this part is done, both are typed generated functions with the walker's values:

```ts
// sketch, names are the build's
function mk_Tags(c: MockCall): T_Tags {
  for (let a = 0; a < 32; a++) {
    const v = draw(attemptContext(c, a));              // the normal array body, length clamped, repeats skipped
    if (Array.isArray(v) && v.length >= 1 && v.length <= 3 && uniqueArrayItems(v)) return v;
  }
  throw <sampling failure, today's text>;
}
```

## Preconditions

- Parts 1 to 7c are merged.
- The walker's known wrong values are fixed on `main` (they land before part 1). "The walker" below is the **fixed**
  walker. Six of its fixes matter here:
  - a declared property wins over an index key of the same name;
  - a union tries its next arm after every kind of sampling failure, the 32 failed tries and too few distinct values
    included;
  - `uniqueItems` on a tuple never moves or removes a value that has to stay;
  - `maxItems` on a tuple never cuts a required slot;
  - a list of `never` always has length 0;
  - the top-up of an object can reach the minimum also when the cap on random items is smaller.

## Context

### What this part builds on

- **Part 1**: family tag `mk`, signature `(c: MockCall) => T_<id>`, context `{r, o, d}` (random source, options bag of
  the node, default options), pure registered helpers, `CodeNS` = no entry = the walker, the shared check
  `checkSameValues` (values and draw log) with its `ALLOWED_DIFFERENCES` list.
- **Part 2**: `itemLevel` in the context, `itemContext`, `slotContext`, the one shared "mock this child" step. Every arm
  reads options and random from its **current accessor**, never from the literal `c`. A child context copies the whole
  old one and replaces only its own fields. A tuple with a rest slot is a list cast once, any other tuple a literal cast
  once.
- **Part 3**: the object arm (one literal in graph order, cast when a property is optional), the index signature loop,
  the `Mutable<T>` alias, the second record for a mixed object under scriptc.
- **Part 5**: recursion frames in the context, pushed by the parent, inside the shared step.
- **Part 6**: Map, Set, `object` and class arms.
- **Part 7a**: the constraints step wraps the kind's code, inside out: the draw, the hook's value check (part 8), **the
  structural attempts (this part)**, the format transform.
- **Part 7b**: how generated code throws (the pure function `mockSamplingError`) and recognises a sampling failure. Every union with two or more
  arms prints the "next arm" loop, so this part adds nothing to unions.

### The rules, and where they may sit

| Annotation                     | Params                                                       | Allowed on                                                                              |
| ------------------------------ | ------------------------------------------------------------ | --------------------------------------------------------------------------------------- |
| `formattedArray`               | `minItems`, `maxItems`, `uniqueItems`                        | array, tuple                                                                            |
| `formattedSet`, `formattedMap` | the same                                                     | `Set`, `Map` (a Map entry is its `[key, value]` pair)                                   |
| `formattedObject`              | `minProperties`, `maxProperties`, `closed`, `closedPatterns` | object, record, class, bare `object`, and array / tuple, where the keys are the indexes |

- One node holds one annotation. Any other base is a build error at the mock site too (checked:
  `FormattedObject<Set<X>, {minProperties: 1}>` gives `format-invalid-params`). So is `min` above `max`.
- A union base spreads the rule over its arms, and an intersection base collapses to one object: both land on the kinds
  above (checked, see the proof).
- `closed` is the list of allowed keys behind `additionalProperties: false`, written by the schema builders from the
  object's own keys. `closedPatterns` allows more keys by pattern.
- `contains`, `patternProperties` and `propertyNames` are not annotations. A node that has one, with or without count
  rules, stays `CodeNS` until 7e.

### What the walker does (the behaviour to keep)

**The loop, for a node with one of the four annotations.** Up to 32 tries. Each draws a whole candidate and keeps the
first one the check accepts.

- Tries 1 to 16 use the node's options. Tries 17 to 32 set `arrayLength` to `attempt % 3` (attempt counts from 0, so
  the values are 1, 2, 0, 1, 2, 0, ...) in the node's bag. The whole subtree sees it, except where the option is ignored
  anyway: a rest slot, an index signature, a tuple slot with its own bag.
- A nested node with rules runs its own 32 tries inside each try of its parent.
- Every try starts from the same context. The random source just goes on.
- **A throw inside a try leaves the loop at once.** It is not a refused candidate and there is no next try.
- After 32: `Cannot mock a structural format: 32 candidates all failed the <annotation name> constraints. Supply its values
with a mock hook that satisfies them.`

**The shaping, inside each try.** The body bends its draw towards the rules, so most first tries pass.

- **Array**: length = `arrayLength ?? int(0, cap)`, then cut to the maximum, then raised to the minimum. Under
  `formattedObject` the bounds are `minProperties` / `maxProperties`.
  A list of `never` has length 0 whatever the clamp says, so with a minimum the check refuses it 32 times.
  - `uniqueItems`: draws until the length is reached, at most `length * 32` draws, skipping an item equal by value to one
    already kept. Fewer than the minimum at the end → throws `Cannot mock a uniqueItems array: the element type cannot
produce <min> distinct values. Supply enough distinct values with a mock hook.`
  - `closed`: before drawing index `i`, a refused index ends the array. Below the minimum it throws `Cannot mock a
constrained child (closed or propertyNames refuses index <i>). Supply its values with a mock hook that satisfies the
constraint.`
- **Tuple**: draws every slot and flattens the rest. Then, in this order:
  1. `uniqueItems`: a repeat of an earlier value is dropped only when no other slot moves and nothing required goes
     missing: a **rest item**, or an **optional slot at the very end** (again and again, while the new last one is such a
     repeat). Any other repeat stays in the list, so the check refuses it and the next try draws again:

     | Type                          | Drawn                         | Result             |
     | ----------------------------- | ----------------------------- | ------------------ |
     | `[1 \| 2, 1 \| 2]`            | `[1, 1]`                      | refused, next try  |
     | `[string?, string?, number?]` | `[undefined, undefined, 5]`   | refused, next try  |
     | the same                      | `['a', undefined, undefined]` | `['a', undefined]` |
     | `[string, ...string[]]`       | `['a', 'b', 'a', 'c']`        | `['a', 'b', 'c']`  |

  2. over the maximum (`maxItems`, or `maxProperties` under `formattedObject`), cuts **rest items first**, the last one
     first, wherever the rest sits, then optional slots at the end, **never a required slot**. Still too long → the check
     refuses → next try:

     | Type, maximum                        | Drawn                      | Result                         |
     | ------------------------------------ | -------------------------- | ------------------------------ |
     | `[boolean, ...string[], number]`, 3  | `[true, 'a', 'b', 'c', 5]` | `[true, 'a', 5]`               |
     | `[string, number?, ...boolean[]]`, 1 | `['a', 5, true]`           | `['a']`                        |
     | `[string, string, string]`, 2        | `['a', 'b', 'c']`          | refused: throws after 32 tries |

  3. with `closed`, stops at the first refused index (it throws the text above when that slot is required).

  It never adds items: too few → the check refuses → next try.

- **Set, Map**: the length is clamped like an array's. An entry is kept when its key is new and, with `uniqueItems`, when
  the member or the `[key, value]` pair is new by value. At most `max(length, 1) * 32` draws. Too few → the check
  refuses.
- **Object, record, class**: draws all members, then:
  1. drops keys `closed` refuses (a required declared key is never dropped);
  2. over the maximum, drops keys one at a time, in this order: optional keys holding `undefined`, undeclared keys,
     optional keys. Within each group, in JavaScript key order (integer-like names first);
  3. under the minimum, **only with an index signature**: draws the **last** index signature again, up to 32 times, and
     merges its keys, step 1 after each, then step 2 once more. In a top-up draw the number of keys is
     `int(0, max(cap, minimum))`, because every draw names its keys from `key0` again. Only that number uses the raised
     cap: the values keep the node's own. Without an index signature nothing is added: the next
     try draws the optional keys again.
- **Bare `object`**: a copy of the picked pool object (own keys, symbols too), then steps 1 and 2 over all its keys, then
  `key0: 0`, `key1: 1`, ... for at most `min` keys while under the minimum, then step 1. `{}` does the same from an
  empty object. No draw but the pool pick, and `{}` has none.

"Equal by value" is JSON equality: `0` and `-0` are equal, key order does not matter, a key holding `undefined` is
skipped, functions and symbols compare by reference, a Date, Map or Set compares as its JSON form.

A key holding `undefined` **counts** as a key today, in the walker and in the validator. An absent optional property is
such a key.

### Proofs gathered (2026-12-26, re-check in words)

- **The format's own validate check gives the walker's verdict.** The walker's accept function was wrapped to record every
  candidate and its verdict, and each candidate was run through `validate<Base>` and `validate<T>`. When the base
  accepts, `validate<T>` is exactly the format's check. 23 types (all rows of the table above, a union base, an
  intersection base, a class, closed arrays), 4 option bags, seeds 1 to 200: **75,628 candidates, 59,216 of them refused,
  17,044 holding an `undefined` value, 0 different verdicts**. 296 could not be compared, because the base refused them
  (unique tuples with a missing or moved slot, fixed since). Why they agree: both count own keys and an `undefined` one
  counts, both use the same JSON equality, and a primitive member is unique by construction in a Set or as a Map key.
- **One trim at the end equals the walker's steps** (Design, objects). Both were modelled and compared over 57,397 random
  objects (integer-like and declared names, string / number / template index keys, `closed` with patterns, `min` up to
  5, `max` up to 8, caps 0 to 6): keys, key order, values and number of draws, 0 different. The same again
  with the raised cap in the top-up: 0 different.
- **The tuple rule gives no invalid value** (plain tuples mocked, the rule applied, each list without a repeat run through
  the unique tuple's validator, 800 seeds each): `[1 | 2 | 3, 1 | 2 | 3]`, `[string?, string?, number?]`, a required,
  an optional and a rest slot, a rest between two required slots: 0 invalid.
- **The tuple cut gives no invalid value either** (the same way, 800 seeds each): the first two rows of the cut table and
  `[string, number?, boolean?]` with 2 are valid 800 of 800, the third row is refused 800 of 800.
- **The raised cap must be the minimum, not "the keys still missing"** (a model of 32 tries, 4000 runs each, record with
  minimum 5):

  | Rule for the top-up draw        | cap 1                    | cap 3   | cap 4   |
  | ------------------------------- | ------------------------ | ------- | ------- |
  | the node's cap                  | throws 100%              | 100%    | 100%    |
  | at least the keys still missing | 3.5%                     | 19%     | 27%     |
  | at least the minimum            | 0%, first try passes 99% | 0%, 99% | 0%, 99% |

  With two keys there and three missing, a draw of up to three keys gives `key0` to `key2` again: never five.

- **Circular types** (100 seeds each on the walker): `interface N {v: 1 | 2; kids?: FormattedArray<N[], {minItems: 1}>}`
  is always valid. A required list with `minItems: 1` has no finite value, and `type J = string |
FormattedArray<J[], {minItems: 2}>` hits the recursion limit in 17 of 100. Part 5 made the first throw and the
  second take its string arm there; both held an `undefined` before. The clamp is why: the last level asks for 0 items, and the
  minimum raises it.
- **Typing and scriptc 0.5.1** (`tsc` strict with `exactOptionalPropertyTypes` and `noUncheckedIndexedAccess`; each run
  compared with Node):

| Form                                                                              | tsc                   | scriptc `--strict --tier static-only`                                                                     |
| --------------------------------------------------------------------------------- | --------------------- | --------------------------------------------------------------------------------------------------------- |
| the loop with a hoisted draw, clamp, dedupe, accept test                          | ok                    | static, same output                                                                                       |
| `delete v.a` for an optional key, `Mutable<T>` for a readonly one                 | ok                    | static, same output                                                                                       |
| `delete _r[k]` on an object with declared keys **and** an index signature         | ok                    | **refused, normal build too** (SC1090)                                                                    |
| `delete _x[k]` on a pure `Record<string, V>`                                      | ok                    | static, same output                                                                                       |
| last step `for (const [k, v] of Object.entries(_x)) _r[k] = v`                    | ok, 27 shapes (below) | static, same output                                                                                       |
| last step `_r[k] = _x[k]!`                                                        | ok                    | builds, **throws at run time when the value is `null`** (`null is not representable in the target union`) |
| a key count taking `object`, `Reflect.set` / `Reflect.deleteProperty` on `object` | ok                    | dynamic tier (SC6107), normal build ok                                                                    |
| a deduped list cast to a required-only tuple, one item short                      | ok                    | builds, **throws at run time** (`expected array of length 2`)                                             |
| the same for a tuple with optional or rest slots                                  | ok                    | normal build ok (strict refuses the type itself, SC2001)                                                  |
| a typed Map with an object key, filled and counted                                | ok                    | static, same output                                                                                       |

- **The last step type-checks for every object shape of this part** (same strict options, `v` read from the entries, 27
  shapes, 0 errors): a string, number or widened template key; string + number, string + symbol, number + symbol; alone or
  next to declared properties of the same or another type, required, optional, readonly, quoted or integer-like; a readonly
  signature through `Mutable<T>`; values that hold `undefined`, `null`, `unknown`, an object or a readonly list; a dropped
  member beside the index. Three things it needs:
  - with **only a number signature**, the key is written ``_r[k as `${number}`]`` (a plain `_r[k]` is TS7015);
  - a readonly signature needs the `Mutable<T>` local (else TS2542);
  - the type needs an index signature. An object with only `patternProperties` has none in its `T_<id>`: TS7053. That shape
    is 7e's.

  The merged form `{..._r, ..._x} as T` type-checks for the same 27 shapes.

### Decisions

Owner, 2026-12-26: **a format transform also applies to nested values, and the walker gets it first** (built in 7a). So
the child step hands this part an item already transformed, and every check sees that item. `ALLOWED_DIFFERENCES` needs
no entry. What it means here, for `Low` = a lowercased string with samples `'A'`, `'a'`:

| Type                                                             | Before 7a                        | After 7a, in the walker and here                                                            |
| ---------------------------------------------------------------- | -------------------------------- | ------------------------------------------------------------------------------------------- |
| `FormattedArray<Low[], {minItems: 2; uniqueItems: true}>`        | `['a', 'a']`, invalid 200 of 200 | the clear "cannot produce 2 distinct values" throw. With a third sample `'B'`: always valid |
| `FormattedSet<Set<Low>, {minItems: 2}>`, the same for `Map` keys | `{'A', 'a'}`, not transformed    | `{'a'}` is one member: throws after 32 tries. With `'B'`: valid                             |

### Owner rules for this feature (strict, 2026-12-26)

1. No big change to the architecture beyond the umbrella. A bug fix found on the way is only the smallest fix.
2. Anything else found (bug, doubtful logic, new design, wider refactor, breaking change): describe it to the owner
   with a tiny example, do not build it.
3. Seeded mock output: **this part changes none.**
4. Every new Go kind walk is a visitor under the visitor contract test (labelled switch, row test).
5. No second copy of a draw, kept equal by a test. This part copies none: the length and item draws are the existing
   helpers.

### In flight elsewhere

PR #928 edits the restore emitters, `accessors.go` and the typed unique key. It does not touch the structural formats, but
it leaves one owner decision open: **does a key holding `undefined` count for `minProperties` and `maxProperties`?** Today
yes. Blocker 2 makes that one line. No disk cache bump is planned (nodes with rules had no `mk` entry, so none is stale).
If one is needed it is main + 1.

## Blockers

**1. The accept test must give the walker's verdict.** Solution: **the format's own validate check**, called on the
candidate by the mock family's constraints step (proof above). It is the code the validator prints, so a mock cannot
drift from it.

- In front of it goes the kind test the walker makes: `Array.isArray(v)`, `instanceof Set` / `Map`, or
  `typeof v === 'object' && v !== null`. The format's check assumes the right kind: a hook answering `'abc'` for a
  `minItems: 2` array would pass on its `length`, and `null` would throw a `TypeError`. Only a hook can give such a
  value (part 8), but the test belongs to this one check, so it is printed now.
- Rejected: a pure helper copying the walker's function (a second rule set to keep in step with the validator).
- Rejected: the whole `validate<T>` as the test. It would also refuse circular mocks the walker
  returns (the `undefined` of `J` above), so it would throw there, and it runs every nested check for nothing.

**2. PR #928's open decision must stay a change in one place.** Trim, top-up and accept all count keys. The Go
formattedObject code already prints two counts (the validator's sweep, and the count function of the errors lane).
Solution: **one Go function prints "count this key"**, used by both, and the trim and top-up call the same hoisted count
function. If the owner says "`undefined` does not count", that one line changes for validate, errors and mocks alike.

- The trims compare a **fresh count** each time, never `n--`, which would assume that a dropped key had counted.
- What such a change would do to mocks: an absent optional no longer uses up `maxProperties` nor helps
  `minProperties`, so more objects are redrawn or topped up. Seeded output changes for objects with key bounds and
  optional keys, nothing else. The walker's own counts would need the same line while it exists.
- Rejected: a count helper of the mock family (a second rule), and `Object.keys(v).length` inline at each use.

**3. scriptc refuses to delete an index key from an object that also has declared keys** (SC1090, normal build too).
Solution: keys from string, number and template index signatures go to their own `Record<string, V>` first. Counting,
`closed`, top-up and trimming work on that record, and the surviving keys are written to the object at the end. One form
on every target, same output (proof above).

- The last step is part 3's keyed write, over the entries of the record: `for (const [k, v] of Object.entries(_x)) _r[k] =
v`. With only a number index signature the key gets the type-only cast `` k as `${number}` ``, through the existing
  `indexKey` helper of the restore and parse emitters (not when a string or template key is there too: the cast would pick
  the number signature's narrower value type). For a mixed object under scriptc it is part 3's merge,
  `{..._r, ..._x} as T`.
- **An object with `patternProperties` cannot use the keyed write**: its `T_<id>` has no index signature. This part never
  generates one. 7e does, and ends it with part 3's merge on every target. So keep the last step one small function with
  these two forms and the choice in one place: 7e only adds a condition to it.
- Rejected: `_r[k] = _x[k]!` (throws in a scriptc binary for a `null` value); `_r[Number(k)]` (the same today, but under 7e
  `propertyNames` can rename `'0'` to `'abc'`, and the key would become `'NaN'`); the merge for every shape (dynamic tier
  under strict scriptc, where the keyed write is static).
- Symbol keys are not counted and not trimmed: they go straight to the object, as in part 3.
- Rejected: deleting in place in JS only (two forms to test, no gain); `Reflect.deleteProperty` everywhere (dynamic).

**4. The loop returns from inside, and the body is a block of its own.** Solution: the body is hoisted with the existing
mechanism for a block inside an expression (a context function that receives the locals it reads), with one change:
the loop passes **the attempt's context in place of the node's accessor**. The body needs no change, since every arm
reads its accessor. A nested node with rules is a second hoisted function, nothing more.

- Rejected: a generic pure helper taking the draw and the test as closures. It needs a generic through the registry, and
  part 8 measured closures per node at 1.8 times the cost.
- Rejected: no loop when the clamp already guarantees the rule (an array with only bounds always passes its first try).
  A hook value can still fail (part 8), so the loop would have to come back.

**5. Two uniqueness helpers of the validator depend on "the input is typed".** Under scriptc a typed `Set` or `Map` cannot be
passed to the pure function that takes `unknown` (scriptc bug 14, SC1090). The validator then prints typed code, or passes
a copy, but only when its variant says that the input is typed. The mock family has no such variant, though its
candidate always is a `T_<id>`. Solution: those checks ask the narrower question "is this value typed", and the mock
family answers yes in typed output. JS output is unchanged. Rejected: marking the whole mock walk as typed input, which
switches many unrelated choices.

**6. Skipping repeats while drawing needs the validator's equality.** Solution: one new pure helper that returns an
"is this value new?" function, built on the validator's existing canonical JSON pure function, next to the
`uniqueItems` ones. Generated text then holds no `unknown`. The walker keeps its own private copy until part 10 deletes
it with the walker: it cannot call the pure one, since a package build empties that file for apps that do not ask for
it. Rejected: calling the canonical JSON function from the generated code (its reference map is a `Map<unknown, number>`,
a forbidden word in the output).

**7. The retries must not leak state into circular types.** Checked by design: the frames of part 5 are an immutable list
in the context, pushed by the **parent** before the call, so all 32 tries start at the same level and a throw has
nothing to undo. `itemLevel` is a context field too: a try enters no collection, so it does not change. The try's
`arrayLength` is set after the node's own decay and is divided again by a re-entry below, as in the walker. A top-up
draws the index signature again from the context the member already has, so it is counted once, not twice.

None found for: diagnostics (all exist, and mock sites already report them), the wire, public types, bundle size (only mock
sites demand the entries).

## Design

### The attempt loop, in the constraints step

It applies to a node with one of the four annotations. Until 7e there is a second condition, "and none of 7e's rules",
because such a node still answers `CodeNS`. **7e removes that second condition and nothing else**: a node with an annotation
and a key rule or `contains` then runs in this same loop, and a node with only 7e's rules has no loop, as in the walker. It
wraps the checked draw, and the
transform of 7a wraps it:

- 32 tries: the attempt's context, the hoisted draw, the accept test, return. Then a throw.
- **`attemptContext(c, attempt)`**: a pure helper, no draw. Below 16 it answers `c` itself. From 16 on, a copy of the
  whole context whose `o` is a copy of the bag with `arrayLength: attempt % 3`. Every other field survives (frames,
  `itemLevel`, later the hook).
- `CodeNS` from the draw passes through.
- The three throws of this part are sampling failures, thrown through 7b's `mockSamplingError`, with today's texts.
- The structural node's own `fmt` call stays 7a's and comes after the accept test. When the items were already transformed
  as they were drawn, it may only run on a value a hook supplied: `replace` is not idempotent, so a second pass over the
  same items would change them again (`a` → `aa` → `aaa`).

### Shaping, per arm

Bounds are numbers known at build time, so only the ones that exist are printed. The bounds of an array or tuple come from
`minItems` / `maxItems`, or from `minProperties` / `maxProperties` under `formattedObject`: one Go function reads them.

- **Clamp** (array, Set, Map): `Math.max(min, Math.min(max, <length>))` around the existing length expression. Part 8 later
  puts the hook's length inside.
- **Array**: the existing loop. With `uniqueItems`, the counted loop with the "is it new?" test and the too-few throw. With
  `closed`, the index test first.
- **Tuple**: its literal or list, then the repeats, the maximum, the `closed` cut, each printed only for its rule, then the one cast.
  The slots are known at build time, so only what a type needs is printed for the repeats: a filter over the rest items
  (against everything before them), then a "drop the last while it is a repeat" loop over the optional slots at the end. A
  tuple with only required slots prints nothing: the check refuses the repeat. Which slots may go is one Go function.
  The maximum works from the same facts: a `splice` in the rest for what is too long, then a shorter `length` down to the
  first optional slot, each printed only when the tuple has such slots. If the fixed walker has either as a helper that
  can be shared, call it, do not write it twice.
  The `closed` cut is its own last step because **7e moves it into its redraw pass**: the walker refuses and redraws in
  one loop over the slots, so slot 0 is redrawn before slot 1 is refused. Here nothing is redrawn, so a cut on its own
  gives the same values, draws and throw. After 7e the pass of a tuple with only `closed` prints just this cut, so one place
  prints it, not two.
- **Set, Map**: part 6's loop with the clamped length, and the extra test in its keep condition, after the key test: a
  repeated key must not be recorded as a seen pair.
- **Object, record, class**: a block.
  1. The declared literal, as in part 3, in a local (`Mutable<T>` when a droppable key is readonly).
  2. The index signatures into their own record (blocker 3). A key that is declared, or that `closed` refuses, is
     skipped after its value was drawn. The loop of the last signature is hoisted when there is a minimum, because the
     top-up calls it again. It takes the cap on the number of keys as a parameter.
  3. `delete` for each optional declared key that `closed` refuses. Without `closedPatterns` the build knows which.
  4. Top-up: while the count is under the minimum, at most 32 more draws of the last signature, with the cap raised to
     the minimum when it is lower.
  5. Trim: one pass for the maximum, one guarded `delete` per optional key, in JavaScript key order, the undeclared keys in
     between.
  6. The last step: write the surviving index keys (blocker 3).

  The walker trims before **and** after the top-up. Once is enough: a first trim that drops a key leaves the count at the
  maximum, so no top-up follows (proof above).

- **Bare `object` and `{}`**: `const _o: object = {...<pool pick>}` (or `{}`), then the same steps with `Reflect.set` and
  `Reflect.deleteProperty`, which take an `object` with no cast. An `object` mock is dynamic under scriptc anyway
  (part 6).
- **Members the value type does not have** (part 3's spread form) count like any key where they are written. An optional
  one is dropped with `Reflect.deleteProperty`.
- **`closed`**: the validator's allowed-key test, exported from the structural formats package and printed for the key at
  hand (`String(i)` for an index). 7e adds `propertyNames` to the same question, "may this key exist": keep it one Go
  function.

### The seam left for 7e

`contains`, `patternProperties` and `propertyNames` answer `CodeNS` through one test, which 7e removes. The loop, the
attempt context, the count, the clamp, the "is it new?" helper and the "may this key exist" function are what it reuses.
What 7e changes in this part's code, and nothing more:

- **the loop's condition**: "none of 7e's rules" goes away;
- **the tuple's `closed` cut** moves into 7e's redraw pass, as the first test for each index;
- **the object's last step**: with `patternProperties`, 7e keeps `_x` apart through its own steps (names, pattern values,
  extra keys, all between step 5 and step 6) and ends with part 3's merge. With only `propertyNames` the last step stays.

### Stages (each leaves the tree working)

1. The Go count and allowed-key functions made one (validate and errors output byte for byte the same), the narrower
   "typed value" question, the two pure helpers (ids regenerated), each with its test. No mock changes path.
2. The loop, the accept test and the array arm. Then tuples.
3. Set and Map.
4. Objects, records, classes, bare `object`, `{}`.
5. Same-values cases, strict typing, scriptc, fuzz.
6. simplify-comments over every touched source file, its own commit.

## Tests

- **Go, grid**: shape rows for a unique array, a tuple with a maximum, an object with key bounds, a closed record, a
  bounded Set and a bounded Map, `code` for the mock family, with a cell for every other family. The busy container rows are
  7a's. Any switch over a few kinds (the kind test in front of the check, the bounds reader) is labelled
  `//mion:kind-subset` with a row test. Break one on purpose, watch it fail, restore it.
- **Go, output**, JS, typed and scriptc profile: one loop per node with rules and none without; the accept test's text
  equals the text the validator prints for the same type; only the bounds that exist are printed; the draw reads the
  attempt's context and nothing in it names the outer accessor; no `\b(any|unknown)\b`; no `delete` with a computed key
  on an object that has declared keys; the last step reads entries, never `_x[k]!`, and casts the key only for a lone number
  signature; optional keys trimmed in JavaScript key order (`{b?, 1?, a?, 0?}` → `0, 1, b, a`).
- **Go, one count**: validate, errors and mock text of a `formattedObject` use the same key count. Change the function in a
  scratch run and see all three move.
- **Go, seam**: an array with `contains`, a record with `patternProperties` or `propertyNames`, each also with bounds: no
  `mk` entry, no diagnostic.
- **JS, helpers**: `attemptContext` for attempts 0, 15, 16, 17, 18, 31 (same object below 16, input never changed, extra
  fields kept); "is it new?" against the values of the `uniqueItems*` test files, two
  functions sharing no state.
- **JS, same values** (`checkSameValues`, a new `Structural` group), both call shapes, seeds 1..50:
  - types: the 23 of the proof; every rule alone and combined; `minItems` above the usual draw; a unique array of
    literals, objects with optional keys, Dates, Sets; `closed` with and without patterns, a closed array, a closed tuple
    with optional slots; a record with a minimum (top-up), with a maximum (trim), two index signatures with a minimum; a
    template index key; readonly optional keys; a class; `{}` and `object` with a minimum, a maximum and
    `closed`; the tuples of the repeat and cut tables, plus one with a rest between two required slots; a record with a minimum of
    5 inside two arrays; a method under `nonDataTypes`; a node with rules inside another; a union with such an arm;
  - circular: optional and required lists with a minimum, a unique list, a record with bounds, `J` above, with
    `maxMockRecursion` 1, 2, 3;
  - options: defaults, `maxRandomItemsLength` 0 and 3, `arrayLength` 0 and 5, `optionalProbability` 0 and 1, a
    `tupleOptions` bag on a tuple with rules, a custom `objectList` with an empty and a large object;
  - throws, by text and by draw log: `FormattedSet<Set<1 | 2>, {minItems: 3}>` (32 tries), a unique array with too few
    values (leaves on the first try), a closed array with a minimum above its keys;
  - own keys and their order, an `undefined` key against a missing one.
- **JS, the tries**: a type that often needs more than 16 tries and holds an array, so the short `arrayLength` shows in the
  value: `FormattedArray<[D, D, D, D, number[]], {minItems: 5; uniqueItems: true}>` with `D = 0 | 1 | 2 | 3` passes about 1
  try in 11, so about 1 seed in 5 gets past try 16. Break `attempt % 3` once and watch it fail.
- **JS, every mock validates**: 500 seeds of each type above.
- **Existing suites, unchanged**: `respectCollectionKeywords`, `mockSoundness`, `mockSeed`, the `uniqueItems*` files,
  `objectRuleValues`, `jsonSchemaClosedness`, `CollectionBuilders`.
- **Strict typed output** (`compile-cli-ts`): a mock site for each arm, a readonly optional key, and one site for each group of
  shapes in the last step's proof (number key alone and beside declared properties, readonly, two signatures, a template
  key beside another type, `null` and `undefined` values).
- **scriptc suites**: pins kept, none raised. A bounded Set and Map with `uniqueItems` build (blocker 5). A
  bounded record of `number | null` runs and returns a `null` (blocker 3).

## Docs

Docs: none, because nothing a user sees changes: the same values, options and errors. The mocking guide page does not
describe the attempts.

## Fuzzing

Today no lane that draws values generates a count rule: the type generator adds them only for lanes that never draw,
because `contains` can ask for the impossible.

- Give the generator a "count rules only" setting (no `contains`, no key rules) and turn it on in the `types` and
  `nondata` lanes, so the random types run through `checkSameValues` and each mock must validate. A type whose
  mock throws a sampling failure compares the throw and is counted, not failed.
- Move the shapes over in the smoke test and raise the `nondata` floor, as every part does.
- Rules first, per the fuzzy-testing skill.

## Out of scope

- `contains`, `patternProperties`, `propertyNames`, the redraw of tuple slots and rest items under them: 7e.
- How a sampling failure is thrown, recognised and passed to the next arm: 7b. The transform and its place: 7a.
- Hook values, hook lengths, asking the hook again after a refused value: part 8.
- `invalid: true`: part 9. Deleting the walker's structural check and its copy of the JSON equality: part 10.
- Whether a key holding `undefined` counts: PR #928's owner decision.

## Limits

- A mock that no draw can satisfy still throws after 32 tries, as today.
- A unique tuple whose required slots have few values can still throw after 32 tries, where it used to return an invalid
  value: a rest between two required slots, all `1 | 2 | 3`, passes about 1 try in 30.
- A supplied value with inherited enumerable keys: the validator's count sees them, the mock's does not, as before.
- On the scriptc target an integer-like index key comes after the declared keys (`n,1,b`, Node gives `1,n,b`), the same with
  part 3's own write. Values, draws and which key is trimmed do not change, since the trim order never
  reads the merged object.
- Under `scriptc --strict`, counting keys runs on the dynamic tier (SC6107), as in the validator.
- The narrow spread of open-ended Temporal bounds is kept as today.

## Done when

- `mockLoopArm` and `mockLoopRetry` are deleted from `mockDraw-pure-fns.ts`, `mockLoopRetry` from the list in `purefnindex_test.go` too: nothing calls them since 7b, which kept them so that the
  same behaviour job could still build main's compiler.
- Arrays, tuples, Sets, Maps, objects, records, classes, `object` and `{}` with count rules, `uniqueItems` or `closed` run a
  generated, typed `mk` function, alone, nested and on a cycle, with both call shapes.
- `checkSameValues` passes for the fixed types and the random ones, throws included. `ALLOWED_DIFFERENCES` gains
  nothing from this part.
- The accept test is the walker's own rule, and one Go function decides what counts as a key.
- Only 7e's three rules, and the rows this part added to part 10's table, still answer `CodeNS` among the structural ones.
- The entries hold no `any` / `unknown`, but for the record of a bare `object`, and type-check under the strictest tsconfig. No scriptc pin was raised.
- No page or example was touched, so no simplify-docs pass; if one was, the simplify-docs pass ran on it. The
  simplify-comments pass ran on every touched source file, each pass committed on its own.

## Owner questions

None left.

## Measured on the merged code

`e5a926fc7` against `19939d205`: 3,000 random types, 72,000 mocks, 0 differences, and no generated function that existed
before changed.

An app that only mocks, one minified bundle, raw / gzip kB:

| Type                                                        | Before       | After        |
| ----------------------------------------------------------- | ------------ | ------------ |
| `{id: number; name: string; tags: string[]}`                | 103.2 / 36.6 | 103.1 / 36.6 |
| the same, `tags` with 1 to 3 unique items                   | 101.0 / 36.1 | 107.2 / 37.9 |
| that list, a counted record and a closed object with counts | 102.1 / 36.5 | 111.7 / 38.9 |
