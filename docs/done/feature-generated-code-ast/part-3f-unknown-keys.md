---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-20
---

# Generated code as nodes, part 3f: the unknown keys family returns nodes

## Size

`complex`: one PR in one area (`cachegen/typefunctions`). The emitter is about 790 lines with about 40 `RTCode{…}`
literals. It also gives node forms to shared clone helpers that the prepare clone family (3c1) and, through the
child primitive, JSON compact (3d) and the typed-wire walks (3e3, and 3c2's typed restore walk) keep calling in
their string forms.

Final: `complex`, as planned. One emitter converted, six shared helpers given node forms, two test rows and the
lost-frame check extended.

## Status

Part 3f of the `feature-generated-code-ast` umbrella (phase A, one family per PR). Fifth in part 3's build order
(coordinator's decision, 2026-12-20: 3h -> 3a -> 3g -> 3b -> 3f -> 3c1 -> 3e1 -> 3e2 -> 3e3 -> 3c2 -> 3d -> 4, one
part at a time). Waits for 3b, and through it 3g, 3a (the statement join node forms) and 3h (the node type in its
own package, the lifetime test as a table). Also parts 0, 1 and 2, all done: the squeeze is gone, the comparison
tool exists, and the node type, `RTCode` readers, the walker's node mode and the tree check are in. 3c1 comes next
and finds this part's node forms of the shared clone helpers ready. Part 4 removes what this part keeps for the
transition.

## Todo check (2026-12-21, c45ddda..05631eb)

- The commits since this plan are 3g's and 3b's. None touches `remove_unknown_keys.go`, `json_prepare_clone.go` or
  `typed_wire.go`. 3b touched `class_serializer.go`, but `classDeserializeExpr` / `classSerializeExpr` are unchanged.
- Counts hold: 27 `safeChildExpr` call sites (3 here, 11 prepare clone, 9 `typed_wire.go`, 2 `typed_wire_union.go`, 1
  `typed_wire_compact.go`, 1 `json_compact.go`), and the walk's five `.Code` reads listed in Blockers.
- Reused from earlier parts: `codeBuilder`, `wrapped`, `joinedCodes`, the walker's `textCode`, the leak check, the
  lifetime table with `lifetimeProperty` and the `registersAcc` flag.
- Two additions (coordinator, 2026-12-21): the three families join the lost-frame check (`lostFrameFamilies`), and the
  lifetime registrations add a second class with no `serialize`, for the scriptc `des(…)` over a hoisted copy.
- Scope, size and decisions unchanged.

## Problem

`removeUnknownKeys` builds a copy of a value that keeps only the declared keys. Its emitter still returns finished
strings (`RTCode.Code`) and pastes each child's string into its own. The umbrella moves every family to `src`-only
nodes, one family per PR, with output byte for byte the same. This part does that for the unknown keys family.

"Unknown keys" here means the three `removeUnknownKeys` families. They are one emitter (`RemoveUnknownKeysEmitter`)
with three `sharedValues` modes: `removeUnknownKeys` (warn), `removeUnknownKeysShared` (share),
`removeUnknownKeysRefuse` (refuse). The strict key checks of validate, validation errors and parse are not this
family. Their helpers (`unknownkeys_shared.go`) return leaf text with no child. The validation errors unknown-key
report (`unknownkeys_errors.go`) belongs to part 3a.

## Context

### How the family builds code today

Measured on main at 439e8e9; paths under `ts-go-runtypes/pkg/cachegen/typefunctions/`.

- One emitter file (`remove_unknown_keys.go`). `EmitVisitor` is one switch on the kind. The arms:
  - **leaves** return fixed text: `new Date(v.getTime())`, `new URL(v.href)`, `globalThis.Temporal.X.from(v)`,
    `v.slice()`. Immutable kinds return empty, meaning "the copy is the value itself";
  - **a shared or refused value** (function, promise, opaque class) returns empty, or not supported (`CodeNS`) when
    `sharedValues: 'refuse'` refuses it;
  - **object** (`emitObject`): collects the declared props, each a `safePropEmit` whose `expr` is the child's clone
    expression. With no index signature and no class, it calls the shared `buildSafeObjectClone` and returns
    `"return " + clone.Code`. Otherwise it calls its own `buildIndexObject`;
  - **index object** (`buildIndexObject`): `const _r = …;`, a `for…in` walk with one arm per signature (each
    `indexArm.valueExpr` is a child clone), a symbol walk, then the declared prop writes. It uses the shared writers
    `writeIndexWalkOpen` (text only), `writeGuardedArm`, `writeRequiredPropLiteralEntries` and
    `writePropAssignments`;
  - **array**: `v.map(function(e0){return <child>})`, or `v.slice()` when the child is the identity;
  - **tuple**: an array literal of member clones. Rest members are `...<slice>.map(function(eN){return <child>})`
    and optional members are `(acc === undefined ? undefined : <child>)`. Then come `.slice(0, v.length)` and/or a
    typed `as T_x` suffix (`asTypeOf`, typed_wire.go);
  - **union** (atomic members only; object members are refused): `if (<guard>) return <child>;` per member that
    transforms, then ` return v`;
  - **Map / Set**: `const _cN = new Map<…>(); for (const eN of v) _cN.set(<k>,<v>); return _cN;`;
  - **scriptc class** (`emitScriptcClass`, static class handlers): a registered class with `serialize` becomes
    `X.des(X.ser(v))`. Otherwise the object copy is hoisted to a ctx fn and wrapped in `X.des(<call>)`
    (`classDeserializeExpr`, class_serializer.go), read through `copied.Code`.
- Every child goes through one shared primitive, `safeChildExpr` (`json_prepare_clone.go`). It sets the child
  accessor, calls `CompileChild` and returns text:
  - an empty child: the accessor (the copy is the value);
  - a statement or block child: hoisted into a ctx fn, returns the call;
  - else the child's text.

  It reads `childRT.Code` directly, not through the part 2 readers. It is the only place on this family's walk that
  compiles a child.
- `elementExpr` wraps `safeChildExpr` for array, tuple, union, Map and Set slots. It shares or refuses an opaque
  value first.
- `Finalize` folds `""` and `return v` into the noop body. It runs on the printed body, after the join.
- The family has no variant options: the operation's axis is none. What changes its output is the emit mode (typed
  or plain, through `tsAnn`), the target profile (scriptc: `DataOnlyValues`, `StaticClassHandlers`,
  `TypedUnionArms`) and the `sharedValues` mode.
