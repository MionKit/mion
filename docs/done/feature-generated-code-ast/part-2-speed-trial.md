---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-19
---

# Generated code as nodes, part 2: speed trial with the walker and the validate family

## Size

`complex`: one PR in one area (`cachegen/typefunctions`, plus one benchmark in `compiler/resolver`), but it adds a
new abstraction (the code node every later family builds on), a walker mode switch read from the family options,
a tree lifetime rule with its test, and a stop for the owner's go or no-go on measured speed and memory numbers.

## Status

Part 2 of the `feature-generated-code-ast` umbrella. Waits for part 0 (the space and
`;` squeeze in `Finalize` is gone, user strings are kept as written) and part 1 (the output comparison tool). Parts
3a to 3j and part 4 build on the node type and walker mode this part adds, and are planned only after the owner's go.

Done in #859. The owner said go on 2026-12-20, on the numbers recorded in the umbrella's findings for part 2.
The full `pnpm test` had one failure, the bundled-client parity test, which fails the same way on main when the
client lanes run together (an open todo of its own); the bundled lane alone passes.

## Problem

Every emitter returns its code as a finished string (`RTCode{Code, Type}`), and each parent pastes its children's
strings into its own. The umbrella replaces that with a tree of nodes: a node is its own text pieces plus its child
nodes, and one print at the end turns the root into the final string. Before 3a to 3j convert the other ten
families, the owner wants to know what the tree costs. The bar is "a speed loss that is not terrible is a go":
phase A can only add work (a node and a closure per step, with the same string joins done at print time), the
gain comes in phases B and C.

Memory is the other worry: a tree has to be held while it is built, and every node keeps its first print, so a deep
type holds its text once per nesting level. If anything keeps a tree after its function is printed, memory grows
with every function a build renders.

This part converts the walker and the validate family only, proves the output byte for byte the same with the part
1 tool, measures speed and memory against main, and stops for the owner's decision.

## Context

### How code is built today

- One `Walker` per emitted function and per family. It pushes a frame per type node, asks the family's
  `EmitVisitor` (one switch on the kind) for the node's code, then `EmitConstraints` (format, contains,
  patternProperties, propertyNames).
- A collection emitter gets a child's code with `CompileChild`, which returns an `RTCode`: the text and its code type
  (expression `E`, statements `S`, return block `RB`, not supported `NS`). Empty text means "this child adds
  nothing", and the parent drops the slot.
- The walker reconciles the child's code type with what the parent expects (`handleCodeInterpolation`): the root
  gets `return …`, a statement or block that must become an expression is hoisted into a factory-level context
  function (`wrapAsCtxFn`, `createFnInContext`) and replaced by its call `ctxFn0(v,i0)`.
- A child that is not inlined becomes a dependency call (`dispatch`): the family writes the call text
  (`EmitDependencyCall`, a string) and registers a `const <hash> = utl.getRT(…)` context item.
- Context items (`orderedItems`) are strings: hoisted functions, regexes, dependency lookups, pure fn aliases. All
  families write them through `SetContextItem(key, text)`.
- Every frame pop stores its non-empty result on the walker, so the last one stored (the root's, unless the root
  returned nothing) becomes the body (`popStack`, `Walker.Code`). `Compile` then runs the family's `Finalize`
  (noop detection; the squeeze goes in part 0), the parse path pass, the circular guard prefix, and wraps the body
  in `function <name>(<args>){…}`. `ContextLines` keeps the context items the body names (`liveIn`).
- The renderer (`module.go`) wraps the inner function in its factory (`WrapClosure`) and splits the JS `code` string
  from the typed `createRTFn` (`fnSlots`). The disk cache stores the rendered tuple text only.

### The validate family

- One emitter, three families: `validate`, `validateStrict` (`keyCheck` all) and `validateUnionKeys` (`keyCheck`
  union members) are all `ValidateEmitter`. Converting it converts all three, every variant (numberMode,
  typedInput, rejectCircularRefs) included.
- About 70 `RTCode{…}` literals and about 40 reads of a child's `.Code` in its main file. Its helpers for the strict
  and union-key checks, the format checks (`formats` package), guards and accessors return plain strings: they
  stay leaf text inside a node.
- Places where validate reads a child's text back today, which phase A keeps by printing the child:
  - the constraint splices test the base for `""` or `"true"` before AND-chaining;
  - a tuple strips the trailing `return true` from a rest member's block;
  - hoisting a block into a context function trims it and pastes it into the context item;
  - the walker's `addFullStop` looks at the last character of a statement child;
  - the Map arm skips the key / value local when the child's text never names it (`spellsIdentifier`).
- Three places outside validate call validate's emit functions and read the result as text:
  - validation errors wraps `emitLiteral` and `emitTemplateLiteralValidate` in `if (!(…))`;
  - the JSON union dispatch inlines a leaf member's check by calling `ValidateEmitter{}.EmitVisitor` on a throwaway
    context (`tryInlineLeafValidateCheck`) and compares the text with `""`, `"true"`, `"false"`.
  - Re-check: search the package for callers of validate's `emit…Validate` / `emitLiteral` functions and
    `ValidateEmitter{}` outside `validate*.go`.
- Validate never uses the walker's typed-wire frames (`inlineFrame`, `looseFrame`) or the dependency path wrapper
  (`wrapDepCallPath`, families with `prefixesDepPath`): parse and the JSON restores do.

### How long a code result lives today

Checked on main at b4f6279, paths under `ts-go-runtypes/pkg/cachegen/typefunctions/` unless named. Today every
result is a string, so nothing below holds more than text; the list says where a node would be held once `RTCode`
carries one.

- **`RTCode` never leaves the package.** No code outside `typefunctions` names it. Re-check: search the Go tree for
  `typefunctions.RTCode`. So resolver caches, the entry graph, the disk cache and the JSON composite cache cannot
  hold a node unless the package hands one out.
