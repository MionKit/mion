---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-17
---

# Visitor (giant switch), part 3a: every code family `Emit` becomes an `EmitVisitor` switch, plus `EmitConstraints`

Part 3a of the `feature-visitor-one-pattern` umbrella (`feature.md` in this folder).

## Size

`complex`: one PR in one area (`cachegen/typefunctions`), but it changes the `Emitter` interface every code family
implements (one method renamed, one method added) and moves 11 family switches and one post-constraint walk onto
the visitor shape with generated output byte-identical.

Final: as sized, plus one related fix commit (see Shipped).

## Problem

A code family (validate, parse, prepareForJson, ...) is one `Emitter`; the `typefunctions.Walker` calls its
`Emit` once per node. Today:

- `Emit` is not always the switch. Validate and validationErrors keep their switch one level down
  (`emitKindDefault`), parse keeps it in a free function (`emitParseKind`), restoreFromJsonClone ends in a call to
  a second family's switch.
- Validate, validationErrors and parse add checks AFTER their switch, inside `Emit`: the format check,
  array / Set / Map `contains`, object `patternProperties` and `propertyNames`. So `Emit` = switch + extra steps.
- Every switch but one lets kinds fall to a `default` or to a bare `return` after the switch: a new kind silently
  gets that answer (28 kinds in formatTransform, 30 in removeUnknownKeys, 31 in restoreFromJsonClone).
- removeUnknownKeys tests "is this a value to share?" (`sharedValueSlot`, a kind test) BEFORE its switch: a second
  dispatch.
- The parse post-constraint predicate walk (`emitChildPostConstraintPredicate`) lists every kind and still keeps a
  `default`.

Preconditions: parts 1 and 2 have merged (part 1: the rule in `ts-go-runtypes/AGENTS.md` names the visitor
(giant switch), its front doors and the root-only family exception; part 2: the typefunctions check walks and
`reflection.CheckWalk`, and `sharedValueSlot` stays for this part to move).

## Context

- Paths are relative to `ts-go-runtypes/pkg/`; `tf/` is `cachegen/typefunctions/`. Line numbers are from
  `ab2f061`. Part 2 edits `tf/remove_unknown_keys.go`, `tf/noop_types.go` and others first: confirm each line
  before editing.
- The 36 kinds are `reflection.KindNever` .. `KindCallSignature` (`reflection/runtype.go`); `KindRef` (-1) is the
  ref sentinel.
- Kind lists below were computed from the Go AST of each switch at `ab2f061` (listed `case` values against the 36
  kinds), not by hand.

### How a node is emitted today

- `Walker.compileNode` (`tf/walker.go:585`) is the front door: nil and `IsUnsupported` short-circuit, `resolveRef`
  (a `KindRef` never reaches a family), `pushStack`, `refusesAllSkipped` (a whole-subtree non-data pre-answer),
  then `dispatch`, then `handleCodeInterpolation`, `popStack`.
- `Walker.dispatch` (`tf/walker.go:666`) either emits a dependency call (child not inlined) or, at
  `tf/walker.go:703-706`:

  ```go
  emitCtx := w.getEmitContext(w.Vλl)
  result := w.Emitter.Emit(rt, emitCtx, expectedCType)
  w.putEmitContext(emitCtx)
  return result
  ```

  This is the only call of `Emitter.Emit` in the code base.
- Inside `Emit`, a family recurses through `ctx.CompileChild` (back into `compileNode`). The constraint checks
  also call `CompileChild` (contains child, pattern value, propertyNames child), `ctx.NextLocalVar`,
  `ctx.SetContextItem` and `ctx.EmitDiagnostic`: their ORDER relative to the switch decides local variable
  numbers, context item order and diagnostic order in the generated code.
