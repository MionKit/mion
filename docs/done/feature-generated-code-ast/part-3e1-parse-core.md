---
type: chore
spec: full-plan
size: complex
status: done
created: 2026-12-20
final-size: complex
---

# Generated code as nodes, part 3e1: parse core returns nodes, node mode on for parse

## Size

`complex`: one PR in one area (`cachegen/typefunctions`), but it turns on the walker's node mode for all 8 parse
families at once, converts parse's main emitter file (about 1,000 lines, 48 code results, 42 reads of a child's
text), moves its calls onto the node forms earlier parts gave the shared helpers (statement join and full stop
from 3a, class serializer helpers and the dependency path wrapper from 3b, the structural format check from 3h), and
moves about 15 reads in four sibling files to the reader methods. Nothing new in kind: part 2
built the node, the builder, the switch and the checks.

## Status

Umbrella part 3e (parse), first of its three pieces: 3e1 here, 3e2 (parse unions), 3e3 (typed-input parse walk).
Seventh in part 3's build order (coordinator's decision, 2026-12-20: 3h -> 3a -> 3g -> 3b -> 3f -> 3c1 -> 3e1 ->
3e2 -> 3e3 -> 3c2 -> 3d -> 4, one part at a time). Waits for 3c1 (prepare clone), and through it 3f (`safeChildExpr`'s
node form), 3b (class serializer node forms, the dependency path wrapper through `textCode`), 3g, 3a (statement join
and full stop node forms) and 3h (structural format check node forms, the lifetime test as a table); parts 0, 1 and
2 are done. 3e2 then 3e3 come right after this piece. Byte-identical output, proven by the part 1 comparison tool.

Owner's decision (2026-12-20): node mode is ON in this piece, while union arms (3e2) and typed-walk arms (3e3) still
paste printed child text.

## Problem

Parse is the largest emitter family. Every arm returns a finished string, and each parent pastes its children's
strings into its own. The umbrella moves every family to a tree of nodes, one family per part, with output byte for
byte the same (umbrella "Design decided with the owner"; part 2 proved the shape on validate and the owner said go
on the speed numbers). This piece converts the parse core and switches parse to node mode, so 3e2 and 3e3 only
convert arms inside an already node-mode walker.

## Context

### How parse is built today

Re-checked on main at 439e8e9, paths under `ts-go-runtypes/pkg/cachegen/typefunctions/`.

- **One emitter, 8 families.** `parseClone`, `parseMutate`, `parseCompact` and their strict / union-key variants are
  all `ParseEmitter` (strategy clone, mutate or compact, plus a key-check mode). They share one family options
  method, so the node-mode switch turns on for all 8 together. Re-check: the family registry in `families.go`.
- **The plain walk** (`parse.go`): `EmitVisitor` is one switch on the kind. Leaf arms (string, boolean, null,
  undefined, number per number mode, bigint, Date, URL, temporals, literal, enum, template literal, object) write a
  check plus, for converted values, a rebind of `v`. Collection arms (keyed object, compact object, index signature
  loop, class with serializer, array, tuple and its slots, Set, Map) get each child through a child compiler that
  allocates a local (`el0`), points the walker's accessor at it, and calls `CompileChild` with statements expected.
  The parent writes `let el0 = <accessor>;`, the child's statements with a full stop added, then stores `el0`.
  An empty child result means "nothing to do", and the parent writes a plain copy instead.
- **Post constraints** (format, contains, patternProperties, propertyNames) are appended after a statement base by
  the family's `EmitConstraints`, each glued after a full stop. Union members reuse the same function.
- **The union group's base walk.** A union whose members share a wire shape is parsed once through a base-only
  emitter (`ParseEmitter` with `baseOnly`; its child compiler inlines constrained children through the same
  `EmitVisitor`). It lives in `parse_union_group.go` but runs the parse core's arms; it builds no text of its own
  besides calling the visitor, so it returns nodes as soon as the core does.
