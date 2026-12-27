---
type: feature
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-26
---

# Generated mocks part 5: recursive and circular types

## Size

Final size: as sized.

`complex`: one PR across Go and TS. It adds a graph question (which nodes sit on a cycle), a new field of the mock call
context, one pure helper for the recursion count, moves the walker's limit and option decay into two more, adds a rule in the
emitter for every child of a cycle, and removes the refusal of circular types. No new diagnostic, flag or public option.

## Todo check

Against `main` with parts 1 to 4 merged. Where the text below was planned another way, it now says what is built.

- **A tuple member can pass the limit before its owner.** A slot bag may carry a lower `maxMockRecursion` than the tuple:
  `[number, ...T[]]` with `tupleOptions: [bag, {maxMockRecursion: 1}]`. So a tuple member is checked like any other child.
  A property and an index signature read their owner's options and need no check.
- **Three pure helpers, not two**: the limit (`max(1, floor(maxMockRecursion))`) is its own, used by the walker, the decay
  and the count. All three are typed through `MockCall['o']`: naming the options type would copy it, `unknown` fields
  included, into every typed build.
- **Names built**: the context fields are `visit` (`{id, level, up}`) and `pastLimit`, the helpers `mockRecursionLimit`,
  `mockDecay` and `mockEnter`, the Go question `MockLoopIDs`, and one Go function, `mockPastLimit`, prints the answer past
  the limit.
- **`T | undefined` in a required place** takes a plain `undefined` past the limit, as an optional one does.
- **The fuzz lanes compare types that hold themselves with small options only.** A type that must hold itself five times
  gives millions of objects with the defaults, on the walker too. A run of 100 such types per lane fails when it compares
  none.
- **The runner's comment was wrong**: functions that call each other load in the test harness. The check that every
  function loads now covers types that hold themselves.

## Decision of 2026-12-27: past the limit a required place throws

It replaces "the fix is decided after the feature" and "this part changes no seeded output", which the plan below was
written with. The owner: a type whose recursive member is always required "forces an infinite recursion", so "the error
should be everywhere, node and native".

- **Past the limit, a place whose type takes no `undefined` throws**, in the walker, in JS and TS output and on scriptc:
  `Cannot mock this type: maxMockRecursion (10) was reached where a value is required. Make the property optional, or
  supply its value with a mock hook.` It is a sampling error (`MockRecursionError`), written once in the pure helper
  `mockPastLimit`. Where `undefined` fits (an optional member, a union with `undefined`) nothing changes.
- **A union that can reach a loop then takes the arm that ends soonest** (`mockLoopArm`, `mockLoopRetry`). The drawn arm
  is tried first, so a mock that never meets the limit keeps its value. After the error the union, and every such union below it, takes its
  soonest arm with no draw. With `unionIndex` set it throws.
- **The build knows the soonest arm**: `MockSteps` counts the levels of the smallest value of each type, with optional members
  left out and lists at their minimum. Equal arms: the first. It prints a constant. The walker's twin is `mockSteps`.
- **Why not "try the next arm"**: every level then retries every arm, so the time doubles per level. Four unions with one
  arm that ends (`late_end` in the parity cases) ran past 3 million nodes. With the soonest arm it takes 126.
- **No throw at the first step for a type with no finite value**: it fails after one path down, and a hook may still
  supply the value.
- **A Promise of itself** (walker only until part 6) throws in the caller, not in the promise, so a union above can take
  another arm. With `promiseTimeOut` set, one that can end may rarely reject at the limit.

| type, 2000 seeds, default options          | invalid before | after          |
| ------------------------------------------ | -------------- | -------------- |
| `Expr` below                               | 263            | 0              |
| `interface L {next: L \| null}`            | 4              | 0              |
| `interface N {next: N}`                    | all            | always throws  |
| `{p?: N}`, when `p` is drawn               | all            | throws         |

## Problem

After parts 1 to 4 a circular type still runs on the walker, because generated code with no depth limit would never
end. This part gives generated functions the walker's limit and the walker's option decay, so a circular type is mocked
by typed functions that call each other:

```ts
// sketch, names are the build's. interface Tree {v: string; next?: Tree}
function mk_Tree(c: MockCall): T_Tree {
  const c0 = c.visit ? c : mockEnter(c, 'id of Tree');  // only a root has no visit yet
  const c1 = mockEnter(c0, 'id of the property next');  // no draw
  const c2 = mockEnter(c1, 'id of Tree');               // no draw
  return {
    v: rndString(...),
    next: c1.r.float() > c1.o.optionalProbability || c2.pastLimit ? undefined : mk_Tree(c2),
  } as T_Tree;
}
```

An absent `next` keeps its key, holding `undefined`, in declaration order, as the walker writes it (part 3's object
form).

Same seed, same value as the walker. Only mocks that meet the depth limit change (the decision above).

**Precondition: the walker's known wrong values are fixed on main.** That work lands before part 1 and settles the
recursion rules below. This part copies the fixed rules and decides none of them.

## Context

### What the walker does (with those fixes)

The walker keeps a stack of the run type nodes it is inside. On entering a node it:

1. pushes the node, and counts how many times that same node object is on the stack: the node's level (1 = first time);
2. returns `undefined` when level > `maxMockRecursion` (default 10), before any draw and before the format transform.
   **0 or less means 1**, at the root and in a tuple slot's bag: a first visit is never refused. Unset = no limit;
3. replaces the options for this node and everything below it:
   - last level (level >= `maxMockRecursion`): `optionalProbability`, `maxRandomItemsLength`, a set `arrayLength` and
     every `optionalPropertyProbability` value become 0. With a maximum of 1 or less that is level 1 already:
     `interface Tree {kids: Tree[]}` gives `{kids: []}`;
   - before it, from level 2: `optionalProbability / level`, `Math.round(maxRandomItemsLength / level)`,
     `Math.round(arrayLength / level)`, each `optionalPropertyProbability` value `/ level`;
   - the input is the options already decayed by the nodes above, so the divisions multiply.

**Only types that recurse get the last level's rules at level 1.** `number[]` with a maximum of 0 or 1 keeps the value
it has with 10. So "is this node on a loop" must mean the same in the walker and in generated code (blocker 2).

Facts, each checked on the real walker:

- **One node object per type id** (the runtype cache shares it), so "same object" = "same id". Checked on a real
  build: walking `getRunType<T>()` of six recursive types met no id with two objects.
- **Wrapper nodes count too.** Property, tuple member and index signature nodes are entered like any other, each with
  its own level and its own division. `interface Tree {next?: Tree}` divides twice per round: once for `Tree`, once
  for the property. Their ids hold the owner's id and slot, so a member belongs to one owner: its level never passes
  the owner's. A property then never reaches the limit first. A tuple member can: its slot bag may hold a lower limit.
- **A property's level is not its owner's level.** For `{left?: T; right?: T}`, on the path left, right: `T` is at 3,
  each property at 1. So the count is per node, never per function.
- **Not entered, so not counted**: the key / value / item wrappers of Map and Set (the walker mocks the type inside them
  directly), an index signature's key type, methods and their return types, `extends`, type arguments.
- **A node not on a cycle can never be on the stack twice**, so only nodes on a cycle need counting.
- `tupleOptions` / `paramsOptions` replace the whole option bag for a slot, so they also undo the decay above. The stack
  is not touched. The bag is in place before the slot's own node (the tuple member) is entered, so the member's decay
  applies to the bag.
- The nested collection shrink (part 2) is applied by a collection to its items, after the node's own decay. It counts
  every collection on the stack, recursion included.
- Order inside a node: count, decay, then the node's draws. Counting draws nothing.
- A Promise that waits on a timer takes the recursion count with it, and only that, not the whole stack. So a type that
  contains a Promise of itself ends at `maxMockRecursion`, while the collection nesting count restarts.

### Proof of the design: a model against the real walker

A throwaway model of the generated form (an immutable list of frames in the context, frames only on nodes of a cycle,
the parent enters the child) was compared with the real walker, in a scratch copy with the recursion rules above
applied: 3000 random graphs of 1 to 4 types over objects (optional and required properties, index signatures), arrays,
tuples (optional and rest members), unions and Sets, 1957 of them cyclic, times 10 option bags (0 and 1 at the root, 0
in a slot) and 2 seeds.

