---
type: feature
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-26
---

# Generated mocks part 2: arrays and tuples

## Size

Final size: as sized.

`complex`: one PR across Go and TS. Two container arms and the tuple slot arm in the mock emitter, one new field on the
mock call context, a few small draw/context helpers shared with the walker, one refusal rule for circular types. No new
family, no new public API, no new diagnostic, no new runtime condition.

## Problem

After part 1 only atomic types run a generated mock function. `string[]`, `[string, number]`, `string[][]` still run
on the runtime walker. This part generates them:

```ts
// createMockDataFn<string[]>(), TS emit (sketch: the names are the build's)
return function mk_x_arr(c: MockCall): T_arr {
  const n = c.o.arrayLength ?? mockInt(c.r, 0, c.o.maxRandomItemsLength);
  const ci: MockCall = mockItemContext(c);
  const out: T_str[] = [];
  for (let i = 0; i < n; i++) out.push(mockString(ci.r, …));
  return out;
};

// createMockDataFn<[number, string?, ...boolean[]]>()
return function mk_x_tup(c: MockCall): T_tup {
  const c0 = mockSlotContext(c, 0), c1 = mockSlotContext(c, 1), c2 = mockSlotContext(c, 2);
  const items: T_tup[number][] = [
    mockNumber(c0.r, …),
    c1.r.float() > c1.o.optionalProbability ? undefined : mockString(c1.r, …),
  ];
  const n = mockInt(c2.r, 0, c2.o.maxRandomItemsLength);
  const ci: MockCall = mockItemContext(c2);
  for (let i = 0; i < n; i++) items.push(mockBoolean(ci.r));
  return items as T_tup;
};
```

It also settles three things later parts reuse: how a circular type stays on the walker, the nested collection shrink,
and what a per-slot option bag does to the context.

## Context

Preconditions: part 1 is merged, and the walker's known wrong values are fixed on main. Decided (owner, 2026-12-26):
generated functions and the walker give the same values and draws for the same seed and options, until part 10.

The fixes that meet this part, planned here as facts of the walker:
- the items of a rest are flattened **where the rest sits**, with the same draws: `[boolean, ...string[], number]` gives
  `[true, 81]` (seed 3, small caps), where it gave `[true, [], 81]`;
- a list whose item type has no possible value always has length 0, `arrayLength` or not: `never[]`, `[never][]`,
  `{a: never}[]` and the rest of `[number, ...never[]]`. The length is still drawn, so later draws do not move. An optional
  slot of such a type draws its presence and is always `undefined`; a required one still throws. The walker reads the
  `noValue` flag, which Go sets through `reflection.NoValueIDs`; the emitter asks that same function (approved
  2026-12-27). So `{a: never}[]` has an entry already: its item code is never needed;
- `maxMockRecursion: 0` means the same as 1, at the root and in a slot bag. It no longer makes a slot `undefined`;
- `maxMockRecursion: 1` applies the last level's zeros at level 1, so `interface Tree {kids: Tree[]}` gives `{kids: []}`.
  **Check first that this hits only types on a loop**: `string[]` with a maximum of 0 or 1 must keep the items it has with
  10 (blocker 7). If it does not, stop and report;
- `uniqueItems` on a tuple drops a repeat only among the rest items or at the very end; any other repeat makes the attempt
  fail and draw again. A tuple with a rule is part 7d's; this part only leaves it on the walker.

### What part 1 gives

- Family `mk`, signature `(c: MockCall) => T_<id>`, context fields `r` (the random source), `o` (the options of the
  current node) and `d` (the default options, the same object everywhere), pure draw helpers taking `MockRandom` first.
- Each draw has **one copy**: it lives in a pure helper, and its old place calls that helper.
- Partial coverage: a kind answering `CodeNS` leaves no entry and no diagnostic, a parent calling the missing entry is
  dropped by the dangling-dep cascade, and `createMockDataFn` then runs the walker.
- A per-node context travels through the child accessor. The dispatch conditions sit in `createMockDataFn`.
- `checkSameValues` (`packages/run-types/test/util/sameValues.ts`): the one check of values and draw logs against the
  walker, used by the parity suite (one case file per group) and by the fuzz lanes on random types.
  `ALLOWED_DIFFERENCES` is empty and stays empty here.

