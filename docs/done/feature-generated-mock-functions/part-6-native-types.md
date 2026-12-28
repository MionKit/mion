---
type: feature
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-26
---

# Generated mocks part 6: Date, Map, Set, URL, Temporal, classes, Promise, and the non-data values

## Size

Final size: as sized. One PR, all stages.

`complex`: one PR in the mock emitter, a few draws moved into pure helpers, one small run time step that builds a class
instance, and their tests. No new layer, option or diagnostic.
About 20 small arms share one switch, one grid column and one parity suite, so two PRs would edit the same places
twice. The stages put the data types first: if the diff grows too large to review, stages 1 to 4 merge on their own,
then stages 5 and 6.

## What shipped differently

- The instance step reads the class from the registry on every call. Nothing is cached.
- A class with its own `serialize` whose constructor throws gives a mock error of its own, `[mock-class-constructor-failed]`,
  that names the mock hook. The class's error is its cause.
- The generated Promise is a `new Promise<unknown>` cast to its type: natively a `Promise<T>` refuses a reject value that is
  no `Error`. So `promiseReject` takes any value there too.
- `MockSteps` in Go skips the arms the walker skips, as its own fix (blocker 13).
- The native test of a registered class proves its constructor and method run. The value a caller gets is a data copy, since
  scriptc copies it into the data-only return type.
- The random types that hold non-data now run their generated mock in 78 of 100 cases, so that lane has a floor of its
  own, 0.6.
- The shapes of blocker 12 are listed in part 10's todo, which has to answer them.
- A mocked method comes from the pure helper `mockFunction`, so its key does not give it a name. That also takes the name
  part 3 gave the methods of an interface, which the walker never had. A function typed root, item or property prints
  `()=>undefined` in place: it sits inside a condition, so no key names it.
- A RegExp or function that is a root, an item or a Promise's value has no entry in any TypeScript output, not only on the
  scriptc target: a native build of plain output throws on the cast of `undefined`.
- The typed emit fuzz (TE1) skips the mocks TypeScript output leaves out, about a quarter of the random types. The test pins
  their number for the pinned types and limits it for the random ones.
- Two existing Go tests changed: `mock_marker_test` counts 9 mock entries, was 7, and `mock_union_test` expects an entry
  for the unions this part generates, where it expected none.

## Problem

After parts 1 to 5, the generated mock family covers atomics, arrays, tuples, objects, unions and circular types. A
type that holds a `Date`, a `Map`, a class, a `Promise` or a function still has no generated mock, and neither does any
type around it:

```ts
interface Order {
  id: string;
  at: Date;
  lines: Map<string, number>;
}
createMockDataFn<Order>()(); // one Date member keeps the whole type on the walker
```

When this part is done, every type without a format or structural rule has a generated mock, with the walker's seeded
values. The exceptions are in Limits. And the mock of a class registered with `registerClassSerializer` is a real
instance, where today it is a plain object with no methods.

## Preconditions

- Parts 1 to 5 are merged.
- **The walker's known wrong values are fixed**, in a PR of their own that lands before part 1. "The walker" below is the
  fixed one. Five of those fixes meet this part: static members are left out of a class mock, a recursive Promise ends at
  `maxMockRecursion`, a buffer member is left out when `nonDataTypes` is off, a member named by a unique symbol is no
  longer written under a text key, and a union arm with only non-data members is picked with `nonDataTypes` alone. If one is not on main,
  stop: this part would generate the wrong value.

## Context

### What this part builds on (parts 1 to 5)

- Family tag `mk`, signature `(c: MockCall) => T_<id>`. `c.r` is the random source, `c.o` the options bag the walker
  would hold at that node (undefined options included), `c.d` the default options, read only where the walker falls back
  to a default constant. The value is an expression or a self-returning block. `c` in the sketches below stands for the
  **current accessor**: no arm prints the literal parameter.
- `CodeNS` = no entry = the walker mocks the type at run time, silently.
- Draws are pure registered helpers. They take the `MockRandom` first and draw only through `r.float()`. **One copy of
  each draw**: the body moves out of its old place into the helper, and the old place calls the helper. The helpers'
  file keeps its bodies in the package build, so ordinary code can call them.
- `checkSameValues` (part 1) proves a generated function equal to the walker: values and draw log, 5 calls per seed.
- Part 2: `itemLevel` in the context, `itemContext(c)` for the items of a collection, and the one shared "mock this child"
  step that every child value goes through.
- Part 3: the object arm, and its form for a member that `T_<id>` drops: spread in place as `...({m: <child>} as {})`,
  or, under the scriptc data-only profile, draws only and no key.
- Part 4: a union with an arm not generated yet stays on the walker until this part. So does a union whose arms are all
  skipped when its `T_<id>` lacks at least one of them (`symbol | (() => void)`, `{a: never} | {b: symbol}`),
  and one with an arm only `nonDataTypes: true` brings in (`{a: symbol} | string`).
