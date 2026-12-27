---
type: feature
spec: full-plan
size: complex
status: open
created: 2026-12-26
---

# Generated mocks part 4: unions and intersections

## Size

`complex`, one PR: one new arm in the mock emitter, one pure helper, a result type for hoisted functions, and tests in
Go and TS. No new layer, option or diagnostic. Intersections need no code.

## Problem

After parts 1 to 3, a type holding a union still has no generated mock, and neither does any type around it:

```ts
type Pet = {kind: 'cat'; lives: number} | {kind: 'dog'; name: string};
interface Owner {id: string; age: number | null; pet: Pet; active: boolean | 'unknown'}
createMockDataFn<Owner>()(); // walker, only because of the unions
```

`Pet` should give this, with the same values as the walker for the same seed:

```ts
return function mk_x_Pet(c: MockCall): T_Pet {
  switch (rndUnionArm(c.r, c.o.unionIndex, 2)) {
    case 0: return {kind: 'cat', lives: rndNumber(c.r, …)};
    default: return {kind: 'dog', name: rndString(c.r, …)};
  }
}
```

## Context

### Preconditions

Read the merged fixes before building. If one is not on main, stop: this plan relies on it.

- Parts 1, 2 and 3 are merged.
- **The walker's known wrong values are fixed on main.** For unions: an arm whose members are all non-data
  (`{a: symbol} | string`) and an arm that can never exist (`{a: never} | string`) are never picked, a `unionIndex`
  that is not a whole number throws the range error, and the next arm is tried after every kind of sampling failure.
- **A warm disk cache no longer keeps an old arm order.** Two spellings of a union share one type id, and a cached
  function is made again when the order of its arms changed. Without that, a seed could give another arm than the
  walker.
- Branded template literals (`` `id-${string}` & {__brand: 'x'} ``) keep their base. Nothing here depends on it, but
  they are one more case for the parity suite.

### What this part builds on (parts 1 to 3)

- Family tag `mk`, signature `(c: MockCall) => T_<id>`. `c.r` is the random source, `c.o` the options bag the walker
  would hold at that node. The value is an expression (`CodeE`) or a self-returning block (`CodeRB`).
- `CodeNS` = no entry, no diagnostic: that type, and every type that reaches it, runs on the walker.
- `c.d` is the default options bag. Draws are pure registered helpers that take the `MockRandom` first (`rndInt`, …).
  Each is the only copy: the walker calls it too.
- `checkSameValues`: the one check of values and draw logs against the walker, on fixed and random types.
  `ALLOWED_DIFFERENCES` is empty and stays empty here.
- Part 2: the one shared **"mock this child" step**, `itemContext` / `slotContext`, and the root check that refuses any
  type reaching a circular node. That check already covers circular unions: this part adds nothing for them.
- Part 3: objects, and the forms for index signatures, the mixed object under scriptc included.
- **Assumption**: part 1's two owner questions follow its recommendations (exact seeded parity with the walker,
  template literals in part 1).

### What the walker does (after the fixes)

The union arm of `packages/run-types/src/mocking/mockType.ts`:

1. The pick list is `children` without the arms marked `notSupported`, the arms whose members are all non-data, and the
   arms that can never exist. When no arm is left, it is all the arms.
2. No arm at all: throws `Cannot mock union with no branches.`
3. `unionIndex` set: it indexes the pick list. Outside the list, or not a whole number, it throws
   `unionIndex must be between 0 and the number of types in the union.`
4. Not set: `random.int(0, length - 1)`. **One draw, also for a list of one arm.**
5. The arm is mocked with the options unchanged. So `unionIndex` reaches every union below: `unionIndex: 1` picks the
   second arm of each, and `unionIndex: 2` throws when any union on the way has two arms.
6. With no `unionIndex`, an arm that fails to sample hands over to the next one, `(index + offset) % length`, and the
   last failure is rethrown. Nothing generated before part 7b can fail that way.

**Check point 3 in the merged fix.** This plan assumes one list for both the draw and `unionIndex`, as today for
`string | symbol`. If the fix lets `unionIndex` still name a skipped arm, the two lists differ: the cases then follow
the `unionIndex` list, and the draw goes through a literal list of the positions it may pick. Only unions with a
skipped arm are concerned.

### What the arms look like (read with a throwaway Go probe over about 50 types)