### What the walker does for arrays and tuples (the behaviour to keep)

Every line was read in the walker (before the fixes above) and run on hand-built run types (bundle `mockType.ts` with
esbuild, call `mockRunType(node, {mock: {...defaultMockOptions, random: new MockRandom(seed)}}, [])`).

- **Array draw order.** One length draw, then the items left to right. The length is
  `o.arrayLength ?? int(0, o.maxRandomItemsLength)`: with `arrayLength` set there is no length draw. Nested arrays all
  read the same `arrayLength` (it never shrinks): `number[][]` with `arrayLength: 2` gives 2 arrays of 2.
- **Tuple draw order.** Slots left to right, no draw for the tuple itself. Per slot:
  - required: the child's draws;
  - optional: one `float()`. The slot is absent when `float() > o.optionalProbability` (strictly greater). Absent makes
    no further draw. Present makes the child's draws;
  - rest: one `int(0, o.maxRandomItemsLength)`, then the items. A rest slot **ignores `arrayLength`**:
    `[...boolean[]]` with `{arrayLength: 1, maxRandomItemsLength: 6}` and seed 3 gives 2 items. The slots after the rest
    are drawn after its items: `[boolean, ...string[], number]` draws the boolean, the count, the strings, the number.
- **An absent optional slot holds `undefined` and keeps its place.** The tuple's length never shrinks:
  `[number, string?]` with `optionalProbability: 0` gives `[2011, undefined]`, not `[2011]`. Slots are drawn
  independently, so `[a?, b?]` may give `[undefined, 'x']`, and items of a rest follow an absent optional.
- **A probability outside 0..1 always throws when it is passed**, for every type, used or not (owner, 2026-12-26). The
  walker fixes check it once, where the options are read, so a tuple slot has nothing to check.
- **The nested shrink.** Before drawing a collection's items the walker divides the item cap. The divisor is
  `1 + 2 × (item collections on its stack, the current node included)`, and it divides the cap it holds, already shrunk
  by the levels above, with `Math.round`. Measured caps for `boolean[][][][][]`: 60, 20, 4, 1, 0. Item collections are:
  array, rest slot, index signature, `Map`, `Set`. A tuple, an object or a union in between does not count.
- **Per-slot bags.** The table `tupleOptions ?? paramsOptions` is read from the options of the tuple node, by slot
  index. A slot with a bag gets that bag **instead of** all its options, not merged. Only the random source is carried
  over, unless the bag sets its own `random`. The slot's child, the presence draw and the rest's length all read the new
  bag. A slot with no bag keeps the tuple's options, `tupleOptions` included, so a nested tuple below it reads the same
  table again. The index is the slot's place in the type, not in the value: in `[boolean, ...string[], number]` the
  number always reads bag 2. Example: `[number][]` with `tupleOptions: [{…, minNumber: 5, maxNumber: 5}]` gives
  `[[5], [5]]`.
- **The collection count is not an option.** It lives on the walker's stack, so a slot bag resets the cap but not the
  count. Measured for `[X[][]][]` with a slot bag holding the default cap: caps 60, then 60, then 12 (60 / 5, not 20).
- `[]` gives `[]` with no draw.

### What Go really projects

- A tuple holds tuple member nodes. An optional slot has `Optional`, and its child is the type without `undefined`. A
  rest slot has the `rest` flag over the element type. **Nothing builds the `rest` kind**: the family grid already marks
  it "never built". `Parameters<typeof fn>` is a tuple with named members, so `paramsOptions` needs no parameter arm.
- The rest may sit anywhere: `[...string[], number]`, `[boolean, ...string[], number]`. TypeScript allows only required
  slots after it, and the generated validators accept these shapes.
- An optional `never` slot (`[number, never?]`) is projected as an optional `undefined` slot, so it never throws (checked
  with `mion compile`).

### Owner rules for this feature (strict, 2026-12-26)

1. No big change to the architecture beyond what the umbrella describes. A bug fix found on the way is only the
   smallest fix for that bug.
2. Anything else found (a bug, a doubtful logic case, a new design, a wider refactor, a breaking change): describe it to
   the owner with a tiny example and do not build it.