- Part 5: a recursion frame per entered node on a cycle, pushed inside the shared step. The frames are a context field
  that survives any copy of the context.
- Seeded output is exactly the walker's, and template literals are in part 1.

### What the walker does today, in draw order

| Type                                    | Draws and value                                                                                                                                                                                                                                                                                                                                                         |
| --------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `Date`                                  | one `int(min, max)` over `minDate` (default 1970) and `maxDate` (default `random.now()`, fixed under a seed). Both take a `Date` or a number. min > max throws `minDate cannot be greater than maxDate`                                                                                                                                                                 |
| `URL`                                   | no draw, always a fresh `https://example.com/`                                                                                                                                                                                                                                                                                                                          |
| `Temporal.*`                            | integers, then the `from` text. Date parts: year 1970..2099, month 1..12, day 1..28. Time parts: h, m, s. `PlainDateTime` and `ZonedDateTime` (suffix `[UTC]`): date then time. `PlainYearMonth` and `PlainMonthDay` still draw all three date parts. `Instant`: one `int(0, 4102444800000)`, epoch ms. `Duration`: Y 0..5, M 0..11, D 0..27, H 0..23, M 0..59, S 0..59 |
| `Map`, `Set`                            | a length (`arrayLength ?? int(0, maxRandomItemsLength)`, from the collection's own options, before the shrink), then entries (below)                                                                                                                                                                                                                                    |
| `object`                                | `objectList[int(0, n - 1)]`: the pool's own object, not a copy                                                                                                                                                                                                                                                                                                          |
| user class                              | the object literal of its instance members, no statics: a plain object, never an instance. Changes in stage 1 for a registered class (blocker 7)                                                                                                                                                                                                                        |
| `Promise<T>`                            | below                                                                                                                                                                                                                                                                                                                                                                   |
| `RegExp`                                | `nonDataTypes` on: `regexpList[int(0, n - 1)]`, an `undefined` list = the default list. Off: `undefined`, no draw                                                                                                                                                                                                                                                       |
| function, call signature                | `nonDataTypes` on: a fresh `() => undefined`. Off: `undefined`. No draw                                                                                                                                                                                                                                                                                                 |
| non-serializable native                 | `nonDataTypes` on: a fixed value by type name (`ArrayBuffer(8)`, `SharedArrayBuffer(8)` or an `ArrayBuffer` when the runtime has none, `DataView`, `Int8Array`, `Int32Array`, `Float64Array`, and `Uint8Array [1,2,3]` for every other name). Off: throws `Mock is disabled for non-serializable types.` as a root or an item, and is left out as a member. No draw     |
| `unique symbol` literal                 | the run type's one cached symbol, the same on every call                                                                                                                                                                                                                                                                                                                |
| enum member, type parameter, infer, ref | throws. These nodes never reach a mock (blocker 8)                                                                                                                                                                                                                                                                                                                      |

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
  a key only with `nonDataTypes` on (part 3 does it). An optional one stays a property, so it draws its presence and
  always gets a key:

  ```ts
  createMockDataFn<{f?: () => void; n: number}>()({mock: {seed: 1}}); // {f: undefined, n: 9737}
  createMockDataFn<{f: () => void; n: number}>()({mock: {seed: 1}}); // {n: 2011}, as with no f at all
  ```

  With `nonDataTypes` on, seed 1 gives `f` a function and seed 2 leaves it `undefined`, with the same `n` as when off.

- **`nonDataTypes` does not cover everything non-data.** A Promise member and a symbol member are drawn even when it is
  off.
- **A union whose arms are all skipped** picks among all of them, since none is left. An arm is skipped when it is
  non-data, when all its members are, or when it can never exist. Seeds 1 to 3:
  - `symbol | (() => void)`: a symbol, `undefined` (a function when on), a symbol;
  - `{a: never} | {b: symbol}`: throws `Cannot mock never type.`, `{b: Symbol(…)}`, throws. With `nonDataTypes` on, always
    `{b: Symbol(…)}`: the second arm is then kept, and it is the only one.

### How `T_<id>` prints for these types

Read from emitted type modules (js, ts and scriptc targets):

- **User class**: a plain data shape. Private, protected and accessor members are in (`#private` is in neither the type
  nor the mock). Statics, methods, and function / RegExp / Promise / symbol / buffer members are out. A plain object
  literal of the data members types against it with no cast.
- **Class registered with `registerClassSerializer`, scriptc target only**: `T_<id>` is the class itself. Its data has
  its own type (the class data module), and the family helpers turn data into an instance through the class's handler.
  On the js and ts targets it prints the plain data shape, and an instance is assignable to it.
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

| Form                                                                                                              | tsc                                                                      | scriptc                                                                                             |
| ----------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------ | --------------------------------------------------------------------------------------------------- |
| typed `new Map<K, V>()` / `new Set<T>()` filled in a loop, returned as Map or ReadonlyMap                         | ok                                                                       | ok, runs                                                                                            |
| `new URL('https://example.com')`, `.href`                                                                         | ok                                                                       | **ok, static, runs**: the umbrella's "no lowering" is true of Temporal, not of this                 |
| `new Promise<T>((resolve, reject) => …)` with `setTimeout`, the inner context `{...c, itemLevel: 0}`, frames kept | ok                                                                       | ok, runs. A recursive Promise ends at the maximum, as in Node                                       |
| `undefined as RegExp`, `() => undefined` for `() => string`, a buffer for `Blob`                                  | **error**                                                                |                                                                                                     |
| the same through object: `undefined as object \| undefined as RegExp`, `x as object as T`                         | ok                                                                       | builds. The `undefined` one throws at run time: `undefined is not representable in a 'RegExp' slot` |
| a value of a `never` union: `Symbol('k') as never`, `(x as object) as never`, also `undefined`                    | ok                                                                       | builds, throws at run time (SC9002)                                                                 |
| extra keys in an untyped `const r = {a, f, p}`, then `return r` as `{a}`                                          | ok, keys kept in order (error when all members of the type are optional) | ok, static, keys kept                                                                               |
| a plain object cast to a class type                                                                               | ok                                                                       | **error** SC2002                                                                                    |
| a class handler called on typed data, then the public members set on the result                                   | ok                                                                       | ok, returns an instance                                                                             |
| any function that takes or returns `object`                                                                       | ok                                                                       | SC6107 under `--strict` only                                                                        |
| anything naming a Temporal type, even an interface member                                                         | ok                                                                       | **error** SC2020 / SC2009                                                                           |

### Owner rules for this feature (strict, 2026-12-26)

1. No big change to the architecture beyond the umbrella. A bug fix found on the way is only the smallest fix.
2. Anything else found (bug, doubtful logic, new design, wider refactor, breaking change): describe it to the owner
   with a tiny example, do not build it.
3. Seeded mock output: **no draw changes**, compared with the fixed walker, and no value but one: a registered class
   becomes an instance with the same random values (rule 6).
4. Every new Go kind walk is a visitor under the visitor contract test (labelled switch, row test).

5. No duplicated functionality: a draw is moved into one shared helper, never copied (owner, 2026-12-26).
6. Owner, 2026-12-26: **a class registered with `registerClassSerializer` mocks as a real instance on every target, Node
   included.** Construct it with `new Cls()`, or with its `deserialize` when it has one, then set the random properties.
   The draws stay the same. An unregistered class stays a plain object. The walker gets it first.

### In flight elsewhere

PR #928 edits the restore emitters, `accessors.go` and the format count rules. This part touches none of them.

## Blockers

**1. The Map and Set wrappers are on a cycle in the graph.** For `interface N {kids: Map<string, N>}` part 5's cycle
question says yes to the value wrapper too. A frame for it would divide the options once more and change the values.
Solution: **no frame for the key, value and item wrappers**. The arm passes the type inside the wrapper, never the
wrapper, to the shared "mock this child" step, so that type gets its frame as any child does. The Map or Set itself was
entered by its own parent.

**2. The context of a delayed Promise.** Solution, one rule with part 5: when `promiseTimeOut > 0`, the inner mock gets
`{...c, itemLevel: 0}`: a copy of the whole context with **only the collection level reset**. The recursion frames come
along with the copy, so a recursive Promise ends at `maxMockRecursion`: **part 5 owns the frames, this part only does
not drop them.** `c.o` keeps its shrunk and decayed values. With `promiseTimeOut` 0, the inner mock gets the parent's
context. The inner type then goes through the shared step in both cases, where part 5 enters it. The draw sits inside
the settle step, never before it, or every later draw of the mock shifts.

- Past the limit the inner mock throws (part 5). As in the walker: with no timer the throw reaches the caller, not the
  promise, so a union above can take another arm. With a timer, a loop no finite value fits throws before the promise is
  made (not with `promiseReject` set, which draws no inner value), and any other rejects.
- Rejected: a fresh context without the frames. A type like `interface Loop {p: Promise<Loop>; n: number}` would schedule
  timers for ever.

**3. Members that `T_<id>` drops.** The walker writes a key for a RegExp, Promise or optional function member, and
`T_<id>` has none. Solution: part 3's form, unchanged (Context). An optional one keeps its presence draw, with
`nonDataTypes` on and off:
`...({f: <r>.float() > … ? undefined : c.o.nonDataTypes ? () => undefined : undefined} as {})`. A buffer member is written
only with `nonDataTypes` on, like a method, so its key sits in a conditional spread. For an optional buffer member, take
the presence draw and the absent key from the fixed walker. In the scriptc data-only profile no key is written, but the
draws stay. Rejected: leaving out the members the walker writes, which changes `Object.keys` and the draws.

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

**7. The mock of a registered class is an instance.** One rule for both targets: draw the members as today, then **build
what the class's decoder builds from that data, then set the random properties on it**.

```ts
class Money {
  cents = 0;
  half() {
    return this.cents / 2;
  }
}
registerClassSerializer(Money);
createMockDataFn<Money>()({mock: {seed: 3}}); // today {cents: 3585}, then Money {cents: 3585}, half() works
```

Tried on a throwaway copy of the walker: 6 registered classes (zero-arg, constructor arguments, private / protected /
readonly, getter and setter over a `#private` field, generic, `extends Error`), seeds 0..299. The random numbers read
are the same before and after registering, and `validate` accepts all 1,800 instances (it reads properties, never
`instanceof`). Re-check: register each class between two sweeps of one mock function and compare the draw logs.

- **Where the class is looked up.** js and ts targets: at run time, in the registry the decoders use, by type id and
  then by class name. The generated function reuses their lookup, which refreshes when the registry changes. So a class
  registered **after** the mock function was created is an instance from the next call, and one unregistered goes back
  to a plain object. scriptc target: at build time, from the registration the build read. There the walker's registry is
  always empty, so the walker keeps giving a plain object until the generated arm exists.
- **No `deserialize`**: `new Cls()`, through the registry's existing function. If the constructor throws, the mock
  throws its `[data-class-constructor-failed]` message, which already says to register a `deserialize`.
- **With `deserialize`**: it gets the random data. What it throws, the mock throws. A `deserialize` that changes a value
  (upper case) is overruled by the random one.
- **Own `serialize`**: its `deserialize` reads the wire (`'5 EUR'`), and a mock has none, so it is never called.
  js and ts targets: `new Cls()`, then the properties. It works for a constructor that only stores its arguments
  (`class Price {constructor(readonly amount: number) {}}`). If the constructor throws, the mock throws `[mock-class-constructor-failed]`, names the hook and quotes the class's error. scriptc
  target: the typed handler offers no other way in, so the type answers `CodeNS` and part 10 makes it throw, naming the
  hook.
- **Setting the properties.** Every drawn key is set, readonly, private and protected ones included, through a setter if
  there is one, with these exceptions:
  - a drawn `undefined` is not set, as in the decoders, so an absent optional keeps the class's own default;
  - a member that refuses writes is skipped in silence (`Reflect.set`): a getter with no setter, whose draw is thrown
    away, and every property of an instance frozen by its constructor;
  - a method is never replaced, `nonDataTypes` on or off: the instance has its own. It is taken out of the data first, so
    `deserialize` does not see it either;
  - `__proto__` is skipped.
- **scriptc target**: the arm's typed data goes through the class's handler, as `removeUnknownKeys` does. With a custom
  `deserialize`, the public, writable members are then set one by one, under the same `undefined` rule. Typed code cannot
  set a readonly or private one: `deserialize` had it in its data. A class with such a member and no `deserialize`
  throws the handler's existing message.
- **Hooks**: a hook's `value` for the class replaces the whole node, and nothing is constructed. One for a member lands
  in the data, so in the instance.
- **`invalid: true`**: every object on the path to the wrong value is still copied to a plain one, as today, until part 9
  rebuilds it with this same step. The rest are instances.
- Rejected: `Object.create(Cls.prototype)` (skips the constructor, so a method that reads a `#private` field throws).
  Deleting the class's default for an absent optional: `FatalError` would lose its `isFatal` mark, and typed scriptc code
  cannot delete.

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
that takes `globalThis.Temporal`, which every generated Temporal body calls first. The walker's accessor calls it too,
so the text exists once. Part 7c reuses it.

**11. A union whose arms are all skipped, with an arm its `T_<id>` lacks.** Part 4 leaves it on the walker, because that
arm has no type to be cast to. Solution: this part generates **every** such union, with the walker's pick among all the
arms. In JavaScript output no arm needs a cast, and TypeScript output has no entry for such a
union (below). The throw of a `never` member stays.

The same answer covers the second case part 4 leaves on the walker: **an arm only `nonDataTypes: true` brings in**
(`{a: symbol} | string | number`). The pick list then depends on a run time option, so the code holds both lists of
positions. `{a: never} | {b: symbol}` is both cases at once: `c.o.nonDataTypes?[1]:[0,1]`.

```ts
const arms0=c.o.nonDataTypes?[0,1,2]:[1,2];
switch(arms0[mockUnionArm(c.r,c.o.unionIndex,arms0.length)]){case 0:return {a:…};…}
```

- Proven in a throwaway copy during part 4: values and draws match the walker, with the option on and off, for every
  `unionIndex`, alone and in a member.
- Measured 2026-12-27, in a native build of the plain output and under the scriptc target: picking such an arm throws
  `expected string at $, got object`, where the walker gives the value.
- **A native program keeps today's answer** (owner, 2026-12-27). So measure the two open points first. Where generated code
  would answer another way in a native program, that union stays on the walker there, and part 10, which deletes the
  walker, needs an answer for it.
- So such a union has no entry in **any TypeScript output** (approved 2026-12-27): the resolver cannot tell a plain
  TypeScript output that is then built natively. JavaScript output generates them all.

**12. Shapes a native program cannot take from generated code.** Measured 2026-12-27 with scriptc 0.5.1:

| Shape                                                                  | Generated, in a native program                                                             | Stays on the walker in  |
| ---------------------------------------------------------------------- | ------------------------------------------------------------------------------------------ | ----------------------- |
| a union with an arm its `T_<id>` lacks (blocker 11)                    | throws at the pick                                                                         | every TypeScript output |
| a Map or Set on a loop, `interface T {kids: Map<string, T>}`           | throws `expected map<…> at $.kids, got Map`, as the JSON decoder of the type does today    | every TypeScript output |
| a Map or Set of a class with a private or protected member | throws `expected map<…> at $, got Map` | every TypeScript output |
| a Set item or Map key of `undefined`, `void` or RegExp                 | does not build (SC1090)                                                                    | every TypeScript output |
| a RegExp or function as a root, an item or a Promise's value, `RegExp[]` | throws on the cast of `undefined` | every TypeScript output |
| a buffer as a root, an item or a Promise's value, and any object with a buffer member, `{b: Uint8Array}` | throws, or does not build inside a Set | the scriptc target |
| a class with its own `serialize`                                       | no way into its handler (blocker 7)                                                        | the scriptc target      |

**13. The Go loop facts pick other arms than the walker.** For a union, `MockSteps` skips only the arms that are not
supported. The walker also skips an arm no value fits and one with nothing but non-data. So
`interface L {p: Promise<L> | (() => void); n: number}` ends in the walker and gives `undefined` in generated code.
Smallest fix, its own commit: the same arms in both.

None found for: the cache format (no other family's bytes change), the wire, the public API, bundle size (helpers are
served only to entries that call them).

## Design

### Helpers

Moved into part 1's draw file, not copied. The old place calls the helper, and its public signature does not change:

- **date** `(r, min?, max?)`: the body of `MockRandom.date`, its defaults, `r.now()` and its throw included;
- **regExp** `(r, list)`: the body of `MockRandom.regExp`. The list is required: the method passes its default constant,
  and generated code passes `c.o.regexpList ?? c.d.regexpList`. So the default list keeps one home;
- **Temporal text**: a date text, a time text and a duration text, from the walker's Temporal mocks, which then call
  them. Each draws its integers in order and returns a string. Callers join them (`date + 'T' + time + '[UTC]'`) and
  slice the date text for `PlainYearMonth` and `PlainMonthDay`, so the unused draw stays. No Temporal type in their
  signatures. `Instant` uses the int helper;
- **the Temporal check** (blocker 10).

New: **the instance step** `(entry, data, methodNames, set) => instance`, a pure helper, so a client that mocks nothing
does not carry it. A pure function cannot name `Reflect`, so `set` is `Reflect.set`, passed in. The walker and the js / ts
arm both call it, so the rules of blocker 7 exist once. Its result is cast to the type of `data`, so the entries still hold
no `any` / `unknown`, but for the `new Promise<unknown>` of a Promise.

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
  protected and accessors included, statics skipped as in the walker. Then blocker 7: on js and ts, the data goes
  through the instance step if the registry has the class, else it is the mock. An anonymous class has no lookup. On
  scriptc, the handler and the member writes are printed only for a registered class.
- **object**: the pool pick, the pool's own object.
- **Promise**: `new Promise<unknown>(…)`, cast to its type, with one settle step: reject on a truthy `promiseReject`, else resolve the inner
  mock, and reject what it throws. A timer runs it when `promiseTimeOut > 0`, else it runs in place. Contexts per
  blocker 2.
- **RegExp**: the helper when `nonDataTypes` is on, else `undefined`, without a cast (see "What shipped differently").
- **Function, call signature**: a fresh `() => undefined` when on (a test pins that two draws differ), else `undefined`.
  This also generates every object with an optional function property (blocker 3), which part 3 leaves on the walker.
  Methods of an object are already part 3's.
- **Union whose arms are all skipped, or with an arm only `nonDataTypes: true` brings in**: part 4's arm, its last
  refusals lifted (blocker 11).
- **Non-serializable natives**: the throw when off. When on, the constructor picked by name at build time, `Uint8Array`
  for any other name, always cast through `object`. Whether `SharedArrayBuffer` exists stays a run time test.
- **`unique symbol` literal**: `Symbol('<description>')` hoisted once per entry, so it is the same on every call. It is
  not the run type's own symbol, nor the one of another entry. mion's own checks compare descriptions, so none sees it.
- **Enum member, type parameter, infer, ref**: `CodeNS` (blocker 8).

Reused with no change: the resolver demand, the dispatch, the signature row, the partial coverage option. A container,
object or union that waited on one of these kinds becomes generated with no code of its own (`Date[]`,
`[() => void, number]`, `string | Date`).

### Stages (each leaves the tree working)

1. **The walker builds instances**: the instance step, its call in the walker's class case, its tests, the docs line. One
   commit, no generated code. `checkSameValues` learns to compare instances here, so parity is exact from stage 4 on.
2. The draws moved, the old places calling them, the ids regenerated. Every existing mocking test passes unchanged.
   The comparisons for the other new kinds of value added to `checkSameValues`, with their failing pairs.
3. Date, URL, Temporal, `object`: arms, grid cells, parity cases.
4. Map, Set, user classes, the instance step and the scriptc handler path.
5. RegExp, functions, non-serializable natives, `unique symbol`, unions whose arms are all
   skipped or with an arm only `nonDataTypes: true` brings in.
6. Promise.
7. The two passes, each its own commit.

## Tests

- **Go, grid.** The `mock` cells of class, `object`, regexp, promise, function and call signature kinds and of the
  Map / Set shape rows flip to `code` where the row's inner types are generated (the busy ones wait for part 7: add plain
  shape rows, as parts 2 and 3 did). The four never built kinds stay `unsupported`, their reason saying it is final.