| Frames on                                              | Different values     |
| ------------------------------------------------------ | -------------------- |
| every node on a cycle, members included (this design)  | 0 of 59,994          |
| nodes on a cycle, no members                           | 44 of 600            |
| only nodes the serializer flags circular (back edges)  | 46 of 600            |

The copy is not the code that lands, and the model has no Promise. So the lasting proof is `checkSameValues` (Tests).

### What the Go side already has

- The serializer's circular flag marks only the node a back edge returns to, and the first projected type wins.
  Checked on a real build of `interface A {b?: B}` / `interface B {a?: A}`: only `A` is flagged, even when asked from
  `B`, and no property ever is. It guarantees one flagged type per loop, which is enough to end the emitter
  (that type is always a function call), not enough to count.
- Every cycle is already cut by a function call: a flagged type is never inlined, and a type met again on the walk
  stack becomes a call. This part changes no inlining rule.
- `loops.Find` (Tarjan, iterative) groups the nodes of a graph that reach each other. `EachRefSlot` is the one list of
  child slots. The facts table memoises a yes/no answer per node id for a dispatch, for answers that depend only on what
  the node reaches.
- `rejectCircularRefs` (`EmitCircularGuard`, the circular skeleton) finds a value that contains itself. It is unrelated:
  a mock never builds such a value.

### Owner rules for this feature (strict, 2026-12-26)

1. No big change to the architecture beyond what the umbrella describes. A bug fix found on the way is only the
   smallest fix for that bug.
2. Anything else found (a bug, a doubtful logic case, a new design, a wider refactor, a breaking change): describe it
   to the owner with a tiny example and do not build it.
3. Seeded mock output: say up front whether it changes and wait for the owner's OK. **Not changed here.**
4. Every new Go kind walk is a visitor under the visitor contract test. This part adds none (blocker 2).

### Assumptions

- Part 1's owner questions are answered as it recommends: exact seeded parity with the walker.
- The generated signature stays `(c: MockCall) => T_<id>`. Recursion state is a context field.

### What parts 2 and 3 leave, and this part takes over

- **One place refuses circular types**: a check at the root of an entry, "does this root reach a loop?", read from the
  serializer's flag. One test lists the refused types. It is another question than this part's "is this node itself on a
  loop?": for a root `Node[]` with `interface Node {next?: Node}` the first says yes, the second says no for the array
  and yes for `Node` and for its property `next`. This part deletes the check, reuses nothing of it, and turns the
  list into "has an entry".
- **Every child value goes through one shared "mock this child" step**, told the member node and its value type, inlined
  or called alike. It returns the context the child uses, and the arm reads everything of that member from it (presence
  draw, probability, count, template keys, item context). Every arm reads options and random from its current accessor,
  never from the literal `c`. This part puts the count in that one step. The object arm already accepts context locals
  before its literal.
- **The arm makes the slot or item context first** (`slotContext`, `itemContext`, or its own accessor unchanged), then
  takes the step. This part keeps that order: a frame is pushed onto the context the arm hands over.
- `itemContext` and `slotContext` copy the whole old context and replace only their own fields, so the frame survives
  both, a slot bag included, with no change to them.
- No value of `maxMockRecursion` sends a call to the walker, at the root or in a slot bag, and none changes the types of
  parts 1 to 4. This part gives the option its first meaning in generated code.
- A probability outside 0..1, slot bags included, always throws when it is passed, for every type (owner, 2026-12-26).
  The walker fixes check it once, where the options are read. The decay only divides, so this part has nothing to check.
- Optional and rest tuples, items after the rest included, are generated in every output mode, with one body: a list
  filled with `push` and cast once when there is a rest, a literal cast once otherwise, never a spread. So a circular
  tuple is generated in every mode too.

### In flight elsewhere

PR #928 edits the restore emitters, `accessors.go` and the format count rules. This part touches none of them.

## Blockers