3. Seeded mock output: say up front whether it changes (`mockSeed.test.ts` pins the draw order), and wait for the
   owner's OK. **This part changes no seeded output**, against the fixed walker.
4. Every new Go kind walk is a visitor under the visitor contract test. This part adds no new walk: it fills cases of
   part 1's `EmitVisitor`.

### In flight elsewhere

PR #928 edits the restore emitters, `accessors.go` and the format count rules. This part needs none of them. No disk
cache format bump is planned (blocker 1 says why); if one turns out to be needed it is main + 1 at merge time.

## Blockers

**1. A circular type must stay on the walker until part 5.** Generated code has no depth guard: `type T = [T?]` with
`optionalProbability: 1`, or `type A = A[]` with `arrayLength: 1`, would never end. Even where the shrink ends it, the
walker also decays the options per re-entry, so the values would differ.

What Go can see:
- `Supports(rt)` gets one node and no ref table. It sees that node's own `IsCircular` flag; its children are bare refs
  (an id, kind `ref`). It also cannot be used to refuse: the walker replaces an unsupported *child* with empty code
  instead of dropping the parent.
- `EmitVisitor` has the ref table, through the walk behind its context. The walker already asks whole-graph questions
  at the root (`hasReachableNode`, used by the loose-body check).
- `IsCircular` is set on **one** node per loop, the one the projection came back to. Every loop has at least one flagged
  node (`TestCircularFlag_EveryLoopHasOne` pins it), but **which one depends on the order types were scanned**. Checked
  with `mion compile` on `type A = [n: number, b?: B]; type B = [s: string, a?: A]`: calling `getRunTypeId<A>()` first
  flags A only; calling `getRunTypeId<B>()` first flags B only. The two ids are the same in both builds. (Re-check: the
  14th field, `!0`, of the node rows in `<genDir>/types/rt/*.js`.)

Solution: **an entry is refused when its root reaches any flagged node**, itself included. One check, at the root
frame, before the kind switch of the mock `EmitVisitor`, answering `CodeNS`. Since every loop holds a flagged node,
"reaches a flagged node" means "reaches a loop", which is a fact of the type and not of the scan order. It covers a type
on a loop and a type that only leads to one. This is the **only place** that refuses circular types, and one test lists
the refused types. Parts 3, 4 and 6 add no check, only their types to that list. Part 5 deletes the check and turns the
list into "has an entry".

It is **not** the question part 5 needs. This one is about a root: "does it reach a loop?", yes for `Node[]` with
`interface Node {next?: Node}`. Part 5 asks about each node: "is it itself on a loop?", no for that `Node[]`, yes for
`Node` and for its property `next`. The flag answers the first and cannot answer the second: it marks one type of a
mutual pair and never a property. So part 5 builds its own question (`loops.Find` over `EachRefSlot`) and deletes this
check, with nothing to reuse. Building that question here was rejected: this part does not need it.

The walk follows every ref slot, so it also refuses a loop through a method return, a type argument or an `extends`
parent, which the walker would never re-enter. That only keeps the type on the walker longer.

Rejected:
- **The flag of the current node alone** (`if rt.IsCircular → CodeNS`), with the cascade doing the rest. It looks
  right within one build, but breaks with the disk cache. Build 1 flags A: B's body (`calls A`) is rendered, written to
  disk, then dropped by the cascade because A has no entry. Build 2 scans B first and flags B: the cached B body is
  served without a walk, A is no longer flagged and compiles, so the unguarded A ↔ B pair ships. Checked with
  removeUnknownKeys on `type A = {n: number; b?: B}[]; type B = {s: string; a?: A}[]` and `incremental: true`: after
  the flag moved from A to B, the edited cached body of B still came back in the output (the cache compares ids and
  type names, never the flag). With the reachability check no body of such a type is ever written, so no bump is needed
  now or in part 5.
- `Supports`: no ref table, and a false answer hides the child from the parent (above).
- Making the projection flag every node of a loop: changes the run type output for every family.
- A run-time check in `createMockDataFn`: the build would still ship the functions.

