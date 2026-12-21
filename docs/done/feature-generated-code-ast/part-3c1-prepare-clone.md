---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-20
---

# Generated code as nodes, part 3c1: the prepare clone family returns nodes

## Size

`complex`: one PR in one area (`cachegen/typefunctions`). The encoder file is about 1,240 lines with 53 `RTCode{…}`
literals, plus the clone class wrap in `class_serializer.go`. About half its functions are shared with JSON compact,
which stays text until part 3d, so six entry points must hand compact text while handing this family nodes.

Final: `complex`, as planned. One emitter and the clone class wrap converted, the string forms of 3f's clone writers
deleted, a lifetime row and a union unit test added.

## Status

Part 3c1 of the `feature-generated-code-ast` umbrella (phase A, one family per PR). Part 3c (JSON clone) was split in
two: 3c1 is the encode side (`prepareForJsonClone`), 3c2 the decode side (`restoreFromJsonClone`, plain walk and
typed restore walk).

Build order (coordinator, 2026-12-20): 3h, 3a, 3g, 3b, 3f, then this part, then 3e1, 3e2, 3e3, 3c2, 3d, 4. It waits
for:

- parts 0, 1, 2 (done): the node type, `RTCode` readers, the walker's node mode, the tree check, the lifetime test;
- 3h: the node type in its own package, the lifetime test as a table (one row per family);
- 3b: the "form for this walker" exit helper (prints a node result when the calling walker is in text mode) and the
  test-only leak guard that fails when a node reaches a text-mode walker;
- 3f: the node forms of the shared clone helpers this family reuses (Context, "What 3f leaves").

Must not run beside 3b, 3d, 3e1, 3e3, 3f or 3g (same files: `json_prepare_clone.go`, `class_serializer.go`,
`json_compact.go` callers, `codenode_lifetime_test.go`). Part 4 removes what this part keeps for the transition.

## Todo check (2026-12-21, e950357..3701f85)

3b (#875) and 3f (#876) landed in these files. Same scope, size and decisions; what changes in the build:

- 3f's names: the primitive is `safeChildCode`; the code fields are `safePropEmit.code` and `indexArm.value`; the
  writers are `writeGuardedArmCode`, `writeRequiredPropLiteralEntriesCode`, `writePropAssignmentsCode` and
  `buildSafeObjectCloneCode`. The string forms read through `textCodeProps`, which goes with them.
- 3b's exit helper is `ctx.codeForWalker`, its leak guard `textModeResultHook`. Each shared entry point keeps its
  name as a one-line `ctx.codeForWalker(<node form>(…))`, the shape 3b used (`wrapRestoreWithClassSerializer` over
  `classRestoreCode`). Decision C16 covers the seven.
- 3f added a lost-frame check (`lostFrameFamilies`, with `ctxFnBodyHook`). This part tries the family in it; if a
  frame is dropped on purpose, the family stays out and the comment names the drop. Hoisted bodies built here are
  noted with `noteCtxFnBody` either way.
- `safe_clone_code_test.go` compares 3f's node forms with their string forms. Once the string forms go, it checks
  the node forms against fixed text, and its "a text-mode family gets text" row moves to `compactForJson`.
- Counts re-checked: 53 `RTCode{…}` literals in `json_prepare_clone.go`, 35 with `Code: ""`.

## What shipped

Built as designed. Outcomes the design left open:

- **Lost-frame check**: the family stays out of `lostFrameFamilies`. A scriptc class with its own serializer returns
  `X.ser(v)` and drops the compiled structural body on purpose; with that case removed the check passed.
- **Break tests**: a union arm that pastes a member's printed text instead of listing it passes the tree check (its
  known blind spot without the lost-frame check); the union unit test catches it. A node that prints its child
  without listing it fails the tree check. Dropping the array entry's exit print fails a compact test in the leak
  check.
- **Deleted, found unused with `gopls references`**: the string `expr` / `valueExpr` fields, `textCodeProps`, and
  the string forms `writeGuardedArm`, `writeRequiredPropLiteralEntries`, `writePropAssignments`,
  `buildSafeObjectClone`. Kept, with callers in compact and the typed-wire walks: `safeChildExpr`,
  `safeMemberExpr`. Parts 7a and 7d1 now name `buildSafeObjectCloneCode`.
