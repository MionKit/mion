---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-20
---

# Generated code as nodes, part 3a: the validation errors family returns nodes

## Size

`complex`: one PR in one area (`cachegen/typefunctions`), output byte for byte the same, but it adds the shared node
helpers later families reuse (the statement join helpers), a test hook in the walker and a new tree
check that closes a blind spot of part 2's check, and about 66 result literals plus about 48 child text reads to convert
by hand.

Final size `complex`, as planned: 18 files, one PR, the shared node helpers, the frame check and the emitter conversion.

## Status

Part 3a of the `feature-generated-code-ast` umbrella (phase A). Second in part 3's build order (coordinator's
decision, 2026-12-20: 3h -> 3a -> 3g -> 3b -> 3f -> 3c1 -> 3e1 -> 3e2 -> 3e3 -> 3c2 -> 3d -> 4, one part at a time).
Waits for 3h (the node type in its own package, the structural formats' node forms and the node-or-text format check
helper, the lifetime test as a table) and parts 0, 1 and 2, all done: part 2's node type, builder, `RTCode`
readers, walker node mode, tree check and lifetime test are the base. Siblings 3b, 3c1, 3c2, 3d, 3e1 to 3e3, 3f and
3g convert the other families one PR each. Part 4 removes the text mode once every family is on nodes.

## Problem

The validation errors family (`validationErrors`, `validationErrorsStrict`, `validationErrorsUnionKeys`: one
emitter, `ValidationErrorsEmitter`, three registry rows) still builds every result as a finished string and pastes
each child's string into its own. After part 2 the walker can build nodes, and validate does. This part makes the
validation errors emitter return `src`-only nodes from every arm and helper, turns its family option on, and proves
the output byte for byte the same with the part 1 comparison tool.

No user sees a change. Who notices if it goes wrong: every `createGetValidationErrorsFn` user (a wrong byte is a
wrong error list), and phase B, which walks the tree and needs every child listed.

## Context

### How the node model works (from part 2, as landed)

- A code node is either plain text or a print function plus the children it prints; it keeps its first print.
  Plain text `""` is no node (nil). `RTCode` is `{Code, Type, Node}`: a converted family fills `Node`, never `Code`.
  Every reader goes through `Src()` (print), `IsEmpty()` (no node and no text, decided without printing) and
  `AsNode()` (a text child becomes a text node).
- The builder (`codeBuilder` in `codenode.go`): `text(...)` writes finished text, `code(child)` lists a child at that
  point (an empty child is skipped), `done(type)` returns one glue node listing exactly the children written, or a
  plain text node when none was. `wrapped(before, child, after, type)` is the one-child form.
- The family option `returnsNodes` (`FamilyOptions`, `families.go`) tells the walker to build nodes for the
  dependency call, the root wrap, the statement end and the context function hoist. `Compile` prints the kept
  result once, then clears it (the lifetime rule: no node outlives `Compile`).
- Tests: `TestMain` of the package wires two hooks. The tree check runs on every node-mode `Compile` in the package
  tests: each print function prints exactly the children it lists, a re-run prints the kept text, no node prints
  `""`. The lifetime test watches every node of the trees of a deep dump with weak pointers and fails if one is
  still reachable after the print.
- Rule: every decision and side effect (local names, context items, pure fn use, dependency registration, path
  literals, diagnostics, branches) runs when the node is built, in today's order. The print only joins.
- Context items stay plain text in phase A (owner's decision, 2026-12-19).

### The validation errors family today

Measured on main at 439e8e9, file `validationerrors.go` (about 990 lines) unless named.

- Every arm returns statements (`CodeS`) that push errors into the third argument `er`; the walker appends
  `return er` at the root. Leaf arms are one `if (<bad>) <error call>` text each.
- The error call (`callRTErr`) is not plain text building: it registers the `newRunTypeErr` pure fn (a context item,
  first use only) and reads the current frame's static access path (`AccessPathLiteral`). Same for
  `callUnknownKeyErr` and `emitParentUnknownKeyErrors` (`unknownkeys_errors.go`, the strict key report).
- About 66 `RTCode{…}` literals and about 48 reads of a child's text (`childRT.Code`, `keyRT.Code`, `base.Code`,
  `arm.code`, …). Re-check: count `RTCode{` and `.Code` in the file.
