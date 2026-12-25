---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-24
---

# Optimise the generated code, part 1: names first

## Size

`complex`: one PR in the Go resolver's emitters (`ts-go-runtypes/pkg/cachegen/typefunctions` and its `codenode`
package). It changes when a hoisted function learns its parameters (from "at the end of the build, patched in" to "when
the function is built"), which touches the node package, the walker and three loop emitters, and it changes the
generated output of every hoisted function that takes a value it never reads.

Final size: as estimated. What differed: `Finalize` had to take the walked value, and a rare node grew by 8 bytes.

## Problem

The resolver builds each type function as a tree of code nodes. Some names are given after the code that uses them is
built, so the tree is not final when it is built:

- Three loops (the typed restore of an array, the clone restore of an array, the rest of a tuple in the clone restore)
  compile their item first and only then name their loop counter and say what the item local holds. Until then, an
  error path inside the item (`'$.list['+i0+'].name'`) cannot be known.
- So a path is written on its first print, and the path leaf keeps that text: printing mutates the tree.
- So a hoisted function (a `const ctxFn0 = function(…){…}` line the walker moves out of a loop) cannot know which loop
  counters its paths read when it is built. A pass at the end of the build walks every hoisted function, appends the
  missing counters to its parameter list and to its one call, both already built.
- Each hoisted function also takes every local of the value it was hoisted over plus the family's arguments, read or not.
  A second pass at the end then marks each unread one with a TypeScript-only `_`.
- The inner function's own name is text. Its self-calls (`<name>(v.next)`) and the factory's last `return <name>` spell
  it as text, so it is the one name in a factory that no walk sees.
- The JSON schema family's inner function takes `v` because the family's argument list has it, though its signature
  takes nothing and its body (a literal document) never reads it: `(_v?: undefined): any{…}`.

Example, typed output today (from the Go suite):

```ts
const ctxFn0 = function(_v: W_m1,mk0: W_m1[number][0],i0?: number){…'$['+i0+'][0]'…};
… ctxFn0(v,mk0,i0) …
```

Wanted:

```ts
const ctxFn0 = function(mk0: W_m1[number][0],i0: number){…'$['+i0+'][0]'…};
… ctxFn0(mk0,i0) …
```

## Context

### How it works today (main at 41916c1)

- **Locals.** The walker hands out local names (`el0`, `i0`, `k0`, …), one counter per prefix per walk. A local is an
  accessor value: a counter (knows the value it starts at), a for-in key, or an element (knows the value it holds, its
  base). Every place that spells a local shares one leaf, so a walk of the tree finds which locals code reads.
- **Late binding.** An element made with no base can be told once, later, what it holds (`Accessor.Bind`). Five calls
  today: the three loops above, and the two rebuilt union objects of parse (an object filled member by member; its
  "holds" is known only after the members are written, but before any child code reads it).
- **Error paths.** A throw holds a path leaf naming the bad value. Its text is a walk from the value to the root
  argument: `$`, `.name`, `[2]`, `['+i0+']`, `.'+k0`, `[1]` for an unwrap. A walk over an element with no base panics
  ("an error path has no root"). The text is computed on first print and kept (a typed path, one whose spelling holds a
  cast, is recomputed per mode; none in the Go suite).
- **Hoisting.** The dispatch's third tier (and five direct calls in the JSON clone prepare) wrap a built body as a
  hoisted function: parameters = the family's arguments, then every local the hoisted value spells (`hoistOver`). The
  function and its call are built; in the families whose errors carry a path (parse, the JSON restores, compact
  restore) the call is handed over to grow later.
- **End of the build** (`Walker.Compile`): keep the reached hoisted lines; then `PassPathLocals` walks each hoisted
  function in hoist order, gathers the locals its paths read plus what its callees gained, drops those its code
  already spells, and appends the rest to its parameter list (`?: number`, `?: string`, or `?: any` for a counter that
  starts past 0, a byte-identity quirk, `addedParamType`) and to its call (a text splice on the built call, `insert`).
  Then, typed only, `markUnread` walks every hoisted function and the inner function and sets `_` on parameters
  nothing reads, counting the errors families' `pth` and `er` as read (they are text in about 100 places).
- **"Is it read"** (`codenode.ReadsLocal`, and the accessor's own check) compares local names, not values.
- **Names of hoisted lines** are reference nodes: a `const` declaration owns its name, every use shares it, and the walk
  that keeps reached lines follows them. The inner function is a named function construct whose name is a plain string
  (`FunctionCode.Name`); the walker, the JSON composite and the typed delegate build their
  factory through one builder (`newFactory`) that writes `return <name>` as text, and the dependency call writes a
  self-call as text (`emitDepCall`).
- **The JSON schema family** renders the whole document at its root and never calls a dependency; its signature is
  `() => JsonSchemaDoc`, but its inner function takes the family's one argument.

### Facts measured (on main at 41916c1; the merged main gave 9,192 factories, 5,398 hoisted functions, the same 1,040 unread)

Go suite = every test of the type functions package, each factory's typed print counted once (a scratch test file added
through Go's `-overlay` flag that wraps the factory tree hook and counts on the printed text; nothing in the tree
changed).

- 9,234 typed factories, 5,351 hoisted functions, 6,782 parameters.
- 1,040 parameters are unread, all of them `_v`: about 1 hoisted function in 5 takes the root value and never reads it.
  No other local is ever unread today (the "takes every local its accessor holds" case only shows as `v`).
  Bytes: TS print about 9.5 per unread parameter plus `v,` in the call; JS print `v,` twice (parameter and call).
  The comparison corpus count from the move (7 typed rows): 2,150 hoisted `_v` of 41,655 typed factories.
- 202 parameters added for a path are typed optional (`i0?: number`, `k0?: string`), though their one call always
  passes them.
- 3,908 read parameters are typed `?: any` (loose bodies), the same `?` with nothing behind it.
- Paths: 118,953 path leaves built, 117,381 printed (98.7%); each printed path's text is computed once (cached); 0 typed
  paths. Re-check: the same overlay over a copy of the path file counting leaf builds and first prints.
- The counter-past-0 quirk (`i1?: any` for a rest loop starting at 2) is pinned by the walker's extra-parameter tests.
- The JSON schema inner `_v?` (measured during the move, by the parser it replaced): 1,912 in the comparison corpus, 30
  in the Go suite. Each costs `(_v?: undefined)` against `()` in TS (15 bytes) and `(v)` against `()` in JS (1 byte).
  Re-check: the JSON schema typed factory test pins `(_v?: undefined): any{`.
- Self-calls by name: every recursive type's inner function (a linked list, a tree) and every factory's `return`.
  No byte changes; the gain is that every name in a factory is a reference.

### Decisions that bind this part

- The output may change (umbrella). The tests are the safety net; `pnpm miondevx core output-compare` shows the diff,
  which the PR explains.
- The heavy pre-publish end-to-end lane runs on every PR of this feature (owner): label the PR `pre-publish-e2e`.
- scriptc compiles the typed output: a change of a parameter's type or optionality needs the scriptc suites, with no
  pinned count raised.
- No regex or text search on generated or source code (AGENTS.md); facts live on nodes, never passed by hand.
- Number gaps in local names are accepted (owner).
- The `?` on `any` parameters is dropped here, not in part 6 (owner).
- Two bugs found while planning (restoring a required `any` key with an inherited name, an email format with an
  unchecked domain part) are fixed by their own PR before this part; not in this part.

### Umbrella entries this part takes

- 5b2, three loops name their counter after the child is built (`emitTypedWireArrayRestore`, `emitArrayRestoreClone`,
  `emitTupleRestoreClone`).
- 5b2, a hoisted function gets the loop variables its paths read only at the end of `Compile` (`PassPathLocals`,
  `Node.insert`).
- 5b2, such a parameter is optional, `i0?: number`.
- 5b2, such a parameter is `any` when its loop starts past 0 (`addedParamType`).
- 8b, a path leaf keeps the text of its first print (`Node.pathText`).
- 5b1a, a hoisted function takes every local its accessor holds, read or not (`hoistOver`).
- 8a, a hoisted function that never reads `v` still takes it, `function(_v?: any,e0?: any)`.
- 8a, "is it read" is asked by name (`ReadsLocal`).
- 8a, a second pass over the built functions sets each `_` (`MarkUnread`).
- 8a, the `?` written on every `any` parameter, though each call passes them all (owner: here, not part 6).
- 5c1, the factory's last `return <name>` and a function's call to itself spell the inner function's name as text
  (`newFactory`, `emitDepCall`).
- 8a, the JSON schema's inner function takes an argument nothing reads, `(_v?: undefined)`.

Dropped, with the reason (the umbrella deletes it):

- 5b1b, the clone restore and parse of a tuple take an `el` local for a slot that needs no work, "so the numbers have no
  gaps": with names first an unread name is the normal case, not a defect. A gap costs no byte (only a rollover from
  `9` to `10` could) and building the leaf is one small allocation; skipping it would need names given at print, which
  is what this part removes.

