---
type: chore
spec: full-plan
size: medium
final-size: medium
status: done
created: 2026-12-20
---

# Generated code as nodes, part 3d: the JSON compact families return nodes

## Size

`medium`: one PR in one area (`cachegen/typefunctions`). It follows part 2's pattern with no new abstraction: the
compact-only code builds nodes and the family option goes on for the two compact families. It stays this size only
because nearly all of compact's code is shared with 3b, 3f, 3c1, 3e3 and 3c2 and lands after them (Blockers). Run
before them, it would carry their shared helpers too and be bigger than `complex`.

Shipped `medium` (32 files, +384 / -399). Beyond the plan, it deleted the text-mode exit helper, the leak check and
the string statement joins with their last callers. It fixed two shared encode arms that printed a node to text at
build time: the flat union prologue and the mutate accessor copy.

## Status

Part 3d of the `feature-generated-code-ast` umbrella (phase A). Last of part 3 (coordinator's decision, 2026-12-20:
3h -> 3a -> 3g -> 3b -> 3f -> 3c1 -> 3e1 -> 3e2 -> 3e3 -> 3c2 -> 3d -> 4, one part at a time). Waits for 3c2, and
through it for every earlier part 3 piece; parts 0, 1 and 2 are done. The pieces compact borrows:

- **3b** (JSON keyed prepare and restore): the keyed restore arms, the shared element loop, the flat union restore
  helpers, the dependency path wrapper;