- Direct callers of a family switch, outside the walker:
  - `tryInlineLeafValidateCheck` (`tf/json_prepare.go:516`) calls `ValidateEmitter{}.emitKindDefault` (switch
    only, no constraints) on a leaf `isInlinableLeafValidateKind` (`:535`) accepts. Callers `tf/json_prepare.go:497`,
    `tf/parse.go:163`.
  - `emitParseBase` (`tf/parse_union_group.go:312`) calls `emitParseKind` with `compileParseBaseChild(strategy)`
    (`:297`): the base walk of a union group, no post-constraints, constrained children parsed inline through
    the same base walk (never through the walker). Reached from `emitGroupedTryBlock` (`:709`), also under typed
    input (`tf/typed_wire.go:866` → `emitUnionParse`).
  - `RestoreFromJsonCloneEmitter.Emit` (`tf/json_restore_clone.go:86`) ends in `RestoreFromJsonEmitter{}.Emit`.
  - `compileUnionObjectMemberParse` (`tf/parse_union.go:42`) calls `applyParsePostConstraints` directly.

### The 13 family methods (all renamed `Emit` → `EmitVisitor`)

`tf/class_serializer_reg.go:33`, `tf/formattransform.go:54`, `tf/json_compact.go:58`,
`tf/json_compact_restore.go:56`, `tf/json_prepare.go:45`, `tf/json_prepare_clone.go:66`, `tf/json_restore.go:43`,
`tf/json_restore_clone.go:56`, `tf/json_schema_doc.go:35`, `tf/parse.go:78`, `tf/remove_unknown_keys.go:69`,
`tf/validate.go:119`, `tf/validationerrors.go:57`. Plus the interface (`tf/emitter.go:44-49`), the walker call
(`tf/walker.go:704`), the delegation (`tf/json_restore_clone.go:86`) and the test emitter `lyingNoopEmitter`
(`tf/noop_types_test.go:560`). The strict / union-keys emitters (`ValidateStrictEmitter`, `ParseStrictEmitter`, ...)
embed a base emitter and define no `Emit`: they pick up both methods by promotion.

### What `default` / the trailing `return` answered (kept exactly, right or wrong)

| Family (switch) | Answer kept | Kinds that fell to it, plus `KindRef` |
| --- | --- | --- |
| formatTransform `tf/formattransform.go:59` | `{"", CodeS}` (`:91`) | 28: Never, Any, Unknown, Void, Object, Number, Boolean, Symbol, BigInt, Null, Undefined, Regexp, Literal, TemplateLiteral, Method, Function, Parameter, Promise, TypeParameter, Enum, Union, Intersection, EnumMember, Rest, IndexSignature, MethodSignature, Infer, CallSignature |
| compactForJson `tf/json_compact.go:63` | `{"", CodeNS}` (`:144`) | Parameter, TypeParameter, EnumMember, Rest, Infer |
| compactFromJson `tf/json_compact_restore.go:64` | `{"", CodeNS}` (`:148`) | same 5 |
| prepareForJson `tf/json_prepare.go:50` | `{"", CodeNS}` (`:155`) | same 5 |
| prepareForJsonClone `tf/json_prepare_clone.go:71` | `{"", CodeNS}` (`:159`) | same 5 |
| restoreFromJson `tf/json_restore.go:48` | `{"", CodeNS}` (`:144`) | same 5 |
| validate `tf/validate.go:363` (`emitKindDefault`) | `{"", CodeNS}` (`:547`) | Parameter, TypeParameter, Intersection, EnumMember, Rest, Infer |
| validationErrors `tf/validationerrors.go:246` (`emitKindDefault`) | `{"", CodeNS}` (`:440`) | same 6 |
| parse `tf/parse.go:237` (`emitParseKind`) | `default: {"", CodeNS}` (`:303`) | Parameter, TypeParameter, EnumMember, Rest, Infer |
| removeUnknownKeys `tf/remove_unknown_keys.go:80` | `default: {"", CodeS}` (`:122`), after the `sharedValueSlot` pre-check (`:74`) | 30, split below |
| restoreFromJsonClone `tf/json_restore_clone.go:64` | `RestoreFromJsonEmitter{}.Emit(rt, ctx, codeType)` (`:86`) | 31: every kind but ObjectLiteral, Class, Array, Tuple, Union; and the Class case falls out of the switch for any subkind but None / Map / Set (`:69-75`) |
| `emitChildPostConstraintPredicate` `tf/parse_union_group.go:363` | `default: return "", false` (`:406`) | none (all 36 listed) |

