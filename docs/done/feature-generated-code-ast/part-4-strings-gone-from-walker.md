---
type: chore
spec: full-plan
size: complex
final-size: medium
status: done
created: 2026-12-20
---

# Generated code as nodes, part 4: strings gone from the walker

## Size

`complex`: one PR in one area (`cachegen/typefunctions`), mostly deletions, but it removes a layer every family and
the walker went through (the dual text / node form and its mode switch), deletes every printing wrapper the part 3
PRs left, widens two test guards to every family, and carries a measurement the owner reads (the transition cost).
It may finish `medium` if the part 3 PRs leave nothing behind but the switch, the wrappers and the field.

Final: `medium`. 3d had already removed most wrappers; what was left was the switch, the field, two wrappers and
the tests, in one area, with no new abstraction.

## Status

Part 4 of the `feature-generated-code-ast` umbrella, the last part of phase A. Comes right after 3d, the last of the
11 part 3 PRs (coordinator's decision, 2026-12-20, one part at a time: 3h unique key -> 3a validation errors -> 3g
format transform, class handler and serializer, JSON composite -> 3b JSON keyed prepare and restore -> 3f unknown
keys -> 3c1 prepare clone -> 3e1 parse core -> 3e2 parse unions -> 3e3 typed parse walk -> 3c2 restore clone, plain
and typed walks -> 3d JSON compact -> 4). Waits for all of them to be merged. Part 10 runs beside phase A (no shared
files). Phase B (5a1 to 5f, order in the umbrella) and phase C (6 onward) come after this part.

## Problem

Part 2 gave `RTCode` two forms so families could move one at a time: an unconverted family returns its code as a
string (`Code`), a converted one as a node (`Node`). A family option ("returns nodes") tells the walker which form
to build, and the walker keeps a text code path for families that are still strings. Every reader goes through
three methods (`Src()`, `IsEmpty()`, `AsNode()`) that check which form they hold.

Once the part 3 PRs have converted every family, the string form has no producer. Left in place it costs:

- **Two ways to return code.** A new emitter arm can still write `RTCode{Code: …}`, and it compiles and works: the
  readers fall back to the text. Its subtree is then one opaque leaf: the tree check sees no children, phase B finds
  no node to hang a field on, and nobody notices.
- **The transition cost part 2 measured.** Part 2 split its numbers into three sides: base (main), middle (node type
  and readers in place, every family still text) and head. Middle minus base is the transition cost: a bigger
  `RTCode` copied by value at every return and parameter, and the fallback branch in every reader. The umbrella
  records it as "part 4 removes it": validate render +4.8% (0.883 to 0.926 ms per op, not significant, p = 0.143),
  allocations flat.
- **A dead walker mode.** The text branches in `Compile`, the frame pop and the two wrap helpers run for no family,
  and no test reaches them.

Example, today: an arm that returns `RTCode{Code: "typeof v === 'string'", Type: CodeE}` from a converted family
prints the same output and passes every test. After this part it does not compile.

## Context

### Todo check (main at 3c49f7e, 2026-12-21)

Commits since this todo (abb0d4e..3c49f7e) only touch comments and docs in this area. What changed under it:

- **3d already deleted** the walker's text-mode exit print, its leak check and every wrapper compact called
  (umbrella C36). They are gone from the lists below.
- **Every family is on nodes.** The option is set on all 13 emitter types, so on all 26 registry keys, `jsonSchema`
  and `classSerializerReg` included (3g).
- **Two printing wrappers are left**, both from 3e3: `brandValue` (string) over its node form, and
  `classDeserializeExpr` (string) over its node form. Found with a Go AST scan for functions whose result is a
  printed node. No string callback is left in the typed-wire builders.