- **Go, class sub kinds.** The sub kind switch is labelled for the visitor contract and has a row test over every sub
  kind, each Temporal type included. Break one row on purpose, watch it fail, restore it.
- **Go, typed output**, plain TS and scriptc profiles: no `any` / `unknown` in the entry for every arm, and for an
  object and a class with a dropped member of each kind.
- **Go, classes.** js and ts profiles: the entry asks the registry by id and name, an anonymous class does not. scriptc
  profile: nothing for an unregistered class; the handler for a registered one; the handler and the public writable
  members with a custom `deserialize`.
- **Go, frames.** `interface N {kids: Map<string, N>}` and the Set form: a frame for `N`, the property and the Map, none
  for the wrappers. `Loop`: the delayed context resets `itemLevel` and nothing else.
- **Go, seam.** No `mk` entry and no diagnostic for: a bounded Date, a bounded Temporal, a formatted URL, a Map with
  `contains`, and, on the scriptc target, a class with its own `serialize`.
- **JS, one copy of each draw.** Before stage 2, record what `MockRandom.date`, `MockRandom.regExp` and each plain
  Temporal mock give for a few seeds and a spread of arguments (no bounds, one bound, `Date` and number, min = max,
  min > max, a one-item list), and add them to part 1's table test: the moved bodies must give the same values and throws.
  Part 1's test over the built `dist` gains the two `MockRandom` methods.