**2. The cap to shrink depends on how the function was reached.** A named `string[]` type is one shared function,
called at level 1 from one parent and at level 3 from another, so the level cannot be baked at build time. Solution: a
context field, `itemLevel` (Design). Rejected: a constant per call site (wrong across named types); a separate cap
field beside `o` (format mocks, hooks and the user's registered functions read `maxRandomItemsLength` from the options
bag, so the bag itself must hold the shrunk value).

**3. scriptc cannot compile a rest tuple built with a spread.** scriptc bug 13 (`optional-rest-tuple-value` in the
workaround registry): a tuple type with an optional or rest element has no static value. The scriptc suite
`validation/Tuple` mocks three such types today and pins zero compile failures. The bug does not block the mock, only
one way of writing it. Run on scriptc 0.5.1 (pinned) and 0.6.0, same result on both:

| Body, always typed as its `T_<id>`                                  | normal build              | `--strict --tier static-only` |
| ------------------------------------------------------------------- | ------------------------- | ----------------------------- |
| `[n, ...items] as T`                                                | **refused, SC2001**       | SC2001                        |
| a list filled with `push`, cast once: `return items as T`           | builds, same output as Node | SC2001                      |
| `[n, absent ? undefined : 'a'] as T`, no rest                       | builds, same output as Node | SC2001                      |
| no mock at all, only a caller's `const v: T = …`                    | builds                    | SC2001                        |

- The list form was run for: rest, optional + rest, only a rest, middle rest, labelled, readonly, object items, a tuple in
  a tuple, and such tuples in an object, an array, a `Map` and a union. Values, lengths, the `undefined` at an absent slot
  and the draw log equal Node's. `tsc` strict (with `noUncheckedIndexedAccess` and `exactOptionalPropertyTypes`) accepts
  it with no `any` / `unknown`.
- In a normal build each such tuple gives warning SC6104 (held as a checked dynamic value), as any value of that type.
- In a strict build the type itself is refused, in the caller's code too. No mock body can help, and refusing the mock
  there would gain nothing.

Solution: **optional and rest tuples are generated in every emit mode**, with the same body in all of them: a tuple with
a rest slot, wherever it sits, fills a list and casts it once, any other tuple is a literal cast once. A readonly tuple
with a rest needs two casts, `items as ReadonlyArray<T[number]> as T` (one gives TS2352). The list type is
`T_<id>[number][]`, so no union has to be written out. This family reads no scriptc capability: there is nothing to
switch when the bug is fixed. A one-line comment in the tuple arm says why it is not a spread and names the registry
entry.

Rejected:
- the spread literal: refused above;
- staying on the walker in typed builds: not needed, and part 10 deletes the walker;
- a loose body returning `any`, as the typed decoders do: breaks part 1's rule that this family is never typed loose, and
  gains nothing over the list, in either build;
- refusing the mock at build time: takes away types that work today, also on Node with `emitMode: 'ts'`.

**4. An absent optional slot does not type without a cast.** Checked with `tsc --strict --noUncheckedIndexedAccess
--exactOptionalPropertyTypes`: `[1, absent ? undefined : 'a']` is refused for `[number, string?]` (TS2322), and
accepted with one `as T_<id>` on the whole literal. The cast also compiles for a leading optional with a rest, a middle
rest, a readonly tuple with a readonly array inside, and `[]`. Solution: a tuple literal is always cast once to its
`T_<id>` (the helper removeUnknownKeys uses). The list of a rest tuple has its own cast (blocker 3). An array
needs no cast: a mutable `T_item[]` local returns as a readonly array too.

**5. A context local passed to a hoisted function would print `any`.** A block child inside an expression is hoisted,
and the walker types its parameters from the recorded local types, else `any`. Solution: record the context type on
every context local this part declares. The Go typed-output test (no `any` / `unknown` word) catches a miss.

**6. The family grid cannot show these arms.** Its container rows wrap one "busy" object (a `Date`, a lowercased
string, a string array), so for the mock family the array, tuple and tuple member cells stay `unsupported` until object,
`Date` and formats are all generated (part 7). Solution: two more shape rows beside `record` / `Map` / `Set`: an array
of strings and a tuple of strings, with a cell for every family. Later container parts do the same.

