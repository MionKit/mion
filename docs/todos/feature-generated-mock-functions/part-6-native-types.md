---
type: feature
spec: full-plan
size: complex
status: open
created: 2026-12-26
---

# Generated mocks part 6: Date, Map, Set, URL, Temporal, classes, Promise, and the non-data values

## Size

`complex`: one PR in the mock emitter, a few draws moved into pure helpers, and their tests. No new layer, option or
diagnostic.
About 20 small arms share one switch, one grid column and one parity suite, so two PRs would edit the same places
twice. The stages put the data types first: if the diff grows too large to review, stages 1 to 3 merge on their own,
then stages 4 and 5.

## Problem

After parts 1 to 5, the generated mock family covers atomics, arrays, tuples, objects, unions and circular types. A
type that holds a `Date`, a `Map`, a class, a `Promise` or a function still has no generated mock, and neither does any
type around it:

```ts
interface Order {id: string; at: Date; lines: Map<string, number>}
createMockDataFn<Order>()(); // one Date member keeps the whole type on the walker
```

When this part is done, every type without a format or structural rule has a generated mock, with the walker's seeded
values. The exceptions are in Limits.

## Preconditions

- Parts 1 to 5 are merged.
- **The walker's known wrong values are fixed**, in a PR of their own that lands before part 1. "The walker" below is the
  fixed one. Five of those fixes meet this part: static members are left out of a class mock, a recursive Promise ends at
  `maxMockRecursion`, a buffer member is left out when `nonDataTypes` is off, a member named by a unique symbol is no longer
  written under a text key, and a union arm with only non-data members is never picked. If one is not on main, stop: this
  part would generate the wrong value.

## Context

### What this part builds on (parts 1 to 5)

- Family tag `mk`, signature `(c: MockCall) => T_<id>`. `c.r` is the random source, `c.o` the options bag the walker
  would hold at that node (undefined options included), `c.d` the default options, read only where the walker falls back to
  a default constant. The value is an expression or a self-returning block. `c` in the sketches below stands for the
  **current accessor**: no arm prints the literal parameter.
- `CodeNS` = no entry = the walker mocks the type at run time, silently.
- Draws are pure registered helpers. They take the `MockRandom` first and draw only through `r.float()`. **One copy of each
  draw**: the body moves out of its old place into the helper, and the old place calls the helper. The helpers' file keeps
  its bodies in the package build, so ordinary code can call them.
- `checkSameValues` (part 1) proves a generated function equal to the walker: values and draw log, 5 calls per seed.
- Part 2: `itemLevel` in the context, `itemContext(c)` for the items of a collection, and the one shared "mock this child"
  step that every child value goes through.
- Part 3: the object arm, and its form for a member that `T_<id>` drops: spread in place as `...({m: <child>} as {})`,
  or, under the scriptc data-only profile, draws only and no key.
- Part 4: a union with an arm not generated yet stays on the walker until this part. So does a union whose arms are all
  skipped when its `T_<id>` lacks at least one of them (`symbol | (() => void)`, `{a: never} | {b: symbol}`).
- Part 5: a recursion frame per entered node on a cycle, pushed inside the shared step. The frames are a context field
  that survives any copy of the context.
- **Assumption**: part 1's owner questions follow its recommendations (exact seeded parity with the walker,
  template literals in part 1).

### What the walker does today, in draw order

