---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-20
---

# Generated code as nodes, part 5a1: statement-shape fields on the node

## Size

`complex`: one PR in one area (`cachegen/typefunctions` and its node package), no output change, but it adds facts
to the node type every family builds on (a new part of the abstraction), changes the `Finalize` contract of every
family, touches about 90 decision sites across about 15 files, and extends the tree check with a fact oracle.
Mostly mechanical once the node facts exist: each site swaps a read of printed text for a read of a field.

Final: `complex`, as planned. The guard became simpler than planned (a node is the block or has no guard); two
producers the Go tests never reached (tuple restores inside a union) were found by the comparison tool and fixed.

## Status

Part 5a1 of the `feature-generated-code-ast` umbrella, the first part of phase B. The umbrella's 5a was split by
the coordinator (decision C11, 2026-12-20): 5a1 (this part, statement shape) and 5a2 (accessor facts, after 5b2).

- Waits for part 4 (every family on nodes, `RTCode` holding only a node, one walker mode, no printing wrapper), and through
  it for every part 3 piece (3h, 3a, 3g, 3b, 3f, 3c1, 3e1, 3e2, 3e3, 3c2, 3d).
- Phase B order (coordinator and owner, C37): 5a1 → 5c1 → 5b1a → 5b1b → 5b2 → 5a2 → 5c2 → 5e. 5d and 5f are
  independent.
- Must not run beside 5c1, 5b1a, 5b1b, 5b2 or 5a2: they edit the same node file, `walker.go`, the typed-wire
  builders and the union files.

## Problem

After phase A every emitter returns a node, but parents still decide things by printing a child at build time and
reading the text: does it end in `;`, is it exactly `true`, is it exactly the accessor I gave it, does it open with
the guard I am about to write, does it end with `return true`. The emitter that built the child already knew each of
these. Reading them back is the owner's rule broken ("never a regex or text search to read or change source code,
generated or handwritten"), and each read pastes printed text where a child should be listed, so later passes
cannot walk into it.

Tiny examples of the reads, all on main at eff0b4c (paths under `ts-go-runtypes/pkg/cachegen/typefunctions/`):

- the walker's root wrap: `child + missingFullStop(child.Src()) + " return v"`: looks at the last byte;
- `ValidateEmitter.Finalize`: `code == "" || code == "true" || code == "return true"` decides the noop;
- unknown keys' array: `if expr == elemVar { return v + ".slice()" }`: the child came back as its own accessor;
- the decode union: `strings.HasPrefix(code, "if (Array.isArray(v)) {") && closesAtEnd(...)`: the member restore
  already carries the kind guard, so it is not wrapped twice.

After this part each of those facts is a field set when the node is built, and the reads are gone. Output stays
byte for byte the same (phase B rule).

## Context

### The model after part 4 (what this part starts from)

- **The node** (part 2, moved to its own small package by 3h): a print function or plain text, its listed children,
  and its kept first print. `textNode("")` is nil, so empty means no node. One builder (`text`, `code`, `done`) and
  `wrapped` glue text pieces and children; the print only joins. A node lives inside one `Compile`.
- **`RTCode`** is `{Type, Node}`; readers `Src()` and `IsEmpty()` (a nil check). The code type (expression,
  statements, return block, not supported) stays beside the node.
- **The statement join node forms** (3a, decision C3): `joinStatementCodes` (skip empty parts, add `;` between two
  parts unless the left one ends in `;`), `endStatementCode` (add `;` unless it ends in `;`), `fullStopCode` (add `;`
  unless it ends in `;` or `}`) and a trim step (`strings.TrimSpace` on a child: the child as is when nothing
  trims, else a text node of the trimmed print). Each decides by printing the child at build time.
- **The tree check** (package `TestMain`): every `Compile` asserts each print prints exactly the children
  it lists, a re-print equals the kept print, no node prints `""`. Since part 4 it runs on every `Compile` the package
  tests make. The lifetime test watches one row per family (3h made it a table).