## Blockers

- **Names first renumbers locals.** A loop counter named before its item is compiled takes a lower number; when the item
  turns out to need no work the loop is not written and its counter leaves a gap (`i0` unused, next loop `i1`).
  Solution: accepted (owner); the output changes only in names, explained in the PR with the output-compare diff. Rejected:
  give the number back when unused (the item may have named more locals since, so a give-back reorders them anyway).
- **A hoisted body must be final when it is hoisted.** Its paths must already know every value they walk through.
  Solution: the three loops name their counter and make the item local with its base (`v[i0]`) before compiling the
  item; their `Bind` calls go. The two rebuilt union objects keep `Bind`: they are bound before any child reads them.
  `Bind` stays a once-only step that panics on a second bind.
- **Which locals are outside the hoisted body.** A parameter is a local from outside the body that the body reads. What
  is outside must be known without a scope pass. Solution: outside = the family's arguments, the locals the hoisted
  value spells, and the locals its path reads (the counters and keys of every loop between the root and the value,
  even those of an outer hoisted function, which reach it as that function's parameters). Everything the body declares
  was named while it was built, below the value, so it is never in that set. Parameters = those outside locals the
  body reads, in its code, in its paths, or as arguments of the calls to functions hoisted inside it, in that order:
  arguments, spelled locals, path locals. A callee is hoisted, with its final call, before its caller, so its added
  counters are already plain reads of the caller's body: no second walk, no fixpoint. Rejected:
  - Today's rule "a local the body spells is in scope": once a callee's call already carries `i0`, the caller spells
    it and would never take it.
  - Marking each local with the order it was made and calling "outside" what was made before the hoist: the JSON clone
    prepare hoists bodies it built itself, after making locals that live outside the body, so each site would need its
    own mark.
  - A declaration node for every local, so a walk knows what the body declares: most locals are declared in text
    glue today; converting them is part 7 sized.
- **The errors families' `pth` and `er` are text.** No walk sees them read. Solution: they count as read, as today, so
  every hoisted function of those families keeps taking them. Part 7 makes them values; then the rule needs no
  exception.
- **Reads by value.** The read check compares names. Every spelled local shares one accessor (the walker makes each
  once; the family arguments are cached per walker), so compare the accessor itself. Fixed-name locals built by hand
  (`o`, `k`, `v` in the hand-built helpers, the redirect, the typed delegate, the JSON composite) never go through
  hoisting. Proof: the existing tree check that a path reads, and a call passes, only locals its function has, over the
  whole Go suite.
- **Unread marks.** With parameters = what the body reads, a hoisted function never has an unread parameter (the
  errors arguments count as read). Only the inner function (fixed parameters from the family's signature) and the
  factory's `utl` can; both are built once, at the end of the build, with their body final. Solution: the function
  construct decides `_` when it is built, given the parameters that count as read; the second pass goes.
- **Paths written at build.** Writing every path when its throw is built also writes the 1.3% that are later dropped
  (lost frames), and an element with no base on a dropped path would panic where today nothing prints it. Solution:
  accepted (the cost is the same text each printed path costs today); a panic names the site, which then binds its
  element first. A typed path (cast in its spelling) keeps its TypeScript text beside the JS one; none measured.
- **Parameter types.** Path-only parameters used a quirk type (`any` past 0) and `?`. Solution: one rule for every
  hoisted parameter: a counter is `number`, a for-in key `string`, an element its recorded type or `any`, a family
  argument its signature's type; none optional (each hoisted function has one call and it passes all). Loose bodies
  keep `any` for values but type counters and keys too. This changes types, so the scriptc suites run.
- **The inner function's name must exist before its body.** Self-calls are built while the body is built; the
  function is built at the end. Solution: the walker makes the inner function's name first, as a reference node it
  owns (the same shape a hoisted line's name has), hands it to every self-call, and the function construct and the
  factory's `return` print that same reference. The factory builder takes the name node, not a string; its other
  callers (JSON composite, typed delegate) make theirs the same way. The override redirect returns an arrow, with no
  inner name. The reached-lines walk skips a
  reference to the inner function (it is no hoisted line), so it must tell the two apart: the inner name is not a
  declaration's. Rejected: make the inner function a `const <name> = function(…)` hoisted line (the output form and
  the cache key's stack-trace name would change for nothing).
- **A family whose signature takes no argument.** Only the JSON schema family. Solution: the inner function takes the
  parameters the family's signature has; the walker still has its root value for the emitter, never spelled. If a body
  ever spells it, the tree check (a function reads only locals it has) fails. Rejected: an empty argument list on the
  family (the walker's root value and the dispatch read it); marking it unread (still ships the parameter).
- **Speed.** Not a risk: the end-of-build pass over every hoisted function and the unread pass go; the new read walk
  runs once per hoisted function, over the same nodes the old pass walked. Measured in the PR.

No other blocker found. Checked: no marker API change (no paired `getRunTypeId` tests needed); disk caches store
printed text only, and the cache key holds the resolver build, so no format version bump; which file a function lands
in and how a pure function id is made do not change (umbrella limits); no docs page shows a hoisted function.

## Design

### End state

- **Loops** name their counter (or key) and their item local, with what it holds, before the code inside is built.
  Only the two rebuilt union objects bind late.
- **Path leaf**: its text is written when it is built, from a value that is final; it keeps the locals it reads, for
  the read walk. Printing reads a field and changes nothing.
- **Hoisting**: one place builds a hoisted function. It reads the built body once, collecting the locals it reads (code,
  paths, inner calls' arguments), keeps those from outside (as defined in Blockers), in a fixed order, types them by the
  one rule, and builds the function and its call complete. Parse's grouped union checks pass their one fresh local
  themselves, through the same builder. No call grows later; the "may grow" hand-over and the splice
  into a built call go.
- **End of build**: keeps the reached hoisted lines and builds the inner function; no parameter pass, no unread pass.
  The inner function and the factory decide their `_` when built.
- **Read check** compares accessors, not names.
- **Inner function name** is a reference made before its body; self-calls and the factory's `return` share it. Every
  name in a factory is then a node.
- **Inner function parameters** follow the family's signature: the JSON schema function takes none.
- **A function that returns its input as it is** gets the walker's own argument (`Emitter.Finalize` takes it): a
  second accessor named `v` would not count as a read.
- **`?` on `any`** goes from every helper and callback parameter. The public arrow of an override keeps
  `pth?: any, er?: any`: its callers leave them out, and it has no default to fill them.
- Gone: `PassPathLocals`, the path-reads walk, the call hand-over, the built-call splice, the parameter append on a built
  function, `addedParamType`'s quirk, the walker's unread pass over hoisted functions, the cached path text.

### Stages (each leaves the tree green)

1. The three loops name first; their `Bind` calls go. Output: renumbered locals only.
2. Path text written at build; the print cache goes.
3. Hoisting decides its parameters from reads, typed by one rule, none optional; the end-of-build parameter pass and
   the call hand-over go.
4. Read check by value; the unread pass goes, the inner function and factory decide `_` when built.
5. The inner function's name as a reference; the JSON schema function takes no parameter.
6. Output-compare run, measurements, the PR's diff explanation.

## Tests

- **Go, existing, expected strings updated**: the hoisted-parameter rows of the typed bodies tests, the parse path
  tests, the accessor walk tests (no `_v`, no `v` argument, `i0: number`), the node package's path and typed tests
  (the grow and append cases go with the code they test).
- **Go, new**:
  - Names first: a typed array restore, a clone array restore and a tuple rest restore whose item throws print the full
    path at build (the path leaf has its text before any print).
  - Hoisting: a callee hoisted inside a caller that reads `i0` only in a path takes `i0`; its caller takes it too and
    passes it; a counter the caller declares itself is not a caller parameter; a hoisted function that never reads `v`
    takes no `v`; the errors families still pass `pth` and `er`; a rest counter starting at 2 is `number`.
  - Read by value: two different locals with one name are told apart.
  - Unread: the inner function's `_v` and the factory's `_utl` still print where nothing reads them (existing rows).
  - Inner name: a recursive type's self-call and the factory's `return` print the reference the function declares
    (one node, found by a walk); the redirect, delegate and composite factories still print their names.
  - JSON schema: the typed factory prints `(): any{` and the JS one `()`; the existing signature test is updated.
- **Tree check** (existing, whole Go suite): a path reads and a call passes only locals its function has; output-compare
  also checks every `_` in the generated `.ts`.
- **JS**: all suites through `pnpm test` on a bootstrapped host; the run-types parse and restore error path tests prove
  the paths at run time.
- **scriptc**: `pnpm miondevx core scriptc-suites`, full run and `--fixed-tuples`, no pinned count raised (parameter
  types and optionality change).
- **End to end**: the `pre-publish-e2e` label on the PR.
- **Measurement**, base = main, head = the PR tip: 10 rounds of `BenchmarkRender|BenchmarkRenderParallel` in the
  resolver package with `-benchmem`, compared with benchstat; output-compare (full run) for the diff and the byte change
  per emit mode. Expected: fewer bytes (about 4 per unread `v` in JS, about 12 in TS, one `?` per hoisted parameter in
  TS), render time and allocations flat or down.

## Docs

None, because no page shows a hoisted function or a generated parameter list; error paths keep their spelling.

## Fuzzing

None new: the change is in how code is built, not in what values it accepts. The suites and the tree check are the
oracle.

## Out of scope

- Throws of one object sharing their path's start (5b2's "every throw spells its whole path"): part 3, which can build
  on paths written at build.
- Naming a formatted value before its type check (5a2's `const res0 = v.a`): part 3 (a read written twice).
- The errors families' `pth` and `er` as values, the registration slot's `let` pair: part 7.
- A hoisted parameter typed `any` though its type is known (`typeCtxFn`): the open scriptc work on typed generated
  code, not this feature.
- Hoisting closures built per call (they will use this part's parameter rule): part 4.

## Limits

- The errors families' hoisted functions still take `pth` and `er` whether read or not, until part 7.
- Local numbers can have gaps where a loop turned out empty.

## Done when

- No loop names its counter or binds its item after the item's code is built; only the two rebuilt union objects bind
  late.
- Path text is written at build; printing changes no node.
- A hoisted function's parameters are decided once, when it is built: what its body reads from outside, typed by one
  rule, none optional; nothing appends to a built function or call.
- The read check compares values; no unread pass runs after the build.
- No factory spells the inner function's name as text; the JSON schema function takes no parameter.
- Every Go and JS suite passes; the scriptc suites pass with no pin raised; the `pre-publish-e2e` lane is green.
- The PR shows size and speed before and after, and explains the output diff.
- The umbrella's part 1 line is ticked and its taken and dropped entries are deleted there.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