- **`writeIndexWalkOpen` became `indexWalkOpen`**, returning its text: both callers (unknown keys and this family's
  index walk) only wrote it into a throwaway builder to read it back.
- **Lifetime row**: its dump is the keyed JSON dump plus the arms only this family has, with a third root, a tuple at
  the root (the batch-null slots under fixed tuples). Each object copy with a block body is hoisted as text, so no
  tree runs deeper than 4.

## Problem

`prepareForJsonClone` (tag `pjs`) builds a NEW value holding only the declared keys, with leaves turned into their
JSON form (`Date` to ISO string, `bigint` to string, flat union envelopes), never touching the input. Its emitter
still returns finished strings (`RTCode.Code`) and pastes each child's string into its own. The umbrella moves every
family to `src`-only nodes, one family per PR, with output byte for byte the same. This part does that for the
prepare clone family.

Tiny example of the shape: for `{a: Date, b?: {c: bigint}}` the body is about

```js
const _r={a:v.a.toISOString()};if (v.b !== undefined) _r.b=<clone of v.b>;return _r;
```

After this part the same text is the print of a node whose children are the `a` clone and the `b` clone (an inline
object, a hoisted call or a dependency call).

## Context

### How the family builds code today

Checked on main at eff0b4c; paths under `ts-go-runtypes/pkg/cachegen/typefunctions/`.

- One emitter file, `json_prepare_clone.go`. `EmitVisitor` is one switch on the kind (visitor rule kept). Leaf arms
  return fixed text (`v.toString()`, `null`, `v.toJSON()`, `v.toISOString()`, `v.href`). Atomic JSON kinds return
  empty (the copy is the value). Non-data kinds return not supported (`CodeNS`).