- `Compile` prints the kept root result into `Walker.Code`, drops the tree, then calls the family's
  `Finalize(code string) (string, bool)` on the text, then the parse path pass and the circular guard (text, 5b2).

### Every read this part removes (main at eff0b4c; re-check each on the part 4 tip)

Counts are of the call sites before part 3; after it most go through 3a's node forms, so one change in the node
file covers many.

1. **End of a statement** (about 47 full stop (`fullStopCode`), 20 `joinStatementCodes`, 5 `endStatementCode`,
   5 `missingFullStop` call sites, in the walker, validate, validation errors, JSON prepare / restore / clone
   restore, parse and its unions, union flat, typed wire, class serializer, format transform). Each reads the last
   byte of a child's print. `missingFullStop` / `fullStopCode` answer "ends in `;` or `}`"; `endStatementCode` /
   `joinStatementCodes` answer "ends in `;`". Re-check: find references of the four names.
2. **Constant `true` / `false`.**
   - `andSplice` (validate constraints): a base printing `""` or `true` is replaced by the check.
   - `tryInlineLeafValidateCheck` (JSON union dispatch): a validate leaf printing `""`, `true` or `false` is not
     inlined.
   - Producers: validate's `any` / `unknown` / `void`-like arms (`textNode("true")`, two sites) and `never`-like arms
     (`textNode("false")`, three sites). Re-check: search validate for text nodes of those two words.
3. **Noop body in `Finalize`.** validate: `""`, `true`, `return true` → noop `return true`. Validation errors:
   `TrimSpace(code) == ""` → `return er`. The JSON families, parse, unknown keys and format transform: `""` or
   `return v` → noop `return v`. JSON schema and class serializer registration: never noop.
4. **Identity: the child came back as its own accessor.** The child primitive (`safeChildCode`, 3f)
   returns the accessor itself when the child adds nothing; unknown keys' `elementCode` also returns it for a shared
   slot. Parents then compare the result with that accessor: about 20 sites (`expr == elemVar`, `expr != accessor`,
   `expr == read`, `prop.expr != prop.accessor`, `candExpr != accessor`, `expr == narrowed` in `safeMemberCode`) in
   the clone encoder, unknown keys, JSON compact and the typed-wire builders (where 3e3 kept `expr == elVar` and
   `expr == accessor` as text compares on `wireRead`'s expression). Re-check: find the comparisons against the
   accessor passed to the primitive in each caller.
5. **Guard apart from body.**
   - The decode union (`union_flat.go`, restore of an atomic member): skips its own kind guard when the member's
     restore is exactly one block `if (<the same guard>) {…}` (prefix test plus `closesAtEnd`, a brace scanner).
   - `allGuarded` (`json_restore.go`, tuple restore): skips the tuple guard when every part opens with
     `if (<tuple guard>) {` (prefix only).
   - Producers that open with an array guard: the shared element loop, the Map / Set restores, the tuple restores,
     the clone restore array / tuple / Map / Set, the typed-wire array / Set / tuple builders, compact restore (about
     15 sites writing `"if (Array.isArray(" + v + ")) {"`).
6. **Trailing `return true`** (validate tuple): a rest member's block has its trailing `return true` stripped
   (`stripTrailingReturnTrue`, `TrimRight` then `HasSuffix`) and the rest is pasted as text. Not named in C11's
   list, but it is a statement-shape read and not an accessor fact, so it belongs here.
7. **Trims on a child** (`strings.TrimSpace`): clone restore (3 sites), the typed-wire loose fallback, union flat
   (8 sites), validation errors' `Finalize`. The walker's hoist trim (`wrapAsCtxFn`) is 5b1a's (C11).
8. **The scriptc class cut**: done in part 4. The typed-result root of a scriptc class builds its structural child,
   then `return des(v);`, as nodes with no cut. Only the structural child's full stop still reads its print.

### Facts measured for this plan (2026-12-20, main at eff0b4c)

Method: a probe through Go's `-overlay` flag (copies of the emitter files with counters at each read, nothing in the
tree edited), run over `go test ./pkg/cachegen/typefunctions/` and `go test ./pkg/compiler/resolver/
./pkg/compiler/entrymodules/`. Re-run the same way: copy the files to a scratch dir, add a probe function that
appends a line to a file named by an env var, map the copies in an overlay JSON, run `go test -overlay <json>`.

