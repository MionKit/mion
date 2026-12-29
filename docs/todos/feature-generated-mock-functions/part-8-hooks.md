---
type: feature
spec: full-plan
size: complex
status: open
created: 2026-12-26
---

# Generated mocks part 8: hooks, with one gate per node and the cursor bound outside generated code

> **Being re-planned** (owner, 2026-12-29): typed `values` replaces the hook, see Direction in `feature.md`. The plan below is
> for the old hook and is not built as written.

## Size

`complex`: one PR across Go and TS. It adds a small runtime object (the bound hook), one field in the mock call
context, and hook checks in every generated mock function. No kind is new, but every node's output
changes. It does not split: the value check without the steps, or the steps without bounds, length and presence, would
give wrong values to a user's hook, so nothing could be switched on halfway.

## Problem

`createMockDataFn<T>(undefined, {hook})` still runs the runtime walker: part 1 routes every call with a hook there. Until
the generated functions ask the hook themselves, the walker cannot be deleted (part 10).

```ts
const hook: MockNodeHook<string> = {
  root: '',
  descend: (cursor, step) => (step.kind === 'property' ? String(step.name) : undefined),
  value: (cursor) => (cursor === 'name' ? {value: 'Ada'} : undefined),
};
createMockDataFn<User>(undefined, {hook})(); // {name: 'Ada', ...}: today from the walker, after this part generated
```

A call without a hook must not get slower, and a call with one must give the walker's exact result.

## Context

### Preconditions

- Parts 1 to 7e are merged: every kind and format has a generated mock, or is listed as staying on the walker. Read
  7a's contract section first: where a seam named here differs, 7a wins.
- The walker's known wrong values are fixed. "The walker" below means the fixed one: after **any** sampling failure a
  union tries its next arm, and every sampling failure is recognised one way.
- Each mock site registers its own entries, however many reflected types its file has.

### The hook, as users see it

`MockNodeHook<C>` (public, from `@mionjs/run-types/mocking`) has a `root` cursor of the caller's type `C` and five
optional methods. A hook passed at the call replaces the factory's one, and `hook: undefined` at the call keeps the
factory's.

| Method                  | Asked where                                                     | Answer                                                                        |
| ----------------------- | --------------------------------------------------------------- | ----------------------------------------------------------------------------- |
| `descend(cursor, step)` | one step down: property, item, slot, mapKey, mapValue, setValue | the next cursor; `undefined` detaches the hook below; absent keeps the cursor |
| `value(cursor, node)`   | every node except the wrapper kinds                             | `{value}` replaces the node; a falsy answer means "draw it"                   |
| `bounds(cursor, node)`  | a number with no format result, a `Date` with no format bound   | `{min, max}`                                                                  |
| `length(cursor, node)`  | arrays only                                                     | the item count, before the format clamps it                                   |
| `present(cursor, node)` | an optional property or tuple slot                              | true keeps, false omits, undefined draws                                      |

`node` is `{runType, random, mock, generate}`: the run type graph node, the `MockRandom` of the call, the merged options
at that node, and `generate(name, params)` which runs a named string generator.

### Where the walker asks it (the contract to reproduce)

Read in the walker, and checked by running it with a hook that logs every call:

- **Value.** First thing at a node, after the recursion bail-out, before the registered format mock and the kind draw.
  It draws nothing. Skipped on the wrapper kinds: property, property signature, tuple member, parameter. So the child
  is asked, once. Every other kind is asked: also literals, `null`, `never` (a hook value on a `never` node is
  returned, no throw), function and regexp nodes, and nested nodes such as union arms.
  - A union asks at the union node, then at the picked arm, with the same cursor (a union arm is not a step). After a
    sampling failure the next arm is asked too, also when the failure came from the hook itself (blocker 9).
  - An index signature node is asked today, with its **owner object's cursor**, before its keys are drawn. That stops
    with this part (Decisions).
  - The nodes the key rules draw are asked too: a `contains` entry, a `propertyNames` name (owner's cursor), a pattern
    key (owner's cursor), a pattern value (the property's cursor when declared, detached when not).
- **After a hook value.** It stands where the drawn value would, so the node's structural checks run on it (`[1]` for a
  `minItems: 3` array is refused and the hook is asked again), and so does the format transform (`'ABC'` on a
  `transform: {lowercase: true}` string gives `'abc'`, and `5` there throws `toLowerCase is not a function`; both run).
  Nothing else checks it: a wrong value reaches the user. `{value: undefined}` is an answer: the node is `undefined`, also
  on a string with a transform. The transform applies at the root and nested alike (7a).