- **JS, `checkSameValues`** learns the new kinds: Temporal by type and text, URL by `href`, RegExp by source and flags,
  functions as "a function", typed arrays, `ArrayBuffer`, `SharedArrayBuffer` and `DataView` by constructor and bytes, a
  Promise by its settled value or its rejection, waited for before the next call. Each gets a pair that must fail (two
  Temporal types with one text, two orders of settling). This part adds nothing to `ALLOWED_DIFFERENCES`.
  An instance: same prototype, same own keys and values, and same values from the prototype's getters (a `#private`
  value is no own key). Failing pairs: an instance against a plain object, and two instances that differ only in a
  setter's value.
- **JS, registered classes** (walker in stage 1, both after stage 4), each: instance or not, `validate` accepts it, same
  draw log as before registering:
  - zero-arg; with `deserialize`; generic; in an array, a Map value, a union arm; a field of its own type at the last
    recursion level;
  - readonly, private and protected members; a `#private` field behind a getter and setter; a getter alone keeps its
    computed value; a frozen instance; an absent optional keeps the default; a method survives `nonDataTypes: true`;
  - a RegExp and a Promise member: the class's own when nothing is drawn, the drawn one else;
  - registered, unregistered and registered again between calls of one mock function; a subclass that is not registered
    stays plain;
  - a constructor, a `deserialize` and a setter that throw: the error reaches the caller, the constructor's inside the
    registry's message;
  - own `serialize`: the instance, and its `deserialize` is never called;
  - a hook `value` for the class (no constructor call) and for a member; `invalid: true` still fails `validate`.