- **No compiled child result starts or ends with whitespace.** 99,516 frame results checked at the walker's frame
  pop (7,962 package tests + 91,554 resolver tests), zero with edge whitespace. Every trim site (items 7) ran
  (about 13,000 calls), and none changed its input, except one walker hoist call on a hand-built `"  "` in a test
  (5b1a's site, not this part's).
- **The rest strip always finds its suffix exactly.** 454 calls; the block always ends in `return true` with nothing
  after, so the `TrimRight` never changed the text.
- **No non-empty child prints exactly its accessor.** About 13,100 primitive calls: every identity answer came from
  the empty child. `safeMemberCode`'s narrowed compare: 238 hits, all from an empty child.
- **`Finalize` noop shapes seen:** validate `return true` (31), validate bare `true` (12, hand-built test walkers
  whose root returned nothing, so the body is a lower frame's constant), validate empty (67). No body printed
  `return v` in any family (zero hits), but the check stays: the shape is reachable in principle (an identity result
  at the root).
- **Guard reads:** the decode union strip fired 3 times (an array member rebuild opening with `if
  (Array.isArray(v)) {` and closing at the end); no prefix-only case. `allGuarded`: 13 true, 72 false, every true
  case the short rest element loop.
- **Constants in the inline leaf check:** no `true` / `false` leaf was rejected in the corpus (the kinds that produce
  them are excluded up front), but the check stays as a field read.

### Todo check (main at e1ead39, after part 4)

- Every site above is still there. All statement ends go through the three join forms in `codenode.go` and the
  walker's three `missingFullStop` calls. Identity compares: 20 (unknown keys 5, clone encoder 5, compact 1, typed
  wire 9). Trims: union flat 8, clone restore 3, typed wire loose fallback 1, validation errors' `Finalize`.
- Four more reads sit behind the clone restore trims: `code.Src() == ""` in `restoreChildRead`, the array restore,
  the tuple restore and the merged-prop restore. With the trims gone they are empty checks (`IsEmpty`).
- The bare `true` validate noop is now reached only by the resolver's noop agreement test (12 hits): a root whose
  own result is empty (an optional `any` property), so the body is its child's constant.
- Kept here, owned later: the inline leaf check still pastes its leaf's print into the union dispatch guards, which
  are text end to end; 5c1 already lists it (no reference can sit in it).
- Measured on the package tests: 69,182 nodes open with `if (<condition>) {`, from 60+ producers in every family.
  The tree-wide "opens with a guard ⇔ lead guard" check would force them all onto the constructor, so the converse
  is checked where a parent reads the guard (approved by the coordinator).

### Decisions that bind this part

