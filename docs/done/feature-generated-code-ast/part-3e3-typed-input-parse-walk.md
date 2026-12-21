---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-20
---

# Generated code as nodes, part 3e3: the typed-input parse walk returns nodes

## Size

`complex`: one PR in one area (`cachegen/typefunctions`, the typed-wire files), but it adds a small shared value (a
statements node plus a value) that the typed restore walk (3c2) and compact (3d) also take, changes the
callback shape of four builders shared with two other families, and adds printing wrappers for the side not yet
converted.

Final: `complex`, as planned; the value became a node too (Todo check), which added no file.

## Status

Part 3e3 of the `feature-generated-code-ast` umbrella, the third piece of part 3e (parse). Ninth in part 3's build
order (coordinator's decision, 2026-12-20: 3h -> 3a -> 3g -> 3b -> 3f -> 3c1 -> 3e1 -> 3e2 -> 3e3 -> 3c2 -> 3d -> 4,
one part at a time). Waits for 3e2 (parse unions), and through it 3e1 (parse core: parse.go arms are nodes, node mode
on for every parse family, every read of a parse child's text in the typed-wire files moved to the `RTCode` reader
methods, the `safeChildExpr` pin test), 3f (`safeChildExpr`'s node form), 3a (statement join, full stop and trim
node forms) and 3h (the lifetime test as a table). 3c2 (restore clone, plain walk and typed restore walk) and 3d
(compact) come after and reuse the shared typed-wire builders this part converts (coordinator's decision,
2026-12-20).

## Problem

With `{typedInput: true}`, parse reads a typed wire (`W_<id>` / `C_<id>`) into a fresh `T_<id>` value without
mutating the input. That walk never goes through `CompileChild` for inlined children: each child runs in an
`inlineFrame` and hands back a pair, a prologue (statements that check and build) and an expression (the value). The
parent pastes the child's prologue text into its own and the expression into a slot:

```js
// parse of {a: number[]} with typedInput, simplified
if (!(typeof v === 'object' && v !== null)) throw …;
if (!Array.isArray(v.a)) throw …;                 // child prologue (array)
const a0 = new Array(v.a.length);
for (let i0 = 0; i0 < v.a.length; i0++) {
  const el0 = v.a[i0];
  if (typeof el0 !== 'number') throw …;            // grandchild prologue (number), pasted twice up
  a0[i0] = el0;}
const r0 = {a: a0};                                // child expr `a0` in a slot
return r0;
```