- It uses no typed-wire frame (`inlineFrame`, `looseFrame`) and no dependency path wrapper. Re-check: its
  `FamilyOptions` sets only `keepsNestedNonData` and `typedBody: typedBodyValue`. So the walker's node mode from
  part 2 covers everything the walker does for it.
- No other family calls its emit functions. Re-check: search the package for `RemoveUnknownKeysEmitter` and its
  `emit…` functions outside `remove_unknown_keys.go` and the tests. Only `diag_codes.go`, `families.go`,
  `walker.go` (the circular-guard panic) and `override.go` name it, and none of them reads its code.

### Places that read a child's text back (kept in phase A by printing at build time)

Phase A keeps every text read by printing the child (`Src()`, kept, so each subtree prints once) when the node is
built. Part 5a replaces them with node fields. In this family:

1. `emitArray`: the child clone equals the element variable → `v.slice()`.
2. `emitTuple` rest member: the child clone differs from the element variable → the tuple transforms.
3. `emitTuple` member: the child clone differs from the member accessor (with its `!`) → it transforms, and an
   optional member gets the `=== undefined` wrap.
4. `emitUnion`: the member clone equals its read → no clause (the ` return v` tail covers it).
5. `emitNativeIterable`: the slot clone differs from its accessor → the Map / Set is rebuilt entry by entry.
6. `safeChildExpr`: a statement or block child is printed into a ctx fn body. Part 2 settled that the hoist stays
   text in phase A.