- **The typed-input walk** (`{typedInput: true}` variants, `typed_wire*.go`) never goes through `CompileChild` for
  inlined children: they run inside an inline frame and return a `(prologue, expr)` string pair. It calls into the
  core in four ways: the four atomic arms (number, literal, enum, template literal), the post-constraint checks
  (strings), the loose fallback (a subtree rendered as the plain variant over an `any` local, through the plain
  object, union and class arms), and dependency children through the clone family's child-expression helper
  (`safeChildExpr` in `json_prepare_clone.go`, which calls `CompileChild` with an expression expected).
- **Dependency calls.** A child that is not inlined becomes a call. Parse (and the JSON restores) wrap it in a
  `try{…}catch(e){throw utl.atPath(e, <path>)}` (the dependency path wrapper in `parse_path.go`), returned as text
  today in every family.
- **Error paths.** Every throw writes a `\x00path:<accessor>\x00` placeholder. `Compile` prints the tree first
  (part 2's `printResult`), then the parse path pass rewrites the placeholders on the printed body and on the context
  items (still text). Nothing reads a placeholder while code is built. Re-check: the order of calls in
  `Walker.Compile`. So nothing in `parse_path.go`'s path pass changes here (5b removes it).

### What part 2 left in place (the model this piece follows)

- `RTCode` is `{Code, Type, Node}`. A converted family returns `Node`, an unconverted one `Code`, never both. Every
  reader uses `Src()` (prints, kept), `IsEmpty()` (no print) or `AsNode()` (text becomes a text node).
- `codeBuilder` (`codenode.go`): `text(...)` for finished pieces, `code(child)` for a child (an empty child is
  skipped), `done(type)` glues them into one node listing exactly the children written, or a plain text node when
  none was. `wrapped` puts text around one child.
- In node mode the walker builds nodes for the root wrap, the code type reconciliation and the context-function
  call; context items stay text (a hoisted body is printed when hoisted). `popStack` keeps the last non-empty result
  in either form, `Compile` prints it once and clears it.
- The tree check (test hooks, `tree_check_test.go`) runs on every node-mode `Compile` in the package tests: each
  print prints exactly the children it lists, a re-run equals the kept print, no node prints `""`. Its known blind
  spot: a child first printed at build time and then glued as unlisted text passes.
- The lifetime test (`codenode_lifetime_test.go`) watches every node through weak pointers and fails if any is
  still reachable after the print, in two shapes: a walker kept alive, and the real collect path with the graph kept
  alive.
- Text reads kept in phase A: a decision that reads a child's text prints the child at build time (kept, so it
  prints once) and decides there, never inside a print function. Precedent for gluing a stripped print as finished
  text: validate's tuple rest strip.

### The coordinator's rules for every part 3 piece

- **Silent wrong output risk.** A helper that still reads `childRT.Code` reads `""` when a node-mode walker hands it a
  node, treats the child as "nothing to do", and the slot drops out of the output with no error. Each piece moves
  every read of a result its converted code can return onto the reader methods. The comparison tool is the proof.
- **Shared helper convention.** A shared string helper converts with the first part whose walk reaches it: it gets a
  node-returning form, and the old string form stays as a one-line printing wrapper for callers in families not yet
  converted; part 4 deletes every wrapper. Never edit a sibling family's call sites ahead of its own part. Each part
  moves the `.Code` reads it can reach (no package-wide sweep). No mode-following builder (2026-12-20).