**7. A slot bag can set `maxMockRecursion`.** Solution: nothing to do. A type that is not on a loop is never entered twice
on one path, so with 0 meaning 1 the walker never refuses it and never decays its options, whatever the value. Generated
code gives the same without reading the option, and `createMockDataFn` needs **no condition for it**. Types on a loop
are on the walker until part 5. The parity suite runs 0 and 1 at the root and in slot bags to keep this true: it fails
if the walker's fix for 1 also empties lists of types that are not on a loop.

**8. No second copy of what the walker does.** The shrink, the slot bag and the presence draw exist in the walker
today. Solution, part 1's rule: the shrink and the slot bag move into pure helpers, and the walker calls them from their old
place (Design). The presence draw is one comparison, `float() > optionalProbability`: no helper.

None found for: bundle size (mock entries are demanded only by mock sites), the wire, public types.

## Design

### The context

`MockCall` gets one field, next to `r`, `o` and `d`:

> `itemLevel: number`: how many item collections were entered above this node. 0 at the root (`createMockDataFn` sets
> it).

**The invariant for all parts: `c.o` is exactly the options bag the walker holds at that node.** The shrunk cap is
written into a copy of the bag. A context is never changed in place: a child context is a new object, so siblings never
see each other's changes.

**Entering a collection**: one pure helper, `mockItemContext(c)`, used by every item collection for its items:

- `itemLevel` = the parent's + 1;
- `o` = a copy of the parent's bag with
  `maxRandomItemsLength = Math.round(maxRandomItemsLength / (1 + 2 × the new itemLevel))`;
- every other field is copied.

The length is always drawn from the collection's **own** context, before the shrink. 60 → 20 → 4 → 1 → 0.

How later parts use it (facts of the walker, so they need no new design):
- part 3, index signature: `mockItemContext` for its values. Its length ignores `arrayLength`, like a rest slot;
- part 6, `Map` / `Set`: one `mockItemContext` shared by key and value. The length reads `arrayLength` first, like an array;
- part 7e, `patternProperties` values and the redraw of a rest item under a key rule: the walker shrinks there while the
  object or the tuple is on top of its stack, so it divides by `1 + 2 × itemLevel` **without** raising the level. That is
  its own context, not `mockItemContext`, over the same cap formula;
- part 7d, structural sampling: the second half of the attempts sets `arrayLength` in the node's bag, and the whole
  subtree sees it;
- part 6, a Promise resolved from a timer (`promiseTimeOut` above 0, the default is 1): the walker's stack is empty by
  then, so its inner value starts again at `itemLevel` 0, with the bag as it was, shrunk cap included. Every other field
  is kept.

**Entering a tuple slot**: one pure helper, `mockSlotContext(c, index)`:

- no bag at that index in `c.o.tupleOptions ?? c.o.paramsOptions` → `c` itself;
- a bag → a new context: `r` = the bag's own `random`, else `c.r`; `o` = a copy of the bag holding that same `random`;
  **every other field is kept**.

Both helpers build the new context by copying the whole old one and replacing only the fields named here. So `itemLevel`
and `d` survive any context copy, a slot bag included, and a field added later survives both helpers without touching
them.

So the rule for a field added by a later part: what describes the *path* is a context field and survives a slot bag
(`itemLevel`, part 5's recursion state, part 8's hook and cursor). What describes *options* lives only in `o` and is
replaced, together with any shrink or decay already applied to it. That is what the walker does today.

`r` follows a bag's own `random` for parity; part 1 calls `r` "never replaced", and this is the one exception. The
option is marked internal, so no caller should set it.

### Helpers (added to part 1's pure functions file)

- `mockItemContext`, `mockSlotContext`: above. They draw nothing.
- `mockNestedCap(cap, count)`: `Math.round(cap / (1 + 2 × count))`. The walker counts its stack, `mockItemContext` passes
  the new `itemLevel`.
- The walker's tuple arm calls `mockSlotContext` too, with a context made of its own options, and takes the options back.
- Each helper that takes the random source adds one finding to the strict suite `features/inlineFactoryCalls`, whose limit
  may not go up. So there is no helper for the presence draw or for a slot's options alone, and `mockStringFormat.ts` lost
  a second copy of its random string function.

### The "mock this child" step