Reads 1 to 5 compare a child's printed text with an accessor the emitter wrote. Keep them as compares on the printed
child, not an "is empty" test. They are equivalent today, since the primitive returns the accessor exactly when the
child is empty. But proving that for every child shape is 5a's job, and a pure conversion must not change the rule.

Two more reads are not decisions but glue: `"return " + clone.Code` in `emitObject` and `copied.Code` in
`emitScriptcClass`. They become listed children (Design). `buildIndexObject` also tests `symbolExpr != ""`. That is
not a text read: it only means "a symbol signature exists", and it becomes that boolean.

### Decisions that bind this part

From the umbrella and part 2:

- A node is its own text pieces plus its child nodes, never a child's text pasted in.
- Logic stays in the emitters. Local names (`NextLocalVar`), context items, diagnostics (`EmitDiagnosticSlot`),
  the unsupported latch (`refuseWith`), `setLocalVarType` and every branch run when the node is built, in today's
  order. The print only joins. Watch the order around child compiles: for example `emitNativeIterable` allocates
  `_cN` after its children compile, and it must stay after.
- A print function captures only finished values. Part 2's builder (`codeBuilder`: `text`, `code`, `done`, and
  `wrapped` for one child) does that.
- Empty means "no node and no text". `IsEmpty()` decides without printing. Empty and not-supported results carry no
  node: drop the `Code: ""` from those literals.
- Context items and ctx fn hoists stay text. The hoisted call is a text node.
- Spacing is the emitter's. The join adds nothing.
- The tree lifetime rule: a node lives inside one `Compile`, and nothing outside the tree holds one.
- Each family PR runs the comparison tool (`pnpm miondevx core output-compare`, full run, after the final rebase) and
  pastes its summary. Zero bytes changed, every emit mode and target.
- The owner judged the speed on part 2's numbers (go, 2026-12-20). The umbrella asks no new measurement per family
  part.

The coordinator's shared helper convention, for every 3x part:

- A shared string helper converts with the first part whose walk reaches it. It gets a node-returning form, and its
  old string form stays as a one-line printing wrapper for callers in families not yet converted.