- **One walker per rendered function, dead when the render returns.** The only production `NewWalker` call is in
  `renderEntryWithDeps` (`module.go:587`, walker at `:603`). What it returns (`entryRender`, `module.go:566`) holds
  strings and string slices (tuple args, dependency keys, findings, elided keys), never the walker. The collect loop
  copies those into an `entrymodules.Entry` and adds it to the family graph (`module.go:258`). The noop agreement
  walkers (`noop_types.go:907`, `:915`) are a test corpus surface, not the render path.
- **After `Compile`, the walker keeps working while it is still alive.** `renderEntryWithDeps` runs the noop
  predicate, `WrapClosure`, `fnSlots` (in emit mode `ts` that runs `tsannotate.EmittedFunction`, a TypeScript parse
  of the factory) and the disk cache write after `Compile` returns (`module.go:646` onward). A tree the walker still
  points to stays alive through all of that.
- **The body today is a walker field.** `popStack` stores every non-empty result's text on `Walker.Code`
  (`walker.go:756`). The design keeps the last non-empty `RTCode` instead of its text: that field would hold the
  root node for the walker's whole life unless it is cleared once printed.
- **Popped frames stay in the slice's backing array.** `popStack` truncates `Stack` (`w.Stack[:len-1]`), and
  `getEmitContext` / `putEmitContext` (`walker.go:358`, `:368`) recycle `EmitContext`s from `ctxPool` without clearing
  them. Neither `StackItem` (`walker.go:30`) nor `EmitContext` (`emitter.go:95`) holds a code result today; a node
  field added to either would stay reachable after its frame is gone.
- **Walker memo maps hold no code.** `wireObjects`, `wireTuples`, `unionKinds`, `reachesCircular`, `localVarTypes`,
  `mergedViews` and the per-dispatch `FactsTable` (`walker.go:298`, booleans keyed by node) hold models, strings and
  booleans. Re-check: the field list of `Walker` and of the memo value types.
- **Context items are strings.** `orderedItems` (`walker.go:40`) maps keys to text, and phase A keeps it so (settled
  below). The hoist trims the child's text (`wrapAsCtxFn`, `walker.go:1169`): a Go substring shares its parent's
  bytes, so a context item can keep a child's kept print alive, but never the node.
- **No `RTCode` field anywhere in the package's structs**, except a local struct in parse's index signature loop
  (`emitIndexSigParseLoop`, `parse.go:594`), which dies with the call and belongs to a family part 2 does not
  convert. Re-check: search for struct fields, slices and maps of `RTCode`.
- **Cross-family readers keep text.** Validation errors and the JSON union dispatch call validate's emit functions
  on a throwaway context (`tryInlineLeafValidateCheck`, `json_prepare.go:519`) and keep only the string.
- **The JSON composite families** read and write their cached tuple text and walk no types
  (`json_composite.go`): no node is built there.
- **All families render at once.** The resolver starts one goroutine per family (`compiler/resolver/dispatch.go:184`),
  and each family renders its functions one after another through a worklist, so at most one walker per family is
  alive at a time. A typed delegate renders its typed sibling first, and that sibling's walker is gone before the
  plain one starts (`module.go:200` onward).

So once a function's text is printed, nothing has to keep its tree: the only holder the design adds is the walker's
last result field. Per function, the tree's memory is the nodes, their closures and the kept prints. A leaf's text
is copied into the kept print of every ancestor, so the kept prints of one function sum to about its body size times
its nesting depth. Today the same copies are made, but a child's string is garbage once its parent has glued it.

### Measured on main (b812f88, 4 vCPU Intel Xeon 2.30 GHz container, go1.26.8; rough only)

Checked against main at ab91d81. Build host: 4 vCPU Intel Xeon 2.10 GHz, 15 GB, no swap.

Rough numbers, to size the trial only: single runs, taken while another planning session had an uncommitted probe
in `typefunctions` (one env lookup per `Finalize`) compiled in. The build session re-measures base and head itself,
interleaved, and quotes only its own numbers.

- Go benchmarks, one run each (`go -C ts-go-runtypes test ./pkg/compiler/resolver -run='^$'
  -bench='BenchmarkRender$|BenchmarkScanWithCaches|BenchmarkScan_ColdCache' -benchmem -count=1`):

  Fixtures a / o / u / l = atomic / object / union / large.

  | Benchmark | time/op | B/op | allocs/op |
  | --- | --- | --- | --- |
  | Scan_ColdCache a / o / u / l | 0.97 / 1.47 / 1.21 / 2.17 ms | 154 / 239 / 229 / 630 KB | 799 / 1,572 / 1,290 / 3,426 |
  | Render/all | 22 to 24 ms | 3.73 MB | 18,640 |
  | ScanWithCaches a / o / u / l | 1.15 / 5.89 / 2.04 / 21.5 ms | 199 / 724 / 495 / 3,743 KB | 1,412 / 5,766 / 3,814 / 17,135 |

- **`BenchmarkScan_ColdCache` and `_WarmCache` render no family.** They scan without entry modules, and the
  dispatcher renders families only when a scan asks for entry modules or runtype diagnostics. They are controls:
  any move there is noise. Re-check: the `renderEntries` condition in the scan op of `compiler/resolver`.