| type                                     | arms the emitter and the walker see                                         |
| ---------------------------------------- | --------------------------------------------------------------------------- |
| `string \| boolean`                      | `string`, `false`, `true`: three arms, so a string comes 1 time in 3        |
| `boolean \| undefined`                   | `undefined`, `false`, `true`                                                |
| `'b' \| 'a' \| 3 \| null \| undefined`   | `undefined`, `null`, `'a'`, `'b'`, `3`                                      |
| `E \| string` (numeric enum)             | `string`, then one literal per enum value                                   |
| `string \| symbol`                       | both, the symbol marked `notSupported`                                      |
| `(A \| B) \| C`                          | flat: the checker never puts a union directly in a union                    |
| `boolean` alone                          | not a union: the boolean kind (part 1)                                      |

A "nested" union is always one below a property, an item, a slot or an index value.

### Intersections never reach an emitter

`pkg/cachegen/runtype/intersection_collapse.go` turns every intersection into something else at build time:

| source                                 | what the emitter gets                         |
| -------------------------------------- | --------------------------------------------- |
| `{a: string} & {b: number}`            | one object literal                            |
| `{a: string} & ({b: 1} \| {c: 2})`     | a union of two object literals                |
| `(string \| number) & {__brand: 'x'}`  | a union of `string` and `number`              |
| `string & {__brand: 'x'}`              | `string`                                      |
| `string & number`                      | `never`                                       |

No code gives a node the kind `KindIntersection`, and `TestIntersection_NeverEmitsKindIntersection` pins it. The
walker's own `intersection` case is dead. So there is **nothing to generate**: parts 1 to 3 and the union arm cover
them all.

## Blockers

**1. Arm order: the emitter's must be the walker's.** They are the same list, so nothing has to be sorted or matched:

- The serializer (`pkg/cachegen/runtype/serialize.go`, union case) writes the arms once, into `Children`, in the
  checker's order. `finalizeUnion` never touches it: it fills a separate reordered copy, `SafeUnionChildren`.
- The JS run type's `children` is printed from that same `Children`, and its `notSupported` flag from the same
  `NotSupported` field the emitter reads.

Solution: the arm list is `rt.Children` without the skipped arms (blocker 3), in that order. Never
`SafeUnionChildren` and never the flat layout the JSON families use (it reorders and merges object arms). Re-check: the
parity suite with `unionIndex` 0 to n-1, on the types of the table. Rejected: sorting arms by id at build time (changes
seeded output); reading the order from the JS graph at run time (the generated code must not need the graph, part 10
removes it from the bundle).

**2. A hoisted function has no result type, so literals widen.** A block inside an expression (`{p: <union block>}`) is
moved to a function by `wrapAsCtxFn`. For a family like this one it gets no result annotation, so TypeScript infers it
and `kind: 'cat'` becomes `string`: TS2322 at the property. A union of object literals is the first child that needs
it. Solution: a hoisted mock function is annotated with the `T_<id>` of the node on top of the walker's stack, which at
that point is the hoisted child (`handleCodeInterpolation` runs before the pop). Make it a new row kind in the
signature table ("the value type of the current node"), used by `mk` only, so no other family's text changes. The type
import follows by itself. Checked on a throwaway copy with `removeUnknownKeys`: `function(v:any):T_xOHtT9a{…}` for a
property, an optional property, an array item and a tuple slot, each with its own type and import. Its parameters: part
2 already records the type of each context local. Rejected: a cast on each arm (hides real mismatches, needed on every
literal object); `as const` (makes arrays and objects readonly, refused by a mutable `T_`).

**3. The generated code must skip the same arms as the walker.** Three reasons to skip, and the emitter must know each
at build time:

- *Marked `notSupported`*: the flag is on the node already.
- *All members non-data*: `ValueNonData(arm) != Data`, the rule the type printer uses to drop an arm from `T_<id>`
  (`IsNonDataArm`). So every arm left is one `T_<id>` has, and its value types. It covers `notSupported` too.
- *Can never exist*: `{a: never}`, or an object holding one through required members only. `T_<id>` keeps such an arm.
  Leaving it out types fine, but the emitter needs the rule.