**1. Where the count lives.** The walker's stack is one mutable array for the whole call. Solution: a field on the
mock call context holding the innermost frame of an immutable linked list: `{id, level, up}`, one frame per entered
node on a cycle. A child context is a new object whose frame points at the parent's. The level is the nearest frame
with the same id plus one, or 1.
- Nothing to undo on exit: a throw (the union's "try the next arm" of part 7b) cannot leave a wrong count.
- A Promise's timer needs nothing: its context still points at the frames of the place it was made in, which is the
  walker's rule. Part 6's arm passes `{...c, itemLevel: 0}`, a copy that keeps the frames.
- It compiles statically: a prototype of the frames, the decay helper and a recursive typed function ran under
  `scriptc run --strict --tier static-only` (0.5.1) with the same output as Node.
Rejected:
- a mutable stack or counter map on the context, with a leave call: needs `try / finally` around every node;
- a count per generated function: wrong for members and inlined nodes (44 of 600 values differ);
- a `Record<string, number>` of counts copied per node: a copy per node, and a dictionary under scriptc.

**2. Which nodes get a frame.** Solution: the nodes on a cycle of the run type graph: a node in a loop of more than one
node, or one that points at itself. A new question in the reflection package answers it for all nodes reachable from a
root, with `loops.Find` (which returns a lone self-pointing node as a group of one: test its own edge). The answer
depends only on what a node reaches, so it goes in the facts table per id, and it is the same whatever order types
were projected in: safe for entry text and the disk cache.
- **Its edges are the slots of `EachRefSlot`, less the ones no mock ever follows**: a function's return and
  parameters, an index signature's key type, type arguments, and the parent interfaces and classes (their members are
  already copied into the child). It is a list of slots to skip, with no test of the kind, kept next to `EachRefSlot`.
  A slot added later is followed by default. That is the safe side: a missed loop is a mock that never ends.
- Why skip them: `interface F {clone(): F; tags: string[]}` never recurses in a mock. A frame would change nothing at a
  maximum of 2 or more, but with 0 or 1 the first level is the last one, and `tags` would become `[]`.
- The walker's fix has its own test for "this type recurses". A parity case holds the two together on `F`. If they
  differ there, tell the owner with the example instead of changing a value.
- It covers mutual recursion and cycles through arrays, tuples, index signatures, unions, Map and Set with no special
  case.
- A frame is pushed only where the walker enters a node. The Map / Set key, value and item wrappers are on the cycle
  in the graph, and must get none: an extra frame divides once more and changes values. Part 6 follows the same rule.
Rejected:
- the serializer's circular flag: misses members and all but one type per loop (46 of 600 differ);
- making the serializer flag the whole loop: changes inlining, so the output of every other family;
- a list of the slots to follow, or an edge list by kind: a second hand-kept child list, and a slot missing from it is
  an endless mock;
- a frame on every node: slower mocks for every type that is not recursive, and wrong values with a maximum of 0 or 1.

**3. Who counts: the function or its caller.** If a function always counted itself, it would have to return
`undefined` as `T_<id>` even where the caller has an optional slot for it. Checked under scriptc 0.5.1: a function
typed `(): N` that returns `undefined!` compiles, then throws at run time (`TypeError: undefined is not representable
in a '{ next: ...; v: string }' slot`), so a valid mock would crash. Solution: **the parent enters the child, at the
child's position, for an inlined child and a called one alike**. A function receives a context that already counts its
own type.
- The position knows its type: in an optional property, an optional tuple member or a union with `undefined`, the limit
  answer is a plain `undefined`, correctly typed. Checked: that form runs under scriptc strict static-only.
- **The root** is the one call with no parent. A function whose own type is on a cycle enters itself when the context
  holds no frame at all. That is true only for a root: any other call to it comes from a parent that just entered it.
  The limit cannot be passed there, but the last level's rules can apply (a maximum of 0 or 1).
  Rejected: `createMockDataFn` making the root frame. It cannot know whether the type is on a cycle without a graph walk
  at run time, and `checkSameValues` calls the function without it.
- Inlined children need no other rule: the count is by id and position, so whether a type is inlined, called or moved to
  its own function for its size changes no value.

**4. `undefined` in a required position.** Position by position, what the limit means:
- **Below the last level every optional member is absent and every list is empty** (0 stays 0 through more divisions),
  so a cycle that goes through an optional member, an array, a rest, an index signature, a Map or a Set ends with a
  **valid** value. The limit is not reached.