After 3e1 the leaves this walk embeds (number, literal, enum, template literal checks, the loose plain-parse
fallback) are nodes, but the walk prints them and pastes text: the tree is flat at every typed-walk level. The
umbrella rule "a node keeps its children, never a child's text pasted in" is broken there, and the tree check cannot
see it (it only catches a child printed *during* its parent's print; a child printed at build time and pasted passes,
part 2's documented blind spot). This part makes the walk build nodes, output byte for byte the same.

## Context

### How the typed parse walk works today

Checked on main at 439e8e9; re-check against the tip after 3e1.

- **Entry.** The walker's `dispatch` sends a typed parse node to the typed parse entry instead of the family's
  visitor (`typedWire: typedWireParse` in parse's family options). The entry asks the typed visitor for the pair
  and turns it into a code result: nothing (prologue empty, expression is the input) → empty statements; prologue
  empty → the expression (`E`); else prologue + `return <expr>;` (`RB`), with a TS-only cast for a branded root.
- **The visitor** is one switch on the kind returning `(prologue, expr, ok)`. Leaves return a check as prologue and
  the input as expression; Undefined returns `undefined`; BigInt `BigInt(v)`; Date a `d0` local; URL and temporals
  a constructor call; containers build a local (`a0`, `s0`, `m0`, `t0`, `r0`) and return its name.
- **Children** go through the typed child compiler: resolve the ref, push an `inlineFrame`, and either recurse into
  the visitor (inline) or, when the walker says the child must be a dependency, ask the shared clone helper
  `safeChildExpr` for an expression (a `CompileChild` with expected type `E`, which in parse wraps the dependency
  call in the path `try` and hoists it into a context function, so the expression is `ctxFn0(…)`).
- **Post-constraints** (format, contains, patternProperties, propertyNames) append checks to the prologue, binding
  a non-identifier expression to a `res` local first.
- **Containers:** object (keyed; compact objects go to the compact build), array, Set, Map, tuple (through the shared
  tuple build), class (temporals, Date, URL, Set, Map, registered class with or without its own serializer, registry
  class through the loose fallback, plain class as object), union (all-scalar label block, typed member arms,
  else the loose fallback over the plain union parse).
- **Loose fallback:** when the typed form cannot be written, a `looseFrame` renders the plain parse over an `any`
  local `u0` and the pair becomes `let u0: any = v;<plain code>` + `u0`. It trims the plain code and adds a `;`.
- **Dead-binding checks.** About 10 places in the parse half and 2 in the typed union file test
  `strings.Contains(prologue + expr, elVar)` (or the whole arm text) to decide whether to write
  `const el0 = <read>;`. Re-check: search the three typed-wire files for `strings.Contains` and the two
  `bind…Payload` helpers.
- **Emptiness and change checks.** About 9 places test `prologue == ""` / `prologue != ""`, alone or with
  `expr == elVar` (array copy shortcut, tuple `changed`, required-property fast path, index arm `noop`).
- **TS marks** (`tsAnn`) sit inside the text as today; nothing here changes them.

### What is shared, and with whom

| Piece | Parse (this part) | Typed restore (3c2) |
| --- | --- | --- |
| Tuple build (with its optional and rest slot helpers) | callback returns the child's pair | callback returns `("", safeChildExpr(…), ok)` |
| Compact object build | same | same |
| Index signature loop (`parse` flag) | inline pair | `safeChildExpr` branch inside |
| Loose fallback | union, registry class, untypeable compact object | through the restore fallback wrapper |
| `withMergedView`, `narrowObjectMember`, `bindUnionWire`, `bindBarePayload`, `bindArmPayload`, `brandValue`, guards | used | used |

Facts that shape the design:

- **The restore side's prologue is always empty.** Every restore callback returns `""` as prologue: its children
  come back as one expression from `safeChildExpr`. Re-check: the three restore callbacks and the restore branch of
  the index loop. So for restore, "wrapping its text in a node" is only putting its expression in the pair.
- **The expression never holds a child node.** Every expression the walk produces is a local name, the accessor it
  was given, `undefined`, `BigInt(v)`, `new URL(v)`, `<Temporal>.from(v)`, a class handler call on a local
  (`classDeserializeExpr`), a `u0` / `v` from the loose fallback, or the context function call `safeChildExpr`
  returns for a dependency. That call is a text node the walker builds when it hoists (`wrapAsCtxFn` → `textCode`),
  never a tree. Re-check: every `return …, <expr>, true` in the visitor and its helpers. So keeping the expression
  as text loses no child.
- **`safeChildExpr` lives in the JSON clone encode file** (3c1's). On main it reads `childRT.Code` directly. In a
  node-mode parse walker the dependency call comes back as a node, so a `.Code` read is `""` and the helper returns
  the plain accessor: the dependency call disappears and the child is no longer checked. Wrong output, no error:
  `{a: Rec}` with a recursive `Rec`, typedInput, gives `{a: v.a}` instead of `{a: ctxFn0(v.a)}`. Settled by the
  coordinator (2026-12-20): 3f gives it a node form (the string form a wrapper reading through the reader methods),
  and 3e1 owns its reads with a test pinning `ctxFn0(v.a)`. This part only confirms it (Blockers).

### Rules that bind this part

From the umbrella and part 2 (`codenode.go`, the walker's "returns nodes" option, the tree check, the lifetime test):

- A node is its own text pieces plus its child nodes; all decisions (local names, context items, dependency
  registration, branches) are taken at build time, in today's order; the print only joins.
- Empty means no node (`nil`); a builder with no child and no text gives `nil`; no node prints `""`.
- A text read in phase A prints the child at build time (`Src()`, kept, so the subtree prints once) and decides
  there, never inside a print function. Phase B (5a, 5b) removes these reads.
- Context items stay text (part 2, settled with the owner).
- Shared helper convention (coordinator, every part 3): a shared string helper converts with the first part whose
  walk reaches it; the old string form stays as a one-line printing wrapper for the families not converted yet;
  never edit a sibling family's call sites early; part 4 deletes every wrapper. No mode-following builder.
- Each part moves the `.Code` reads it can reach onto the reader methods.
- Typed walks (coordinator's decision, 2026-12-20): this part converts the shared typed-wire builders (pair =
  prologue node + value, `wireRead`; the value an `RTCode` since 2026-12-21); 3c2 (with the typed restore walk) and
  3d reuse them.
- Statement join helpers (coordinator's decision, 2026-12-20): 3a owns the node forms of `joinStatements`,
  `endStatement`, `addFullStop`, and 3b the trim step; this part reuses them.

### Todo check (96064fb..7abce0a)

3e1 (#878) and 3e2 (#879) landed as this part expects: `safeChildExpr` prints `safeChildCode` through the reader
methods, the `{a: Rec}` pin test is in (`TestTypedWire_ParseDependencyMemberKeepsItsCall`), node mode is on for
every parse family. What differs:

- `parseFormatCheck` returns a bare node; the post-constraint step lists it.
- The only `.Code` reads left in the three typed-wire files are `restoreArmReturn`'s (3c2's). The parse half reads
  `Src()` at 11 spots (leaf checks, format check, the loose fallback): each becomes a listed child.
- **The expression does hold a child (design change, coordinator's decision 2026-12-21).** A dependency child's
  expression (`ctxFn0(v)`) is the walker's frame result: `compileNode` records it, `safeChildCode` returns that same
  node. Kept as text, the frame is lost and the typed-input lost-frame count cannot reach 0. So the pair's
  expression is an `RTCode` (code type `E`): a text node for what mion writes, the walker's node for a dependency
  call. The "expression as a node too" option below is taken for that reason; the cost is one text node per typed
  slot value.
- Lost frames on 7abce0a, whole package, parse keys added to the lost-frame list, every lost frame counted: 1275.
  216 are the index loop and scriptc serializer drops plus the test fixture (#879's 144 + 71 + 1); 1059 are this
  walk (root result a fresh text node at each `AsNode()`, pasted prologues, dependency calls pasted as text).
  Shipped: 216, the same frames as on 7abce0a; this walk's count is 0. Parse stays off the lost-frame list for
  the 215 drops; the new typed parse test adds parse to it for shapes without them.

### Options rejected

- **The expression as text.** A dependency call in it is a walker frame (Todo check); as text the frame is lost.
  Phase B still turns the value into an accessor node with its path (5a for `plainPath`, 5b for bindings).
- **The prologue as an `RTCode`.** A prologue is always statements; a code type on it means nothing and invites a
  reconciliation step that never applies. A bare node pointer says exactly "statements or nothing".
- **Keep three return values `(prologue node, expr, ok)`** instead of a small value. Works, but every callback, the
  four builders and the pair-returning helpers repeat two loose values, and phase B changes the expression's type
  in all of them. One value with two fields changes in one place. Chosen: the value.
- **Two forms of each shared builder (text and node).** Doubles the code and lets them drift. One node form; the
  side still on text goes through a printing wrapper.
- **Rewrite the restore call sites now** to skip the wrappers: forbidden by the convention (3c2 owns them).
- **Drop the loose fallback's trim or the dead-binding checks** because they look like no-ops: phase A changes no
  decision; 5a / 5b remove them with node fields.

## Blockers

- **3e1 must be in, node mode on.** Solved: the owner decided node mode is on in 3e1 (2026-12-20), and the build
  order puts 3e1 and 3e2 before this part.
- **`safeChildExpr` silent drop (Context).** Solution: first step, confirm it reads its child through `IsEmpty()` /
  `Src()` (3f's wrapper) and that 3e1's pin test is in. Both are expected done; if either drifted, fix it in its own
  commit. This is a reader fix, not a change of 3c1's call sites.
- **Other `.Code` reads reachable from this walk** (silent wrong output if any is left): the leaf helpers the
  visitor calls (number, literal, enum, template literal checks), the loose fallback's read of the plain parse
  result, and the plain parse / union / class wrap results it embeds. 3e1 moved the typed-wire ones to `Src()`; this
  part replaces those `Src()` calls by listing the node. Solution: after the conversion no `.Code` read is left in
  the parse half of the three typed-wire files; re-check by searching them. The restore half's reads
  (`restoreArmReturn`, the kind-coverage test) are 3c2's.
- **Who converts the shared builders: this part (coordinator's decision, 2026-12-20).** The tuple build (and its
  optional and rest helpers), the compact object build, the index loop and the loose fallback serve both this walk
  and the typed restore walk (3c2), and the typed compact build serves 3d. This part converts them; the restore
  side's callers go through printing wrappers until 3c2 and 3d. Why: parse is the side whose prologues are real
  (statements, nested children); restore's are always empty, so the node shape is designed and proven on the side
  that uses it, and 3c2 then only drops its wrappers and builds its own result nodes. 3d's plan reads "3e3 converted
  the typed compact build".
- **`withMergedView` returns `(string, bool)`** and both walks call it with a closure. Solution: make it take any
  result type (a type parameter), so the parse call returns a node and the restore call site stays as written.
  Rejected: changing it to a no-result wrapper (edits 3c2's call site).
- **`bindBarePayload` / `bindArmPayload` read the arm's text.** They return a binding with no child in it. Solution:
  they stay string helpers; the parse arm is built as a node and printed at build time for them (kept print), then
  listed. No wrapper needed; restore keeps passing its text.
- **Restore walks are still in text mode** when this lands (restoreFromJsonClone until 3c2, compactFromJson until 3d,
  both later in the order). The shared builders then build a node inside a text-mode walk, and the wrapper prints it at
  once. Output is the same and the node dies with the call (no lifetime issue: nothing stores it). The extra node is a
  transition cost part 4 ends.
- **A prologue glued twice.** A node listed by two parents would print in two places; today each child's text is
  pasted once. Checked: the index loop writes each arm once per branch (the branches are exclusive), each union arm
  is written once. Solution: keep it so; the tree check's re-run and the new depth test catch a slip.
- **The loose fallback's trim and full stop.** It trims the plain code and adds a `;` unless it ends in `;` or `}`.
  Solution: 3b's trim step, then 3a's full stop form (coordinator's decisions, 2026-12-20: the full stop form is
  3a's, the trim step 3b's, both reused here). Trimmed empty → the pair is `(nil, v)` as today; trimming changes
  nothing → the plain node stays
  listed, the missing `;` as text after it; trimming changes the text → a text node of the trimmed text (keeps
  today's bytes; expected never to happen, since emitters write no edge spaces; the build may count it with a
  throwaway probe, and say so in the PR, but keeps the branch). Rejected: dropping the trim in phase A.
- **`typefunctions` changes daily.** Short PR, rebase often, comparison tool on the final tip.

No other blocker found. Checked: the disk cache stores rendered text (no format change); no marker API change; the
kind visitor stays one switch (only its return type changes; the kind-coverage test reads `ok` only on the parse
side); no docs page.

## Design

### End state of this part

- **The pair is one small value**, `wireRead` in `typed_wire.go`: a prologue node (`nil` = no statements) and the
  value, an `RTCode` (a text node for what mion writes, the walker's node for a dependency call). 3c2 (its typed
  restore walk and, if it wants, its `restoreChildToLocal`) and 3d use the same value.
- **Callbacks of the shared builders** take `(child, accessor)` and return `(wireRead, ok)`. Tuple build: `wireRead`
  (prologue, tuple local), changed, ok; compact object build: `wireRead`, ok; index loop: `RTCode` statements, ok;
  loose fallback: `wireRead`, ok.
- **Printing wrappers for the restore side**, each a few lines: `textWireChild` adapts a restore text callback (nil
  prologue), the wrapper calls the node form and prints. Wrappers: `emitTypedWireTupleBuild`,
  `emitTypedCompactObjectBuild`, `emitTypedWireIndexLoop`, `emitTypedWireLooseFallback`, `typedClassResult`; 3c2
  and 3d move their call sites and delete them. `brandValue` prints `brandValueCode` for the plain parse and restore
  callers; part 4 deletes it. `asTypeOf` lost its last caller and is gone.
- **The visitor and every parse-half helper** return `(pair, ok)` and build their prologue with the part 2 builder
  (`codeBuilder`): finished text with `text`, a child's prologue or a listed leaf node with `code`, the result with
  `done`. Leaf checks written here are text nodes; leaf checks from parse.go (number, literal, enum, template
  literal) are listed as the node they return (`AsNode`), no print. Post-constraint checks are text pieces if 3e1
  left those helpers returning strings, children if it made them return code results.
- **Text reads stay, on printed text, at build time:**
  - dead-binding checks print the same text they search today (`prologue + expr`, or the whole arm or index-arm
    code) and search it; do not narrow what is searched, so the decision is byte-identical by construction;
  - emptiness tests become `prologue == nil`; `value == elVar` and `value == accessor` compare `value.Src()`;
  - `brandValueCode`'s `plainPath` test reads `value.Src()` (5a).
- **The entry** builds the code result from the pair: no prologue and the value is `v` → empty statements; no
  prologue → the value; else a node `prologue + "return " + value + cast + ";"` (`RB`).
- **The typed union parse arms** build each arm as a node; the all-scalar label block is text; the object arms run
  under the generic `withMergedView`.
- **The loose fallback** lists the plain parse result as a child (trim rule in Blockers) after the `let u0: any = v;`
  text.

### Stages, each leaving the tree working and byte-identical

1. Confirm the `safeChildExpr` reads and 3e1's pin test (Blockers); fix in its own commit if either drifted.
2. Add the pair value and convert the shared builders to node form, with the restore printing wrappers and the
   generic `withMergedView`. Parse callers temporarily wrap their text into the pair. Comparison tool on a sample.
3. Convert the parse half: visitor, child compiler, post-constraints, object, array, Set, Map, class, compact object
   parse, typed union parse and arms, loose fallback. Parse-side wraps from stage 2 go.
4. Tests (below), the comparison tool on the final rebased tip, both simplification passes.

## Tests

Go unit tests in `typefunctions`; no marker API change, so no paired `getRunTypeId` tests.

- **The whole package suite with the tree check on** (part 2's `TestMain` hooks): every typed-input parse fixture
  now builds real trees; the check fails on a child printed but not listed, a node printing `""`, or a re-run that
  differs.
- **Depth test, new** (`TestTypedParseNodes_ListTheirChildren`, the tree check's blind spot): typedInput parse in
  all 8 parse families, parse added to the lost-frame list, of `deep` (`{a: {b: number}[]}`, depth 6), a tuple with
  optional and rest slots (6), a record with an index signature (9), a circular tree (4), a registry class through
  the loose fallback (5), and two discriminated unions under scriptc (5, 6). Each fails on a lost frame, a glued
  node printed outside the tree, or a tree shallower than its minimum. Seen failing on 7abce0a, with the array's
  prologue pasted back, and with a dependency value pasted as text. `rec` itself stays out: its pattern arm behind
  a non-empty catch-all is compiled, never written.
- **Dependency child keeps its call**: 3e1's pin test (typedInput parse of `{a: Rec}` keeps `ctxFn0(v.a)`) still
  passes once this walk lists nodes.
- **Lifetime shapes**: the parse row gains a `typedInputScriptc` variant (typed union arms and the registered
  class serializer); its minimum depths rise to 10 (walker) and 12 (graph), since typed input now builds trees.
- **Restore wrappers**: no new test; the typed restore fixtures (`typed_wire_test.go`, the clone and compact restore
  tests) and the comparison tool prove them.
- **Kind coverage test** for the typed visitors: updated for the new return shape; still fails on a missing kind.

Proof of byte identity: `pnpm miondevx core output-compare` against the base after the final rebase, every emit
mode and target, summary pasted in the PR.

## Docs

None, because generated output and user-facing behavior do not change.

## Fuzzing

None: no new behavior. The comparison tool is the oracle (whole output, every mode).

## Out of scope

- Parse core and node mode on: 3e1. Parse unions (`parse_union*.go`): 3e2; this part lists `emitUnionParse`'s
  result as a child in whatever form it comes.
- The typed restore walk (`typedWireRestoreVisitor`, restore arms, restore fallback, the typed compact restore and
  their call sites): 3c2 (the old typed restore part, folded into it). Compact's own call sites: 3d. This part only
  gives them printing wrappers.

- `safeChildExpr`'s node form: 3f; its reads and pin test: 3e1; its other callers: 3c1, 3d, 3c2. The dependency
  path wrapper: 3b.
- Class serializer helpers: node forms from 3b (scriptc rebuild / restore), 3f (`classDeserializeExpr`) and 3g
  (class handler and serializer). Their results are listed as the value here.
- Dead-binding checks, `plainPath`, the trim, `addFullStop`: 5a / 5b. The expression as an accessor node: 5a / 5b.
- TS marks on the typed walk: 7f.
- Deleting the printing wrappers and `RTCode.Code`: part 4.

## Limits

- The value is a `src`-only node, so phase A cannot answer "does this prologue read `el0`" from the tree; it prints
  and searches, as today.
- Restore families still in text mode pay one node and one print per shared builder call until 3c2 and 3d.

## Done when

- The typed parse walk returns nodes from every arm and helper; no `.Code` read and no pasted child text is left in
  the parse half of the three typed-wire files; the shared builders take and return the pair value.
- The restore side compiles unchanged through printing wrappers.
- `safeChildExpr` reads its child through the reader methods, pinned by 3e1's dependency test.

- The package tests pass with the tree check on, the new depth test passes, and the lifetime shapes cover the typed
  walk.
- The comparison tool shows no byte changed, every emit mode and target, on the final rebased tip.
- `pnpm run lint` and `pnpm run format` clean.
- The simplify-comments pass ran on every touched source file, committed on its own (no page touched, so no
  simplify-docs pass).