- **Who owns which shared piece** (coordinator's decisions, 2026-12-20): 3a owns the node forms of `joinStatements`,
  `endStatement`, `addFullStop`; 3b the trim step; 3h the structural formats' node forms and the node-or-text format
  check helper; 3f `safeChildExpr`'s node form; this piece owns `safeChildExpr`'s reads and the `{a: Rec}` pin test;
  3e3 converts the shared typed-wire builders, which 3c2 and 3d reuse.

### Sweep: every read of a child result reachable from a parse walk

Because 3e1 turns node mode on, it owns every read below: each one can receive a node from the day this lands (a
converted parse arm, a walker-built node, or a dependency call through the path wrapper). Swept on main at 439e8e9:
every non-test function that reads `.Code` on a code result, in every file the plain, union, group and typed parse
walks reach. Re-check: list the functions in the package that read `.Code` on a result, then search the parse,
union, group and typed-wire files for calls to them; `Walker.Code` (the printed body) is not a result and is out of
the sweep.

| Where | Reads | What they do | Handled in 3e1 by |
| --- | --- | --- | --- |
| `parse.go` (all arms, post constraints, class wrap, index loop, tuple slots) | 42 | empty tests, `addFullStop(child)` pastes, the class wrap's structural text, 4 writes into `base.Code` | the arm conversion |
| `parse_union.go` | 4 | enveloped atomic arm (empty test, full stop), single object arm, discriminated arms | `IsEmpty()` / `Src()`, still glued as text (3e2) |
| `parse_union_group.go` | 5 | grouped try block (probe, mutate, base full stops); non-enveloped atomics (empty test, text handed to the try arm); try object arms (text handed to the try arm) | same; `emitParseUnionTryArm` keeps its string parameter (3e2) |
| `typed_wire.go`, loose fallback | 1 | trims the plain subtree's text before gluing it after `let u = v;` | `Src()` (shape stays, 3e3 / 3c2) |
| `typed_wire.go`, typed visitor atomics | 4 | `emitNumberParse(…).Code`, and the literal, enum and template literal arms | `Src()` of the leaf node |
| `json_prepare_clone.go`, `safeChildExpr` | 3 | empty test (returns the bare accessor), the context-function hoist of a block, the returned expression | confirm 3f's wrapper reads through `IsEmpty()` / `Src()` (this piece owns the reads), pin test |
| `class_serializer.go`, `structuralUnlessSerialize`, `scriptcClassRebuild` / `scriptcClassRestore` | parse passes `structural.Code` in | glue the structural decode into the class branch | call 3b's node forms |

Checked and not reached by any parse walk: `typed_wire_union.go`'s `restoreArmReturn` and the typed class restore
wrap (restore side, 3c2); `union_flat.go`, `json_shared.go`'s element loop, the JSON restore files (other families).
The walker's own reads already go through the reader methods (part 2).

The worst one, found by the 3e3 planner: `safeChildExpr` serves every dependency child of the typed parse walk
(`compileTypedWireParseChild`, the typed tuple build, index loop, compact object build and typed union arms). In
node mode the dependency call is a node (the path wrapper's block is hoisted by the walker into a context function,
and that call is a node), so today's `.Code` read is `""` and the helper returns the bare accessor. Wrong output:
the typed-input parse of `{a: Rec}` with `Rec` recursive writes `a: v.a` instead of `a: ctxFn0(v)` (the context
function calls `rec.fn(v.a)` inside the path wrapper): the member is never parsed, with no error.

### Other facts checked (main at 439e8e9)

- `parse.go`: 1,020 lines, 48 `RTCode{` literals, 42 `.Code` reads, 19 `addFullStop(` calls.
- Callers of parse emitters outside parse: only the union files, the typed walk and the union group's base walk.
  No other family calls a parse arm, and no code outside `parse_union_group.go` builds a `ParseEmitter` besides the
  registry. Re-check: search non-test files for `ParseEmitter{` and for each `emit…Parse` function's callers.
- Results stored in a struct: only parse's index signature loop keeps child results in a local struct that dies
  with the call. No `StackItem`, `EmitContext` or memo holds one. Re-check: search non-test files for struct fields
  of type `RTCode`.
- Tests that read parse results: all parse tests compile through `Walker.Compile` and compare printed text, except
  the typed walk's kind coverage test, which calls the typed parse visitor directly (its string pair stays text).

### Todo check (b35fb63..c533a43)

3g (#873), 3b (#875), 3f (#876), 3c1 (#877) and the type printer renames landed; none touches `parse.go` or the
parse union files. `parse.go`'s counts above still hold. What moved:

- `parse_union_group.go` has 6 reads, not 5: the three full stops, the atomic empty test, the two try-arm texts.
- 3h's node-or-text format check is `ctx.formatValidateCheck(rt, emitter)`, which reads its target from
  `formatValExpr(rt)`. Parse checks `ctx.Vλl`, so the helper gains a target parameter; validate passes
  `formatValExpr(rt)` as before.
- New since this spec: the lost-frame check (`lostFrameFamilies`, a frame result the printed tree does not reach
  fails). No parse family joins it here: every parse family reaches union arms and has a typed-input variant, which
  paste printed text until 3e2 and 3e3, and two drops stay after them (a scriptc class with its own serializer
  drops the structural body; the index-signature loop compiles arms it never writes). The comment above the list
  names them; compiling only the written arms, then adding parse to the list, is filed as its own todo.
- `wrapParseWithClassSerializer` is also called by the typed walk's registry-class loose fallback; it returns a
  code result either way, which the fallback reads through `Src()`.
- `safeChildExpr` (3f's wrapper) and the dependency path wrapper (3b, through `textCode`) already read and return
  through the reader methods: confirmed, no edit.

### What shipped (reconciled after the build)

- New helper `textStatements(text)` in `codenode.go`: a statements result mion wrote whole, with no child. Every
  parse leaf arm returns one.
- `formatValidateCheck` takes the target; `EmitContext.emitFormat` (its only other text caller) is deleted. Parse
  reads the check through `parseFormatCheck`, a node; the union group predicate and the typed walk print it
  in place (`.Src()`), so no printing wrapper is left.
- The class serializer string forms (`structuralUnlessSerialize`, `scriptcClassRebuild`, `scriptcClassRestore`)
  lost their last caller and are deleted. A scriptc class with its own serializer returns the handler call and the
  instance check, without the structural decode.
- The index loop and the tuple slot return a code result plus an ok flag.
- The tree check's printed-by check cannot see an unlisted glue of a child printed at build time (its blind spot),
  and no parse family is in `lostFrameFamilies`. The broken child list was seen failing through the lost-frame check,
  with `parseClone` added to the list for that run only.
- 8-key lost-frame run (every parse key in the list, the check logging instead of panicking, whole package): every
  lost frame is a union frame or union arm (3e2), a typed root text result or a typed child pasted through
  `safeChildExpr` or the loose fallback (3e3), a member of a scriptc class with its own serializer, or the pattern
  arm the index loop compiles behind a non-empty string signature (about 640 to 750 bytes of text per dropped arm
  in the lifetime dump). Nothing else.
- Lifetime row: one row for the 8 parse families (the compact strategy is two of them). `partial` is a tuple whose
  last slot is a function; the format sits on an array. Depths 7 (walker) and 8 (graph). Seen failing with the
  walker's result clear skipped (55 of 55 nodes still reachable), then restored.

## Blockers

- **Node mode on in 3e1: decided, on (owner, 2026-12-20).** Union arms (3e2) and the typed walk (3e3) return text
  inside node-mode walkers; that works (readers accept both forms, `popStack` keeps a text result, `printResult`
  prints it) and is what part 2's transition shape was built for. Their text arms glue printed child text, which the
  tree check cannot catch (its documented blind spot), until 3e2 and 3e3 convert them. Why on: every converted arm
  is tree-checked and lifetime-tested from the day it lands, the node-mode walker code (root wrap, hoist, dependency
  wrapper) is exercised on parse's shapes now, and 3e2 and 3e3 become pure arm conversions. Rejected: off until the
  last parse piece (the tree check and lifetime test would not see parse until then).
- **Silent drops in unconverted readers** (the sweep). Solution: every read in the sweep moves to `Src()` /
  `IsEmpty()` in this piece, before or with the commit that turns node mode on, and the text glued stays text (those
  arms are 3e2's and 3e3's to convert). `emitParseUnionTryArm` keeps its string parameter; callers pass the child's
  print. A test pins the `safeChildExpr` case (Tests). Rejected: converting the union and typed arms here (3e2 and
  3e3; this piece would be well past `complex`); leaving node mode off to dodge them (the owner's decision above).
- **`safeChildExpr` belongs to another family.** It is the clone encoder's helper (3c1), also used by 3d and 3f. Its
  reads are this piece's (coordinator's decision, 2026-12-20), its node form came with 3f. Solution: reads only, no
  new form: confirm the string form (3f's wrapper over the node-aware child primitive) tests empty with `IsEmpty()`,
  hoists the printed body (as part 2's hoist does) and returns the print; fix in its own commit if it drifted. The
  pin test (Tests) lands here. Text-mode callers see the same strings.
- **Post-constraint splices write `Code` on a node.** On a node base, `base.Code = …` sets `Code` beside `Node`;
  `Src()` prefers the node, so the check silently disappears. Solution: rebuild the result with the builder: the
  base as a child, its missing full stop as text (printed at build time), then each check as text. A base that is
  empty stays "checks only", as `addFullStop("")` gives today. A union base (text until 3e2) goes through the same
  builder.
- **`addFullStop` on a child is a text read.** Today 19 sites paste `addFullStop(child)`. Solution: 3a's node form
  "child plus full stop" (coordinator's decision, 2026-12-20): it lists the child and writes its missing full stop as
  text, a build-time print, kept. Phase A keeps the read; 5a replaces it with a node field.
- **The format check holds the unique key's nodes.** For a structural format the parse post-constraint format check
  can carry the typed unique check (3h). Solution: read the format check through 3h's node-or-text helper and glue
  it as a child in the post-constraint splice; leaf formats stay one text node.
- **Objects build three parts in a different order than they are filled.** The single-pass object fills the body,
  a required prologue, a list of entries and optional writes in one loop, then joins body, prologue, `const r = {…}`
  and optional writes. Solution: one builder per part (held by pointer: a builder holds a `strings.Builder`, which
  must not be copied once used), each finished with `done` and written into the body as a child. Same for the
  compact object, the index loop's arms and the tuple slots (each slot returns a code result instead of a string).
  Entries and `brandValue` stay text: they name locals, never a child's code. Rejected: a new "append a builder"
  method in `codenode.go` (shared with validate, saves one node per object; not worth touching shared code).
- **Class serializer helpers are shared with 3b and 3g.** 3b (earlier) gave `structuralUnlessSerialize` and the
  scriptc rebuild / restore pair node forms that take and return a code result, with the string forms as printing
  wrappers for parse. Solution: parse's call sites move to the node forms. In the scriptc restore at a typed-result
  root, today's code cuts the trailing rebind off the
  printed rebuild (`strings.CutSuffix`) to return the instance instead. Keep that read: print the rebuild at build
  time, cut, and return the result as text, as validate's tuple rest strip does (part 2 precedent). It is a phase A
  text read; 5a or 5b replaces it. Rejected: building the root return from parts (removes a text scanner, which no
  phase A part does).
- **The dependency path wrapper is shared with 3b, 3c2 and 3d.** 3b (earlier) made it return its text through the
  walker's `textCode`, so it is a text node in a node-mode walker. Its placeholder text is unchanged, the path pass
  still finds it after the print. Nothing to do here but confirm it.
- **The loose fallback is shared with the typed restore walk (3c2).** Only its read moves to `Src()`; 3e3 converts
  the shared typed-wire builders and 3c2 reuses them.
- **The tree lifetime rule.** Parse adds no holder: the index loop's local struct dies with the call; inline frames
  pop an empty result; the loose fallback's result is printed and dropped at once. The lifetime test proves it
  (Tests). Rejected: assuming it from reading (part 2's rule: the test decides).
- **`typefunctions` changes almost daily.** Keep the PR short, rebase often, re-run the sweep after each rebase (a
  new `.Code` read on a parse path is a new silent drop), run the comparison tool after the final rebase.

No other blocker found. Checked: no marker API change (no paired `getRunTypeId` tests); no disk cache format change
(it stores printed text); `parse_path.go`'s path pass runs after the print; the visitor rule is untouched
(`EmitVisitor` stays one switch); context items stay text; no other family calls parse's arms.

## Design

### End state of this piece

- **Parse's family options turn node mode on**, for all 8 parse families.
- **Every arm in the parse core returns a node**: leaf arms a text node, collection arms a builder node listing
  each child result they glue. Every decision (local names, context items such as the bigint and template literal
  regexes, diagnostics, which branch is written, whether a child is empty) is taken at build time, in today's order;
  print functions only join. Covered: atomics, Date, URL and temporals, keyed and compact objects (single pass,
  two pass, mutate), the index signature loop, the class serializer wrap, array, tuple and every slot role, Set, Map,
  literal, enum, template literal, the post-constraint splice. The union group's base walk needs no change of its
  own: it returns what the visitor returns.
- **Child reads**: every `childRT.Code == ""` becomes `IsEmpty()`; every pasted `addFullStop(childRT.Code)` becomes
  3a's child-plus-full-stop step.
- **Shared helpers**: parse calls 3b's class serializer node forms and 3h's format check helper; the dependency path
  wrapper already returns through `textCode` (3b); `safeChildExpr` and the loose fallback read through `Src()` /
  `IsEmpty()`.
- **Sibling readers** in `parse_union.go`, `parse_union_group.go` and `typed_wire.go` read through the reader
  methods and keep gluing text, for 3e2 and 3e3 to convert.
- **What stays text**: union arms (3e2), the typed-input walk and its shared builders (3e3), context items (5b, 5c),
  `emitParseContainsCheck` and the other post-constraint checks (they glue no child code: a validate lookup by hash
  or an inlined validate leaf, already text), throw texts and their placeholders.

```go
// array arm, clone strategy, after: names and the child decided now, the print only joins
var body codeBuilder
body.text("if (!Array.isArray(", v, ")) ", throwInvalidAt("array", v))
body.text("const ", rVar, tsAnn, " = new Array(", v, ".length);for (let ", iVar, " = 0; ", iVar, " < ", v, ".length; ", iVar, "++) {")
if childRT.IsEmpty() {
	body.text(rVar, "[", iVar, "] = ", v, "[", iVar, "];")
} else {
	body.text("let ", elVar, " = ", v, "[", iVar, "];")
	body.fullStop(childRT) // 3a's addFullStop node form: the child listed, its missing `;` as text
	body.text(rVar, "[", iVar, "] = ", elVar, ";")
}
body.text("}", v, " = ", rVar, ";")
return body.done(CodeS)
```

### Stages (commits; each leaves the tree green and the output unchanged)

1. Check this spec against main (the facts and the sweep), fold any drift into it.
2. Readers, node mode still off: every read in the sweep outside `parse.go` moves to the reader methods; confirm
   `safeChildExpr` (3f's wrapper) and the dependency path wrapper (3b) already read and return through them. The
   `safeChildExpr` test (Tests) lands here and passes in text mode. Output and tests unchanged.
3. The parse core arms return nodes and the option turns on, one commit (the tree check only sees the arms with the
   option on). Tests that read a parse result's `.Code` read `Src()`. The whole Go package test suite passes with the
   tree check running on every parse compile, and the `safeChildExpr` test still passes.
4. The lifetime test table gains the parse rows (Tests). Seen failing on purpose, both checks (Tests), then restored.
5. Final rebase, re-run the sweep, the comparison tool (every emit mode and target), its summary in the PR
   description.

## Tests

- **Every existing Go test passes unchanged.** Parse tests compile through `Walker.Compile` and compare text, so no
  assertion moves; with the option on, the tree check runs on every one of them (several hundred parse shapes across
  `parse_*_test.go`, `typed_wire_test.go`, the path and class tests). This is "parse shapes in the tree check": no new
  hook, the existing one now sees parse.
- **The `safeChildExpr` drop, pinned** (Go, typed walk tests): the typed-input parse of `{a: Rec}` with `Rec`
  recursive keeps the dependency call for `a` (`{a:ctxFn0(v)}`, the context function holding `rec.fn(v.a)`), never a
  bare `v.a`.
  Assert the exact member text. Seen failing on purpose: revert only `safeChildExpr`'s empty test to read `.Code`,
  watch it fail with node mode on, restore.
- **Coverage of each other moved reader.** Before the PR, confirm a test reaches each row of the sweep in node mode,
  and add a small one where none does: a loose fallback (the typed walk's tuple / union / class fallback test), a
  class with a registered serializer and a scriptc-registered class at a typed root (the class rebuild tests), a
  grouped union with probe-mutate (the shared-shape grouping test), an enveloped and a discriminated union, the
  typed atomics (number, literal, enum, template literal), a format on an object (the constraint splice).
- **Tree lifetime test** (the table, one row per family since 3h), both shapes, rows for the parse families:
  - a parse dump deep enough to reach every converted arm: nested object with an optional and a required member,
    a compact-strategy object (the compact families), an index signature and a pattern property, a class with a
    registered serializer, array, tuple with optional and rest members, Set, Map, Date, bigint, literal, enum,
    template literal, a format on an object (post constraints), a grouped union (two members with the same shape and
    different formats), an enveloped union, and a circular member (a dependency call through the path wrapper);
  - `partial`: an object whose last member parse refuses (pick a leaf the non-data tests show unsupported), so its
    siblings build nodes before the walk latches unsupported;
  - variants: plain, number mode, typed input, rejectCircularRefs; strategies through the 8 families;
  - shape (a) builds walkers directly and keeps them alive; shape (b) runs the real collect for each parse family
    over the dump and keeps the graphs alive; each asserts a minimum depth.
- **Seen failing**: glue one converted child unlisted (print it and paste the text inside the print function) and
  watch the tree check fail; skip the clear of the kept result in `Compile` and watch shape (a) fail for parse.
  Restore both.
- **The comparison tool**: zero bytes changed against the base, every emit mode (`code`, `functions`, `both`, `ts`)
  and target, run after the final rebase; summary in the PR description.
- Optional, cheap: `BenchmarkRender/all` allocations base vs head in the PR description (deterministic, one run each).
  No go/no-go bar: the owner already said go.
- Run the add-diagnostic checklist before editing `typefunctions/` (arms change shape, not behavior).
- No marker API change, so no paired `getRunTypeId` tests.

## Docs

None: generated output and every user-facing behavior stay the same.

## Fuzzing

None new: output is byte-identical and the comparison tool is the oracle. The generated-code oracle (`GC-GUARD`)
and the fuzz lanes run unchanged.

## Out of scope

- Union arms (enveloped, discriminated, try arms, grouped try blocks, grouped atomics) returning nodes: 3e2. This
  piece only moves their reads.
- The typed-input parse walk, its `(prologue, expr)` pair, the loose fallback's shape and the shared typed builders
  (tuple build, index loop, compact object build, typed union helpers): 3e3, reused by 3c2 and 3d.
- `safeChildExpr`'s node form: 3f (done before this piece); its other callers move in their own parts (3c1, 3d,
  3e3, 3c2).
- The class serializer node forms and the dependency path wrapper: 3b (done before this piece). The handler side of
  `class_serializer.go`: 3g.
- Every text read kept here (`addFullStop` on children, the scriptc restore cut, `brandValue`'s plain path regex):
  5a and 5b. The parse path pass and its placeholder: 5b.
- Deleting `RTCode.Code`, the string wrappers still called and the node-mode switch: part 4.

## Limits

- Until 3e2 and 3e3 land, union arms and the typed walk glue printed child text inside node-mode walkers. Output is
  right (the comparison tool proves it), but the tree check cannot see those children (its documented blind spot)
  and a later pass that walks the tree finds them as plain text.
- Context functions stay text, so a hoisted parse body has no children in the tree until 5b.

## Done when

- Parse's family options turn node mode on; every parse core arm and the post-constraint splice return nodes; every
  row of the sweep reads through the reader methods, re-swept after the final rebase.
- Parse calls 3b's class serializer node forms, 3a's full stop form and 3h's format check helper; the dependency
  path wrapper returns through `textCode`; `safeChildExpr` reads through the reader methods and its test pins the
  `{a: Rec}` output.

- All Go and JS tests pass on a bootstrapped host; the tree check runs on every parse compile and was seen failing
  on a broken child list; the lifetime test covers the parse families in both shapes and was seen failing with the
  clear skipped.
- The comparison tool, run after the final rebase, shows no byte changed in every emit mode and target; its
  summary is in the PR description.
- The umbrella's part 3e line names this piece's PR; this todo moves to `docs/done/feature-generated-code-ast/`
  with `final-size`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