- **It is reached through required positions only**: a union that picks the recursive arm again, a type with no
  finite value (`interface N {next: N}`), or options that force it (`unionIndex`, a fresh `tupleOptions` bag). There
  the mock is **not valid**: `validate<T>` rejects it.
- Measured on a real build with default options: `type Expr = {k: 'lit'; v: number} | {k: 'add'; l: Expr; r: Expr}`
  gives an invalid mock 267 times in 2000 (20 of seeds 1 to 200). `interface L {next: L | null}`: 21 in 20,000.

Planned, replaced by the decision above: keep today's answer (parity). Typed with no `any` / `unknown`: `undefined!` has type `never` and
is accepted for any `T_<id>` under the strictest tsconfig, while `undefined as T` is refused (TS2352). On the scriptc
target the same code compiles but throws the TypeError above at run time, only in the cases where the JS mock is
invalid.
Rejected: widening the result to `T_<id> | undefined`
(every caller would need a check, and it changes the signature).

**5. A location for the member's context.** A member on a cycle needs its decayed options before its own presence
draw, so its context is a local computed first. Solution: entering draws nothing and does not recurse, so the contexts
of members, and of the item type of a loop, may be computed at the start of the block that uses them. A child that
needs a local inside an expression uses the existing hoisting of a block into a function. The entry order of the draws
does not move.

**6. The limit check.** Solution: the walker's comparison, `level > max(1, maxMockRecursion)`, with an unset value
meaning no limit, read from the bag in place at that position. It exists only where a node on a cycle is entered.
There is no runtime condition on the option to add or to delete.

**7. The decay must exist once.** The walker's decay is a private function of its file. Solution: move it into a pure
helper (options, level → options) that the walker calls from the old place and the generated code reaches through the
frame helper, in a file left out of the package's hollow list, as part 1 does for the draws. Rejected: a second copy
kept equal by a test (owner rule: no duplicated functionality).

**8. Entries on disk.** Circular types had no `mk` entry, so none is stale, and the text of the other `mk` entries does
not change (a frame appears only on a cycle). No format bump. If the build finds existing bytes changing: main + 1.
The ids printed in frames belong to nodes the walk already records as read.

None found for: end of the walk (each node's level is at most `maxMockRecursion`, so depth is at most that times the
nodes on the cycle), hooks (`hook` still runs the walker, part 8), bundle size (the helper is demanded only by entries
of circular types).

## Design

### End state

- **Reflection**: "is this node on a cycle a mock can walk", with no test of the kind, memoised per node id.
- **Context**: two optional fields, `visit`, the innermost frame (`{id, level, up}`), and `pastLimit`, next to `r`, `o`,
  `d` and `itemLevel`, internal like the rest of the context type. Atomic bodies are unchanged.
- **Three pure helpers**:
  - the limit, at least 1;
  - the decay, moved out of the walker: the rules above, `arrayLength` left out when it was not set, input options never
    mutated;
  - "enter a node" (`mockEnter` above): takes the context and a node id, returns a new context with the frame pushed and
    the options decayed for its level. It always returns a context, and sets
    `pastLimit` on it; the caller reads that before it mocks the child (blocker 6).
- **The walker** calls the decay helper. Its values do not change.
- **Emitter**: the shared "mock this child" step. Child not on a cycle → as before. On a cycle → enter it from the
  context the arm hands over (slot bag or item shrink already applied), make the new context the child's accessor,
  and, unless it is a property or an index signature, guard it with the limit check. The answer past the limit: `undefined`
  where the position accepts it, else a throw.
- **Order at each kind of child**, the walker's:
  - property: enter the property, its presence draw, enter the value;
  - tuple slot: slot context (the bag), enter the member, its presence draw or rest length, then the child. A rest makes
    its item context from the entered member before entering each item;
  - array: the array is already entered by its parent, so its length reads decayed options, then the item context, then
    enter each item;
  - index signature: a member, entered once by its object, then its length, its item context, then enter each value.
- **Unions**: the union node is entered by its parent, each arm by the union.
- **Root**: a function whose type is on a cycle enters itself when the context has no frame (blocker 3).
  `createMockDataFn` does not change.