- Part 4 deletes every wrapper.
- Never edit a sibling family's call sites ahead of its own part.
- Each part moves the `.Code` reads it can reach onto the reader methods. No package-wide sweep.
- No mode-following builder (coordinator's decision, 2026-12-20); the one exception is 3b's exit print at shared
  entry points that text-mode families call.
- `safeChildExpr` (coordinator's decision, 2026-12-20): its node form comes with this part. Its reads in text-mode
  callers are owned by 3e1, which turns parse's node mode on and pins the typed parse of `{a: Rec}` (`Rec`
  recursive) keeping `ctxFn0(v.a)`. This part's wrapper ("call the node form, return `.Src()`") already reads through
  the reader methods; 3e1 confirms it and adds the pin test.

## Blockers

- **Silent wrong output from a direct `.Code` read.** In a node-mode walker a child's `RTCode` carries a node and
  `Code == ""`. A helper that reads `.Code` sees "noop", and that slot silently becomes the identity or drops out.
  Here that means the copy shares mutable children: `{a: {b: 1}}` would copy as `{a: v.a}`, so
  `clone(x).a === x.a`. Nothing fails at build time.

  Every `.Code` read on this family's walk (checked on main, re-check at plan time):
  - `safeChildExpr`'s three: the empty test, the hoist body and the return;
  - `emitObject`'s `clone.Code`;
  - `emitScriptcClass`'s `copied.Code`.

  Everything else the walk calls returns or reads text it builds itself (guards, accessors, type annotations, the
  flat union layout) or already uses the readers (`wrapAsCtxFn`, the walker). Solution: the node-aware child
  primitive reads through `IsEmpty()` / `Src()` / the child code, and the two glue reads become listed children.
  Proof: the comparison tool and the cloning suites.
- **The clone helpers are shared with families that stay text.** `safeChildExpr` has about 27 call sites: 3 in this
  family, the rest in prepare clone (3c1), JSON compact (3d) and the typed-wire walks (3e3, 3c2). `safePropEmit`,
  `indexArm`, the three writers that write a child, and `buildSafeObjectClone` are shared with 3c1. Solution, per
  the convention: each gets a node form and its string form becomes a printing wrapper over it (Design). No call
  site in those families changes, and their text output stays the same string. Rejected:
  - **Changing `safePropEmit.expr` / `indexArm.valueExpr` to `RTCode`.** It edits 3c1's call sites ahead of its
    part.
  - **A builder that follows the walker's mode (joins text at once in a text-mode walker).** It avoids throwaway
    nodes in the wrappers, but it is a new transition piece, and it still needs 3c1's own builders edited to use it.
    The coordinator ruled out mode-following builders (2026-12-20); the printing wrapper is the agreed convention.
  - **Node twins only for this family, with the string bodies kept apart.** About 100 lines duplicated, which 3c1
    would have to merge back.
- **Two more string helpers wrap a child: `asTypeOf` (typed_wire.go) and `classDeserializeExpr`
  (class_serializer.go).** Each gets a node form that glues the child between the pieces it adds. The string form
  prints it. Rejected:
  - passing `asTypeOf(rt, "", ctx)` to get the suffix: it relies on the function never treating an empty
    expression specially;
  - printing the child into the string: it pastes its text.
- **The scriptc class copy is always a hoisted call today.** `emitObject` returns a return block or not-supported,
  never an expression, so `emitScriptcClass` always hoists the copy, and the `des(…)` wrap always wraps a text node
  in phase A. Still glue it as a listed child: when part 5b makes ctx fn calls nodes, it needs no change here.
- **The lifetime test needs this family's rows.** 3h turned it into a table, one row per family (coordinator's
  decision, 2026-12-20). Solution: add rows for the three families, both shapes (Tests). Keep it a small table
  change.
- **`typefunctions` changes almost daily.** Keep the PR short, rebase often, and run the comparison tool on the final
  rebased tip.

No other blocker found. Checked:

- no cross-family caller of this emitter;
- no typed-wire frame or dependency path wrapper on its walks;
- no disk cache or format change: the cache stores the rendered text;
- no marker API change, so no paired `getRunTypeId` tests;
- no `RTCode` field added: `TestRTCode_HasNoThrowMessageChannel` stays as is;
- the visitor rule is untouched: `EmitVisitor` and the noop walk keep their one switch;
- the existing tests read the printed body (`Walker.Code`, `Compile`), not the emitter's `.Code`, except
  `TestEmitVisitor_UnwalkedKindsKeepTheirAnswer`, which already uses `IsEmpty()`.

## Design

### End state of this part

- **The node-aware child primitive** (`json_prepare_clone.go`, beside `safeChildExpr`). It returns `(RTCode, ok)`:
  - not supported → not ok;
  - empty child → the accessor as the walker's `textCode`;
  - statement or block child → the hoist, its body printed as today, the call as `textCode`;
  - otherwise the child's own `RTCode`.

  `safeChildExpr` becomes "call it, return `.Src()`". In a text-mode walker that is byte for byte today's string.