| Type | Draws and value |
| --- | --- |
| `Date` | one `int(min, max)` over `minDate` (default 1970) and `maxDate` (default `random.now()`, fixed under a seed). Both take a `Date` or a number. min > max throws `minDate cannot be greater than maxDate` |
| `URL` | no draw, always a fresh `https://example.com/` |
| `Temporal.*` | integers, then the `from` text. Date parts: year 1970..2099, month 1..12, day 1..28. Time parts: h, m, s. `PlainDateTime` and `ZonedDateTime` (suffix `[UTC]`): date then time. `PlainYearMonth` and `PlainMonthDay` still draw all three date parts. `Instant`: one `int(0, 4102444800000)`, epoch ms. `Duration`: Y 0..5, M 0..11, D 0..27, H 0..23, M 0..59, S 0..59 |
| `Map`, `Set` | a length (`arrayLength ?? int(0, maxRandomItemsLength)`, from the collection's own options, before the shrink), then entries (below) |
| `object` | `objectList[int(0, n - 1)]`: the pool's own object, not a copy |
| user class | the object literal of its instance members, no statics: a plain object, never an instance |
| `Promise<T>` | below |
| `RegExp` | `nonDataTypes` on: `regexpList[int(0, n - 1)]`, an `undefined` list = the default list. Off: `undefined`, no draw |
| function, call signature | `nonDataTypes` on: a fresh `() => undefined`. Off: `undefined`. No draw |
| non-serializable native | `nonDataTypes` on: a fixed value by type name (`ArrayBuffer(8)`, `SharedArrayBuffer(8)` or an `ArrayBuffer` when the runtime has none, `DataView`, `Int8Array`, `Int32Array`, `Float64Array`, and `Uint8Array [1,2,3]` for every other name). Off: throws `Mock is disabled for non-serializable types.` as a root or an item, and is left out as a member. No draw |
| `unique symbol` literal | the run type's one cached symbol, the same on every call |
| enum member, type parameter, infer, ref | throws. These nodes never reach a mock (blocker 8) |

- **Map and Set.** While fewer entries than the length are kept, and for at most `max(length, 1) * 32` attempts, it
  draws the key, then the value, then keeps the entry only if the key is new. A Map draws the value even when the key
  is a duplicate. Keys compare as a `Set` compares them. `createMockDataFn<Set<boolean>>()({mock: {arrayLength: 5}})`
  gives 2 members, after all 160 attempts.
- **Map and Set wrappers.** The graph holds a wrapper node for the key, the value and the item. The walker never enters
  them: it goes straight to the type inside. That type is entered as a node of its own.
- **Promise.** With `promiseTimeOut > 0` (the default is 1), the inner value is drawn by a timer, after the whole mock
  returned, in timer order, from the same random source. With 0, it is drawn in place. When it settles, a truthy
  `promiseReject` rejects with that value and the inner value is not drawn. A falsy one (0) is ignored. An inner throw
  rejects.
- **What a delayed Promise keeps.** The inner mock runs after the walker's stack is popped. It keeps the options as its
  parents left them (shrunk, decayed) and the recursion count. **The collection level restarts at 0.** Checked on the
  walker, seeds 0..199 of `Promise<number[][]>[]`: the longest innermost list is 7 with the timer and 4 with
  `promiseTimeOut: 0`. The recursion fix must not have moved that: such a type is not recursive, so its seeded values
  were to stay. Re-check it first.
- **An optional function property is not a method.** A required one (`f: () => void`) is stored as a method: no draw, and
  a key only with `nonDataTypes` on (part 3 does it). An optional one stays a property, so it draws its presence and always
  gets a key:

  ```ts
  createMockDataFn<{f?: () => void; n: number}>()({mock: {seed: 1}}); // {f: undefined, n: 9737}
  createMockDataFn<{f: () => void; n: number}>()({mock: {seed: 1}});  // {n: 2011}, as with no f at all
  ```

  With `nonDataTypes` on, seed 1 gives `f` a function and seed 2 leaves it `undefined`, with the same `n` as when off.
- **`nonDataTypes` does not cover everything non-data.** A Promise member and a symbol member are drawn even when it is
  off.
- **A union whose arms are all skipped** picks among all of them, since none is left. An arm is skipped when it is
  non-data, when all its members are, or when it can never exist. Seeds 1 to 3, the same with `nonDataTypes` on and off:
  - `symbol | (() => void)`: a symbol, `undefined` (a function when on), a symbol;
  - `{a: never} | {b: symbol}`: throws `Cannot mock never type.`, `{b: Symbol(…)}`, throws.

### How `T_<id>` prints for these types

Read from emitted type modules (js, ts and scriptc targets):
- **User class**: a plain data shape. Private, protected and accessor members are in (`#private` is in neither the type
  nor the mock). Statics, methods, and function / RegExp / Promise / symbol / buffer members are out. A plain object
  literal of the data members types against it with no cast.
- **Class registered with `registerClassSerializer`, scriptc target only**: `T_<id>` is the class itself. Its data has
  its own type (the class data module), and the family helpers turn data into an instance through the class's handler.
- Interfaces drop the same non-data members. Containers keep them: `Map<string, () => void>` prints a Map of functions.
- `Promise<T_x>`, `RegExp`, `object`, `() => string`, `Blob`, `ReadonlyMap<…>` print as themselves. `unique symbol`
  prints `symbol`. `BigInt64Array` prints as `BigInt64Array<never>` (finding B).
- A union prints only its data arms: `symbol | (() => void)` prints `never`, `{a: never} | {b: symbol}` prints
  `{a: never}`, and so does `(RegExp | Uint8Array)[]`'s item: `never[]`.
- Method, call signature, type parameter, infer and enum member nodes have no printable `T_<id>`.

### Typing, checked

With `tsc --strict --noUncheckedIndexedAccess --exactOptionalPropertyTypes` (6.0.3) and
`scriptc build --strict --tier static-only` (0.5.1). Re-check: write the few lines and run both. If scriptc says its
native installation is incomplete, its install script did not run (`pnpm rebuild scriptc`).

| Form | tsc | scriptc |
| --- | --- | --- |
| typed `new Map<K, V>()` / `new Set<T>()` filled in a loop, returned as Map or ReadonlyMap | ok | ok, runs |
| `new URL('https://example.com')`, `.href` | ok | **ok, static, runs**: the umbrella's "no lowering" is true of Temporal, not of this |
| `new Promise<T>((resolve, reject) => …)` with `setTimeout`, the inner context `{...c, itemLevel: 0}`, frames kept | ok | ok, runs. A recursive Promise ends at the maximum, as in Node |
| `undefined as RegExp`, `() => undefined` for `() => string`, a buffer for `Blob` | **error** | |
| the same through object: `undefined as object \| undefined as RegExp`, `x as object as T` | ok | builds. The `undefined` one throws at run time: `undefined is not representable in a 'RegExp' slot` |
| a value of a `never` union: `Symbol('k') as never`, `(x as object) as never`, also `undefined` | ok | builds, throws at run time (SC9002) |
| extra keys in an untyped `const r = {a, f, p}`, then `return r` as `{a}` | ok, keys kept in order (error when all members of the type are optional) | ok, static, keys kept |
| a plain object cast to a class type | ok | **error** SC2002 |
| a class handler called on typed data | ok | ok, returns an instance |
| any function that takes or returns `object` | ok | SC6107 under `--strict` only |
| anything naming a Temporal type, even an interface member | ok | **error** SC2020 / SC2009 |

### Owner rules for this feature (strict, 2026-12-26)

1. No big change to the architecture beyond the umbrella. A bug fix found on the way is only the smallest fix.
2. Anything else found (bug, doubtful logic, new design, wider refactor, breaking change): describe it to the owner
   with a tiny example, do not build it.
3. Seeded mock output: **this part changes none**, compared with the fixed walker.
4. Every new Go kind walk is a visitor under the visitor contract test (labelled switch, row test).

5. No duplicated functionality: a draw is moved into one shared helper, never copied (owner, 2026-12-26).

### In flight elsewhere

PR #928 edits the restore emitters, `accessors.go` and the format count rules. This part touches none of them.

## Blockers

**1. The Map and Set wrappers are on a cycle in the graph.** For `interface N {kids: Map<string, N>}` part 5's cycle
question says yes to the value wrapper too. A frame for it would divide the options once more and change the values.
Solution: **no frame for the key, value and item wrappers**. The arm passes the type inside the wrapper, never the
wrapper, to the shared "mock this child" step, so that type gets its frame as any child does. The Map or Set itself was
entered by its own parent.

**2. The context of a delayed Promise.** Solution, one rule with part 5: when `promiseTimeOut > 0`, the inner mock gets
`{...c, itemLevel: 0}`: a copy of the whole context with **only the collection level reset**. The recursion frames come along
with the copy, so a recursive Promise ends at `maxMockRecursion`: **part 5 owns the frames, this part only does not drop
them.** `c.o` keeps its shrunk and decayed values. With `promiseTimeOut` 0, the inner mock gets the parent's context. The
inner type then goes through the shared step in both cases, where part 5 enters it. The draw sits inside the settle step,
never before it, or every later draw of the mock shifts.
- Past the limit the Promise resolves to `undefined`, as in the walker. On the scriptc target it rejects with a `TypeError`
  there, since the slot has no room for `undefined` (part 5's limit, seen from inside a Promise).
- Rejected: a fresh context without the frames. A type like `interface Loop {p: Promise<Loop>; n: number}` would schedule
  timers for ever.

**3. Members that `T_<id>` drops.** The walker writes a key for a RegExp, Promise or optional function member, and
`T_<id>` has none. Solution: part 3's form, unchanged (Context). An optional one keeps its presence draw, with
`nonDataTypes` on and off:
`...({f: rndAbsent(…) ? undefined : c.o.nonDataTypes ? () => undefined : undefined} as {})`. A buffer member is written only
with `nonDataTypes` on, like a method, so its key sits in a conditional spread. For an optional buffer member, take the
presence draw and the absent key from the fixed walker. In the scriptc data-only profile no key is written, but the draws
stay. Rejected: leaving out the members the walker writes, which changes `Object.keys` and the draws.

**4. Values that are not a `T`.** `undefined` for a function, a `Uint8Array` for a `Blob`. Solution: cast through
`object`, never through `unknown`, so the output keeps the "no `any` / `unknown`" rule. A call signature node has no
`T_`, so its bare value goes in the slot with no cast.

**5. The pools are typed `unknown`.** Only `promiseReject` and `anyValuesList` are. `objectList` is `object[]` and
`regexpList` is `RegExp[]`, so `list[i]!` types on its own. `promiseReject` goes straight into `reject(...)`, whose
parameter takes anything. Nothing needs an annotation.

**6. A pure helper only reaches an allowlist of globals.** `Date`, `RegExp` and `Temporal` are on it. `URL` and
`SharedArrayBuffer` are not, and `setTimeout` is forbidden. Solution: helpers hold only draws. The URL, the buffers and
the Promise are written in the generated function, which has no such limit. They are not draws, and the walker's own
code for them goes in part 10. Rejected: extending the allowlist, a rule change for one constant.

**7. A registered class under scriptc.** `T_<id>` is the class, and a plain object does not build (SC2002). Solution:
what `removeUnknownKeys` already does there: build the typed data, then hand it to the class's handler. The mock is
then an instance, on the scriptc target only. A class with its own `serialize` has a handler that takes its wire, not
its data, so no typed mock exists: it answers `CodeNS`. The owner question.

**8. Kinds that throw today.** Enum member, type parameter, infer and ref are never built as a node a mock starts from
or steps into: refs are resolved before the visitor, an enum is one node, generics are instantiated. **Final answer:
`CodeNS`, as in every other family, for good.** Their throws, texts included, go with the walker in part 10. With partial
coverage gone, `CodeNS` there is an internal error at build time, the right answer for a node that must not exist.
Rejected: generating the same throw. It would need a `T_<id>` that cannot print.

**9. Temporal has no scriptc lowering.** Every other family prints its Temporal code as is, with no mion diagnostic,
and the scriptc build stops with SC2020. The mock family does the same. Nothing gets worse: a program with a Temporal
type in any interface already fails to build. Rejected: `CodeNS` on that target (the walker goes away), and a new
diagnostic (rule 2).

**10. The missing Temporal message.** Without Temporal in the runtime, the walker throws a message that names the
polyfill, and generated code would throw a bare `TypeError`. Solution: the check moves into a pure helper
(`typeof Temporal`, allowed there), which every generated Temporal body calls first. The walker's accessor calls it too,
so the text exists once. Part 7c reuses it.

**11. A union whose arms are all skipped, with an arm its `T_<id>` lacks.** Part 4 leaves it on the walker, because that
arm has no type to be cast to. Solution: this part generates **every** such union, with the walker's pick among all the
arms. An arm that `T_<id>` has needs no cast. An arm it lacks is cast through `object` to the union's own type, `never` or
the arms that are left: `{b: Symbol('k')} as object as {a: never}`, checked with tsc. The throw of a `never` member stays.
No refusal is left in the union arm, so part 10 finds no union without a mock. A union with an arm that is not skipped
keeps part 4's rule.

None found for: the cache format (no other family's bytes change), the wire, the public API, bundle size (helpers are
served only to entries that call them).

## Design

### Helpers

Moved into part 1's draw file, not copied. The old place calls the helper, and its public signature does not change:
- **date** `(r, min?, max?)`: the body of `MockRandom.date`, its defaults, `r.now()` and its throw included;
- **regExp** `(r, list)`: the body of `MockRandom.regExp`. The list is required: the method passes its default constant, and
  generated code passes `c.o.regexpList ?? c.d.regexpList`. So the default list keeps one home;
- **Temporal text**: a date text, a time text and a duration text, from the walker's Temporal mocks, which then call
  them. Each draws its integers in order and returns a string. Callers join them (`date + 'T' + time + '[UTC]'`) and
  slice the date text for `PlainYearMonth` and `PlainMonthDay`, so the unused draw stays. No Temporal type in their
  signatures. `Instant` uses the int helper;
- **the Temporal check** (blocker 10).

No helper for the URL, the `objectList` pick (`list[int(...)]!` over the int helper, like the `any` pool in part 1), the
Promise context or the buffers.

### Arms

The class arm is its own switch over sub kinds, naming each one. The other arms are one case per kind. A node with a
format or a structural rule answers `CodeNS` first (part 7).

- **Date**: `date(c.r, c.o.minDate, c.o.maxDate)`, no `c.d`: the walker's fallbacks are in the draw.
- **URL**: `new URL('https://example.com')`.
- **Temporal**: the check, then `globalThis.Temporal.<Type>.from(<text>)` or `Instant.fromEpochMilliseconds(<int>)`,
  spelled as the other families spell it.
- **Map, Set**: the typed loop, written in the generated function because it calls the child mocks:

  ```ts
  const n = c.o.arrayLength ?? rndInt(c.r, 0, c.o.maxRandomItemsLength), ci: MockCall = itemContext(c);
  const m = new Map<T_k, T_v>();
  for (let i = 0; m.size < n && i < Math.max(n, 1) * 32; i++) {
    const k = <key type on ci>, v = <value type on ci>;
    if (!m.has(k)) m.set(k, v);
  }
  ```

  The key and the value share one `itemContext`. Both types go through the shared step (blocker 1). A missing key, value
  or item type gives an empty collection.
- **User class**: **part 3's object arm, reused**, not a second builder. It gets the class's members in order, private,
  protected and accessors included, statics skipped as in the walker. On the scriptc target, a registered class passes
  the arm's typed data through the handler (blocker 7).
- **object**: the pool pick, the pool's own object.
- **Promise**: `new Promise<T_x>(…)` with one settle step: reject on a truthy `promiseReject`, else resolve the inner
  mock, and reject what it throws. A timer runs it when `promiseTimeOut > 0`, else it runs in place. Contexts per
  blocker 2.
- **RegExp**: the helper when `nonDataTypes` is on, else the cast `undefined`.
- **Function, call signature**: a fresh `() => undefined` when on (a test pins that two draws differ), else `undefined`.
  This also generates every object with an optional function property (blocker 3), which part 3 leaves on the walker.
  Methods of an object are already part 3's.
- **Union whose arms are all skipped**: part 4's arm, its last refusal lifted (blocker 11).
- **Non-serializable natives**: the throw when off. When on, the constructor picked by name at build time, `Uint8Array`
  for any other name, always cast through `object`. Whether `SharedArrayBuffer` exists stays a run time test.
- **`unique symbol` literal**: `Symbol('<description>')` hoisted once per entry, so it is the same on every call. It is not
  the run type's own symbol, nor the one of another entry. mion's own checks compare descriptions, so none sees it.
- **Enum member, type parameter, infer, ref**: `CodeNS` (blocker 8).

Reused with no change: the resolver demand, the dispatch, the signature row, the partial coverage option. A container,
object or union that waited on one of these kinds becomes generated with no code of its own (`Date[]`,
`[() => void, number]`, `string | Date`).

### Stages (each leaves the tree working)

1. The draws moved, the old places calling them, the ids regenerated. Every existing mocking test passes unchanged.
   The comparisons for the new kinds of value added to `checkSameValues`, with their failing pairs.
2. Date, URL, Temporal, `object`: arms, grid cells, parity cases.
3. Map, Set, user classes, the scriptc handler path.
4. RegExp, functions, non-serializable natives, `unique symbol`, unions whose arms are all
   skipped.
5. Promise.
6. The two passes, each its own commit.

## Tests

- **Go, grid.** The `mock` cells of class, `object`, regexp, promise, function and call signature kinds and of the
  Map / Set shape rows flip to `code` where the row's inner types are generated (the busy ones wait for part 7: add plain
  shape rows, as parts 2 and 3 did). The four never built kinds stay `unsupported`, their reason saying it is final.
- **Go, class sub kinds.** The sub kind switch is labelled for the visitor contract and has a row test over every sub
  kind, each Temporal type included. Break one row on purpose, watch it fail, restore it.
- **Go, typed output**, plain TS and scriptc profiles: no `any` / `unknown` in the entry for every arm, and for an
  object and a class with a dropped member of each kind.
- **Go, frames.** `interface N {kids: Map<string, N>}` and the Set form: a frame for `N`, the property and the Map, none
  for the wrappers. `Loop`: the delayed context resets `itemLevel` and nothing else.
- **Go, seam.** No `mk` entry and no diagnostic for: a bounded Date, a bounded Temporal, a formatted URL, a Map with
  `contains`, and, on the scriptc target, a class with its own `serialize`.
- **JS, one copy of each draw.** Before stage 1, record what `MockRandom.date`, `MockRandom.regExp` and each plain Temporal
  mock give for a few seeds and a spread of arguments (no bounds, one bound, `Date` and number, min = max, min > max, a
  one-item list), and add them to part 1's table test: the moved bodies must give the same values and throws. Part 1's
  test over the built `dist` gains the two `MockRandom` methods.
- **JS, `checkSameValues`** learns the new kinds: Temporal by type and text, URL by `href`, RegExp by source and flags,
  functions as "a function", typed arrays, `ArrayBuffer`, `SharedArrayBuffer` and `DataView` by constructor and bytes, a
  Promise by its settled value or its rejection, waited for before the next call. Each gets a pair that must fail (two
  Temporal types with one text, two orders of settling). This part adds nothing to `ALLOWED_DIFFERENCES`.
- **JS, parity suite** (part 1's): a case for every row of the Context table, both call shapes, every one through
  `checkSameValues`, seeds 1..50.
  - Option bags: `nonDataTypes` on and off; `minDate` / `maxDate` as Date, as number, and inverted (same throw);
    `arrayLength` 0 and 5; `maxRandomItemsLength`; custom, one-item and `undefined` lists for `regexpList`, custom and
    one-item for `objectList`; `promiseTimeOut` 0, 1 and 5; `promiseReject` as an Error, a string and 0.
  - Shapes: `Set<boolean>` with length 5 (the attempt limit), `Map<boolean, number>` (values drawn for duplicate
    keys), Map in Map in array (the shrink), a class with private, protected, accessor, optional, method, function,
    RegExp, Promise, symbol, buffer and static members (one static named like a field), a class in an array and as a Map
    value, `{b?: Uint8Array; n: number}`, a union with a Date arm, and with a function arm.
  - Unions whose arms are all skipped: `symbol | (() => void)`, `RegExp | Promise<string>`, `{a: never} | {b: symbol}` (values
    and throws), alone, as a member and in an array, with `unionIndex` unset, 0 and 1.
  - `{f?: () => void; n: number}`, with `nonDataTypes` on and off, `optionalProbability` 0, 0.5 and 1, and
    `optionalPropertyProbability: {f: 1}`: the value after `f` proves the presence draw.
  - On a cycle, with `maxMockRecursion` 1, 2, 3 and `optionalProbability` 1: `N` above, a Set of itself, a class with an
    optional field of its own type. An extra frame on a wrapper must make a case fail: try it once.
  - Promises: `Promise<number>[]` with a timer (settle order), `Promise<number[][]>[]` with 0 and 1 (the level), an object
    with a Promise before a string (with a timer the string is drawn first), and `Loop` with a timer and without: both end
    at `maxMockRecursion`, for 1, 2, 3 and the default.
- **JS, one test each**: the pool object is the same object, two function draws differ, the `unique symbol` is stable
  across calls, the missing Temporal message is unchanged.
- **Existing, unchanged**: `mockSeed`, `mockPromiseTimer`, `uniqueItemsMockCallables`, `regexpNotData`, `urlObject`,
  `nonDataMembersSkipped`, `containsClassItems` (part 7's rule, still on the walker), the fuzz lanes `unit`, `types` and
  `nondata`.
- **Strict typed output** (`compile-cli-ts`): mock sites for a Date, a Map, a Set, a URL, a Temporal type, `object`, a
  class with a private member and a method, a Promise, a RegExp, a function, an optional function property, a
  `Uint8Array`, a `Blob`, a `BigInt64Array`, a `unique symbol`.
- **Fuzz smoke test**: Date, Map, Set, a class, a RegExp and a function move to the shapes that run the generated function,
  and the `nondata` floor goes up (Fuzzing).
- **scriptc suites**: no pin raised. Temporal cases sit in their own file, marked `noCompile` with the usual SC2020
  reason, so the rest builds. One native check that a mock of a registered class is an instance.

## Docs

`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`, existing section "Compiler Limits": its row on
classes lists "mocks of classes, callables, or types with methods" as limits. Correct it to what the scriptc suites
prove after this part, and only that. The mocking guide page does not change: same options, same values.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

The oracle is the walker, through part 1's hook in the runner: `checkSameValues` runs on every random type that has an `mk`
entry, in the `types` and `nondata` lanes. This part gives entries to most of what is left: random types with a Date, Map,
Set, class, Temporal, RegExp, function or Promise in them. Raise the `nondata` floor (the share of drawn types whose
generated function ran) to just under what three seeds measure; only formatted types should still be missing. No new lane.

## Out of scope

- The object arm, methods, required function properties, symbol-keyed members: part 3.
- The recursion frames, the count and the decay: part 5.
- Bounded Date and Temporal, formatted URL, `contains` / `uniqueItems` / bounds on Map and Set, sampling retries: part 7.
- Hook values, date bounds and lengths from a hook, Map / Set cursors: part 8.
- `invalid: true`: part 9.
- Removing the walker, its throws (blocker 8) and the partial coverage option: part 10.
- Findings: nobody, until the owner decides.

## Limits

- On the scriptc target, a class with its own `serialize` stays on the walker. **Part 10 needs the owner's
  answer first**, since it deletes the walker.
- Types with a format or structural rule stay on the walker until part 7.
- A Temporal type does not build with scriptc 0.5.1, mocked or not.
- Under scriptc, a function or RegExp **root or item** mocked with `nonDataTypes` off builds and throws at run time,
  since the type has no room for `undefined`. As a member it is fine (no key is written). A union
  whose arms are all skipped throws there too, when it picks an arm its type lacks.
- Under scriptc, `promiseReject` must be an `Error`: another value rejects with
  `TypeError: expected Error at $, got string`.
- `object` stays dynamic under `scriptc --strict` (SC6107).
- Kept as they are, not decided by the owner: with `nonDataTypes` on, `Blob`, `Error`, `WeakMap` and `BigInt64Array` mock as a
  `Uint8Array [1, 2, 3]`; with it off, Promise and symbol members are still written.

## Done when

- Every type of the Context table runs a generated, typed `mk` function, alone and nested, except the Limits.
- The parity suite passes for all of them, with `nonDataTypes` on and off and `promiseTimeOut` 0 and above 0, on a
  cycle and off it.
- No union is refused any more, except for an arm with a format or structural rule.
- An object with an optional function property has an `mk` entry, with the walker's keys and draws.
- The Map / Set wrappers get no recursion frame. A delayed Promise keeps its frames and its shrunk options and restarts
  `itemLevel` at 0. Each has its test, and `Loop` ends.
- No seeded output changed, and `ALLOWED_DIFFERENCES` gained nothing.
- The date, regexp and Temporal draws exist once, called by `MockRandom` or the walker and by generated code.
- The fuzz smoke test and the raised `nondata` floor pass.
- The entries hold no `any` / `unknown` and type-check under the strictest tsconfig. No scriptc pin was raised.
- The class sub kind row test and the grid pass. The four never built kinds are listed as final.
- Every existing mocking, validation and fuzz test passes unchanged.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Owner questions

1. **On the scriptc target only, may the mock of a registered class be an instance?** Recommended: yes. The typed data goes
   through the class's handler, as `removeUnknownKeys` already does. Node keeps today's plain object. For a class with its
   own `serialize` no typed mock is possible: recommended final answer, built in part 10, is a throw that tells the user
   to supply the value with a hook. Example: `registerClassSerializer(Money)`, then `createMockDataFn<Money>()()` gives a
   `Money` in the native binary, and `{cents, cur}` in Node. If the answer is no, every registered class stays on the
   walker on that target, and part 10 has to make it throw.

## Findings for the owner (rule 2, not built)

- **A: `ReadonlyMap` and `ReadonlySet` count as non-serializable.** `createMockDataFn<ReadonlyMap<string, number>>()()`
  throws `Mock is disabled for non-serializable types.`, and gives a `Uint8Array` with `nonDataTypes` on. `Map` mocks fine.
- **B: a `BigInt64Array` prints as `BigInt64Array<never>` in the emitted `T_` types**, so no real one is assignable to it.
- **C: `objectList: undefined` crashes.** `createMockDataFn<object>()({mock: {objectList: undefined}})` throws `Cannot read
  properties of undefined (reading 'length')`, while an undefined `anyValuesList` or `regexpList` falls back to the default
  pool. Generated code keeps it, by parity.