- Phase B rule: output byte for byte the same, proven by the part 1 comparison tool after the final rebase (C10).
- Facts a parent reads are node fields, set when the node is built (umbrella design: "noop, ends with a statement,
  guard kept apart from the body").
- C11: a plain text leaf records its end fact when built, from the last byte of the text the builder itself was
  given, never a child's print; that byte check lives only in the node file. `formats/string/domain.go`'s own
  `joinStatements` is not a site. The `wrapAsCtxFn` trim is 5b1a's.
- C13: every build-time "print a child and paste it as text" behind a read this part removes becomes a listed child
  in this part. 5c1 starts by checking that no paste is left on the paths it relies on.
- The visitor rule does not apply: the facts have no kind switch; no `EmitVisitor` changes shape.
- Code style: "code mion generates: never read it back" (`.agents/docs/code-style.md`) is what this part meets.

### Options rejected

- **Keep the facts on `RTCode` instead of the node.** `RTCode` is copied by value and rebuilt at every glue; a fact
  on it is lost by any helper that rewraps, silently. The node is what parents list, so the fact travels with it.
  The umbrella's design says node fields.
- **Derive every fact from a leaf's text in the node file** (constant from "text is `true`", guard from "text
  starts with `if (`"). Only the end byte is allowed that way (C11): it is one byte of text the builder was handed.
  The others would be text searches under a new name. Producers say them through constructors.
- **Pass the facts by hand on side values** (a struct beside each child): weighed and rejected by the owner for
  phase B (a missed merge fails silently).
- **A structural trim** (rebuild a node with its edge text pieces trimmed). Builds machinery for a case that never
  occurs (facts above). Rejected in favour of a recorded invariant (Design).
- **Panic in production when a child has edge whitespace.** Turns a harmless extra space into a broken user build.
  The invariant is enforced in tests and by the comparison tool instead.
- **Delete `Finalize`'s `return v` and validate's bare `true` checks because the corpus never hits them** (or hits
  them only from test walkers). That changes a decision for shapes the corpus does not reach; phase B changes no
  decision. They read fields.

## Blockers

- **Part 4 must be merged.** Every read assumes nodes everywhere. Solution: the umbrella order; first stage
  re-checks the site list on the part 4 tip.
- **A missed producer is a silent byte change.** If one emitter writes `true`, an accessor, or an `if (G) {` block
  without the constructor that sets the fact, the parent's decision flips. Solution, three layers:
  1. a **fact oracle in the tree check** (test only, may read text: it is the oracle, as 5c2's scanner is): for
     every node, the end fact equals the class of the print's last byte; print `true` / `false` ⇔ the constant fact;
     print `return true` ⇔ "returns true"; a node with a guard prints exactly one block `if (guard) {…}`; a node
     with a "head before return true" prints exactly its head plus its tail; an identity node prints exactly its
     accessor. The converse of the guard (a block built without the constructor) is checked where a parent reads
     the guard: a test hook (nil in production) records each guard read and each head read, and the tree check
     answers them again from the print once the tree is printed. The brace scanner (`closesAtEnd`) moves from
     `union_flat.go` into the test file, its only caller then;
  2. a **dual-answer probe during development** (uncommitted, through `-overlay`, as part 2's kept print recorder
     was): each decision site computes the old text answer beside the field answer and panics on a difference;
     run the package and resolver Go tests under it. This catches the one converse the oracle cannot (a non-identity
     node printing exactly the accessor the parent compares with). State the run and its counts in the PR;
  3. the comparison tool on the whole corpus, every emit mode and target.
- **Typed output carries `tsMark` bytes.** A child ending in a marked span (`…\x02 as T\x02`) ends in `\x02`, so
  today it gets a `;`. Solution: the end fact is the last byte of the builder's own text, marks included: same answer
  by construction. Facts never strip marks.
- **The trims may matter on an unseen shape.** Solution: none of the 99,516 results had edge whitespace (facts), and
  no emitter outside validate writes a newline. The tree check asserts no compiled child result starts or ends with
  whitespace (a test hook at the frame pop, nil in production, as part 2's hooks), and the comparison tool covers
  the suites. Limits names the residual effect (an extra harmless space, never a broken output).
- **`Finalize` reads the body after the tree is dropped.** Solution: the root's facts are a small value (empty,
  constant true, returns true, returns the input) taken before the drop; `Finalize` gets that value, not the text.
  The lifetime rule holds: no node outlives `Compile`.
- **Wrapped or narrowed accessors.** `safeMemberCode` calls the primitive with `accessor!` (the `!` a TS-only mark)
  and returns the plain accessor when the child came back as `accessor!`; unknown keys compares with the
  `!`-narrowed accessor; the clone wraps the expression in `[i, …]` before one compare. Solution: identity is a fact
  of the result node ("this is the accessor I was given"), so any wrap produces a non-identity node and every
  compare keeps today's answer; the narrowing case returns an identity node of the plain accessor.
- **`wireRead`'s expression is a node after part 4.** Solution: the identity fact rides on that value node, built
  as an identity wherever a read keeps the accessor as it is (`identityRead`).
- **Node memory.** Part 2 measured kept prints and node counts; every node now carries facts. Solution: the end class
  and the value shape are one byte each; the rare facts (guard text, head node, identity) sit behind one
  optional pointer, nil on most nodes. State `unsafe.Sizeof` of the node before and after in the PR. Shipped: the
  node had no padding to fill (48 bytes), so adding the pointer made it 64. The glue's join closure became a small
  struct of its texts and children, and the test-only custom print moved behind the rare pointer: 40 bytes, the
  same 48-byte allocation as main, and a glued node allocates 16 bytes less than on main (see Result).

No other blocker found. Checked: no package outside `typefunctions` reads these decisions; the disk cache stores
text only; no marker API change (no paired `getRunTypeId` tests); no docs page describes the internal form.

## Design

### End state

- **The node carries statement-shape facts**, set when it is built, never derived from a print:
  - **end**: ends in `;`, ends in `}`, or ends in something else. A text node takes it from the last byte of its own
    text (the one byte check, in the node file). A glued node takes it from its last text piece when that piece is
    not empty, else from its last listed child. Exact by construction: a node's print ends with its last non-empty
    piece or its last child's print.
  - **value shape**: none, constant `true`, constant `false`, identity (it is the accessor it was given, kept with
    the accessor), returns `true`, returns the input. Set by constructors only: a constant constructor, an identity
    constructor, the root wrap (`return ` around a constant `true` child is "returns true", around an identity child
    is "returns the input"), and the return-true block below with nothing before its tail.
  - **guard**: the condition of the `if (G) {…}` block the node is, nothing else around it. Set only by the
    guarded-block constructor (condition, body). No reader needs a guard that only starts a node, so a glue never
    takes one from its first child.
  - **head before `return true`**: for a return block built as checks then `return true`, the node of what comes
    before the tail. Set by a return-true block constructor in validate.
- **The statement join node forms read the end fact:** `fullStopCode` writes `;` unless the child ends in `;` or `}`;
  `endStatementCode` and `joinStatementCodes` unless it ends in `;`; the walker's root wrap and statement
  reconciliation the same. No print at build time; the child is listed, as it already is.
- **`Finalize` takes the root's shape, not its text.** Each family answers from the shape (empty, constant true,
  returns true, returns the input) the same noop it answers from the text today; the trim in validation errors goes
  (empty is "no node"; no node prints whitespace only). JSON schema and class serializer registration stay never
  noop. The interface comment in `emitter.go` says what the shape means.
- **Identity compares read the fact.** The child primitive returns an identity node of the accessor when the child
  is empty; `elementCode`'s shared slot does the same; `safeMemberCode` turns an identity of `accessor!` into an
  identity of `accessor`. Every other value that is an accessor left as it is (leaf reads, `wireRead` defaults, Map
  entries, tuple slots with no child, shared copies) is built as an identity too. Every `expr == accessor` / `!=`
  becomes "is an identity of accessor" / "is not": the fact keeps the accessor, since a lower frame may hand back the
  identity of another one.
- **Guards read the fact.** Producers of `Array.isArray(v)` blocks a parent may read (the shared element loop, the
  Map and Set restores, the clone restores of arrays, Maps, Sets and tuples, the compact object restore, both tuple
  restore wraps, the fixed-length one included) use the guarded-block constructor. The comparison tool found the
  two tuple ones; the Go tests had no union holding a tuple, so a test now pins it. The decode union and
  `allGuarded` both ask "is this part exactly the block under my guard": the guard strings the emitters built,
  never a print. `allGuarded` used to test the prefix only; on every read the prefix answer and the whole-block
  answer agree (probe), so both read the same fact.
- **The rest strip reads the head.** Validate's tuple lists the rest member's head node, then writes its `\n`; the
  head is exactly today's stripped text. A CodeRB rest member without a head (none found) is listed whole, as today
  the unchanged text was pasted.
- **Constants read the fact.** `andSplice` replaces a base that is empty or constant `true`; the inline leaf check
  refuses empty, constant `true` or constant `false`.
- **No trims.** The trim step and every `strings.TrimSpace` on a child go; the child is listed as is.
- **No pastes behind these reads** (C13): every child the removed reads printed is now listed by its parent.
- After this part no build-time `Src()` remains for these reads. The ones left are 5a2's (accessor facts,
  `spellsIdentifier`, the binding-use checks), 5b1a's (the hoist trim and hoisted bodies) and 5c1's (context items).
  Count them in the PR so 5c1 starts from the list.