- **Node forms of the shared clone builders.**
  - `safePropEmit` and `indexArm` gain a code field for the clone expression, used by the node forms.
  - `writeGuardedArm`, `writeRequiredPropLiteralEntries`, `writePropAssignments` and `buildSafeObjectClone` each get
    a node form that writes into a `codeBuilder` and glues that field as a child.
  - Each string form becomes a printing wrapper: copy the string `expr` / `valueExpr` into the code field as text,
    call the node form, write or return its `.Src()` (`buildSafeObjectClone`'s wrapper returns `RTCode{Code: …}`).
  - `writeIndexWalkOpen` writes text only. The node path reuses it by writing its text into the builder; a
    `codeBuilder` method that accepts a `strings.Builder`'s output, or a version that returns the string, both work.
  - 3c1 (next part) moves its callers to the node forms when it converts; part 4 deletes the string fields and every
    wrapper.
- **Node forms of `asTypeOf` and `classDeserializeExpr`.** Each takes and returns `RTCode`. The string forms print
  them, and their other callers are untouched.
- **The emitter returns nodes from every arm** and turns on `returnsNodes` in its `FamilyOptions`. That converts
  all three families at once, since they share one emitter.
  - Leaves: `textNode` results.
  - `elementExpr` becomes the node-aware element primitive (share or refuse first, then the child primitive).
  - Array, tuple, union, Map / Set, index object, object and scriptc class each write their fixed text and child
    codes in order into a builder, then `done`. The text reads 1 to 5 print the child at build time and compare,
    as today; the arm then glues the same child code, so the later print is the kept one.
  - `emitObject` returns `wrapped("return ", clone, "")` for an expression clone, and a self-returning block clone
    as it is.
  - `emitScriptcClass` glues the hoisted call through the node form of the `des(…)` wrap.
  - `emitTuple`'s literal glues its parts with `,`, then the `.slice(0, v.length)` text, then the node form of
    `asTypeOf`.
  - `buildIndexObject`'s symbol test becomes "a symbol signature exists".
- **What stays text in this family:**
  - `EmitDependencyCall`: a string for every family, wrapped as a text node by the walker;
  - context items and hoisted ctx fn bodies;
  - the `tsAnn` spans inside text pieces (phase C, part 7g);
  - `Finalize`, which reads the printed body.

```go
// array arm, after: names and the child decided now, the print only joins
elemVar := ctx.NextLocalVar("e")
elem, ok := emitter.elementCode(rt.Child, elemVar, "array elements", ctx)
if !ok { return RTCode{Type: CodeNS} }
if elem.Src() == elemVar { return RTCode{Node: textNode(v + ".slice()"), Type: CodeE} } // text read, part 5a
return wrapped(v+".map(function("+elemVar+"){return ", elem, "})", CodeE)
```

### As built

- Names: the child primitive is `safeChildCode`; the code fields are `safePropEmit.code` and `indexArm.value`; the
  node forms are `writeGuardedArmCode`, `writeRequiredPropLiteralEntriesCode`, `writePropAssignmentsCode`,
  `buildSafeObjectCloneCode`, `asTypeOfCode` and `classDeserializeCode`; the element primitive is `elementCode`.
- New small helpers: `textExpr` (codenode.go, an expression mion wrote whole) and `textCodeProps` (fills the code
  fields from `expr` for the string forms). The keyed-write-order `as any` is a suffix on the prop's code
  (`withEnd`). `writeIndexWalkOpen` is unchanged: the node path writes it into a local `strings.Builder`, then
  passes that text to the code builder.
- `emitObject` never returns an expression: an object copy is always a return block, so in an expression slot it is
  hoisted as text. The arms that build blocks (object, index object, class, union, Map, Set) therefore reach a
  checked tree only as a function's root.
- The three families joined the lost-frame check (`lostFrameFamilies`). A ctx fn body is hoisted as text, so its
  frames sit outside the compiled tree: a test hook (`ctxFnBodyHook`, called by `wrapAsCtxFn` and `safeChildCode`)
  hands the check each hoisted body, and frames reached through one count as reached.
- Break test: pasting the array arm's child as text, and gluing it through a print function that does not list it,
  both fail the lost-frame check. The printed-by check does not see the second one: the compare printed the child
  first.

### Stages (commits; each leaves the tree green and the output unchanged)

1. **Shared clone helpers.**
   - The node-aware child primitive, with `safeChildExpr` as its wrapper.
   - The code fields on `safePropEmit` / `indexArm`.
   - The node forms of the three writers and `buildSafeObjectClone`, with the string forms as wrappers.
   - Unit tests.

   No call site outside these helpers changes. `--quick` comparison shows no change.
2. **The `asTypeOf` and `classDeserializeExpr` node forms**, with the string forms as wrappers. No output change.
3. **The emitter on nodes:** every arm through the builder, the option on, lifetime test rows for the three
   families. The comparison shows no change.
4. Simplify-comments pass over the touched source files, then rebase and run the full comparison. Paste its summary
   in the PR description.

### Order with the siblings

The build order runs one part at a time (coordinator's decision, 2026-12-20), so no sibling runs beside this part.
The seams:

- **3c1 prepare clone (next part):** same file (`json_prepare_clone.go`: the child primitive, `safePropEmit`,
  `indexArm`, the writers, `buildSafeObjectClone`). This part adds the node forms; 3c1 moves its own callers to them.
- **3e1 parse core:** owns the `safeChildExpr` reads and the `{a: Rec}` pin test (coordinator's decision,
  2026-12-20); this part's wrapper already reads through the reader methods.
- **3d JSON compact, 3e3 typed parse walk, 3c2 typed restore walk:** they call `safeChildExpr` (`json_compact.go`,
  `typed_wire*.go`). Through the wrapper they need no edit here; each moves to the node-aware primitive in its own
  part. `typed_wire.go` gets the `asTypeOf` node form, one hunk; 3e3 converts the shared typed-wire builders later.
- **3g (before this part):** converted the class handler and serializer; `class_serializer.go` gets the
  `classDeserializeExpr` node form here, one hunk. Rebase over 3g.
- **3b (before this part):** no shared function. 3b's union restore helpers in `union_flat.go` are not on this walk
  (it uses only the flat layout in `union_flat_layout.go`, which returns text it builds itself).
- **3a validation errors** owns `unknownkeys_errors.go`. This part does not touch it or `unknownkeys_shared.go`.
- **Every 3x part** adds rows to the lifetime test table (3h's).

## Tests

- **Node forms vs string forms** (Go unit): for the child primitive, the three writers, `buildSafeObjectClone`,
  `asTypeOf` and `classDeserializeExpr`, the node form's print equals the string form's text on the same inputs.
  Cover empty, expression, hoisted block, not supported, optional and required props, and guarded and catch-all
  arms. In a node-mode walker, the child primitive returns the child's own node (no copy).
- **Tree check:** it runs on every node-mode `Compile` in the package tests (part 2's `TestMain` hook), so the
  existing removeUnknownKeys tests exercise it once the option is on:
  - the typed and scriptc tests in `tsmark_test.go`, `typed_wire_test.go` and `fixed_flip_test.go`;
  - `nondata_agreement_test.go`, `unsafe_keys_test.go`, `user_strings_test.go`, `index_sig_repeat_test.go` and the
    pattern codec tests.

  Break one child list in an arm on purpose, watch it fail, then restore it.
- **Lifetime test** (the table in `codenode_lifetime_test.go`, one row per family since 3h): rows for
  `removeUnknownKeys`, `removeUnknownKeysShared` and `removeUnknownKeysRefuse`, both shapes (walker kept alive, real
  render path kept alive).
  - A dump with every arm that glues a child:
    - an object with required, optional and enumerability-guarded props;
    - an index signature with a sibling prop, and a symbol signature;
    - a class (the `Object.create` copy);
    - an array of objects;
    - a tuple with an optional member, a rest member of objects, and a `never` member;
    - an atomic union with a transforming member (`Date | string`);
    - a Map and a Set of objects;
    - a recursive type (a dependency call);
    - a method member (the shared or refused path).
  - A `partial` root whose last prop is an object-bearing union (not supported), so its siblings build nodes before
    the walk stops.
  - Variants: typed and plain emit mode, and the default and scriptc profiles. Under scriptc, include a registered
    class with and without `serialize` (the `des(…)` wrap).
  - Each shape asserts a minimum depth.

  As built (`safe_clone_code_test.go`, `codenode_lifetime_test.go`): the refusing family has its own row, whose root
  holds no method member (refusing it would make the root throw). Each block arm (index object, both classes, union,
  Map, Set) is also a root of its own, since in an expression slot it is hoisted as text. The objects are arrays of
  arrays of objects for depth; the minimum depth is 4, the deepest a tree goes when every object copy hoists. A
  second class, `accCopy`, is registered with no `serialize`. A variant's wanted texts are now checked across all of
  its roots, not the `root` alone.
- Every existing `typefunctions` and resolver Go test passes. The JS suites pass on a bootstrapped host
  (`pnpm test`, cloning suites included): output is unchanged, so no assertion moves.
- **The comparison tool:** zero bytes changed vs the base, every emit mode (`code`, `functions`, `both`, `ts`), the
  `scriptc` runs and the option variants, the warm pass equal to cold. Full run after the final rebase, its summary
  in the PR description. It proves the three unknown keys families and the text families whose shared helpers now
  print through wrappers: prepare clone, JSON compact and the typed-wire walks.
- No marker API change, so no paired `getRunTypeId` tests.
- Run the add-diagnostic checklist before editing `typefunctions/`: the emit arms change shape, not behavior.

## Docs

None: generated output and every user-facing behavior stay the same.

## Fuzzing

None new: output is byte-identical, and the comparison tool is the oracle. The generated-code oracle (`GC-GUARD`)
and the cloning fuzz lanes run unchanged.

## Out of scope

- The prepare clone family's own arms and call sites: part 3c1. This part adds node forms beside the shared
  helpers and never edits 3c1's callers.
- JSON compact and the typed-wire walks moving to the node-aware child primitive: parts 3d, 3e3 and 3c2 (typed
  restore walk).
- The `safeChildExpr` pin test for the typed parse of `{a: Rec}`: part 3e1.
- The validation errors unknown-key report (`unknownkeys_errors.go`): part 3a. The strict key-check helpers
  (`unknownkeys_shared.go`) stay leaf text: no child to glue.
- Deleting `RTCode.Code`, the readers' fallbacks, the `returnsNodes` option and the string wrappers: part 4.
- The text reads kept here (compares 1 to 5, the hoist print): part 5a. Ctx fn calls as nodes: part 5b.
- The `tsAnn` spans and the typed copy's annotations moving to node types: part 7g.
- Any speed or memory measurement: part 2's go covers phase A.

## Limits

- The text compares stay. Each prints its child at build time, which the kept print makes free afterward.
- The string wrappers build a throwaway node per call for the text families until those families convert: a small
  cost on 3c1, 3d and the typed-wire walks, gone when each converts.
- The hoisted ctx fn bodies stay text, so a walk over this family's tree does not reach a hoisted subtree until part
  5b. Same limit as part 2.
- Inline TypeScript inside Go tests is not in the comparison tool's corpus. Those tests check their own strings.

## Done when

- The three unknown keys families return nodes from every arm, and their family option is on. No helper on their
  walk reads a child's `.Code`. No arm pastes a child's text into a string: the text reads print and compare only.
- The shared clone helpers, `asTypeOf` and `classDeserializeExpr` have node forms.
  Their string forms are printing wrappers. No sibling family's call site changed.
- The comparison tool, full run after the final rebase, shows no byte changed. Its summary is in the PR
  description.
- All Go and JS tests pass. The tree check ran over this family's tests and was seen failing on a broken child
  list. The lifetime test passes for the three families in both shapes.
- The umbrella ticks 3f `done (#PR)`, and this todo moves to `docs/done/feature-generated-code-ast/` with
  `final-size`.
- The simplify-docs pass ran on every touched page (none expected) and the simplify-comments pass on every touched
  source file, each committed on its own.