- **Validate is a sliver of a render.** CPU profile of `BenchmarkRender/all` (`-benchtime=3s -cpuprofile`, then
  `go tool pprof -top -cum`): about 55% is the parse path pass (`resolveParsePaths`, regex backtracking in
  `collectBindings`), about 15% is `compileNode` (all families' emitting), about 2.6% is under `ValidateEmitter`
  (`-focus='ValidateEmitter'`). So the end-to-end benchmarks cannot show the trial above their noise: the decision
  needs a validate-only number.
- **Per-family time is already reported.** A dump request with `IncludeMetrics` returns `RenderMs` per family key
  (each family's collect, wall clock; clean in the serial render the bench sessions use). With the `BenchmarkRender`
  sources, a throwaway benchmark summing it gave validate about 1.1 ms and validation errors about 0.6 ms of about
  19 ms of family collect time per op.
- **The suite build barely feels render.** A cold `mion compile` of the run-types check program (src and tests,
  624 files; its tsconfig sets `incremental: false`, so the disk cache is off and every build is cold), emitting
  to a temp outDir through a temp tsconfig that extends the package's with `noEmit: false`:
  - emit mode `code`: 27.6 s wall, 7,582 cache modules; family render (`CollectFamilyEntries`) about 3.8% of CPU,
    `compileNode` about 1.7%, parse path pass about 0.8% (`--pprof-cpu`);
  - emit mode `ts`: 65.8 s wall, 10,422 cache modules; family render about 3.4%, `compileNode` about 1.2%;
  - `--no-emit` (the package tsconfig as is): 14 to 17 s, family render about 3.3%.
  - Main already exits 1 there (539 `data-only-types-non-data` errors from the suites' deliberate cases): compare
    wall time and module count, not exit status. Same on both sides.
- **The benchmark doc names a sub-benchmark that does not exist.** `BenchmarkRender`'s comment says "`validate`
  exposes the CrossFamilyValRoots collection passes"; only `all` exists. This part adds it (below), which makes
  the comment true.

### Memory on main (b4f6279, same machine, no other session's work running; rough only)

One or two runs each, to size the measurement and pick its method. The build session re-measures base and head.

- **`BenchmarkRender/all` peak live heap: about 1.2 to 1.8 MB above the live heap before the op** (about 28 MB of
  session, program and caches). Method: a throwaway benchmark doing the `all` op, with a forced GC before each op
  and a callback on every GC cycle (a re-armed finalizer on a sentinel object) that reads the runtime metric
  `/gc/heap/live:bytes`; max over 20 ops (`GOGC=1 go -C ts-go-runtypes test ./pkg/compiler/resolver -run='^$'
  -bench=<probe> -benchtime=20x`). GOGC 1, 2, 5 and 10 gave 1.2 to 1.8 MB. At GOGC 25 or more no GC cycle falls
  inside an op (the op allocates about 3.7 MB) and the probe reads 0: the method needs a low GOGC. A second run in
  the same process starts from about 55 MB live (the first run's session is still reachable); only the delta counts.
- **Suite build peak RSS**, the cold `mion compile` above, gen dir and outDir in a scratch dir (`--gen-dir`), RSS
  from the child's resource usage (`getrusage` of children; this host has no `/usr/bin/time`):
  - emit mode `code`: 2.18 and 2.26 GB, 12.1 and 12.6 s wall, 7,614 cache modules;
  - emit mode `ts`: 6.55 and 6.28 GB, 32.0 and 33.6 s wall, 10,463 cache modules.
  - Wall time is about half the 27.6 s and 65.8 s above: those ran beside another session's work. Compare base and
    head from the same rounds only.
- **Suite build max live heap**, from `GODEBUG=gctrace=1` (the third number of each `A->B->C MB` line is the heap
  marked live by that cycle; max over the run): `code` about 1,450 MB over 16 GC cycles, `ts` about 3,780 MB over 15.
  The live heap is mostly the TypeScript program and checker. With about 15 cycles per build the resolution is
  hundreds of MB, so a render-local change of a few MB cannot show there: these two numbers only say nothing blew
  up. The tree's own memory is read from the benchmark probe and the kept print count (Design).

### Decisions from the umbrella that bind this part

- A node is its own text pieces plus its child nodes, never a child's text pasted in.
- `src` is a string or a function that returns the string; the function resolves children by calling their `Src`
  inside its own. The join is `root.Src()`.
- Logic stays in the emitters: local names, context items, dependency registration and every branch are decided
  when the node is built, in today's order. The function only glues finished pieces and children.
- A node lists its children next to the function, so a later pass can walk the tree without printing it.
- A node keeps its first printed result, so an emitter that reads a child's text while building does not print the
  subtree again.
- Phase A nodes hold `src` only (its function, the children it prints, the kept print). No phase B field (path,
  references, noop, guard). Nothing is optimised and no text scanner is removed: the only questions are "is the
  output the same" and "is the speed loss acceptable".
- The code type stays a property beside the node.
- Spacing is the emitter's: the join adds no space or parenthesis.

### Settled with the owner (2026-12-19)

- **No fixed go/no-go threshold.** The owner judges "not terrible" on the numbers the PR shows; the PR gives its
  reading of them but sets no limit.
- **Context items stay plain text in phase A.** A hoisted body is printed when it is hoisted; parts 5b and 5c
  turn context functions and references into nodes.
- **The part 1 comparison tool is local only:** no CI lane, no PR label. This PR runs it after its final rebase
  and pastes its summary in the PR description.
- **The report shows two numbers side by side, and the owner judges the net** (owner's decision, 2026-12-19):
  what the tree costs now, and what the text passes the tree removes later cost today. Phase A cannot be faster
  than concatenation; the tree pays for itself by deleting cleanup and read-back passes in parts 0 to 8. Section
  "What the tree removes later" below says what is measured and how.

### Settled with the owner (2026-12-20): memory is measured too

The owner worries that the tree has to be held in memory and memory explodes. Optimisations may come later, but the
go/no-go report must carry the memory numbers. So part 2 adds three things, each shown beside main's number:

- **Retained memory, not only B/op.** B/op counts what was allocated, not what was held at once. The report gives
  the peak live heap during a render of `BenchmarkRender/all` and `BenchmarkRender/validate`, base vs head, and the
  peak RSS of the cold suite builds in emit modes `code` and `ts`, from the same rounds as the timing runs.
- **The tree lifetime rule, with a test.** Once a function's root text is printed, nothing keeps its node tree
  reachable; only the text moves on.
- **What the kept first prints hold**, on the deepest types the suites compile, so a later optimisation can be
  judged on numbers. That optimisation is not part of part 2 (Out of scope).

### Options rejected

- **Wrap today's finished string in a box.** Gains nothing: later passes need to walk children (owner's call).
- **A pieces list (`[]any` of string or node) instead of a function.** The owner chose string or function. If the
  numbers come back bad, the PR names this as an option for the owner, it does not switch to it.
- **Printing into one shared builder (`WriteTo`).** Changes the decided `Src() string` shape; same answer as above.
- **The walker always builds nodes and flattens them for unconverted families.** Every family would pay a node
  plus a print per step, so the measurement would mix in a cost no end state has, and ten families' output would
  ride on walker code this part does not convert them for.
- **"Form follows the input" with no switch** (the walker builds a node only when the child it wraps is a node).
  The dependency call and the empty and not-supported results have no input to follow; a family option says it
  once and leaves no case to guess.
- **Context items as nodes in this part.** Every family writes them through one string API; changing it is not a
  validate-only change. Phase A keeps them text (settled with the owner), the hoisted body is printed when it is hoisted; part 5b (ctx fn
  nodes) and 5c (reference nodes) change them.
- **Timing `pnpm --filter @mionjs/run-types test` for the suite build.** Test runtime and vitest start-up dominate
  and the plugin renders lazily per import. **`pnpm miondevx bench compiletime`**: a container benchmark of
  competitor libraries, not mion's own suites.

## Blockers

- **Parts 0 and 1 first.** Without part 0, `Finalize` rewrites the finished text and "byte for byte" would keep the
  squeeze bug. Without part 1, nothing proves the output is the same. Solution: the umbrella order; the PR's base
  has both merged.
- **Unconverted families must keep working untouched.** Ten families still build strings and read `.Code`.
  Solution: `RTCode` keeps `Code` for them and gains the node beside it; a family option tells the walker which
  form to build (Design). Rejected: converting the `.Code` reads in all families now (about 240 sites, no reason in
  a trial).
- **The empty convention.** Today `Code == ""` means "adds nothing". A node must not hide that. Solution: a plain
  text node for `""` is no node (nil), every glued node has at least one literal piece, and "empty" means "no node
  and no text", decided without printing. The tree check (Tests) asserts no node prints `""`.
- **"The last non-empty pop wins" must hold exactly.** The body is the last non-empty result any frame popped, not
  always the root's. Solution: the walker keeps that last non-empty result as an `RTCode` instead of its text and
  prints it once in `Compile`; same rule, one print.
- **Text reads that stay in phase A.** The constraint splices, the tuple rest strip, the context function hoist,
  `addFullStop` and the Map dead-binding check read a child's text. Solution: they print the child at build time (kept, so each subtree prints
  once) and make their decision there, never inside a print function. They are phase B's work (5a, 5b). The trial
  adds no new text read; the code-style rule "code mion generates: never read it back" is met by phase B, as the
  umbrella orders it.
- **Cross-family readers.** Validation errors and the JSON union dispatch read validate results as text (3
  sites). Solution: they read through the new `RTCode` reader methods; nothing else in those families changes.
- **A test pins `RTCode`'s fields.** `TestRTCode_HasNoThrowMessageChannel` (codetype tests) requires exactly
  `Code` and `Type`, so no per-site throw message can sneak in. Solution: it lists `Code`, `Type` and the node
  field; its reason still holds. Part 4 drops `Code` from it.
- **Tests read validate results as `.Code`.** The walker tests (`wrapAsCtxFn` on a validate walker) and the kind
  and data-only tests that compile validate. Solution: they read `Src()`; walker tests that set `Walker.Code`
  directly keep working, it stays the printed body.
- **Captured state in a print function.** A function that captures a slice still being appended to, or a builder,
  or walker state, can print something other than what was decided. Solution: the rule "a print function captures
  only finished values" (copy a slice before gluing), plus the tree check re-runs every function after `Compile`
  and compares with the kept print.
- **Parallel render.** The resolver renders families in goroutines. A tree lives inside one walker, and a walker
  inside one goroutine; no node is shared, so the unsynchronised kept print is safe. Nothing to change; the PR
  states it in the node type's comment.
- **`typefunctions` changes almost daily.** Keep the PR short, rebase often, run the comparison tool (local) and the
  measurement on the final rebased tip.
- **The measurement shares a machine.** Other sessions on the same host skew wall time. Solution: interleave base
  and head runs, record the machine and load, and rely on allocation counts (deterministic) beside time.
- **A tree kept after its print.** The walker keeps the last non-empty result (above); left there, the tree lives
  until the walker dies, through the noop predicate, the factory wrap, the `ts` mode re-parse and the disk cache
  write, all of which allocate. Solution: `Compile` clears that field right after printing it, so the tree dies
  inside `Compile`; no node goes into `StackItem` or `EmitContext` (their slots outlive their frames, Context); the
  lifetime test (Tests) fails if anything still reaches a node. Rejected: relying on the walker dying when the
  render returns (holds the tree through the post-`Compile` work, and any later long-lived walker reference would
  leak every tree); clearing each node's kept print after the root prints (a walk over the tree for no gain once the
  root is dropped; it matters only once phase B walks the tree after printing).
- **Peak live heap is hard to read.** A heap's size at a moment mixes garbage not yet collected with what is held.
  Solution (method in Design): a callback on every GC cycle reads the heap the cycle marked live, with the GC set to
  run very often, in an extra measured pass after the timed loop. Rejected:
  - sampling `runtime.ReadMemStats` from a goroutine: it stops the world, a sampler misses short peaks, and
    `HeapAlloc` includes unswept garbage, so it measures the GC's pacing, not retention;
  - a heap profile (`inuse_space`): a sampled snapshot (one sample per 512 KB) as of the last GC, at one chosen
    moment, not a peak;
  - a forced GC at the end of every `Compile`: thousands of full collections per build, and it reads one moment per
    function, the moment the tree is largest on head but not on base;
  - `GODEBUG=gctrace=1` on the benchmark: it mixes in the session setup; kept for the suite builds, where nothing
    else is available without a code change (Context).
- **Open, for the owner: a memory threshold.** Recommendation: none, as for speed; the PR gives its reading of the
  numbers and the owner judges.

No other blocker found. Checked: the disk cache, the JSON composite cache and the entry graph store rendered text
(no format change, no node can reach them); the alwaysThrow path carries no code; the visitor rule is untouched
(the node has no kind; `EmitVisitor` stays one switch); no marker API change (no paired `getRunTypeId` tests
needed); no docs page.

## Design

### End state of this part

- **The node.** A new type in `typefunctions`, holding a print function or plain text, its children, and the kept
  first print. Constructors: plain text (nil for `""`), and glue (a function plus the children it prints). `Src()`
  prints once and returns the kept text after; nil prints `""`. A read-only children accessor serves the tree
  check now and phase B later. No other field.
- **`RTCode` in transition:** `{Code, Type, Node}`. A family returns either `Code` (unconverted) or `Node`
  (converted), never both. Three reader methods serve every caller in both forms:
  - `Src()`: the node's print, or `Code`;
  - `IsEmpty()`: no node and no `Code`, without printing;
  - `AsNode()`: the node, or a plain text node of `Code`, for a converted parent listing a child that came back as
    text (a dependency call in a text-mode walker, say).
  Part 4 deletes `Code` and these fallbacks.
- **The family option.** `FamilyOptions` gains a "returns nodes" switch, set for `ValidateEmitter` only. 3a to 3j
  set it one family at a time; part 4 deletes it with the text mode.
- **The walker in node mode** builds a node wherever it builds text today, and reads every child through the
  reader methods (so it accepts either form in both modes):
  - the root wrap (`return …`, statement plus `return <name>`) and the code type reconciliation;
  - the context function hoist: the body is printed and stored as today's context item text, the call is a text
    node;
  - the dependency call: a text node of the family's call string (`EmitDependencyCall` stays a string for all);
  - empty and not-supported results: no node.
  - Text mode is exactly today's code path. The typed-wire frames and the dependency path wrapper stay text: no
    validate walk reaches them; the first family that does (3b, 3e) converts them with its own proof.
- **`Compile`** keeps the last non-empty popped `RTCode`, prints it once into `Walker.Code` (the join), clears the
  kept result at once (the tree lifetime rule: from here only the text moves on), then runs `Finalize`, the parse
  path pass, the circular guard and the wrap on text as today. Context lines stay text.
- **The tree lifetime rule**, written in the node type's comment: a node lives inside one `Compile`; nothing stores
  a node outside the tree and the walker's last result field; frame slots and pooled contexts never hold one.
- **The validate emitter** returns nodes from every arm and helper that embeds a child: array, tuple, tuple member,
  union, object, property, index signatures, Map, Set, the constraint splices and the contains, patternProperties
  and propertyNames checks. Each decision (local names, context items, diagnostics, which parts survive, guard
  insertion, the text reads above) happens when the node is built; the print function only joins. Leaf arms
  return plain text nodes. A text read prints its child at build time (`Src()`), so the later print is the kept
  one: the splice's `""` / `"true"` test, the tuple rest strip (the stripped text joins as finished text) and the
  Map dead-binding check.
- **One builder for every arm** (`codeBuilder` in `codenode.go`): finished text and child codes are written in
  order; `done` glues them into one node listing exactly the children written, or returns a plain text node when
  none was written. `wrapped` puts text around one child.

```go
// array arm, after: names and the child decided now, the print only joins
if childRT.IsEmpty() { return RTCode{Node: textNode("Array.isArray(" + v + ")"), Type: CodeE} }
var body codeBuilder
body.text("if (!Array.isArray(", v, ")) return false;\n")
body.text("for (let ", iVar, " = 0; ", iVar, " < ", v, ".length; ", iVar, "++) {\nconst ", resVar, " = ")
body.code(childRT)
body.text(";\nif (!(", resVar, ")) return false;\n}\nreturn true")
return body.done(CodeRB)
```

### The measurement harness

- `BenchmarkRender` gains the `validate` sub-benchmark its comment already names: the same session and dump as
  `all`, the dump request with `IncludeMetrics`, and custom metrics per op: `validate-ms/op` (sum of `RenderMs`
  for `validate`, `validateStrict`, `validateUnionKeys`) and `families-ms/op` (sum over the registry's family keys,
  not the `entryModules` and `reachedFindings` timers in the same map). Its
  allocs/op is the whole render's, which is exact enough: allocation counts are deterministic, so the head minus
  base allocation delta is validate's own.
- **Peak live heap**, a third custom metric on both sub-benchmarks, `peak-live-B/op`. After the timed loop, with the
  timer stopped (so time and allocs/op stay the timed loop's), the benchmark sets the GC to run very often (GC
  percent 1, restored after), then runs the same op 5 times. Before each op it forces a GC and reads the live heap;
  during the op a callback on every GC cycle (a finalizer on a sentinel object, re-armed in the callback) reads the
  runtime metric `/gc/heap/live:bytes`, the heap that cycle marked live. The metric is the largest "cycle's live
  heap minus the live heap before the op" over the 5 ops. Its resolution is one GC cycle, about 1% of the live heap
  (about 0.3 MB on main's 28 MB); base and head share it. On main it reads about 1.2 to 1.8 MB (Context). The
  `validate` sub-benchmark runs the same op, so its peak matches `all`'s; it is reported for both because the owner
  asked for both.
- The comment is reworded to what the sub-benchmarks measure now.
- This is its own commit, right after the commit that checks this spec against main, so "main plus the
  harness" is the measurement base.

### The measurement protocol (written into the PR description with the results)

- **Sides.** Base = the harness commit (main plus the harness, nothing else). Middle = the walker-mode commit
  (node type and readers in place, the option off everywhere). Head = the PR tip after the last rebase. Middle
  minus base = the transition cost (the bigger `RTCode` and method reads in every family; part 4 removes it).
  Head minus middle = the node cost. The full-migration estimate scales the node cost only. Build each side once
  into a scratch dir: the resolver test binary (`go test -c` of `./pkg/compiler/resolver`) and a `mion` binary
  (`go build ./cmd/mion`). Never overwrite `mion-bin/mion`.
- **Go benchmarks.** `BenchmarkRender` (`all`, `validate`), `BenchmarkRenderParallel`, `BenchmarkScanWithCaches`
  (4 fixtures) and the two controls `BenchmarkScan_ColdCache` / `_WarmCache`. 10 rounds, each round runs base
  then middle then head once (`-test.run='^$' -test.bench=… -test.benchmem -test.count=1`, from the package dir),
  appending to `base.txt` / `middle.txt` / `head.txt`. Compare all three in one table with
  `go run golang.org/x/perf/cmd/benchstat@latest base.txt middle.txt head.txt` (no `go.mod` change). Report
  time/op, B/op, allocs/op and the three custom metrics, with benchstat's ± and p-values.
- **Suite build.** The cold `mion compile` above (temp tsconfig extending `packages/run-types/tsconfig.json` with
  `noEmit: false` and a scratch `outDir`; `--cwd packages/run-types`), emit modes `code` and `ts`. 5 rounds per mode,
  each round base, middle, head, outDir wiped before each run. Report each side's median and min wall time and the
  module count. One extra run per side and mode with `--pprof-cpu` gives the family render share and the
  `compileNode` share. The two outDirs must be identical (`diff -r`): a free second byte check.
- **Suite build memory**, from the same rounds (no extra runs): every run is started under `GODEBUG=gctrace=1`
  through a wrapper that reports the child's peak RSS (`/usr/bin/time -v` "Maximum resident set size" where
  installed, else `getrusage` of children, as on main above). Report each side's median and max peak RSS and the
  max live heap from the GC trace, per mode. Gen dir and outDir both in the scratch dir (`--gen-dir`).
- **Kept prints**, head only (base has no nodes): a scratch build of the head `mion` with one uncommitted file
  in `typefunctions` that sets the test hook (the one the tree check uses) to a recorder. At each node-mode print
  it walks the tree and records, per function: the function key and type name, node count, nesting depth, the final
  body's bytes and the sum of every node's kept print bytes. Run once per mode on the suite build and once on the
  `BenchmarkRender` sources. Report: functions recorded; sum of kept print bytes vs sum of final body bytes; the
  largest kept total for one function, with its type, depth and body size; the deepest function, the same way; the
  largest kept-to-body ratio; the ten largest functions by kept bytes. The largest single function bounds what one render holds at once; in the full
  migration about one walker per family renders at a time (Context), so that bound times the number of families
  is the worst case.
- **Machine.** Record CPU model, `nproc`, Go version, and the load average before and after. No other heavy work on
  the host during the runs.
- **What the owner gets**, in the PR description and in the umbrella's findings:
  1. Validate render time: `validate-ms/op` base vs head, as a percentage.
  2. Validate allocations: the allocs/op and B/op delta of `BenchmarkRender/all` (validate is the only change).
  3. Full-migration estimate: the head minus base time per op of validate, scaled by how much more emitting the
     other families do. The scale is the ratio of `compileNode` CPU over all families to that under the validate
     emitter, from the base profile of `BenchmarkRender/all` (about 15% / 2.6%, so about 6 on main). Given as a
     percentage of `BenchmarkRender/all` and of the suite build's CPU. An upper-side estimate: `compileNode`
     includes type graph walks the node does not touch.
  4. The suite build wall time, base vs head, both modes: what a user would feel today (render is about 4% of it).
  5. The end-to-end Go benchmarks as a sanity check (expected flat within noise), the controls (flat by
     construction).
  6. Where any loss lands, from a head CPU profile (node allocation, closures, garbage collection).
  7. Peak live heap of `BenchmarkRender/all` and `/validate`, base vs head (`peak-live-B/op`), next to B/op. Said
     plainly: it cannot resolve below about one GC cycle (0.3 MB), so a flat number does not mean memory is fine.
     The kept print table shows the tree's own memory.
  8. Peak RSS and max live heap of the suite builds, base vs head, both modes. Expected flat: the GC trace cannot
     resolve a few MB in a GB-sized heap; this says nothing blew up.
  9. The kept print table above, with a reading: how much a later optimisation of kept prints could save.

  These nine are side 1, "what the tree costs now". Side 2 follows; the report puts them in one table and the
  owner judges the net. No threshold is set (settled above).

### What the tree removes later (side 2 of the report)

Each pass below reads or patches mion's own generated text and goes once the tree carries the fact (umbrella
phases B and C). Its cost is measured on the base side only (the harness commit, which is main plus the harness),
from the same runs as side 1, so the two sides share machine and inputs:

| Pass | Goes in | Where it runs |
| --- | --- | --- |
| Parse path pass: `resolveParsePaths`, `collectBindings` and its regexes, `passPathReads` | 5b | every render |
| Live context items: `orderedItems.liveIn` | 5c | every render |
| Type import scans: `TypeRefsIn`, `WireTypeRefsIn`, `ClassHandlerRefsIn`, `ClassDataRefsIn`, the scan in `addTypeModules` | 5c | emit mode `ts` |
| Run-types import word scan: `withTypedHeader` | 5e | emit mode `ts` |
| Import path regexes (`relimports.go`: `relativizeTypeSources`, `relativizeModuleImports`, `relativizeUserImports`) | 5f | written modules |
| Part 0's statement join helper (the `;` check on the left statement) | 5a | joins in the squeezed families |
| `tsannotate.EmittedFunction` (re-parses mion's own factory) | 8 | emit mode `ts` |

How each is measured:

- **Profile share.** From the base CPU profiles already taken for side 1: `BenchmarkRender/all` (`-cpuprofile`
  on the base test binary, `-benchtime=3s`) and the suite build's `--pprof-cpu` runs in emit modes `code` and `ts`.
  Per pass: `go tool pprof -top -focus='<function regexp>' <binary> <profile>`; the "Showing nodes accounting for
  X, Y% of total" line is its share. Report seconds and percent per pass and per profile, and the sum.
- **Per-pass timing**, for the two passes big enough to time apart: the parse path pass and
  `tsannotate.EmittedFunction`. Converted to ms per `BenchmarkRender/all` op and ms per suite build from the
  profile share times the measured wall time of the same run (no timer code added to the passes).
- **Part 0's join helper** is too small and too inlined to show in a profile. Report its call count per suite build
  (a one-off counter in a scratch build, not committed) and say it is below profile resolution if so.
- The type import scans, `withTypedHeader` and `tsannotate.EmittedFunction` run only in emit mode `ts`; the
  import path regexes run when modules are written. So `BenchmarkRender/all` (default emit mode, dump only) shows
  the parse path pass and `liveIn`; the suite builds show all of them.

Rough shares on main (b812f88, same caveats as the numbers above; the build session re-measures):

- `BenchmarkRender/all`: parse path pass about 55%, `liveIn` about 0.7%.
- Suite build, emit mode `code` (27.6 s): parse path pass about 0.75% (plus `passPathReads` 0.08%), `liveIn`
  about 0.1%, import path regexes about 0.3%.
- Suite build, emit mode `ts` (65.8 s): `tsannotate.EmittedFunction` about 1.2%, `withTypedHeader` about 1.1%,
  parse path pass about 0.4%, `addTypeModules` about 0.2%, import path regexes about 0.15%. The `*RefsIn`
  scanners did not show alone at the profile's resolution.
- Against that, all families' emitting (`compileNode`) is about 1.2% to 1.7% of a suite build: the passes the tree
  removes cost about as much as, or more than, the emitting the tree wraps.

### Stages (commits; each leaves the tree green and the output unchanged)

1. The harness: `BenchmarkRender/validate`, the peak live heap metric on both sub-benchmarks, and the corrected
   comment. The measurement base.
2. The node type and the `RTCode` readers; the field pin test updated; node unit tests. The walker and the three
   cross-family readers read through the methods. All families still text.
3. The walker's node mode behind the family option, off everywhere, with the kept result cleared after its print;
   the tree check wired into the package tests.
4. The validate emitter returns nodes; the option turned on for it; tests that read validate's `.Code` read
   `Src()`; the lifetime test (no tree to watch before this stage: the option is off everywhere). The comparison
   tool shows no change in every emit mode and target.
5. Measure (protocol above), write the results in the PR description, ask the owner (question tool) with the
   numbers and a reading of them. Record the answer.

### On go

- Add a "Findings: the speed trial (part 2)" section to the umbrella `feature.md` with both sides of the report
  (the nine side 1 results, memory included, and the side 2 table), the machine, the date, the commands, and the
  owner's go with its date; tick part 2 `done (#PR)`; this todo moves to
  `docs/done/feature-generated-code-ast/` with `final-size`. Merge. The coordinator then plans 3a to 3j and 4.

### On no-go

- The trial PR is closed unmerged; its branch stays pushed for reference.
- The harness commit is cherry-picked into its own small PR, together with the umbrella update: the same findings
  section with the owner's no-go and reason, and part 2 marked `no-go (#PR)`. That PR merges, so the benchmark and
  the corrected comment are not lost.
- Parts 3a to 3j and 4 are not planned. The umbrella's phase A goes back to the owner with the profile of where the
  loss lands and the options named in this todo (pieces list, shared builder print, phase B on text first).
  Choosing among them is the owner's call, not this part's.

## Tests

- Node unit tests (Go): a plain text `""` is no node; `Src()` runs the function once and returns the kept text
  after (count the calls); nil prints `""`; `IsEmpty` and `AsNode` on both forms; children listed in order.
- **Tree check** (Go, test-only): two package hooks, nil in production, set in a `TestMain` of the `typefunctions`
  tests. The first-print hook replaces a node's first print only (never a kept-text read) and records which
  node was mid-print. The compiled-tree hook gets each node-mode root right after its print, before `Compile` clears
  the kept result (on the unsupported path too, unprinted), walks the tree and asserts:
  1. each print function prints exactly the children it lists. A child first printed inside a parent's print, but
     not listed by it, fails. A re-run, with each listed child made to print afresh through the same trace, must
     print every listed child inside it. Not caught: a child first printed at build time, then glued unlisted;
  2. the re-run text equals the kept print (a function that read moved state fails);
  3. no node prints `""`.
  Unit tests on hand-built trees fail each assertion on purpose.
  The recorder is package state: safe there because the package's tests run serially (no `t.Parallel`, no
  goroutines; re-check with a search for `t.Parallel` in the package's tests). Break one child list on purpose,
  watch it fail, then trust it. The lifetime test and the kept print recorder use the compiled-tree hook too.
- **Tree lifetime test** (Go, `typefunctions`): once the root text is printed, no node of the tree is reachable.
  - At the compiled-tree hook it walks the whole tree through the children accessor and stores a weak pointer (Go's
    `weak` package) to every node, plus the node count. It stores nothing strong.
  - Two shapes: (a) a walker built directly, `Compile` called, the walker kept alive past the check
    (`runtime.KeepAlive`), which proves the walker itself, its frame slice and its pooled contexts hold no node;
    (b) the real render path (`CollectFamilyEntries` for the three validate families over a dump), the returned
    graph kept alive past the check, which proves nothing on the way out holds one.
  - Types: deep enough to have every converted arm and every text read (nested object, array, tuple with a rest,
    union, Map, Set, index signatures, a format and the contains / patternProperties / propertyNames checks, a
    hoisted context function), in every variant (numberMode, typedInput, rejectCircularRefs).
  - Check: two `runtime.GC()` calls, then every weak pointer must read nil. Fails with "N of M nodes of <function
    key> still reachable after print", and the first 80 characters of the kept print of the shallowest live node,
    so the reader sees which subtree is held. Finding the holder is then a read of the fields listed in Context.
  - An unsupported case: `partial`, an object whose last member is a kind validate refuses (an unresolved
    intersection), so its siblings build nodes before the walk is marked unsupported and `Compile` returns early.
  - Each shape asserts a minimum depth for the deepest watched node, so an empty watch cannot pass.
  - Seen failing on purpose: skip the clear of the kept result in `Compile`, watch shape (a) fail and shape (b)
    pass (the walker is gone by then), then restore it.
  - Why weak pointers: a node's print function captures the emit context, which points to the walker, which points
    back to the root: a cycle. A finalizer on an object in a cycle is not guaranteed to run, so `SetFinalizer` could
    fail a correct tree; finalizers also resurrect their object and need extra GC cycles. A weak pointer reads nil
    as soon as its object is unreachable, cycles included. Nodes hold pointers, so the tiny allocator (which batches
    pointer-free objects and can keep a weak target alive) never places them. Rejected: comparing heap size before
    and after (noisy, other allocations, names no holder).
- **Memory metric smoke** (Go): the `peak-live-B/op` probe runs in the benchmark only; a one-iteration run of
  `BenchmarkRender` (`-benchtime=1x`), run locally before the measurement, proves it does not fail. No assertion on
  its value.
- Every existing `typefunctions` and resolver Go test passes; the JS suites pass (`pnpm test` on a bootstrapped
  host): output is unchanged, so no assertion moves.
- The part 1 comparison tool: zero bytes changed vs the base, every emit mode (`code`, `functions`, `both`, `ts`)
  and target, run locally after the final rebase (the tool has no CI lane). This is the proof of byte identity;
  the PR description pastes its summary.
- No marker API change, so no paired `getRunTypeId` tests.
- Run the add-diagnostic checklist before editing `typefunctions/` (the emit arms change shape, not behavior).

## Docs

None: generated output and every user-facing behavior stay the same; only a benchmark comment changes.

## Fuzzing

None new: output is byte-identical, and the comparison tool is the oracle. The existing generated-code oracle
(`GC-GUARD`) and fuzz lanes run unchanged.

## Out of scope

- The other ten families: parts 3a to 3j, one each, each turning on the family option.
- The typed-wire frames and the dependency path wrapper in node mode: with the first family that reaches them (3b
  JSON keyed restore, 3e parse).
- Deleting `RTCode.Code`, the reader fallbacks, the family option and the walker's text mode: part 4.
- Context items, ctx fn calls and `liveIn` as nodes: parts 5b and 5c.
- Every text read kept here (constraint splices, rest strip, `addFullStop`, the hoist trim, the Map dead-binding
  check, the leaf inline compare): part 5a.
- Making anything faster: phase B (the parse path pass alone is about 55% of `BenchmarkRender/all`).
- Making the kept prints smaller. Two later options, judged on the kept print table this part reports; neither is
  planned to a part yet, the owner picks after the numbers:
  - keep the text only on nodes printed more than once (the children a text read prints at build time), and let
    every other node print without keeping;
  - drop the kept prints once the root has printed. With the lifetime rule the whole tree already goes at that
    moment, so this only pays once phase B walks the tree after printing.
- Types on nodes: phase C.

## Limits

- The trial measures one family of eleven. The full-migration number is an estimate (validate's added cost scaled
  by the emitting ratio); families with heavier glue (parse, JSON clone) may cost more or less per node.
- The suite build is the closest stand-in for "a cold build of the suites" this repo has without a bench
  container; it is one tsgo program, not the vitest plugin path.
- Context functions stay text, so the tree under a hoisted call has no children until part 5b: a walk over the
  tree in this part does not reach hoisted bodies.
- The lifetime test tracks the trees of node-mode walkers. The validate nodes the cross-family readers build on a
  throwaway context are printed at once and only their text is kept (Context), but no weak pointer watches them.
- Peak live heap is read once per GC cycle: a peak shorter than one cycle (about 1% of the live heap with the GC
  percent at 1) can be missed, on both sides alike. The suite builds' GC trace cannot resolve the tree at all; there
  the tree's memory is the kept print table, not a measured peak.
- Memory is measured for one family. With all families converted, about one walker per family renders at a time,
  so the per-function peak can be held by every family at once; the report gives that bound as an estimate.

## Done when

- The node type exists with exactly the phase A shape (print function or text, children, kept print), and
  `RTCode` carries it beside `Code` and `Type`.
- The walker builds nodes for families with the option on and runs today's text path for the rest; the validate
  emitter (all three validate families) returns nodes and its option is on.
- The comparison tool, run locally after the final rebase, shows no byte changed vs the base, every emit mode
  and target, and its summary is in the PR description; all Go and JS tests pass; the
  tree check runs on every node-mode `Compile` in the package tests and was seen failing on a broken child list.
- `Compile` clears its kept result after the print; the tree lifetime test passes in both shapes and was seen
  failing with the clear skipped.
- `BenchmarkRender/validate` exists, both sub-benchmarks report `peak-live-B/op`, and the comment says what they
  measure.
- The PR description holds the full measurement (protocol, machine, benchstat tables, suite build table, the
  full-migration estimate, where the loss lands, the memory numbers: peak live heap, suite build peak RSS and max
  live heap, each beside base, and the kept print table; and the side 2 table of what the text passes cost
  today), and the owner answered go or no-go on those numbers.
- On go: the umbrella holds the findings and the go, part 2 is ticked, this todo is in `docs/done/`, merged.
  On no-go: the harness and the umbrella update merged in their own PR, the trial PR closed.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