- **JS, parity suite** (part 1's): a case for every row of the Context table, both call shapes, every one through
  `checkSameValues`, seeds 1..50.
  - Option bags: `nonDataTypes` on and off; `minDate` / `maxDate` as Date, as number, and inverted (same throw);
    `arrayLength` 0 and 5; `maxRandomItemsLength`; custom, one-item and `undefined` lists for `regexpList`, custom and
    one-item for `objectList`; `promiseTimeOut` 0, 1 and 5; `promiseReject` as an Error, a string and 0.
  - Shapes: `Set<boolean>` with length 5 (the attempt limit), `Map<boolean, number>` (values drawn for duplicate
    keys), Map in Map in array (the shrink), a class with private, protected, accessor, optional, method, function,
    RegExp, Promise, symbol, buffer and static members (one static named like a field), a class in an array and as a Map
    value, all of them registered and not registered, `{b?: Uint8Array; n: number}`, a union with a Date arm, and with a
    function arm.
  - Unions whose arms are all skipped: `symbol | (() => void)`, `RegExp | Promise<string>`, `{a: never} | {b: symbol}`
    (values and throws), alone, as a member and in an array, with `unionIndex` unset, 0 and 1. The rows of
    `{a: symbol} | string` move here from the walker rows of `coverage.test.ts`, `nonDataTypes` on and off.
  - `{f?: () => void; n: number}`, with `nonDataTypes` on and off, `optionalProbability` 0, 0.5 and 1, and
    `optionalPropertyProbability: {f: 1}`: the value after `f` proves the presence draw.
  - On a cycle, with `maxMockRecursion` 1, 2, 3 and `optionalProbability` 1: `N` above, a Set of itself, a class with an
    optional field of its own type. An extra frame on a wrapper must make a case fail: try it once.
  - Promises: `Promise<number>[]` with a timer (settle order), `Promise<number[][]>[]` with 0 and 1 (the level), an object
    with a Promise before a string (with a timer the string is drawn first), and `Loop` with a timer and without: both throw
    in the caller. `{p: Promise<Loop | null>}` ends at `maxMockRecursion`, for 1, 2, 3 and the default.
- **JS, one test each**: the pool object is the same object, two function draws differ, the `unique symbol` is stable
  across calls, the missing Temporal message is unchanged.
- **Existing, unchanged**: `mockSeed`, `mockPromiseTimer`, `uniqueItemsMockCallables`, `regexpNotData`, `urlObject`,
  `nonDataMembersSkipped`, `containsClassItems` (part 7's rule, still on the walker), the fuzz lanes `unit`, `types` and
  `nondata`. **No existing test is known to change for the instances**: found by search, no test mocks a class it
  registers. `classAccessors` mocks an unregistered one, and `generatedCodeAudit` only creates a mock function for its
  two registered errors, so it now reads their entries too.
- **Strict typed output** (`compile-cli-ts`): mock sites for a Date, a Map, a Set, a URL, a Temporal type, `object`, a
  class with a private member and a method, a Promise, a RegExp, a function, an optional function property, a
  `Uint8Array`, a `Blob`, a `BigInt64Array`, a `unique symbol`.
- **Fuzz smoke test**: Date, Map, Set, a class, a RegExp and a function move to the shapes that run the generated
  function, and the `nondata` floor goes up (Fuzzing).
- **scriptc suites**: no pin raised. Temporal cases sit in their own file, listed in `JS_ONLY_FILES` with the usual SC2020
  reason, so the rest builds. A native check that a mock of a registered class is an instance and its method runs:
  zero-arg, and with a `deserialize`.

## Docs

`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`, existing section "Compiler Limits": its row on
classes lists "mocks of classes, callables, or types with methods" as limits. Correct it to what the scriptc suites
prove after this part, and only that.

`07.mocking.md` in the same folder, section "Generating Mock Data": one or two lines. A class registered with
`registerClassSerializer` mocks as a real instance, any other class as a plain object. If its constructor refuses random
values, give the property a format or supply it with a hook. No option changes. The PR description names the change
as user visible.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

The oracle is the walker, through part 1's hook in the runner: `checkSameValues` runs on every random type that has an
`mk` entry, in the `types` and `nondata` lanes. This part gives entries to most of what is left: random types with a
Date, Map, Set, class, Temporal, RegExp, function or Promise in them. Raise the `nondata` floor (the share of drawn
types whose generated function ran) to just under what three seeds measure; only formatted types should still be
missing. No new lane. Random types never hold a registered class, and `structuredClone` would lose its prototype, so
instances are proven by the fixed cases above.

## Out of scope

- The object arm, methods, required function properties, symbol-keyed members: part 3.
- The recursion frames, the count and the decay: part 5.
- Bounded Date and Temporal, formatted URL, `contains` / `uniqueItems` / bounds on Map and Set, sampling retries: part 7.
- Hook values, date bounds and lengths from a hook, Map / Set cursors: part 8.
- `invalid: true`: part 9.
- Removing the walker, its throws (blocker 8) and the partial coverage option: part 10.
- Findings: nobody, until the owner decides.

## Limits

- On the scriptc target, a class with its own `serialize` stays on the walker, as a plain object, until part 10's throw.
- A registered class whose constructor, `deserialize` or setter refuses random values now makes the mock throw, where it
  gave a plain object. A random `string` is no e-mail: the property needs a format, or a hook.
- What a constructor does besides storing values (a counter, a clock, `Math.random`) does not follow the seed.
- An instance keeps the class's defaults for absent optionals, so `optionalProbability: 0` does not empty them, and
  `FormattedObject<Cls, {maxProperties: 4}>` fails for a registered class that always has 5 properties. An unregistered
  one still passes.
- Types with a format or structural rule stay on the walker until part 7.
- A Temporal type does not build with scriptc 0.5.1, mocked or not.
- In TypeScript output, the shapes of blocker 12 stay on the walker.
- In a native program, a Promise that is a root or a list item gives nothing: a compiled function returns data only.
- `object` stays dynamic under `scriptc --strict` (SC6107).
- Kept as they are, not decided by the owner: with `nonDataTypes` on, `Blob`, `Error`, `WeakMap` and `BigInt64Array`
  mock as a `Uint8Array [1, 2, 3]`; with it off, Promise and symbol members are still written.

## Done when

- Every type of the Context table runs a generated, typed `mk` function, alone and nested, except the Limits.
- The parity suite passes for all of them, with `nonDataTypes` on and off and `promiseTimeOut` 0 and above 0, on a
  cycle and off it.
- No union is refused any more in JavaScript output, except for an arm with a format or structural rule. TypeScript output
  refuses the shapes of blocker 12.
- An object with an optional function property has an `mk` entry, with the walker's keys and draws.
- The Map / Set wrappers get no recursion frame. A delayed Promise keeps its frames and its shrunk options and restarts
  `itemLevel` at 0. Each has its test, and `Loop` ends.
- A registered class mocks as an instance on js and ts, and is built by its constructor on scriptc, from the walker and from generated code, with every case
  of blocker 7 tested.
- No draw changed, no value but registered classes changed, and `ALLOWED_DIFFERENCES` gained nothing.
- The date, regexp and Temporal draws exist once, called by `MockRandom` or the walker and by generated code.
- The fuzz smoke test and the raised `nondata` floor pass.
- The entries hold no `any` / `unknown`, but for the `new Promise<unknown>` of a Promise, and type-check under the strictest tsconfig. No scriptc pin was raised.
- The class sub kind row test and the grid pass. The four never built kinds are listed as final.
- Every existing mocking, validation and fuzz test passes unchanged.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Owner questions

None left. Decided:

- Owner, 2026-12-27: a native program keeps today's answer for `{a: symbol} | string` with `nonDataTypes` on (blocker 11).
- Owner, 2026-12-26: a class with its own `serialize` whose `new Cls()` throws has no wire to give its `deserialize`, so its mock
  **throws** and says to supply the value with a mock hook, on Node too (today: a plain object, so breaking for such classes). It needs its own
  text: today's constructor message says to register a `deserialize`, which this class has.

```ts
class Price {
  constructor(readonly amount: number) {
    if (typeof amount !== 'number') throw new Error('amount');
  }
}
registerClassSerializer<Price, string>(Price, {serialize: (p) => String(p.amount), deserialize: (w) => new Price(Number(w))});
createMockDataFn<Price>()(); // throws: supply it with a mock hook
```

## Findings for the owner (rule 2, not built)

- **A: `ReadonlyMap` and `ReadonlySet` count as non-serializable.** `createMockDataFn<ReadonlyMap<string, number>>()()`
  throws `Mock is disabled for non-serializable types.`, and gives a `Uint8Array` with `nonDataTypes` on. `Map` mocks
  fine.
- **B: a `BigInt64Array` prints as `BigInt64Array<never>` in the emitted `T_` types**, so no real one is assignable to it.
- **C: `objectList: undefined` crashes.** `createMockDataFn<object>()({mock: {objectList: undefined}})` throws `Cannot
read properties of undefined (reading 'length')`, while an undefined `anyValuesList` or `regexpList` falls back to the
  default pool. Generated code keeps it, by parity.
- **D: an absent optional member named like an `Object.prototype` or error member fails `validate`.** The walker writes
  the key holding `undefined`, and the check for those names sees it as present: `{n: number; toString?: string}` gives
  `{n: 2011, toString: undefined}`, refused for 90 of 200 seeds, and `class E extends Error {}` gives `stack:
undefined`, refused for 106 of 200. Smallest fix: leave the key out for those names, same draws.