One shared emitter step produces every child value: a tuple's member, a member's type, an array item, a rest item. It
takes the child and the context the child gets, makes that context the child's accessor, compiles the child (inlined, or
a call to its own function) and returns the expression. No arm compiles a child or calls a child's function another way.
Parts 3, 4 and 6 use the same step for properties, index signature values, union arms and collection members. Part 5
puts its recursion count inside it.

- The arm makes the context first (`mockItemContext`, `mockSlotContext`, or its own accessor unchanged), then takes the step. That
  is the walker's order: a slot bag or a shrink is applied before the child is entered.
- A tuple member is a child of the tuple, and its type a child of the member: two steps, because the walker enters both
  nodes.
- **Every arm, atomic ones included, reads options and random from its current accessor**, never from the literal
  parameter `c`. In the sketches `c` appears because the root's accessor is `c`. An inlined child has another accessor
  (`ci`, `c1`), so a literal `c` would silently read the parent's options.

### Arms of the mock EmitVisitor

- **Before the switch**, at the root frame only: refuse a root that reaches a circular node (blocker 1).
- **array**: a block: the length, the item context, a typed list, a counted loop pushing the child, return the list. The
  child goes through the shared step with the item context. A missing child answers `CodeNS`.
- **tuple member**: an expression.
  - rest: no expression of its own. The tuple runs the array's shared loop for it, pushing into the tuple's list, with
    the length drawn without `arrayLength`;
  - optional: `<r>.float() > <o>.optionalProbability ? undefined : <child>`;
  - required: the child, through the shared step like the other two.
- **tuple**: one slot context per member (they draw nothing, so building them first changes nothing), then:
  - no rest slot: one array literal of the members in order, cast to `T_<id>`. `[]` for no members;
  - no rest slot, but an optional slot with no possible value (`[number, [never]?]`): the list form below, as the strictest
    type check refuses the cast of the literal (TS2352);
  - a rest slot, first, last or in the middle: a list started with a literal of the slots before it, then the rest's
    length, its item context and its loop, then one `push` per slot after it, then the cast (blocker 3).

  Both keep the walker's order: a literal is evaluated left to right, then come the rest and the slots after it. An absent
  optional slot is an `undefined` element in both, so it keeps its place and the length never shrinks. The rest items are
  the `n` values from the rest's own index on: part 7d needs that range for `uniqueItems`, which may drop a repeat only
  there or at the very end.
- An array or a tuple answers `CodeNS` when it carries a structural rule (a format annotation, `contains`,
  `patternProps`, `propNames`): parts 7d and 7e.
- **rest** and **parameter** kinds stay `CodeNS`: nothing builds the first, and the second is only a member of a
  function, `Map` or `Set`.

A nested named array or tuple is a call, `child.fn(<its context>)`, through part 1's dependency call. An element kind
not generated yet (`{a: string}[]`, `Date[]`, `(string | number)[]`, `[() => void, number]`) leaves the whole type on
the walker through part 1's seam.

### Stages (each leaves the tree working)

1. **Context and helpers.** The `itemLevel` field, the helpers, the walker calling the shared ones, ids regenerated
   (`pnpm miondevx core codegen builtinpurefns`), their tests. Every existing mocking test passes unchanged.
2. **The circular refusal and the child step.** The root check with its Go tests (they use array and tuple loops, so the
   check is proven before an arm could loop).
3. **Arms.** Array, tuple member, tuple, the refusals, the grid's new shape rows, the Go output tests.
4. **Parity and typed builds.** The parity suite files, the strict typecheck sites, the scriptc suites, the
   fuzz smoke test.
5. **Passes.** simplify-comments over every touched source file, committed on its own.

## Tests

- **Go, circular**: one test holding the list of refused types, which parts 3, 4 and 6 extend and part 5 flips (both
  `getRunTypeId` call shapes where a marker site is used):
  - `type A = A[]`, `type T = [T?]`, `type N = [number, ...N[]]`, the A ↔ B pair of blocker 1, and a non-circular parent
    of each: no `mk` entry, no diagnostic;
  - the A ↔ B pair scanned in both orders over **one disk cache**: no `mk` entry in either build, and no `mk` file
    written. Fails with the flag-only check: try it once and restore;
  - `string[][]` and a type used twice (`[Row, Row]` with `type Row = string[]`) are not circular and do get entries.