- Composite arms, each a function in the file:
  - **object**: one `safePropEmit` per declared prop (its clone expression, accessor, optional, enumerability guard,
    drop-when-undefined). No index signature: the shared `buildSafeObjectClone` (a `{…}` literal as an expression,
    or a `const _r=…; if (…) _r.k=…; return _r;` block when a prop is optional). With index signatures:
    `buildSafeIndexSignatureObject` (`const _r = {…}`, a `for…in` walk with one arm per signature, guarded arms
    through `writeGuardedArm`, a catch-all arm or a raw key copy, then the optional prop writes through
    `writePropAssignments`). No prop: `return {}`;
  - **class**: the object arm wrapped by `wrapSafeWithClassSerializer` (`class_serializer.go`): the registry branch
    `if (cs_x && cs_x.serialize) return cs_x.serialize(v); <structural returning>`, or the scriptc static form
    `return X.ser(v)`;
  - **array**: empty when the element type is extra-proof, else `v.map(function(e0){return <child>})`;
  - **tuple**: the fixed-length wire builds `[<slot>,…]`, a rest slot as `v.slice(n).map(…)` (or the bare slice when
    the element clones to itself), batch-null slots at the root as `(acc === null ? null : <child>)`, optional slots
    as `(acc === undefined ? <absent> : <child>)`. The short wire spreads the rest in place and trims the tail with a
    hoisted `trimTuple(…, v.length)` context item when a slot is optional;
  - **index signature** alone: `const _r = {};for (const k0 in v) {…_r[<key>] = <child>;}return _r`;
  - **union** over the flat layout (`emitUnionPrepareForJsonCloneLayout`): a prologue of class serializer lookups,
    one `if (<guard>) return <member clone>;` clause per atomic dispatch arm, object members as one merged literal
    (or one literal per member under scriptc's typed union arms), `[index, value]` envelopes when the union needs a
    discriminator, then ` throw new Error(<context item>)`;
  - **Map / Set**: `const a0 = [];for (const e0 of v) a0.push(<entry>);return a0`, with a shortcut that pushes the
    entry as is when every inner type is JSON-compatible and extra-proof.
- Every child goes through `safeChildExpr` (the child as an expression: empty child = the accessor, a block child =
  a hoisted ctx fn call) or `safeMemberExpr` (the same, with a TS-only `!` on an optional member's accessor). About
  ten call sites in the file, three of `safeMemberExpr`. These are the only places the walk compiles a child.
- Five hoists into context functions (`CreateFnInContext`): `safeChildExpr`'s block child, the merged union object
  when it needs locals, the typed-union-arm accumulator (`memberArmAccumulator`), the open clone of a union with an
  index signature member (`emitMergedObjectOpenClone`), and a merged prop with several candidates
  (`emitMergedPropPrepareSafe`).
- Family options: only `typedBody: typedBodyWire`. No `typedWire` walk (`SupportsTypedWire` does not list `pjs`),
  no `prefixesDepPath`, no circular guard (its `EmitCircularGuard` panics). So it never reaches the typed-wire frames
  (`inlineFrame`, `looseFrame`) or the dependency path wrapper. Re-check: its `FamilyOptions`, and search the file
  for `inlineFrame` / `looseFrame`.
- What varies the output: emit mode `ts` (`tsAnn` spans: accumulator types, casts, `!`), `FixedTuples` (the fixed
  tuple wire, batch nulls), the target profile (scriptc: `StaticClassHandlers`, `TypedUnionArms`,
  `CastsTypeofOperand`, `LooseReorderedKeyedWrites`, `RefusesDynamicRoots`), and the class registry. No variant
  options.
- `Finalize` folds `""` and `return v` into the noop body; it runs on the printed body after the join.

### Who else calls this code (the hard part)

- **JSON compact (`cj`, `json_compact.go`, part 3d) calls six of these functions directly** from its own text-mode
  `EmitVisitor` and object arm, and returns their results to its walker as is:
  `emitObjectPrepareForJsonClone` (its keyed object path), `emitArrayPrepareForJsonClone`,
  `emitTuplePrepareForJsonClone`, `emitIndexSignaturePrepareForJsonClone`, `emitUnionPrepareForJsonCloneLayout`
  (with its own compact layout), `emitLiteralPrepareForJsonClone`, plus `wrapSafeWithClassSerializer` around its
  own object arm. It also calls the string helpers `safeMemberExpr` (its positional object) and `safeChildExpr`
  (its Map / Set).
- Nobody else: no caller of `PrepareForJsonCloneEmitter{}` outside tests and the registry, no throwaway-context call
  of its `EmitVisitor`. `json_composite.go` names the family by string and reads cached text only;
  `json_restore_clone.go` names the union layout function in a comment only. Re-check: search the package for each
  function name outside `json_prepare_clone.go` and the tests.
- 3i (folded into 3g) assigned `wrapSafeWithClassSerializer` to this part; 3b leaves it untouched.
- Unknown keys (3f) shares `safeChildExpr`, `safePropEmit`, `indexArm`, the prop writers and `buildSafeObjectClone`
  (below).

### What 3f leaves (re-check when the build starts)

3f converts unknown keys first and gives the shared clone helpers their node forms, per the shared helper
convention:

- the node-aware child primitive beside `safeChildExpr`: returns `(RTCode, ok)` (empty child = the accessor as the
  walker's text code, block child = the hoisted call as text, else the child's own result); `safeChildExpr` is its
  printing wrapper;
- a code field on `safePropEmit` and `indexArm` beside the string `expr` / `valueExpr`;
- node forms of `writeGuardedArm`, `writeRequiredPropLiteralEntries`, `writePropAssignments` and
  `buildSafeObjectClone`, writing into a code builder; their string forms are printing wrappers;
- `writeIndexWalkOpen` stays text, reusable from a builder;
- node forms of `asTypeOf` and `classDeserializeExpr` (this family does not call either).

3f's plan has this part move its own callers to the node forms, and part 4 delete the string fields and every
wrapper. After this part, though, the string `expr` / `valueExpr` fields and the string forms of the three writers
and of `buildSafeObjectClone` have no caller left (compact uses none of them; unknown keys moved to the node forms
in 3f). Dead code with no caller goes in the PR that removes its last caller (3d plans the same for its wrappers),
so this part deletes them. Re-check by finding references; keep any that still has one. `safeChildExpr`'s wrapper
stays: compact and the typed-wire walks still call it.

If 3f's names or shapes differ from the above when this part starts, reuse what is there; a missing node form is a
related finding, converted here with its own commit and test.

### Places that read a child's text back (kept in phase A by printing at build time)

Phase A keeps every text read by printing the child (`Src()`, kept, so each subtree prints once) when the node is
built. Part 5a replaces them with node fields. In this family:

1. `safeMemberExpr`: the clone equals the narrowed accessor (`acc!`) → it returns the plain accessor instead. The
   read changes the text, so the plain accessor joins as text (part 2's precedent for the tuple rest strip).
2. Fixed tuple slot at the root: the clone differs from its accessor → the batch-null wrap.
3. Rest slot (`restSlicePrepareForJsonClone`): the clone equals the element variable → the bare slice, no `.map`.
4. `emitMergedPropPrepareSafe`: any candidate's clone differs from the accessor → the dispatch is hoisted, else the
   plain accessor.
5. `emitMergedObjectOpenClone`: every prop's clone equals its accessor (and no guard) → the value as is, no copy.

Keep each as a compare on the printed child, as today, not an "is empty" test; proving them equivalent is 5a's job.

Not text reads: `TsText(v)` in the typed union arms reads the parent's own accessor string (a phase C item, the
umbrella lists it); the Map / Set shortcut is a type test. Glue reads that become listed children: `clone.Code` in
the merged union literal (two reads) and `structural.Code` in `wrapSafeWithClassSerializer` (two reads).

### Decisions that bind this part

From the umbrella, part 2 and the coordinator (2026-12-20):

- A node is its own text pieces plus its listed children, never a child's text pasted in. Every decision runs when
  the node is built, in today's order: `NextLocalVar` (watch `cr` result locals, `k` key vars, `e` / `a` in Map /
  Set, which are allocated before the children compile, and must stay before), context items (`trimTuple`, the
  encode error var, the `cix_` lookups), diagnostics (`reportMemberDrop`, `reportIndexDrop`, the undiscriminated
  scriptc union report), `setLocalVarType`, extra-proof memo stores. The print only joins.
- A print function captures only finished values; the code builder does that.
- Empty means no node and no text. Empty and not-supported results carry no node: drop `Code: ""` from those
  literals (35 of the 53).
- Context items and hoisted ctx fn bodies stay text (part 2, settled with the owner): a hoisted body is printed when
  it is hoisted, the call is a text node.
- Spacing and parentheses are the emitter's; the join adds nothing.
- The tree lifetime rule: a node lives inside one `Compile`; nothing outside the tree holds one.
- Shared helper convention (C2): a shared string helper gets a node form and keeps its old string form as a
  one-line printing wrapper; never edit a sibling family's call sites ahead of its part; part 4 deletes the
  wrappers. The exception, 3b's: a shared entry point that returns `RTCode` and is called directly by text-mode
  families prints its node at exit when the calling walker is in text mode, guarded by the test-only leak guard. No
  other mode-following builder.
- Each part moves only the `.Code` reads it can reach to the reader methods (C5).
- Each part adds its rows to the lifetime table (C4).
- The PR runs the comparison tool (`pnpm miondevx core output-compare`, full run, after the final rebase) and pastes
  its summary. No new speed measurement (the owner's go on part 2 covers phase A).

## Blockers

- **Silent wrong output from a direct `.Code` read.** In node mode a child result carries a node and `Code == ""`.
  A reader still on `.Code` sees "noop": the slot silently becomes the identity or drops out. Two such readers sit
  on this family's walk once 3f is in:
  - `wrapSafeWithClassSerializer` reads `structural.Code`. Left as is, a registered class `class P {d: Date}` would
    clone as `…serialize(v); return v`: the input shared by reference, the Date never turned into a string, no
    error;
  - the merged union literal reads `clone.Code` (the expression, and the hoisted block).

  Every other read of a child on this walk goes through 3f's primitive or prints through the reader methods
  (`wrapAsCtxFn`, the walker). The union helpers this family calls (`atomicEncodeDispatch`, `classNullCheck`,
  `unionMemberValidateCheck` with its throwaway validate call, the guards) take and return strings built from
  accessors, never a child result. Re-check: list every function the `pjs` walk reaches that receives an `RTCode`
  or the result of a converted function, and confirm each reads through `IsEmpty()` / `Src()` / `AsNode()` or a
  builder. Solution: both readers move to the methods (Design). Proof: the comparison tool and the JSON suites.
- **Compact is text and calls six of the converted functions directly.** If they return nodes, compact's text-mode
  walker receives them; 3b's leak guard fails every compact test, and without the guard compact's own reads would
  risk the same silent drop. Solution: each of the six (and the class wrap) passes its result through 3b's "form
  for this walker" exit helper. In a `pjs` walker it does nothing; in a `cj` walker it prints, so compact gets
  `RTCode{Code: <same string as today>}`. Inside the family, calls go node to node; only the outer exit prints. When
  3d turns compact's node mode on, the prints turn off by themselves; part 4 deletes the helper. Rejected:
  - **Renamed node forms, old names as printing wrappers** (the general convention): seven wrappers and seven new
    names, compact keeps the old names until 3d switches every call and deletes them, and the `…Node` names stay
    after part 4 unless renamed again. The exit print is exactly the shape C2 allows for an `RTCode` entry point
    that text families call directly, and 3b uses it for the same case (`emitPropertyRestoreFromJson` and friends).
    Acceptable fallback if the coordinator reads C2 as 3b-only; same output either way.
  - **Moving compact's call sites to read through `Src()`**: 3d's work, against the convention.
  - **A builder that follows the walker's mode**: C2 forbids any besides the exit print.
- **`safeMemberExpr` is a string helper compact also calls.** Solution, the convention as written: a node form
  (returns `(RTCode, ok)`, text read 1 inside) that this family calls, and `safeMemberExpr` becomes its printing
  wrapper for compact. 3d moves compact to the node form and drops the wrapper if it has no caller left.
- **A union member's clone is used in two dispatch arms.** A class member appears in both its identity arm and its
  structural fallback arm (`atomicEncodeDispatch`), and today one compiled string serves both. With nodes the same
  member node is listed twice by the union node. Checked: the tree check accepts it (its re-run replays each listed
  child once and finds it printed by the parent; the "printed by" map keys on the first print), the tree walk and
  the lifetime test dedupe by pointer, and the kept print makes the second print free. Solution: keep one node per
  member and glue it in each arm; do not compile the member twice (it would allocate locals twice and change
  output). Rejected: printing the member and gluing text (pastes child text).
- **Hoisted bodies need printed children.** The five hoists take text (context items stay text). Solution: each
  builds its body with the same node builder, prints it (`Src()`), and hoists the text; the call comes back as a
  text node. Their children are then not listed in the tree, the known part 2 limit, gone in 5b.
- **Tests that call the converted functions directly and read a string.** The fixed-tuple test in `tsmark_test.go`
  calls `restSlicePrepareForJsonClone` and reads its string through `TsText` / `JsText`. Solution: read `Src()` of
  the result. Re-check: search the tests for each converted function's name; the other `pjs` tests read
  `Walker.Code` or `Compile` output, which is unchanged.
- **The lifetime and tree checks cover only converted families.** Solution: add `prepareForJsonClone` rows to the
  lifetime table (Tests). The tree check then runs on every `pjs` compile in the package tests on its own.
- **`typefunctions` changes almost daily.** Keep the PR short, rebase often, run the comparison tool on the final
  rebased tip.

No other blocker found. Checked: no typed-wire frame or dependency path wrapper on a `pjs` walk; the disk cache and
the JSON composite cache hold rendered text; no `RTCode` field is added (`TestRTCode_HasNoThrowMessageChannel`
unchanged); no marker API change (no paired `getRunTypeId` tests); the visitor rule is untouched (`EmitVisitor` and
`extraProofVisitor` keep one switch each); the statement join helpers are not used on this walk (only
`atomicEncodeDispatch` joins its own lookup text).

## Design

### End state of this part

- **The family option.** `PrepareForJsonCloneEmitter` sets `returnsNodes` beside `typedBody: typedBodyWire`.
- **Leaves.** `EmitVisitor`'s leaf arms return text nodes; empty and not-supported results carry no node.
  `emitLiteralPrepareForJsonClone` (shared) builds its bigint text the same way and passes its exit (below).
- **Shared entry points with an exit print.** `emitObjectPrepareForJsonClone`, `emitArrayPrepareForJsonClone`,
  `emitTuplePrepareForJsonClone`, `emitIndexSignaturePrepareForJsonClone`, `emitUnionPrepareForJsonCloneLayout`,
  `emitLiteralPrepareForJsonClone` and `wrapSafeWithClassSerializer` keep their names and signatures. Each builds a
  node, and every return passes through 3b's exit helper (one place per function, for example a thin outer function
  over the node-building body). Inner helpers (`buildSafeIndexSignatureObject`, `emitShortTuplePrepareForJsonClone`,
  `restSlicePrepareForJsonClone`, `mergedObjectPrepareLiteral`, `emitMergedPropPrepareSafe`, Map / Set) return
  nodes and never print, except at a hoist.
- **Children.** Every child comes from 3f's node-aware primitive or the new node form of `safeMemberExpr`; each
  `safePropEmit` and `indexArm` this family builds fills the code field only.
- **Arms on the builder.** Each arm writes its fixed text and child codes in order into one builder, then finishes
  it:
  - object: 3f's node form of `buildSafeObjectClone`, or the index signature object below, or `return {}` as text;
  - index signature object: `const _r … = {` + required entries (3f's node writer) + `}…;`, the walk open as text,
    guarded arms (3f's node writer), the catch-all `_r[<key>] = <child>;` or the raw key copy text, `}`, the
    optional writes (3f's node writer), `return _r`;
  - array: `v.map(function(e0…){return ` + child + `})`;
  - fixed tuple: `[`, slots separated by `,`, each slot text around its child (batch-null and optional wraps), `]`;
    a rest slot is the node of the rest helper (text read 3 picks the bare slice as text);
  - short tuple: the same literal; when a slot is optional, the literal is wrapped as `trimTuple(` + literal +
    `,v.length)`, with the context item set where it is today (after the slots);
  - index signature alone: the block around one child;
  - union: the prologue text, then each clause `if (<guard>) ` + the member's return (`return ` + child + `;`, or
    `{const cr0 = ` + child + `;<null check>return cr0;}`), clauses separated by one space, the object clause(s),
    then ` throw new Error(<var>)`. Each atomic member's return is one node, built once in today's order, glued in
    every arm that selects it. Envelopes (`[i,` … `]` + cast, `[-1, ` … `]` + cast) are text around the child;
  - merged union literal (`mergedObjectPrepareLiteral`) returns an `RTCode`: the positional slots as a builder; the
    plain object as 3f's `buildSafeObjectClone` node when it is an expression; the hoisted call as text when it is a
    block, an open clone or a member accumulator;
  - Map / Set: the shortcut stays one text; otherwise the loop text around the entry (`[k,v]` for a Map, the single
    child for a Set).
- **`wrapSafeWithClassSerializer`** reads `structural` only through `IsEmpty()` / its code type / the builder: the
  scriptc branch is text, a block structural is glued as is, an expression structural is glued after `return `, an
  empty one writes `return v` as text. Not supported passes through.
- **Hoists** (`safeChildExpr`'s own is 3f's): the merged literal's block, `memberArmAccumulator`,
  `emitMergedObjectOpenClone` and the multi-candidate `emitMergedPropPrepareSafe` build their body with the builder
  (3f's node writers included), print it at hoist time and return the call as text. Text reads 4 and 5 compare
  the printed children there.
- **`safeMemberExpr`**: a node form returning `(RTCode, ok)`; the old name is its printing wrapper for compact.
- **3f's string leftovers**: the string `expr` / `valueExpr` fields and the string forms of the three writers and of
  `buildSafeObjectClone` lose their last caller here and are deleted (a removed thing leaves no trace).
- **What stays text**: `EmitDependencyCall` (the walker wraps it), context items and hoisted bodies, `tsAnn` spans
  inside text pieces (part 7d), `Finalize`, the union guard and lookup helpers, `cloneTypeAnn` and the other type
  text helpers.

```go
// array arm, after: names and the child decided now, the print only joins
elemVar := ctx.NextLocalVar("e")
// … setLocalVarType and elemAnn as today …
elem, ok := safeChildCode(rt.Child, elemVar, ctx) // 3f's node-aware primitive, whatever its name
if !ok { return RTCode{Type: CodeNS} }
return formForWalker(ctx, wrapped(v+".map(function("+elemVar+elemAnn+"){return ", elem, "})", CodeE)) // 3b's exit
```

### Stages (commits; each leaves the tree green and the output unchanged)

1. Check the base: 3b's exit helper and leak guard, 3f's node forms, 3h's lifetime table are in; list every function
   the `pjs` walk reaches (Blockers, readers audit) and every caller of the seven shared entry points.
2. `safeMemberExpr` node form, the old name as its wrapper; unit test. No output change.
3. `wrapSafeWithClassSerializer` on readers and the builder, with its exit print; unit test in both walker modes.
   No output change.
4. The emitter on nodes: every arm and inner helper through the builder, the six entry exits, the union's shared
   member nodes, the hoists, the option on, the direct-call test read through `Src()`, the lifetime rows. 3f's
   string leftovers deleted. `--quick` comparison shows no change.
5. Simplify-comments pass over the touched source files; rebase; full comparison run, summary in the PR description.

## Tests

- **Tree check** runs on every `pjs` compile in the package tests once the option is on (part 2's `TestMain` hook):
  `json_prepare_clone_ctxfn_test.go`, `json_prepare_clone_literal_test.go`, the `pjs` rows of `typed_wire_test.go`,
  `tsmark_test.go`, `fixed_flip_test.go`, `json_tuple_wire_test.go`, `kind_rows_test.go`, the union tests
  (`union_flat_stripped_prop_test.go`, `union_class_subclass_test.go`, `union_enum_guard_test.go`), the index
  signature and unsafe key tests, `user_strings_test.go`. Break one child list in an arm on purpose, watch it fail,
  restore it.
- **Leak guard** (3b's) runs on every `cj` compile: `union_flat_compact_test.go`, the `cj` rows of
  `typed_wire_test.go` and the composite tests. Drop the exit print in one entry point on purpose, watch a compact
  test fail, restore it.
- **Unit tests** (Go):
  - `safeMemberExpr`'s node form prints what the wrapper returns, for a required member, an optional member whose
    clone is the narrowed accessor (text read 1), and an optional member that transforms;
  - `wrapSafeWithClassSerializer` in a node-mode and a text-mode walker: registry branch with a block, an expression
    and an empty structural, scriptc with and without `serialize`, not supported; the text-mode result carries
    `Code` only, the node-mode result a node, the same text;
  - a union with a class member (`Date | P` with `P` a registered class): the union node lists the member node in
    both arms and the tree check passes.
- **Lifetime test**, both shapes (walker kept alive, real render path kept alive), a `prepareForJsonClone` row. A
  dump with every arm that glues a child:
  - an object with required, optional, enumerability-guarded and `any` (drop-when-undefined) props;
  - an object with an index signature beside a prop: a guarded arm, a catch-all arm, an absent (`undefined`) arm;
  - a standalone index signature of objects;
  - a registered class (the `cs_` wrap) and an anonymous class;
  - an array of objects and a `bigint` literal;
  - a short tuple with an optional slot (`trimTuple`) and a rest of objects; a fixed tuple run (`FixedTuples`) with
    an optional slot, a root batch-null slot and a rest;
  - unions: `Date | string`, a registered class member beside `null` (the `cr` null check), a discriminated union
    of objects with a multi-candidate merged prop (hoisted dispatch), a union with an index signature member (open
    clone), and a scriptc typed-union-arms run (member accumulators);
  - a Map and a Set of objects, and a `Set<string>` (the shortcut);
  - a recursive type (a dependency call);
  - a `partial` root whose last member latches not supported after its siblings built nodes (for example a tuple
    slot typed as a function; re-check it latches rather than drops).
  - Variants: plain and typed emit mode, the default and scriptc profiles. Each shape asserts a minimum depth.
- Every existing `typefunctions` and resolver Go test passes. The JS suites pass on a bootstrapped host
  (`pnpm test`, the JSON clone and compact suites included): output is unchanged, so no assertion moves.
- **The comparison tool**: zero bytes changed vs the base, every emit mode (`code`, `functions`, `both`, `ts`),
  the `scriptc` runs and the option variants, warm equal to cold. Full run after the final rebase, summary in the
  PR description. It proves both `prepareForJsonClone` and `compactForJson` (which now prints through the exits).
- No marker API change, so no paired `getRunTypeId` tests.
- Run the add-diagnostic checklist before editing `typefunctions/` (the emit arms change shape, not behavior).

## Docs

None: generated output and every user-facing behavior stay the same.

## Fuzzing

None new: output is byte-identical and the comparison tool is the oracle. The generated-code oracle (`GC-GUARD`) and
the JSON round-trip fuzz lanes run unchanged.

## Out of scope

- The decode side, `restoreFromJsonClone` plain walk and typed restore walk: part 3c2.
- JSON compact's own arms and its call sites (its Map / Set, positional object, and its calls to the wrappers of
  `safeChildExpr` and `safeMemberExpr`): part 3d. 3d turns compact's node mode on, which silences the exit prints.
- The typed-wire walks' calls to `safeChildExpr`: parts 3e3 and 3c2.
- `asTypeOf`, `classDeserializeExpr` and unknown keys' use of the shared helpers: part 3f (done before).
- The mutating JSON pair's class wraps and the union helpers in `union_flat.go`: part 3b (done before).
- Deleting the exit helper, `RTCode.Code`, the readers' fallbacks, the `returnsNodes` option and the remaining
  wrappers (`safeChildExpr`, `safeMemberExpr`): part 4 (or 3d for wrappers it leaves without callers).
- The text reads kept here (reads 1 to 5): part 5a. Ctx fn calls as nodes, hoisted bodies as subtrees: part 5b.
- `TsText(v)` in the typed union arms: phase C (5a / 8 per the umbrella). The `tsAnn` spans: part 7d.
- Any speed or memory measurement: part 2's go covers phase A.

## Limits

- The five text reads stay; each prints its child at build time, which the kept print makes free afterward.
- Compact pays a throwaway node per shared call until 3d: the entry points build nodes from compact's text children
  and print them at exit.
- Hoisted bodies stay text, so a walk over a `pjs` tree does not reach a hoisted subtree (merged union objects with
  locals, member accumulators, open clones, multi-candidate props) until part 5b.
- Inline TypeScript inside Go tests is not in the comparison tool's corpus; those tests check their own strings.

## Done when

- `prepareForJsonClone` returns nodes from every arm and its family option is on. No function on its walk reads a
  child's `.Code`; no arm pastes a child's text into a string except at a hoist (context items stay text).
- The seven shared entry points hand compact the same text as today through 3b's exit helper; the leak guard passes
  over every compact test and was seen failing with one exit print dropped.
- `safeMemberExpr` has a node form, its old name a printing wrapper; 3f's string fields and string writer forms are
  gone if they have no caller.
- The comparison tool, full run after the final rebase, shows no byte changed; its summary is in the PR description.
- All Go and JS tests pass. The tree check ran over this family's tests and was seen failing on a broken child list.
  The lifetime test passes for `prepareForJsonClone` in both shapes.
- The umbrella ticks 3c1 `done (#PR)`, and this todo moves to `docs/done/feature-generated-code-ast/` with
  `final-size`.
- The simplify-docs pass ran on every touched page (none expected) and the simplify-comments pass on every touched
  source file, each committed on its own.
