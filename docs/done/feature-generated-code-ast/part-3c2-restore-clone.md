---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-20
---

# Generated code as nodes, part 3c2: restoreFromJsonClone returns nodes, plain walk and typed restore walk

## Size

`complex`: one PR in one area (`cachegen/typefunctions`), about 60 `RTCode` literals over the plain restore clone
emitter and the restore half of the typed-wire files (about 900 lines read, part 2's validate was about 70). No new
abstraction: it reuses part 2's builder, 3b's exit print and leak check, 3e3's prologue-plus-expression value and the
node-aware child primitive. It sits at the top of `complex` because one family option switches both walks at once and
several of its helpers stay shared with a family still on text (compact restore) until 3d.

Final: `complex`, as planned. Both walks converted in one PR, eleven caller-less string forms deleted, four small
helpers, a lifetime row, a depth test and an output pin added.

## Status

Part 3c2 of the `feature-generated-code-ast` umbrella (phase A). It holds the restore clone plain walk and the
typed restore walk in one PR (the owner's balance decision, 2026-12-20: "merge small, split big"; the typed restore
walk was planned as its own piece first).

Coordinator's build order: 3h → 3a → 3g → 3b → 3f → 3c1 → 3e1 → 3e2 → 3e3 → **3c2** → 3d → 4. This part waits for
every earlier part in that list, and mostly for:

- **3b**: the keyed restore arms (`RestoreFromJsonEmitter`), the flat union restore helpers in `union_flat.go`
  (union decode, paired decode, merged prop restore), `wrapRestoreWithClassSerializer` and the dependency path
  wrapper, all with node forms; 3b's "form for this walker" exit print and its test-only text-mode leak check.
- **3f** (or 3c1): the node-aware child primitive beside `safeChildExpr`.
- **3e1**: the reads in `safeChildExpr` and in the loose fallback moved to the `RTCode` reader methods.
- **3e3**: the shared typed builders (tuple build with its optional and rest slots, compact object build, index
  loop, loose fallback) take and return the prologue-plus-expression value, with printing wrappers for the restore
  side.
- **3h**: the node type in its own package and the lifetime test as a table. Re-read every helper name below after
  3h: it renamed what it moved.

Must not run beside 3b, 3c1, 3d, 3e1, 3e3 or 3f (same files: `union_flat.go`, `json_prepare_clone.go`,
`typed_wire*.go`, `class_serializer.go`). 3d comes right after and consumes what this part builds.

## Todo check (2026-12-21, 14d3bf9..8d4b274)

Four commits since the plan, all closing 3e3 (#880). Same scope, size and decisions; what changes in the build:

- 3e3's shape is as assumed: `wireRead{prologue *codenode.Node, value RTCode}`, `codeBuilder.writeRead`, the four
  typed builders' Code forms, `brandValueCode`, `typedClassResultCode`, generic `withMergedView`.
- Counts: `json_restore_clone.go` 21 `RTCode{` literals and 3 `.Code` reads; `typed_wire.go` 38 literals (restore
  and parse) and no `.Code` read (3e1 moved them); `typed_wire_union.go` 8 literals, 3 `.Code` reads, all in
  `restoreArmReturn`; `typed_wire_compact.go` 2.
- The probe re-run: today's output is the two lines in Problem. Forcing node mode on rjs alone turns the plain body
  into `const r0 = {d:v.d}`; typedInput already stays right (3e1 moved `safeChildExpr`'s reads).
- `addFullStop` (the string full stop) has callers only in this part's files, so it goes here (C16).
- The string arm type `unionObjectArm` serves only `emitUnionRestore`; it goes with it.
- `emitTypedCompactObjectBuild`'s only caller is the typed compact restore (C19 gives it to this part), so it goes
  here, not in 3d.
- The lost-frame check: with rj added, the scriptc class with its own serializer drops its structural body, and rjs
  shares that class wrap. So rjs is tried in it locally and the exact drops are named.

## What shipped

Built as designed. Outcomes the design left open:

- **Lost-frame check**: rjs stays out of `lostFrameFamilies`, beside prepareForJsonClone. A local run with rjs added
  over the whole Go test tree (1682 rjs compiles, 11630 frames) found one drop: under scriptc, a class with its own
  serializer compiles its structural restore, then returns `__rtcs_acc.des(p6)` (4 frames, lifetime row's scriptc
  root). The other expected drops (scriptc root text join, a trim that changes text, the index loop's unwritten
  catch-all) did not show up. The depth test adds rjs for its own shapes, which hold no such class.
- **Typed array, Map and Set** list the slot value's node (`writeRead`), not text: a hoisted call is a walker frame,
  as in Options rejected.
- **New helpers**: `textBlock` (a return block mion wrote whole), `safeChildRead` (the restore callback for the
  shared typed builders), `arrayRestoreBlock` (the tuple and compact `if (Array.isArray(v)) {…return …;}` shell),
  `restoreArmReturnCode`.
- **Deleted**: 3e3's `emitTypedWireTupleBuild`, `emitTypedWireIndexLoop`, `emitTypedWireLooseFallback`,
  `typedClassResult`, `textWireChild`, `emitTypedCompactObjectBuild`; 3b's `emitUnionRestore`, `unionObjectArm`,
  `emitMergedPropRestore`; `restoreArmReturn`, `addFullStop`. Other todos now name the node forms.
- **Kept**: `restoreChildToLocal` as a printing wrapper and the exit prints, for cjr (3d); `safeChildExpr`, for cj
  (3d); `brandValue`, for part 4; `classDeserializeExpr`, called by parse.
- **Lifetime row**: its dump is the clone dump plus an optional `toString` slot, without the bare index signature
  member (no typed restore reads one, so the root went unsupported). A variant's new `ctxWants` are looked for in the
  context items: the typed walks hoist their children there.
- **Depth test**: `{arr: {date?: Date, big}[]}` and the full root on the plain walk, the registry class through the
  loose fallback, a discriminated object union on scriptc typed input. A typed `{arr: …[]}` was dropped: its
  children hoist into context functions, so its tree is 3 deep and proves nothing.
- **Seen failing on purpose**: the plain pin with a `.Code` read in `restoreChildRead`; the typed pin with
  `safeChildCode`'s empty test on `.Code`; the leak check without the array restore's exit print; the depth test
  with `restoreArmReturnCode` pasting the member's text.

## Problem

`restoreFromJsonClone` (tag `rjs`, `RestoreFromJsonCloneEmitter`) decodes the keyed JSON wire by rebuilding each
object from its declared shape, so undeclared keys go. It has two walks in one family:

- the **plain walk** (`json_restore_clone.go`): object rebuild into a fresh `r0`, array, tuple, Map / Set, index
  signature rebuild loop, union restore; every leaf and member kind goes to restoreFromJsonMutate's arms;
- the **typed restore walk** (`{typedInput: true}`, the restore half of `typed_wire.go`, `typed_wire_union.go`,
  `typed_wire_compact.go`): reads `W_<id>` and returns a fresh `T_<id>` without touching the input.

Both still return finished strings. This part makes both return nodes, output byte for byte the same, proven by
the part 1 comparison tool. Today's output, for reference (re-check with a probe walker, see Context):

```js
// rjs of {d: Date}, plain
if (<object guard>) {let p0 = v.d;p0 = typeof p0 === 'string' ? new Date(p0) : p0;const r0 = {d:p0};v = r0;} return v
// rjs of {d: Date}, typedInput (context item, then body)
const ctxFn0 = function(v){if (typeof v.d === 'string') return new Date(v.d);throw utl.invalid('string','$.d',…);}
if (<object guard>) {const r0 = {d:ctxFn0(v)};return r0;}throw utl.invalid('object','$',…);
```

## Context

### How the two walks build code today

Checked on main at eff0b4c; re-check against the tip after 3e3.

- **One family option switches both walks.** `typedInput` is a variant of the same family, not a family of its own:
  the walker's dispatch sends a typed node to the typed restore visitor when the variant is on
  (`typedWire: typedWireRestore` in rjs's family options, which also sets `prefixesDepPath`). Turning "returns nodes"
  on for rjs turns it on for both walks. So the two cannot land in separate PRs unless the first moves every read of
  the second onto the reader methods; the owner chose one PR instead.
- **Plain walk.** Each child compiles into a fresh local through the restore-into-a-local helper
  (`restoreChildToLocal`): `let p0 = <accessor>;<child statements>` plus the local's name as the expression, or no
  prologue and the accessor when the child adds nothing. The object rebuild writes three streams in order (the
  required slots' prologues; `const r0 = {<entries>}` with TS-only type and cast spans; the index signature loop; the
  optional slots' presence-guarded writes), then `v = r0;`. Array, tuple and Map / Set copy into a fresh local with
  the child's statements inside the loop. Tuple: one plan per slot built first (local names in slot order), then the
  glue, so `t` and the rest `i` names come after every child.
- **Plain walk leaves** go to `RestoreFromJsonEmitter{}.EmitVisitor` (property, tuple member, index signature,
  literal, bigint, undefined, Date, URL, Temporal, never…), which 3b made node-returning in a node-mode walker.
- **Plain union.** Gated like the clone encoder (an identity-only layout emits nothing), then 3b's union decode with
  rjs's own object arm: the merged-props rebuild into a fresh `r0` (closed, or open with a raw key copy loop when a
  member has an index signature), each merged prop through 3b's merged prop restore.
- **Class.** A registered or registry class wraps the object rebuild in 3b's class restore wrap.
- **Typed restore walk children are shallow.** Every child goes through `safeChildExpr` (a `CompileChild` with an
  expression expected). A child that returns statements or a block is hoisted by the walker into a context function,
  so the slot gets `ctxFn0(v)`; a dependency call (typed, wrapped in the path `try`) is hoisted the same way; an empty
  child gives the accessor. So the expression in a typed restore slot is always the accessor, `undefined`, or a
  hoisted call: never a tree. Re-check: the typed tuple test expects `[el0,ctxFn0(v,el1)]`, the mixed record test
  `{a:ctxFn0(v)}`.
- **Where the typed restore walk does nest a child** (the only places a node must be listed):
  1. the union object arms: each member runs inline (`inlineFrame`) through the typed restore visitor, and the arm
     turns its result into "return the member" (`restoreArmReturn`: a block as is, an expression as `return …;`,
     statements plus a full stop and `return <view>;`);
  2. the loose fallback: when the typed form cannot be written, the plain walk (rjs plain union, plain object rebuild
     inside the class wrap, or compact's object restore for cjr) renders over an `any` local `u0`, and the result
     becomes `let u0: any = v;<plain code>return u0;`;
  3. the shared builders' prologues (tuple build, compact object build, index loop), which after 3e3 are nodes. For
     the restore side they hold only text, since its callbacks return no prologue, but they are nodes and must be
     listed, not printed and pasted.
- **Everything else in the typed restore half is leaf text**: guards, `throwInvalidAt`, TS spans (`tsAnn`), the
  bigint regex context item, `brandValue` casts around the expression, `bindWireLocal` casts, the dead-binding checks
  (`strings.Contains(expr, elVar)` on the Set and array paths, `bindArmPayload` / `bindBarePayload` on arm text that
  holds only `return <expr>;`).
- **Counts** (main at eff0b4c): `json_restore_clone.go` 21 `RTCode{` literals, 3 reads of a child's `.Code`, plus
  three string-returning helpers (`restoreChildToLocal`, the index rebuild loop, the merged props writer). Restore half
  of `typed_wire.go` about 31 literals and 1 `.Code` read (loose fallback, moved by 3e1); `typed_wire_union.go`
  restore arms about 5 literals and 3 `.Code` reads (`restoreArmReturn`); `typed_wire_compact.go` 2 literals.
  `typed_wire_test.go` reads `.Code` of a typed restore result twice (kind coverage message, undefined test).

### Who else calls this code

Re-check by searching the package for each function's callers.

- **Compact restore (cjr, `json_compact_restore.go`, part 3d) calls the plain helpers directly**, in a walker still
  in text mode until 3d: the restore-into-a-local helper, the object rebuild, the array, tuple and Map / Set
  restores, and the union restore with its own layout. It also reaches the typed restore visitor through the walker
  (cjr has the same `typedWire: typedWireRestore`), and its typed compact paths (`emitTypedCompactObjectRestore`, the
  compact branch of the class fallback) are reached only from a cjr walker.
- **The typed restore walk calls the plain walk** inside its loose fallback (rjs plain union, plain object rebuild,
  class wrap).
- **3b's string-form wrappers this part was their last caller of**: the union decode that takes string object arms,
  and the string form of the merged prop restore. rj itself already calls the node forms (3b).
- No other family calls `RestoreFromJsonCloneEmitter{}` or its arms.

### Decisions that bind this part

From the umbrella, part 2 and the coordinator (2026-12-20):

- A node is its own text plus its listed children; every decision (local names, context items, diagnostics,
  branches) runs at build time, in today's order; the print only joins. Phase A: `src` only, no node field, no text
  scanner removed. Context items stay text: a hoisted body prints when hoisted.
- A text read on a child prints it at build time (kept print) and decides there; when the read changes the text
  (a trim that trims something), the changed text joins as finished text (part 2's precedent).
- **Shared helpers (C2):** a shared string helper converts with the first part whose walk reaches it; the old string
  form stays as a one-line printing wrapper for families not yet converted; never edit a sibling family's call
  sites ahead of its own part; part 4 deletes the wrappers. **Exception (3b's case):** a shared entry point that
  returns `RTCode` and is called directly by a text-mode family prints its node at exit when the calling walker is in
  text mode, through 3b's one helper; a test-only check fails if a node reaches a text-mode walker. No other
  mode-following builders.
- **Reads (C5):** every `.Code` read this part's walks can reach moves to `Src()` / `IsEmpty()`; no package-wide
  sweep.
- **Typed walks (C6):** 3e3 converted the shared typed builders with `wireRead` (prologue node plus `RTCode`
  value); this part and 3d reuse it.
- **Statement joins (C3):** the node forms of `addFullStop` / `joinStatements` / `endStatement` come from 3a, the
  trim step from 3b (both in `codenode.go`); reuse them.
- **Lifetime test (C4):** 3h made it a table; this part adds rjs rows.
- **C7:** the factory level (closure wrap, typed delegate, `EmitDependencyCall`'s string) stays text.
- **C10:** run the comparison tool after the final rebase.

### The silent wrong output, measured

Throwaway probe (deleted) on main at eff0b4c: an rjs walker over `{d: Date}`, all inlined, with the walker's
"returns nodes" option forced on and nothing else converted.

- typedInput: the body becomes `{const r0 = {d:v.d};return r0;}` instead of `{d:ctxFn0(v)}`, and no context
  function is written. The Date string is never turned into a Date, with no error. Cause: the hoisted call is a node,
  `safeChildExpr` read `.Code` (`""`), took the child as identity and returned the accessor. 3e1 moves that read;
  this part's test pins it for restore.
- Plain: unchanged on main only because the rj leaf arms are still text. After 3b they are nodes, and the
  restore-into-a-local helper's `.Code` read would turn `let p0 = v.d;p0 = …new Date(p0)…;const r0 = {d:p0}` into
  `const r0 = {d:v.d}` the same way.
- Re-check: a test walker as in `typed_wire_test.go` (`newTypedWireTestWalker`, family `rjs`, `InlineAllInternal`),
  set the option on the walker, `Compile`, print `ContextLines()` and the body for both variants.

### Options rejected

- **Two PRs (plain walk first, typed restore after).** The owner's balance decision folds them; also the option flip
  switches both walks, so the first PR would have to move the typed walk's reads anyway.
- **A mode-following builder for the plain helpers cjr calls.** C2 allows one mechanism: the exit print. The
  helpers build nodes always; only their exits print for a text-mode caller.
- **Renaming the `RTCode` helpers cjr calls (node form plus old-name wrapper).** They keep their signature, so the
  exit print is the C2 shape for them; a rename would touch nothing but add names part 4 deletes again.
- **Editing cjr's call sites now** (to skip the exit prints or the restore-into-a-local wrapper): 3d's work.
- **The value of a typed slot as text.** 3e3 made `wireRead.value` an `RTCode`: a dependency's context function call
  is a walker frame, so its text would lose it. Restore values from `safeChildCode` keep its node, as the shared
  index loop already does; `textExpr` only for text mion writes (accessor, `undefined`).
- **Keeping the typed walk on text inside a node-mode walker** (reads only): the typed union arms and the loose
  fallback would paste children's text, the flat tree the umbrella forbids, and 3d would inherit it.

## Blockers

- **Earlier parts must be in.** 3b (rj arms, union decode, class restore wrap, dependency path wrapper, exit print,
  leak check), 3f / 3c1 (node-aware child primitive), 3e1 (reads in `safeChildExpr` and the loose fallback), 3e3
  (`wireRead`, builder node forms, restore printing wrappers). Solution: first stage checks each is on the base and
  in the shape assumed here. One missing or reshaped is a related finding: do the missing piece here, own commit and
  test, named in the PR, per the convention. If 3e3 named or shaped the pair differently, use its shape.
- **cjr calls the plain helpers in text mode** (until 3d). A converted helper returning a node to cjr would be read
  as empty: silent drop. Solution, by helper shape:
  - `RTCode`-returning helpers cjr calls (object rebuild, array, tuple, Map / Set restores, union restore with a
    layout): convert in place; at each exit, 3b's "form for this walker" (a no-op in node mode, a print in text
    mode). Internal calls (the rjs visitor, the typed loose fallback) get the node, since rjs is in node mode.
  - The restore-into-a-local helper returns a tuple of strings: it gets a node form returning `(wireRead, ok)` (a
    prologue node and the local's name), and its old name and signature stay as a one-line printing wrapper for cjr.
    3d moves cjr to the node form.
  - The typed restore visitor, reached from a cjr walker through dispatch: the walker's typed restore dispatch arm
    applies the exit print. The visitor itself, called again inside the union arms, returns the node.
  - The leak check (3b) runs on every cjr test in the package and fails on any exit missed. See it fail once on
    purpose: drop one exit print, run the compact restore tests, restore it.
- **Children may arrive in either form.** In a cjr text-mode walker the converted code gets text children (cjr's own
  arms, `CompileChild`, 3b's exits printing in text mode); in rjs, nodes. Solution: read every child only through
  `Src()` / `IsEmpty()` / `AsNode()` or the builder; never test `.Node` or `.Code` directly.
- **3b's string-arm union decode and string merged prop restore lose their last caller.** Solution: once rjs calls
  the node forms, delete both wrappers in this PR (a removed thing leaves no trace). Re-check with a search that
  nothing else calls them; if something does, keep the wrapper for part 4.
- **The restore side's printing wrappers from 3e3** (tuple build, compact object build, index loop, restore
  fallback). Solution: move the restore call sites to the node forms and delete those wrappers here, as 3e3 planned.
  cjr's typed paths call them only through the visitor, which this part converts, so none is left.
- **Text reads kept in phase A** (5a / 5b remove them). Each prints at build time and decides there:
  - the trim of a child's statements (`strings.TrimSpace`) in the restore-into-a-local helper, the array restore and
    each tuple slot: 3b's trim step (child kept when nothing trims, a text node of the trimmed print otherwise);
  - the full stop after a child (`addFullStop`): the node twin;
  - "child adds nothing" (`code == ""` after the trim): `IsEmpty()` is not enough, a child of only spaces trims to
    empty; decide on the trimmed print, as today;
  - the tuple's `anyWork` and the Set shortcut (`itemPrologue == ""`): `prologue == nil` / the trimmed-empty
    decision above;
  - the merged prop write (`propCode == ""`): on 3b's result through its reader;
  - typed restore: `expr == elemVar` / `itemExpr == itemVar` (on `value.Src()`, as 3e3's parse side), the
    dead-binding `strings.Contains` on the prologue's and value's prints, `brandValueCode`'s `plainPath` test;
  - `restoreArmReturn`'s statements case: full stop twin on the member node, then `return <view>;` as text.
- **Local name order.** Names allocated after children must stay where they are: the plain array's `a` / `i` after
  the child; Map's `ok` / `m` after both entries; the tuple's `t` and rest `i` after every slot; the object's `k`
  after the required and optional slots; the typed array's `a` / `i`, Map's `m`, Set's `s` after their child; the
  merged props' `p` per prop before its restore. Solution: build in today's order; only the final glue moves into
  print functions. The comparison tool catches a reorder.
- **Streams glued later.** The object rebuild collects three streams (required prologues, entries, optional writes)
  while walking slots, then glues them around `const r0`; the tuple collects slot plans first. Solution: one builder
  per stream that holds children (required prologues, optional writes, the tuple's slot writes), entries as plain
  text (a local's name or an accessor plus TS spans, never a child), and an outer builder listing each inner node.
  An empty stream is no node. The typed object restore has the same shape (required binds, entries, the index loop
  node, optional writes): the entries are the slots' `RTCode` values, joined with `joinedCodes` as 3e3's build.
- **`withMergedView` returns a value.** 3e3 made it generic over the result; the typed object arms return a node
  through it.
- **A node listed twice.** Each child is written once per branch today (union arms exclusive, index arms one each).
  Keep it so; the tree check's re-run catches a slip.
- **Parse path placeholders** in typed restore text (`throwInvalidAt`, `unionIndexThrow`) sit in text pieces;
  `Compile` resolves them on the printed body as today.
- **`typefunctions` moves daily.** Short PR, rebase often, comparison tool on the final tip.

Checked and not blocking: the disk cache and the JSON composite cache hold rendered text; `Finalize`, `IsNoopType`
and `EmitDependencyCall` build no node (`Finalize` reads the printed body); the kind visitors stay one switch (only
return shapes change; the kind coverage test still fails on a missing kind); no marker API change; no docs page.

## Design

### End state of this part

- **Family option.** rjs sets "returns nodes"; `prefixesDepPath` and the typed restore walk stay. Both walks are in
  node mode.
- **Plain walk** (`json_restore_clone.go`), every arm that embeds a child builds with part 2's builder:
  - restore-into-a-local: node form returns `(wireRead, ok)`: prologue = `let <p> = <accessor>;` text, the trimmed
    child, its full stop; nil prologue and the accessor when the child adds nothing. Old name: printing wrapper for
    cjr;
  - object rebuild: guard text, required prologues (listed), `const r0…{entries}…;` text, index loop node, optional
    writes (each `if (present) {` + prologue node + `r.x = <brand(expr)>;}`), `v = r0;}`; exit print;
  - index signature rebuild loop: a node (only rjs calls it), each arm listing its prologue node;
  - array, Map / Set (the Set shortcut stays a text leaf), tuple (slot writes list each slot's trimmed child with its
    full stop); exit print on each;
  - union: the identity gates as today, then 3b's node-form union decode with rjs's node object arms (closed and
    open merged-props rebuild, the merged props writer on 3b's node-form merged prop restore); exit print;
  - class: 3b's class restore wrap with the node from the object rebuild;
  - leaves: `RestoreFromJsonEmitter{}.EmitVisitor` as 3b left it.
- **Typed restore walk** (restore half of `typed_wire.go`, `typed_wire_union.go`, `typed_wire_compact.go`):
  - leaf arms (bigint, bigint literal, Date, URL, Temporal, registered class with its own serializer, empty and
    not-supported) return text nodes; `undefined` a text node of type `E`;
  - children through the node-aware child primitive; its result's print is the slot expression (a hoisted call, the
    accessor or `undefined`, never a tree; Context), so no restore caller of `safeChildExpr` is left in these files;
  - object restore (keyed): a builder: guard, required binds text, `const r0 = {…}` text, the index loop's node,
    optional writes text (expression only), `return …;}` and the throw;
  - array and Map / Set: text nodes (no child node in them, only expression text);
  - tuple and compact object restore: the builder's prologue node listed inside their `if (Array.isArray(v)) {…
    return …;}` text; restore callbacks return `wireRead` with a nil prologue;
  - union arms: atomic arms are text; object arms list each member's inline restore node through a node form of
    `restoreArmReturn`, under the generic `withMergedView`; the pair and bare blocks are builders;
  - loose fallback: the restore fallback builds on 3e3's node-form loose fallback: nil prologue → empty statements;
    else prologue node then `return <u>;` (`RB`). The plain code it embeds comes back as a node (rjs is node mode),
    or as text in a cjr walker (`AsNode`).
  - the walker's typed restore dispatch arm applies the exit print (cjr).
- **Deleted here:** 3e3's restore-side printing wrappers; 3b's string-arm union decode and string merged prop
  restore once caller-less. **Kept for 3d:** the restore-into-a-local wrapper and the exit prints cjr needs.
- **Tests that read `.Code`** of a typed restore result read `Src()` / `IsEmpty()`.

```go
// plain array restore, after: names decided now, in today's order; the print only joins
elemVar := ctx.NextLocalVar("el")
child := compileChildAt(ctx, rt.Child, elemVar) // CompileChild with the accessor set
if child.Type == CodeNS { return RTCode{Type: CodeNS} }
stmts := trimmed(child)                         // 3b's trim step: text read at build time
if stmts.IsEmpty() { return RTCode{Type: CodeS} }
arrVar, idxVar := ctx.NextLocalVar("a"), ctx.NextLocalVar("i")
var b codeBuilder
b.text("if (Array.isArray(", v, ")) {const ", arrVar, tsAnn, " = new Array(", v, ".length);for (let ", idxVar, …, "let ", elemVar, " = ", v, "[", idxVar, "];")
b.code(withFullStop(stmts))                     // addFullStop twin
b.text(arrVar, "[", idxVar, "] = ", elemVar, ";}", v, " = ", arrVar, ";}")
return formForWalker(ctx, b.done(CodeS))        // prints only in a text-mode (cjr) walker
```

### Stages (commits; each leaves the tree green and the output unchanged)

1. Check the base: 3b, 3e1, 3e3, 3f / 3c1 pieces present in the assumed shape; re-count literals and `.Code` reads;
   re-derive the caller list. Fix any missing piece as its own commit with its test.
2. Plain helpers to nodes with exit prints and the restore-into-a-local wrapper; rjs still text mode, so every exit
   prints. Quick comparison (`--quick`).
3. Typed restore half to nodes: restore call sites on 3e3's node forms, 3e3's restore wrappers deleted, union arms
   and fallback list their children, the dispatch arm's exit print. Still text mode: quick comparison.
4. rjs "returns nodes" on; 3b's caller-less wrappers deleted; tests that read `.Code` move to the readers.
5. Tests below; simplify-comments pass, own commit; final rebase, full comparison, summary in the PR.

On merge: tick 3c in the umbrella's part list as this part's line (`done (#PR)`), and move this todo to
`docs/done/feature-generated-code-ast/` with `final-size`.

## Tests

Go, `typefunctions`; no marker API change, so no paired `getRunTypeId` tests. Run the add-diagnostic checklist
before editing `typefunctions/` (arms change shape, not behavior).

- **Tree check** (part 2's hooks, already wired): every package test that compiles rjs (json tuple wire, kind rows,
  class rebuild, fixed flip, TS marks, typed wire, noop types…) checks its tree once the option is on.
- **Output pins**, literal expected text so they hold after part 4: rjs of `{d: Date}` plain and typedInput (the two
  lines in Problem, context item included). Seen failing on purpose: make the node-aware child primitive's empty test
  read `.Code`, watch the typedInput pin fail with `{d:v.d}`, restore it.
- **Depth test, new** (the tree check's blind spot: a child printed at build time and pasted unlisted):
  - plain: `{a: {b: Date}[]}` all inlined; the root's tree reaches the Date restore as its own node at depth ≥ the
    nesting (object → array → object → Date), and no node's kept text holds a listed child's text unlisted;
  - typed: a discriminated union of two object members, typedInput, all inlined: the union arm node lists the member
    restore node; and a registry class through the loose fallback: the fallback node lists the plain class wrap.
- **Leak check** (3b's hook): every cjr test in the package passes, so no node reaches cjr's text-mode walker. Seen
  failing once on purpose (drop one exit print).
- **Lifetime rows** (3h's table): rjs in both shapes (walker kept alive; real render path with the graph kept alive).
  Fixture reaching every converted arm: object with required, optional and inherited-name optional slots, index
  signature with a sibling named key, array, tuple with an optional slot and a rest, Map and Set (one Set on the
  shortcut), discriminated union of objects, union needing the pair envelope, merged prop with several candidates,
  union with an index-signature member (open rebuild), registry class, circular member (dependency call and path
  wrapper). Variants: plain and typedInput; fixedTuples off and on; default and scriptc profile with a class
  registration; emit mode `ts`. An unsupported `partial`: an object whose last member is a tuple with a function slot
  (both walks latch not-supported on a tuple slot, so siblings build nodes first); re-check both variants report
  unsupported. A minimum depth per shape.
- **Kind coverage test**: unchanged rows, reads through the readers.
- All Go tests pass; the JS suites pass on a bootstrapped host (`pnpm test`); output is unchanged, so no assertion
  moves.
- **Byte identity:** `pnpm miondevx core output-compare`, full run after the final rebase, `SAME` in every emit mode
  (`code`, `functions`, `both`, `ts`), target and option variant (fixed tuples, scriptc, inline all internal); summary
  in the PR description.

## Docs

None, because generated output and every user-facing behavior stay the same.

## Fuzzing

None new: output is byte-identical and the comparison tool is the oracle. The round-trip, cross-wire and `GC-GUARD`
lanes cover rjs unchanged.

## Out of scope

- cjr and cj (compact): 3d moves cjr's call sites to the node forms, flips its option, and then the exit prints for
  cjr and the restore-into-a-local wrapper lose their caller.
- The union restore helpers, the class restore wrap, the rj arms and the dependency path wrapper themselves: 3b.
  The shared typed builders' node forms: 3e3. The child primitive's node form: 3f / 3c1.
- The prepare clone encoder (pjs): 3c1.
- Deleting the remaining wrappers, the exit print helper, the leak check, the family option and `RTCode.Code`:
  part 4.
- The text reads kept here (trims, full stops, empty-after-trim, dead-binding checks, `plainPath`): 5a / 5b. The
  slot expression as an accessor node: 5a / 5b. Context functions as nodes: 5b.
- Types on these nodes (`tsAnn` spans in the rebuilds and the typed restore): part 7d.

## Limits

- Typed restore children that are containers are hoisted into context functions (text in phase A), so the typed
  restore tree is shallow: only union object arms and the loose fallback nest a child. A walk over the tree does not
  reach hoisted bodies until 5b.
- Until 3d, the shared plain helpers print their node at each exit when called from cjr: one node build and a print
  per call, no output change.
- Where a trim changes a child's text, that subtree joins as finished text (part 2 precedent).

## Done when

- rjs sets "returns nodes"; every arm and helper of both walks that embeds a child returns a node listing it; no
  `.Code` read and no pasted child text is left in `json_restore_clone.go` or the restore half of the typed-wire
  files.
- cjr still works unchanged through exit prints and the one wrapper; the leak check passes across the package and
  was seen failing on purpose.
- 3e3's restore-side wrappers and 3b's caller-less string forms are gone.
- Output pins, depth test and lifetime rows pass; the tree check passes on every rjs compile.
- Go tests and the JS suites pass on a bootstrapped host; `pnpm run lint` and `pnpm run format` clean.
- The full comparison run after the final rebase shows `SAME`, summary in the PR description.
- The umbrella's line reads `done (#PR)` and this todo is in `docs/done/feature-generated-code-ast/` with
  `final-size`.
- The simplify-comments pass ran on every touched source file, committed on its own (no page touched, so no
  simplify-docs pass).