`KindRef` never reaches any of them today (`compileNode` resolves; `isInlinableLeafValidateKind` refuses it;
`compileParseBaseChild` and `emitPostConstraintPredicate` resolve first). It is still listed with the old answer,
because each `EmitVisitor` has direct callers outside the walker's front door (part 1 lists it the same way).

### Decisions (each with its reason)

- **`EmitConstraints` is one required `Emitter` method the walker calls right after `EmitVisitor`** (owner
  decision, umbrella: "Checks a family adds after its switch ... move to one `EmitConstraints` step the walker
  runs after `EmitVisitor`"). Signature
  `EmitConstraints(rt *reflection.RunType, ctx *EmitContext, base RTCode) RTCode`. Validate, validationErrors and
  parse move their post-switch code into it verbatim; the other 10 families return `base`.
  - Required, not optional: an optional interface needs a type test on the emitter, which the rule bans.
  - Rejected: the walker reading `FormatAnnotation` / `Contains` / `PatternProps` / `PropNames` itself and calling
    one hook per check. Each family composes differently (validate AND-chains and hoists a statement base into a
    context fn, validationErrors appends behind a base-kind guard and runs pattern checks BEFORE contains, parse
    appends terminated statements), so the walker would grow family logic: a real architecture change.
  - Rejected: a shared embedded no-op struct for the 10 families: it hides from a reader of the family that it
    has no constraints step. Ten one-line methods instead.
- **Architecture answer for the owner** (umbrella: "Part 3a reports to the owner first if this changes the
  walker's architecture beyond that one step"): it does not. The walker gains one line at the `dispatch` call
  site; traversal, stack, ref resolution, cycle handling, dependency calls and the noop gate do not change.

  ```go
  // before (tf/walker.go:703-706)
  emitCtx := w.getEmitContext(w.Vλl)
  result := w.Emitter.Emit(rt, emitCtx, expectedCType)
  w.putEmitContext(emitCtx)
  return result

  // after
  emitCtx := w.getEmitContext(w.Vλl)
  result := w.Emitter.EmitVisitor(rt, emitCtx, expectedCType)
  result = w.Emitter.EmitConstraints(rt, emitCtx, result)
  w.putEmitContext(emitCtx)
  return result
  ```

  Output order cannot change: the constraint code runs at the same moment as today (right after the switch, on
  the same `EmitContext`, before the frame pops), so local variable numbers, context items, dependency
  registrations and diagnostics come in the same order. Paths that run the switch without constraints today
  (`tryInlineLeafValidateCheck`, `emitParseBase`, the restoreFromJsonClone delegation, typed parse) still do. The
  byte-identical gate proves it.
- **Validate and validationErrors**: `EmitVisitor` IS the old `emitKindDefault` body (same signature); the old
  `Emit` body after its first line becomes `EmitConstraints`. `emitKindDefault` is deleted; `tryInlineLeafValidateCheck`
  calls `ValidateEmitter{}.EmitVisitor(member, sub, CodeE)` (switch only, as today).
- **Parse: the base walk is an option field, not a second switch.** Umbrella: "A variant of the same output ...
  is an option field read inside a `case`." `ParseEmitter` gains `baseOnly bool` (a union group's base parse: no
  post-constraints, constrained children parsed inline). `EmitVisitor` holds the switch of `emitParseKind`;
  cases that took `compileChild` read `emitter.childCompiler()` (`compileParseBaseChild(emitter.strategy)` when
  `baseOnly`, else `compileParseChild`). `emitParseBase` calls
  `ParseEmitter{strategy: strategy, baseOnly: true}.EmitVisitor(rt, ctx, CodeS)` between its `Vλl` save and restore.
  - Rejected: keep `emitParseKind` as the switch (renamed `parseKindVisitor`) behind a forwarding `EmitVisitor`:
    two `...Visitor` names for one walk, one of them not a switch.
  - Rejected: a separate base visitor: a second copy of the 36-kind switch that drifts.
  - `ParseEmitter` stays comparable (a bool field, no func field), so `Families` and the type switches keep working.
- **Typed-input branches stay where they are, above the switch**: parse (`tf/parse.go:82`), compactFromJson
  (`tf/json_compact_restore.go:60`), restoreFromJsonClone (`tf/json_restore_clone.go:60`). They pick another walk
  by an option, not by kind; part 3c turns them into their own visitors. For parse the condition moves into one
  helper both methods read:
  `func (emitter ParseEmitter) typedWire(ctx *EmitContext) bool { return !emitter.baseOnly && ctx.TypedInput() && emitter.strategy != parseStrategyMutate }`.
  `!emitter.baseOnly` keeps today's behaviour: `emitParseBase` never took the typed branch. `EmitConstraints`
  returns `base` when `rt == nil || emitter.typedWire(ctx)`, exactly the two early returns of today's `Emit`
  (typed parse applies its own post-checks inside the typed walk, `tf/typed_wire.go:495`).
- **removeUnknownKeys: `sharedValueSlot` moves into the cases it can flag** (same split part 2 uses for the noop
  predicate). `NonDataOf` (`reflection/nondata.go:25`) flags Function, Method, MethodSignature, CallSignature
  (function), Promise, Regexp, a `SubKindNonSerializable` Class (opaque), an ObjectLiteral with a call signature
  and a Union whose members are all non-data. A new method keeps today's two returns in one place:

  ```go
  // shareValue answers a value the copy can only share (a function or an opaque value); false for data.
  func (emitter RemoveUnknownKeysEmitter) shareValue(rt *reflection.RunType, ctx *EmitContext) (RTCode, bool) {
  	slot, shared := sharedValueSlot(rt, ctx)
  	if !shared {
  		return RTCode{}, false
  	}
  	if !emitter.shareOrRefuse(slot, "the value", rt, ctx) {
  		return RTCode{Code: "", Type: CodeNS}, true
  	}
  	return RTCode{Code: "", Type: CodeS}, true
  }
  ```

  Function, Method, MethodSignature, CallSignature, Promise, Regexp: `code, _ := emitter.shareValue(rt, ctx);
  return code`. ObjectLiteral and Union open with `if code, shared := emitter.shareValue(rt, ctx); shared {
  return code }`. Class: a `case reflection.SubKindNonSerializable:` in its subkind switch returning
  `emitter.shareValue` the same way. The other 24 kinds + `KindRef` → `{"", CodeS}` (keep the "Immutable kinds
  ... are shared" comment on that case): Never, Any, Unknown, Void, Object, String, Number, Boolean, Symbol,
  BigInt, Null, Undefined, Literal, TemplateLiteral, Property, Parameter, TypeParameter, Enum, Intersection,
  TupleMember, EnumMember, Rest, PropertySignature, Infer. A symbol Literal and a symbol / never union are not
  shared (`NonDataSymbol`, `NonDataNever`): they keep `{"", CodeS}` / today's union body.
- **restoreFromJsonClone delegates inside a case.** The 31 kinds + `KindRef` share one case returning
  `RestoreFromJsonEmitter{}.EmitVisitor(rt, ctx, codeType)`, and the Class case gets the same trailing return.
  A call to another family's visitor inside a case is not a dispatch before the switch (part 2 does the same for
  the atomic extra-proof fallback). Rejected: copying restoreFromJson's leaf bodies (Date, URL, Temporal, bigint)
  into this switch: duplicated wire decoding that must stay in step on every JSON road.
- **Formerly-defaulted kinds share one new `case` line per family** with the old answer (owner decision:
  same-answer kinds share one `case` line). For parse and the post-constraint predicate, where a `case` with the
  identical body sits right above the `default`, the kinds join that case and the `default` goes.
- **Root-only families keep no switch** (owner decision, umbrella: "Root-only families (classSerializerReg,
  jsonSchema) visit no nodes: a named exception, no switch"). Their method is still named `EmitVisitor`, because
  it implements the interface; its doc comment says in one line that it renders the root whole and visits no
  node. Both return `base` from `EmitConstraints`. `EmitDependencyCall` keeps panicking for both
  (`tf/class_serializer_reg.go:43`, `tf/json_schema_doc.go:78`).
- **This part takes `emitChildPostConstraintPredicate`** (the seam with part 3c left it to whichever part it fits;
  it is the post-constraint predicate, the same constraints `EmitConstraints` carries). It becomes
  `postConstraintPredicateVisitor`; its front door stays `emitPostConstraintPredicate`
  (`tf/parse_union_group.go:323`: resolves the ref, emits the node's own format / contains / propertyNames
  predicate, then calls the visitor). It has no cycle guard and needs none: it only runs on union-group members,
  and `baseShapeKeyVisitor` (`:55`, `:59`) refuses a circular or revisited node before a group forms.
- **One-node helpers whose fallback answers for kinds they never name list every kind** (owner decision,
  umbrella: they keep their names, no `Visitor` suffix; shared `case` lines, `KindRef`, `panic("unreachable")`).
  A plain few-kinds yes/no (a membership test such as `isObjectLikeKind`) stays. Two such helpers sit in the code
  this part touches:
  - `isInlinableLeafValidateKind` (`tf/json_prepare.go:535`, switch `:539`): its trailing `return false` means
    "not inlined, take the slower cache call", a hidden answer like `atomicWirePreGuard`'s `''`. 19 kinds +
    `KindRef` → `false` on one line: Never, Any, Unknown, Symbol, TemplateLiteral, Property, Parameter,
    TypeParameter, Union, Intersection, Array, Tuple, TupleMember, EnumMember, Rest, ObjectLiteral,
    IndexSignature, PropertySignature, Infer. The nil / `FormatAnnotation` check before the switch is not a kind
    test: it stays. Not folded into validate's cases: that would add a "leaf only" check to every non-leaf case.
  - `baseKindGuard` (`tf/validationerrors.go:202`, switch `:206`, called only from validationErrors'
    `EmitConstraints` and `tf/validationerrors_test.go:26`): its trailing `return ""` means "no guard". 28 kinds +
    `KindRef` → `""` on one line: Never, Any, Unknown, Void, Boolean, Symbol, Null, Undefined, Regexp, Literal,
    TemplateLiteral, Property, Method, Function, Parameter, Promise, TypeParameter, Enum, Union, Intersection,
    TupleMember, EnumMember, Rest, IndexSignature, PropertySignature, MethodSignature, Infer, CallSignature. The
    nil check stays.
- **What stays as it is (not a walk, or another part's):**
  - `refusesAllSkipped` (`tf/walker.go:622`): a plain membership test (union / object / class) feeding the front
    door's whole-subtree non-data pre-answer (owner decision: allowed before the switch). Its emitter type tests
    are part 3b's.
  - `looseCheckGate`, `containsLoop`, `structuralWrapperName`: one or two `if` tests on a kind, no fallback hiding
    a per-kind answer.
  - `applyParsePostConstraints` (`tf/parse.go:127`): stays a function; `ParseEmitter.EmitConstraints` and
    `compileUnionObjectMemberParse` both call it.
  - Subkind switches inside a case (`emitClassPostConstraintPredicate`'s `default`, the Class subkind switches):
    not kind switches, they stay.

No owner conversation behind this part beyond the umbrella's direction and its "Owner decisions" section.

### Todo check (against `61c9882`)

Commits `451635c..61c9882` on `cachegen/`, `reflection/` and `ts-go-runtypes/AGENTS.md` are all part 2's. No
change to scope, size or decisions. The kind lists above, re-run from the Go AST, match exactly. Line numbers
moved: walker `Emit` call `tf/walker.go:720`; validate `Emit` `:122`, `emitKindDefault` `:361`; validationErrors
`Emit` `:57`, `emitKindDefault` `:241`, `baseKindGuard` `:202`; parse `Emit` `:78`, `emitParseKind` `:235`;
removeUnknownKeys `Emit` `:69` (pre-check `:74`); restoreFromJsonClone delegation `:86`;
`emitChildPostConstraintPredicate` `tf/parse_union_group.go:362`, `emitParseBase` `:312`;
`isInlinableLeafValidateKind` `tf/json_prepare.go:535`.

## Plan

Branch from `origin/main` (with parts 1 and 2 merged). Commits in this order, each Conventional, each green on
`go -C ts-go-runtypes test ./pkg/cachegen/...`.

1. **Rename only** (`refactor(typefunctions): the family Emit method is EmitVisitor`). `Emit` → `EmitVisitor` at
   the 13 methods, the interface, `tf/walker.go:704`, `tf/json_restore_clone.go:86`, `tf/noop_types_test.go:560`,
   and every comment naming the method (`rg -n '\bEmit\b' ts-go-runtypes/pkg/cachegen`, skip "emit" as a verb and
   `TS.Emit`). Same commit style, second rename commit:
   `emitChildPostConstraintPredicate` → `postConstraintPredicateVisitor` (`tf/parse_union_group.go:352,362`).
   No other change.
2. **`EmitConstraints`** (`refactor(typefunctions): constraint checks run as the EmitConstraints step`).
   - `tf/emitter.go`: add the method to `Emitter` with a doc comment ("checks that run after the switch on the
     node's own value: format, contains, patternProperties, propertyNames; most families return base"). Rewrite
     the interface doc (`:22-24`, "one `switch rt.Kind` inside `EmitVisitor`"), the `Supports` doc (`:31-34`) and the
     `EmitContext` doc (`:74-79`: `EmitConstraints` sees the same context, after `EmitVisitor`).
   - `tf/walker.go:703-706`: the before/after above. Update the `compileNode` doc (`:580-583`).
   - Validate: move `emitKindDefault`'s body (`tf/validate.go:358-548`) into `EmitVisitor`; `Emit`'s lines
     `:121-211` become `EmitConstraints` (its `base` parameter replaces the first line); keep the two doc comments
     (`:116-118` on the visitor, `:121-122` on the format splice in `EmitConstraints`). `tf/json_prepare.go:513,521`: name `EmitVisitor`.
   - validationErrors: same move (`tf/validationerrors.go:241-441` → `EmitVisitor`, `:59-183` → `EmitConstraints`).
   - Parse: `ParseEmitter{strategy, baseOnly}`, `childCompiler()`, `typedWire(ctx)`; `EmitVisitor` = nil check,
     typed branch, then `emitParseKind`'s switch (`tf/parse.go:236-305`) with `emitter.strategy` and
     `emitter.childCompiler()`; delete `emitParseKind`; `EmitConstraints` as in Decisions; `emitParseBase`
     (`tf/parse_union_group.go:312-320`) through the option.
   - The other 10 families and `lyingNoopEmitter`: a one-line `EmitConstraints` returning `base`.
   - Run the byte-identical gate here: this is the commit that could move output order.
3. **Every kind listed** (`refactor(typefunctions): each family visitor lists every kind`), one commit per
   group: (a) formatTransform, compactForJson, compactFromJson, prepareForJson, prepareForJsonClone,
   restoreFromJson, validate, validationErrors, parse: the table's kinds + `KindRef` on one `case` line with the
   old answer, the trailing return / `default` replaced by `panic("unreachable")`; keep the old trailing-return
   comment (validate `:545-546`, formatTransform `:90`) on the new case. (b) removeUnknownKeys: `shareValue` and
   the case split (Decisions); delete the pre-switch block (`:74-79`). (c) restoreFromJsonClone: the delegation
   case and the Class trailing return. (d) `postConstraintPredicateVisitor`: `KindRef` joins the `"", false`
   case, delete `default` (`:406-407`), panic after. (e) `isInlinableLeafValidateKind` and `baseKindGuard`: every
   kind listed (Decisions), panic after.
4. **Root-only doc lines** for classSerializerReg and jsonSchema (can ride commit 2).
5. **Rule doc** (see Docs).
6. Gates (below), then the simplify-docs commit, then the simplify-comments commit (`implement-todo` runs both).

Every `EmitVisitor` keeps its nil check and `v := ctx.Vλl` before the switch: neither is a kind test.

### Byte-identical gate

As the umbrella's "Every part" bullet: build base (`origin/main` at the branch point) and branch binaries with
`go -C ts-go-runtypes build -buildvcs=false -o <bin> ./cmd/mion`; in `packages/run-types` run each with
`<bin> compile --tsconfig tsconfig.json --emit-mode ts --pattern-sample-count 0 --gen-dir <dir>`, then again with
`tsconfig.fixedTuples.json`; `diff -r` of each pair is empty. Run it after commit 2 and at the end.

## Tests

No new row tests (umbrella). Every existing test keeps every row; only `lyingNoopEmitter` changes shape.

- `tf/noop_types_test.go:560`: `lyingNoopEmitter` gets `EmitVisitor` (rename) and an `EmitConstraints` returning
  `base`; `TestNoopVerdict_TripwireDemotesLyingPredicate` stays green.
- Constraint splices, each family: `tf/validate_ns_splice_test.go`, `tf/validationerrors_test.go`,
  `tf/collection_format_module_test.go`, `tf/pattern_props_codec_test.go`, `tf/parse_array_test.go`,
  `tf/format_cast_test.go`; the leaf inline path: `tf/union_inline_leaf_test.go`; the union group base walk and
  its post-constraint predicate: `tf/parse_union_test.go` (incl. `:870`); typed parse: `tf/typed_wire_test.go`
  (incl. `:21` `TestTypedWire_KindCoverage`, which keeps every row).
- Every-kind rows through every family: `tf/nondata_agreement_test.go:133` and
  `TestNonDataAgreement_RootThrowsWithItsOwnCode` (`:144`, compiles each kind's root through every family: a
  dropped `case` panics there). The #818 shapes through every family: `tf/union_flat_layout_test.go`
  (`TestFamilies_RecursiveArrayUnionCompiles`).
- The rest of the umbrella's row-test list stays green untouched.
- Break one case on purpose: drop `reflection.KindString` from one family's `EmitVisitor` (formatTransform) and
  from `postConstraintPredicateVisitor`, watch a test fail or the panic fire, restore.
- Full gate: `go -C ts-go-runtypes test ./pkg/... ./cmd/...` (golden fixtures included), the byte-identical gate,
  `pnpm run lint`, `pnpm run check:tree`, then `pnpm test` on a bootstrapped host (the JS suites run every family
  over the format / contains / patternProperties corpora).

## Docs

Agent docs and Go doc comments only, no site page (the emitter interface is internal), no CHANGELOG entry.

- `ts-go-runtypes/AGENTS.md`, the visitor rule part 1 wrote: one clause, no new line (the file sits at the
  100-line limit, `node scripts/ci/check-tree.mjs`): a code family's checks after its switch (format, contains,
  key patterns) live in its `EmitConstraints`, which `typefunctions.Walker` runs after `EmitVisitor`. Fold it into
  the front-door bullet; tighten wording elsewhere in the section if a line runs past 120 chars.
- Go doc comments named in Plan step 2 (`Emitter`, `Supports`, `EmitContext`, `compileNode`), the root-only lines,
  and the comments the rename sweep finds.
- Sweep: `rg -n '\bEmit\b|emitKindDefault|emitParseKind|emitChildPostConstraintPredicate' -g '*.md' AGENTS.md
  ts-go-runtypes .agents packages/*/AGENTS.md` (outside `third_party/`) finds nothing. Verified at `ab2f061`: no
  agent doc names these today besides the rule text part 1 writes.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

None: a pure refactor with no new behaviour; the byte-identical gate is the oracle.

## Out of scope

- Emitter type tests (`ctx.ChecksUnknownKeys()`, `ChecksUnionMemberKeys()`, `keepsNestedNonData()`, the
  `w.Emitter.(X)` assertions in `tf/walker.go`, `tf/emitter.go`, `tf/module.go`, `tf/noop_types.go`) → family
  options and required methods: part 3b.
- The typed-input branches above the switch (parse, compactFromJson, restoreFromJsonClone), the typed-wire walks
  (`emitTypedWireRestore`, `emitTypedWireParseKind`) with their own post-checks, and the JS-writing walks reached
  outside `EmitVisitor` (`directBaseWireGuard`, `atomicWirePreGuard`, `uniqueKeyGen.key`): part 3c. Part 3c also
  drops `!emitter.baseOnly` from `typedWire` once the typed branch leaves `EmitVisitor`.
- `convert` builders, `schemadoc` (the walk `JsonSchemaDocEmitter` calls), `jsonsize`, drizzle walks, the eager
  tuple slot walk: part 4. TS walks: parts 5a, 5b. `typeprint` printers and the wire-type printers in `tf/`: part 6.
- Fixing any answer a former fallback gave, `//mion:visitor` labels, new `..._EveryKindHasARow` rows: the visitor
  contract test the umbrella's `## Problem` names, after this feature.
- Throwing at TS run time, moving the own-guard check walks onto the shared pattern: their own guidelines todos
  (umbrella "Owner decisions").
- The planned generated-code node tree rewrites these case bodies in place: no dispatch change needed for it; the
  orchestrator sets the order (umbrella "Order with other work").

## Shipped

Built as planned. Differences:

- **A related bug fixed in its own commit.** `isInlinableLeafValidateKind` refused a format-branded leaf but not one
  carrying `Contains`, `PatternProps` or `PropNames`. `FormattedObject<object, {propertyNames}>` (or
  `patternProperties`) projects to a `KindObject` with key checks and no format, so it was inlined as the bare
  object guard: parse counted `{b: 1}` toward `contains` of that type while validate refused it. The helper now
  refuses a leaf with any of the three; `TestInlineLeaf_KeyChecksKeepTheirValidate` pins all three, and a
  run-types parse test checks the item count. Generated output for
  the run-types suite stays byte-identical (no fixture had that shape).
- `ts-go-runtypes/AGENTS.md`: the clause made the front-door bullet three lines; the coverage-test bullet went to
  one line to stay at 100.
- formatTransform's kept fallback comment lost "Map / Set / Date": those are `KindClass`, not in the new case.
- Fall-through check before the panics: only restoreFromJsonClone's Class case could leave its `case` (subkinds
  other than None / Map / Set); it got the old delegation as its trailing return.
- Row tests added (review finding). The stand-in above is weaker than it says: it skips formatTransform (no leaf
  code) and never compiles Parameter, TypeParameter, EnumMember, Rest, Infer or Ref, the kinds the new cases add.
  `kind_rows_test.go` now pins those six kinds' answer in all 11 `EmitVisitor` switches, and every kind's row in
  `isInlinableLeafValidateKind` and `baseKindGuard`. Full per-kind arm tables stay with the contract-test feature.
- Same-answer lines folded (review nit, then the owner's line-count ask). compact, compactRestore and
  prepareForJsonClone had several uncommented `case` lines with the same answer: each answer is one line now.
  prepareForJson, restoreFromJson, validate and validationErrors keep the new line apart: every older line with
  that answer carries its own reason comment.

## Done when

- `Emitter` has `EmitVisitor` and `EmitConstraints`, no `Emit`; the walker calls both at the one `dispatch` site and
  nowhere else changed; the renames landed as their own commits.
- The 11 switching families' `EmitVisitor` and `postConstraintPredicateVisitor` are each one `switch` listing all
  36 kinds plus `KindRef`, no `default`, `panic("unreachable")` after; `emitKindDefault` and `emitParseKind` are
  gone; removeUnknownKeys has no pre-switch kind test; the two root-only families carry their exception line.
- `isInlinableLeafValidateKind` and `baseKindGuard` list all 36 kinds plus `KindRef`, same panic, names unchanged.
- Format, contains, patternProperties and propertyNames checks of validate, validationErrors and parse live only in
  their `EmitConstraints` (and `applyParsePostConstraints`).
- Generated output byte-identical on both tsconfigs; `go -C ts-go-runtypes test ./pkg/... ./cmd/...`,
  `pnpm run lint`, `pnpm run check:tree` and `pnpm test` green on a bootstrapped host.
- `ts-go-runtypes/AGENTS.md` names `EmitConstraints` in the visitor rule.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