### Stages (commits; each leaves the tree green and the output unchanged)

1. **Spec check.** Re-check every site in Context on the part 4 tip; fold differences into this todo. Re-run the
   probe facts on the tip if any site moved.
2. **Facts on the node.** The end fact (text node and glue), the value shape, guard and head, their
   constructors, node unit tests, and the fact oracle in the tree check plus the frame-pop whitespace hook. Nothing
   reads them yet; the oracle runs on every package test and must be green before any read moves (a red oracle
   names the producer to fix).
3. **Statement ends.** The join node forms and the walker read the end fact. The print at build time goes.
4. **Constants and `Finalize`.** Constructors at validate's constant arms and the root wrap; `andSplice`, the inline
   leaf check and every `Finalize` read the shape.
5. **Identity.** The primitive and `elementCode` build identity nodes; every accessor compare reads the fact, the
   `wireRead` values included.
6. **Guards and the rest strip.** Guarded-block constructor at every producer; the decode union and `allGuarded`
   read guards; the return-true block in validate and the tuple lists the head. `closesAtEnd` and
   `stripTrailingReturnTrue` leave production (the scanner moves to the oracle). The guard and head read hooks.
7. **Trims go**; the children they printed are listed. The lost-frame check counts a frame reached through its head,
   and a dropped constant `true` as not lost.