- **Bounds.** Also asked for a `TF.Date` with no bound; a bounded `Date` never asks. One call gives both ends. `min`
  and `max` each count only when they are a `number` (number node) or a `Date` (Date node), else the option (`minNumber`,
  `minDate`, ...) stands. Asked after `value`, before the draw. Never for a bigint.
- **Length.** `hook ?? arrayLength option ?? draw`, then the clamp to the format's item limits. A hook length skips the
  length draw. Not asked for Map, Set, rest or index signatures.
- **Presence.** Asked with the **member** as `node.runType`, and the member's cursor. `true` and `false` make no draw; `undefined` makes the
  usual one. An omitted member does not ask `value`. A rest slot is not asked. An optional `never` member is always
  absent: follow the fixed walker on whether its `present` is asked.
- **Steps.** (Part 7e's table of draws lists the step of each key rule draw.) Property: name. Tuple: slot index, then
  `item` for the elements of a rest slot. Array: `item`, one call for the whole array, not one per element. Map: `mapKey`
  and `mapValue`, one call each per Map. Set: `setValue`. A `contains` entry of an array, Map or Set: `item`. A promise
  and a union arm: no step.
- **Detached.** The values of an index signature, and pattern values under an undeclared key. `descend` answering
  `undefined` detaches too. A hook whose `root` is `undefined` never runs at all (finding F1).
- **Methods are called on the hook object**, so a class instance whose methods read `this` works (checked:
  `class H {root = 'r'; answer = 'x'; value() {return {value: this.answer}}}`).
- **`node.mock` is the effective bag**: the recursion decay and the nested collection shrink are already in it.

### Who uses `node.runType` (searched: packages, docs, website, benchmarks, fuzz lanes)

- `mockHook.test.ts` (kind of the node, `optional` of a member) and `mockGenerators.test.ts` (a plain string arm vs a
  formatted one, by `kind` and `formatAnnotation`). No fuzz lane passes a hook.
- The guide page and its example never mention `runType`, `random` or `mock`; only `node.generate` is documented. But
  the field is in the public type, so user code may read it.

### How a graph node is found from an id

Every node of a mocked type is registered at run time under its own id: types, property members, tuple slots, index
signatures, `contains` entries, pattern keys. A member id folds the parent id, the name and the position, so two
members never share one. Checked by logging `getRTUtils().getRunType(node.runType.id) === node.runType` over hooks on
objects, optional members, tuples, unions, Map, Set, Date, recursive types, `patternProperties`, `propertyNames` and
`contains`: true for all 243 `value` and `present` calls. The Go emitter knows the same id for each node it compiles.

### Shared design this part builds on

- Signature `(c: MockCall) => T_<id>`, fixed. The context is `{r, o, d}` (random, options bag, default options) plus the
  fields of parts 2 (`itemLevel`), 5 (recursion frame) and 7a (`f`, what users registered at run time). A child's context goes through
  the shared "mock this child" step and the helpers `itemContext` / `slotContext`. Part 1 reserves a field here.
- A field that describes the **path** survives a slot bag, option values live only in `o` (part 2). The hook is path.
- Each draw has one copy, a pure helper that the `MockRandom` method calls (part 1). So a hooked draw through `c.r` is not
  a second copy.
- Constraints step (7a's contract), inside out: 1. the draw (a registered function through `c.f.format`, else the format's or the kind's draw), 2. **the hook's value check**, 3. the structural attempts (7d), 4. the format transform, on the accepted value only. An
  answer from the hook means no draw and no registered function.
- A sampling failure is an `Error` named `MockSamplingError`. 7b's union loop goes on to the next arm after one, and is
  printed for every union with two or more arms.
- `checkSameValues` (part 1) compares values and draws with the walker, for fixed and random types.
- The emitter answers an expression or a self-returning block for a node, never an empty code or a statement. A block
  inside an expression is hoisted as a context function that receives the locals it reads.
- The Go walker runs the family's kind visitor and then its constraints step on every node it compiles, inlined or root.
  A node that is its own function gets a plain dependency call in the parent and is compiled once, in its own entry.
- `createMockDataFn` runs the walker when a hook is set. That condition is this part's to delete. The others stay with
  their parts: `invalid: true` (part 9).

### Owner rules for this feature (strict, 2026-12-26)

1. No big change to the architecture beyond what the umbrella describes. A bug fix found on the way is only the
   smallest fix for that bug.
2. Anything else found (a bug, a doubtful logic case, a new design, a wider refactor, a breaking change): describe it to
   the owner with a tiny example and do not build it.
3. Seeded mock output: **no call without a hook changes.** With a hook, only one that answered for an index signature node
   changes (Decisions, approved). Hook checks draw nothing, and a hooked call makes the walker's draws in the walker's
   order. Any other difference found while building needs the owner's OK.
4. Every new Go kind walk is a visitor under the visitor contract test (labelled switch, row test).

### Decisions

- Owner, 2026-12-26: same values as the walker until part 10, and no duplicated functionality at the end.
- Owner, 2026-12-26: **a hook is no longer asked for a value for the whole `[key: string]` block.** Its answer replaced every key at
  once, though the guide says the hook is off below an index signature. The walker changes first, in this part's first
  commit, so both sides stay equal. Checked with a hook that leaves kind 31 out:
  ```ts
  type Rec = {a: string; [k: string]: string};
  // answers 'x' for everything but the object itself
  // today: {a: 'x'}, every key gone          after: {a: 'x', key0: 'T4Vc…', key1: '=)32…', ...}
  ```
- Owner, 2026-12-26: **`node.runType` stays**, looked up by id (blocker 3). Mock sites keep the run type graph for it.
- Owner, 2026-12-26: **`node.generate(name, params)` stays on the hook's node**, unchanged for users. Every app that mocks keeps
  shipping all the word lists for it: accepted.

### In flight elsewhere

PR #928 edits restore emitters, `accessors.go` and the format count rules. This part touches none of them. Both may bump
the disk cache format: whichever merges second takes main + 1.

## Blockers

**1. The cursor has the caller's type `C`, but the context type is one fixed, non generic interface.** A `cursor: C`
field would make `MockCall`, every signature and every nested call generic; `cursor: unknown` is what the feature
removes. Solution: bind the hook once, where it is passed. An internal generic function (`bindHook<C>(hook)`,
not a class, blocker 2) keeps the hook and the cursor private and hands out a cursor-free **bound hook**. Stepping gives a new bound hook
holding the next cursor. `MockCall` carries the bound hook, and generated code never sees `C`.

- The public options type stays `hook?: MockNodeHook` (so `C` is `unknown` in the options bag, as today). Inferring `C`
  through the factory signature is a public type change, not needed here.
- Rejected: a cursor-free public API (`descend` returning a new hook): breaks every user hook.

**2. A hook value is `unknown`, but the node's code must give `T_<id>`.** The public hook answers `{value: unknown}`.
Solution: the bound hook has one generic member, `value<T>(c, id): {value: T} | undefined`, and generated code names the type:
`c.h.value<T_User>(c, id)`. It answers a box, not the value, because `undefined` and `null` are values a hook may give. So
`?? draw` would be wrong here, and so would 7a's `=== undefined` test. No cast, no `unknown` in generated code, and no state
between two calls. An `any` or `unknown` node leaves the type argument out, so the word is never printed.

Tried with scriptc 0.5.1 (`build --strict --tier static-only`), over string, `string | undefined`, list, interface, tuple,
union, `Date` and `Map`:

| Form of the bound hook                                                                | Result                          |
| ------------------------------------------------------------------------------------- | ------------------------------- |
| a class with `has()` and a `got: unknown` field                                       | dynamic (SC6107)                |
| a class with the generic member                                                       | dynamic (SC6107)                |
| an object literal, `has()` and a generic `got<T>()`                                   | dynamic (SC6107)                |
| an object literal, generic member, `{value: s.value as T}`                            | that member is dynamic (SC6107) |
| **an object literal, generic member, the box cast whole: `s as {value: T}` (picked)** | static, same output as Node     |

- So the binder returns an **object literal of declared functions**. The generic one is a top-level function that takes the
  context (a generic function inside another does not build: SC1090) and asks a non generic member that hides the cursor.
- In an expression the box goes to a local with no written type:
  `(v1 = c1.h && c1.h.value<string>(c1, id)) ? v1.value : draw`, with `let v1;` before it. It passes
  `tsc --strict --noUncheckedIndexedAccess --exactOptionalPropertyTypes` and strict scriptc.
- Do not ask all values first and build the object after: a hook may draw (`node.random`), so the order would change.
- Rejected: a second public type parameter for the value's type. One hook serves nodes of every type.
- Rejected: validating the hook value: today nothing does, and it would change what a hook may do.

**3. Generated code has no graph node for `node.runType`.** Solution: each check passes the node's own id as a literal,
and the bound hook looks the node up (`getRTUtils().getRunType(id)`) only when it builds the `node` for a hook method the
user defined. No hook, no lookup. A missing node throws an error naming the id, never an `undefined` field.

- The graph stays at mock sites after part 10 for this field, and for the format functions users register (7a reads their
  params from it).
- Rejected: following the graph beside the generated code, step by step. Wrappers, union arms and refs are not steps, so
  it would be the walker again.
- Rejected: printing a small node (`{kind, optional}`) in the code: `formatAnnotation` and any other field would be gone.

**4. Hook checks touch every node, and most calls have no hook.** Weighed with hand-written JS bodies (Node,
medians over repeated rounds): a user type with strings, a union, an array, a Date and a nested address, and a worst case
of ten plain numbers, whose draws are the cheapest. The characters are the user type's:

| Shape                                                 | Characters (raw / gzip) | User type          | Ten numbers   |
| ----------------------------------------------------- | ----------------------- | ------------------ | ------------- |
| no hook support                                       | 1074 / 365              | 1.5 to 1.6 µs      | 137 to 142 ns |
| **one body, a check per node (picked)**               | 2689 / 922              | same, within noise | 133 to 142 ns |
| two bodies per function (`if (c.h) return hooked(c)`) | 3649 / 1030             | same, within noise | not measured  |
| a helper taking a closure per node                    | shortest checks         | not measured       | 228 to 246 ns |

Picked: **one body with checks**. A call with no hook pays one undefined test per check, not measurable next to the
draws. The code grows about 2.5 times, only in bundles that mock (mock entries are demanded only by mock sites), which
are mostly tests. The build measures the real entries and puts the numbers in the PR.

- Rejected: two bodies: larger still, and two copies of every draw that must keep one draw order.
- Rejected: a helper with a closure per node: 1.7 times slower with no hook.
- Rejected: checks only when the build sees a hook at the site. `mock({hook})` at call time is not a site the build sees.
- Rejected: never inlining a leaf, so only function starts check. Each literal, string or number type becomes an entry
  of its own (over 150 characters of shell each), against the shared inlining rule.

**5. Other parts wrap the same node.** Solution: the value check is the innermost thing the constraints step adds, inside
7d's attempts and 7a's transform, so a refused hook value is asked for again and an accepted one is transformed.

- 7d's kind test in front of the format check is there for hook values (`'abc'` for a `minItems` array). Keep it.
- **A node with children and a transform of its own** (7a's contract, 2): its `fmt` runs only on a value supplied whole, by a
  hook or by a registered function, never on a drawn one, whose children are already rewritten. 7a gives the supplied
  value its own branch: accepted → `fmt` → returned. The hook's box is one more way into that branch, asked first:

  ```ts
  const v = ci.h && ci.h.value<T_x>(ci, id); // ci: the attempt's context
  if (v) {
    if (accepts(v.value)) return fmt_x.fn(v.value);
    continue;
  } // refused: next attempt, asked again
  ```

  Without a rewrite in the type there is no such branch, and the answer takes the draw's place in the attempt.

- A string is rewritten whatever its source, by 7a's hoisted function around the checked draw; an `undefined` from the hook
  is returned as it is. The value is read once.
- A stepped context copies `f` like every field it does not own, so registered functions work under a hook.
- A hook length goes inside 7d's clamp. `attemptContext` copies the whole context, so the hook survives an attempt.
- In a recursive function part 5's depth bail-out comes before the check, and the check reads the decayed context.
- A delayed `Promise` (part 6) draws its child later from the context it kept: the hook must be in it.

**6. `node.mock` must show the effective options.** Part 2 fixes the invariant that makes this free: `c.o` is exactly the
bag the walker holds at that node, collection shrink, recursion decay and slot options included. Solution: the bound
hook hands `c.o`. For presence that is the member's own context, which part 5 decays for a member on a cycle. The bound
hook itself describes the path, not the options: by part 2's rule it survives a slot bag (`tupleOptions`). The hook call
comparison (Tests) covers the bags.

**7. The entry's text now spells ids of nodes that are not types** (members, for presence). The disk cache must know
every node whose id is in the text. The walker records a node it pushes and one the emitter resolves. Solution: the
emitter resolves the member before it writes its id, and the cached entry is checked by rendering cold and from the cache.
The text of existing `mk` entries changes, so the cache format is bumped (main + 1 at merge time).

**8. Under scriptc a hook value of the wrong kind throws.** Probed: text for an object throws `expected object at $.value, got
string`, a list or `undefined` for a string throws too. In JS both reach the user. A wrong literal passes in both
(`'hooked'` for a `'x'` node), which is what the `contains` test in `mockHook.test.ts` does. Solution: none needed, a clear
error is better than a wrong typed value in a binary (Limits). `mocking/mockHook` is pinned at 0 findings in the scriptc suites
and no pin may rise: run it right after the dispatch stage.

**9. A hook can make any union arm fail.** `node.generate` in a hook throws a sampling failure when nothing fits, and the
walker then tries the next arm, whatever the type. Solution: nothing to build. 7b prints its loop for every union with two
or more arms, so the failure is caught there. This part only adds the hook tests (Tests). Proof, on the walker, 200 seeds:

```ts
// value: strings only → node.generate('lastName', {pattern: {source: '^!$', flags: ''}}), which nothing can meet
string | number                       // always a number
{deep: {name: string}} | boolean      // always a boolean: the failure is two levels down, maybe in another function
```

- Checked for the same need elsewhere, none found. 7e's build-time answers hold for a hook value too: "accepts all" is
  only `any` / `unknown`, "accepts nothing" only `never` and non-data. Its fitting draw has its catch wherever the walker
  has one, and 7d prints its attempts even when a drawn value would always pass.

**10. `node.generate` must reach a generator whose name is known only at run time**, without a second table for hooks.
Solution: it calls 7b's door, `mockFromGenerator(name, params, c.r)`, which runs the same pure functions that generated code
calls. The bound hook adds no list, no name and no fitting code. A custom generator comes through the same door.

- Cost: this is what keeps the lists and the generators in every app that mocks, about 19 KB, 7.6 KB gzip (7b measures it), also in
  an app with no hook, because `createMockDataFn` imports the bound hook. 7b's Limits has a note on a way to spare those apps.

None found for: the wire, diagnostics (a hook has none), the public API (no change), bundles that do not mock.

## Design

### End state

**The bound hook** (hand-written, in the mocking subtree, internal). One object literal per cursor, made by the binder
(blocker 2). Its members, with suggested names:

| Method                                                                              | Does                                                                                                                                                   |
| ----------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `prop(c, name)`, `item(c)`, `slot(c, i)`, `mapKey(c)`, `mapValue(c)`, `setValue(c)` | asks `descend`, answers the child's `MockCall`: `c` itself when the cursor did not change, else a copy with the next bound hook, or none when detached |
| `value<T>(c, id)`                                                                   | asks `value`, answers the user's box typed as `{value: T}`, or `undefined` for any falsy answer                                                        |
| `number(c, id)`, `date(c, id)`                                                      | asks `bounds` once and draws through `c.r` with the walker's fallbacks to `c.o`                                                                        |
| `length(c, id)`                                                                     | the hook's length or `undefined`                                                                                                                       |
| `present(c, id)`                                                                    | the hook's answer or `undefined`                                                                                                                       |

- It calls the user's methods on the hook object itself. A method the hook lacks answers at once, building no `node`.
- With a hook, a plain number or Date is drawn by the bound hook, not by the generated code: `c.r.number(min, max)` and
  `c.r.date(min, max)`, the calls the walker makes. With no hook the draw stays the pure helper.
- It is ordinary module code, not a pure function: it runs user code and reads the type registry, and `createMockDataFn`
  imports it, so a consumer build always has it.
- `node.generate(name, params)` is one call of 7b's door with `c.r` (blocker 10).

**The context.** `MockCall` gains one field, always written (`h: undefined` with no hook, so every context has one
shape). The signature does not change. `createMockDataFn` binds the merged hook once per call; a `root` of `undefined`
binds nothing, as today.

**The generated code** (sketch, TS emit; names are the build's):

```ts
function mk_User(c: MockCall): T_User {
  if (c.h) { const v = c.h.value<T_User>(c, 'User'); if (v) return v.value; }
  let v1, v2;
  const c1 = c.h ? c.h.prop(c, 'name') : c;
  const c2 = c.h ? c.h.prop(c, 'age') : c;
  const c3 = c.h ? c.h.prop(c, 'home') : c;
  return {
    name: (v1 = c1.h && c1.h.value<string>(c1, 'str')) ? v1.value : rndString(c1.r, ...),
    age: (v2 = c2.h && c2.h.value<number>(c2, 'num')) ? v2.value : c2.h ? c2.h.number(c2, 'num') : rndNumber(c2.r, ...),
    home: mk_Address(c3), // checks itself
  };
}
```

- **Value check: one place.** The family's constraints step wraps every node it compiles, so no kind arm carries it. An
  expression becomes a conditional with its own local; a block gets the check as its first statement. "Not generated" (`CodeNS`) passes
  through. A dependency call is not wrapped: the called function checks itself, so each node is asked exactly once.
- Which kinds skip it is one predicate over every kind: the four wrapper kinds and the index signature answer no, all others
  yes.
- A node whose code is a constant (a literal, `null`, `undefined`) is checked too.
- **Steps: in the arms that have children.** The object, tuple, array, Map, Set and rest arms make one child context per
  step, from what `itemContext` / `slotContext` answer, before the shared child step. The locals need statements, so these
  arms answer a block. An array, Map or Set steps once, before its loop.
- **Bounds**: number and Date arms, only where the plain draw stands. A formatted number whose format mock gives a value,
  or a Date with a format bound, never asks. A format name Go does not know lets the kind draw, so it asks.
- **Length**: the array arm puts the hook's answer in front of the option and the draw, before the clamp.
- **Presence**: the optional property and optional slot arms put the hook's answer in front of the probability draw, with
  the member's id and the member's context. A probability outside 0..1 never gets here: it throws where the options are read.
- **Detached**: the index signature arm hands its values a context without a hook, and the index signature node itself is not
  asked.
- **Key rules** (7e's draws of `contains`, names, pattern keys and values): each goes through the shared child step, so the
  check comes by itself. This part adds the cursor step 7e's table names for each.

**Runtime.** The "no hook is set" condition in `createMockDataFn` goes away. An invalid mock with a hook still runs the
walkers, which keep reading the options bag's own cursor until parts 9 and 10.

### Stages (each leaves the tree working)

1. **The walker stops asking at an index signature node.** One kind added to its skip test, its own commit, with a test in
   `mockHook.test.ts`. The job that compares behaviour with the base needs its label.
2. **Bound hook and context field.** The binder, its unit tests, `h` in `MockCall` set to `undefined`. No generated
   change.
3. **Value check.** The predicate with its row test, the wrap in the constraints step, the cache format
   bump. Calls with a hook still run the walker, so results do not change.
4. **Steps, bounds, length, presence, detach**, arm by arm, with the Go output tests.
5. **Dispatch.** The hook is bound per call and the walker condition deleted. Then the hook comparison, the hook tests, the
   scriptc suites, the size and speed numbers.
6. **Passes.** simplify-comments over every touched source file, committed on its own.

## Tests

- **Bound hook, JS unit** (a `features/` test): cursor stepping for every step kind; an unchanged cursor gives the same
  context object; `undefined` detaches; no `descend` keeps the cursor; `root: undefined` binds nothing; `this` inside the
  methods is the hook; a hook without `value` never looks up a node; an unknown id throws naming it; `bounds` ignores a
  `Date` on a number and a number on a Date, and is called once.
- **Go, rows**: the skip predicate has a row for every kind (its switch labelled, per the visitor contract). The family
  grid's `mock` column stays as it is.
- **Go, output**: for each group (atomic, literal, never, array, tuple with optional and rest, object with optional and
  index signature, union, Map, Set, Date, recursive, structural format) the text holds one value check per non-wrapper
  node with that node's id, none for a wrapper or an index signature, no `\b(any|unknown)\b`, and no type argument on an `any` / `unknown` node. The
  same text comes from a cold render and from the disk cache.
- **Same hook calls as the walker**: `checkSameValues` takes a hook maker as one more option and gives each side its own
  recording hook. It then compares, besides values and draws, the log of `value` / `bounds` / `length` / `present` calls:
  method, cursor path, node id, `runType` identity, the `mock` bag. Run it over every existing case and both call shapes,
  seeds 1 to 50, and over the random types of the fuzz lanes, with three hooks:
  1. one that answers nothing;
  2. one that answers from a hash of the path (values, lengths, presence, bounds mixed), so every draw after an answer
     is compared too;
  3. one that fails through the generators (a pattern nothing meets) at nodes picked by the hash, for the next arm.
     Both sides must give the same value or the same error, with a union at the root, in a member, nested, behind a named type, in a recursive type, and with
     `unionIndex` set (throws at once).
     `descend` is compared by the cursors it gives, not by call count (Limits). No entry in `ALLOWED_DIFFERENCES`.
- **Without a hook**: the existing `checkSameValues` cases and `mockSeed.test.ts` pass unchanged.
- **Existing hook tests**, unchanged: `mockHook.test.ts`, `mockGenerators`,
  `mockCustomGenerators`, `mockKeyRules`, `mockCallOptions` (types). They now run the generated path; the runner asserts
  that an `mk` entry exists for their types.
- **Not covered today, added to `mockHook.test.ts`**, both call shapes: a hook value goes through the format transform; a
  whole array from the hook gets the array's rewrite once (`R` rewriting `a` to `aa`: `['aa']`, never `['aaaa']`), drawn items
  too; `{value: undefined}` and `{value: null}` stand; a hook answer wins over a function from `registerMockingFunction`, and
  a node the hook leaves alone still asks that function; a
  hook value on a literal, on a `never` and on a union arm; a hook on a recursive type; a hook on a named nested type,
  asked once; a promise's child, also a delayed one; an index signature node and
  the values under it never asked (`{a: 'x', key0: …}` for the `Rec` of Decisions); `node.generate` failing in
  one arm of `string | number` gives the number, and outside a union throws.
- **Strict typed output**: `compile-cli-ts` type-checks the emitted tree under the strictest tsconfig. Its sites from
  parts 1 to 7 now carry the checks; add one `createMockDataFn<...>(undefined, {hook})` site that runs.
- **scriptc suites**: pins kept, none raised, and the bound hook's file adds no finding. One native case for blocker 8's throw.

## Docs

Docs: none, because the public types do not change, and the hook section of the mocking guide
(`container/website/content/02.runtypes/02.guide/07.mocking.md`) already says "The hook is off below an index signature", which
becomes exact. The PR lists that one behaviour change. The rewrite of the page is part 10's.

## Fuzzing

Yes, a cheap oracle that outlives the walker: **a hook that answers nothing changes nothing**. In the random-type fuzz
lane (`type/`, which already builds a mock per random type), mock each type with one seed twice, once plain and once with
a hook whose methods all answer `undefined`, and compare by value (symbols by description). Rules first, per the
fuzzy-testing skill. The hooked `checkSameValues` run on random types (Tests) sits beside it until part 10 deletes the walker.
No type shape is new, so neither the smoke test nor the `nondata` floor moves.

## Out of scope

- `invalid: true` with a hook: part 9, on top of the generated valid mock.
- Deleting the walker, its `hookCursor` option field and the walker's own hook helpers, and the docs rewrite: part 10.
- Freezing the hook logs in place of the walker comparison: part 10.
- Typing the cursor from the factory call, and a static scriptc build of the hook: the scriptc strict feature.
- Hook length for Map, Set and index signatures, bounds for a bigint: not in the hook's contract today, nobody.

## Limits

- A hook value is trusted, as today: nothing checks it in JS. In a scriptc binary a value of the wrong kind throws
  (blocker 8).
- Every generated mock function grows (about 2.5 times in the sketch) even when no hook is used.
- Every app that mocks ships all the word lists, through `node.generate` (blocker 10, accepted by the owner).
- `descend` may be called fewer times: the walker steps `item` on every Set, also one with no `contains` rule, where
  nothing is drawn under that cursor. A hook that counts its `descend` calls sees the difference; values do not.
- A hook that **writes** to `node.mock` (undocumented) changes later draws that share the bag, as today. Which draws
  share it may differ, since generated code copies the bag at its own points.

## Done when

- `createMockDataFn` runs the generated function for a call with a hook, both call shapes; only `invalid: true` and the
  conditions of later parts still reach the walker.
- Values, draws and hook calls equal the walker's (`checkSameValues`) for every case and random type, with the silent, the
  answering and the failing hook. No seeded output changed without a hook, and with one only at index signature nodes.
- `node.generate` runs 7b's one copy: no list or generator is imported by the hook code itself.
- The generated TS text holds no `any` / `unknown` and type-checks under the strictest tsconfig.
- Every existing hook test passes, the new cases and the fuzz check too, scriptc pins not raised.
- The PR shows the size and no-hook speed of real entries before and after.
- No page or example was touched, so no simplify-docs pass; if one was, the simplify-docs pass ran on it. The simplify-comments pass
  ran on every touched source file, each pass committed on its own.

## Owner questions

None left.

## Findings for the owner (rule 2, not built)

- **F1: a hook whose `root` is `undefined` never runs.** `createMockDataFn<string>(undefined, {hook: {root: undefined,
value: () => ({value: 'x'})}})()` gives a random string, with no error, though the type allows it
  (`MockNodeHook<undefined>`). This part keeps it.
- **F2: the guide does not list `node.runType`, `node.random` or `node.mock`**, all public in `MockNodeContext`.