- Arms that glue children: array, object (properties, then the index signatures, then the strict unknown key
  report), property (optional presence guard), index signatures (one loop, guarded arms), tuple, tuple member
  (rest loop, optional guard), Map, Set, and the constraint splices in `EmitConstraints` (format check,
  patternProperties, propertyNames, contains), each gated on the base kind guard and wrapped in the path push and
  pop (`wrapFormatCheckPath`, used only here). The format check comes from the format's errors check method; for
  the structural formats (array, Set, Map) it is a node holding the unique key since 3h.
- Arms that wrap a validate result: literal and template literal call validate's `emitLiteral` /
  `emitTemplateLiteralValidate` (already nodes since part 2) and paste `Src()` into `if (!(…)) <error>`.
- The union arm makes no child: it calls the plain, strict or union-keys validator through a cross-family dependency
  (`<hash>.fn(v)`). In the data-only case it returns its first member's compiled child as is.
- Text reads a child's result goes through today, each kept in phase A by printing at build time:
  - `joinStatements` (`walker.go`): adds `;` after each part except the last, unless it already ends with `;`.
    Used 10 times here: object children, object body, tuple body, every constraint splice, the path pop. Also
    used by json_prepare and json_restore (3b), union_flat and union_flat_layout (3b, 3c2) and formattransform (3g).
    It writes each `;` through `endStatement` (adds `;` unless the text already ends with `;`).
  - `addFullStop`: Map key / value and Set item add `;` unless the text ends with `;` or `}`. Shared: parse (3e1)
    calls it 19 times, the JSON families (3b and later) too.
  - `spellsIdentifier`: the Map arm writes `const k = entry[0]` only when the key check names `k`.
  - The walker's statement end (`handleCodeInterpolation`, statement into statement and the root): reads the child's
    last byte. In this family every child frame takes that path, so every subtree is printed at build time once,
    and the root print reuses the kept prints.
- Everything after the print stays text: `Finalize` (noop when the trimmed body is empty), the circular guard, the
  parse path pass, the wrap. `EmitDependencyCall` and `EmitCircularGuard` stay strings; the walker turns the
  dependency call into a text node in node mode.
- The walker paths this family reaches are all node-ready already: it is not a typed-wire family (no
  `inlineFrame` / `looseFrame`) and does not prefix dependency paths (no `wrapDepCallPath`). Re-check: its
  `FamilyOptions` sets only `keyCheck`.