Solution: one copy of the rule. If the merged fix marks the arm on the run type at build time, the emitter reads that
mark. If the walker works it out at run time, this part moves the rule into the serializer, as a mark next to
`notSupported`, and the walker reads it. That walk over kinds is a visitor with a labelled switch and a row test.
Rejected: a second copy of the rule in Go beside the walker's; they would drift, and a seed would give another arm.

**Every arm skipped.** The walker then picks among all of them. When `T_<id>` has them all (`{a: never} | {b: never}`),
the union is generated like any other, and throws as the walker does. When it does not (`symbol | (() => void)`), an
arm has no type to be cast to: the union answers `CodeNS` and stays on the walker until part 6.

**4. A union with one arm that has no generated form yet** (a formatted string, a `Date`, a class). Solution: the
**whole union** answers `CodeNS`, through part 1's seam, so the type around it does too. Nothing half generated:

- the generated code cannot call the walker for one arm (it is untyped, and needs the graph);
- leaving the arm out changes the values, and gives wrong odds.

The type becomes generated with no change here once the part that owns the arm lands: 5 (circular), 6 (native and
non-data), 7a to 7e (formats and rules).

**5. The grid's union row cannot show this arm.** It wraps the "busy" object (a `Date`, a lowercased string), so its
mock cell stays `unsupported` until part 7. Solution: as part 2 did, one more shape row, a union of plain atomics, with
a cell for every family.