8. **Proof.** The dual-answer probe run (counts in the PR), the comparison tool after the final rebase (full run,
   every emit mode and target), the node size before and after, the count of build-time `Src()` reads left.

## Tests

- **Node unit tests** (Go, node package): end fact of a text node for `;`, `}`, other and a trailing `\x02`; of a
  glue whose last piece is empty (from the child) or not; value shape and guard through each constructor, and no
  guard on a glue around the block; identity of a narrowed accessor.
- **Fact oracle** (Go, tree check, every `Compile` in the package tests): the assertions in Blockers. Seen failing on
  purpose: build one validate `true` with a plain text node, watch the oracle name it; restore.
- **Whitespace hook** (Go, tree check): no frame result starts or ends with whitespace. Seen failing with a test
  emitter that returns `" x"`.
- **Pins for the rare branches** (Go, written first against the part 4 tip, green before and after): validate
  `Finalize` on a body that is a lower frame's constant `true`; the decode union of `number[] | string` style member
  whose rebuild opens with its kind guard (the strip fires); a tuple with a short rest (`allGuarded` true) and one
  without; the inline leaf refusing a constant.
- Every `typefunctions`, resolver and entry module Go test passes; the JS suites pass on a bootstrapped host
  (`pnpm test`); output unchanged, so no assertion moves.
- The part 1 comparison tool, full run after the final rebase: no byte changed, every emit mode and target.
- No marker API change, so no paired `getRunTypeId` tests. Run the add-diagnostic checklist before editing
  `typefunctions/` (emit arms change how they decide, not what they emit).

## Docs

None, because generated output and every user-facing behaviour stay the same, and no page describes the internal
code form. Agent docs: if `typefunctions/AGENTS.md` or `.agents/docs/architecture.md` says a parent may print a
child to decide, reword it to "read the node's facts".

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

None new: output is byte-identical and the comparison tool is the oracle; the fact oracle runs on every package
test. The generated-code oracle (`GC-GUARD`) and fuzz lanes run unchanged.

## Out of scope