- **Go, grid**: the two new shape rows, `code` for the mock family. The busy container rows stay `unsupported`.
- **Go, output**: JS and typed text of `string[]`, `string[][]`, `readonly string[]`, `[string, number]`, a named array
  inside a tuple, `[]`, `never[]`. Typed text holds no `any` / `unknown`, and a hoisted item function takes a typed
  context. `[number, string?]`, `[number, ...string[]]`, `[number, string?, ...boolean[]]`, `readonly [number,
  ...string[]]`, `[boolean, ...string[], number]` and `[...string[], number]` give an entry in JS and in typed output,
  with the scriptc target too: no spread of the items, one cast, two for the readonly one, the later slots pushed after
  the loop. The text is the same with bug 13 active and marked fixed.
- **Go, contexts**: in the text of `[string[], [number]][]`, everything inlined, no nested draw or option read names
  `c`: the parameter appears only in the root array's own length and in the call making its item context. An atomic
  element reads the item or slot context.
- **Go, refusals**: an array and a tuple with each structural rule give no `mk` entry and no diagnostic.
- **JS, helpers**: before stage 1, record the walker's caps for 60, 1, 0 and 7 over five levels and keep them as a
  table. The shared cap helper and `mockItemContext` must give the same. `mockSlotContext`: no table, no bag at the index,
  `tupleOptions` before `paramsOptions`, a bag with and without `random`, an extra context field kept, the input context
  unchanged.