- The helpers this family's walk reaches outside its own file compile no child and read no child result: the
  unknown key helpers (`unknownkeys_shared.go`, `unknownkeys_errors.go`), the index signature ordering and key
  guards (`kinds.go`), `containsLoop` (`validate.go`), `unsafeKeyCheck`, `objectHasIndexSignature`. Re-check: search
  those for `CompileChild` and `.Code`. So no unconverted helper of another family sees a node child from this
  walk (the silent risk below is all inside this family's own files).
- Nobody outside the family reads its results as text: `callRTErr` and the emit functions are called only from
  `validationerrors.go` and `unknownkeys_errors.go`. Package tests read its output through `Compile` or
  `IsEmpty()` (the kind rows test), never `.Code`. Re-check: search for `callRTErr`, the `emit…ValidationErrors`
  names and `ValidationErrorsEmitter` outside those files.
- The comparison tool does not cover inline TypeScript in Go tests. Several Go tests assert this family's exact
  output (`validationerrors_test.go`, `union_verr_variant_test.go`, the property, index signature, number mode,
  unsafe key and user string tests): they are the second byte check.

### Decisions from the umbrella, part 2 and the coordinator that bind this part

- Phase A nodes hold `src` only: no node field, no optimisation, no text scanner removed. A pure conversion the
  comparison tool proves.
- A node keeps its children, never a child's text pasted in.
- Spacing and `;` are the emitter's: the join adds nothing.
- The code type stays beside the node.
- Speed was judged once, in part 2, for the whole migration (owner's go, 2026-12-20). A family PR does not
  re-measure (Out of scope).
- Shared helper convention (coordinator's decision for every part 3, 2026-12-20): a shared string helper converts
  with the first part whose walk reaches it. It gets a node-returning form, and the old string form stays as a
  one-line printing wrapper for callers in families not yet converted; part 4 deletes every wrapper. Never edit a
  sibling family's call sites ahead of its own part. Each part moves the `.Code` reads it can reach to the reader
  methods (a missed one is silent wrong output), no package-wide sweep.
- Statement join helpers (coordinator's decision, 2026-12-20): 3a, the first part to reach `joinStatements`, adds the
  node forms of `joinStatements`, `endStatement` and `addFullStop` in `codenode.go`. 3g, 3b and every later part reuse
  them; none adds a second copy. The trim step (`strings.TrimSpace` on a child) goes to 3b, its first caller
  (coordinator, 2026-12-20, at 3a's plan review: 3a has no caller for it).
- Format checks (owner's decision on 3h, 2026-12-20): the structural formats have a node form of the validation
  errors check, so the unique key's nodes stay in the tree. 3h added the node-or-text helper validate reads through;
  this family reads its format check through that helper's validation errors twin.

## Todo check (against main at 85c01c0, range c9f40eb..85c01c0)

Only 3h's commits touch the area. What they change here:

- 3h added the node-or-text format helper for validate only (`formatValidateCheck` in `emitter.go`). This part adds
  its validation errors twin beside it (`formatValidationErrorsCheck`: `formats.NodeChecks`' errors check node when
  the format has one, else a text node of the string method). No edit in the `formats` package.
- The node type is in its own package (`typefunctions/codenode`); `codeBuilder`, `wrapped` and the new statement join
  node forms stay in `typefunctions/codenode.go`.
- Counts on main: 66 `RTCode{` literals and 41 `.Code` reads in `validationerrors.go` (the "about 48" counted the
  index signature arms' `code` field too); none in `unknownkeys_errors.go`.
- The lifetime test is a table since 3h (one row per family): this part adds one row for its three families.
- The trim step moves to 3b, its first caller (coordinator, 2026-12-20).
- Records of the new check are kept per walker and deleted by that walker's tree check, so a walker that never
  prints cannot leak records into another tree or keep nodes alive for the lifetime test.

## Blockers

- **Silent wrong output from a missed text read.** A `.Code` read on a node child reads `""`, which means "adds
  nothing": the slot drops out of the output with no error and no panic. In this family a missed
  `childRT.Code == ""` test turns a real check into a skipped one; a missed `childRT.Code` paste prints nothing.
  Solution: every read of a child result in `validationerrors.go` and `unknownkeys_errors.go` moves to the reader
  methods (`IsEmpty`, `Src`, or the builder's `code`), and no `Code:` literal or `.Code` read is left in either file.
  The helpers outside them that the walk reaches read no child result (Context, with the re-check). The
  comparison tool and the exact-output Go tests are the proof; the tree check catches nothing here, since a dropped
  slot leaves a valid tree.
- **The format check holds the unique key's nodes.** For a structural format the validation errors check is a node
  (3h). Pasting its print would drop the unique key from the tree. Solution: read the check through the validation errors
  twin of 3h's node-or-text helper (node form when the format has one, else a text node of the string method) and pass it through
  `wrapFormatCheckPath` and the guard as a child. Leaf formats stay one text node.
- **Side effects must keep today's order.** `callRTErr` registers a context item the first time and reads the frame's
  path; `NextLocalVar` names locals; children register dependency lookups. Context items print in the order they
  are first set. Today most arms compile their children first and only then build the guard text that holds the
  error call (array, object, tuple, Map, Set, index signatures). A builder fills text in print order, so writing
  the guard first would call `callRTErr` before the children. Wrong output example: a `Map<A, B>` whose key and
  value are both dependency calls registers `A`'s and `B`'s lookups today and then `nRT`; written guard first, `nRT`
  comes first in the factory prologue. Solution: compute every piece in today's order. Where the guard text comes
  first in print but last in time, build the inner body first (its own builder, its own node), then wrap it:
  `wrapped("if (!(v instanceof Map)) {" + callRTErr(…) + "} else {", inner, "}")`. An extra node changes no byte.
  Rejected: computing `callRTErr` early "because `nRT` is usually already registered by a leaf": not always (the
  example above), and the comparison tool would be the only guard.
- **The statement join reads text, and it is shared.** `joinStatements` decides `;` from each part's last byte. This is
  the first part whose walk reaches it, so it converts here (coordinator's decision, 2026-12-20, with `endStatement`
  and `addFullStop`). Solution: a node form in `codenode.go` beside the builder. It skips empty parts
  without printing (`IsEmpty`), lists each kept part as a child, prints each part but the last at build time to read its
  last byte (kept, so no second walk), and writes `;` as builder text. One kept part comes back as is (no wrapper node,
  like the walker's `wrapCode` with nothing around). The result's type is the caller's: in `EmitConstraints` the base
  keeps its type (today only `base.Code` is reassigned). The string `joinStatements` becomes a one-line printing wrapper
  over the node form for the families not yet converted (3b, 3c2, 3g and the walker's own uses); their call sites are
  not touched. Part 4 deletes the wrapper; part 5a replaces the last byte read with a node field. Rejected: keeping two
  separate implementations (two rules to keep in step, against the convention).
- **`endStatement` and `addFullStop` are shared too.** Same solution, in `codenode.go` beside the join: a builder
  step "end the last statement" (`endStatement` on a child) and a builder step "child plus full stop" (`addFullStop`:
  prints the child at build time, lists it, writes `;` from `missingFullStop` as text). The string `endStatement` and
  `addFullStop` stay as one-line printing wrappers for unconverted families. This family uses the full stop step
  (Map key / value, Set item). The trim step has no caller here: 3b, its first caller, adds it. Part 5a replaces the
  decisions with node fields.
- **`spellsIdentifier` reads text.** It takes a string and glues no child. Solution, as validate does: print the
  child at build time (`Src()`), decide there, list the child with `code(...)`. Part 5a replaces it.
- **Validate results inside this family.** Literal and template literal wrap a validate node. Solution: list it as a
  child (`wrapped("if (!(", validateExpr, ")) " + callRTErr(…), CodeS)`, the error call computed after the validate
  call, as today), never paste its `Src()`. The tree check then covers it.
- **The constraint splices hold children.** patternProperties, propertyNames and contains build a check that embeds
  a compiled child, then wrap it in the path push and pop and the base kind guard, then join it onto the base.
  Solution: each check is a node (builder); `wrapFormatCheckPath` (this family's own) takes and returns a code
  result (push text, node join of the check and the pops); the guard is a `wrapped`; the join onto the base is the
  node join. The format check comes through the node-or-text helper's twin: a node for the structural formats, a text
  node for every leaf format, through the same path.
- **Part 2's tree check is blind here.** It cannot see a child first printed at build time and then pasted as text:
  the output stays the same, the check passes, and the tree silently loses that child (phase B would then walk a
  tree with holes). In validate few children print at build time. In this family every child frame does (the
  walker's statement end reads its last byte), so the blind spot covers nearly every glue site. Solution: a
  stronger test-only check, "no frame result is lost": a third test hook in the walker (nil in production, same
  pattern as the two existing hooks) is called on every node-mode frame pop with a non-empty result; the tree
  check records those nodes and, after the print of a supported walk, asserts each is reachable from the printed
  root through the children lists. Its record is cleared with the rest of the trace after each tree, else the
  lifetime test sees the record holding nodes. It runs for a set of families listed in the test: the three
  validation errors families. Seen failing on purpose: paste one child's `Src()` into the array arm's text, watch
  it fail, restore.
  - Why not validate: validate drops frame results on purpose in phase A. The tuple rest strip pastes the rest
    member's text (`stripTrailingReturnTrue`), and the propertyNames check pastes its child into a context item.
    Both are known phase A text reads (5a, 5b). Each later family part adds its families to the set when it holds
    for them, or says which drop keeps it out.
  - One possible legitimate drop in this family, to check while building: the property arm drops a non-empty
    child when the child type is a noop (`any` / `unknown`) but carries a user override (a dependency call that
    skips noop elision). No package test is known to reach it (no override on an `any` in the test dumps). If a test
    does, the check skips frames whose type has an override for the walker's op key, with a comment saying why.
  - Rejected: a wrapping test emitter recording `EmitConstraints` results (records the result before the walker's
    wrap; the walker and emitters compare emitter identity in places, so a wrapper changes behavior); a text search
    for a child's print inside its parent's text (a search on generated code, against the owner's rule, and a
    dropped child can match by chance).
- **Unsupported walks.** An object or tuple returns not-supported after some siblings built nodes. Solution: no
  change: the walk latches unsupported, `Compile` returns early after the drop, and the new check skips unsupported
  walks as the tree check already does.
- **Order with the siblings.** 3a converts the statement join helpers (shared) and adds the frame check; every
  sibling touches `families.go` (one line), `codenode.go` and the check's family set, and 3b, 3c2 and 3g call
  `joinStatements`. Solved by the build order (coordinator's decision, 2026-12-20): 3a runs right after 3h and
  before every other family part, one part at a time, so the node forms exist before them and nobody adds a second
  copy.

No other blocker found. Checked: no walker path this family reaches is text-only in node mode; no caller outside
the family reads its results; the disk cache and the entry graph store rendered text only (part 2); the visitor
rule is untouched (`EmitVisitor` stays one switch, every kind listed); no marker API change, so no paired
`getRunTypeId` tests; the circular guard, `Finalize` and the parse path pass run on the printed text; the typed
input variant only changes an accessor's text (`castTS` in the rest member), which stays a leaf string.

## Design

### End state of this part

- `ValidationErrorsEmitter.FamilyOptions` sets `returnsNodes`. All three validation errors families build nodes.
- Every arm and helper of the family returns `RTCode{Node: …}`: leaves as text nodes, arms that embed a child
  through the builder, `wrapped` or the node statement join. Empty and not-supported results stay `RTCode{Type: …}`
  with no node. Every `x.Code == ""` test becomes `IsEmpty()`.
- Helpers that build only text stay strings inside a node: `callRTErr`, `baseKindGuard`, `emitParentUnknownKeyErrors`
  and `callUnknownKeyErr`, the index signature key guards and sibling skips, `containsLoop`, the format emitters'
  leaf checks (text nodes). The strict key report's prologue and code join as text nodes.
- `codenode.go` gains the node forms of `joinStatements`, `endStatement` and `addFullStop`; the
  string `joinStatements`, `endStatement` and `addFullStop` become their printing wrappers. The walker gains the
  frame pop test hook.
- The format check splice reads the twin of 3h's node-or-text helper, so a structural format's unique key stays in the tree.
- The tree check gains "no frame result is lost" for the families in its set (the three validation errors families).

Example, the array arm after (names decided now, children compiled before the guard's error call, the print only
joins):

```go
iVar := ctx.NextLocalVar("i")
// … set accessor and path, compile, reset …
if childRT.IsEmpty() {
    return RTCode{Node: textNode("if (!Array.isArray(" + v + ")) " + callRTErr(ctx, "array", "")), Type: CodeS}
}
var body codeBuilder
body.text("if (!Array.isArray(", v, ")) {", callRTErr(ctx, "array", ""), "} else {")
body.text("for (let ", iVar, " = 0; ", iVar, " < ", v, ".length; ", iVar, "++) {")
body.code(childRT)
body.text("}}")
return body.done(CodeS)
```

Here the guard text may come first because the child is already compiled. In the Map, Set and index signature
arms the children compile while the body is written, so the body is its own node, wrapped last (Blockers).

### Stages (commits; each leaves the tree green and the output unchanged)

1. Check this spec against main (paths, counts, the blind spot, which siblings already landed). Correct the spec
   in its own commit if it drifted.
2. The node statement join helpers in `codenode.go`, the string `joinStatements`, `endStatement`
   and `addFullStop` turned into printing wrappers, unit tests against the old behavior. Every family still text;
   output unchanged.
3. The frame pop hook in the walker and the "no frame result is lost" check, with an empty family set; its unit
   test on a hand-built walk that pastes a child fails as expected.
4. The emitter returns nodes; the option on; the three families added to the check's set; the lifetime test table
   gains their rows. All package tests pass (the tree check now runs on every validation errors `Compile`).
5. After the final rebase: the full comparison tool run, `SAME`, summary in the PR description.

### As built

- The node forms are functions in `codenode.go`, not builder steps: `joinStatementCodes(parts...)` (always type `S`),
  `endStatementCode(child)` and `fullStopCode(child)`. The two steps return the child itself when they add no `;`,
  else the child wrapped with the `;` (like the walker's `wrapCode`). The string `joinStatements`, `endStatement` and
  `addFullStop` print them.
- The format check reads `formatValidationErrorsCheck` in `emitter.go`, the twin of 3h's `formatValidateCheck`.
- `EmitConstraints` shares one `appendCheck` (path push and pop, base kind guard, node join) across the format,
  patternProperties, propertyNames and contains splices.
- Map and Set build the loop body as its own node, then wrap it in the guard, so the guard's error call still runs
  after the children compile. Array and index signatures write the guard and the body in one builder; object and
  tuple wrap the node join of their parts in the guard (`wrapped`).
- The frame check: `framePopHook` in `popStack` (nil in production), records keyed by walker in the test and deleted
  by that walker's tree check. It skips an unsupported walk by `IsUnsupported`: such a walk keeps its last
  non-empty frame as the root, which the tree check may see printed, so the root's siblings are not lost frames.
- Review added a whole-body test: `TestValidationErrors_WholeBody` compares one `verr` body reaching Map, Set, a tuple
  with optional and rest members, index signatures with and without a catch-all, patternProperties, propertyNames,
  contains and a nested format check to `testdata/validation_errors_body.golden`, recorded from main before the
  conversion. No earlier Go test pinned those arms' full bytes.
- No package test reaches the property arm's override on an `any` / `unknown` child: no skip was needed.
- Seen failing: pasting the array arm's child as text failed the check with
  `tree check: verr_shorts: a frame result is lost: the printed tree does not reach it, at node "if (typeof v.cc[i0] …"`.

## Tests

- **Node statement join** (Go unit): same text as the old `joinStatements` over a table: empty parts anywhere, a
  part ending in `;`, in `}` (gets `;`), one part (returned as is, no new node), all empty (empty result); children
  listed in order. The text is pinned once, by the existing `joinStatements` tests in `walker_test.go`, which run
  through the wrapper; the node test checks the listed children. Same for the `endStatement` and full stop steps (parts ending in `;`, `}`, an expression, empty).
- **Tree check** (existing, Go): runs on every validation errors `Compile` in the package tests once the option is
  on; no change needed.
- **No frame result is lost** (new, Go, test-only): wired in `TestMain` beside the tree check. A hand-built case
  that pastes a child's text fails with the function key and the first characters of the lost node; seen failing
  once on the real array arm, then restored.
- **Lifetime test** (existing table, one row per family since 3h): rows added for the three validation errors families
  beside the three validate ones, both shapes, every variant (numberMode, typedInput, rejectCircularRefs). The deep dump
  gains a literal property and a template literal property, so the wrapped validate nodes are watched; the strict family
  reaches the unknown key report through the existing `inner` object. A `FormattedArray` of objects with `uniqueItems`
  under the scriptc profile and typed input watches the unique key's nodes under this family.
- **Whole body** (new, Go, golden file): the `verr` body of one value reaching every arm that glues a child, recorded
  before the conversion; same bytes after it.
- Every existing Go test passes unchanged, in particular the tests that assert this family's exact output (Context).
- The JS suites pass (`pnpm test`, bootstrapped host): output is unchanged.
- The part 1 comparison tool, full run after the final rebase: `SAME`, every emit mode and target.
- Before editing the emit arms: the add-diagnostic checklist (arms change shape, not behavior).
- No marker API change: no paired `getRunTypeId` tests.

## Docs

None: generated output and every user-facing behavior stay the same.

## Fuzzing

None new: output is byte-identical and the comparison tool is the oracle. The existing agreement oracle between
validate and validation errors (fuzz oracle O4) and the `GC-GUARD` generated-code oracle run unchanged.

## Out of scope

- The other families: 3b (JSON keyed prepare and restore), 3c1 (prepare clone), 3c2 (restore clone, plain and typed
  walks), 3d (JSON compact), 3e1 to 3e3 (parse), 3f (unknown keys), 3g (format transform, class handler and
  serializer, JSON composite). Their `joinStatements`, `endStatement` and `addFullStop` call sites stay on the
  printing wrappers until their own part.
- Deleting `RTCode.Code`, the `joinStatements`, `endStatement` and `addFullStop` wrappers, the reader fallbacks, the
  family option and the walker's text mode: part 4.
- The text reads kept here (the statement join's last byte, the full stop decision, `spellsIdentifier`,
  the walker's statement end): part 5a.
- Context items and the cross-family union lookup as nodes: parts 5b and 5c.
- Validate joining the "no frame result is lost" set: after 5a and 5b remove its pastes. Each other part 3 piece
  decides for its own families.
- `formats.ScanErrorKeys`, which reads each format's validation errors check text: part 5d.
- Types on nodes for this family (`castTS`, `tsAnn` spans): part 7b.
- Re-measuring speed: part 2 judged the whole migration on its estimate; a family PR re-measures only if the owner
  asks.

## Limits

- The new check proves no frame result is lost, not that every node inside one arm is listed: a helper that pastes
  a child built in the same frame (a validate node in the literal arm, say) is still only caught by the existing
  check if it prints inside its parent. The design lists those children; review reads for it.
- A missed `.Code` read drops a slot silently; only the comparison tool and the exact-output Go tests catch it.
- Context items stay text, so the regex constants and the `newRunTypeErr` alias are not in the tree.
- Every subtree still prints at build time (the walker's statement end), as text mode copies today; the kept prints
  make it one print per node.
- The printing wrappers build text nodes for the unconverted families until their parts land: a few extra
  allocations per join, no output change.

## Done when

- `ValidationErrorsEmitter` returns nodes from every arm and helper; its option is on; no `.Code` read or `Code:`
  literal is left in `validationerrors.go` and `unknownkeys_errors.go`.
- The node forms of `joinStatements`, `endStatement` and `addFullStop` exist with their tests, and the
  three string helpers are one-line printing wrappers; the "no frame result is lost" check runs for the three validation
  errors families and was seen failing on a pasted child.
- The lifetime test table has rows for the three validation errors families in both shapes and passes.
- The format check splice reads the node-or-text helper (the validation errors twin of 3h's): no structural format
  check is pasted as text.
- All Go and JS tests pass; the comparison tool, run after the final rebase, shows `SAME` and its summary is in the
  PR description.
- The umbrella ticks 3a `done (#PR)`; this todo moves to `docs/done/feature-generated-code-ast/` with `final-size`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