- **The scriptc class root cut** (`scriptcClassRestoreCode`) calls `classDeserializeExpr` three times. Removing the
  wrapper builds that root as nodes with no cut (coordinator's decision, 2026-12-21), which closes item 8 of 5a1.
- **`Src()` is no longer inlined**; only `IsEmpty` and `AsNode` are (`-gcflags=-m`).
- **Build-time reads:** 71 non-test `.Src()` calls outside `codenode.go` / `codetype.go`.
- **Text-form test fixtures left:** the field pin, the reader test and the four `wrapAsCtxFn` tests. The
  `lyingNoopEmitter` already returns a node.

### How code is returned today (main at 439e8e9, before the part 3 PRs)

Paths under `ts-go-runtypes/pkg/cachegen/typefunctions/`.

- **`RTCode`** (`codetype.go`) is `{Code string, Type CodeType, Node *codenode.Node}`. A family returns `Code` or `Node`,
  never both. The code type (expression, statements, return block, not supported) stays beside the node: a
  not-supported result and an empty slot have a type but no code.
- **The readers.** `Src()` prints the node or returns `Code`; `IsEmpty()` is "no node and no `Code`", decided
  without printing; `AsNode()` returns the node, or wraps `Code` in a plain text node so a node parent can list a
  child that came back as text. All three are inlined by the Go compiler today (re-check: build the package with
  `-gcflags=-m` and look for "can inline RTCode.Src / IsEmpty / AsNode"), so their cost is the branch and the size of
  the value, not a call.
- **The node** (`codenode/codenode.go`): a print function or plain text, the children it prints, and its kept first
  print. `textNode("")` is nil, so "empty" is exactly "no node". The builder (`codeBuilder`: `text`, `code`, `done`)
  and `wrapped` are the one way to glue; `codeBuilder.code` takes an `RTCode` and calls `AsNode()` on it.
- **The family option** `returnsNodes` (`families.go`, `FamilyOptions`) is set for `ValidateEmitter` only on main.
  Each part 3 sets it for its family.
- **The walker's two modes** (`walker.go`), each a branch on that option:
  - `Compile` prints the kept result into `Walker.Code` only in node mode (`printResult`, which also runs the tree
    check hook and drops the tree);
  - the frame pop stores the last non-empty result as a node (`Walker.result`) in node mode, as its printed text in
    text mode;
  - `wrapCode` glues `before + child + after` as text in text mode, as a `wrapped` node in node mode;
  - `textCode` makes a text node or a `Code` string.
  - The empty and not-supported results are literals `RTCode{Code: "", Type: …}` in `compileNode`, `dispatch` and
    `wrapAsCtxFn`; they mean "no code" in both modes.
- **Walkers with no options.** A few production helpers and many tests build a bare `&Walker{…}` or call
  `NewWalker` with an emitter whose option is off; they are in text mode today. Production bare walkers are used to
  derive wire types and markers, not to emit (`absent_marker.go`, `class_handler.go`, `json_composite.go`,
  `json_wire_type.go`); re-check that none of them reaches a wrap helper.
- **What still holds code as text, on purpose, until phase B:**
  - `Walker.Code`: the printed body. `Finalize`, the parse path pass, the circular guard prefix and
    `ContextLines` (`liveIn`) all work on it. Tests set it directly.
  - Context items (`orderedItems`): hoisted functions are printed when hoisted (`wrapAsCtxFn`,
    `EmitContext.CreateFnInContext`, which takes a body string).
  - `EmitDependencyCall` returns a string; the walker wraps it in a text node.
  - The factory level (coordinator's decision, 2026-12-20: text through phase A): `WrapClosure`, the cfn override
    redirect, the typed delegate, the always-throw factory and `EmitDependencyCall`'s leaf string. This part does
    not convert them; it only removes the text form of `RTCode`, which none of them is.
  - `Finalize(rawCode string)`.
  - Build-time reads of a child's print (`Src()` while building): the constraint splice's `""` / `"true"` test, the
    tuple rest strip, the Map dead-binding check, the hoist trim, `missingFullStop` in the walker's reconciliation,
    validation errors wrapping validate's leaf checks, the JSON union dispatch's inlined leaf check. Some paste the
    printed text into a parent's text piece rather than list the child. Part 5a (and 5b for the hoist) removes them.
    On main there are 13 such calls outside `codenode.go` / `codetype.go` (re-check: find references of
    `RTCode.Src` and `codenode.Node.Src` with gopls); the part 3 PRs add their own.
- **`RTCode` never leaves the package.** No Go file outside `typefunctions` names it (re-check: search the Go tree
  for the type name outside the package). Deleting its field changes no other package.
- **Test fixtures that use the text form** on main: the field pin test (`TestRTCode_HasNoThrowMessageChannel` lists
  `Code`, `Type`, `Node`), the reader test on both forms in the node unit tests, four `wrapAsCtxFn` tests that pass
  `RTCode{Code: …}`, and the `lyingNoopEmitter` in the noop tests (an emitter that returns `Code`).
- **The tree guards.** The tree check (`TestMain` of the package tests sets the first-print hook and the compiled
  tree hook) runs on every node-mode `Compile`. The lifetime test watches the three validate families. Each part 3
  extends them to its family; nothing makes a family that is not watched fail. Since 3h the lifetime test is a
  table, one row per family (coordinator's decision, 2026-12-20), and every part 3 adds its rows.

### Families no part 3 names

The registry (`Families`) has two families no family part was first written for, both one leaf at the root:

- `jsonSchema` (`JsonSchemaDocEmitter`): returns `return (<doc>);` as `Code` on main.
- `classSerializerReg` (`ClassSerializerRegEmitter`): returns `return <name>;` or `return null;` as `Code` on main.

Both convert in 3g, with the class handler and serializer (coordinator's decision, 2026-12-20), not here. The
first stage only confirms it; one found still text is a 3g miss: stop and report (Blockers).

### What may move while the part 3 PRs land

Re-check every item at the start; they change the deletion list, not the design.

- **Printing wrappers for shared helpers (the coordinator's convention for every part 3).** A string helper shared
  by several families converts with the first part whose walk reaches it: it gets a node-returning form, and the
  old string form stays as a one-line wrapper that prints the node, for callers in families not yet converted. Each
  later part moves its own call sites to the node form; no part edits a sibling family's call sites early. Known
  ones: the shared clone writers (3f); the union restore helpers (3b); the typed-wire builders' restore-side
  wrappers (3e3). Once every part 3 is in, each wrapper should have no caller left. This part deletes every one
  (coordinator's decision, 2026-12-20). A wrapper that still has a caller means a family call site still takes
  text: move it to the node form here (same output, the comparison tool proves it), then delete the wrapper.
  Re-check: list each part 3 PR's wrappers (their plans and PR descriptions name them), then find references of
  each.
- **Not a shared-helper wrapper: the format interface's string methods.** 3h gave the structural formats node forms
  of the validate and validation errors checks, and their mandatory `Emitter` string methods became one-line
  printing wrappers (owner's decision, 2026-12-20). Those methods are the format interface's contract, called by
  the error key scan (5d), the resolver's mock site checks and the format tests, so their callers are not families
  this phase converts. They stay; 5c decides whether the format interface returns nodes.
- **Text-wrapping callbacks in the typed-wire builders.** 3e3 converted the typed tuple build, compact object build,
  index loop and loose fallback (coordinator's decision, 2026-12-20); 3c2 and 3d moved onto them. While the restore
  side was still text its callbacks went through printing wrappers. Once both are in, no such wrap should remain;
  any that does goes here.
- **Mode branches outside the walker.** No mode-following builder exists (coordinator's decision, 2026-12-20). The
  dependency path wrapper and the node-aware child primitive build through the walker's `textCode`, which goes with
  the walker's text mode. Re-check: find references of the option field; after this part there are none.
- **New text-form literals.** Each part 3 removes its own; one left behind fails to compile once the field goes.
- **New build-time `Src()` reads.** Kept as they are (phase A rule); this part only counts them for 5a.
- **Tree and lifetime tests per family.** Each part 3 adds its own fixtures; this part adds the registry coverage
  row (Design).

### Decisions from the umbrella and part 2 that bind this part

- Phase A nodes hold `src` only. This part adds no node field, removes no text scanner and optimises nothing.
- Output byte for byte the same, proven by the part 1 comparison tool after the final rebase.
- The code type stays beside the node, not in it.
- Part 2's plan named this part's work in so many words: "Part 4 deletes `Code` and these fallbacks", "part 4
  deletes [the family option] with the text mode", and the field pin test "Part 4 drops `Code` from it".
- The middle side's cost (bigger `RTCode`, reader fallbacks, walker mode branches) is exactly what this part
  deletes, so this part's head minus its base is the transition cost coming off.
- The repo rule "a removed thing leaves no trace": no comment, alias or test names the option, the text mode or the
  `Code` field afterward.

### Options rejected

- **Keep `Code` as a deprecated field and stop using it.** Nothing stops a new arm from writing it, and the readers
  keep their fallback branch. The type is the guard.
- **Fold the code type into the node and delete `RTCode`.** An empty slot and a not-supported result carry a type
  with no node; a nil node cannot hold it. A typed node surface is part 6's design, not a phase A deletion.
- **Rename `RTCode` or its methods now.** Touches every emitter line for no behaviour; part 6 reshapes the surface
  anyway.
- **Delete `Src()` and `IsEmpty()` too, callers reading `.Node` directly.** Both stay one-line readers with no
  fallback: `IsEmpty` says "empty" by name at hundreds of sites, and `Src` is nil-safe through the node. Only
  `AsNode` goes: once `Code` is gone it returns the field as is.
- **A contract test that limits build-time `Src()` reads to a fixed list.** It guards phase B's work, not this
  part's; 5a owns removing those reads and starts from the list this part counts.
- **Re-measuring the suite builds.** Part 2 showed render changes do not show there (render is about 4% of a build,
  wall time flat within noise on every side); the Go render benchmarks are the instrument.

## Blockers

- **Every part 3 must be merged.** A family still in text mode breaks the moment the option and the text path go.
  Solution: the build order; the first stage re-checks that the option is set on every registry row, the two leaf
  families included (3g's). Not ready → stop and report, never convert another part's family here.
- **Bare walkers switch to nodes.** Text-mode walkers with no options (test helpers, a few production derivation
  helpers) now build nodes in the walker's wrap helpers. Solution: their outputs are read through `Src()` already
  or fail to compile when they read `.Code`; fix each read. A production bare walker that emits would now build a
  node it prints at once: same text. Re-check that none keeps a node past its call (the lifetime rule).
- **The tree check now runs on every `Compile` in the package tests,** including walkers from families whose
  fixtures never ran under it if a part 3 missed some. Solution: that is the point; a failure is a real bug in a
  part 3 conversion (an unlisted child or a print reading moved state), fixed here in its own commit with a test,
  per the repo rule.
- **The comparison tool and the benchmark share a machine.** Same handling as part 2: interleaved rounds, the
  machine recorded, nothing else heavy running.

No other blocker found. Checked: no package outside `typefunctions` uses `RTCode`; the disk cache, the entry graph
and the JSON composite cache hold text only; no marker API change (no paired `getRunTypeId` tests); the visitor
rule is untouched (no kind switch changes); no docs page describes the internal code form.

## Design

### End state

- **`RTCode` is `{Type, Node}`.** No `Code`. On 64-bit it shrinks from 40 bytes to 24 (a string header is 16 bytes,
  a pointer 8), smaller than the 32 it was before part 2.
- **Two readers, no fallback:** `IsEmpty()` is "no node", `Src()` prints the node (`""` for nil). `AsNode()` is
  gone; the builder and the tree hook read the field.
- **No family option for the code form.** `FamilyOptions` loses the field; no family sets it; no helper anywhere
  branches on it.
- **One walker mode.** The frame pop always keeps the last non-empty result as a node; `Compile` always prints it
  into `Walker.Code` and drops it (the lifetime rule, unchanged); `wrapCode` always uses `wrapped` (a plain function now, no
  walker); `textCode` is gone, its callers use `textExpr`, `textBlock` or `textStatements`; empty and
  not-supported results are `RTCode{Type: …}`.
- **No printing wrapper.** Every shared helper has one form, the node form; the one-line string wrappers the part 3
  PRs left for not-yet-converted callers are gone, and so are text-wrapping child callbacks. The format interface's
  string methods are not shared-helper wrappers and stay (Context).
- **The factory level stays text** (coordinator's decision, 2026-12-20): `WrapClosure`, the cfn override redirect,
  the typed delegate, the always-throw factory and `EmitDependencyCall`'s leaf string are unchanged by this part.
- **Every emitter returns nodes**, the two leaf families included (3g's). "Raw text" here means a `Code` string in an
  `RTCode`; the compiler now refuses it. Leaf text inside a text node, a printed child pasted at build time (the
  phase A reads above) and text context items stay: they are phase B's.
- **Comments** that name the two forms, "node mode", "text mode" or the option are rewritten to say what the code
  does now (the walker's result field, `printResult`, the tree hook, the node type, the family options type).

### Stages (commits; each leaves the tree green and the output unchanged)

1. **Spec check.** Re-check every fact in Context on the merged main: each registry family's option, the mode
   branches outside the walker, the text-form literals, the bare walkers, the count of build-time `Src()` reads.
   Fold differences into this todo's Context.
2. **Stragglers.** Any test emitter still returning `Code` returns a node (`lyingNoopEmitter`, the `wrapAsCtxFn`
   test inputs). The option is set on every family. Every call site of a printing wrapper moves to the node form;
   then the wrappers and text-wrapping callbacks are deleted. Shipped: `brandValue` (parse's object entries and
   optional writes now list the cast node) and `classDeserializeExpr`; each node form took the plain name. The
   scriptc class root builds its structural child and `return des(v);` as nodes, with no text cut (5a1's item 8).
3. **One walker mode.** Delete the option and every branch on it, in the walker and in shared helpers. Every
   `Compile` builds and prints a tree, so the tree check runs on every walker the package tests build. The
   lifetime test gains the registry coverage row (Tests).
4. **No `Code`.** Delete the field, the reader fallbacks and `AsNode`; the field pin test lists `Type` and `Node`;
   the node unit tests drop the text form. Rewrite the comments.
5. **Proof.** The comparison tool after the final rebase (full run, every emit mode and target); the transition
   measurement (below); the PR description carries both.

### Proving the transition cost is gone

Part 2's transition cost was the middle side: `RTCode` with three fields, readers with a fallback branch, walker
branches on the option. This part deletes exactly those, so:

- **By construction, deterministic:** `RTCode` is 24 bytes, not 40 (re-check: `unsafe.Sizeof(RTCode{})` in a
  scratch test, before and after); `IsEmpty` is one nil check; no walker path reads the option (no references to
  it). The field pin test holds the shape.
- **Measured,** with part 2's harness and protocol, two sides: base = main at this PR's branch point (every family
  on nodes, the dual form still there), head = the PR tip. Build the resolver test binary for each side into a
  scratch dir; 10 interleaved rounds of `BenchmarkRender` (`all` and `validate`) and `BenchmarkRenderParallel`
  with `-test.benchmem -test.count=1`; compare with `go run golang.org/x/perf/cmd/benchstat@latest base.txt
  head.txt`. Report `validate-ms/op`, `families-ms/op`, time/op, B/op and allocs/op with ± and p-values, the
  machine (CPU, `nproc`, Go version, load before and after).
- **Reading, written into the PR and the umbrella:** side by side with part 2's middle minus base (validate
  +0.043 ms, +4.8%, p = 0.143; allocations flat). Expected: allocations and B/op flat (an `RTCode` is a value,
  never allocated on its own: the builder and print closures hold nodes), time flat or slightly down. Part 2 could
  not resolve the cost at p < 0.05, so this run may not resolve its removal either: say so plainly rather than
  claim a gain. The deterministic facts above are the proof; the benchmark shows nothing got worse. No threshold
  (the owner's standing rule for these numbers).

### Result (2026-12-21)

Intel Xeon @ 2.30 GHz, 4 vCPU, go1.26.8, load 0.47 before and 1.20 after. Base 3c49f7e, head the PR tip.
`unsafe.Sizeof(RTCode{})`: 40 bytes on the base, 24 on the head. `Src` and `IsEmpty` both inline again.

| Metric | Part 2 middle minus base | Part 4 head minus base |
| --- | --- | --- |
| `validate-ms/op` | +0.043 ms, +4.8% (p = 0.143) | 0.837 to 0.822 ms, -1.77% (p = 0.043) |
| `families-ms/op` | not measured | 16.11 to 16.16 ms, flat (p = 0.869) |
| time/op (`Render/all`, `validate`, `RenderParallel`) | flat | flat (p ≥ 0.684) |
| B/op | flat | -0.77% to -0.80% (p < 0.001) |
| allocs/op | flat | -0.30% (p < 0.001) |
| `peak-live-B/op` | not significant | not significant (±31% to ±62%) |

Validate render is down about as much as part 2 saw it go up, just under p = 0.05; time per op over all families
does not move. Memory per render goes down a little, and that change is significant.

### On merge

- The umbrella's speed trial findings get one line: the transition cost removed in part 4, with this run's numbers
  and the date. Part 4 is ticked `done (#PR)`, this todo moves to `docs/done/feature-generated-code-ast/` with
  `final-size`.

## Tests

- **Field pin** (Go, existing): `RTCode` fields are exactly `Type`, `Node`. Its reason (no per-site throw message)
  still holds; the comment drops any word about the text form.
- **Node unit tests** (Go, existing): the reader test covers the node form and the empty form only; `IsEmpty` does
  not print (existing).
- **Lifetime coverage row** (Go, new): fails when a family in the registry has no row in the lifetime test table
  (3h's, one row per family), naming the family. So a family added later is covered or the test says which is
  missing (the coverage-row spirit of the repo's visitor rule). Seen failing on purpose: drop one family's row.
  Shipped as `TestCodeNodes_LifetimeRowsCoverEveryFamily`, seen failing with `jsonSchema` dropped.
- **Tree check everywhere** (Go, existing hook): now runs on every `Compile` the package tests make. A failure is a
  part 3 bug, fixed here with its own test; none showed. `TestCompile_OptionlessWalkerReachesTheTreeHook` pins it
  with a zero `ValidateEmitter`, which sets no option; seen failing on the base with an emitter that set none.
- **Lost frames**: the lost-frame check, run for all 26 registry keys over the package tests, drops only in the
  families left out of `lostFrameFamilies`, all of known kinds (validate's phase A reads, scriptc classes with
  their own serializer, parse's unwritten index loop signatures). The list stays.
- **Scriptc class root** (Go, `TestTypedWire_ScriptcRegisteredClassRootReturnsTheInstance`): the parse and restore
  roots of a class without serialize run the lost-frame check for `parseClone` and `restoreFromJsonClone`, with a
  bigint member so the structural decode holds a child; both seen failing with the old text cut. A class with its
  own serialize returns `des(v)` alone. These are the root pins 5a1 had planned; the nested pins were already in the
  lifetime test.
- `wrapAsCtxFn` tests, the lying noop test and every test that read `.Code` from an emit result read `Src()` or
  build a text node.
- Every `typefunctions` and resolver Go test passes (`go -C ts-go-runtypes test ./pkg/... ./cmd/...`); the JS suites
  pass on a bootstrapped host (`pnpm test`): output unchanged, no assertion moves.
- The part 1 comparison tool, full run after the final rebase: `SAME`, every emit mode and target, warm equal to
  cold. Summary pasted in the PR description.
- No marker API change, so no paired `getRunTypeId` tests. Run the add-diagnostic checklist before editing
  `typefunctions/` (emit arms change shape, not behaviour).

## Docs

None, because generated output and every user-facing behaviour stay the same, and no page or agent doc describes
the internal code form.

## Fuzzing

None new: output is byte-identical and the comparison tool is the oracle. The generated-code oracle (`GC-GUARD`) and
fuzz lanes run unchanged.

## Out of scope

- Build-time reads of a child's print, statement join helpers (`missingFullStop`, `fullStopCode`, `endStatementCode`,
  `joinStatementCodes`), noop detection in `Finalize`: part 5a.
- Context items and ctx fn calls as nodes, the hoist's text body, `CreateFnInContext` taking a string, the parse
  path pass on `Walker.Code`: part 5b.
- `liveIn` and the reference scans on the printed body: part 5c.
- `Walker.Code` as a string body: it stays the printed text until phase B stops reading it.
- A typed node surface, the code type inside the node, renaming `RTCode`: part 6.
- `tsMark` and the other TypeScript text tools: part 8.
- The factory level as nodes (`WrapClosure`, the cfn override redirect, the typed delegate, the always-throw
  factory, `EmitDependencyCall`'s leaf string): stays text through phase A (coordinator's decision, 2026-12-20); no
  umbrella part names it yet, the umbrella's phase B list decides.
- The format interface returning nodes for every format, so its string methods can go: 5c.
- `jsonSchema` and `classSerializerReg`: converted in 3g.
- Making kept prints smaller (part 2's two options): not planned to a part; the owner picks after phase B.

## Limits

- The tree check still cannot see a child printed at build time and pasted into a parent's text unlisted. Those
  pastes are the phase A reads 5a removes; until then a tree walk does not reach inside them.
- Context functions stay text, so a tree walk does not reach hoisted bodies until 5b.
- The transition measurement may not resolve below the benchmark's noise (part 2's did not); the size and branch
  facts are the proof.

## Done when

- `RTCode` has exactly `Type` and `Node`; `AsNode` and every reader fallback are gone; `IsEmpty` is a nil check.
- No printing wrapper of a shared helper is left (each part 3 PR's list checked off) and no text-wrapping callback.
- No family option, walker branch or shared helper branch chooses between text and nodes; no comment, test or doc
  outside `docs/done/` and `CHANGELOG.md` names the removed option or text mode.
- Every registry family returns nodes, `jsonSchema` and `classSerializerReg` included (converted by 3g, confirmed
  here).

- The tree check runs on every `Compile` in the package tests; the lifetime test watches every registry family and
  its coverage row was seen failing with a family left out.
- The comparison tool, full run after the final rebase, says `SAME`; its summary is in the PR description; all Go
  and JS tests pass.
- The PR description holds the transition measurement (protocol, machine, benchstat table) beside part 2's middle
  minus base, with the `RTCode` size before and after; the umbrella's findings carry the one-line result; part 4 is
  ticked and this todo is in `docs/done/`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