None found for: bundle size (mock entries come only from mock sites), the cache format (no other
family's bytes change), the wire, public types, scriptc (Limits).

## Design

### The union arm

One shape for every union, always a self-returning block:

```ts
switch (rndUnionArm(c.r, c.o.unionIndex, 3)) {
  case 0: return <arm 0>;
  case 1: { const _r: T_rec = {}; …; return _r; }   // an arm that is a block keeps its statements
  default: return <arm 2>;                          // the last arm, so every path returns
}
```

- **Arms**: blocker 1's list. **Refusals**: a pick list with an arm `T_<id>` drops (blocker 3), then any arm that
  answers `CodeNS`.
- **One arm left** (`string | symbol`, `{a: never} | string`): `rndUnionArm(…, 1); return <arm>;`. The draw stays, and
  so does the range check.
- **No arm at all**: the checker has no such type (it is `never`), so there is no case for it.
- **Arms go through part 2's shared "mock this child" step**, with the union's own context **unchanged**. A union is
  not an item collection and has no slot bag.
- **Every arm reads options and random from the current accessor**, never from the literal `c`. In a list it is `ci`.
- **Both nodes stay visible to the shared step, inlined or not**: the parent enters the union node, and the union
  enters each arm. Part 5 counts recursion in that step and part 8 asks the hook there, first at the union, then at the
  picked arm. So an unnamed arm is never compiled around the step.
- **No cast on an arm.** Each arm's value is its own `T_<arm>`, which `T_<union>` accepts. Checked with TypeScript
  6.0.3 under `strict`, `exactOptionalPropertyTypes` and `noUncheckedIndexedAccess`, with no `any` / `unknown`: atomics
  with bigint, null and undefined; mixed literals; objects with and without a discriminator; arrays, tuples and records
  as arms; unions in a property, a list and an index value. The arms keep the casts they already have (part 2's tuple,
  part 3's optional property).
- `intersection` stays `CodeNS`, for good. Its grid reason says "the serializer collapses it", not "a later part", so
  part 10 does not count it as uncovered.

### The pick helper

`rndUnionArm(random, index, count)`, a pure function in part 1's helpers file. **It is moved out of the walker, not
copied**: the walker's pick and its range check become this helper, and the walker calls it with the length of its pick
list.

- `index` undefined: `int(0, count - 1)`, always one draw;
- else the range check with its exact text, then `index`, no draw. A value that is not a whole number (`0.5`, `NaN`)
  fails the same check. The `switch` relies on it: it would fall into `default` silently.

### The seam for part 7b

Nothing to build here: before 7b no generated arm can fail to sample. The shape allows it, because the pick is one
value and the `switch` is one statement. 7b keeps the `switch` as it is and wraps it in its retry loop, in **every
union with two or more arms**. There is no check "can this arm fail": a hook can make any arm fail. A union with one
arm left has no next arm and stays as it is.

```ts
const n = rndUnionArm(c.r, c.o.unionIndex, 3);
for (let k = 0; ; k++) {
  try {
    switch ((n + k) % 3) { … }                      // the same cases
  } catch (e) {
    if (c.o.unionIndex !== undefined || k === 2 || !<sampling failure, 7b's test>(e)) throw e;
  }
}
```

It starts at the drawn arm, a failed arm's draws stay used, the last failure is rethrown, and with `unionIndex` set the
first failure is. Written and run against TypeScript and strict scriptc: it types with no return after the loop, and
gives the same values in Node and in the native build.

### Rejected shapes

- A hoisted list for a union of only literals (`list[n]`): shorter text, but a second shape with no gain in behaviour.
- A nested ternary: no place for an arm that needs statements, nor for 7b's try. An inline function call per union:
  works, but the walker's hoisting already does that once per factory.
- One function per arm: more text, and the arms would be hidden from the shared step.

### Stages (each leaves the tree working)

1. **Helper and result type.** `rndUnionArm` moved out of the walker, ids regenerated
   (`pnpm miondevx core codegen builtinpurefns`), its tests. The signature table's new row kind for hoisted functions,
   with its test.
2. **The skip rule.** One place for it (blocker 3), with its row test if a walk is needed.
3. **The arm.** The refusals first, with their tests, then the `switch`, the grid's shape row, the Go output tests.
4. **Parity and typed builds.** The parity group, the strict typecheck sites, the scriptc suites, the fuzz smoke test
   and floor.
5. **Passes.** simplify-comments over every touched source file, committed on its own.

It fills one case of the mock `EmitVisitor`, which is already under the visitor contract test. The only new walk over
kinds is blocker 3's, and only if the merged fix left the rule in the walker. It is then a visitor with a labelled
switch and a row test (`ts-go-runtypes/AGENTS.md`).

**Seeded output: unchanged.** Every draw stays where the walker makes it. `mockSeed.test.ts` passes as it is.

### Owner's rules for the build

- No architecture change beyond the umbrella. A bug fix found on the way is only the smallest fix.
- Anything else found (a bug, a doubtful case, a refactor, a breaking change) is not built in. It is reported with a
  tiny example, and the owner decides.
- Any change of seeded output needs the owner's word first.

## Tests

- **Go, drift** (beside `TestDiskCacheDrift*`, static and value forms): add `mk` to the tests of a reordered union that
  the cache fix brings: `{a: string}[] | {b: number}[]`, then the reversed spelling on the same cache folder. The warm
  text equals the cold one.
- **Go, grid**: the new shape row. Break one cell on purpose, watch it fail, restore it.
- **Go, arm order**: the cases follow `Children`, for a union whose `SafeUnionChildren` order differs
  (`{a: string} | {a: string; b: number}`).
- **Go, typed output**, plain TS and scriptc profiles: no `\b(any|unknown)\b` in the entry. A union in a property, an
  optional property, an item, a slot and an index value is a hoisted function with its own `T_<id>` result. No other
  family's text changes.
- **Go, shared step**: the union and each arm reach the step, inlined and called. In a list, no arm prints the literal
  `c`.
- **Go, JS output**: literal arms with quotes and backslashes are escaped, no type syntax leaks.
- **Go, seam**: no `mk` entry and no diagnostic for a union with a formatted arm, a `Date` arm, a circular arm, no data
  arm at all; nor for an object holding one of them.
- **Go, skipped arms**: `{a: symbol} | string`, `{f(): void} | string`, `{a: {b: never}} | string`,
  `{a: never} | {b: never}`: the cases, their count and their order.
- **Go, intersections**: extend `TestIntersection_NeverEmitsKindIntersection` with the table's rows.
- **JS, the helper**: before the move, record what the walker picks for seeds 1..200, counts 1 to 5, index undefined,
  0, the last, -1, the count, `0.5`, `NaN`, and keep it as a table test: same value, same number of draws, same error
  text. There is one copy, so there is no second side to compare. Part 1's test over the built package covers the
  helper too.
- **JS, generated vs walker** (part 1's parity suite, a new `Unions` group): every case goes through `checkSameValues`,
  both call shapes (`createMockDataFn<T>()` and `createMockDataFn(value)`), seeds 1..50, 5 calls each. Assert that the
  generated function ran. Unions make no new kind of value, so the checker needs no new comparison.
  - A branded enum: the build reads it as a union of its members, so part 1 leaves it on the walker.
  - Atomics: `string | number`; with `boolean`, `null`, `undefined`, `bigint`, a numeric and a string enum; string,
    number and mixed literals; a template literal arm, plain and branded; `string | symbol` (one arm left).
  - Skipped arms: `{a: symbol} | string`, `{a: never} | string | number`, alone and in a property.
  - Objects: with a discriminator, without one, overlapping, with optional members, named and unnamed; 8 arms and more.
  - Containers as arms: two array types, a tuple, a record.
  - Unions in a property, an optional property (`p?: string | number`), an item, a tuple slot with its own bag, a
    record.
  - **Objects mixing declared properties and an index signature whose value is a union** (part 3 hands these over):
    `{id: number; [k: string]: string | number}`, `{id: string | number; [k: string]: string | number}`, a readonly
    index, the same one in a list.
  - From intersections: `{a: string} & ({b: number} | {c: number})`, `(string | number) & {__brand: 'x'}`.
  - Options: `unionIndex` 0 to n-1, `0.5`, out of range at the root and only for a nested union, `enumIndex`,
    `maxRandomItemsLength`, `optionalProbability`.
- **Oracle**: every mocked type above validates.
- **Strict typed output** (devtools `compile-cli-ts`): mock sites for a discriminated union, a union with null, a
  literal union, a union in a property, a list and a record, container arms, and the mixed objects.
- **scriptc suites**: the unions group in the plain list if it compiles, `validation/Union` with its pin not raised.
  The mixed objects use part 3's merged form and its dynamic tier pin.
- **Existing suites, unchanged**: every mocking suite (`mockSeed`, `mockHook`, `mockSoundness`, `mockCustomGenerators`,
  whose fall through case stays on the walker), `nonDataMembersSkipped`, the validation suites' mock passes.

## Docs

None, because no behaviour a user sees changes. The mocking guide's `unionIndex` row stays true.

## Fuzzing

No new lane. Part 1's fuzz checks already run `checkSameValues` on every random type with an `mk` entry, and every mock
must validate. This part:

- moves its shapes (`string | number`, a union of objects with and without a discriminator, a union in a property, an
  object whose index value is a union) to "has a generated function" in the smoke test;
- raises the floor of the `nondata` lane to just under the measured share;
- adds nothing to the allowed differences.

## Out of scope

- Circular unions, the recursion count, what an arm at the last level gives: part 5.
- `Date`, `Map`, `Set`, class, `Promise` and function arms, unions with no data arm: part 6.
- Formatted arms and structural rules: part 7 (7a to 7e). The next arm after a sampling failure: part 7b.
- Hooks on a union or its arm: part 8. `invalid: true`: part 9.
- Deleting the walker's union and dead intersection cases: part 10.

## Limits

- A union with an arm no part has covered yet keeps its whole type on the walker.
- Under strict scriptc, an object mixing declared properties with an index signature of another type is on the dynamic
  tier (scriptc bug 11, part 3). A plain build gives the same values as Node. All other shapes here build under strict
  scriptc and match Node.
- Two spellings of one union in the same build share the first one's arm order, in the walker too.
- Two programs built apart can order the arms of one union differently, when two arms have the same name, or none, and
  come from different files. One seed can then give two values. The walker does the same.

## Done when

- Every union of generated arms runs a generated, typed function, alone and nested, in both call shapes, with the
  walker's values for the same seed and options. So do the types that came from an intersection.
- Every other type still mocks through the walker, with no new diagnostic, throw or value change.
- `checkSameValues` finds no difference, in values or draws, on the fixed and the random types. `ALLOWED_DIFFERENCES`
  is still empty, and the smoke test and the raised floor pass.
- The pick and the skip rule have one copy each, used by the walker and the generated code.
- A warm build renders the same `mk` text as a cold one after a union is reordered.
- The union and each arm go through the shared step, and nothing prints the literal `c` below the root's accessor.
- The entries' TS output holds no `any` / `unknown` and type-checks under the strictest tsconfig. No scriptc pin was
  raised.
- No seeded output changed.
- The grid, the drift tests, the helper test, the parity group and every existing test pass.
- The simplify-comments pass ran on every touched source file, committed on its own. No page or example was touched, so
  there was no simplify-docs pass.

## Owner questions

None open. What this plan asked before is decided: the skipped arms, the `unionIndex` check and the cache order are
fixed before part 1, outside this part.