- Circular types get `mk` entries. The refusal from part 2 is gone.

### Stages (each leaves the tree working)

1. The cycle question in reflection ("is this node on a loop"), with its tests. New, with no user yet: part 2's check
   stays as it is until stage 5.
2. The decay moved into its helper and called by the walker, with its test. Every existing mocking test stays green.
3. The context field and the frame helper (ids regenerated), with its test.
4. The emitter step, tested on the emitted text. Circular types still refused, so nothing changes at run time.
5. Part 2's refusal deleted, the parity suite over circular types, the fuzz shapes, the typed output and scriptc cases.
6. simplify-comments over every touched source file, its own commit.

## Tests

- **Go, cycle question**: self object (`next?: T`), `type A = A[]`, `A` and `B` calling each other (same answer asked
  from either, and in both projection orders), cycles through a tuple member, an index signature, a union, a Map
  value; two cycles sharing a type; a type that only leads to a cycle (no); an acyclic diamond (no); a type whose only
  loop runs through a method, a type argument or a parent interface (no). Type ids through both `getRunTypeId` call
  shapes give the same answer.
- **Go, emitted text**, JS and TS, plain and scriptc profile:
  - a list of itself, a self object with an optional, a required and an `undefined` member, a record, tuples with
    an optional slot, a rest and an item after the rest (same body in every mode), an inlined anonymous object on a
    cycle: a frame for each node the walker enters and no other; none for an acyclic type, nor for an acyclic member
    of a circular one;
  - the limit answer is a plain `undefined` in an optional slot and a union with `undefined`, a throw elsewhere;
  - an absent optional property on a cycle keeps its key, in declaration order;
  - a slot bag or item shrink is applied before the child's frame, and the frame survives both;
  - no `\b(any|unknown)\b` in the entry; a function on a cycle enters itself only when the context has
    no frame, and a function not on a cycle has no such line.
- **Go, the refusal is gone**: the list of circular types refused since part 2 now renders entries, with no
  diagnostic, the `A` / `B` pair in both scan orders over one disk cache included.
- **JS, helpers**: the decay at levels 1 to 12, `maxMockRecursion` 0, 1, 2, 3, 10 and unset, with and without
  `arrayLength` and `optionalPropertyProbability`: the expected options written by hand from the rules above, input
  not mutated. The walker and the generated code share this helper, so parity cannot catch a mistake in it: this test
  must. The frame helper: levels over a path with two ids, the parent's context untouched.
- **JS, generated vs walker** (part 1's parity suite, new `Recursive` cases through `checkSameValues`: values, own
  keys and their order, and the draw log; both call shapes; seeds 1..50, 1..5 for lists in lists; `ALLOWED_DIFFERENCES` gets no entry):
  - types: self object; `left` / `right`; mutual pair from each side; three types in a ring; `type A = A[]`;
    `interface T {kids: T[]}`; a root `T[]`; `J` above; `Record<string, R>` with a named member; tuples with optional
    and rest members; `Expr` and `L` above; types with no finite value, throws included; `F` above; two
    cycles sharing a type; a circular type under an acyclic root; a large unnamed object held twice, which gets a function of
    its own; template keys over a value that can never exist. Dates, Map and Set wait for part 6;
  - bags: defaults; `maxMockRecursion` 0, -1, 1, 2, 3 at the root and in a slot bag (`tupleOptions`, `paramsOptions`, a
    nested table, a rest slot); `optionalProbability` 0.9 and 1; `optionalPropertyProbability`; `arrayLength: 2` with
    `maxMockRecursion: 4`; `unionIndex`; `tupleOptions` on a recursive tuple. Keep `maxRandomItemsLength` small (4)
    in the wide ones: `J` multiplies.
  - Each case asserts `generated`. One test per call shape shows that the dispatch picks the generated function.
  - Break it on purpose once (no frame on members) and watch a case fail: 15 of 22 did.
- **JS, probabilities**: on a circular type, one outside 0..1 in a nested slot bag still throws.
- **JS, validity**: 200 seeds of a type that recurses through optionals and lists always validate, with
  `maxMockRecursion` 0, 1, 2 and the default, and with `optionalPropertyProbability` 1. Lists are capped at 2 or 3 above
  a limit of 1.