- **JS, parity** with the walker (part 1's suite, new `Array` and `Tuple` files), both call shapes, every case through
  `checkSameValues`, seeds 1..50, 5 calls each. 5 seeds and 2 calls where a list has thousands of items: the cap unset, or
  three or more levels. No unset cap at two or more levels, as each level draws up to 10000 items. Types and options:
  - types: arrays of each atomic, `X[][]` to five levels, readonly, required / optional / several optionals / rest /
    optional then rest / rest first / rest in the middle / labelled / empty / readonly tuples, tuples in arrays and
    arrays in tuples, a named array reached at two levels, `Parameters<typeof fn>`;
  - options: `arrayLength` (0, 2), `maxRandomItemsLength` (0, 3, 60), `optionalProbability` (0, 0.5, 1), `tupleOptions`
    and `paramsOptions` (some slots only, both set, a bag with its own nested `tupleOptions`, a bag inside an array so
    the level survives, a bag for a slot after the rest), `maxMockRecursion` 0 and 1 at the root and in a slot bag;
  - an absent optional slot is `undefined` at its index and the length is kept;
  - a case with no `mk` entry fails. The types that stay on the walker (Go, circular and refusals) must have none;
  - no slot is `undefined` because of `maxMockRecursion: 0`, and `string[]` with 0 or 1 gives the values it gives with 10.
- **JS, both paths**: drive the per-element option tests that exist (`perElementOptions`) through `createMockDataFn` as
  well; they call the walker directly today, so they would not see this part.
- **Existing suites unchanged**: every mocking suite, `mockSeed.test.ts`, `mockNestedCollections`, the validation suites
  (`Array`, `Tuple`), the fuzz lanes `unit`, `types`, `nondata`.
- **Strict typed output**: `compile-cli-ts` gets sites for `string[]`, `number[][]`, `[string, number]`, `readonly
  [string, readonly number[]]`, `[]`, and for `[number, string?]`, `[number, ...string[]]`, `[number, string?,
  ...boolean[]]`, `readonly [number, ...string[]]`, `[boolean, ...string[], number]`. It checks the generated tree with
  the strictest type check, checks it strips to the JS output, and runs it under Node: each mock is validated, and with
  `optionalProbability: 0` the first optional one has length 2 and `undefined` at index 1.
- **scriptc suites** (run them after stage 3, pins not raised except as said here):
  - `validation/Tuple` already mocks and validates `[number, bigint?, boolean?, number?]` twice and
    `[number, ...string[]]`, both call shapes, in the native binary. Its zero compile failures now cover the generated
    bodies. One case added, `readonly [number, ...string[]]`: `noRun` goes from 48 to 52, for the four forms that rebuild
    a function from text. `[number, string?, ...boolean[]]` and `[boolean, ...string[], number]` are not cases there: with
    either one, mocked or not, scriptc 0.5.1 refuses or breaks another case of that suite;
  - `generated-mocks/TupleNative` mocks and validates those two types natively, beside the parity cases, and
    `generated-mocks/ArrayNative` does the arrays. `symbol[]` is `no-run` there, as `symbol` was in part 1;
  - `mocking/perElementOptions`, once driven through `createMockDataFn` (above): add the absent slot check, `undefined` at
    its index and the length kept, so it runs natively too;
  - `validation/Array` and the strict suites keep their pins.
  - Checked while planning, by hand-written programs of the planned shape: the two context helpers, a fixed tuple and
    `string[][]` build with `--strict --tier static-only` and no finding. The real suites were not run.

## Docs

Docs: none, because nothing a user sees changes: the same values, the same options. Part 10 rewrites the mocking guide
page.

## Fuzzing

Part 1's fuzz checks cover this part with no change to the fixture: the lanes `types` and `nondata` run `checkSameValues`
on every random type with an `mk` entry, and every mock must validate. To add:

- **Smoke test**: `string[]` moves from the walker list to the generated list, with `string[][]`, `[number, string?]`,
  `[number, ...string[]]` and a named array inside a tuple. `{a: string}[]` joins the walker list, for part 3 to move.
- **Floor of the `nondata` lane: stays at 10%.** Arrays and tuples add little: over 3 × 2000 types drawn with the lane's
  generator, 22 to 24% are atomic and 24 to 25% are atomic or arrays and tuples of atomics. Raising it could not tell the
  two apart. So the report counts array and tuple roots on their own line, and the smoke test is what fails when they
  lose their entry. Parts 3 and 4 move the floor.
- The generator only draws a rest in the last slot. A rest elsewhere is covered by the parity file, not by random types.

## Out of scope

- Objects, optional properties, index signatures as items or containers: part 3. Unions: part 4.
- Circular types, the count and the option decay per re-entry, what `maxMockRecursion` does to them, "is this node on a
  loop", deleting the circular refusal: part 5.
- `Date[]`, `Map`, `Set`, functions, classes and other native elements: part 6.
- Array and tuple rules (`minItems`, `maxItems`, `uniqueItems`, `contains`, `patternProperties`, `propertyNames`,
  `closed`): parts 7d and 7e. Formatted elements: parts 7a to 7c.
- Hook lengths, presence and the `item` / `slot` cursor steps (set where the two context helpers are called): part 8.
- `invalid: true`: part 9. Deleting the walker: part 10.

## Limits

- A type that reaches a loop only through a method return, a type argument or an `extends` parent stays on the walker
  until part 5, though mocking it would end.
- A strict scriptc build (`--strict --tier static-only`) of any code holding a value of an optional or rest tuple type
  fails until scriptc fixes bug 13, mock or not. A normal one builds, with warning SC6104.
- A required `never` slot (`[never]`) has no value: its mock still throws, as in the walker.

## Done when

- Unformatted arrays and tuples of atomics, nested to any depth, run a generated, typed `mk` function through both call
  shapes and in every emit mode, optional tuples and a rest in any slot included. Every other type still runs on the
  walker, with no new diagnostic, throw or value change.
- `checkSameValues` finds no difference, in values or draws, for these types and for the random ones of the fuzz lanes.
  `ALLOWED_DIFFERENCES` is still empty.
- The cap formula and the slot bag have one copy each, called by the walker and the generated code.
- `createMockDataFn` has no condition on `maxMockRecursion` from this part, and 0 or 1 changes no value here.
- One place refuses circular types, with one test listing them. None has an `mk` entry, whatever the scan order and with a
  warm disk cache.
- `itemLevel` and the two context helpers behave as Design says, each with its test.
- Every child value goes through the one shared step, and no arm reads options or random from the literal `c`.
- No seeded output changed.
- The typed output holds no `any` / `unknown` and passes the strictest type check. No scriptc suite gets
  a new compile failure or strict finding.
- The simplify-docs pass ran on every touched page (none is planned) and the simplify-comments pass on every touched
  source file, each committed on its own.

## Owner questions

None open. Decided on 2026-12-26, with the walker's fixes: a rest is flattened where it sits, and `maxMockRecursion: 0`
means the same as 1, in a slot bag too.
