---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-20
---

# Generated code as nodes, part 3b: the JSON keyed prepare and restore families

## Size

`complex`: one PR in one area (`cachegen/typefunctions`). It converts two families (about 1,050 lines of emitters, plus
about 300 lines of union, class wrap and element loop helpers they share with other families). Its shared entry
points that text-mode families call directly print their node at exit (the one exception to the printing wrapper
convention). It ends with lifetime test rows for both families and a test-only check that no node leaks into a
text-mode walker.

## Status

Part 3b of the `feature-generated-code-ast` umbrella (phase A). Fourth in part 3's build order (coordinator's
decision, 2026-12-20: 3h -> 3a -> 3g -> 3b -> 3f -> 3c1 -> 3e1 -> 3e2 -> 3e3 -> 3c2 -> 3d -> 4, one part at a time).
Waits for 3g (format transform, class handler and serializer, JSON composite), and through it 3a (the statement join
node forms this part reuses) and 3h (the node type in its own package, the lifetime test as a
table). Also part 2 (node type, `RTCode` readers, walker node mode, tree check, lifetime test; done in #859) and
part 1 (output comparison tool, done in #858).

Later parts in the same files (see Blockers, "Siblings in the same files"): 3c1, 3e1, 3e3, 3c2 (restore clone, plain
walk and typed restore walk) and 3d (compact restore). 3c2 and 3d hand most of their leaf and union arms to this
part's code, so they consume finished node forms instead of converting them.

## Problem

`prepareForJsonMutate` (tag `pj`, `PrepareForJsonEmitter`) and `restoreFromJsonMutate` (tag `rj`,
`RestoreFromJsonEmitter`) still build every result as a finished string. Each parent pastes in its children's text.
Part 2 gave the walker a node mode and moved validate onto it. This part moves these two families: every arm and
helper that glues a child returns a node that lists its children. The output must stay byte for byte the same, as
the part 1 tool proves.

## Context

### What the two families are

- One pair, the mutating JSON round trip: `restoreFromJsonMutate(JSON.parse(JSON.stringify(prepareForJson(v))))`
  deep-equals `v`. Both rewrite the value in place and return `v`.
- Emitters: `json_prepare.go` (pj, about 670 lines: arms, object walk, index signature loop, tuple and tuple member,
  Map / Set, the union member validate check) and `json_restore.go` (rj, about 390 lines). Shared with each other:
  `emitObjectJsonChildren` and `emitIndexSignaturesJsonMutate` (in `json_prepare.go`), the element loop
  (`emitElementLoop` / `emitElementLoopSkipping`, `json_shared.go`). The union arms are in `union_flat.go`: encode
  (`emitUnionPrepareForJsonFlat`, `emitMergedPropPrepare`, `mergedPropPrepareBody`) and decode
  (`emitUnionRestoreFromJsonFlat*`, `emitUnionRestore`, `emitPairedUnionRestore`, `emitMergedPropsInPlace`,
  `emitMergedPropRestore`). The class registry wraps are in `class_serializer.go`: `wrapPrepareWithClassSerializer`,
  `wrapRestoreWithClassSerializer`, and their scriptc branch `scriptcClassRestore` / `scriptcClassRebuild` /
  `structuralUnlessSerialize`.
- Family options: pj has none. rj has `prefixesDepPath`: a dependency call is wrapped in `try{…}catch` with a parse
  path placeholder (`wrapDepCallPath`, `parse_path.go`).
- Neither family has a typed-input variant: `SupportsTypedWire` (operations) lists only `rjs prs prst pruk cjr prc
  prck`, and neither family sets `typedWire`. So the typed-wire frames (`inlineFrame`, `looseFrame`) are never
  reached from a pj or rj walk. Re-check: the operation's `SupportsTypedWire` switch and the two `FamilyOptions`.
- What varies the output: `FixedTuples` (the fixed-length tuple wire: rest fold and unfold, the absent marker, batch
  `null` placeholders), the target profile (scriptc static class handlers take `scriptcClassReg`; otherwise
  `registryClassName` and the `cs_<id>` lookup context item), and emit mode `ts` (`tsAnn` spans, for example in
  `classRebuild`). No variant options.
- Counted on main at 23ace61: 121 `RTCode{` literals and 43 reads of a child result's `.Code` across
  `json_prepare.go`, `json_restore.go`, `json_shared.go`, `union_flat.go` and `class_serializer.go` (45 with the two in
  `wrapSafeWithClassSerializer`, out of scope). There are 19 `CompileChild` calls. Most literals are leaves (empty, CodeNS, a one-line text such as `v = v.toString()`).

### Who else calls this code (the hard part)

Text-mode families reach rj's arms and the shared union / class helpers, both directly and through
`RestoreFromJsonEmitter{}.EmitVisitor`:

- `restoreFromJsonClone` (rjs, `json_restore_clone.go`, part 3c2) hands every leaf and member kind to
  `RestoreFromJsonEmitter{}.EmitVisitor`: property, tuple member, index signature, literal, bigint, undefined, Date,
  URL, Temporal, never. It calls `emitUnionRestore` with its own string object arms and reads
  `emitMergedPropRestore`'s string result. It calls `wrapRestoreWithClassSerializer` and `tupleWireErrorVar`.
- `compactFromJson` (cjr, `json_compact_restore.go`, part 3d) calls `emitPropertyRestoreFromJson`,
  `emitIndexSignatureRestoreFromJson`, `emitTupleMemberRestoreFromJson`, `emitLiteralRestoreFromJson`, `restoreUrl`,
  `wrapRestoreWithClassSerializer`, and `emitUnionRestore` through rjs's layout function.
- The typed restore walk (`typed_wire.go`, part 3c2) calls `wrapRestoreWithClassSerializer` and `emitUnionRestore`
  inside its loose fallback, which reads the result's `.Code` directly (`emitTypedWireLooseFallback`).
- Parse (`parse.go`, part 3e1) calls `scriptcClassRestore`, `scriptcClassRebuild` and `structuralUnlessSerialize`
  with strings, `tupleWireErrorVar`, `tryInlineLeafValidateCheck`, and the walker's `wrapDepCallPath`.
- pjs (`json_prepare_clone.go`, part 3c1) calls `unionMemberValidateCheck`, `atomicEncodeDispatch`, `classNullCheck`.
  All return plain strings with no child in them, so they stay as they are.
- Re-check: search the package for callers of each function above outside `json_prepare.go`, `json_restore.go`,
  `json_shared.go`, `union_flat.go`.

In a text-mode walker, an arm that returns a node is read as empty: the parent reads `childRT.Code`, gets `""`, and
treats the slot as a noop. Today the walker does not flatten: `wrapCode` with nothing around the child returns the
child as is. Tiny example: an rjs object holding `{d: Date}` delegates the property to `emitPropertyRestoreFromJson`.
If that returns a node, rjs's object rebuild reads `""`, and the decoder stops turning the Date string back into a
Date, with no error.

### Coordinator's convention for shared helpers (binds every part 3 piece)

- A shared helper converts with the first part whose walk reaches it. It gets a node form. Callers in families not
  yet converted keep getting text through a one-line printing wrapper; part 4 deletes every wrapper.
- The one exception (coordinator's decision, 2026-12-20, made for this part): a shared entry point that returns
  `RTCode` and is called directly by text-mode families (for example `RestoreFromJsonEmitter{}.EmitVisitor`) prints
  its node at exit when the calling walker is in text mode. A test-only leak guard fails if a node ever reaches a
  text-mode walker. No other mode-following builder.
- The statement join helpers (node forms of `joinStatements`, `endStatement`, `addFullStop`) are 3a's, in
  `codenode.go`; this part reuses them (coordinator's decision, 2026-12-20).
- This part adds the node trim step (`strings.TrimSpace` on a child) in `codenode.go`, as its first caller: decision C3
  moves it here from 3a (coordinator, 2026-12-20).
- Never edit a sibling family's call sites ahead of its own part.
- Each part moves the `.Code` reads it can reach onto the reader methods (`Src()`, `IsEmpty()`). No package-wide
  sweep.
- Silent wrong output risk: a helper that is not converted and reads `childRT.Code` gets `""` for a node child, and
  the slot drops out with no error. So every function a converted walk reaches, and every function that reads a
  converted function's result, moves to the reader methods. The comparison tool is the proof.

### Decisions from the umbrella and part 2 that bind this part

- A node is its own text plus its listed children; its print only joins. Every decision runs when the node is built,
  in today's order: local names (`NextLocalVar`), context items, diagnostics, dependency registration, sibling-key
  publication, and branches.
- Phase A: `src` only. No node field, no optimisation, no removal of a text scanner. A place that reads a child's
  text prints the child at build time (the print is kept) and decides there. Precedent: when that read changes the
  text (part 2's tuple rest strip), the changed text joins as finished text.
- Context items stay text. The code type stays beside the node. The join adds no space or parenthesis.
- A node lives inside one `Compile`. No node goes into a frame slot, a pooled `EmitContext` or a context item.
- No speed measurement in this part: the owner's go on part 2 covers the migration (umbrella, speed trial findings).

## Blockers

- **rj's arms and the shared helpers run in text-mode walkers too** (rjs, cjr, the typed restore walk, parse).
  Solution (the coordinator's exception for this part, 2026-12-20): every shared entry point that returns `RTCode`
  and that a text-mode sibling calls directly prints its node at exit when the calling walker is in text mode, and
  returns `RTCode{Code: <printed>, Type}`, the same string as today. In a node-mode walker it returns the node.
  - One small helper does this at each such exit: "the form for this walker" (`codeForWalker`, `codenode.go`), a
    no-op in node mode.
  - Exits: `RestoreFromJsonEmitter.EmitVisitor` (rjs calls the same method the rj walker calls, so the form cannot be
    chosen by name; its switch moved to `restoreFromJsonVisitor`, which the exit prints), `emitPropertyRestoreFromJson`, `emitIndexSignatureRestoreFromJson`,
    `emitTupleMemberRestoreFromJson`, `emitLiteralRestoreFromJson`, `emitUnionRestore`,
    `wrapRestoreWithClassSerializer`. All return `RTCode` today. Each has a node form named `…Code`
    (`propertyRestoreFromJsonCode`, `unionRestoreCode`, `classRestoreCode`, …) that 3b's code calls; the index
    signature exit prints `emitIndexSignaturesJsonMutate`, which rj's visitor calls directly.
  - Inside 3b's own code, calls use the node forms, so only the outer exit prints. Every builder inside is the plain
    node-mode builder: no mode-following builder.
  - Helpers whose signature changes get the usual printing wrapper by name (next blocker).
  - Once 3c2 / 3d switch those walkers to node mode, the print turns off by itself. Part 4 deletes the helper.
  - Rejected:
    - A mode-following builder (text in a text-mode walker, nodes in a node-mode one): the coordinator allows the
      exit print only (2026-12-20); a second builder mode is a second way to build every helper.
    - Flattening every node in the text-mode walker's `compileNode`. It misses direct reads that never pass through
      a walker frame: rjs's merged prop write and the typed loose fallback.
    - Editing rjs, cjr and typed_wire to read through `Src()`. That is 3c2 / 3d's work, against the convention.
    - Renaming the arms. rjs calls `EmitVisitor` itself.
- **Helpers whose signature changes.** `emitMergedPropRestore` returns `(string, bool)`. The object arm callback of
  `emitUnionRestore` (`unionObjectArm`) returns `(string, bool)`. `scriptcClassRestore`, `scriptcClassRebuild` and
  `structuralUnlessSerialize` take the structural body as a string. Each embeds a child.
  - Solution, the convention as written: a node form (an RTCode in and out) that 3b's code calls, and the old name
    and signature kept as a one-line printing wrapper for the sibling callers (rjs's `writeMergedPropsRestoreInto`,
    rjs's two object arms, parse).
  - `emitUnionRestore` keeps its string-arm signature for rjs (and cjr through it): it wraps each string arm as text
    and calls the node form. rj's own path calls the node form with a node arm (`emitMergedPropsInPlace`).
  - No call site in `json_restore_clone.go`, `json_compact_restore.go`, `typed_wire*.go` or `parse.go` changes.
- **A node leaking into a text-mode walker fails silently** (Context, tiny example). Solution: a test-only check.
  It is a package hook (`textModeResultHook`), nil in production, set in the `typefunctions` `TestMain` next to the
  tree check. The walker calls it in text mode on every result `dispatch` returns, before the root's
  `return` wrap prints it, and it fails on a result holding a node. Every rjs, cjr, parse and typed-restore test in the package then guards the exits above. Seen
  failing on purpose: with `emitUnionRestore`'s print dropped, an rjs index signature test fails (`leak check: …: a
  node reached a text-mode walker`). Part 4 deletes it with text mode.
  - cjr's object, index signature and tuple walks compile a member's child, never the member, so cjr's property,
    index signature and tuple member arms are reached only as a walker root.
    `TestCompactFromJson_MemberRootsReachRestoreExitsPrinted` roots a cjr walker at each; dropping any of the three
    prints fails it. The hook reads the result before the root wrap for this reason: the wrap prints a leaked node.
  - The opposite risk is a converted walk handing a node child to a reader still on `.Code`, which reads `""`. It
    cannot be detected at runtime. The audit (Design, "Readers") plus the comparison tool cover it.
- **The dependency path wrapper.** `wrapDepCallPath` returns a text `RTCode` in every mode. Part 2 left it to "the
  first family that reaches it (3b, 3e)". It wraps a call string and holds no child. Solution: it builds through the
  walker's existing text constructor (`textCode`, part 2's), a text node in node mode and the same string in text
  mode (parse stays text until 3e1). Same bytes, same `NextLocalVar("de")` order.
- **Text reads on children that phase A keeps.** Each prints the child at build time and decides there; the child
  stays listed unless the read changes the text:
  - `joinStatements` / `endStatement` between statement parts, and `addFullStop` after a child: the `;` decision
    reads the child's last byte. 3a's node forms decide it at build time.
  - `strings.TrimSpace` on a child (union encode and decode, about 8 sites): the trim step this part adds. When trimming changes
    nothing (the usual case), the child node stays listed. When it does change the text, the trimmed text joins as
    finished text. Both are decided at build time.
  - The `childRT.Code == ""` and `body != ""` checks become `IsEmpty()`, or a print at build time where the check is
    on a value already glued (`transforms` in `mergedPropPrepareBody`, `propCode == ""`).
  - `allGuarded` (rj tuple): `HasPrefix` of each part on the guard text, at build time; the parts stay listed.
  - The decode union's "already opens on its kind's guard" check (`HasPrefix` plus `closesAtEnd`), at build time.
  - `scriptcClassRestore`'s `CutSuffix` on the rebuilt text (scriptc target, registered class, typed-result root
    only): it changes the text, so the structural part is printed, cut, and joined as finished text (the part 2
    precedent). Part 5a removes it.
  - Every one of these is a phase B (5a) site; this part removes none.
- **A placeholder filled after the children are built.** `emitPairedUnionRestore` writes `%s` in each arm, allocates
  `dec` after every member's `CompileChild`, then `strings.Replace`s the first `%s`. That `%s` is always in the arm's
  own prefix (`if (%s === N) {` or `if (-1 === %s) {`), never in child text.
  - Solution: keep each arm as (index or object marker, child). Allocate `dec` at the same point as today, then glue
    the arms with the name. Same local name order, same bytes, and no replace over text that holds a child. Shipped as
    `pairedUnionRestoreCode`; `emitPairedUnionRestore` is gone.
  - Rejected: a replace on the printed node, which would rewrite a child's text.
  - `emitMergedPropRestore`'s lazy `sub` name is allocated right after the first candidate compiles, before any arm
    is glued. Keep that order.
- **Local name order.** Several names are allocated after the children compile: `ml` in pj Map / Set, `ok` in the rj
  Map loop, `dec`, and `t` / `i` in the rj rest unfold (after the members). The builder must allocate each at the
  same moment as today. A print function never calls `NextLocalVar`, `SetContextItem`, `registerRTLookup` or
  `CompileChild`.
- **Parse path placeholders.** rj writes `\x00path:` placeholders (`unionIndexThrow`, `throwInvalidAt` in
  `unionDecodeThrow`, `wrapDepCallPath`) and `beforeUnwrap` markers into its text. They sit in text pieces. `Compile`
  prints the tree first and runs `resolveParsePaths` on the printed body, as for validate. Nothing changes.
- **`Finalize`** for both families compares the printed body with `""` / `return v` after the print. Unchanged.
- **Siblings in the same files.** These parts share files with 3b (the build order runs one part at a time):
  - 3c2: `union_flat.go` decode, `wrapRestoreWithClassSerializer`, delegation to rj's arms.
  - 3c2 also owns the typed restore walk, which calls the union decode and the class wrap.
  - 3d: cjr's direct arm calls, the union decode through rjs's layout function.
  - 3e1: `class_serializer.go` scriptc helpers, `wrapDepCallPath` in `parse_path.go`.
  - 3g (lands before this part): the class handler module and `classSerializerReg` in `class_serializer.go`. Rebase
    over it; its functions are not this part's.
  - 3c1 shares only string helpers (`atomicEncodeDispatch`, `classNullCheck`, `unionMemberValidateCheck`, all
    unchanged), plus the `union_flat.go` diff context.
  - 3a (lands before this part) owns the statement join node forms in `codenode.go`; this part reuses them and adds
    no second copy. The trim step is this part's (decision C3, moved from 3a).
- **`typefunctions` moves daily.** Keep the PR short, rebase often, and run the full comparison on the final tip.

Checked and not blocking: the disk cache, the entry graph and the JSON composite cache hold rendered text only; no
marker API change; the visitor rule is untouched (pj's `EmitVisitor` and rj's `restoreFromJsonVisitor` each stay one switch;
the node has no kind); no
docs page.

## Design

### End state of this part

- **Family options.** `PrepareForJsonEmitter` and `RestoreFromJsonEmitter` set `returnsNodes`. rj keeps
  `prefixesDepPath`.
- **Builders.** Every helper of this part builds with part 2's node-mode `codeBuilder`; no mode-following builder
  (coordinator's decision, 2026-12-20).
- **"The form for this walker"** (Blockers): one small helper that prints a node result when the calling walker is
  in text mode. It sits at the exits listed in Blockers, and nowhere inside 3b's own calls.
- **Statement join and trim**: 3a's node forms in `codenode.go` (statement join, end the last statement, child plus
  full stop) and the trim step this part adds beside them (`trimmedCode`), plus `joinedCodes` (`strings.Join` over
  code results, for the union encode and decode `else` chains). Their bytes equal `joinStatements` / `endStatement` / `addFullStop` /
  `strings.TrimSpace` on today's strings. Part 5a replaces the decisions with node fields.
- **pj** returns nodes from every arm and helper that embeds a child:
  - object (`emitObjectJsonPrepare`: accessor copy then children) and the shared object walk;
  - property (optional presence `if`), index signature loop (arms, guards, `else if` chain, delete arms);
  - tuple (rest fold then members) and tuple member (placeholder `!== null` gate, optional absent-marker fill, rest
    loop);
  - Map / Set (`Array.from` or the `ml` loop), array via the element loop;
  - union encode (atomic arms keyed by member index, merged object props, stripped-prop deletes, `[index, v]` pair
    writes, the encode error context item);
  - class wrap.

  Leaf arms return text nodes; when rjs or cjr reach one through an exit, the exit prints it.
- **rj** the same:
  - property (required-any write back, optional presence);
  - index signature loop with `unsafeKeyThrow`;
  - tuple (decodable guard with `allGuarded`, fixed-length check and rest unfold) and tuple member (absent marker to
    `undefined`, rest loops);
  - Map / Set restore loops, array;
  - union decode (bare clauses by JSON kind, shadows for raw members, paired `[index, value]` with `dec`, merged props
    in place, candidate dispatch by sub-index / discriminant / JSON kind);
  - class wrap (registry `cs_` branch and scriptc branch).
- **The element loop** (`json_shared.go`) builds the `Array.isArray` loop around the child, with the `!== null` gate
  when asked.
- **The class wraps** (`class_serializer.go`): `wrapPrepareWithClassSerializer` and `wrapRestoreWithClassSerializer`
  take the structural as an `RTCode` in either form and glue it as a listed child. The scriptc helpers get node forms,
  and their old string signatures stay as printing wrappers for parse. `wrapSafeWithClassSerializer` (pjs, cpj) is
  untouched: it is 3c1 / 3d's.
- **The walker**: `wrapDepCallPath` builds through `textCode`. No other walker change besides the test-only text-mode
  result hook. The typed-wire frames stay
  text; 3e3 converts them, 3c2 and 3d reuse them.
- **Readers** (the audit the convention asks for). Every function on these lists reads child results only through
  `Src()` / `IsEmpty()` / `AsNode()` or a builder:
  - every function reachable from pj's or rj's `EmitVisitor` that receives a `CompileChild` result or a result of
    another converted function;
  - every sibling function that reads a converted function's result in a node-mode walker.

  For 3b the second list is empty: siblings only meet 3b's results in text mode, where they get text. Re-check by
  reading each converted function's callers (Context list). The functions in the first list are the ones named in
  End state above, plus `emitObjectJsonChildren` and `emitIndexSignaturesJsonMutate`.

```go
// rj Map / Set: names decided now, in today's order; the print only joins
okVar := ctx.NextLocalVar("ok") // after the children compiled, as today
var body codeBuilder
body.text("if (Array.isArray(", v, ")) {let ", okVar, " = true;for (let ", indexVar, " = 0; ", ...)
body.statements(childCodes...) // 3a's joinStatements node form
body.text("} if (", okVar, ") {", v, " = new Map(", v, ")}}")
return body.done(CodeS)
```

### Stages (commits; each leaves the tree green and the output unchanged)

1. Check this spec against main (re-count, re-check the caller list, and that 3a's statement join node forms and
   3g's class serializer changes are in).
2. "The form for this walker" and its unit tests (a node stays a node in node mode, prints in text mode). Add the
   text-mode leak hook and wire it in `TestMain`. Nothing uses the additions yet.
3. `wrapDepCallPath` through `textCode`.
4. The shared helpers move to node forms, with printing wrappers and exits for siblings: the element loop, the union
   decode and encode, the class wraps and scriptc helpers. pj and rj are still text mode, so every exit prints and
   the output is unchanged. Quick comparison (`--quick`) here.
5. pj's emitter returns nodes; `returnsNodes` on for pj.
6. rj's emitter returns nodes; `returnsNodes` on for rj.
7. Lifetime test table: rows for pj and rj (Tests). Full comparison on the final rebased tip; paste its summary in the
   PR.

On merge: tick 3b `done (#PR)` in the umbrella. This todo moves to `docs/done/feature-generated-code-ast/` with
`final-size`.

## Tests

- Node unit tests (Go): "the form for this walker" leaves a node alone in node mode and prints it in text mode. The
  statement join tests are 3a's. The trim step's test is this part's: it keeps the node when nothing trims, else a text
  node of the trimmed print.
- Paired arm test (Go): the paired union decode glues `dec` into every arm's prefix. A member whose own restore text
  holds `%s` (a property named `%s` in a nested object member) comes out unchanged. Under today's replace it is also
  unchanged, so this pins the new build against the old one.
- **Tree check**: already wired. Once the options are on, every package test that compiles pj or rj runs it, for
  example `json_tuple_wire_test`, `cross_family_deps_test`, `union_flat*_test`, `union_inline_leaf_test`,
  `module_disk_crossfamily_test` and the kind rows. No new wiring.
- **Text-mode leak check** (Blockers): every rjs, cjr, parse and typed-restore test in the package runs it. Seen
  failing on purpose once.
- **Tree lifetime test** (the table in `codenode_lifetime_test.go`, one row per family since 3h): rows for
  `prepareForJsonMutate` and `restoreFromJsonMutate`, in the two shapes of part 2 (walker kept alive; real `Collect`
  with the graph kept alive).
  - A deep dump reaching every converted arm: an object with a hidden accessor (pj accessor copy), an optional
    property, a required `any` property (rj write back), a bigint, a Date, an index signature with a sibling named key,
    a tuple with an optional member and a rest, a Map and a Set with converting children, an array, a discriminated
    union of objects, a union needing the pair envelope (two members decoding one JSON kind differently), a merged
    prop with several candidates, a user class (registry wrap), and a circular member (dependency call, so rj's path
    wrapper is reached).
  - Variants: fixedTuples off and on; the default profile and a scriptc profile with a class registration (static
    class handlers); typed (emit mode `ts`) for the `tsAnn` spans.
  - An unsupported `partial`: a tuple `[object, Map, function]`. Tuple slots are positional, so both families latch
    CodeNS at the function instead of dropping it; the slots before it build nodes first. A keyed object would not
    do: it strips a function or symbol member (`delete v.x`) and stays supported.
  - Variants as rows: `plain` (wants the accessor copy, the `dec0` pair local and the registry lookup), `fixedTuples`,
    `ts` (the graph renders as `.ts`; the walker shape always compiles typed), `scriptc` with a registration.
  - A minimum depth per shape, as part 2: 7 for pj, 8 for rj, in both shapes.
- Every existing `typefunctions` and resolver Go test passes. The JS suites pass with `pnpm test` on a bootstrapped
  host. Output is unchanged, so no assertion moves.
- **Comparison tool**: zero bytes changed versus the base, every row of the matrix (all emit modes, scriptc,
  fixed tuples, inline all internal, module modes, rpc router and client, Go fixtures, warm passes). Run after the
  final rebase; paste the summary in the PR description. A partial run does not count.
- Before editing `typefunctions/`, run the add-diagnostic checklist: emit arms change shape, not behavior.
- No marker API change, so no paired `getRunTypeId` tests.

## Docs

None: generated output and every user-facing behavior stay the same.

## Fuzzing

None new: output is byte-identical and the comparison tool is the oracle. The existing round-trip and `GC-GUARD`
lanes cover pj / rj unchanged.

## Out of scope

- The restore clone families (rjs plain walk and the typed restore walk: 3c2), compact (3d) and parse (3e1 to 3e3). This
  part changes none of their call sites, and their walkers stay text mode. They switch their own option, and when
  they do, the exits here stop printing by themselves.
- `wrapSafeWithClassSerializer` (3c1 / 3d), the typed-wire frames (3e3 converts them; 3c2 and 3d reuse them), the
  class handler module and the `classSerializerReg` family (3g, before this part).
- Removing the printing wrappers, "the form for this walker", the text-mode leak hook and `RTCode.Code`: part 4.
- Replacing the build-time text reads (statement join decisions, trims, `allGuarded`, the guard prefix check,
  `scriptcClassRestore`'s cut) with node fields: part 5a. The parse path placeholders in rj's text: part 5b.
- Types on these nodes (the `tsAnn` spans in `classRebuild` and friends): part 7c.

## Limits

- Until 3c2 and 3d land, rj's arms print their nodes at each exit when called from rjs or cjr. Those families
  get no tree for the delegated subtrees, and pay one node build plus a print per delegated arm. That is a small
  build-time cost and no output change.
- In the scriptc registered-class root branch, and wherever a trim changes the text, a subtree joins as finished text
  instead of a listed child (the part 2 precedent). A later pass that walks the tree sees that subtree as a leaf.

## Done when

- pj and rj set `returnsNodes`. Every arm and helper they reach that embeds a child returns a node in node mode,
  and today's string in text mode.
- No sibling call site changed. The text-mode leak check passes across the package and was seen failing on purpose.
- The tree check passes on every pj / rj compile in the package tests. The lifetime test covers both families in
  both shapes and every listed variant, and was seen failing on purpose (skip the result clear, as in part 2).
- Go tests and the JS suites (bootstrapped host) pass.
- The full comparison reports `SAME` on the final rebased tip, pasted in the PR.
- The umbrella ticks 3b `done (#PR)` and this todo is in `docs/done/feature-generated-code-ast/` with `final-size`.
- The simplify-comments pass ran on every touched source file, committed on its own (no docs page is touched, so no
  simplify-docs pass).