- **Strict typed output**: a self object, a mutual pair, `J` and `Expr` join the `compile-cli-ts` sites.
- **scriptc**: the parity cases run natively too, the ones that throw included.
- **Unchanged**: every mocking suite, `mockSeed.test.ts`, the validation suites' mock passes, the cloning fuzz
  (`CircTree`).

## Docs

The `maxMockRecursion` row of the mocking guide says when the mock throws.

## Fuzzing

Oracle: the walker, through `checkSameValues` on random types in the `types` and `nondata` lanes (part 1).
- **Random recursive types join by themselves** once they have an entry: part 1 runs the comparison before the lanes
  skip recursive types. Check in the report that some were compared.
- Functions that import each other load through `evalEntryModules`; the runner's comment that said otherwise is corrected.
- **GM3**: a mock throws at the limit when no finite value fits the type, and never when every part of it has one.
- Smoke test: a self object, a mutual pair and `J` move to "runs the generated function". The `nondata` floor stays at
  15%: ten seeds measured 26% to 44% of 100 types, and a floor close to that fails by chance.
- The cloning fuzz mocks a circular tree through `createMockDataFn` and validates it: it now runs the generated path.

## Out of scope

- Map, Set, user classes and Promise on a cycle: part 6. Two rules from here hold there: no frame for the Map / Set key,
  value and item wrappers, and the frames survive a Promise's timer. Its Promise arm passes `{...c, itemLevel: 0}`: only
  the collection level restarts. Part 6 builds and tests it, `interface Loop {p: Promise<Loop>; n: number}` included:
  it throws in the caller.
- Formats: parts 7a to 7c. Structural bounds: 7d. Key rules and `contains`: 7e. A redraw enters the node again from the
  same context. The union's next arm after a failed sampling: 7b.
- Hooks on a circular type: part 8. `invalid: true`: part 9.
- The check that a probability is in 0..1: the walker fixes own it, unchanged here.
- Deleting the walker and its stack: part 10. The decay helper stays, generated code uses it.

## Limits

- A mock that was valid by luck at the limit can change or throw: in `{v: number; next: List} | {v: number; next?: undefined}` the
  `undefined` of the first arm fitted the second. None of 200 seeds at the default limit, 21 at a limit of 3; with `unionIndex: 0` it always throws.
- A union can still throw where one arm always works: `{p?: N} | {a: {b: string}}`. The first arm counts as the soonest, since `p` can
  be left out, and `p` may be drawn. Before, that was an invalid value.
- A type with no finite value throws, and so does an optional member of such a type when it is drawn. Before, both gave
  an invalid value.
- A record that needs `minProperties` keys of its own type is not counted when the soonest arm is picked.
- A type that must hold itself several times still gives huge mocks: `type Rows = string | TF.FormattedArray<Rows[], {minItems: 5}>`.
- A strict scriptc build (`--strict --tier static-only`) refuses any code holding an optional or rest tuple type,
  circular or not, mock or not (scriptc bug 13). A normal scriptc build compiles it.
- A circular type that also holds a kind not generated yet stays on the walker until that kind's part.

## Done when

- `createMockDataFn<T>()` of every circular type made of the kinds of parts 1 to 4 runs generated, typed functions, both
  call shapes, with the walker's values for the same seed and options.
- Nothing refuses circular types any more, in any output mode, and no value of `maxMockRecursion` runs the walker.
- The option decay exists once, called by the walker and by generated code.
- The `mk` entries of circular types hold no `any` / `unknown`, pass the strictest tsconfig, and the listed ones run
  under scriptc.
- Only mocks that meet the depth limit changed: `checkSameValues` finds no difference for the fixed cases or for random recursive types, and
  `ALLOWED_DIFFERENCES` has no entry from this part. The smoke test and the fuzz floors pass.
- Go, mocking, validation, parity and cloning fuzz tests pass.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched
  source file, each committed on its own.

## Owner questions

None left.

## Findings for the owner (rule 2, not built)

- **Invalid mocks through required unions**: built after all, see the decision of 2026-12-27.