- **3f** (unknown keys): the node form of `safeChildExpr` (the "child as an expression" helper);
- **3c1** (prepare clone): every other clone encode helper compactForJson calls;
- **3e3** (typed parse walk): it converted the shared typed-wire builders, the typed compact build included (pair =
  prologue node + `RTCode` value, `wireRead`; a dependency call is a walker frame, coordinator's decision 2026-12-21);
- **3c2** (restore clone, plain walk and typed restore walk): every clone decode helper compactFromJson calls, and
  the `{typedInput: true}` restore walk for both restoreFromJsonClone and compactFromJson, the typed compact object
  restore included.

Turning node mode on before those parts read children through the `RTCode` methods gives silently wrong output
(proof under Blockers). Part 4 comes next and removes `RTCode.Code`, the readers' text fallbacks, every printing
wrapper and the family option once every family is on nodes.

## Problem

The `compact` JSON strategy has two families: `compactForJson` (tag `cj`, encode: each object becomes a positional
array of its declared properties, no key names) and `compactFromJson` (tag `cjr`, decode: rebuilds the keyed object
from positions). Both still build text (`RTCode.Code`). The umbrella moves every family to `src`-only nodes, one
part each, output byte for byte the same. This part does it for the two compact families.

What they emit today for `{m: Map<string, Date>; d: Date}`, the Map as a dependency:

```js
// cj
function cj_root(v){return [map.fn(v.m),v.d.toISOString()]}
// cjr
function cj_root(v){if (Array.isArray(v)) {let p0 = v[0];try{p0 = map.fn(p0);}catch(de0){throw utl.atPath(de0,'$[0]');}let p1 = v[1];p1 = typeof p1 === 'string' ? new Date(p1) : p1;const r0 = {m:p0,d:p1};v = r0;} return v}
```

After this part the same text comes out, built as a node tree.

## Context

### How nodes work (from part 2)

- A code node is its own text pieces plus its child nodes. Its print function only glues finished pieces and
  children; every decision (local names, context items, dependency registration, branches, diagnostics) is taken
  when the node is built, in today's order. A node keeps its first print, so a read at build time and the final
  print share one walk.
- `RTCode` is `{Code, Type, Node}` during phase A: a converted family returns `Node`, an unconverted one `Code`,
  never both. Readers go through `Src()` (print), `IsEmpty()` (decided without printing) and `AsNode()` (a text
  child turned into a node so a node parent can list it). Validate writes empty as `RTCode{Type: …}` and a leaf as
  `RTCode{Node: textNode(…), Type: …}`, never a `Code:` field.
- `codeBuilder` writes finished text and child codes in order; `done` glues them into one node listing exactly the
  children written (a plain text node if none). `wrapped` puts text around one child.
- The family option "returns nodes" (`FamilyOptions`) tells the walker to build nodes (root wrap, code type
  reconciliation, context function hoist call, dependency call). Today only the three validate families set it.
  `Compile` prints the last non-empty result once and drops the tree at once (the lifetime rule).
- Text reads phase A keeps (a check on a child's printed text) print the child at build time and decide there,
  never inside a print function. Part 5a replaces them with node fields.
- Test hooks: in the package tests every node-mode `Compile` runs the tree check (each print prints exactly the
  children it lists, a re-print equals the kept print, no node prints `""`). The lifetime test (weak pointers to
  every node, two GCs, all must be gone) covers validate only today.

### The coordinator's shared helper convention (binds every part 3 piece)

- A shared string helper converts with the first part whose walk reaches it. It gets a node-returning form; the old
  string form stays as a one-line printing wrapper for callers in families not yet converted. Part 4 deletes every
  wrapper. No mode-following builder (2026-12-20).
- Never edit a sibling family's call sites ahead of its own part.
- Each part moves the `.Code` reads it can reach onto the reader methods; no package-wide sweep.
- The silent wrong output risk: an unconverted helper that reads `childRT.Code` directly reads `""` (noop) when a
  node-mode walker hands it a node, and that slot drops out with no error. The comparison tool is the proof.

So when this part starts, compact's own code still calls the string forms (the printing wrappers) of the clone and
restore helpers; this part moves those calls to the node forms.

### What compact owns and what it borrows

Paths under `ts-go-runtypes/pkg/cachegen/typefunctions/`.

- **Compact-only code that builds JS, converted here:**
  - the encode emitter (`json_compact.go`): its `EmitVisitor` leaf arms (bigint, undefined / void, temporal,
    Date, URL); the positional object arm (an array of slot expressions; an optional slot wrapped as
    `(acc === undefined ? <marker> : <expr>)`, a guarded non-enumerable slot as
    `(!<enumerable guard> || acc === undefined ? <marker> : <expr>)`); the Map / Set arm (an entry loop pushing each
    entry, with a shortcut that pushes the entry as is when every inner expression is its accessor);
  - the decode emitter (`json_compact_restore.go`): its leaf arms and the positional rebuild (the guard
    `if (Array.isArray(v)) {`, the required slots' restore prologues, `const r = {…}` with the required entries,
    the optional slots' writes, then `v = r;}`).
- **Compact-only code converted earlier** (`typed_wire_compact.go`): 3e3 converted the typed compact build it shares
  with the typed parse; 3c2 converted the typed compact object restore on top of it and deleted the build's printing
  wrapper, its last caller. This part only checks both are done.
- **Compact-only code that builds no JS** (untouched): the slot list shared by encode and decode (canonical order,
  absent markers, drop diagnostics), the compact noop walk (`union_flat_compact.go`), the compact wire type printer
  (`json_compact_wire_type.go`), the `Finalize` noop rule.
- **Borrowed code** (compact only calls it):
  - 3c1: clone encode arms for index signatures, tuples, unions (compact passes its layout), literals, arrays and the
    keyed object path; the "optional member as an expression" helper (`safeMemberExpr`) over 3f's node form of the
    "child as an expression" helper (`safeChildExpr`); `wrapSafeWithClassSerializer`;
  - 3c2: the "restore a child into a fresh local" helper (`restoreChildToLocal`), the Map / Set, tuple and array
    restores, the keyed rebuild (`emitObjectRebuildFromJson`), the union restore layout and the `union_flat.go`
    restore helpers, `wrapRestoreWithClassSerializer`;
  - 3c2 also: the typed restore walk (`typedWireRestoreVisitor`), its loose fallback, the typed compact restore;
  - 3e3: the shared typed-wire builders (typed compact build, tuple build, index loop, loose fallback);
  - 3b: the restore arms for properties, index signatures, tuple members and literals (`json_restore.go`), the
    shared element loop (`json_shared.go`), the leaf restore helpers (undefined assign, bigint restore, URL
    restore), the dependency path wrapper (`cjr` sets `prefixesDepPath`).
- **Count** (main at f28e2b6): the two compact emitter files hold 35 `RTCode{` literals and read no `.Code`.
  Re-check: search them for `RTCode{` and `.Code`.
- **Siblings sharing compact code:** 3e3 converted the typed compact build (its callback form, the pair value) and
  3c2 the typed compact restore on top of it, both done before; 3e1 owns parse's own compact object parse in
  `parse.go`, which reads the slot list only. 3g's JSON composite names the compact functions by string and shares
  no code. 3a and 3h share none beyond the statement join forms and the node type.

### Decisions from the umbrella and part 2 that bind this part

- Phase A nodes hold `src` only: no node field, no optimisation, no text scanner removed. The only question is "is
  the output byte for byte the same".
- A node keeps its children; never paste a child's printed text into a parent when the child can be listed.
- Context items stay text (the hoisted body prints when hoisted). Parts 5b and 5c change that.
- Spacing and parentheses are the emitter's; the join adds nothing.
- Keep the PR short and rebase often: `typefunctions` changes almost daily.
- The comparison tool is local only: run it after the final rebase, paste its summary in the PR description.

No owner decision names this part beyond the umbrella and the build order (2026-12-20).

## Blockers

- **Node mode on before the borrowed helpers are converted gives silently wrong output.** In node mode the walker
  returns a node for a dependency call or a hoisted context function; a helper reading `childRT.Code` sees `""`,
  which means noop. Measured with a throwaway test (deleted) on main at 439e8e9: the type in Problem, `cj` with
  the walker's option forced on, prints `return [v.m,v.d.toISOString()]`. The Map's dependency call is gone and the
  Map reaches `JSON.stringify` raw (`{}` on the wire). `cjr` printed the same both ways only because the dependency
  path wrapper is still text. Re-check: build a `cj` walker over that type, set its `returnsNodes` option,
  `Compile`, compare with the option off.
  Solution: wait for 3b, 3f, 3c1, 3e3 and 3c2 (Status). Rejected:
  - 3d first, moving only the borrowed `.Code` reads to `Src()`: right output, but the borrowed helpers would still
    paste their children's text, so compact's tree would list almost no children, and it edits siblings' call sites
    ahead of their parts (against the convention);
  - 3d first, converting the borrowed helpers fully: that is 3b's, 3c1's and 3c2's work and exceeds `complex`.
- **A borrowed helper may still be text when this part starts** (missed, or reshaped since). Solution: the first
  step lists every function the compact walk reaches outside the two compact emitter files (the borrowed list,
  re-derived from the code), and checks each has a node form compact can call and reads children through the
  methods. One that does not is a related finding: convert it here per the convention (node form plus printing
  wrapper), own commit and test, named in the PR.
- **Compact calls the string forms today.** After 3f, 3c1 and 3c2, compact's object arms and Map / Set arm still call
  the printing wrappers of `safeMemberExpr`, `safeChildExpr` and `restoreChildToLocal`, which print each child and
  paste its text. Solution: compact's call sites move to the node forms, so each slot's child is listed. If a
  wrapper then has no caller left, it goes in this PR (a removed thing leaves no trace); otherwise it stays for
  part 4. Shipped: every wrapper compact called had no other caller, so all went here. Each node form took the
  plain name and its wrapper's doc comment. With no family left building text, the walker's text-mode exit helper
  (`codeForWalker`) and its test leak check went too (umbrella C36; gopls showed no caller left). The restore
  visitor merged into its emitter's `EmitVisitor`.
- **Text reads kept in phase A.** Each prints the child at build time (kept, so the subtree prints once) and decides
  there, as part 2 did:
  - the Map / Set encode shortcut: "every inner expression equals its accessor" compares each entry's printed
    expression with the entry accessor;
  - the restore-into-a-local helper's full stop (`;` unless the child ends with `;` or `}`), inside 3c2's helper;
  - `Finalize` reads the printed body (`""` or `return v` is the noop), as for validate.
  Part 5a owns them.
- **Order of local names.** `NextLocalVar` counters must advance exactly as today: the encode Map / Set arm names
  its entry local before the children and its array local after; the decode rebuild names its result local before
  the slots, and each slot names its temporary inside the restore-into-a-local helper. Solution: build nodes in the
  same order the text is built today; only the final glue moves into the print function. The tree check catches a
  print that reads moved state; the comparison tool catches a reordered name.
- **The decode rebuild writes three streams.** Required prologues, required entries and optional writes interleave
  per slot but print as three blocks. Solution: prologues and optional writes each get one builder with children;
  the entries are one `key:<value>` node per slot joined by `,` (the value is the slot read's own node). An outer
  builder glues them in order and lists each inner node. An empty stream is no node and adds nothing, as
  today's empty builder.
- **Empty versus noop.** An identity child makes the slot's expression the accessor itself, as today; decide it with
  `IsEmpty`, never by printing and comparing with `""`.

No other blocker found. Checked: the disk cache and the JSON composite cache store rendered text only (no format
change, no node reaches them); the visitor rule is untouched (`EmitVisitor` stays one switch over every kind, the
kind row tests keep passing); no marker API change (no paired `getRunTypeId` tests); the noop predicates build no
code; no docs page shows the emitted text.

## Design

### End state of this part

- Both compact families set the "returns nodes" option; their other options (typed wire body, dependency path
  prefix, typed restore walk) are unchanged.
- Every code the two compact emitter files return is a node or empty; they write no `Code:` field. Leaves are text
  nodes (decode leaves wrap the borrowed leaf helpers' strings). The positional encode array, the Map / Set loop and
  the decode rebuild are glued nodes listing their slot children. Early returns into borrowed code (keyed object
  path, class wrappers, union layouts, clone arms) return what the borrowed node form builds.
- Encode positional array: `[`, then per slot a `,` from the second slot on, the slot's prefix (none, the optional
  check or the guarded check), the slot's expression code from the node form of the optional member helper, the
  closing text, then `]`. Decided at build time as today: a callable value is refused, the keyed form goes to the
  clone keyed path, a refused slot makes the arm unsupported.
- Encode Map / Set: the shortcut test at build time (text read above); otherwise one builder: the array local with
  its type annotation span, the `for … of`, the push of the entry (Map: `[k,v]` of the two entry codes),
  `return <array>`.
- Decode positional rebuild: three inner builders and an outer one (Blockers), using the node form of the
  restore-into-a-local helper.
- Nothing else changes: the walker, the borrowed helpers, the typed compact build (3e3's) and restore (3c2's),
  `Compile`, `Finalize`, context items, the slot list, the noop walks, the wire type printers.

### Stages (commits; each leaves the tree green and the output unchanged)

1. Check the borrowed list against the code (Blockers); convert any borrowed helper found still text, own commit
   each, with its test.
2. The encode emitter returns nodes through the node forms, and its family option goes on. Tests that read its
   results as `.Code` read `Src()`.
3. The decode emitter returns nodes through the node forms, and its family option goes on; same test change.
4. Drop any printing wrapper left with no caller, the text-mode exit helper and the leak check.
5. Fix the two arms the depth test found (Tests), drop the string statement joins they left with no caller, then the
   lifetime rows and output pins.
6. Final rebase, the full comparison tool run, summary in the PR description.

## Tests

- **Tree check**: runs on every node-mode `Compile` in the package tests, so every existing Go test compiling a
  compact family checks its tree once the option is on (the compact keyed wire, tuple wire, compact union layout,
  class rebuild, kind rows, typed wire, TS marks, absent marker and compact wire type tests). No new code.
- **Lifetime test** (the table, one row per family since 3h): rows for the two compact families, both shapes (a walker
  kept alive; the real render path over a dump with the returned graph kept alive). Fixture deep enough to reach every
  converted arm and a borrowed one under it: a positional object with a required, an optional and a guarded
  non-enumerable slot; a nested positional object inside an array and a tuple; a Map and a Set (one taking the shortcut,
  one not); a union with object members; a keyed object (index signature); a class; a slot whose child is a dependency
  call and one whose child hoists into a context function. Variants: plain, typed walker (emit mode `ts`, type spans
  written), `fixedTuples`, and `typedInput` on the decode. Each shape asserts a minimum depth so an empty watch cannot
  pass.
- **Depth test**: 3c2's restore clone depth test became one table (`TestJsonCloneNodes_ListTheirChildren`) with
  the compact rows added: the lost-frame check on for both compact families, a shape per arm with a minimum depth,
  and the glued-node check. It found two shared encode arms printing a node to text at build time: the flat union
  class lookup prologue (clone, compact and mutate) and the mutate object's accessor copy. Each is now a node in the
  tree, its own commit, with a clone and a mutate union row in the same test. That left the string statement joins
  with no caller, so they went too. Scriptc stays out: a class with its own serializer drops its structural body
  on purpose (10 frames over the lifetime fixture, none elsewhere).
- **Output pins** (Go, `typefunctions`): the two lines in Problem, exact, for `cj` and `cjr`; the same type with
  the Map inlined so it hoists into a context function; an optional and a guarded slot. They pin the silent drop
  found while planning with literal expected text, so they still hold after part 4.
- Every existing `typefunctions` and resolver Go test passes; the JS suites pass on a bootstrapped host
  (`pnpm test`): output is unchanged, so no assertion moves.
- **Byte identity**: `pnpm miondevx core output-compare`, full run (not `--quick`), after the final rebase shows
  `SAME` in every emit mode (`code`, `functions`, `both`, `ts`), target and option variant; summary in the PR
  description. About 70 run-types test files use the compact strategy, so the corpus reaches both families. Inline
  TypeScript in Go tests is not covered by the tool; the Go tests' expected strings cover it.
- No marker API change, so no paired `getRunTypeId` tests. Run the add-diagnostic checklist before editing
  `typefunctions/` (emit arms change shape, not behavior).

## Docs

None, because generated output and every user-facing behavior stay the same.

## Fuzzing

None new: output is byte-identical and the comparison tool is the oracle. The existing round-trip and cross-wire
fuzz lanes, which already cover the compact strategy, run unchanged.

## Out of scope

- The borrowed helpers: 3b (keyed restore arms, element loop, leaf restore helpers, dependency path wrapper), 3f
  (`safeChildExpr`'s node form), 3c1 (clone encode), 3e3 (the shared typed-wire builders, typed compact build
  included), 3c2 (clone decode, union restore helpers, class wrappers, typed restore walk, typed compact restore).

- Parse's compact paths: 3e1 (compact object parse), 3e3 (typed compact parse).
- Deleting `RTCode.Code`, the readers' fallbacks, the remaining printing wrappers, the family option and the
  walker's text mode: part 4.
- The text reads kept here (Map / Set shortcut compare, full-stop check, `Finalize` noop text): part 5a. Context
  items and hoisted calls as nodes: 5b and 5c.
- Types on the compact nodes (`tsAnn` spans, signatures): part 7e.

## Limits

- Hoisted context functions stay text, so a walk over a compact tree does not reach a hoisted body (until 5b).
- The comparison tool does not cover inline TypeScript inside Go tests; only the Go tests' expected strings do.

## Done when

- Both compact families set the "returns nodes" option, and the two compact emitter files write no `Code:` field
  and call no printing wrapper.
- Every function the compact walk reaches outside those files was checked to have a node form and read children
  through the methods; any found otherwise was converted here, own commit and test, named in the PR.
- The tree check passes on every compact `Compile` in the package tests; the lifetime test covers both compact
  families in both shapes and every listed variant.
- The output pins pass; all Go and JS tests pass on a bootstrapped host.
- The full comparison tool run after the final rebase shows `SAME`, its summary in the PR description.
- The umbrella's line 3d reads `done (#PR)`, and this todo moves to `docs/done/feature-generated-code-ast/` with
  `final-size`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