- Accessor facts: `plainPath`, the trailing `!` (`TsText(v)` in the clone encoder), the binding-use checks
  (`strings.Contains(…, elVar)`), `spellsIdentifier`, the dependency value's `]` check, `isSimpleIdentifier`: part 5a2.
- Hoisted declarations and references, `liveIn`, the format methods returning nodes, the factory level: part 5c1.
- Accessors as values, ctx fn parameters, the `wrapAsCtxFn` trim: parts 5b1a and 5b1b. Error paths, the parse path
  pass and its placeholders: part 5b2.
- Type module names as reference nodes, the `*RefsIn` scanners: part 5c2. The run-types import scan: part 5e.
- `formats/string/domain.go`'s own `joinStatements` (it joins format text, not children): not a site (C11).
- Types on nodes: part 6 onward.

## Limits

- The whitespace invariant is proven on the Go test corpus and the comparison tool's suites. A shape neither reaches
  whose child starts or ends with whitespace would now keep that whitespace: valid JS with one extra space, never a
  broken function.
- The identity fact cannot be checked from the tree alone in the converse direction (a non-identity child that
  prints exactly the accessor); the development probe and the comparison tool are its proof. The corpus has none.
- The end fact still describes text: a leaf's last byte. Part 6 onward may replace leaf text with typed nodes; the
  fact then comes from the node kind.

## Done when

- The node carries the end fact, the value shape, the guard and the head before `return true`, all set at
  build time; the only text check behind them is the end byte of a text node's own text, in the node file.
- No build-time print remains for: statement ends (join forms, full stop, walker), constants (`andSplice`, inline
  leaf), `Finalize` noops (every family; `Finalize` takes the root's shape), identity compares, the decode union guard
  strip, `allGuarded`, the rest strip; `closesAtEnd` and `stripTrailingReturnTrue` have no production caller; no
  `strings.TrimSpace` on a child and no trim step remain.
- Every child those reads printed is a listed child (C13).
- The fact oracle and the whitespace hook run on every package `Compile` and were each seen failing on purpose.
- The comparison tool, full run after the final rebase, shows no byte changed; its summary, the dual-answer probe
  counts, the node size before and after and the count of build-time `Src()` reads left are in the PR description;
  all Go and JS tests pass.
- Part 5a1 is ticked in the umbrella and this todo is in `docs/done/`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.

## Result

- **Comparison tool** (`pnpm miondevx core output-compare`, after the final rebase): `SAME: 32 runs`. Its first run
  found tuple restores inside decode unions printing a second `if (Array.isArray(v))`; fixed and pinned.
- **Dual-answer probe** (every Go test, old text read and new fact read side by side): full stop 351335, statement
  end 27629, `Finalize` 82765, guard 1083 (whole block and prefix agree), head 461, identity 24296, inline leaf 568,
  splice 139. Zero differences after the typed Set fix (2 identity differences before it). The child trim never
  trimmed anything.
- **Lost frames** with validate forced in: main 95, branch 31 (30 are the propertyNames key check, part 5c1's; 1 is
  the pasted-child unit test).
- **Node size**: `unsafe.Sizeof` 48 on main, 64 with the rare pointer added as is, 40 shipped (48-byte class).
- **Memory**, 10 interleaved rounds of `BenchmarkRender` + `BenchmarkRenderParallel`, main vs branch (Intel Xeon
  2.30GHz, 4 cores, load 1.5 to 2.3): B/op +0.05% (validate p=0.023, others not significant), allocs/op +1.04%
  (the rare facts), peak-live and time not significant (noise ±40% and ±15%).
- **Build-time `Src()` reads left: 30 call sites.** 5a2 (20): `spellsIdentifier` (validate 2, validation errors 2),
  `plainPath`, `isSimpleIdentifier`, the binding-use checks (typed wire 10, typed wire union 4). 5b1a (3): the
  context-function trim in the walker, two hoisted bodies in the prepare clone. 5c1 (7): the propertyNames context
  item, array and collection formats (4), the union format check, the inline leaf paste.
